package monitor

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// The plain-text forms (format=text) are one record per line, stable and cheap to read or grep.

const timeFmt = "2006-01-02 15:04:05"

func (m *Monitor) ts(t float64) string { return time.Unix(int64(t), 0).In(m.loc).Format(timeFmt) }

// putf is Fprintf for text that ends up on a terminal: a file or command name can hold escape sequences, which would
// be carried out there, or a line break, which would look like another record.
func putf(b *strings.Builder, format string, a ...any) {
	for i, x := range a {
		if s, ok := x.(string); ok {
			a[i] = strings.Map(func(r rune) rune {
				if unicode.IsControl(r) {
					return ' '
				} else if unicode.Is(unicode.Cf, r) { // invisible: text hidden in a name must not get past who reads this
					return '\uFFFD'
				}
				return r
			}, s)
		}
	}
	fmt.Fprintf(b, format, a...)
}

func duration(secs float64) string {
	s := int(secs + 0.5)
	switch {
	case s >= 3600:
		return fmt.Sprintf("%dh%02dm", s/3600, s%3600/60)
	case s >= 60:
		return fmt.Sprintf("%dm%02ds", s/60, s%60)
	}
	return fmt.Sprintf("%ds", s)
}

// textState: one line per disk, then a tracing line.
func (m *Monitor) textState(st map[string]any) string {
	var b strings.Builder
	disks := st["disks"].(map[string]diskState)
	names := make([]string, 0, len(disks))
	for n := range disks {
		names = append(names, n)
	}
	sortDisks(names)
	for _, n := range names {
		d := disks[n]
		if d.Since != nil {
			putf(&b, "%s  %s  since %s", n, d.State, m.ts(*d.Since))
			if d.Idle != nil {
				putf(&b, "  idle %s", duration(*d.Idle))
			}
			if d.Delay != nil && *d.Delay == 0 {
				b.WriteString("  set to never spin down")
			} else if d.Delay != nil {
				putf(&b, "  spin-down delay %s", duration(float64(*d.Delay)))
			}
			if l := d.Last; l != nil {
				op := "read"
				if l.Write {
					op = "written"
				}
				who := l.Who
				who += whatRan(l.Programs)
				putf(&b, "  last %s by %s at %s%s", op, who, m.ts(l.T), ifs(l.File, ": "))
			}
			b.WriteByte('\n')
		} else {
			putf(&b, "%s  %s\n", n, d.State)
		}
	}
	ok := "not working"
	if st["trace_ok"].(bool) {
		ok = "ok"
	}
	mem := "?"
	if kb := st["rss_kb"].(int64); kb > 0 {
		mem = fmt.Sprintf("%d MB", (kb+512)/1024)
	}
	putf(&b, "tracing  %s  lag %.1fs  events %s/s  cpu %.1f%% (60s)  mem %s  lost %d", ok, st["trace_lag_s"].(float64),
		strings.TrimSuffix(strconv.FormatFloat(st["events_per_s"].(float64), 'f', 1, 64), ".0"), st["cpu_pct"].(float64), mem, st["lost_events"].(uint64))
	if why, _ := st["isolation"].(string); why != "" {
		putf(&b, "  less isolated: %s", why)
	}
	if at, _ := st["lost_at"].(float64); at > 0 {
		putf(&b, " (last %s)", m.ts(at))
	}
	if st["paused"].(bool) {
		putf(&b, "  paused until %s", m.ts(*st["paused_until"].(*float64)))
	}
	return b.String() + "\n"
}

// textWakes: `#<id>  <time>  <disk>  <cause as in Top causes> | <summary>`, plus indented evidence lines when verbose.
func (m *Monitor) textWakes(ws []Wake, verbose bool) string {
	var b strings.Builder
	for _, w := range ws {
		putf(&b, "#%d  %s  %s  ", w.ID, m.ts(w.T), w.Disk)
		who, programs, summary := w.words()
		who += whatRan(programs)
		if who != "" {
			putf(&b, "%s | ", who)
		}
		putf(&b, "%s", summary)
		if w.Note != nil {
			putf(&b, "  [note: %s]", *w.Note)
		}
		b.WriteByte('\n')
		if verbose {
			b.WriteString(detail(w))
		}
	}
	if len(ws) == 0 {
		return "no wake-ups\n"
	}
	return b.String()
}

func detail(w Wake) string {
	at := w.decoded()
	if at == nil {
		return ""
	}
	var b strings.Builder
	line := func(format string, a ...any) { putf(&b, "    "+format+"\n", a...) }
	putf(&b, "    reads %d, writes %d\n", w.Reads, w.Writes)
	if t := at.Trigger; t != nil {
		line("trigger: pid %d %s via %s", t.Proc.PID, ran(t.Proc.Comm, t.Proc.Container, t.Proc.Remote), t.Via)
		if t.Proc.Cmd != "" {
			line("cmd: %s", t.Proc.Cmd)
		}
		if len(t.Proc.Parents) > 0 {
			line("started by: %s", strings.Join(t.Proc.Parents, " ← "))
		}
	}
	for i, c := range at.Clients {
		if i == 3 {
			line("... %d more processes", len(at.Clients)-3)
			break
		}
		line("process: %s via %s, %d requests, %d KB read, %d KB written", ran(c.Proc, c.Container, c.Remote), c.Via, c.N, c.ReadKB, c.WriteKB)
	}
	files := filesOf(w.Disk, at)
	for i, f := range files {
		if i == 6 {
			line("... %d more files", len(files)-i)
			break
		}
		line("file: %s (%s)", f.Text, f.Tag)
	}
	for i, d := range at.Dirtiers {
		if i == 5 {
			break
		}
		line("dirtied by: %s%s, %d", ran(d.Proc, d.Container, d.Remote), ifs(strings.Join(d.Parents, " ← "), ", started by "), d.N)
	}
	for i, e := range at.Execs {
		if i == 6 {
			break
		}
		bg := ""
		if e.Background {
			bg = " (also runs regularly)"
		}
		line("started: %s%s%s", ran(e.Exe, e.Container, ""), ifs(strings.Join(e.Parents, " ← "), ", started by "), bg)
	}
	return b.String()
}

