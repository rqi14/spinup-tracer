// Package appconf reads, for those who allow it, when common apps do their scheduled work: what is set, and when each
// task last ran. It runs in the helper, as root. Containers can write to all of these files, so nothing in them is
// trusted, and nothing but task names, times and intervals leaves this package: the files hold keys and passwords too.
package appconf

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Task is one thing that an app does by itself. Name is the app's own word for it, such as RefreshLibrary.
type Task struct {
	Name  string  `json:"name"`
	At    string  `json:"at,omitempty"`    // the time of day it is set to, "03:15"
	To    string  `json:"to,omitempty"`    // the end, where a period is set
	Days  int     `json:"days,omitempty"`  // with At: 1 = every day, 7 = every week
	Every int     `json:"every,omitempty"` // the interval in minutes
	Start float64 `json:"start,omitempty"` // the last run
	End   float64 `json:"end,omitempty"`   //
	Sched bool    `json:"sched,omitempty"` // the app has noted that its own schedule started that run
}

// Container is what docker says about one.
type Container struct {
	Name, Image string
	Mounts      [][2]string           // on the server, in the container
	Zone        func() *time.Location // of its clock, nil = not known; asked only for the apps below
}

const (
	maxFile  = 1 << 20
	maxFiles = 200
	maxTasks = 60
)

type reader func(dir *os.Root, base string) []Task

// By the last part of the image name. An image that is not known here is not looked into.
var readers = []struct {
	image *regexp.Regexp
	read  reader
}{
	{regexp.MustCompile(`(?i)jellyfin$`), jellyfin},
	{regexp.MustCompile(`(?i)(pms-docker|plex|plexpass|plex-media-server)$`), plex},
	{regexp.MustCompile(`(?i)bazarr$`), bazarr},
	{regexp.MustCompile(`(?i)sonarr$`), arr("sonarr.db")},
	{regexp.MustCompile(`(?i)radarr$`), arr("radarr.db")},
	{regexp.MustCompile(`(?i)lidarr$`), arr("lidarr.db")},
}

func imageName(image string) string {
	image, _, _ = strings.Cut(path.Base(image), "@")
	image, _, _ = strings.Cut(image, ":")
	return image
}

// Read returns the tasks per container. pools are the mount points of the SSD pools: a file anywhere else, above all on
// an array disk, is not touched, because looking would wake the disk.
func Read(list []Container, pools []string) map[string][]Task {
	out := map[string][]Task{}
	for _, c := range list {
		for _, r := range readers {
			if !r.image.MatchString(imageName(c.Image)) {
				continue
			}
			for _, m := range c.Mounts {
				if m[1] != "/config" {
					continue
				}
				if t := readDir(onPool(m[0], pools), pools, r.read); len(t) > 0 {
					t = t[:min(len(t), maxTasks)]
					ourTime(t, c.Zone(), time.Now())
					out[c.Name] = t
				}
			}
			break
		}
	}
	return out
}

// ourTime turns the times of day, which an app means by its own clock, into those of the server. It also notes which runs
// began at the time that is set: some apps do not say what started them.
func ourTime(tasks []Task, zone *time.Location, now time.Time) {
	for i := range tasks {
		t := &tasks[i]
		if t.At == "" {
			continue
		}
		if zone == nil {
			t.At, t.To, t.Days = "", "", 0
			continue
		}
		_, theirs := now.In(zone).Zone()
		_, ours := now.Zone()
		shift := func(s string) string {
			c, err := time.Parse("15:04", s)
			if err != nil {
				return ""
			}
			return c.Add(time.Duration(ours-theirs) * time.Second).Format("15:04")
		}
		t.At, t.To = shift(t.At), shift(t.To)
		if at, err := time.Parse("15:04", t.At); err == nil && t.Start > 0 && t.To == "" {
			run := time.Unix(int64(t.Start), 0).In(now.Location())
			late := (run.Hour()*60 + run.Minute() - at.Hour()*60 - at.Minute() + 1440) % 1440
			t.Sched = t.Sched || late < 5
		}
	}
}

func readDir(dir string, pools []string, read reader) []Task {
	if dir == "" {
		return nil
	}
	root, err := os.OpenRoot(dir) // nothing below can lead out of it
	if err != nil {
		return nil
	}
	defer root.Close()
	return read(root, dir)
}

// onPool finds the directory on an SSD pool, "" if it is not on one. A path through the user shares is not used: that
// would look on the array disks as well.
func onPool(dir string, pools []string) string {
	dir = path.Clean(dir)
	rel, share := strings.CutPrefix(dir, "/mnt/user/")
	for _, p := range pools {
		at := dir
		if share {
			at = p + "/" + rel
		} else if !strings.HasPrefix(dir, p+"/") {
			continue
		}
		// A link could lead to a disk, and following it would wake that.
		if noLinks(p, at) {
			return at
		}
	}
	return ""
}

