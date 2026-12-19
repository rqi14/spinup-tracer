package attrib

import (
	"os"
	"syscall"
)

// devInoOf is a variable so tests can fake it on any OS.
var devInoOf = func(fi os.FileInfo) (uint32, uint64, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, false
	}
	return kernelDev(uint64(st.Dev)), uint64(st.Ino), true
}
