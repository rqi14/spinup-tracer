package monitor

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"spinuptracer/internal/attrib"
)

// Who is reading and writing the SSD pools right now, for the Tools page. It costs nothing unless somebody is
// looking: a request to /api/pool-io keeps it on for poolWatch seconds, and meanwhile every poolEvery seconds
// the 2-second tick reads the I/O counters of all processes (/proc/<pid>/io) once. The pools' block devices are
// deliberately not traced: a busy SSD would cost CPU and could push array events out of the trace buffer.
//
// The counters do not say which device was used, so what is known to be on a spinning disk is taken off again
// (onAccess), and I/O done by shfs is replaced by the clients that asked for it (OnShare). Shares with exclusive
// access bypass shfs: /mnt/user/<share> is a link to the pool there, so programs do that I/O themselves.

const (
	poolWatch = 10.0
	poolEvery = 3.5  // every other tick
	poolMin   = 1000 // bytes/s below which a row is noise
	poolRows  = 15
)

type rw struct{ r, w int64 }

type poolDev struct{ name, device string }

type poolIO struct {
	devs  []poolDev
	until float64 // watched until; 0 = off

	share map[int]rw // client tid -> bytes through user shares, not on a tracked disk
	array map[int]rw // tid -> bytes in its counters that are not pool I/O: moved on a tracked disk, or written to FUSE

	prevT    float64 // 0 = no baseline yet
	prevProc map[int]rw
	ppid     map[int]int // of the processes in prevProc
	prevDev  map[string]rw
	res      PoolIO
	buf      []byte
}

type PoolDevRate struct {
	Name   string  `json:"name"`
	Device string  `json:"device"`
	Read   float64 `json:"read_bps"`
	Write  float64 `json:"write_bps"`
}

type PoolProcRate struct {
	Who       string  `json:"who"` // container, "vm:<name>" or process name
	Container bool    `json:"container"`
	Cmd       string  `json:"cmd"` // of the busiest process in the group
	Read      float64 `json:"read_bps"`
	Write     float64 `json:"write_bps"`
}

type PoolIO struct {
	Ready   bool           `json:"ready"`  // false until the first interval has been measured
	Traced  bool           `json:"traced"` // false: shfs could not be split up, array I/O not taken off
	Devices []PoolDevRate  `json:"devices"`
	Procs   []PoolProcRate `json:"procs"`
}

// PoolIO returns the latest measurement and keeps measuring for a few more seconds.
func (m *Monitor) PoolIO() PoolIO {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := &m.pool
	if len(p.devs) == 0 || m.o.Resolver == nil {
		return PoolIO{Devices: []PoolDevRate{}, Procs: []PoolProcRate{}}
	}
	if p.until == 0 {
		p.share, p.array = map[int]rw{}, map[int]rw{}
		p.res = PoolIO{Traced: true, Procs: []PoolProcRate{}}
		for _, d := range p.devs {
			p.res.Devices = append(p.res.Devices, PoolDevRate{Name: d.name, Device: d.device})
		}
	}
	p.until = m.clock() + poolWatch
	return p.res // samplePool replaces the slices, never edits them
}

func addRW(m map[int]rw, tid int, write bool, n int64) {
	x := m[tid]
	if write {
		x.w += n
	} else {
		x.r += n
	}
	m[tid] = x
}

// OnShare is told about file data that client tid moved through a FUSE file system; tracked: the file is on a
// tracked disk. Only shfs counts: what another server delivers may come from anywhere, a network mount for example.
func (m *Monitor) OnShare(server, tid int, write, tracked bool, n int64) {
	m.mu.Lock()
	on := m.pool.until != 0
	if on && write {
		// The kernel has already put a write to any FUSE file on the client's own counter (measured; reads are not).
		addRW(m.pool.array, tid, true, n)
	}
	m.mu.Unlock()
	if !on || tracked || m.o.Resolver.Lookup(server, "").Comm != "shfs" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pool.until != 0 {
		addRW(m.pool.share, tid, write, n)
	}
}

// onAccess notes what a process moved on a tracked disk by itself, in the way /proc/<pid>/io counts it: reads when
// they are sent to the device, writes when the page cache takes them.
func (p *poolIO) onAccess(a attrib.Access) {
	if p.until != 0 && a.Via == "direct" && a.Disk != a.Write {
		addRW(p.array, a.Proc.PID, a.Write, a.Bytes)
	}
}