func noLinks(top, dir string) bool {
	rel, err := filepath.Rel(top, dir)
	if err != nil || rel == "." {
		return false
	}
	at := top
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		at += "/" + part
		if fi, err := os.Lstat(at); err != nil || !fi.IsDir() {
			return false
		}
	}
	return true
}

// file reads a small ordinary file.
func file(dir *os.Root, name string) []byte {
	li, err := dir.Lstat(name)
	if err != nil || !li.Mode().IsRegular() || li.Size() > maxFile {
		return nil
	}
	f, err := dir.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0) // a pipe put there meanwhile is not waited for
	if err != nil {
		return nil
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil || !os.SameFile(li, fi) {
		return nil
	}
	b, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil || len(b) > maxFile {
		return nil
	}
	return b
}

func files(dir *os.Root, name string) (out []string) {
	if fi, err := dir.Lstat(name); err != nil || !fi.IsDir() {
		return nil
	}
	f, err := dir.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0) // see file
	if err != nil {
		return nil
	}
	defer f.Close()
	names, _ := f.Readdirnames(maxFiles)
	return names
}

// Only what looks like the name of a task: letters, digits and dots.
var taskName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9.]{1,79}$`)

func clock(minutes int) string {
	if minutes < 0 || minutes >= 24*60 {
		return ""
	}
	return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
}

// unix: "" and nonsense give 0. The apps write UTC, some of them without saying so.
func unix(s string) float64 {
	s = strings.Replace(strings.TrimSpace(s), " ", "T", 1)
	if !strings.HasSuffix(s, "Z") {
		s += "Z"
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil || t.Year() < 2000 || t.Year() > 2200 {
		return 0
	}
	return float64(t.UnixMilli()) / 1000
}

// Jellyfin keeps the triggers of a task and its last run in two files of the same name. A task without a file of
// triggers has the default ones, which are not written anywhere.
func jellyfin(dir *os.Root, _ string) (out []Task) {
	const ticksPerMinute = 600_000_000
	for _, d := range []string{"data/data/ScheduledTasks", "data/ScheduledTasks"} {
		names := files(dir, d)
		slices.Sort(names)
		for _, n := range names {
			var run struct{ Key, StartTimeUtc, EndTimeUtc string }
			if !strings.HasSuffix(n, ".js") || json.Unmarshal(file(dir, d+"/"+n), &run) != nil || !taskName.MatchString(run.Key) {
				continue
			}
			t := Task{Name: run.Key, Start: unix(run.StartTimeUtc), End: unix(run.EndTimeUtc)}
			var trig []struct {
				Type                          string
				TimeOfDayTicks, IntervalTicks int64
			}
			for _, c := range []string{"ScheduledTasks", "config/ScheduledTasks"} {
				if b := file(dir, c+"/"+n); b != nil && json.Unmarshal(b, &trig) == nil {
					break
				}
			}
			if len(trig) == 1 { // more than one is more than a short sentence can say
				switch g := trig[0]; g.Type {
				case "DailyTrigger":
					t.At, t.Days = clock(int(g.TimeOfDayTicks/ticksPerMinute)), 1
				case "WeeklyTrigger":
					t.At, t.Days = clock(int(g.TimeOfDayTicks/ticksPerMinute)), 7
				case "IntervalTrigger":
					t.Every = int(g.IntervalTicks / ticksPerMinute)
				}
			}
			out = append(out, t)
		}
		if len(out) > 0 {
			break
		}
	}
	// The same task can have an old file from before its number changed: the newer run counts.
	slices.SortStableFunc(out, func(a, b Task) int { return int(b.Start - a.Start) })
	seen := map[string]bool{}
	return slices.DeleteFunc(out, func(t Task) bool { old := seen[t.Name]; seen[t.Name] = true; return old })
}

// Plex writes only what was changed from the default.
func plex(dir *os.Root, _ string) (out []Task) {
	var p struct {
		Attr []xml.Attr `xml:",any,attr"`
	}
	if xml.Unmarshal(file(dir, "Library/Application Support/Plex Media Server/Preferences.xml"), &p) != nil {
		return nil
	}
	num := func(name string) int {
		for _, a := range p.Attr {
			if n, err := strconv.Atoi(a.Value); err == nil && a.Name.Local == name && n >= 0 {
				return n
			}
		}
		return -1
	}
	if from, to := num("ButlerStartHour"), num("ButlerEndHour"); from >= 0 && to >= 0 {
		if a, b := clock(from*60), clock(to*60); a != "" && b != "" {
			out = append(out, Task{Name: "Butler", At: a, To: b, Days: 1})
		}
	}
	if num("ScheduledLibraryUpdatesEnabled") == 1 {
		if s := num("ScheduledLibraryUpdateInterval"); s >= 60 {
			out = append(out, Task{Name: "LibraryScan", Every: s / 60})
		}
	}
	return out
}

// Bazarr's settings are YAML, of which sections with plain values are enough here.
func bazarr(dir *os.Root, _ string) (out []Task) {
	kv, section := map[string]string{}, ""
	for _, l := range strings.Split(string(file(dir, "config/config.yaml")), "\n") {
		k, v, ok := strings.Cut(strings.TrimRight(l, " \r"), ":")
		switch {
		case !ok || strings.HasPrefix(k, "#"):
		case !strings.HasPrefix(k, " "):
			section = k
		case strings.HasPrefix(k, "  ") && !strings.HasPrefix(k, "   "):
			kv[section+"."+k[2:]] = strings.Trim(strings.TrimSpace(v), `'"`)
		}
	}
	for _, s := range []string{"sonarr", "radarr"} {
		if !strings.EqualFold(kv["general.use_"+s], "true") {
			continue
		}
		h, err := strconv.Atoi(kv[s+".full_update_hour"])
		days := map[string]int{"Daily": 1, "Weekly": 7}[kv[s+".full_update"]]
		if at := clock(h * 60); err == nil && days > 0 && at != "" {
			out = append(out, Task{Name: "DiskIndex." + s, At: at, Days: days})
		} else if kv[s+".full_update"] == "Manually" {
			out = append(out, Task{Name: "DiskIndex." + s})
		}
	}
	return out
}

