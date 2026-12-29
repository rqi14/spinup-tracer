//go:build !linux

package monitor

var HelperPID int

func cpuSeconds() float64 { return 0 }

func rssKB() int64 { return 0 }
