package attrib

// Ops is what the resolver needs root for. The daemon's worker has no root and asks the helper process (see
// internal/helper); without one the resolver does it by itself. The arguments are numbers; mount, a path that is only
// compared with others; and the paths of Inodes.
type Ops interface {
	// OpenFile finds the path of (dev, ino) among the open files of a task.
	OpenFile(tid int, dev uint32, ino uint64, mount string) string
	// Inodes returns the inode number of each path, 0 if unknown. It answers from the kernel's memory only and never
	// waits for a disk; a path that is not a plain one below /mnt is not looked at.
	Inodes(paths []string) []uint64
	// ReadDir finds the directory a task is reading, see DirOf.
	ReadDir(tid int, dev uint32, mount string) string
	// SSHAddr finds the client address of an ssh session or Samba process.
	SSHAddr(pid, ppid int) string
	// DockerNames returns container id -> name, nil on failure.
	DockerNames() map[string]string
}

// UseOps makes the resolver ask somebody else for what needs root. Call it before use.
func (r *ProcResolver) UseOps(o Ops) { r.ops = o }

// LocalOps does the work in this process.
func (r *ProcResolver) LocalOps() Ops { return localOps{r} }

type localOps struct{ r *ProcResolver }

func (o localOps) OpenFile(tid int, dev uint32, ino uint64, mount string) string {
	return o.r.scanFDs(tid, dev, ino, mount)
}
func (o localOps) Inodes(paths []string) []uint64 { return inodes(paths) }
func (o localOps) ReadDir(tid int, dev uint32, mount string) string {
	return o.r.scanDirs(tid, dev, mount)
}
func (o localOps) SSHAddr(pid, ppid int) string   { return o.r.sshClientAddr(pid, ppid) }
func (o localOps) DockerNames() map[string]string { return o.r.fetchNames() }
