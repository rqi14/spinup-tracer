//go:build !linux

package monitor

func cpuSeconds() float64 { return 0 }

func rssKB() int64 { return 0 }
