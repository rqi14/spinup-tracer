//go:build !linux

package monitor

func poolMounted(string) error { return nil }
