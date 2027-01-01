package trace

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Config selects the tracefs instance and the devices the block/xfs filters accept.
type Config struct {
	Root     string   // default /sys/kernel/tracing (mounted there if needed)
	Instance string   // default "spinuptracer"
	Devs     []uint32 // kernel dev_t values (MkDev); required — an empty filter would trace every disk

	Dirs  []string // where Devs are mounted: files opened below are reported with their path
	ZFS   []Zpool  // ZFS pools on Devs; experimental, see zfs.go
	Btrfs []Btrfs  // btrfs file systems on Devs: their file events are generic kernel events with their own filters

	uptime  func() (float64, error) // test hook; default reads /proc/uptime
	release string                  // test hook; default reads the kernel version
}

// Btrfs identifies a mounted btrfs file system in the events that carry its files. btrfs has no counterpart to
// the xfs tracepoints that carries a device number, but the page cache and writeback events do name it.
type Btrfs struct {
	Dev  uint32 // the tracked block device it is reported as
	SDev uint32 // the file system's own (anonymous) device number, as in /proc/self/mountinfo
	BDI  string // its writeback device, e.g. "btrfs-3"
}

const (
	btrfsRead     = "filemap/mm_filemap_get_pages"         // a buffered read; cached or not, like the xfs event
	btrfsDirty    = "writeback/writeback_mark_inode_dirty" // in the context of the writer, once per dirtied folio
	btrfsBtreeIno = 1                                      // the inode that holds the file system's metadata

	bufferKB     = 4096 // kernel trace buffer per CPU
	fillPercent  = 25
	argvEvent    = "/argv" // see argvProbe
	openEvent    = "/open" // see openProbe
	unlinkEvent  = "/unlink"
	rmdirEvent   = "/rmdir"
	renameEvent  = "/rename"
	queueEvent   = "/fuse_queue"
	doneEvent    = "/fuse_done"
	maxArgs      = 6
	maxArgsLen   = 1200 // bytes; more than is ever shown, so that masking sees that something was cut off
	maxQueue     = 1024 // events; one page holds fewer
	offsetEvery  = time.Minute
	selfTestWait = time.Second
)

type tpDef struct {
	name     string // "<system>/<event>"
	filtered bool   // gets the dev filter
	required bool
}

var tracepoints = []tpDef{
	{"block/block_bio_queue", true, true},
	{"xfs/xfs_file_buffered_read", true, false},
	{"xfs/xfs_file_buffered_write", true, false},
	{"xfs/xfs_file_direct_read", true, false},
	{"xfs/xfs_file_direct_write", true, false},
	{"xfs/xfs_trans_commit", true, false},
	// No opcode filter: LOOKUP/GETATTR/READDIR are ~90% of requests and the ones that wake disks unnoticed.
	{"fuse/fuse_request_send", false, false},
	{"fuse/fuse_request_end", false, false},
	{"sched/sched_process_exec", false, false},
	// Ancestry: which script started the process that touched the disk. No filter; fires for threads too.
	{"sched/sched_process_fork", false, false},
	{"xfs/xfs_lookup", true, false},
	{"sunrpc/svc_process", false, false}, // one per request to the NFS server; not there when that never ran
}

// Session is one tracefs instance. Not safe for concurrent use; the daemon drives it from one goroutine.
type Session struct {
	inst     string
	active   []string
	on       bool
	group    string    // of our own probes
	pair     *fusePair // nil unless the kernel needs it
	zfs      *zfsReads // nil without ZFS pools
	uptime   func() (float64, error)
	offset   float64 // unix seconds minus boot-clock seconds
	offsetAt time.Time

	l       *layout
	pipes   []pipe    // per_cpu/cpuN/trace_pipe_raw
	page    []byte    // read buffer, one page
	cpuEvs  [][]Event // decoded, not yet delivered; each CPU's stream is time-ordered
	idx     []int     // merge cursors into cpuEvs
	done    []bool    // Drain: this CPU's buffer is empty
	filling chan struct{}
	rearm   chan struct{}
	onFile  *os.File // tracing_on and per_cpu/cpuN/stats stay open: they are needed after root is given up
	stats   []*os.File
	missed  uint64 // events the kernel flagged as lost on pages we read
}

