//go:build !linux

package attrib

func cachedInode(string) uint64 { return 0 }
