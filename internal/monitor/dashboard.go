package monitor

import (
	"bytes"
	"fmt"
	"math"
	"strings"
	"time"
)

// Summary is what a dashboard on the network gets (Homepage and the like), see the README. Numbers and disk names
// only: no program, file, user or address.
type Summary struct {
	Hours     int           `json:"hours"`
	AsleepPct *int          `json:"asleep_pct"` // of the time that was observed, all disks together; null = nothing was
	UsualPct  *int          `json:"usual_pct"`  // null = not known for each disk
	ChangePP  *int          `json:"change_pp"`
	Wakes     int           `json:"wakes"`
	Asleep    int           `json:"disks_asleep"` // now
	Awake     int           `json:"disks_awake"`
	Total     int           `json:"disks_total"`
	LastWake  *string       `json:"last_wake"` // RFC 3339
	Disks     []DiskSummary `json:"disks"`
}

type DiskSummary struct {
	Name      string   `json:"name"`
	State     string   `json:"state"`
	AsleepPct *int     `json:"asleep_pct"`
	SleptH    *float64 `json:"slept_h"`
	Wakes     int      `json:"wakes"`
	Text      string   `json:"text"` // for dashboards that show one field per disk
}

// timeline builds the timeline of the named disks, or of all of them.
func (m *Monitor) timeline(names []string, hours int) TimelineResult {
	m.mu.Lock()
	if names == nil {
		names = append(names, m.order...)
	}
	trs := append([]Transition(nil), m.transitions...)
	ws := append([]Wake(nil), m.wakes...)
	now := m.clock()
	busy := m.busyLocked(now)
	m.mu.Unlock()
	return Timeline(trs, ws, busy, names, now, hours)
}

func pct(share float64) *int {
	n := int(math.Round(share * 100))
	return &n
}

// Summary counts like the tile on Unraid's dashboard: each disk weighs the same.
func (m *Monitor) Summary(hours int) Summary {
	tl := m.timeline(nil, hours)
	m.mu.Lock()
	order, state := append([]string(nil), m.order...), map[string]string{}
	for _, n := range order {
		state[n] = m.disks[n].state
	}
	m.mu.Unlock()

	s := Summary{Hours: hours, Total: len(order), Disks: []DiskSummary{}}
	var now, usual, last float64
	seen, known := 0, true
	for _, n := range order {
		d, st := tl.Disks[n], state[n]
		switch st {
		case "asleep":
			s.Asleep++
		case "awake":
			s.Awake++
		default:
			st = "unknown"
		}
		x := DiskSummary{Name: n, State: st, Wakes: len(d.Wakes), Text: st}
		s.Wakes += len(d.Wakes)
		for _, w := range d.Wakes {
			last = max(last, w.T)
		}
		if d.Seen > 0 {
			h := math.Round(d.Slept/360) / 10
			x.AsleepPct, x.SleptH = pct(d.Slept/d.Seen), &h
			x.Text = fmt.Sprintf("%s, slept %d%%", st, *x.AsleepPct)
			seen++
			now += d.Slept / d.Seen
			if d.Usual == nil {
				known = false
			} else {
				usual += *d.Usual
			}
		}
		s.Disks = append(s.Disks, x)
	}
	if seen > 0 {
		s.AsleepPct = pct(now / float64(seen))
		if known {
			s.UsualPct = pct(usual / float64(seen))
			c := *s.AsleepPct - *s.UsualPct
			s.ChangePP = &c
		}
	}
	if last > 0 {
		t := time.Unix(int64(last), 0).In(m.loc).Format(time.RFC3339)
		s.LastWake = &t
	}
	return s
}

// Widget is what the timeline for other dashboards is drawn from, see include/widget.js: the parts of /api/state and
// /api/timeline that hold no names of programs, files, users or addresses.
type Widget struct {
	State struct {
		Now     float64                `json:"now"`
		TraceOK bool                   `json:"trace_ok"`
		Paused  bool                   `json:"paused"`
		Disks   map[string]widgetState `json:"disks"`
	} `json:"state"`
	Timeline TimelineResult `json:"timeline"`
	TZ       string         `json:"tz"` // of the server; "" = not known
}