const defaultRoot = "/sys/kernel/tracing"

// Mount mounts tracefs if it is not. The process that calls Remove later has to do it: a mount made by the worker shows
// only there, and tracing would stay on for ever after a stop.
func Mount() error { return mounted(defaultRoot) }

func mounted(root string) error {
	if _, err := os.Stat(filepath.Join(root, "tracing_on")); err != nil {
		if err := mountTracefs(root); err != nil {
			return fmt.Errorf("trace: tracefs not available at %s: %w", root, err)
		}
	}
	return nil
}

func Open(cfg Config) (*Session, error) {
	if cfg.Root == "" {
		cfg.Root = defaultRoot
	}
	if cfg.Instance == "" {
		cfg.Instance = "spinuptracer"
	}
	if len(cfg.Devs) == 0 {
		return nil, errors.New("trace: no devices to track")
	}
	if cfg.uptime == nil {
		cfg.uptime = readUptime
	}
	if err := mounted(cfg.Root); err != nil {
		return nil, err
	}
	s := &Session{
		inst:   filepath.Join(cfg.Root, "instances", cfg.Instance),
		group:  probeGroup(cfg.Instance),
		uptime: cfg.uptime,
	}
	if cfg.release == "" {
		b, _ := os.ReadFile("/proc/sys/kernel/osrelease")
		cfg.release = string(b)
	}
	if unnumbered(cfg.release) {
		s.pair = &fusePair{sent: map[int]Event{}, done: map[int]uint64{}}
	}
	// An existing directory means an unclean previous exit; everything below reconfigures it from scratch.
	if err := os.MkdirAll(s.inst, 0o755); err != nil {
		return nil, err
	}
	if len(cfg.ZFS) > 0 {
		s.zfs = newZfsReads(cfg.ZFS)
	}
	if err := s.start(cfg); err != nil {
		s.closePipes()
		_ = Remove(s.inst) // or the kernel goes on collecting events for nobody
		return nil, err
	}
	return s, nil
}

func (s *Session) start(cfg Config) error {
	if err := s.configure(cfg.Devs, cfg.Btrfs, cfg.Dirs, cfg.ZFS); err != nil {
		return err
	}
	// Open the buffers before enabling so nothing is missed.
	if err := s.openPipes(); err != nil {
		return err
	}
	if err := s.refreshOffset(); err != nil {
		return err
	}
	if err := s.SetEnabled(true); err != nil {
		return err
	}
	rearm := make(chan struct{}, 1)
	if s.filling = watchPipes(s.pipes, rearm); s.filling != nil {
		s.rearm = rearm
	}
	return nil
}

func (s *Session) write(rel, val string) error {
	return os.WriteFile(filepath.Join(s.inst, filepath.FromSlash(rel)), []byte(val), 0o644)
}

func (s *Session) read(rel string) (string, error) {
	b, err := os.ReadFile(filepath.Join(s.inst, filepath.FromSlash(rel)))
	return string(b), err
}

