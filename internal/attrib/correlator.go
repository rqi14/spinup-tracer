package attrib

import (
	"cmp"
	"slices"

	"spinuptracer/internal/trace"
)

const (
	pendingTimeout = 120.0 // one request can wake several disks in turn, each 8-15 s, before its FuseEnd arrives
	sendTimeout    = 120.0 // a send whose end never shows up
	idleThread     = 600.0 // forget server-thread state after this long without events
	lastFileWindow = 2.0   // direct reader: block event attaches to the file event this recent
	unknownComm    = "<...>"
	clockSlack     = 0.01   // the offset between the kernel's clock and ours is read again now and then, to 1/100 s
	maxPend        = 2000   // disk-side events kept per request: a FUSE request moves 1 MB at most
	maxSends       = 100000 // ends that never show up, when events are lost
)

type key struct {
	conn uint32
	req  uint64
}

// send is all we keep of a FuseSend: no /proc lookup happens until an access is emitted.
// tid 0 means "client unknown".
type send struct {
	tid  int
	comm string
	op   int
	t    float64
	len  int64
	from string // for an NFS thread: the client it works for
}

// diskEv is the part of a disk-side trace.Event needed for merging.
type diskEv struct {
	t     float64
	kind  trace.Kind
	dev   uint32
	ino   uint64
	fs    uint32
	write bool
	bytes int64
	name  string // KindXfsLookup
	path  string // of the file, if it was resolved
}

// thread is per FUSE server thread state.
type thread struct {
	pend    []diskEv // disk-side events waiting for the FuseEnd of the request being served
	firstT  float64
	lastAct float64
	// The last finished request: with events arriving out of order across CPUs, a disk-side event
	// stamped before that end can show up after it. It belongs to that request, not the next one.
	lastEnd  float64
	lastSend send
	hasLast  bool
	// Metadata through the user share names no file; while the disk spins up, the client's open
	// directory (found at Flush) is the best answer. Reset when the request ends.
	stalled  bool // a block event arrived while the device was asleep
	dirTried bool
	dirTID   int
	dir      string
}

func (th *thread) resetStall() { th.stalled, th.dirTried, th.dir = false, false, "" }

type lastFile struct {
	t   float64
	dev uint32
	ino uint64
}

// lastLook is a name a direct reader just looked up (dir inode + name): the block event that follows is its metadata read.
type lastLook struct {
	t    float64
	dev  uint32
	ino  uint64
	name string
}

type goneFile struct {
	t    float64
	path string
}

// removes: FUSE requests that delete or rename (UNLINK, RMDIR, RENAME, RENAME2).
func removes(op int) bool { return op >= 10 && op <= 12 || op == 45 }

type pathMemo struct {
	seq uint64
	p   string
	t   float64
}

type dirFinder interface {
	DirOf(tid int, dev uint32) string // dev 0: a directory under /mnt/user
}

type pathFinder interface {
	PathOf(serverTID int, dev uint32, ino uint64) string
}

type openNoter interface{ NoteOpen(path string) }

// Correlator turns raw trace events into attributed Accesses. Not safe for concurrent use.
type Correlator struct {
	r       Resolver
	pf      pathFinder // optional capability of r
	df      dirFinder  // likewise
	on      openNoter  // likewise
	sends   map[key]send
	servers map[int]*thread
	direct  map[int]lastFile // direct readers: the file their next block event belongs to
	looks   map[int]lastLook // direct readers: last name looked up
	gone    map[int]goneFile // by thread: what it deleted or renamed last
	seq     uint64
	paths   map[pathKey]pathMemo // eagerly resolved paths, see SetAsleep
	asleep  func(dev uint32) bool
	writes  func(dev uint32) bool // a write to dev wakes a disk
	naming  func(dev uint32, write bool, t float64) bool
	share   func(server, tid int, write, tracked bool, bytes int64)
	npend   int
	scratch []diskEv
	nfs     map[int]string // nfsd threads: the client whose request they work on
}

