package attrib

import (
	"strconv"
	"syscall"
	"unsafe"
)

const (
	sysOpenat2     = 437
	oPath          = 0x200000
	resolveNoLinks = 0x04
	resolveCached  = 0x20
	atFdcwd        = -100
)

// cachedInode returns the inode number of a file, 0 if unknown. RESOLVE_CACHED makes the kernel give up rather than read
// anything from a disk, and with O_PATH the file itself is not opened; what the kernel says about the descriptor in
// /proc needs no file system either. A stat could wake a disk.
func cachedInode(p string) uint64 {
	b, err := syscall.BytePtrFromString(p)
	if err != nil {
		return 0
	}
	how := struct{ flags, mode, resolve uint64 }{oPath | syscall.O_CLOEXEC | syscall.O_NOFOLLOW, 0, resolveCached | resolveNoLinks}
	cwd := atFdcwd
	fd, _, e := syscall.Syscall6(sysOpenat2, uintptr(cwd), uintptr(unsafe.Pointer(b)), uintptr(unsafe.Pointer(&how)), unsafe.Sizeof(how), 0, 0)
	if e != 0 {
		return 0
	}
	defer syscall.Close(int(fd))
	n, _ := strconv.ParseUint(readFdinfo("/proc/self/fdinfo/"+strconv.Itoa(int(fd))).ino, 10, 64)
	return n
}
