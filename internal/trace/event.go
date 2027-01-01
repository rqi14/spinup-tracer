// Package trace turns kernel tracefs text lines into Events and owns the tracefs instance.
package trace

// Kind is the type of a trace event we care about.
type Kind uint8

const (
	KindBlock     Kind = iota + 1 // block:block_bio_queue — a bio really queued to a tracked device
	KindXfsRead                   // xfs:xfs_file_buffered_read / xfs_file_direct_read; btrfs: filemap:mm_filemap_get_pages
	KindXfsWrite                  // xfs:xfs_file_buffered_write / xfs_file_direct_write (page cache dirtied; disk not necessarily touched yet); btrfs: writeback:writeback_mark_inode_dirty
	KindXfsMeta                   // xfs:xfs_trans_commit — metadata dirtied (journal write will follow later from a kernel thread)
	KindFuseSend                  // fuse:fuse_request_send — emitted in the CLIENT task's context
	KindFuseEnd                   // fuse:fuse_request_end — emitted in the FUSE SERVER thread (e.g. shfs) that answered the request
	KindExec                      // sched:sched_process_exec
	KindFork                      // sched:sched_process_fork — also fires for new threads; emitted in the parent
	KindArgs                      // our own probe — the arguments of a program that is about to start; comes right before its KindExec
	KindOpen                      // our own probe — a file on a tracked disk is about to be opened under this full path
	KindGone                      // our own probes — a file or folder on a tracked disk is about to be deleted or renamed, with its full path
	KindXfsLookup                 // xfs:xfs_lookup — a name looked up in a directory on a tracked device (dcache miss only)
	KindNFS                       // sunrpc:svc_process — an nfsd thread starts on the request of a client

	kindFuseQueue // our own probes, see fusePair; never delivered
	kindFuseDone
	kindZfsRead // likewise, see zfsReads
)

// Event is one parsed trace line. Fields not relevant to a Kind are zero.
type Event struct {
	T    float64 // unix seconds (Session converts from CLOCK_BOOTTIME; ParseLine alone returns boot-clock seconds)
	Kind Kind
	TID  int    // task (thread) id that emitted the event
	Comm string // task comm as printed by the kernel; may be "<...>" when the comm cache missed

	Dev   uint32 // Block/Xfs*: kernel dev_t, major<<20 | minor
	Write bool   // Block: rwbs contains 'W'. (Xfs kinds: implied by Kind)
	Bytes int64  // Block: nr_sectors*512. XfsRead/XfsWrite: byte count. Fuse*: message length including its headers, 0 if unknown
	Ino   uint64 // XfsRead/XfsWrite; Block on ZFS: the file it is for, 0 if unknown
	FS    uint32 // where Ino belongs, when that is not Dev: the device number of a ZFS dataset

	Conn uint32 // Fuse*: connection id
	Req  uint64 // Fuse*: request unique id — FuseSend and FuseEnd of the same request share (Conn, Req)
	Op   int    // FuseSend: opcode (1 LOOKUP, 3 GETATTR, 14 OPEN, 15 READ, 16 WRITE, 28 READDIR, 44 READDIRPLUS ...)

	Exe     string // Exec: filename=
	ExecPID int    // Exec, Args: pid= (falls back to TID)
	Args    string // Args: the first arguments, each followed by a NUL, like /proc/<pid>/cmdline. Not masked

	PPID      int    // Fork: parent pid
	ChildPID  int    // Fork: child pid (a tid when a thread was created)
	ChildComm string // Fork: child comm
	Name      string // XfsLookup: the name looked up; Ino is the directory's inode. Open, Gone: the path. NFS: the address of the client
}

// MkDev builds the kernel-internal dev_t used in trace filters and Event.Dev.
func MkDev(major, minor uint32) uint32 { return major<<20 | minor }