func New(r Resolver) *Correlator {
	c := &Correlator{
		r:       r,
		sends:   make(map[key]send, 1024),
		servers: make(map[int]*thread),
		direct:  make(map[int]lastFile),
		looks:   make(map[int]lastLook),
		gone:    make(map[int]goneFile),
		paths:   make(map[pathKey]pathMemo),
		nfs:     make(map[int]string),
	}
	c.pf, _ = r.(pathFinder)
	c.df, _ = r.(dirFinder)
	c.on, _ = r.(openNoter)
	return c
}

// SetAsleep installs the "is this device's disk spun down" predicate (nil = never). While it is true, a
// file-data event makes the correlator look up the file's path at once: the request is stuck for
// 8-15 s waiting for spin-up so the file is still open now, but usually closed by the time the request
// ends. Otherwise no fd is ever scanned. fn runs once per file-data event and must be cheap.
func (c *Correlator) SetAsleep(fn func(dev uint32) bool) { c.asleep = fn }

// SetWriteWakes is the same for writes: they also wake a parity disk when the disk written to is awake.
func (c *Correlator) SetWriteWakes(fn func(dev uint32) bool) { c.writes = fn }

// SetNaming adds the time just after a wake-up, when the files used still go into its record: fn tells whether an access
// to dev at time t does.
func (c *Correlator) SetNaming(fn func(dev uint32, write bool, t float64) bool) { c.naming = fn }

const (
	fuseRead     = 15
	fuseWrite    = 16
	readReplyHdr = 16      // struct fuse_out_header
	writeReqHdr  = 40 + 40 // struct fuse_in_header + struct fuse_write_in
)

// SetShare installs a callback for every file read or write through a FUSE file system such as /mnt/user: server is
// the thread that answered, tid the client that asked, tracked whether the file is on a tracked (spinning) device.
// nil = off. It runs per request and must be cheap.
func (c *Correlator) SetShare(fn func(server, tid int, write, tracked bool, bytes int64)) {
	c.share = fn
}

// shareIO reports the finished request s if it moved file data. Reads and writes of a file on a tracked disk always
// leave an event of their own (even when served from the page cache).
func (c *Correlator) shareIO(s send, end trace.Event) {
	if c.share == nil || s.tid == 0 {
		return
	}
	n, write := end.Bytes-readReplyHdr, false
	switch s.op {
	case fuseRead:
	case fuseWrite:
		n, write = s.len-writeReqHdr, true
	default:
		return
	}
	if n > 0 {
		c.share(end.TID, s.tid, write, len(c.scratch) > 0, n)
	}
}

func (c *Correlator) eager(ev trace.Event) {
	fn := c.asleep
	if ev.Kind == trace.KindXfsWrite && c.writes != nil {
		fn = c.writes
	}
	if c.pf == nil || ev.Ino == 0 {
		return
	}
	if !(fn != nil && fn(ev.Dev)) && !(c.naming != nil && c.naming(ev.Dev, ev.Kind == trace.KindXfsWrite, ev.T)) {
		return
	}
	k := pathKey{cmp.Or(ev.FS, ev.Dev), ev.Ino}
	if m, ok := c.paths[k]; ok && m.seq == c.seq {
		return
	}
	if len(c.paths) >= mapCap {
		clear(c.paths)
	}
	c.paths[k] = pathMemo{c.seq, c.pf.PathOf(ev.TID, k.dev, ev.Ino), ev.T}
}

// Stats returns the number of unmatched FuseSends and buffered disk-side events (leak check).
func (c *Correlator) Stats() (sends, pending int) { return len(c.sends), c.npend }

// Forget is called after a pause: requests, threads and processes of before mean nothing now.
func (c *Correlator) Forget() {
	clear(c.sends)
	clear(c.servers)
	clear(c.direct)
	clear(c.looks)
	clear(c.gone)
	c.npend = 0
	c.Lost()
	if r, ok := c.r.(interface{ Forget() }); ok {
		r.Forget()
	}
}

