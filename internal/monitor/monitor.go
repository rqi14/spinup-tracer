// Package monitor tracks which spinning disks are asleep, records every wake-up and (with the help of
// attributed accesses from internal/attrib) who caused it. It never touches array disks: it only reads
// emhttp's disks.ini, /proc/mdstat and /sys/class/block.
package monitor

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"spinuptracer/internal/appconf"
	"spinuptracer/internal/attrib"
	"spinuptracer/internal/trace"
)

const (
	maxWakes       = 5000
	maxTransitions = 40000
	maxNotes       = 500
	ringSeconds    = 180 // how long Access/ExecRec stay in memory (covers window + dirty look-back + defer)
	maxAccesses    = 100000
	maxExecs       = 20000
	maxTime        = 4.2e9 // 2103
	saveEvery      = 3600
)

// Execs that happen constantly and never explain a wake. Interesting names always stay.
var noiseExec = setOf("df", "runc", "udevadm", "sdspin", "mdcmd", "sleep", "date", "cat", "awk", "grep", "sed", "cut", "tr", "head", "tail", "wc",
	"sort", "uniq", "ps", "pgrep", "bash", "sh", "docker", "stat", "ls", "find", "readlink", "basename", "dirname", "logger", "timeout", "xargs",
	"jq", "curl", "flock", "mkdir", "rm", "cp", "mv")
var interestingExec = setOf("smartctl", "hdparm", "sdparm", "ffprobe", "ffmpeg", "rsync", "smartd")

func setOf(s ...string) map[string]bool {
	m := make(map[string]bool, len(s))
	for _, x := range s {
		m[x] = true
	}
	return m
}

type Options struct {
	DataDir       string               // "" = don't persist
	DisksIni      string               // default /var/local/emhttp/disks.ini
	VarIni        string               // default /var/local/emhttp/var.ini
	Mdstat        string               // default /proc/mdstat
	Cron          []string             // crontabs of the host, as patterns; default Unraid's
	SysClassBlock string               // default /sys/class/block
	SysFsBtrfs    string               // default /sys/fs/btrfs
	ZFS           []trace.Zpool        // from (*Monitor).ZFS; empty = off
	ZFSVersion    string               // default /sys/module/zfs/version
	DirtyLookback time.Duration        // default 60s
	Defer         time.Duration        // default 20s; 0 or negative = finalize wake attribution synchronously (tests)
	Clock         func() float64       // unix seconds; default time.Now
	Remote        func(pid int) string // user@machine behind a Samba (smbd) process; nil = feature off
	Proc          string               // default /proc
	Resolver      attrib.Resolver      // names the processes in the pool activity; nil = feature off
	Isolation     string               // why the daemon still has root; "" = it has given it up
	APIError      string               // why the port for dashboards is not open although it is switched on

	// What needs root; the daemon hands in the helper process. nil = done here.
	ProcIO    func() [][3]int64 // pid, bytes read, bytes written
	CronLines func() []string
	Store     Store
	Apps      func() (map[string][]appconf.Task, error) // nil = not allowed
}

// Counters are the cumulative md read/write counts of one array disk.
type Counters struct{ Reads, Writes int64 }

type Transition struct {
	T       float64 `json:"t"`
	Disk    string  `json:"disk"`
	To      string  `json:"to"` // "asleep" | "awake"
	Base    bool    `json:"base,omitempty"`
	GapFrom float64 `json:"gap_from,omitempty"`
	Legacy  bool    `json:"legacy,omitempty"`
}

type Note struct {
	T0   float64 `json:"t0"`
	T1   float64 `json:"t1"`
	Text string  `json:"text"`
	Kind string  `json:"kind"` // "note" | "pause"
}

// Wake is one asleep->awake transition. Attribution is raw JSON so wakes written by the Python version
// (different shape) survive a load/save round trip untouched, together with any fields we do not know.
type Wake struct {
	ID          int             `json:"id"`
	T           float64         `json:"t"`
	Observed    float64         `json:"observed"`
	Disk        string          `json:"disk"`
	Paused      bool            `json:"paused"`
	Reads       int64           `json:"reads"`
	Writes      int64           `json:"writes"`
	HadIO       bool            `json:"had_io"`
	Note        *string         `json:"note"`
	Expected    bool            `json:"expected"`
	Attribution json.RawMessage `json:"attribution"`
	Legacy      bool            `json:"legacy,omitempty"`
	Pending     bool            `json:"pending,omitempty"` // the cause is worked out when the disk has had time to start
	extra       map[string]json.RawMessage
	group       string   // key of what caused it, see groupLocked
	chain       []string // command lines of its parents
	why         cause
	who, said   string // see words; all set together
	own         []int  // see ownOf
	progs       []string
}

