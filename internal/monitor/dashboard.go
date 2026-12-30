package monitor

import (
	"fmt"
	"math"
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