// arr reads the database of Sonarr and its relatives with the sqlite3 of Unraid, as the user nobody: the file comes from
// a container, and root should not be the one to parse it.
func arr(db string) reader {
	return func(dir *os.Root, base string) (out []Task) {
		if fi, err := dir.Lstat(db); err != nil || !fi.Mode().IsRegular() {
			return nil
		}
		// Only while the app has it open: else sqlite3 would leave files of its own beside it, which the app cannot write.
		if fi, err := dir.Lstat(db + "-shm"); err != nil || !fi.Mode().IsRegular() {
			return nil
		}
		type run struct {
			start, end float64
			sched      bool // 2; the others say little: 1 is a click as well as a request of another program
		}
		last := map[string][]run{}
		// The commands of the last hours, oldest first. Those that run every few minutes would fill the list.
		for _, f := range query(base+"/"+db, `select Name,StartedAt,EndedAt,Trigger from (select * from Commands where StartedAt is not null and EndedAt is not null and Name not in `+
			`('RefreshMonitoredDownloads','ProcessMonitoredDownloads','MessagingCleanup','ClearExpiredCache','ImportListSync','RssSync') order by Id desc limit 40) order by Id`) {
			if len(f) == 4 && taskName.MatchString(f[0]) {
				last[f[0]] = append(last[f[0]], run{unix(f[1]), unix(f[2]), f[3] == "2"})
			}
		}
		for _, f := range query(base+"/"+db, `select TypeName,Interval,LastStartTime,LastExecution from ScheduledTasks limit 100`) {
			if len(f) != 4 || !taskName.MatchString(f[0]) {
				continue
			}
			name := strings.TrimSuffix(f[0][strings.LastIndex(f[0], ".")+1:], "Command")
			t := Task{Name: name, Start: unix(f[2]), End: unix(f[3])}
			t.Every, _ = strconv.Atoi(f[1])
			if last[name] == nil {
				out = append(out, t)
			}
			for _, r := range last[name] {
				t.Start, t.End, t.Sched = r.start, r.end, r.sched
				out = append(out, t)
			}
			delete(last, name)
		}
		names := make([]string, 0, len(last))
		for n := range last {
			names = append(names, n)
		}
		slices.Sort(names)
		for _, n := range names {
			for _, r := range last[n] {
				out = append(out, Task{Name: n, Start: r.start, End: r.end, Sched: r.sched})
			}
		}
		return out
	}
}

const nobody = 99

// A variable for the tests.
var query = func(db, sql string) (out [][]string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/sqlite3", "-batch", "-safe", "-readonly", "-noheader", "-list", "-separator", "|", db, sql)
	cmd.Env, cmd.Dir = []string{"HOME=/nonexistent", "PATH=/usr/bin:/bin"}, "/" // no settings file of somebody's
	asNobody(cmd)
	b, err := cmd.Output()
	if err != nil || len(b) > maxFile {
		return nil
	}
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		out = append(out, strings.Split(l, "|"))
	}
	return out
}