func (s *Session) configure(devs []uint32, btrfs []Btrfs, dirs []string, pools []Zpool) error {
	if err := s.write("tracing_on", "0"); err != nil {
		return err
	}
	if err := s.write("trace_clock", "boot"); err != nil {
		return err
	}
	if err := s.write("buffer_size_kb", strconv.Itoa(bufferKB)); err != nil {
		return err
	}
	_ = s.write("buffer_percent", strconv.Itoa(fillPercent)) // when Filling fires; without it the kernel uses 50
	_ = s.write("events/enable", "0")                        // best effort: a reused instance may still have events on

	hp, err := s.read("events/header_page")
	if err != nil {
		return fmt.Errorf("trace: %w", err)
	}
	if s.l, err = newLayout(hp); err != nil {
		return err
	}
	s.page = make([]byte, s.l.pageSize)

	parts := make([]string, len(devs))
	for i, d := range devs {
		parts[i] = "dev == " + strconv.FormatUint(uint64(d), 10)
	}
	devFilter := strings.Join(parts, " || ")

	filters := map[string]string{}
	tps := tracepoints
	if len(btrfs) > 0 { // not even enabled otherwise
		var r, w []string
		for _, b := range btrfs {
			r = append(r, "s_dev == "+strconv.FormatUint(uint64(b.SDev), 10))
			w = append(w, `name == "`+b.BDI+`"`)
		}
		filters[btrfsRead], filters[btrfsDirty] = strings.Join(r, " || "), strings.Join(w, " || ")
		tps = append(tps[:len(tps):len(tps)], tpDef{btrfsRead, true, false}, tpDef{btrfsDirty, true, false})
		s.l.btrfs = btrfs
	}

	root := filepath.Dir(filepath.Dir(s.inst))
	removeProbes(root, s.group) // left by an unclean exit; adding to them would report everything twice
	probes := []string{argvProbe(s.group)}
	if f := openFilter(dirs); f != "" {
		probes = append(probes, openProbe(s.group))
		filters[s.group+openEvent] = f
		for ev, fn := range goneProbes {
			probes = append(probes, "p:"+s.group+ev+" "+fn+" path=+0(+0(%si)):string")
			filters[s.group+ev] = f
		}
	}
	if len(pools) > 0 {
		s.l.zfs = pools
		for ev, def := range zfsProbes {
			probes = append(probes, "p:"+s.group+ev+" "+def)
			filters[s.group+ev] = zfsFilter(pools)
		}
	}
	if s.pair != nil {
		probes = append(probes, "p:"+s.group+queueEvent+" fuse_dev_queue_req req=%si:u64", "p:"+s.group+doneEvent+" fuse_request_end req=%di:u64")
	}
	for _, p := range probes {
		if err := editProbes(root, p); err == nil {
			name, _, _ := strings.Cut(p[2:], " ")
			tps = append(tps[:len(tps):len(tps)], tpDef{name, false, false})
		}
	}

	for _, tp := range tps {
		dir := "events/" + tp.name
		// A problem with an optional event just leaves it out of Active().
		fail := func(err error) error {
			if tp.required {
				return fmt.Errorf("trace: required tracepoint %s: %w", tp.name, err)
			}
			return nil
		}
		fmtText, err := s.read(dir + "/format") // also tells us whether the event exists on this kernel
		if err == nil {
			err = s.l.add(tp.name, fmtText)
		}
		if err == nil {
			// "0" clears a filter left by a previous run (the old one may be an opcode filter).
			flt := "0"
			if tp.filtered {
				flt = devFilter
			}
			if f, ok := filters[tp.name]; ok {
				flt = f
			}
			if err = s.write(dir+"/filter", flt); err == nil {
				err = s.write(dir+"/enable", "1")
			}
		}
		if err != nil {
			if err := fail(err); err != nil {
				return err
			}
			continue
		}
		s.active = append(s.active, tp.name)
	}
	// ftrace/print is what trace_marker writes show up as; always on, never enabled by us. Only SelfTest needs it.
	if t, err := s.read("events/ftrace/print/format"); err == nil {
		_ = s.l.add("ftrace/print", t)
	}
	return nil
}

func (s *Session) openPipes() error {
	dirs, _ := filepath.Glob(filepath.Join(s.inst, "per_cpu", "cpu*"))
	if len(dirs) == 0 {
		return errors.New("trace: no per_cpu buffers")
	}
	for _, d := range dirs {
		p, err := openPipe(filepath.Join(d, "trace_pipe_raw"))
		if err != nil {
			s.closePipes()
			return err
		}
		s.pipes = append(s.pipes, p)
		if f, err := os.Open(filepath.Join(d, "stats")); err == nil {
			s.stats = append(s.stats, f)
		}
	}
	f, err := os.OpenFile(filepath.Join(s.inst, "tracing_on"), os.O_WRONLY, 0)
	if err != nil {
		s.closePipes()
		return err
	}
	s.onFile = f
	s.cpuEvs = make([][]Event, len(s.pipes))
	s.idx = make([]int, len(s.pipes))
	s.done = make([]bool, len(s.pipes))
	return nil
}

