package monitor

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"spinuptracer/internal/attrib"
)

// The schedules of the host (Unraid writes the ones of its plugins and of User Scripts to /etc/cron.d). They are only
// read, and compared with the wake-ups: a job that never woke a disk is of no interest here. Containers and VMs have
// schedules of their own, which cannot be seen from the host.

type cronField struct {
	set [60]bool
	any bool // "*"
}

type cronJob struct {
	expr string
	cmd  string // as it appears among the parents of what it started: passwords masked
	key  string // cause key of the script, plugin or program it runs, or ""
	min, hour, dom,
	month, dow cronField
}

var cronNames = map[string]int{"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6, "jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12,
	"sun": 0, "mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6}

var cronShort = map[string]string{"@hourly": "0 * * * *", "@daily": "0 0 * * *", "@midnight": "0 0 * * *", "@weekly": "0 0 * * 0",
	"@monthly": "0 0 1 * *", "@yearly": "0 0 1 1 *", "@annually": "0 0 1 1 *"}

func parseCronField(s string, lo, hi int) (f cronField, ok bool) {
	f.any = s == "*"
	num := func(s string) (int, bool) {
		if n, ok := cronNames[strings.ToLower(s)]; ok {
			return n, true
		}
		n, err := strconv.Atoi(s)
		return n, err == nil && n >= lo && n <= hi
	}
	for _, p := range strings.Split(s, ",") {
		p, st, stepped := strings.Cut(p, "/")
		a, b, step := lo, hi, 1
		if stepped {
			n, err := strconv.Atoi(st)
			if err != nil || n < 1 {
				return f, false
			}
			step = min(n, len(f.set)) // more would overflow below
		}
		if p != "*" {
			from, to, isRange := strings.Cut(p, "-")
			if a, ok = num(from); !ok {
				return f, false
			}
			if isRange {
				if b, ok = num(to); !ok || b < a {
					return f, false
				}
			} else if !stepped {
				b = a
			}
		}
		for i := a; i <= b; i += step {
			f.set[i] = true
		}
	}
	return f, true
}

// parseCron reads one line; ok is false for comments, variables and what it does not understand.
func parseCron(line string) (j cronJob, ok bool) {
	line = strings.TrimSpace(line)
	if line == "" || line[0] == '#' {
		return j, false
	}
	if short, rest, _ := strings.Cut(line, " "); cronShort[short] != "" {
		line = cronShort[short] + " " + rest
	}
	var f [5]string
	for i := range f {
		n := strings.IndexAny(line, " \t")
		if n < 0 {
			return j, false
		}
		f[i], line = line[:n], strings.TrimLeft(line[n:], " \t")
	}
	if line == "" {
		return j, false
	}
	for i, x := range []struct {
		f      *cronField
		lo, hi int
	}{{&j.min, 0, 59}, {&j.hour, 0, 23}, {&j.dom, 1, 31}, {&j.month, 1, 12}, {&j.dow, 0, 7}} {
		if *x.f, ok = parseCronField(f[i], x.lo, x.hi); !ok {
			return j, false
		}
	}
	j.dow.set[0] = j.dow.set[0] || j.dow.set[7]
	j.expr, j.cmd = strings.Join(f[:], " "), attrib.MaskSecrets(line)
	if j.key = scriptKey(unquote.Replace(line)); j.key == "" {
		if n := jobName("", []string{"/bin/sh -c " + line, "crond"}); n != "" {
			j.key = groupKey("cron", n)
		}
	}
	return j, true
}

var unquote = strings.NewReplacer(`"`, "", `'`, "")

// scriptKey is the cause key of the script or plugin that a command line runs, or "".
func scriptKey(cmd string) string {
	if m := userScript.FindStringSubmatch(cmd); m != nil {
		return groupKey("script", strings.ReplaceAll(m[1], `\ `, " "))
	}
	if p := pluginIn(cmd); p != "" {
		return groupKey("plugin", p)
	}
	if s := scriptIn(cmd); s != "" {
		return groupKey("script", clip(s, 60))
	}
	return ""
}

// CronFiles are the crontabs of the host.
var CronFiles = []string{"/etc/cron.d/*", "/var/spool/cron/crontabs/root"}

// ReadCron returns the lines of the crontabs, with passwords masked; it needs root.
func ReadCron(files []string) (out []string) {
	for _, g := range files {
		names, _ := filepath.Glob(g)
		for _, n := range names {
			if fi, err := os.Stat(n); err != nil || !fi.Mode().IsRegular() || fi.Size() > 1<<20 { // a pipe would block
				continue
			}
			b, err := os.ReadFile(n)
			if err != nil {
				continue
			}
			for _, l := range strings.Split(string(b), "\n") {
				if l = strings.TrimSpace(l); l != "" && l[0] != '#' {
					out = append(out, attrib.MaskSecrets(l))
				}
			}
		}
	}
	return out
}

func parseCrontab(lines []string) (out []cronJob) {
	for _, l := range lines {
		if j, ok := parseCron(l); ok {
			out = append(out, j)
		}
	}
	return out
}

func (j *cronJob) fires(t time.Time) bool {
	dom, dow := j.dom.set[t.Day()], j.dow.set[int(t.Weekday())]
	day := dom && dow
	if !j.dom.any && !j.dow.any {
		day = dom || dow
	}
	return day && j.min.set[t.Minute()] && j.hour.set[t.Hour()] && j.month.set[int(t.Month())]
}

// started tells whether a run could have begun up to within seconds before t.
func (j *cronJob) started(t, within float64, loc *time.Location) bool {
	for s := t; s > t-within-60; s -= 60 {
		if j.fires(time.Unix(int64(s), 0).In(loc)) {
			return true
		}
	}
	return false
}

// one returns the only value of a field.
func (f *cronField) one() (int, bool) {
	n, at := 0, 0
	for i, on := range f.set {
		if on {
			n, at = n+1, i
		}
	}
	return at, n == 1
}

// words says when it runs, or gives the expression itself if there are no short words for it. clock is hh:mm for a
// job that runs once on its days.
func (j *cronJob) words() (when, clock string) {
	m, m1 := j.min.one()
	h, h1 := j.hour.one()
	f := strings.Fields(j.expr)
	if m1 && h1 {
		clock = fmt.Sprintf("%02d:%02d", h, m)
	}
	if !j.month.any {
		return j.expr, clock
	}
	days := j.dom.any && j.dow.any
	switch {
	case days && clock != "":
		return "daily " + clock, clock
	case days && j.hour.any && (j.min.any || f[0] == "*/1"):
		return "every minute", ""
	case days && j.hour.any && strings.HasPrefix(f[0], "*/"):
		return "every " + f[0][2:] + " minutes", ""
	case days && j.hour.any && m1:
		return fmt.Sprintf("hourly at :%02d", m), ""
	case clock != "" && j.dom.any:
		if d, ok := strconv.Atoi(f[4]); ok == nil {
			return time.Weekday(d % 7).String()[:3] + " " + clock, clock
		}
	case clock != "" && j.dow.any:
		if d, ok := j.dom.one(); ok {
			return fmt.Sprintf("day %d of the month, %s", d, clock), clock
		}
	}
	return j.expr, clock
}

// once tells whether it runs once on its days. More often, and the time fits every wake-up.
func (j *cronJob) once() bool { _, clock := j.words(); return clock != "" }

// cronOf finds the schedule that started what woke the disk: cron runs "/bin/sh -c <command>", which is among the
// parents. Of several with the same command, the time tells which. When the command that is not on record, the script or plugin and the time have to match, and only one schedule may.
func cronOf(w *Wake, jobs []cronJob, loc *time.Location) *cronJob {
	for _, p := range w.chain {
		cmd, ok := strings.CutPrefix(p, "/bin/sh -c ")
		if !ok {
			continue
		}
		var same, cut []*cronJob
		for i := range jobs {
			if jobs[i].cmd == cmd {
				same = append(same, &jobs[i])
			}
			// A long command line is cut when it is recorded; a character on the edge is dropped whole.
			if len(p) > attrib.ParentLen-4 && strings.HasPrefix(jobs[i].cmd, cmd) {
				cut = append(cut, &jobs[i])
			}
		}
		if len(same) > 1 {
			same = slices.DeleteFunc(same, func(j *cronJob) bool { return !j.started(w.T, runLen, loc) })
		}
		if len(same) == 1 {
			return same[0]
		} else if len(same) == 0 && len(cut) == 1 {
			return cut[0]
		}
	}
	var found *cronJob
	for i := range jobs {
		if j := &jobs[i]; j.key != "" && j.key == w.group && j.once() && j.started(w.T, runLen, loc) {
			if found != nil {
				return nil
			}
			found = j
		}
	}
	return found
}
