package monitor

import (
	"os"
	"syscall"
)

// rssKB is the daemon's resident memory, read when the state is requested (never on the tick).
func rssKB() int64 {
	b, err := os.ReadFile("/proc/self/statm")
	if err != nil {
		return 0
	}
	return parseStatm(string(b), os.Getpagesize())
}

// cpuSeconds is this process's own user+system CPU time, reported in /api/state so power cost is visible.
func cpuSeconds() float64 {
	var ru syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &ru) != nil {
		return 0
	}
	tv := func(t syscall.Timeval) float64 { return float64(t.Sec) + float64(t.Usec)/1e6 }
	return tv(ru.Utime) + tv(ru.Stime)
}