func ifs(s, prefix string) string {
	if s == "" {
		return ""
	}
	return prefix + s
}

// textCulprits: `<who>  kept awake 12.5h (3.0h alone)  woke 7x  disks: a=5 b=2  hours: 03(4) 04(1)  last: <time>  e.g. #<id>`,
// then an indented line per way it woke a disk when there are several.
func (m *Monitor) textCulprits(cs []Culprit) string {
	if len(cs) == 0 {
		return "nothing recorded in this period\n"
	}
	var b strings.Builder
	for _, c := range cs {
		disks := make([]string, 0, len(c.PerDisk))
		for d, n := range c.PerDisk {
			disks = append(disks, fmt.Sprintf("%s=%d", d, n))
		}
		sortDisks(disks)
		var hrs []string
		for h, n := range c.Hours {
			if n > 0 {
				hrs = append(hrs, fmt.Sprintf("%02d(%d)", h, n))
			}
		}
		if c.Estimated {
			putf(&b, "%s  kept awake about %.1fh  woke %dx", c.Who, c.AwakeH, c.Count)
		} else {
			putf(&b, "%s  kept awake %.1fh (%.1fh alone)  woke %dx", c.Who, c.AwakeH, c.AloneH, c.Count)
		}
		guessed := 0
		for _, p := range c.Parts {
			if p.Kind == "no-io" {
				guessed += p.Count
			}
		}
		if guessed > 0 {
			putf(&b, " (%d guessed)", guessed)
		}
		if c.Count > 0 {
			putf(&b, "  disks: %s  hours: %s  last: %s  e.g. #%d",
				strings.Join(disks, " "), strings.Join(hrs, " "), m.ts(c.Last), c.Example.ID)
		}
		if c.Every > 0 {
			putf(&b, "  about every %s", duration(float64(c.Every/60*60)))
		}
		if len(c.Programs) > 0 {
			putf(&b, "  programs: %s", strings.Join(c.Programs, ", "))
		}
		if len(c.Remotes) > 0 {
			putf(&b, "  from: %s", strings.Join(c.Remotes, ", "))
		}
		b.WriteByte('\n')
		for i, p := range c.Parts {
			if i == 5 {
				putf(&b, "    (+%d more)\n", len(c.Parts)-i)
				break
			}
			putf(&b, "    %dx  %s  [%s]  e.g. #%d\n", p.Count, p.Who, p.Kind, p.Example.ID)
		}
	}
	return b.String()
}

// textStats: one line per disk and day.
func textStats(st map[string]map[string]DayStats) string {
	var b strings.Builder
	disks := make([]string, 0, len(st))
	for d := range st {
		disks = append(disks, d)
	}
	sortDisks(disks)
	for _, d := range disks {
		days := make([]string, 0, len(st[d]))
		for day := range st[d] {
			days = append(days, day)
		}
		sort.Strings(days)
		for _, day := range days {
			s := st[d][day]
			pct := "-"
			if s.AsleepPct != nil {
				pct = fmt.Sprintf("%d%%", *s.AsleepPct)
			}
			long := "-"
			if s.LongestSleepMin > 0 {
				long = duration(s.LongestSleepMin * 60)
			}
			putf(&b, "%s  %s  asleep %s  wakes %d  sleeps %d  longest sleep begun that day %s\n", d, day, pct, s.Wakes, s.Sleeps, long)
		}
	}
	if b.Len() == 0 {
		return "no data\n"
	}
	return b.String()
}

// textTimeline: one line per segment, `disk1  asleep  2026-01-02 01:10:00 → 03:40:12  (2h30m)`.
func (m *Monitor) textTimeline(tl TimelineResult) string {
	var b strings.Builder
	names := make([]string, 0, len(tl.Disks))
	for n := range tl.Disks {
		names = append(names, n)
	}
	sortDisks(names)
	for _, n := range names {
		for _, s := range tl.Disks[n].Segments {
			a, z := m.ts(s.T0), m.ts(s.T1)
			if a[:10] == z[:10] {
				z = z[11:]
			}
			putf(&b, "%s  %s  %s → %s  (%s)\n", n, s.State, a, z, duration(s.T1-s.T0))
		}
	}
	return b.String()
}

// whatRan is what stands behind a title, with the word: "Container backup cat" would read as a name.
func whatRan(programs []string) string {
	switch len(programs) {
	case 0:
		return ""
	case 1:
		return " (program: " + programs[0] + ")"
	}
	return " (programs: " + strings.Join(programs, ", ") + ")"
}
