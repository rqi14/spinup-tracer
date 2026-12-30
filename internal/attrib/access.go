// Package attrib answers "which process is behind this disk access".
package attrib

// Proc identifies who did something, resolved at event time (the process may be gone a moment later).
type Proc struct {
	PID       int    `json:"pid"`
	Comm      string `json:"proc"`
	Cmd       string `json:"cmd,omitempty"`       // command line, truncated to 200 chars
	Container string `json:"container,omitempty"` // docker container name, or "vm:<name>" for a libvirt guest; "" = host
	Kernel    bool   `json:"kernel,omitempty"`    // kernel thread (kworker, xfsaild, ...)
	// Parents is the chain of ancestors, nearest first, as command lines (or the exec'd file name when the
	// ancestor is already gone), at most 8 entries, stopping before pid 1 and before a container's runtime shim.
	// This is what tells a user WHICH script or cron job ran the `find` that woke the disk.
	Parents []string `json:"parents,omitempty"`
	// Remote is where the work came from over the network: "alice@laptop (192.0.2.7)" for an smbd session
	// (filled in when a wake-up is finalized, never per event: it needs an external command) or
	// "ssh root from 192.0.2.9" when an ancestor is an sshd session (found from /proc when the process is looked up).
	Remote string `json:"remote,omitempty"`
}

// Resolver looks a task up. Implementations must never touch array disks (only /proc, docker.sock).
type Resolver interface {
	// Lookup resolves a tid/pid. comm is the name from the trace line, used when /proc/<tid> is already gone.
	Lookup(tid int, comm string) Proc
	// NoteExec is called for every exec event so short-lived processes are known before they exit.
	NoteExec(pid int, exe string)
	// NoteArgs is called before NoteExec with the arguments of the program, as in /proc/<pid>/cmdline.
	NoteArgs(pid int, args string)
	// NoteFork is called for every fork event (threads included), so ancestry survives short-lived processes.
	NoteFork(parent, child int, childComm string)
}

// Access is one attributed touch of a tracked device.
type Access struct {
	T     float64 `json:"t"` // unix seconds of the disk-side event (not of the request end)
	Dev   uint32  `json:"dev"`
	Disk  bool    `json:"disk"`  // true: a bio was queued to the device (this is what spins a disk up). false: only page cache / journal was dirtied; the device gets written later by a kernel thread
	Write bool    `json:"write"` //
	Meta  bool    `json:"meta"`  // metadata (no file-data event seen for it)
	Bytes int64   `json:"bytes"`
	Ino   uint64  `json:"ino,omitempty"`
	FS    uint32  `json:"-"`              // ZFS: the device number of the dataset Ino belongs to
	Then  string  `json:"then,omitempty"` // ZFS: the file the same process read after an object without a name
	Path  string  `json:"path,omitempty"` // best effort, resolved from an open fd; never by walking the disk
	Name  string  `json:"name,omitempty"` // metadata access: last file name looked up on the device during this request
	Proc  Proc    `json:"who"`
	Via   string  `json:"via"`          // "fuse" (through a FUSE server such as shfs; Proc is the real client), "direct" (Proc did the I/O itself), "kernel" (writeback/journal thread; see dirtiers)
	Op    int     `json:"op,omitempty"` // fuse opcode of the request, when Via == "fuse"
	N     int     `json:"n,omitempty"`  // how many accesses were folded into this record by the consumer; 0 means 1
}

// ExecRec is a process start worth remembering (used for wakes without any I/O, e.g. smartctl/hdparm).
type ExecRec struct {
	T    float64 `json:"t"`
	Exe  string  `json:"exe"`
	Proc Proc    `json:"who"`
}
