package monitor

import (
	"strconv"
	"strings"
)

// The daemon reports its own cost: CPU and event rate over the last ~60 s, from a small ring filled by the
// existing 2-second tick (no extra timer), and resident memory read only when the state is requested.

const usageSamples = 31 // 60 s of 2-second ticks plus the starting point

type usageSample struct {
	t, cpu float64
	events int64
}

type usageRing struct {
	s [usageSamples]usageSample
	n int // number of valid samples
	i int // next slot to write
}

// add records a sample. A counter that went backwards (restart of the counting, clock step) invalidates
// the history: rates across such a gap would be nonsense, so start over from this sample.
func (r *usageRing) add(x usageSample) {
	if last, ok := r.newest(); ok && (x.cpu < last.cpu || x.events < last.events || x.t <= last.t) {
		r.n, r.i = 0, 0
	}
	r.s[r.i] = x
	r.i = (r.i + 1) % usageSamples
	r.n = min(r.n+1, usageSamples)
}

func (r *usageRing) newest() (usageSample, bool) {
	if r.n == 0 {
		return usageSample{}, false
	}
	return r.s[(r.i+usageSamples-1)%usageSamples], true
}

// rates returns CPU use as a percentage of one core and trace events per second between the oldest and the
// newest sample. Right after start the window is shorter than 60 s; with fewer than two samples both are 0.
func (r *usageRing) rates() (cpuPct, perSec float64) {
	if r.n < 2 {
		return 0, 0
	}
	a, b := r.s[(r.i+usageSamples-r.n)%usageSamples], r.s[(r.i+usageSamples-1)%usageSamples]
	dt := b.t - a.t
	if dt <= 0 {
		return 0, 0
	}
	return 100 * (b.cpu - a.cpu) / dt, float64(b.events-a.events) / dt
}

// parseStatm returns the resident set size in KB from the text of /proc/self/statm ("size resident shared ...", pages).
func parseStatm(s string, pageSize int) int64 {
	f := strings.Fields(s)
	if len(f) < 2 {
		return 0
	}
	pages, err := strconv.ParseInt(f[1], 10, 64)
	if err != nil || pages < 0 {
		return 0
	}
	return pages * int64(pageSize) / 1024
}

// SetLostEvents records how many events the kernel's trace buffer has dropped so far (cumulative).
func (m *Monitor) SetLostEvents(n uint64) {
	m.mu.Lock()
	if n > m.lost {
		m.lostAt = m.clock()
	}
	m.lost = max(m.lost, n) // it only grows, also when the count of one CPU could not be read
	m.mu.Unlock()
}

// sampleUsage is called from Tick.
func (m *Monitor) sampleUsage() {
	cpu := cpuSeconds()
	m.mu.Lock()
	m.usage.add(usageSample{m.clock(), cpu, m.events})
	m.mu.Unlock()
}