func (s *Session) closePipes() {
	for _, p := range s.pipes {
		p.close()
	}
	for _, f := range s.stats {
		f.Close()
	}
	if s.onFile != nil {
		s.onFile.Close()
	}
	s.pipes, s.stats, s.onFile = nil, nil, nil
}

// Active lists the tracepoints that were enabled ("block/block_bio_queue", ...).
func (s *Session) Active() []string { return append([]string(nil), s.active...) }

// FuseTracepoints is false on kernels before 6.12, and on those that need fusePair but do not allow it; attribution then
// falls back to direct/kernel only.
func (s *Session) FuseTracepoints() bool {
	need := []string{"fuse/fuse_request_send", "fuse/fuse_request_end"}
	if s.pair != nil {
		need = append(need, s.group+queueEvent, s.group+doneEvent)
	}
	for _, n := range need {
		if !slices.Contains(s.active, n) {
			return false
		}
	}
	return true
}

// unnumbered reports whether the kernel records fuse_request_send before it gives the request its number, so that the
// event always says 0: from 6.12, the first with these events, up to 6.18.
func unnumbered(release string) bool {
	var major, minor int
	n, _ := fmt.Sscanf(release, "%d.%d", &major, &minor)
	return n == 2 && major == 6 && minor >= 12 && minor < 18
}

// fusePair makes up for that. Two probes of our own fire right after the send event and right before the end event, in the
// same thread, and carry the address of the request in the kernel. It takes the place of the number: no two requests
// under way have the same.
type fusePair struct {
	sent map[int]Event  // by thread: a send event that waits for its address
	done map[int]uint64 // by thread: the address for the end event that comes next
}

// fix returns the event to deliver, if any.
func (p *fusePair) fix(e Event) (Event, bool) {
	switch e.Kind {
	case KindFuseSend:
		if len(p.sent) >= maxQueue { // normally as good as empty
			clear(p.sent)
		}
		p.sent[e.TID] = e
		return e, false
	case kindFuseQueue:
		s, ok := p.sent[e.TID]
		delete(p.sent, e.TID)
		s.Req = e.Req
		return s, ok
	case kindFuseDone:
		if len(p.done) >= maxQueue {
			clear(p.done)
		}
		p.done[e.TID] = e.Req
		return e, false
	case KindFuseEnd:
		if a, ok := p.done[e.TID]; ok {
			delete(p.done, e.TID)
			e.Req = a
		}
	}
	return e, true
}

func (s *Session) SetEnabled(on bool) error {
	v := "0"
	if on {
		v = "1"
	}
	if _, err := s.onFile.WriteAt([]byte(v), 0); err != nil {
		return err
	}
	s.on = on
	return nil
}

func readUptime() (float64, error) {
	b, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0, err
	}
	f, _, _ := strings.Cut(string(b), " ")
	return strconv.ParseFloat(f, 64)
}

// refreshOffset recomputes unix-minus-boot; /proc/uptime is CLOCK_BOOTTIME, the same clock as trace_clock=boot.
// Refreshed periodically because NTP can step the wall clock.
func (s *Session) refreshOffset() error {
	up, err := s.uptime()
	if err != nil {
		return err
	}
	now := time.Now()
	s.offset = float64(now.UnixNano())/1e9 - up
	s.offsetAt = now
	return nil
}

// readPage appends the next page of CPU c's buffer to its queue. more is false when the buffer is empty.
//
// There is deliberately no select/poll/blocking read for this: the daemon wakes once per tick for power reasons,
// and polling a trace pipe waits on buffer_percent (default 50), which once delivered events minutes late.
// Non-blocking reads until EAGAIN need neither. Each read returns one whole page; `commit` in the page
// header says how much of it is valid.
func (s *Session) readPage(c int) (more bool, err error) {
	got, err := s.pipes[c].read(s.page)
	if err != nil || got == 0 {
		return false, err
	}
	var lost uint64
	s.cpuEvs[c], lost = s.l.decodePage(s.page[:got], s.cpuEvs[c])
	s.missed += lost
	return true, nil
}