// Lost is called when the kernel dropped events: the client of an NFS thread may be the one before.
func (c *Correlator) Lost() { clear(c.nfs) }

// Feed consumes one event. exec is non-nil for KindExec.
func (c *Correlator) Feed(ev trace.Event) (acc []Access, exec *ExecRec) {
	switch ev.Kind {
	case trace.KindFuseSend:
		if len(c.sends) >= maxSends {
			clear(c.sends)
		}
		c.sends[key{ev.Conn, ev.Req}] = send{ev.TID, ev.Comm, ev.Op, ev.T, ev.Bytes, c.nfs[ev.TID]}
	case trace.KindFuseEnd:
		return c.end(ev), nil
	case trace.KindExec:
		pid := ev.ExecPID
		if pid == 0 {
			pid = ev.TID
		}
		c.r.NoteExec(pid, ev.Exe)
		return nil, &ExecRec{T: ev.T, Exe: ev.Exe, Proc: c.r.Lookup(pid, ev.Comm)}
	case trace.KindArgs:
		c.r.NoteArgs(ev.ExecPID, ev.Args)
	case trace.KindNFS:
		if len(c.nfs) >= mapCap {
			clear(c.nfs)
		}
		c.nfs[ev.TID] = ev.Name
	case trace.KindOpen:
		if c.on != nil {
			c.seq++
			c.on.NoteOpen(ev.Name)
		}
	case trace.KindGone:
		if len(c.gone) >= mapCap {
			clear(c.gone)
		}
		c.gone[ev.TID] = goneFile{ev.T, ev.Name}
	case trace.KindFork:
		c.r.NoteFork(ev.PPID, ev.ChildPID, ev.ChildComm)
		if th := c.servers[ev.ChildPID]; th != nil && th.lastAct < ev.T { // that thread is gone, its number belongs to another task now
			delete(c.servers, ev.ChildPID)
			c.npend -= len(th.pend)
			return c.group(th.pend, send{}, ev.ChildPID), nil
		}
	case trace.KindBlock, trace.KindXfsRead, trace.KindXfsWrite, trace.KindXfsMeta, trace.KindXfsLookup:
		return c.disk(ev), nil
	}
	return nil, nil
}

// lookup is the process behind an event; for a thread of the NFS server with the client it works for.
func (c *Correlator) lookup(tid int, comm string) Proc {
	p := c.r.Lookup(tid, comm)
	if p.Comm == "nfsd" {
		p.Remote = c.nfs[tid]
	}
	return p
}

func (c *Correlator) thread(tid int) *thread {
	th := c.servers[tid]
	if th == nil {
		th = &thread{}
		c.servers[tid] = th
	}
	return th
}