// parseProcIO picks read_bytes and write_bytes out of /proc/<pid>/io.
func parseProcIO(b []byte) rw {
	num := func(key string) int64 {
		i := bytes.Index(b, []byte(key))
		if i < 0 {
			return 0
		}
		line, _, _ := bytes.Cut(b[i+len(key):], []byte("\n"))
		n, _ := strconv.ParseInt(string(bytes.TrimSpace(line)), 10, 64)
		return n
	}
	return rw{num("\nread_bytes:"), num("\nwrite_bytes:")}
}

// readProcs returns the counters of every process.
func (m *Monitor) readProcs() map[int]rw {
	list := m.o.ProcIO()
	out := make(map[int]rw, len(list))
	for _, x := range list {
		out[int(x[0])] = rw{x[1], x[2]}
	}
	return out
}

// ReadProcIO reads the counters of every process; it needs root.
func ReadProcIO(proc string) (out [][3]int64) {
	d, err := os.Open(proc)
	if err != nil {
		return nil
	}
	names, _ := d.Readdirnames(-1)
	d.Close()
	var buf []byte
	for _, n := range names {
		pid, err := strconv.Atoi(n)
		if err != nil {
			continue
		}
		b, err := readInto(proc+"/"+n+"/io", buf)
		buf = b
		if err == nil {
			c := parseProcIO(b)
			out = append(out, [3]int64{int64(pid), c.r, c.w})
		}
	}
	return out
}

// readDevs returns the bytes read and written per pool device since boot.
func (m *Monitor) readDevs(devs []poolDev) map[string]rw {
	out := map[string]rw{}
	for _, d := range devs {
		b, _ := os.ReadFile(filepath.Join(m.o.SysClassBlock, d.device, "stat"))
		if f := strings.Fields(string(b)); len(f) > 6 {
			r, _ := strconv.ParseInt(f[2], 10, 64)
			w, _ := strconv.ParseInt(f[6], 10, 64)
			out[d.device] = rw{r * 512, w * 512}
		}
	}
	return out
}

// parentOf returns the parent of a process as the last pass knew it, or from a recently seen fork.
func (m *Monitor) parentOf(pid int) int {
	if pp := m.pool.ppid[pid]; pp != 0 {
		return pp
	}
	if r, ok := m.o.Resolver.(interface{ Parent(int) int }); ok {
		return r.Parent(pid)
	}
	return 0
}

// owner maps a thread to its process. For one that is gone it is the nearest living ancestor, because that is
// where the kernel puts the counters of an exited child.
func (m *Monitor) owner(tid int, procs map[int]rw) int {
	if _, ok := procs[tid]; ok {
		return tid
	}
	if n := m.procField(tid, "status", "\nTgid:"); n != 0 {
		return n
	}
	for i, p := 0, m.parentOf(tid); i < 32 && p > 1; i, p = i+1, m.parentOf(p) {
		if _, ok := procs[p]; ok {
			return p
		}
	}
	return tid
}

// procField reads the number after key in /proc/<pid>/<file>, 0 if there is none.
func (m *Monitor) procField(pid int, file, key string) int {
	b, _ := os.ReadFile(m.o.Proc + "/" + strconv.Itoa(pid) + "/" + file)
	_, rest, _ := strings.Cut(string(b), key)
	line, _, _ := strings.Cut(rest, "\n")
	n, _ := strconv.Atoi(strings.TrimSpace(line))
	return n
}

// notePpids remembers the parents while the processes are alive: one read per process, not one per pass.
func (m *Monitor) notePpids(procs map[int]rw) {
	next := make(map[int]int, len(procs))
	for pid := range procs {
		pp, ok := m.pool.ppid[pid]
		if !ok {
			pp = m.procField(pid, "status", "\nPPid:")
		}
		next[pid] = pp
	}
	m.pool.ppid = next
}