type widgetState struct {
	State string  `json:"state"`
	Since float64 `json:"since"` // 0 = not known
}

func (m *Monitor) Widget(hours int) Widget {
	w := Widget{Timeline: m.timeline(nil, hours)}
	for _, d := range w.Timeline.Disks {
		for i := range d.Wakes {
			d.Wakes[i] = TimelineWake{T: d.Wakes[i].T}
		}
		for i := range d.Segments { // a history file that somebody edited can have any text here
			if s := &d.Segments[i]; s.State != "awake" && s.State != "asleep" {
				s.State = "unknown"
			}
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.clock()
	w.State.Now, w.State.TraceOK, w.State.Paused, w.TZ = now, m.traceOK, now < m.pausedUntil, m.uses.tz
	w.State.Disks = map[string]widgetState{}
	for n, d := range m.disks {
		w.State.Disks[n] = widgetState{d.state, d.since}
	}
	return w
}

const maxGap = 60 // seconds without a tick; more were not observed: the server was suspended

// countLocked adds the time since the last call to the counters.
func (m *Monitor) countLocked(now float64) {
	dt := now - m.countAt
	m.countAt = now
	if dt <= 0 || dt > maxGap {
		return
	}
	for _, d := range m.disks {
		if d.state != "" {
			d.seenSecs += dt
		}
		if d.state == "asleep" {
			d.sleptSecs += dt
		}
	}
}

// Metrics is the answer to Prometheus, in its text format. Numbers and disk names only, like Summary.
func (m *Monitor) Metrics() []byte {
	m.mu.Lock()
	defer m.mu.Unlock()
	var b bytes.Buffer
	head := func(name, typ, help string) {
		fmt.Fprintf(&b, "# HELP spinuptracer_%s %s\n# TYPE spinuptracer_%s %s\n", name, help, name, typ)
	}
	bit := func(v bool) int {
		if v {
			return 1
		}
		return 0
	}
	label := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
	perDisk := func(name, typ, help string, value func(d *disk) any) {
		head(name, typ, help)
		for _, n := range m.order {
			if d := m.disks[n]; d.state != "" {
				fmt.Fprintf(&b, "spinuptracer_%s{disk=\"%s\"} %v\n", name, label.Replace(n), value(d))
			}
		}
	}
	perDisk("disk_asleep", "gauge", "1 = the disk is spun down, 0 = it is spinning.", func(d *disk) any { return bit(d.state == "asleep") })
	perDisk("disk_asleep_seconds_total", "counter", "Time the disk was seen asleep.", func(d *disk) any { return int64(d.sleptSecs) })
	perDisk("disk_observed_seconds_total", "counter", "Time the disk was seen asleep or awake.", func(d *disk) any { return int64(d.seenSecs) })
	head("disk_used_seconds_total", "counter", "Time with reads or writes. Array disks only.")
	for _, n := range m.order {
		if d := m.disks[n]; d.hasCtr {
			fmt.Fprintf(&b, "spinuptracer_disk_used_seconds_total{disk=\"%s\"} %d\n", label.Replace(n), int64(d.usedSecs))
		}
	}
	perDisk("disk_wakeups_total", "counter", "Wake-ups of the disk.", func(d *disk) any { return d.woke })
	head("tracing_ok", "gauge", "1 = the causes of wake-ups are being recorded.")
	fmt.Fprintf(&b, "spinuptracer_tracing_ok %d\n", bit(m.traceOK && m.clock() >= m.pausedUntil))
	head("lost_events_total", "counter", "Trace events the kernel dropped before they were read.")
	fmt.Fprintf(&b, "spinuptracer_lost_events_total %d\n", m.lost)
	return b.Bytes()
}
