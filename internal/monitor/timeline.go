package monitor

import "sort"

type Segment struct {
	T0    float64 `json:"t0"`
	T1    float64 `json:"t1"`
	State string  `json:"state"` // "awake" | "asleep" | "unknown"
}

type TimelineWake struct {
	ID      int     `json:"id"`
	T       float64 `json:"t"`
	Who     string  `json:"who"` // see cause.short
	Summary string  `json:"summary"`
}

type DiskTimeline struct {
	Segments []Segment      `json:"segments"`
	Wakes    []TimelineWake `json:"wakes"`
	Busy     *TimelineBusy  `json:"busy,omitempty"`  // absent when nothing is known, e.g. for pool disks
	Slept    float64        `json:"slept_s"`         // seconds asleep
	Seen     float64        `json:"seen_s"`          // seconds asleep or awake, so without the time not observed
	Usual    *float64       `json:"usual,omitempty"` // share of the time asleep in the 7 days before, or as long as the timeline is
}

// TimelineBusy says how much of the awake time the disk was read or written, per step.
type TimelineBusy struct {
	From float64 `json:"from"`
	Step int     `json:"step"` // seconds
	Pct  []int   `json:"pct"`  // 0..100, -1 = asleep or not known
}

type TimelineResult struct {
	From  float64                 `json:"from"`
	To    float64                 `json:"to"`
	Disks map[string]DiskTimeline `json:"disks"`
}

// restartSecs: a restart (update, changed settings) takes a second or two. A disk that is in the same state before and
// after such a short gap was in it all along: it cannot stop and start again, or be started and stopped, that fast.
const restartSecs = 15

// until tells how long the state that tr began was seen, nx being the next record of the same disk.
func (tr Transition) until(nx Transition) float64 {
	if !nx.Base {
		return nx.T
	}
	gf := nx.GapFrom
	if gf == 0 {
		gf = tr.T
	}
	end := min(max(gf, tr.T), nx.T)
	if nx.To == tr.To && nx.T-end <= restartSecs {
		return nx.T
	}
	return end
}

// segments lists when one disk was awake, asleep or not observed between from and now, see Timeline.
func segments(trs []Transition, name string, from, now float64) []Segment {
	var list []Transition
	for _, tr := range trs {
		if tr.Disk == name {
			list = append(list, tr)
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].T < list[j].T })
	var segs []Segment
	put := func(t0, t1 float64, state string) {
		t0, t1 = max(t0, from), min(t1, now)
		if t1 <= t0 {
			return
		}
		if n := len(segs); n > 0 && segs[n-1].State == state && segs[n-1].T1 == t0 {
			segs[n-1].T1 = t1
			return
		}
		segs = append(segs, Segment{t0, t1, state})
	}
	if len(list) == 0 {
		put(from, now, "unknown")
	} else {
		put(from, list[0].T, "unknown")
	}
	for i, tr := range list {
		end := now
		if i+1 < len(list) {
			end = tr.until(list[i+1])
		}
		put(tr.T, end, tr.To)
		if i+1 < len(list) && end < list[i+1].T {
			put(end, list[i+1].T, "unknown")
		}
	}
	return segs
}

// slept adds up the time asleep, and the time the state was known.
func slept(segs []Segment) (asleep, seen float64) {
	for _, s := range segs {
		switch s.State {
		case "asleep":
			asleep += s.T1 - s.T0
			seen += s.T1 - s.T0
		case "awake":
			seen += s.T1 - s.T0
		}
	}
	return asleep, seen
}

const (
	usualSecs = 7 * 86400.0
	usualSeen = 0.9 // of that time has to be known: a day or two say nothing about what is usual
)

// Timeline builds, per disk, the awake/asleep/unknown segments of the last `hours` hours from the stored
// transitions. Time the daemon did not observe is "unknown", never guessed: before the first known
// transition, and the gap between the last time a previous run saw the disk (GapFrom) and the baseline
// record of the next run (the same rule ComputeStats uses), unless it is as short as a restart.
func Timeline(trs []Transition, wakes []Wake, busy map[string]*BusyLog, names []string, now float64, hours int) TimelineResult {
	from := now - float64(hours)*3600
	res := TimelineResult{From: from, To: now, Disks: map[string]DiskTimeline{}}
	for _, name := range names {
		dt := DiskTimeline{Segments: segments(trs, name, from, now), Wakes: []TimelineWake{}}
		if dt.Segments == nil {
			dt.Segments = []Segment{}
		}
		dt.Slept, dt.Seen = slept(dt.Segments)
		before := max(usualSecs, now-from)
		if a, seen := slept(segments(trs, name, from-before, from)); seen >= usualSeen*before {
			a /= seen
			dt.Usual = &a
		}
		if l := busy[name]; l != nil {
			first := int64(from) / busyStep
			b := &TimelineBusy{From: float64(first * busyStep), Step: busyStep}
			for s := first; s <= int64(now)/busyStep; s++ {
				b.Pct = append(b.Pct, l.at(s))
			}
			dt.Busy = b
		}
		for _, w := range wakes {
			if w.Disk == name && w.T >= from && w.T <= now {
				who, _, summary := w.words()
				dt.Wakes = append(dt.Wakes, TimelineWake{w.ID, w.T, who, summary})
			}
		}
		res.Disks[name] = dt
	}
	return res
}