// samplePool is called from Tick, right after the trace buffer was drained, so that the trace-derived byte counts
// and the process counters cover the same interval. Only Tick's goroutine touches prev* and buf.
func (m *Monitor) samplePool() {
	m.mu.Lock()
	p, now := &m.pool, m.clock()
	if p.until == 0 {
		m.mu.Unlock()
		return
	}
	if now > p.until { // nobody is looking any more
		*p = poolIO{devs: p.devs}
		m.mu.Unlock()
		return
	}
	dt := now - p.prevT
	if p.res.Ready && dt < poolEvery {
		m.mu.Unlock()
		return
	}
	share, array := p.share, p.array
	p.share, p.array = map[int]rw{}, map[int]rw{}
	devs := p.devs
	traced := m.traceOK && m.fuseTP && now >= m.pausedUntil
	m.mu.Unlock()

	procs, dev := m.readProcs(), m.readDevs(devs)
	first := p.prevT == 0
	prevProc, prevDev := p.prevProc, p.prevDev
	p.prevT, p.prevProc, p.prevDev = now, procs, dev
	if first || dt <= 0 {
		m.notePpids(procs)
		return
	}

	res := PoolIO{Ready: true, Traced: traced, Procs: m.poolProcs(procs, prevProc, share, array, dt, traced)}
	m.notePpids(procs) // only now: poolProcs needs the parents of processes that have just exited
	for _, d := range devs {
		a, b := prevDev[d.device], dev[d.device]
		res.Devices = append(res.Devices, PoolDevRate{d.name, d.device, float64(max(0, b.r-a.r)) / dt, float64(max(0, b.w-a.w)) / dt})
	}
	m.mu.Lock()
	p.res = res
	m.mu.Unlock()
}

// poolProcs turns the counters of one interval into rows, one per container or per host process name.
func (m *Monitor) poolProcs(cur, prev, share, array map[int]rw, dt float64, traced bool) []PoolProcRate {
	onArray := map[int]rw{}
	for tid, x := range array {
		pid := m.owner(tid, cur)
		y := onArray[pid]
		onArray[pid] = rw{y.r + x.r, y.w + x.w}
	}
	// An exited child's lifetime total is added to its parent; what earlier passes already showed is not new.
	seen := map[int]rw{}
	for pid, x := range prev {
		if _, alive := cur[pid]; !alive && x != (rw{}) {
			o := m.owner(pid, cur)
			y := seen[o]
			seen[o] = rw{y.r + x.r, y.w + x.w}
		}
	}
	left := func(total, array int64) int64 {
		// The trace and the counters are not read at the same instant, so a process busy on an array disk
		// leaves a small remainder: not pool activity.
		if n := total - array; n > total/20 {
			return n
		}
		return 0
	}
	type group struct {
		PoolProcRate
		top int64
	}
	groups := map[string]*group{}
	add := func(pid int, x rw, shared bool) {
		if x.r+x.w <= 0 {
			return
		}
		who := m.o.Resolver.Lookup(pid, "")
		// Kernel threads write out what processes handed over (already counted there) or serve docker.img.
		if who.Kernel || (traced && !shared && who.Comm == "shfs") {
			return
		}
		name := who.Container
		if name == "" {
			name = who.Comm
		}
		if name == "" {
			name = "(exited)"
		}
		key := name
		if who.Container != "" {
			key = "container:" + name
		}
		g := groups[key]
		if g == nil {
			g = &group{}
			g.Who, g.Container = name, who.Container != "" && !strings.HasPrefix(name, "vm:")
			groups[key] = g
		}
		g.Read += float64(x.r) / dt
		g.Write += float64(x.w) / dt
		if x.r+x.w > g.top {
			g.top, g.Cmd = x.r+x.w, who.Cmd
		}
	}
	for pid, x := range cur {
		// A process missing from the previous pass is new: all of its I/O is from this interval. So is a reused pid.
		a := prev[pid]
		if x.r < a.r || x.w < a.w {
			a = rw{}
		}
		add(pid, rw{left(x.r-a.r-seen[pid].r, onArray[pid].r), left(x.w-a.w-seen[pid].w, onArray[pid].w)}, false)
	}
	for tid, x := range share {
		add(m.owner(tid, cur), x, true)
	}
	out := []PoolProcRate{}
	for _, g := range groups {
		if g.Read+g.Write >= poolMin {
			out = append(out, g.PoolProcRate)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if a, b := out[i].Read+out[i].Write, out[j].Read+out[j].Write; a != b {
			return a > b
		}
		return out[i].Who < out[j].Who
	})
	return out[:min(len(out), poolRows)]
}