// Drain delivers, in timestamp order across CPUs, everything that was traced before the call, and returns without
// waiting. It holds one decoded page per CPU, so memory does not depend on how much is buffered. Events traced
// while it runs stay for the next call: that bounds the work, and keeps the order right between calls.
func (s *Session) Drain(fn func(Event)) (n int, err error) {
	if time.Since(s.offsetAt) > offsetEvery {
		_ = s.refreshOffset() // keep the old offset if /proc/uptime hiccups
	}
	cutoff := math.Inf(1)
	if up, err := s.uptime(); err == nil {
		cutoff = up
	}
	clear(s.done)
	// k-way merge; k is the CPU count, so a linear scan for the minimum is cheapest.
	for {
		best := -1
		for c := range s.cpuEvs {
			for !s.done[c] && s.idx[c] == len(s.cpuEvs[c]) {
				if s.idx[c] = 0; cap(s.cpuEvs[c]) > maxQueue {
					s.cpuEvs[c] = nil // grown by SelfTest
				}
				s.cpuEvs[c] = s.cpuEvs[c][:0]
				more, e := s.readPage(c)
				if e != nil {
					err = e
				}
				s.done[c] = !more
			}
			if s.idx[c] == len(s.cpuEvs[c]) {
				continue
			}
			t := s.cpuEvs[c][s.idx[c]].T
			if t <= cutoff && (best < 0 || t < s.cpuEvs[best][s.idx[best]].T) {
				best = c
			}
		}
		if best < 0 {
			return n, err
		}
		e := s.cpuEvs[best][s.idx[best]]
		s.idx[best]++
		n++
		if s.pair != nil {
			var ok bool
			if e, ok = s.pair.fix(e); !ok {
				continue
			}
		}
		if s.zfs != nil && !s.zfs.fix(&e) {
			continue
		}
		e.T += s.offset
		fn(e)
	}
}

// Filling signals that some CPU's buffer is a quarter full, so the next Drain should not wait for its usual time: a
// single process can fill one in well under a second. The kernel does the waking; nothing runs until then.
// After each signal the caller drains and calls Drained. nil (never ready) if the kernel cannot do it.
func (s *Session) Filling() <-chan struct{} { return s.filling }

// Drained re-arms Filling.
func (s *Session) Drained() {
	select {
	case s.rearm <- struct{}{}:
	default:
	}
}

// SelfTest writes a unique marker and waits for it to come out of the buffers, proving that tracing is
// on, the clock is set and the decoder works. Events read meanwhile stay queued for the next Drain.
func (s *Session) SelfTest() (time.Duration, error) {
	if !s.on {
		return 0, errors.New("trace: tracing is paused")
	}
	if !s.l.hasPrint() {
		return 0, errors.New("trace: ftrace/print format unavailable")
	}
	token := []byte(fmt.Sprintf("spinuptracer-selftest-%d-%d", os.Getpid(), time.Now().UnixNano()))
	found := false
	s.l.onPrint = func(b []byte) { found = found || bytes.Contains(b, token) }
	defer func() { s.l.onPrint = nil }()
	start := time.Now()
	if err := s.write("trace_marker", string(token)+"\n"); err != nil {
		return 0, err
	}
	for time.Since(start) < selfTestWait {
		for c := range s.pipes {
			for more, n := true, 0; more && n < 256; n++ { // bounded: a flood on one CPU must not hide the marker on another
				var err error
				if more, err = s.readPage(c); err != nil {
					return 0, err
				}
			}
		}
		if found {
			return time.Since(start), nil
		}
		time.Sleep(5 * time.Millisecond) // startup only
	}
	return 0, errors.New("trace: marker did not come back through the trace buffers")
}

func (l *layout) hasPrint() bool {
	for _, d := range l.defs {
		if d != nil && d.print {
			return true
		}
	}
	return false
}