func (w *Wake) UnmarshalJSON(b []byte) error {
	type plain Wake
	if err := json.Unmarshal(b, (*plain)(w)); err != nil {
		return err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(b, &all); err != nil {
		return err
	}
	known, _ := json.Marshal((*plain)(w))
	var km map[string]json.RawMessage
	_ = json.Unmarshal(known, &km)
	for k := range km {
		delete(all, k)
	}
	w.extra = nil
	if len(all) > 0 {
		w.extra = all
	}
	return nil
}

func (w Wake) MarshalJSON() ([]byte, error) {
	type plain Wake
	b, err := json.Marshal(plain(w))
	if err != nil || len(w.extra) == 0 {
		return b, err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	for k, v := range w.extra {
		if _, ok := m[k]; !ok {
			m[k] = v
		}
	}
	return json.Marshal(m)
}

type disk struct {
	name, typ, device string
	idx               int // md index in /proc/mdstat, -1 = none (pool disks)
	devs              []uint32
	state             string // "" until first sample
	since             float64
	ctr               Counters
	hasCtr            bool
	firstAct, lastAct float64
	asleepAt          float64 // when this process saw the disk go to sleep; 0 = unknown (e.g. it was already asleep at start)
	pendR, pendW      int64

	// How busy the disk was in the current 5 minutes, see busy.go: counted up to busyMark.
	busyMark, busySecs, awakeSecs float64

	delay      int64 // spin-down delay in seconds, 0 = never; see uses.go
	delayKnown bool
	ownDelay   bool    // set for this disk, not the default of the server
	lastIO     float64 // when the read and write counters last changed; 0 = not seen yet
	last       lastUse
	arraySeen  bool // see arrayUseLocked

	// For Prometheus, see Metrics: since this process started, because the history is pruned and counters must only grow.
	sleptSecs, seenSecs, usedSecs float64
	woke                          int
}

type Monitor struct {
	o   Options
	mu  sync.Mutex
	loc *time.Location

	disks map[string]*disk
	order []string // disks.ini order, for deterministic iteration
	array arrayWork

	holding func(match func(dev uint32, write bool) bool) *attrib.Access // see SetHolding

	transitions []Transition
	wakes       []Wake
	notes       []Note
	busy        map[string]*BusyLog // by disk name
	moved       map[string]*BusyLog // see sampleMoved
	movedAt     int64               // number of the 5 minutes seen last; only Tick uses this and the next
	movedPrev   map[string]rw       // counters by device
	delays      map[string][3]int64 // disk -> its spin-down delay in seconds, when it was changed to that (0 = before the first look), and the one before (0 = not known)
	wakeSeq     int
	lastSeen    float64
	gapAt       float64              // when the last gap ended, see noticeGap
	running     func() time.Duration // stands still while the server is suspended, unlike the clock
	ranAt       time.Duration        // when countAt was
	pend        map[int]float64      // wake id -> time at which its attribution is finalized
	floors      map[int]float64      // wake id -> earliest time that may count for it (the disk was awake before that)

	acc   []attrib.Access
	execs []attrib.ExecRec

	// Last file contents and their parse results: when the bytes are identical the parse is skipped.
	lastIni, lastMd []byte
	lastStates      map[string]string
	lastByIdx       map[int]Counters
	iniBuf, mdBuf   []byte // scratch buffers reused by every Sample, so an idle tick allocates (almost) nothing

	asleepDevs atomic.Pointer[map[uint32]bool]     // true: devs of tracked disks that are spun down; false: awake, but a write wakes a parity disk. Rebuilt only on a state flip
	wokeDevs   atomic.Pointer[map[wokeKey]float64] // see JustWoke; rebuilt together

	dirty       bool // state changed since the last Save; an unchanged history is not rewritten
	pausedUntil float64
	started     float64
	lastSave    float64
	events      int64
	countAt     float64 // see countLocked
	lost        uint64  // events the kernel trace buffer dropped (cumulative)
	lostAt      float64 // when lost last grew; 0 = never
	usage       usageRing
	pool        poolIO
	uses        useBook
	apps        appBook

	adviceMu   sync.Mutex // guards the next two
	advice     AdviceList
	adviceAt   float64
	dataDirErr error
	saveErr    error // of the last attempt

	traceOK     bool
	traceLag    float64
	fuseTP      bool
	lastSampErr string
}

func New(o Options) *Monitor {
	if o.DisksIni == "" {
		o.DisksIni = "/var/local/emhttp/disks.ini"
	}
	if o.VarIni == "" {
		o.VarIni = "/var/local/emhttp/var.ini"
	}
	if o.Mdstat == "" {
		o.Mdstat = "/proc/mdstat"
	}
	if o.Cron == nil {
		o.Cron = CronFiles
	}
	if o.SysClassBlock == "" {
		o.SysClassBlock = "/sys/class/block"
	}
	if o.SysFsBtrfs == "" {
		o.SysFsBtrfs = "/sys/fs/btrfs"
	}
	if o.ZFSVersion == "" {
		o.ZFSVersion = "/sys/module/zfs/version"
	}
	if o.Proc == "" {
		o.Proc = "/proc"
	}
	if o.DirtyLookback <= 0 {
		o.DirtyLookback = 60 * time.Second
	}
	if o.Defer == 0 {
		o.Defer = 20 * time.Second
	}
	if o.Clock == nil {
		o.Clock = func() float64 { return float64(time.Now().UnixNano()) / 1e9 }
	}
	if o.Store == nil {
		o.Store = DirStore(o.DataDir)
	}
	if o.ProcIO == nil {
		o.ProcIO = func() [][3]int64 { return ReadProcIO(o.Proc) }
	}
	start := time.Now()
	m := &Monitor{o: o, running: func() time.Duration { return time.Since(start) }, loc: time.Local, disks: map[string]*disk{}, busy: map[string]*BusyLog{}, moved: map[string]*BusyLog{}, delays: map[string][3]int64{}, pend: map[int]float64{}, floors: map[int]float64{},
		iniBuf: make([]byte, 0, 8192), mdBuf: make([]byte, 0, 4096)}
	if o.CronLines == nil {
		m.o.CronLines = func() []string { return ReadCron(m.o.Cron) }
	}
	m.started = o.Clock()
	m.lastSave = m.started
	m.uses = useBook{spans: map[string]map[string][]span{}, from: m.started, labels: map[int]procLabel{}, dirt: map[uint32]dirtier{}, about: map[string]*about{}}
	if o.DataDir != "" {
		if m.dataDirErr = ValidateDataDir(o.DataDir); m.dataDirErr == nil {
			m.load()
		}
	}
	return m
}

// onArray reports whether p is /mnt/user, /mnt/user0 or /mnt/disk<N> (or below one of them).
func onArray(p string) bool {
	rest, ok := strings.CutPrefix(p, "/mnt/")
	if !ok {
		return false
	}
	first, _, _ := strings.Cut(rest, "/")
	if first == "user" || first == "user0" {
		return true
	}
	n, ok := strings.CutPrefix(first, "disk")
	return ok && allDigits(n)
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

// ValidateDataDir refuses paths that would write to the array (spinning disks up and filling them).
func ValidateDataDir(p string) error {
	if p != "" && !strings.HasPrefix(p, "/") && !filepath.IsAbs(p) {
		return fmt.Errorf("data dir %q is not a full path", p)
	}
	if onArray(filepath.ToSlash(filepath.Clean(p))) {
		return fmt.Errorf("data dir %q is on the array; use an SSD pool", p)
	}
	return nil
}

func (m *Monitor) clock() float64 { return m.o.Clock() }

// ---------------------------------------------------------------- disks.ini / mdstat / sysfs

type iniSection struct {
	name string
	kv   map[string]string
}

// parseINI reads Unraid's disks.ini: `["name"]` headers and `key="value"` lines.
func parseINI(text string) []iniSection {
	var out []iniSection
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(make([]byte, 1<<16), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			out = append(out, iniSection{strings.Trim(line[1:len(line)-1], `"`), map[string]string{}})
		} else if k, v, ok := strings.Cut(line, "="); ok && len(out) > 0 {
			out[len(out)-1].kv[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	return out
}

// parseMdstat returns the cumulative counters per md index (rdevReads.N / rdevWrites.N).
func parseMdstat(text string) map[int]Counters {
	reads, writes := map[int]int64{}, map[int]int64{}
	for _, line := range strings.Split(text, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil {
			continue
		}
		dst := reads
		idx, ok := strings.CutPrefix(k, "rdevReads.")
		if !ok {
			if idx, ok = strings.CutPrefix(k, "rdevWrites."); !ok {
				continue
			}
			dst = writes
		}
		if i, err := strconv.Atoi(idx); err == nil {
			dst[i] = n
		}
	}
	out := map[int]Counters{}
	for i, r := range reads {
		if w, ok := writes[i]; ok {
			out[i] = Counters{r, w}
		}
	}
	return out
}

// readDev parses /sys/class/block/<name>/dev ("9:1") into the kernel's major<<20|minor.
func (m *Monitor) readDev(name string) (uint32, bool) {
	b, err := os.ReadFile(filepath.Join(m.o.SysClassBlock, name, "dev"))
	if err != nil {
		return 0, false
	}
	ma, mi, ok := strings.Cut(strings.TrimSpace(string(b)), ":")
	if !ok {
		return 0, false
	}
	a, e1 := strconv.ParseUint(ma, 10, 32)
	c, e2 := strconv.ParseUint(mi, 10, 32)
	if e1 != nil || e2 != nil {
		return 0, false
	}
	return uint32(a)<<20 | uint32(c), true
}

// isPartSuffix matches "1" and "p1": what follows the device name in sdb1 / nvme0n1p1.
func isPartSuffix(s string) bool { return allDigits(strings.TrimPrefix(s, "p")) }

// partitionDevs: the device itself plus its partitions (sdb1, nvme0n1p1). A plain prefix match would also
// catch sdba, hence the suffix check.
func (m *Monitor) partitionDevs(device string) []uint32 {
	var out []uint32
	if d, ok := m.readDev(device); ok {
		out = append(out, d)
	}
	ents, _ := os.ReadDir(m.o.SysClassBlock)
	for _, e := range ents {
		if rest, ok := strings.CutPrefix(e.Name(), device); ok && isPartSuffix(rest) {
			if d, ok := m.readDev(e.Name()); ok {
				out = append(out, d)
			}
		}
	}
	return out
}

// Discover (re)builds the disk list. Runtime state of disks that were already known is kept.
func (m *Monitor) Discover() error {
	b, err := os.ReadFile(m.o.DisksIni)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	next, order := map[string]*disk{}, []string(nil)
	m.pool.devs = nil
	for _, s := range parseINI(string(b)) {
		kv := s.kv
		if kv["type"] == "Cache" && kv["rotational"] == "0" && kv["device"] != "" {
			m.pool.devs = append(m.pool.devs, poolDev{s.name, kv["device"], kv["fsStatus"] == "Mounted"})
		}
		if kv["rotational"] != "1" || kv["device"] == "" || kv["type"] == "Flash" {
			continue
		}
		d := m.disks[s.name]
		if d == nil {
			d = &disk{name: s.name}
		}
		d.typ, d.device, d.idx, d.devs = kv["type"], kv["device"], -1, nil
		if i, err := strconv.Atoi(kv["idx"]); err == nil && (kv["type"] == "Data" || kv["type"] == "Parity") {
			d.idx = i
		}
		switch kv["type"] {
		case "Parity": // no filesystem of its own; wake attribution uses the data disks' devs
		case "Data":
			for _, n := range []string{kv["deviceSb"], fmt.Sprintf("md%dp1", d.idx), fmt.Sprintf("md%d", d.idx)} {
				if n == "" {
					continue
				}
				if dev, ok := m.readDev(n); ok {
					d.devs = []uint32{dev}
					break
				}
			}
		default:
			d.devs = m.partitionDevs(kv["device"])
		}
		if p := m.zpoolOf(d.devs...).Dev; p != 0 { // what programs write, before it reaches any member
			d.devs = append(d.devs, p)
		}
		next[s.name] = d
		order = append(order, s.name)
	}
	m.disks, m.order = next, order
	m.lastIni, m.lastMd = nil, nil // new disk list: force the next Sample to observe again
	m.rebuildAsleepLocked()
	m.rebuildUsersLocked()
	m.uses.delays = 0
	m.readDelaysLocked(m.clock())
	return nil
}

// Devs returns every tracked kernel dev number, for the trace filter.
func (m *Monitor) Devs() []uint32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	seen := map[uint32]bool{}
	var out []uint32
	for _, n := range m.order {
		for _, d := range m.disks[n].devs {
			if !seen[d] {
				seen[d] = true
				out = append(out, d)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// Dirs tells where the file systems on the tracked devices are mounted. Unraid names the directory after the disk.
func (m *Monitor) Dirs() map[uint32]string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[uint32]string{}
	for n, d := range m.disks {
		for _, dev := range d.devs {
			out[dev] = "/mnt/" + n
		}
	}
	return out
}

// rebuildAsleepLocked recomputes the set read by DevAsleep and WriteWakes. Called only when some disk changes state.
func (m *Monitor) rebuildAsleepLocked() {
	set, woke := map[uint32]bool{}, map[wokeKey]float64{}
	for _, d := range m.disks {
		devs, writesOnly := m.devSet(d)
		if d.state == "awake" {
			for dv := range devs {
				for _, k := range []wokeKey{{dv, true}, {dv, writesOnly}} {
					woke[k] = max(woke[k], d.since+winAfter)
				}
			}
		}
		if d.state != "asleep" {
			continue
		}
		for dv := range devs {
			set[dv] = set[dv] || !writesOnly
		}
	}
	m.asleepDevs.Store(&set)
	m.wokeDevs.Store(&woke)
}

type wokeKey struct {
	dev   uint32
	write bool
}

// JustWoke reports whether an access to dev at time t still goes into the record of a wake-up that was seen already, see
// attribute. As cheap as DevAsleep. 20 seconds of every 10 minutes count as well: a disk that never sleeps would
// never get a path otherwise. They are at another place each time, so that what runs by the clock is neither always
// missed nor always has to share the lookups.
func (m *Monitor) JustWoke(dev uint32, write bool, t float64) bool {
	p := m.wokeDevs.Load()
	slot := int64(t) / 600
	return int64(t)%600/20 == slot*7%30 || p != nil && t <= (*p)[wokeKey{dev, write}]
}

// DevAsleep reports whether dev belongs to a tracked disk that is currently spun down. It takes no lock:
// the correlator calls it on the trace hot path.
func (m *Monitor) DevAsleep(dev uint32) bool {
	p := m.asleepDevs.Load()
	if p == nil {
		return false
	}
	return (*p)[dev]
}

// WriteWakes reports whether a write to dev wakes a disk: dev itself, or a parity disk. As cheap as DevAsleep.
func (m *Monitor) WriteWakes(dev uint32) bool {
	p := m.asleepDevs.Load()
	if p == nil {
		return false
	}
	_, ok := (*p)[dev]
	return ok
}

// ---------------------------------------------------------------- ingest

// OnAccess appends; the ring is pruned by age on the 2-second tick. A process streaming from a disk
// produces thousands of accesses a second, so an access that continues one of the last few entries
// (same process, device, file, direction, within 100 ms) is folded into it instead of stored, and the
// ring has a hard cap as a last resort.
func (m *Monitor) OnAccess(a attrib.Access) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events++
	m.pool.onAccess(a)
	m.useAccess(&a)
	for i := len(m.acc) - 1; i >= 0 && i >= len(m.acc)-4; i-- {
		p := &m.acc[i]
		if p.Proc.PID == a.Proc.PID && p.Proc.Remote == a.Proc.Remote && p.Name == a.Name && p.Dev == a.Dev && p.Ino == a.Ino && (a.Ino != 0 || p.Path == a.Path) && p.FS == a.FS && p.Disk == a.Disk && p.Write == a.Write &&
			p.Meta == a.Meta && p.Via == a.Via && p.Op == a.Op && a.T-p.T < 0.1 && a.T >= p.T {
			p.Bytes += a.Bytes
			p.N = max(p.N, 1) + max(a.N, 1)
			return
		}
	}
	if len(m.acc) >= maxAccesses {
		m.trimAccLocked()
	}
	m.acc = append(m.acc, a)
}

// trimAccLocked makes room in a full ring by dropping the older half. A backup of one disk fills it in seconds, so the
// first accesses of each process to every disk that sleeps, or whose wake-up is still to be explained, stay: one of them
// is the cause.
func (m *Monitor) trimAccLocked() {
	from := map[uint32][]float64{} // since when; what happened before belongs to the time before the disk went to sleep
	want := func(d *disk, t float64) {
		if d == nil {
			return
		}
		devs, _ := m.devSet(d)
		for dv := range devs {
			from[dv] = append(from[dv], t)
		}
	}
	for _, d := range m.disks {
		if d.state == "asleep" {
			want(d, d.asleepAt)
		}
	}
	for i := len(m.wakes) - 1; i >= 0 && len(m.wakes)-i <= 1000; i-- {
		if w := &m.wakes[i]; w.Pending {
			want(m.disks[w.Disk], m.floors[w.ID])
		}
	}
	type kind struct {
		dev         uint32
		disk, write bool
		pid, part   int
	}
	n, half, kept := map[kind]int{}, len(m.acc)/2, 0
	// By time: a read through a user share arrives only when it is answered, and the first one counts.
	slices.SortStableFunc(m.acc[:half], func(a, b attrib.Access) int { return cmp.Compare(a.T, b.T) })
	most := maxAccesses / 4 / max(1, len(from)) / 4 // each device, for each of: read or written, on the disk or only in memory
	for _, a := range m.acc[:half] {
		k := kind{a.Dev, a.Disk, a.Write, a.Proc.PID, 0}
		if !a.Disk { // a write that is saved to the disk later: the last ones before that count
			k.part = 1 + int(a.T)/20
		}
		for _, t := range from[a.Dev] { // a parity disk can be asleep for longer than the data disk: the first ones of each
			if a.Disk && a.T >= t {
				k.part++
			}
		}
		all := kind{a.Dev, a.Disk, a.Write, 0, -1} // reads must not push out writes: only those wake a parity disk
		if from[a.Dev] != nil && k.part > 0 && n[k] < 100 && n[all] < most {
			n[k]++
			n[all]++
			m.acc[kept] = a
			kept++
		}
	}
	kept += copy(m.acc[kept:], m.acc[half:])
	clear(m.acc[kept:])
	m.acc = m.acc[:kept]
}

// OnExec drops noise right here (df/bash/sleep run dozens of times a second).
func (m *Monitor) OnExec(e attrib.ExecRec) {
	exe := path.Base(e.Exe)
	if noiseExec[exe] && !interestingExec[exe] || strings.HasPrefix(e.Exe, "/proc/self/fd/") { // the container runtime starts itself
		return
	}
	e.Exe = exe
	m.mu.Lock()
	m.events++
	if len(m.execs) >= maxExecs {
		m.execs = dropFront(m.execs, maxExecs/2)
	}
	m.execs = append(m.execs, e)
	m.mu.Unlock()
}

func (m *Monitor) SetTraceStatus(ok bool, lagSeconds float64, fuseTracepoints bool) {
	m.mu.Lock()
	m.traceOK, m.traceLag, m.fuseTP = ok, lagSeconds, fuseTracepoints
	m.mu.Unlock()
}

// housekeep is the periodic work besides sampling: finalize wakes whose defer time has passed and prune the rings.
func (m *Monitor) housekeep() {
	if m.o.Remote != nil && m.smbSoon() {
		m.o.Remote(0) // asks Samba now, without the lock; the names for the records then come from its cache
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.clock()
	m.countLocked(now)
	for id, due := range m.pend {
		if now >= due && (now >= due+maxPostpone || !m.heldLocked(id)) {
			m.finalizeLocked(id)
		}
	}
	cut := now - ringSeconds
	i := 0
	for i < len(m.acc) && m.acc[i].T < cut {
		i++
	}
	m.acc = dropFront(m.acc, i)
	if cap(m.acc) > 4096 && len(m.acc) < cap(m.acc)/4 { // give back what a burst needed
		m.acc = append(make([]attrib.Access, 0, 2*len(m.acc)), m.acc...)
	}
	i = 0
	for i < len(m.execs) && m.execs[i].T < cut {
		i++
	}
	m.execs = dropFront(m.execs, i)
}

// smbSoon: a record is due and a Samba process was among those that used a disk.
func (m *Monitor) smbSoon() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.clock()
	for _, due := range m.pend {
		if now >= due {
			return slices.ContainsFunc(m.acc, func(a attrib.Access) bool { return isSmbd(a.Proc.Comm) })
		}
	}
	return false
}

// maxPostpone is how much longer a record stays open while a request that used the disk is not finished: the accesses
// must still be in the rings then.
const maxPostpone = 55

// SetHolding installs the correlator's view of unfinished requests, see Correlator.Holding. It is called in Tick and Stop.
func (m *Monitor) SetHolding(fn func(match func(dev uint32, write bool) bool) *attrib.Access) {
	m.holding = fn
}

// heldLocked: a request through a user share has used the disk of this wake-up and still waits, perhaps for the next disk.
func (m *Monitor) heldLocked(id int) bool {
	if m.holding == nil {
		return false
	}
	for i := len(m.wakes) - 1; i >= 0; i-- {
		if m.wakes[i].ID == id {
			return m.diskHeldLocked(m.disks[m.wakes[i].Disk]) != nil
		}
	}
	return false
}

func (m *Monitor) diskHeldLocked(d *disk) *attrib.Access {
	if m.holding == nil || d == nil {
		return nil
	}
	devs, writesOnly := m.devSet(d)
	return m.holding(func(dev uint32, write bool) bool { return devs[dev] && (write || !writesOnly) })
}

// dropFront removes the first n elements in place (no reallocation) and zeroes the tail so the strings
// the dropped records point to can be collected.
func dropFront[T any](s []T, n int) []T {
	if n <= 0 {
		return s
	}
	k := copy(s, s[n:])
	clear(s[k:])
	return s[:k]
}

// readInto reads a whole small file into dst's backing array (growing it only if needed).
func readInto(path string, dst []byte) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return dst[:0], err
	}
	defer f.Close()
	dst = dst[:0]
	for {
		if len(dst) == cap(dst) {
			dst = append(dst, 0)[:len(dst)]
		}
		n, err := f.Read(dst[len(dst):cap(dst)])
		dst = dst[:len(dst)+n]
		if err == io.EOF {
			return dst, nil
		} else if err != nil {
			return dst, err
		}
	}
}

// ---------------------------------------------------------------- sampling

// Sample does one pass over the real files. If neither file changed since the last pass, nothing is parsed.
// It must not be called concurrently with itself (it reuses scratch buffers); Tick is its only caller.
func (m *Monitor) Sample() error {
	m.mu.Lock()
	empty := len(m.disks) == 0
	m.mu.Unlock()
	if empty {
		if err := m.Discover(); err != nil {
			return err
		}
	}
	ini, err := readInto(m.o.DisksIni, m.iniBuf)
	m.iniBuf = ini
	if err != nil {
		return err
	}
	md, _ := readInto(m.o.Mdstat, m.mdBuf) // may be absent; then there are simply no counters
	m.mdBuf = md

	m.mu.Lock()
	iniSame, mdSame := bytes.Equal(ini, m.lastIni), bytes.Equal(md, m.lastMd)
	if iniSame && mdSame {
		m.mu.Unlock()
		return nil
	}
	if !iniSame {
		m.lastIni = append(m.lastIni[:0], ini...)
		m.lastStates = map[string]string{}
		for _, s := range parseINI(string(ini)) {
			switch s.kv["spundown"] {
			case "1":
				m.lastStates[s.name] = "asleep"
			case "":
			default:
				m.lastStates[s.name] = "awake"
			}
		}
		m.readDelaysLocked(m.clock())
	}
	if !mdSame {
		m.lastMd = append(m.lastMd[:0], md...)
		m.lastByIdx = parseMdstat(string(md))
		m.array = parseArrayWork(string(md))
	}
	counters := map[string]Counters{}
	for n, d := range m.disks {
		if c, ok := m.lastByIdx[d.idx]; ok && d.idx >= 0 {
			counters[n] = c
		}
	}
	states := m.lastStates
	m.mu.Unlock()
	m.Observe(counters, states)
	return nil
}

// Observe is the testable core of Sample: counters and states keyed by disk name.
func (m *Monitor) Observe(counters map[string]Counters, states map[string]string) {
	now := m.clock()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.countLocked(now) // the time until now belongs to the state until now
	flipped := false
	defer func() {
		if flipped {
			m.rebuildAsleepLocked()
		}
	}()
	for _, name := range m.order {
		d := m.disks[name]
		m.busyUpTo(d, now)
		if c, ok := counters[name]; ok {
			if d.hasCtr && c != d.ctr {
				if d.firstAct == 0 || now-d.lastAct > 20 {
					d.firstAct, d.pendR, d.pendW = now, 0, 0
				}
				d.lastAct, d.lastIO = now, now
				m.touchedLocked(d)
				d.busySecs += sampleSecs
				d.usedSecs += sampleSecs
				d.pendR += max(0, c.Reads-d.ctr.Reads)
				d.pendW += max(0, c.Writes-d.ctr.Writes)
				m.arrayUseLocked(d, now)
			}
			d.ctr, d.hasCtr = c, true
		}
		st := states[name]
		if st == "" || st == d.state {
			continue
		}
		prev := d.state
		if x := now - m.gapAt; prev == "asleep" && st == "awake" && x >= 0 && x < 30 {
			prev = "" // after a suspend the first look can still be at the states from before it
		}
		d.state, d.since = st, now
		flipped = true
		if st == "asleep" {
			// Whatever happened before the spin-down belongs to the previous awake period, not to the next wake.
			d.asleepAt = 0
			if prev != "" {
				d.asleepAt = now
			}
			d.firstAct, d.lastAct, d.pendR, d.pendW = 0, 0, 0, 0
			d.last = lastUse{}
		}
		tr := Transition{T: now, Disk: name, To: st}
		if prev == "" {
			// Just started: keep "since" from history if this is still the state the disk last changed into,
			// and mark the record as a baseline so the downtime gap is not counted in stats.
			for i := len(m.transitions) - 1; i >= 0; i-- {
				if x := m.transitions[i]; x.Disk == name {
					if x.To != st {
						break
					}
					if !x.Base {
						d.since = x.T
						break
					}
				}
			}
			tr.Base, tr.GapFrom = true, m.lastSeen
		}
		m.transitions = append(m.transitions, tr)
		m.dirty = true
		if len(m.transitions) > maxTransitions {
			m.transitions = dropOldest(m.transitions, 1000)
		}
		if prev == "asleep" && st == "awake" {
			d.lastIO = now
			m.recordWake(d, now)
		}
	}
}

// dropOldest drops the first n records, but not the last one of a disk: a disk that has slept ever since would have no
// state at all.
func dropOldest(trs []Transition, n int) []Transition {
	last := map[string]int{}
	for i, t := range trs {
		last[t.Disk] = i
	}
	var out []Transition
	for i, t := range trs {
		if i >= n || last[t.Disk] == i {
			out = append(out, t)
		}
	}
	return out
}

func (m *Monitor) recordWake(d *disk, now float64) {
	t := now
	hadIO := d.firstAct != 0 && now-d.firstAct < 60
	if hadIO {
		t = d.firstAct
	}
	m.wakeSeq++
	d.woke++
	w := Wake{ID: m.wakeSeq, T: t, Observed: now, Disk: d.name, Paused: now < m.pausedUntil,
		Reads: d.pendR, Writes: d.pendW, HadIO: hadIO, Pending: true}
	d.firstAct, d.lastAct, d.pendR, d.pendW = 0, 0, 0, 0
	m.wakes = append(m.wakes, w)
	if len(m.wakes) > maxWakes {
		m.wakes = append([]Wake(nil), m.wakes[200:]...)
	}
	m.pend[w.ID] = now + m.o.Defer.Seconds()
	m.floors[w.ID] = d.asleepAt
	if m.o.Defer <= 0 {
		m.finalizeLocked(w.ID)
	}
}

// ---------------------------------------------------------------- pause / notes

func (m *Monitor) Paused() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.clock() < m.pausedUntil
}

// Pause turns attribution tracing off for the given minutes (clamped to 1..720); state sampling keeps running.
func (m *Monitor) Pause(minutes int) float64 {
	minutes = max(1, min(720, minutes))
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.clock()
	m.endPausesLocked(now)
	m.pausedUntil = now + float64(minutes)*60
	m.addNote(Note{now, m.pausedUntil, "Monitoring paused (attribution tracing off, state sampling continues)", "pause"})
	return m.pausedUntil
}

func (m *Monitor) Resume() {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.clock()
	m.pausedUntil = 0
	m.dirty = true
	m.endPausesLocked(now)
}

// endPausesLocked cuts the notes of a pause that still runs: they hide the time they cover.
func (m *Monitor) endPausesLocked(now float64) {
	for i := range m.notes {
		if m.notes[i].Kind == "pause" && m.notes[i].T1 > now {
			m.notes[i].T1 = now
		}
	}
}

// Note marks the next `minutes` as expected activity; wakes inside get the text and expected=true.
func (m *Monitor) Note(text string, minutes int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.clock()
	m.addNote(Note{now, now + float64(max(1, minutes))*60, text, "note"})
}

func (m *Monitor) addNote(n Note) {
	m.dirty = true
	m.notes = append(m.notes, n)
	if len(m.notes) > maxNotes {
		m.notes = append([]Note(nil), m.notes[100:]...)
	}
}

// ---------------------------------------------------------------- persistence

type stateFile struct {
	Transitions []Transition        `json:"transitions"`
	Wakes       []Wake              `json:"wakes"`
	Notes       []Note              `json:"notes"`
	Busy        map[string]*BusyLog `json:"busy,omitempty"`
	Moved       map[string]*BusyLog `json:"moved,omitempty"`
	Delays      map[string][3]int64 `json:"delays,omitempty"`

	Uses     map[string]map[string][]span `json:"uses,omitempty"`
	UsesFrom float64                      `json:"uses_from,omitempty"`
	About    map[string]*about            `json:"about,omitempty"`
	AppRuns  map[string][]appconf.Task    `json:"app_runs,omitempty"`

	WakeSeq  int     `json:"wake_seq"`
	LastSeen float64 `json:"last_seen"`
	MaskV    int     `json:"mask_v"` // attrib.MaskVersion it was written with
}

// sane removes what no version writes. Others can often write to appdata, and a time far in the future would keep loops
// over days busy for ever.
func (s *stateFile) sane() {
	ok := func(ts ...float64) bool {
		for _, t := range ts {
			if !(t >= 0 && t < maxTime) {
				return false
			}
		}
		return true
	}
	s.Transitions = slices.DeleteFunc(s.Transitions, func(t Transition) bool { return !ok(t.T, t.GapFrom) })
	s.Wakes = slices.DeleteFunc(s.Wakes, func(w Wake) bool { return !ok(w.T) })
	for i := range s.Wakes {
		s.Wakes[i].Pending = false // the evidence was in memory
	}
	s.Notes = slices.DeleteFunc(s.Notes, func(n Note) bool { return !ok(n.T0, n.T1) })
	for _, logs := range []map[string]*BusyLog{s.Busy, s.Moved} {
		for n, l := range logs {
			if l == nil || len(l.Pct) > busyKeep || !ok(float64(l.From)*busyStep) {
				delete(logs, n)
			}
		}
	}
	for n, d := range s.Delays {
		if !ok(float64(d[0]), float64(d[1])) {
			delete(s.Delays, n)
		}
	}
	for _, by := range s.Uses {
		for k, v := range by {
			if v = slices.DeleteFunc(v, func(p span) bool { return !ok(float64(p[0]), float64(p[1])) || p[1] < p[0] }); len(v) == 0 {
				delete(by, k)
			} else {
				by[k] = v
			}
		}
	}
	for k, r := range s.AppRuns {
		s.AppRuns[k] = slices.DeleteFunc(r, func(t appconf.Task) bool { return !ok(t.Start, t.End) })
	}
	for k, b := range s.About {
		if b == nil {
			delete(s.About, k)
		} else if b.File == nil {
			b.File = map[string]string{}
		}
		if b != nil {
			for d, l := range b.From {
				l = slices.DeleteFunc(l, func(v visit) bool { return !ok(float64(v.T)) })
				b.From[d] = l[:min(len(l), maxFrom)]
			}
			for d, a := range b.App {
				if !ok(float64(a.First), float64(a.Last)) || !contains(appShares, a.Share) {
					delete(b.App, d)
				}
			}
		}
	}
	if !ok(s.UsesFrom) {
		s.UsesFrom = 0
	}
	if !ok(s.LastSeen) {
		s.LastSeen = 0
	}
	s.WakeSeq = min(max(s.WakeSeq, 0), 1<<40)
}

func (m *Monitor) load() {
	p := filepath.Join(m.o.DataDir, "state.json")
	b, err := m.o.Store.Load()
	if err != nil { // saving would replace a history that is there with an empty one
		m.dataDirErr = fmt.Errorf("the history could not be read, so it is not saved either: %w", err)
		log.Printf("spinuptracer: %v", m.dataDirErr)
		return
	}
	if b == nil {
		return
	}
	var s stateFile
	if err := json.Unmarshal(b, &s); err != nil {
		// Keep the unreadable file for a human instead of overwriting it with an empty history on the next save.
		if e := m.o.Store.Corrupt(); e != nil {
			m.dataDirErr = fmt.Errorf("the history is damaged and could not be set aside, so nothing is saved: %w", e)
			log.Printf("spinuptracer: %v", m.dataDirErr)
			return
		}
		log.Printf("spinuptracer: %s unreadable (%v); moved to state.json.corrupt", p, err)
		return
	}
	s.sane()
	m.transitions, m.wakes, m.notes, m.wakeSeq = s.Transitions, s.Wakes, s.Notes, s.WakeSeq
	for i := range m.wakes {
		w := &m.wakes[i]
		m.wakeSeq = max(m.wakeSeq, w.ID)
		if s.MaskV >= attrib.MaskVersion {
			continue
		}
		if b, ok := maskAttribution(w.Attribution); ok { // recorded with fewer rules
			w.Attribution = b
			m.dirty, m.lastSave = true, 0
		}
	}
	for n, l := range s.Busy {
		m.busy[n] = l
	}
	for n, l := range s.Moved {
		m.moved[n] = l
	}
	now := m.clock()
	for n, d := range s.Delays {
		m.delays[n] = [3]int64{d[0], min(d[1], int64(now)), max(0, d[2])} // the clock may have been set back
	}
	for i := range m.wakes {
		if w := &m.wakes[i]; w.T >= now-adviceDays*86400 {
			w.groupLocked()
		}
	}
	for n, by := range s.Uses {
		if by != nil {
			moveVMs(by)
			mergeBasics(by)
			m.uses.spans[n] = by
		}
	}
	if m.o.Apps != nil { // not kept when it is switched off
		m.apps.runs = s.AppRuns
	}
	if s.About != nil {
		for k, b := range s.About {
			if b != nil && b.Title != "" {
				vmKey(b.Title)
			}
			if name, ok := strings.CutPrefix(k, "vm:"); ok && vmKey(name) != name {
				delete(s.About, k)
				if to := "vm:" + vmKey(name); s.About[to] == nil {
					s.About[to] = b
				}
			}
		}
		m.uses.about = s.About
		if s.MaskV < attrib.MaskVersion {
			for _, b := range s.About {
				b.Cmd, b.Runs, b.By = attrib.MaskSecrets(b.Cmd), attrib.MaskSecrets(b.Runs), attrib.MaskSecrets(b.By)
			}
			m.dirty, m.lastSave = true, 0
		}
	}
	if s.UsesFrom > 0 {
		m.uses.from = s.UsesFrom
	}
	for _, n := range m.notes { // a pause goes on after a restart, at most as long as one can be
		if n.Kind == "pause" && n.T0 <= now && n.T1 > now && n.T1 <= now+720*60 {
			m.pausedUntil = max(m.pausedUntil, n.T1)
		}
	}
	m.lastSeen = s.LastSeen
	if m.lastSeen == 0 && len(m.transitions) > 0 {
		m.lastSeen = m.transitions[len(m.transitions)-1].T
	}
}

// maskAttribution masks passwords in the command lines of a stored attribution; ok is false when there is nothing to change.
func maskAttribution(raw json.RawMessage) (masked json.RawMessage, ok bool) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber() // keep numbers exactly as written
	var root any
	if d.Decode(&root) != nil {
		return nil, false
	}
	var walk func(v any, cmd bool) any
	walk = func(v any, cmd bool) any {
		switch v := v.(type) {
		case map[string]any:
			for k, x := range v {
				v[k] = walk(x, k == "cmd" || k == "parents" || k == "summary")
			}
		case []any:
			for i, x := range v {
				v[i] = walk(x, cmd)
			}
		case string:
			if cmd {
				if s := attrib.MaskSecrets(v); s != v {
					ok = true
					return s
				}
			}
		}
		return v
	}
	root = walk(root, false)
	if !ok {
		return nil, false
	}
	b, err := json.Marshal(root)
	return b, err == nil
}

// Save writes state.json atomically (temp file + rename). The history holds other
// processes' command lines, so the file is readable by root only.
func (m *Monitor) Save() error {
	if m.dataDirErr != nil {
		return m.dataDirErr
	}
	if m.o.DataDir == "" {
		return nil
	}
	m.mu.Lock()
	now := m.clock()
	m.lastSave, m.dirty = now, false
	m.pruneUsesLocked(now)
	for k, a := range m.uses.about {
		if name, ok := strings.CutPrefix(k, "vm:"); ok && a != nil {
			a.Title = vmTitle(name)
		}
	}
	b, err := json.Marshal(stateFile{Transitions: m.transitions, Wakes: m.wakes, Notes: m.notes, Busy: m.busyLocked(now), Moved: m.moved, Delays: m.delays,
		Uses: m.uses.spans, UsesFrom: m.uses.from, About: m.uses.about, AppRuns: m.apps.runs, WakeSeq: m.wakeSeq, LastSeen: now, MaskV: attrib.MaskVersion})
	m.mu.Unlock()
	if err != nil {
		return err
	}
	err = m.o.Store.Save(b)
	m.mu.Lock()
	if m.saveErr = err; err != nil {
		m.dirty = true
	}
	m.mu.Unlock()
	return err
}

// Stop finalizes pending wakes and saves. Call once on shutdown.
func (m *Monitor) Stop() {
	m.mu.Lock()
	for id := range m.pend {
		m.finalizeLocked(id)
	}
	m.mu.Unlock()
	if err := m.Save(); err != nil {
		log.Printf("spinuptracer: final save: %v", err)
	}
}

// dataDirAsleepLocked: the history is on a hard disk pool that sleeps. Saving would wake it, which is news to save again
// an hour later, without end. It waits until something else has woken the pool.
func (m *Monitor) dataDirAsleepLocked() bool {
	d := m.disks[m.dataPool()]
	return d != nil && d.state == "asleep"
}

func (m *Monitor) dataPool() string {
	rest, _ := strings.CutPrefix(filepath.ToSlash(filepath.Clean(m.o.DataDir)), "/mnt/")
	pool, _, _ := strings.Cut(rest, "/")
	return pool
}

// touchedLocked: the disk is still in use, which is worth saving. Not on the pool with the history: there it can be the
// last save itself, and the pool would be used every hour for ever.
func (m *Monitor) touchedLocked(d *disk) {
	if !m.dirty && d.name != m.dataPool() {
		m.dirty = true
	}
}

// noticeGap starts over when nothing was observed for a while, because the server was suspended: as after a restart of the
// daemon, that time is not known, and a disk that is awake now has not just been woken by a program.
func (m *Monitor) noticeGap() {
	m.mu.Lock()
	defer m.mu.Unlock()
	now, ran := m.clock(), m.running()
	busy := (ran - m.ranAt).Seconds() // this long the daemon itself was held up: what changed meanwhile is news
	m.ranAt = ran
	if now < m.countAt-1 { // the clock was set back: no record may be later than now, or it would stay the last one
		for i := range m.transitions {
			t := &m.transitions[i]
			t.T, t.GapFrom = min(t.T, now), min(t.GapFrom, now)
		}
		for _, d := range m.disks { // nor may the next access count as one from before the disk went to sleep
			d.asleepAt = min(d.asleepAt, now)
			d.since, d.last.T = min(d.since, now), min(d.last.T, now)
		}
		for _, by := range m.uses.spans {
			for _, s := range by {
				for i := range s {
					s[i][0], s[i][1] = min(s[i][0], int64(now)), min(s[i][1], int64(now))
				}
			}
		}
		for i := range m.wakes {
			w := &m.wakes[i]
			w.T, w.Observed = min(w.T, now), min(w.Observed, now)
		}
		for id, due := range m.pend {
			m.pend[id] = min(due, now+m.o.Defer.Seconds())
		}
		for n, x := range m.delays {
			x[1] = min(x[1], int64(now))
			m.delays[n] = x
		}
		clear(m.uses.dirt)
		m.uses.from = min(m.uses.from, now)
	}
	if m.countAt == 0 || now-m.countAt-busy <= maxGap {
		return
	}
	m.lastSeen, m.gapAt, m.lastIni = m.countAt, m.clock(), nil // nil: the states are read again even if they are the same
	for _, d := range m.disks {
		d.state, d.lastIO, d.last = "", 0, lastUse{}
	}
}

// Tick is one periodic pass. Exported so the daemon can drive it from the same ticker that drains the
// trace buffer: one wakeup for everything.
func (m *Monitor) Tick() {
	m.noticeGap()
	err := m.Sample()
	if err != nil {
		if s := err.Error(); s != m.lastSampErr { // log changes only, not every 2 seconds
			m.lastSampErr = s
			log.Printf("spinuptracer: sample: %v", err)
		}
	} else {
		m.lastSampErr = ""
	}
	m.housekeep()
	m.sampleUsage()
	m.samplePool()
	m.sampleMoved()
	m.readApps()
	m.mu.Lock()
	m.readDelaysLocked(m.clock())
	due := err == nil && m.dirty && m.o.DataDir != "" && m.dataDirErr == nil && m.clock()-m.lastSave >= saveEvery && !m.dataDirAsleepLocked()
	m.mu.Unlock()
	if due {
		if err := m.Save(); err != nil {
			log.Printf("spinuptracer: save: %v", err)
		}
	}
}