func (c *Correlator) disk(ev trace.Event) []Access {
	d := diskEv{ev.T, ev.Kind, ev.Dev, ev.Ino, ev.FS, ev.Write, ev.Bytes, ev.Name, ""}
	zfs := ev.Kind == trace.KindBlock && ev.Ino != 0 // the file and the disk come in one event
	if ev.Kind == trace.KindXfsRead || ev.Kind == trace.KindXfsWrite || zfs {
		c.eager(ev)
		d.path = c.paths[pathKey{cmp.Or(ev.FS, ev.Dev), ev.Ino}].p
	}
	th := c.servers[ev.TID]
	if th == nil { // shfs starts threads as it needs them, and one that was idle for long is forgotten
		if p := c.r.Lookup(ev.TID, ev.Comm); p.Comm == "shfs" && p.Container == "" && !p.Kernel {
			th = c.thread(ev.TID)
		}
	}
	if th != nil {
		th.lastAct = ev.T
		if ev.Kind == trace.KindBlock && !th.stalled && c.asleep != nil && c.asleep(ev.Dev) {
			th.stalled = true
		}
		var two [2]diskEv
		evs := append(two[:0], d)
		if zfs {
			f := d
			f.kind = trace.KindXfsRead
			evs = append(evs, f)
		}
		if th.hasLast && ev.T <= th.lastEnd {
			if ev.T < th.lastSend.t-clockSlack { // from a request before that one, whose end was lost
				return c.group(evs, send{}, ev.TID)
			}
			return c.group(evs, th.lastSend, ev.TID)
		}
		if len(th.pend) == 0 {
			th.firstT = ev.T
		}
		if len(th.pend) >= maxPend { // grouping them takes time that grows with the square
			return nil
		}
		th.pend = append(th.pend, evs...)
		c.npend += len(evs)
		return nil
	}

	// Not a server thread. A file-read event alone proves nothing (page cache); remember it for the
	// block event that may follow in the same task.
	switch ev.Kind {
	case trace.KindXfsRead:
		c.direct[ev.TID] = lastFile{ev.T, ev.Dev, ev.Ino}
		return nil
	case trace.KindXfsLookup:
		delete(c.direct, ev.TID)
		c.looks[ev.TID] = lastLook{ev.T, ev.Dev, ev.Ino, ev.Name}
		return nil
	}
	p := c.lookup(ev.TID, ev.Comm)
	a := Access{T: ev.T, Dev: ev.Dev, Disk: true, Write: ev.Write, Bytes: ev.Bytes, Proc: p, Via: "direct"}
	if p.Kernel {
		a.Via = "kernel"
	}
	switch ev.Kind {
	case trace.KindBlock:
		a.Meta = true
		if zfs {
			a.Meta, a.Ino, a.FS = false, ev.Ino, ev.FS
		} else if lf, ok := c.direct[ev.TID]; ok && lf.dev == ev.Dev && !ev.Write && ev.T-lf.t <= lastFileWindow && ev.T >= lf.t {
			a.Meta, a.Ino = false, lf.ino
		}
	case trace.KindXfsWrite:
		a.Disk, a.Write, a.Ino, a.FS = false, true, ev.Ino, ev.FS
	case trace.KindXfsMeta:
		a.Disk, a.Write, a.Meta = false, true, true
	}
	if a.Meta && a.Disk && !p.Kernel && c.df != nil && c.asleep != nil && c.asleep(ev.Dev) {
		// The task is blocked on the spin-up, so what it has open right now is what it is reading.
		a.Path = c.df.DirOf(ev.TID, ev.Dev)
	}
	if a.Ino == 0 {
		if ll, ok := c.looks[ev.TID]; ok && ll.dev == ev.Dev && ev.T >= ll.t && ev.T-ll.t <= lastFileWindow {
			a.Name, a.Ino = ll.name, ll.ino
		}
	} else if m, ok := c.paths[pathKey{cmp.Or(a.FS, a.Dev), a.Ino}]; ok {
		a.Path = m.p
	}
	if g, ok := c.gone[ev.TID]; ok && a.Meta && a.Path == "" && ev.T >= g.t && ev.T-g.t <= lastFileWindow {
		a.Path = g.path
	}
	return []Access{a}
}

func (c *Correlator) end(ev trace.Event) []Access {
	th := c.thread(ev.TID)
	th.lastAct = ev.T
	k := key{ev.Conn, ev.Req}
	s := c.sends[k] // zero value (tid 0) = unknown client
	delete(c.sends, k)
	th.lastEnd, th.lastSend, th.hasLast = ev.T, s, true

	// Only events stamped before the end belong to this request.
	c.scratch = c.scratch[:0]
	keep := th.pend[:0]
	for _, d := range th.pend {
		if d.t <= ev.T {
			c.scratch = append(c.scratch, d)
		} else {
			keep = append(keep, d)
		}
	}
	th.pend = keep
	c.npend -= len(c.scratch)
	if len(c.scratch) == 0 {
		c.shareIO(s, ev)
		th.resetStall()
		return nil
	}
	// What the thread did before this request was even sent belongs to an earlier one, whose end was lost.
	var acc []Access
	if s.tid != 0 {
		n := slices.IndexFunc(c.scratch, func(d diskEv) bool { return d.t >= s.t-clockSlack })
		if n < 0 {
			n = len(c.scratch)
		}
		if n > 0 {
			acc = c.group(c.scratch[:n], send{}, ev.TID)
		}
		c.scratch = c.scratch[n:]
	}
	c.shareIO(s, ev)
	acc = append(acc, c.group(c.scratch, s, ev.TID)...)
	th.resetStall()
	return acc
}

