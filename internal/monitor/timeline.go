package monitor

import "sort"

type Segment struct {
	T0    float64 `json:"t0"`
	T1    float64 `json:"t1"`
	State string  `json:"state"` // "awake" | "idle" (awake, but not used) | "asleep" | "unknown"
}

type TimelineWake struct {
	ID      int     `json:"id"`
	T       float64 `json:"t"`
	Summary string  `json:"summary"`
}

type DiskTimeline struct {
	Segments []Segment      `json:"segments"`
	Wakes    []TimelineWake `json:"wakes"`
}

type TimelineResult struct {
	From  float64                 `json:"from"`
	To    float64                 `json:"to"`
	Disks map[string]DiskTimeline `json:"disks"`
}

// Timeline builds, per disk, the awake/asleep/unknown segments of the last `hours` hours from the stored
// transitions. Time the daemon did not observe is "unknown", never guessed: before the first known
// transition, and the gap between the last time a previous run saw the disk (GapFrom) and the baseline
// record of the next run (the same rule ComputeStats uses).
func Timeline(trs []Transition, wakes []Wake, idles []Idle, names []string, now float64, hours int) TimelineResult {
	from := now - float64(hours)*3600
	res := TimelineResult{From: from, To: now, Disks: map[string]DiskTimeline{}}
	for _, name := range names {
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
				nx := list[i+1]
				end = nx.T
				if nx.Base {
					gf := nx.GapFrom
					if gf == 0 {
						gf = tr.T
					}
					end = min(max(gf, tr.T), nx.T)
				}
			}
			put(tr.T, end, tr.To)
			if i+1 < len(list) && end < list[i+1].T {
				put(end, list[i+1].T, "unknown")
			}
		}
		dt := DiskTimeline{Segments: splitIdle(segs, idles, name), Wakes: []TimelineWake{}}
		if dt.Segments == nil {
			dt.Segments = []Segment{}
		}
		for _, w := range wakes {
			if w.Disk == name && w.T >= from && w.T <= now {
				dt.Wakes = append(dt.Wakes, TimelineWake{w.ID, w.T, wakeSummary(w)})
			}
		}
		res.Disks[name] = dt
	}
	return res
}

// splitIdle cuts the idle stretches of one disk (oldest first, not overlapping) out of its awake segments.
func splitIdle(segs []Segment, idles []Idle, name string) []Segment {
	var out []Segment
	for _, s := range segs {
		if s.State == "awake" {
			for _, i := range idles {
				t0, t1 := max(i.T0, s.T0), min(i.T1, s.T1)
				if i.Disk != name || t1 <= t0 {
					continue
				}
				if t0 > s.T0 {
					out = append(out, Segment{s.T0, t0, "awake"})
				}
				out = append(out, Segment{t0, t1, "idle"})
				s.T0 = t1
			}
			if s.T0 >= s.T1 {
				continue
			}
		}
		out = append(out, s)
	}
	return out
}