// Lost is the number of events overwritten before we read them. The kernel reports it twice, as the overrun
// counter of each CPU buffer and as a flag on the page after a gap, so take the larger instead of the sum.
func (s *Session) Lost() uint64 {
	var total uint64
	b := make([]byte, 4096)
	for _, f := range s.stats {
		n, err := f.ReadAt(b, 0)
		if err != nil && err != io.EOF {
			continue
		}
		for _, l := range strings.Split(string(b[:n]), "\n") {
			if v, ok := strings.CutPrefix(l, "overrun:"); ok {
				n, _ := strconv.ParseUint(strings.TrimSpace(v), 10, 64)
				total += n
			}
		}
	}
	return max(total, s.missed)
}

func (s *Session) Close() error {
	s.closePipes() // rmdir fails with EBUSY while the buffers are open
	return Remove(s.inst)
}

// Dir is where the kernel keeps an instance.
func Dir(instance string) string { return filepath.Join(defaultRoot, "instances", instance) }

// argvProbe defines an event that carries the command line of every program that starts. sched_process_exec has only the
// file, which is "bash" for most scripts, and /proc/<pid>/cmdline is gone by the time the buffers are read: a script often
// takes a few milliseconds. start_thread(regs, ip, sp), sp in %dx, is the last step of an exec: the new stack is ready, and at sp
// are the number of arguments and the pointers to them. The kernel copies them itself, so nothing has to wake up.
// x86_64, and a kernel with kprobes; without it, short scripts are known by the name of their interpreter only.
func argvProbe(group string) string {
	var b strings.Builder
	b.WriteString("p:" + group + argvEvent + " start_thread n=+u0(%dx):u64")
	for i := range maxArgs {
		fmt.Fprintf(&b, " a%d=+u0(+u%d(%%dx)):ustring", i, 8*(i+1))
	}
	return b.String()
}

// openProbe defines an event for every file that is opened, with the path the program (for a user share: shfs) gave. The
// other events have only inode numbers, and a file that was read in a few milliseconds is closed again by the time the
// buffers are read, so /proc cannot name it any more. do_filp_open(dfd, name, op): the string is in the kernel already.
func openProbe(group string) string {
	return "p:" + group + openEvent + " do_filp_open path=+0(+0(%si)):string"
}

// goneProbes do the same for what is deleted or renamed: that leaves no file to ask for its name afterwards. All three
// functions have the struct filename as their second argument, as do_filp_open.
var goneProbes = map[string]string{unlinkEvent: "do_unlinkat", rmdirEvent: "do_rmdir", renameEvent: "do_renameat2"}

// openFilter keeps only files below dirs, where the tracked disks are mounted: the kernel drops all others at once.
func openFilter(dirs []string) string {
	var p []string
	for _, d := range dirs {
		if strings.HasPrefix(d, "/") && !strings.ContainsAny(d, "\"'\\*?[") {
			p = append(p, `path ~ "`+d+`/*"`)
		}
	}
	return strings.Join(p, " || ")
}

// probeGroup turns the name of an instance into one that is allowed for events, which all instances share.
func probeGroup(instance string) string {
	return strings.Map(func(c rune) rune {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			return c
		}
		return '_'
	}, instance)
}

// editProbes adds or removes one definition. Never open this file with O_TRUNC: that deletes the probes of all others.
func editProbes(root, line string) error {
	f, err := os.OpenFile(filepath.Join(root, "dynamic_events"), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(line + "\n")
	return err
}

func removeProbes(root, group string) { // an error only says that there was none
	for _, e := range []string{argvEvent, openEvent, unlinkEvent, rmdirEvent, renameEvent, queueEvent, doneEvent, zfsReadEvent, zfsWriteEvent, zfsTxEvent} {
		_ = editProbes(root, "-:"+group+e)
	}
}

// Remove switches an instance off and deletes it, with its buffers and its probes. No error when there is none.
func Remove(dir string) error {
	err := removeInstance(dir)
	removeProbes(filepath.Dir(filepath.Dir(dir)), probeGroup(filepath.Base(dir)))
	return err
}

func removeInstance(dir string) error {
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		if _, err := os.Stat(filepath.Dir(dir)); err != nil { // tracefs is not there: nothing can be said
			return err
		}
		return nil
	}
	_ = os.WriteFile(filepath.Join(dir, "tracing_on"), []byte("0"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "events", "enable"), []byte("0"), 0o644)
	return os.Remove(dir)
}