// Holding returns the first use of a device that match accepts by a request that is not finished yet, or nil.
func (c *Correlator) Holding(match func(dev uint32, write bool) bool) (first *Access) {
	for _, th := range c.servers {
		for _, d := range th.pend {
			if d.kind == trace.KindBlock && (first == nil || d.t < first.T) && match(d.dev, d.write) {
				first = &Access{T: d.t, Dev: d.dev, Disk: true, Write: d.write, Meta: true, Bytes: d.bytes, Via: "fuse", Proc: Proc{Comm: "?"}}
			}
		}
	}
	return first
}

// Flush applies the timeouts; call it once per tick.
func (c *Correlator) Flush(now float64) []Access {
	var out []Access
	for k, s := range c.sends {
		if now-s.t > sendTimeout {
			delete(c.sends, k)
		}
	}
	for tid, th := range c.servers {
		if len(th.pend) > 0 && now-th.firstT > pendingTimeout {
			c.npend -= len(th.pend)
			out = append(out, c.group(th.pend, send{}, tid)...)
			th.pend = th.pend[:0]
			th.resetStall()
		} else if th.stalled && !th.dirTried && now-th.firstT > 1 {
			th.dirTried = true
			c.findClientDir(th, now)
		} else if len(th.pend) == 0 && now-th.lastAct > idleThread {
			delete(c.servers, tid)
		}
	}
	for k, m := range c.paths {
		if now-m.t > pathTTL.Seconds() {
			delete(c.paths, k)
		}
	}
	for tid, ll := range c.looks {
		if now-ll.t > lastFileWindow*5 {
			delete(c.looks, tid)
		}
	}
	for tid, g := range c.gone {
		if now-g.t > sendTimeout {
			delete(c.gone, tid)
		}
	}
	for tid, lf := range c.direct {
		if now-lf.t > lastFileWindow*5 {
			delete(c.direct, tid)
		}
	}
	return out
}

// findClientDir guesses the client of a request that has been stuck behind a spin-up: the sends still
// unanswered that were issued before the thread's first disk event. Only a single client is believed;
// with several stalled clients the pairing with this thread is unknowable.
func (c *Correlator) findClientDir(th *thread, now float64) {
	if c.df == nil {
		return
	}
	tid := 0
	for _, s := range c.sends {
		if s.tid == 0 || s.t > th.firstT || now-s.t <= 1 {
			continue
		}
		if tid != 0 && tid != s.tid {
			return
		}
		tid = s.tid
	}
	if tid != 0 {
		th.dirTID = tid
		th.dir = c.df.DirOf(tid, 0)
	}
}

