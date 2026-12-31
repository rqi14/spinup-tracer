package monitor

import "slices"

// How regularly a program comes back. A span joins everything that is closer together than the spin-down delay, so it does
// not tell; the beginnings of the latest visits do. They are kept in memory only: after a restart it takes a few visits.

const (
	visitGap   = 60 // seconds without an access: the next one begins a new visit
	visitsKept = 12
	visitsNeed = 7
)

type rhythm struct {
	last   int64
	starts []int64
}

func (r *rhythm) note(t int64) {
	if t-r.last >= visitGap {
		if len(r.starts) == visitsKept {
			r.starts = append(r.starts[:0], r.starts[1:]...)
		}
		r.starts = append(r.starts, t)
	}
	r.last = max(r.last, t)
}

// every returns the seconds from one visit to the next, 0 when they do not come at a regular interval.
func (r *rhythm) every() int64 {
	if len(r.starts) < visitsNeed {
		return 0
	}
	var gaps []int64
	for i, t := range r.starts[1:] {
		gaps = append(gaps, t-r.starts[i])
	}
	sorted := slices.Clone(gaps)
	slices.Sort(sorted)
	mid, near := sorted[len(sorted)/2], 0
	for _, g := range gaps {
		if d := g - mid; max(d, -d) <= max(30, mid/10) {
			near++
		}
	}
	if 5*near < 4*len(gaps) || mid < 120 { // closer together it is rather one program that is busy
		return 0
	}
	return mid
}
