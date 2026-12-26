package trace

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Config selects the tracefs instance and the devices the block/xfs filters accept.
type Config struct {
	Root     string   // default /sys/kernel/tracing (mounted there if needed)
	Instance string   // default "spinuptracer"
	Devs     []uint32 // kernel dev_t values (MkDev); required — an empty filter would trace every disk

	Btrfs []Btrfs // btrfs file systems on Devs: their file events are generic kernel events with their own filters

	uptime func() (float64, error) // test hook; default reads /proc/uptime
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

	// One Drain decodes at most this many pages (8 MB of raw data) across all CPUs, so a flood cannot
	// starve the daemon's other 2 s duties or balloon memory; the rest is picked up by the next Drain.
	maxDrainPages = 2048
	offsetEvery   = time.Minute
	selfTestWait  = time.Second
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
}

// Session is one tracefs instance. Not safe for concurrent use; the daemon drives it from one goroutine.
type Session struct {
	inst     string
	active   []string
	on       bool
	uptime   func() (float64, error)
	offset   float64 // unix seconds minus boot-clock seconds
	offsetAt time.Time

	l      *layout
	pipes  []pipe    // per_cpu/cpuN/trace_pipe_raw
	page   []byte    // read buffer, one page
	cpuEvs [][]Event // decoded, not yet delivered; each CPU's stream is time-ordered
	idx    []int     // merge cursors, reused
	missed uint64    // events the kernel flagged as lost on pages we read
}

func Open(cfg Config) (*Session, error) {
	if cfg.Root == "" {
		cfg.Root = "/sys/kernel/tracing"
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
	if _, err := os.Stat(filepath.Join(cfg.Root, "tracing_on")); err != nil {
		if err := mountTracefs(cfg.Root); err != nil {
			return nil, fmt.Errorf("trace: tracefs not available at %s: %w", cfg.Root, err)
		}
	}
	s := &Session{
		inst:   filepath.Join(cfg.Root, "instances", cfg.Instance),
		uptime: cfg.uptime,
	}
	// An existing directory means an unclean previous exit; everything below reconfigures it from scratch.
	if err := os.MkdirAll(s.inst, 0o755); err != nil {
		return nil, err
	}
	if err := s.configure(cfg.Devs, cfg.Btrfs); err != nil {
		return nil, err
	}
	// Open the buffers before enabling so nothing is missed.
	if err := s.openPipes(); err != nil {
		return nil, err
	}
	if err := s.refreshOffset(); err != nil {
		s.closePipes()
		return nil, err
	}
	if err := s.SetEnabled(true); err != nil {
		s.closePipes()
		return nil, err
	}
	return s, nil
}

func (s *Session) write(rel, val string) error {
	return os.WriteFile(filepath.Join(s.inst, filepath.FromSlash(rel)), []byte(val), 0o644)
}

func (s *Session) read(rel string) (string, error) {
	b, err := os.ReadFile(filepath.Join(s.inst, filepath.FromSlash(rel)))
	return string(b), err
}

func (s *Session) configure(devs []uint32, btrfs []Btrfs) error {
	if err := s.write("tracing_on", "0"); err != nil {
		return err
	}
	if err := s.write("trace_clock", "boot"); err != nil {
		return err
	}
	if err := s.write("buffer_size_kb", "4096"); err != nil {
		return err
	}
	_ = s.write("events/enable", "0") // best effort: a reused instance may still have events on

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
	}
	s.cpuEvs = make([][]Event, len(s.pipes))
	s.idx = make([]int, len(s.pipes))
	return nil
}

func (s *Session) closePipes() {
	for _, p := range s.pipes {
		p.close()
	}
	s.pipes = nil
}

// Active lists the tracepoints that were enabled ("block/block_bio_queue", ...).
func (s *Session) Active() []string { return append([]string(nil), s.active...) }

// FuseTracepoints is false on kernels before 6.12; attribution then falls back to direct/kernel only.
func (s *Session) FuseTracepoints() bool {
	var send, end bool
	for _, a := range s.active {
		send = send || a == "fuse/fuse_request_send"
		end = end || a == "fuse/fuse_request_end"
	}
	return send && end
}

func (s *Session) SetEnabled(on bool) error {
	v := "0"
	if on {
		v = "1"
	}
	if err := s.write("tracing_on", v); err != nil {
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

// collect reads every CPU buffer until EAGAIN (or its share of the page budget) and decodes into cpuEvs.
//
// There is deliberately no select/poll/blocking read: the daemon wakes once per tick for power reasons,
// and polling a trace pipe waits on buffer_percent (default 50), which once delivered events minutes late.
// Non-blocking reads until EAGAIN need neither. Each read returns one whole page; `commit` in the page
// header says how much of it is valid.
func (s *Session) collect() error {
	budget := maxDrainPages / len(s.pipes)
	for i, p := range s.pipes {
		for n := 0; n < budget; n++ {
			got, err := p.read(s.page)
			if err != nil {
				return err
			}
			if got == 0 {
				break
			}
			var lost uint64
			s.cpuEvs[i], lost = s.l.decodePage(s.page[:got], s.cpuEvs[i])
			s.missed += lost
		}
	}
	return nil
}

// Drain delivers everything currently buffered, in timestamp order across CPUs, and returns without waiting.
func (s *Session) Drain(fn func(Event)) (n int, err error) {
	if time.Since(s.offsetAt) > offsetEvery {
		_ = s.refreshOffset() // keep the old offset if /proc/uptime hiccups
	}
	err = s.collect()
	// k-way merge; k is the CPU count, so a linear scan for the minimum is cheapest.
	for {
		best := -1
		for c, evs := range s.cpuEvs {
			if s.idx[c] < len(evs) && (best < 0 || evs[s.idx[c]].T < s.cpuEvs[best][s.idx[best]].T) {
				best = c
			}
		}
		if best < 0 {
			break
		}
		e := s.cpuEvs[best][s.idx[best]]
		s.idx[best]++
		e.T += s.offset
		fn(e)
		n++
	}
	for c, evs := range s.cpuEvs {
		s.idx[c] = 0
		if cap(evs) > 1<<13 { // give back burst-sized buffers (an Event is ~200 bytes; 64k of them per CPU pinned ~50 MB after a start-up backlog)
			s.cpuEvs[c] = nil
		} else {
			s.cpuEvs[c] = evs[:0]
		}
	}
	return n, err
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
		if err := s.collect(); err != nil {
			return 0, err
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
	files, _ := filepath.Glob(filepath.Join(s.inst, "per_cpu", "cpu*", "stats"))
	var total uint64
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		for _, l := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(l, "overrun:"); ok {
				n, _ := strconv.ParseUint(strings.TrimSpace(v), 10, 64)
				total += n
			}
		}
	}
	return max(total, s.missed)
}

func (s *Session) Close() error {
	_ = s.write("tracing_on", "0")
	_ = s.write("events/enable", "0")
	s.closePipes() // rmdir fails with EBUSY while the buffers are open
	return os.Remove(s.inst)
}