// group merges the disk-side events of one FUSE request into Accesses.
//
// Rules: a block event with exactly one file-read event on the same device (reads only) becomes one
// Access with that inode and the summed block bytes. With zero or several files the block bytes go on a
// Meta access and each file gets its own access with Bytes=0 (the split is unknowable). File reads
// without a block event were served from the page cache and are dropped. XfsWrite / XfsMeta are
// dirtiers (Disk=false) and are never merged with block events.
func (c *Correlator) group(evs []diskEv, s send, srv int) []Access {
	var out []Access
	for i, e := range evs {
		switch e.kind {
		case trace.KindBlock:
			if firstBlock(evs, i) {
				out = c.mergeBlock(out, evs, e)
			}
		case trace.KindXfsWrite:
			if !seenBefore(evs, i, func(p diskEv) bool { return p.kind == e.kind && p.dev == e.dev && p.ino == e.ino && p.fs == e.fs }) {
				a := Access{T: e.t, Dev: e.dev, Write: true, Ino: e.ino, FS: e.fs}
				for _, p := range evs[i:] {
					if p.kind == e.kind && p.dev == e.dev && p.ino == e.ino && p.fs == e.fs {
						a.Bytes += p.bytes
						a.T = min(a.T, p.t)
					}
				}
				out = append(out, a)
			}
		case trace.KindXfsMeta:
			if !seenBefore(evs, i, func(p diskEv) bool { return p.kind == e.kind && p.dev == e.dev }) {
				t := e.t
				for _, p := range evs[i:] {
					if p.kind == e.kind && p.dev == e.dev {
						t = min(t, p.t)
					}
				}
				out = append(out, Access{T: t, Dev: e.dev, Write: true, Meta: true})
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	who := Proc{Comm: "?"}
	if s.tid != 0 {
		if who = c.lookup(s.tid, s.comm); who.Comm == "nfsd" {
			who.Remote = s.from // the thread may work for another client by now
		}
	}
	for i := range out {
		a, lastT := &out[i], 0.0
		a.Proc, a.Via, a.Op = who, "fuse", s.op
		if a.Ino == 0 { // metadata: the last name looked up on this device during the request, if any
			for _, e := range evs {
				if e.kind == trace.KindXfsLookup && e.dev == a.Dev && (a.Name == "" || e.t >= lastT) {
					a.Name, a.Ino, lastT = e.name, e.ino, e.t
				}
			}
		} else if i := slices.IndexFunc(evs, func(e diskEv) bool {
			return e.path != "" && e.ino == a.Ino && e.dev == a.Dev && e.fs == a.FS
		}); i >= 0 {
			a.Path = evs[i].path
		} else {
			a.Path = c.paths[pathKey{cmp.Or(a.FS, a.Dev), a.Ino}].p
		}
		if g, ok := c.gone[srv]; ok && a.Meta && removes(s.op) && s.tid != 0 && g.t >= s.t-clockSlack {
			a.Path, a.Name, a.Meta = g.path, "", false
		}
		if a.Meta && a.Path == "" {
			if th := c.servers[srv]; th != nil && s.tid != 0 && th.dirTID == s.tid {
				a.Path = th.dir
			}
		}
	}
	return out
}

func firstBlock(evs []diskEv, i int) bool {
	return !seenBefore(evs, i, func(p diskEv) bool {
		return p.kind == trace.KindBlock && p.dev == evs[i].dev && p.write == evs[i].write
	})
}

func seenBefore(evs []diskEv, i int, f func(diskEv) bool) bool {
	for _, p := range evs[:i] {
		if f(p) {
			return true
		}
	}
	return false
}

func (c *Correlator) mergeBlock(out []Access, evs []diskEv, b diskEv) []Access {
	var bytes int64
	t, named, unnamed := b.t, false, false // on ZFS a block says of which file it is, or that it is of none
	for _, p := range evs {
		if p.kind == trace.KindBlock && p.dev == b.dev && p.write == b.write {
			bytes += p.bytes
			t = min(t, p.t)
			named, unnamed = named || p.ino != 0, unnamed || p.ino == 0
		}
	}
	var files []diskEv // distinct inodes
	if !b.write {
		for i, p := range evs {
			if p.kind == trace.KindXfsRead && p.dev == b.dev &&
				!seenBefore(evs, i, func(q diskEv) bool { return q.kind == p.kind && q.dev == p.dev && q.ino == p.ino && q.fs == p.fs }) {
				files = append(files, p)
			}
		}
	}
	if len(files) == 1 && !(named && unnamed) {
		return append(out, Access{T: t, Dev: b.dev, Disk: true, Bytes: bytes, Ino: files[0].ino, FS: files[0].fs})
	}
	out = append(out, Access{T: t, Dev: b.dev, Disk: true, Write: b.write, Meta: true, Bytes: bytes})
	for _, f := range files {
		out = append(out, Access{T: t, Dev: f.dev, Disk: true, Ino: f.ino, FS: f.fs})
	}
	return out
}
