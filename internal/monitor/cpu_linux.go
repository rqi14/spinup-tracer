package monitor

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"syscall"
)

// HelperPID is the other process of the daemon (see internal/helper), 0 if there is none: what it uses counts too.
var HelperPID int

func residentKB(pid string) int64 {
	b, err := os.ReadFile("/proc/" + pid + "/statm")
	if f := strings.Fields(string(b)); err == nil && len(f) > 1 {
		if n, err := strconv.ParseInt(f[1], 10, 64); err == nil {
			return n * int64(os.Getpagesize()) / 1024
		}
	}
	return 0
}

// rssKB is the resident memory of the daemon in KB, 0 if unknown.
func rssKB() int64 {
	n := residentKB("self")
	if HelperPID > 0 {
		n += residentKB(strconv.Itoa(HelperPID))
	}
	return n
}

// cpuSeconds is the CPU time of the daemon so far.
func cpuSeconds() float64 {
	var ru syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &ru) != nil {
		return 0
	}
	t := float64(ru.Utime.Sec+ru.Stime.Sec) + float64(ru.Utime.Usec+ru.Stime.Usec)/1e6
	if HelperPID > 0 {
		b, _ := os.ReadFile("/proc/" + strconv.Itoa(HelperPID) + "/stat")
		if f := strings.Fields(string(b[bytes.LastIndexByte(b, ')')+1:])); len(f) > 12 { // utime and stime, in 1/100 s
			u, _ := strconv.ParseFloat(f[11], 64)
			s, _ := strconv.ParseFloat(f[12], 64)
			t += (u + s) / 100
		}
	}
	return t
}
