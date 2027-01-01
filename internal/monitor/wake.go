package monitor

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/netip"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"spinuptracer/internal/attrib"
)

// Attribution is what we store in Wake.Attribution for wakes recorded by this version.
type Attribution struct {
	Trigger   *attrib.Access   `json:"trigger"`
	Clients   []Client         `json:"clients"`
	Files     []File           `json:"files"`
	Dirtiers  []Client         `json:"dirtiers"`
	Execs     []ExecCount      `json:"execs"`
	BlockKB   map[string]int64 `json:"block_kb"`
	Array     string           `json:"array,omitempty"`      // what the array itself was doing, see array.go
	LookbackS int              `json:"lookback_s,omitempty"` // dirtier look-back used, for the summary text
	Summary   string           `json:"summary"`              // one plain-English sentence naming the root cause

	lead int // of the clients, the one that older records without a trigger are named after, see decoded
}

type Client struct {
	Proc      string         `json:"proc"`
	PID       int            `json:"pid,omitempty"`
	Remote    string         `json:"remote,omitempty"` // network client behind an smbd session or nfsd
	Container string         `json:"container"`
	Cmd       string         `json:"cmd"`
	Via       string         `json:"via"`
	Kernel    bool           `json:"kernel"`
	Parents   []string       `json:"parents,omitempty"` // ancestors of the first access, nearest first: which script ran this
	T         float64        `json:"t"`                 // time of the group's first access
	Ops       map[string]int `json:"ops"`
	N         int            `json:"n"`
	ReadKB    int64          `json:"read_kb"`
	WriteKB   int64          `json:"write_kb"`
}

type File struct {
	Dev  string `json:"dev"`
	Ino  string `json:"ino,omitempty"` // hex string: inode numbers can exceed 2^53, which JavaScript cannot hold
	Path string `json:"path,omitempty"`
	Name string `json:"name,omitempty"` // a name that was looked up; the directory it is in is only known by its inode
	RW   string `json:"rw"`
	N    int    `json:"n"`
}

type ExecCount struct {
	Exe        string   `json:"exe"`
	Container  string   `json:"container"`
	Cmd        string   `json:"cmd,omitempty"` // of its first run
	Parents    []string `json:"parents,omitempty"`
	N          int      `json:"n"`
	Background bool     `json:"background,omitempty"` // also runs regularly outside the wake window
}

// Windows around the moment the state flip was observed (disks.ini lags the real spin-up by up to ~15 s).
const (
	winBefore     = 45.0 // accesses: before the flip
	winAfter      = 1.0  // the disk was up by then, so what comes later did not wake it
	execWinBefore = 30.0
)

var fuseOps = map[int]string{1: "LOOKUP", 2: "FORGET", 3: "GETATTR", 4: "SETATTR", 5: "READLINK", 6: "SYMLINK", 8: "MKNOD", 9: "MKDIR",
	10: "UNLINK", 11: "RMDIR", 12: "RENAME", 13: "LINK", 14: "OPEN", 15: "READ", 16: "WRITE", 17: "STATFS", 18: "RELEASE", 20: "FSYNC",
	21: "SETXATTR", 22: "GETXATTR", 23: "LISTXATTR", 24: "REMOVEXATTR", 25: "FLUSH", 26: "INIT", 27: "OPENDIR", 28: "READDIR",
	29: "RELEASEDIR", 30: "FSYNCDIR", 35: "CREATE", 44: "READDIRPLUS", 45: "RENAME2"}

func opName(a attrib.Access) string {
	switch {
	case a.Via == "fuse" && a.Op != 0:
		if n, ok := fuseOps[a.Op]; ok {
			return n
		}
		return fmt.Sprintf("OP%d", a.Op)
	case a.Meta:
		return "META"
	case a.Write:
		return "WRITE"
	}
	return "READ"
}

func devString(d uint32) string { return fmt.Sprintf("%d:%d", d>>20, d&0xfffff) }

type clientKey struct {
	proc, container, cmd, via string
	kernel                    bool
	pid                       int    // only for smbd: every session process is a different user
	nfs                       string // only for nfsd, whose threads work for every client in turn
}

func smbPID(comm string, pid int) int {
	if isSmbd(comm) {
		return pid
	}
	return 0
}

func keyOf(a attrib.Access) clientKey {
	k := clientKey{proc: a.Proc.Comm, container: a.Proc.Container, cmd: a.Proc.Cmd, via: a.Via, kernel: a.Proc.Kernel, pid: smbPID(a.Proc.Comm, a.Proc.PID)}
	if k.proc == "nfsd" {
		k.nfs = a.Proc.Remote
	}
	return k
}

const maxClients = 8 // in one list of a record

// groupClients sums accesses per process. The trigger's group (if any) is listed first, then by count.
func groupClients(list []attrib.Access, trigger *attrib.Access) []Client {
	idx := map[clientKey]*Client{}
	var cs []*Client
	for _, a := range list {
		k := keyOf(a)
		c := idx[k]
		if c == nil {
			c = &Client{Proc: k.proc, Container: k.container, Cmd: k.cmd, Via: k.via, Kernel: k.kernel, PID: k.pid, Ops: map[string]int{},
				Parents: a.Proc.Parents, Remote: a.Proc.Remote, T: a.T}
			idx[k] = c
			cs = append(cs, c)
		}
		c.Ops[opName(a)] += max(a.N, 1)
		c.N += max(a.N, 1)
		if a.Write {
			c.WriteKB += (a.Bytes + 1023) / 1024
		} else {
			c.ReadKB += (a.Bytes + 1023) / 1024
		}
	}
	var tk clientKey
	if trigger != nil {
		tk = keyOf(*trigger)
	}
	first := func(c *Client) bool {
		return trigger != nil && idx[tk] == c
	}
	sort.SliceStable(cs, func(i, j int) bool {
		if fi, fj := first(cs[i]), first(cs[j]); fi != fj {
			return fi
		}
		if trigger == nil && cs[i].Kernel != cs[j].Kernel {
			return !cs[i].Kernel // dirtiers: a user process is the actionable culprit, kernel threads come last
		}
		if trigger == nil && (cs[i].Proc == "sync") != (cs[j].Proc == "sync") {
			return cs[j].Proc == "sync" // dirtiers: it only asks for what others wrote; on ZFS it makes a change of its own for that
		}
		return cs[i].N > cs[j].N
	})
	out := make([]Client, 0, len(cs))
	for i, c := range cs {
		if i == maxClients {
			break
		}
		out = append(out, *c)
	}
	return out
}

// writtenLocked names the data disk whose change woke a parity disk; "" for another disk.
func (m *Monitor) writtenLocked(d *disk, at *Attribution) string {
	if d.typ != "Parity" || at.Trigger == nil {
		return ""
	}
	for _, n := range m.order {
		if x := m.disks[n]; x.typ == "Data" && slices.Contains(x.devs, at.Trigger.Dev) {
			return n
		}
	}
	return "a data disk"
}

// devSet returns the devs whose activity can wake this disk. Parity has none of its own: it is woken by
// writes to any array data disk.
func (m *Monitor) devSet(d *disk) (set map[uint32]bool, writesOnly bool) {
	set = map[uint32]bool{}
	if d.typ == "Parity" {
		for _, n := range m.order {
			if x := m.disks[n]; x.typ == "Data" {
				for _, dv := range x.devs {
					set[dv] = true
				}
			}
		}
		return set, true
	}
	for _, dv := range d.devs {
		set[dv] = true
	}
	return set, false
}

// finalizeLocked fills in a wake's attribution from the rings. Called once the defer time has passed,
// so FuseEnd-delayed accesses have arrived.
func (m *Monitor) finalizeLocked(id int) {
	if _, ok := m.pend[id]; !ok {
		return
	}
	delete(m.pend, id)
	floor := m.floors[id]
	delete(m.floors, id)
	m.dirty = true
	var w *Wake
	for i := len(m.wakes) - 1; i >= 0; i-- {
		if m.wakes[i].ID == id {
			w = &m.wakes[i]
			break
		}
	}
	if w == nil {
		return
	}
	w.Pending = false
	noted := func() {
		for _, n := range m.notes {
			if n.T0 <= w.T && w.T <= n.T1 {
				text := n.Text
				w.Note, w.Expected = &text, true
			}
		}
	}
	noted()
	d := m.disks[w.Disk]
	if w.Paused || d == nil {
		return // attribution stays null: tracing was off
	}
	held := m.diskHeldLocked(d)
	at := m.attribute(d, w.Observed, floor, held != nil || w.HadIO)
	if held != nil && at.Trigger != nil && held.T < at.Trigger.T && held.T >= max(w.Observed-winBefore, floor) {
		at.Trigger = held // it was first, and who asked for it is not known yet
	}
	if at.Trigger != nil {
		w.T = at.Trigger.T
		noted()
	}
	m.resolveRemotes(at)
	m.uses.visits(w.Disk, at)
	at.Array = m.arrayAtLocked(d, at, w.T, w.Observed)
	switch {
	case at.Array != "":
		at.Summary, at.Execs = arrayDoes[at.Array], []ExecCount{}
	case at.Trigger == nil && held != nil:
		at.Summary = "a program used the disk through the user share; which one could not be seen, as its request was not finished"
	case at.Trigger == nil && !m.traceOK && len(at.Execs) == 0:
		at.Summary = "the cause is not known: tracing was not working"
	case at.Trigger == nil && w.HadIO:
		at.Summary = "the disk was used, but no program was seen doing it"
		if d.typ == "Data" && m.uses.writeMethod == "1" {
			at.Summary += "; probably turbo write (reconstruct write), which reads all data disks when something is written to one"
		}
	default:
		at.Summary = summarize(at, m.writtenLocked(d, at))
	}
	if b, err := json.Marshal(at); err == nil {
		w.Attribution = b
	}
	w.groupLocked()
}

// attribute builds the record for a wake observed at flip. Nothing before floor (the moment the disk was seen
// going to sleep) may count: the disk was awake then. The dirtier look-back is the one exception, see below.
// used: the disk did read or write, so a program that was only started at the time is not the cause.
func (m *Monitor) attribute(d *disk, flip, floor float64, used bool) *Attribution {
	devs, writesOnly := m.devSet(d)
	var in []attrib.Access
	for _, a := range m.acc {
		if a.Disk && devs[a.Dev] && a.T >= max(flip-winBefore, floor) && a.T <= flip+winAfter && (a.Write || !writesOnly) {
			in = append(in, a)
		}
	}
	sort.SliceStable(in, func(i, j int) bool { return in[i].T < in[j].T })
	at := &Attribution{Clients: []Client{}, Files: []File{}, Dirtiers: []Client{}, Execs: []ExecCount{}, BlockKB: map[string]int64{"R": 0, "W": 0}}
	if len(in) > 0 {
		t := in[0]
		if t.FS != 0 && t.Path == "" { // ZFS often reads objects of its own, without a name, on the way to a file
			for _, a := range in {
				if a.Path != "" && a.FS == t.FS && a.Proc.PID == t.Proc.PID {
					t.Then = a.Path
					break
				}
			}
		}
		at.Trigger = &t
		at.Clients = groupClients(in, at.Trigger)
		files, order := map[File]*File{}, []*File{}
		add := func(k File, a attrib.Access, p string) {
			f := files[k]
			if f == nil {
				f = &File{Dev: k.Dev, Ino: k.Ino, Name: k.Name, RW: k.RW}
				files[k] = f
				order = append(order, f)
			}
			f.N += max(a.N, 1)
			if f.Path == "" {
				f.Path = p
			}
		}
		touched := func(a attrib.Access) {
			k := File{Dev: devString(cmp.Or(a.FS, a.Dev)), RW: "R"}
			if a.Write {
				k.RW = "W"
			}
			dir := k // the directory being read; with a name it is an entry of its own, as the name need not be in it
			dir.Path = a.Path
			if a.Ino != 0 {
				k.Ino = fmt.Sprintf("0x%x", a.Ino) // with a name: the inode of the directory that has the name
			}
			k.Name = a.Name
			switch {
			case a.Name != "":
				add(k, a, "")
				if a.Path != "" {
					add(dir, a, a.Path)
				}
			case a.Ino != 0:
				add(k, a, a.Path)
			case a.Path != "":
				add(dir, a, a.Path)
			}
		}
		for _, a := range in {
			if a.Write {
				at.BlockKB["W"] += a.Bytes / 1024
			} else {
				at.BlockKB["R"] += a.Bytes / 1024
			}
			touched(a)
		}
		// A kernel thread at work is only the delayed half of an earlier write(): list who dirtied the disk.
		if (t.Via == "kernel" || t.Proc.Kernel) && m.delayedWrite(t) {
			var dirt []attrib.Access
			_, lb := m.dirtyOf(t.Dev)
			if writesOnly { // parity: only the writes to the data disk that this one was for
				for _, x := range m.disks {
					if x.typ == "Data" && slices.Contains(x.devs, t.Dev) {
						devs, _ = m.devSet(x)
					}
				}
			}
			for _, a := range m.acc {
				if !a.Disk && devs[a.Dev] && a.T >= t.T-lb && a.T <= t.T {
					dirt = append(dirt, a)
					touched(a)
				}
			}
			at.Dirtiers = groupClients(dirt, nil)
			at.LookbackS = int(max(1, min(lb, t.T-m.started)))
		}
		sort.SliceStable(order, func(i, j int) bool { return order[i].N > order[j].N })
		for i, f := range order {
			if i == 6 {
				break
			}
			at.Files = append(at.Files, *f)
		}
		return at
	}
	if used {
		return at
	}
	// No data access at all (e.g. a SMART command): list programs started around the flip, most unusual first.
	at.Execs = m.rankExecs(max(flip-execWinBefore, floor), flip+winAfter)
	return at
}

// rankExecs lists the programs started in [lo, hi], ranked by how unusual they are. The retained exec ring
// outside the window tells what runs all the time (Unraid's own polls, cron-like loops): a program seen
// outside the window at a similar rate is background and must not bury a one-off such as smartctl.
// Order: interesting non-background programs, then programs seen only inside the window, then the rest by
// ascending background rate. At most 6 are returned.
func (m *Monitor) rankExecs(lo, hi float64) []ExecCount {
	// The starter is part of the identity: smartctl run by a user's script is a different thing from the
	// smartctl Unraid itself runs after every spin-up.
	type ek struct{ exe, ctr, by string }
	starter := func(e attrib.ExecRec) string {
		if len(e.Proc.Parents) > 0 {
			return e.Proc.Parents[0]
		}
		return ""
	}
	// Started by Unraid's own management daemon: its polls (sdspin/hdparm, smartctl, btrfs) follow disk state
	// rather than cause it, and come in bursts right after a spin-down or spin-up.
	system := func(c *ExecCount) bool {
		for _, p := range c.Parents {
			if strings.HasSuffix(strings.Fields(p + " x")[0], "/emhttpd") {
				return true
			}
		}
		return false
	}
	type stat struct {
		ExecCount
		out      int
		first    float64
		harmless bool // all of its runs, see onlyIfAwake
	}
	stats, order := map[ek]*stat{}, []*stat{}
	for _, e := range m.execs {
		k := ek{path.Base(e.Exe), e.Proc.Container, starter(e)}
		c := stats[k]
		if c == nil {
			c = &stat{ExecCount: ExecCount{Exe: k.exe, Container: k.ctr, Parents: e.Proc.Parents}, first: e.T, harmless: true}
			stats[k] = c
			order = append(order, c)
		}
		c.harmless = c.harmless && (onlyIfAwake.MatchString(e.Proc.Cmd) || len(e.Proc.Parents) > 0 && onlyIfAwake.MatchString(e.Proc.Parents[0]))
		if e.T >= lo && e.T <= hi {
			if c.N == 0 {
				c.first, c.Cmd, c.Parents = e.T, e.Proc.Cmd, e.Proc.Parents
			}
			c.N++
		} else {
			c.out++
		}
	}
	inSpan := max(hi-lo, 1)
	outSpan := max(ringSeconds-inSpan, 1)
	rate := func(c *stat) float64 { return float64(c.out) / outSpan }
	var win []*stat
	for _, c := range order {
		if c.N == 0 {
			continue
		}
		c.Background = system(&c.ExecCount) || c.harmless || (c.out > 0 && float64(c.N)/inSpan < 2*rate(c))
		win = append(win, c)
	}
	tier := func(c *stat) int {
		switch {
		case interestingExec[c.Exe] && !c.Background:
			return 0
		case c.out == 0 && !c.Background:
			return 1
		}
		return 2
	}
	sort.SliceStable(win, func(i, j int) bool {
		a, b := win[i], win[j]
		if ta, tb := tier(a), tier(b); ta != tb {
			return ta < tb
		}
		if tier(a) == 2 && rate(a) != rate(b) {
			return rate(a) < rate(b)
		}
		if a.N != b.N { // a one-off before something that ran six times in the window
			return a.N < b.N
		}
		return a.first < b.first
	})
	out := make([]ExecCount, 0, 6)
	for i, c := range win {
		if i == 6 {
			break
		}
		out = append(out, c.ExecCount)
	}
	return out
}

// onlyIfAwake matches the commands that ask a disk something but leave a sleeping one alone.
var onlyIfAwake = regexp.MustCompile(`\bsmartctl\b.*\s(-n\s*|--nocheck[= ])(standby|sleep|idle)|\bhdparm\s+(-\S+\s+)*-C\b`)

// isSmbd matches the Samba file server and its per-session processes, which rename themselves smbd[<client ip>].
func isSmbd(comm string) bool { return comm == "smbd" || strings.HasPrefix(comm, "smbd[") }

// commAddr returns the client address from a comm like "smbd[192.0.2.7]" (comm is cut at 15 characters, so
// a long address is incomplete and rejected by the parser).
func commAddr(comm string) string {
	rest, ok := strings.CutPrefix(comm, "smbd[")
	if !ok {
		return ""
	}
	a, _, ok := strings.Cut(rest, "]")
	if _, err := netip.ParseAddr(a); !ok || err != nil {
		return ""
	}
	return a
}

// resolveRemotes names the network client behind every smbd process that will be shown in the record. It runs
// at finalize time, off the per-event path, because the lookup runs an external command.
func (m *Monitor) resolveRemotes(at *Attribution) {
	if m.o.Remote == nil {
		return
	}
	memo := map[int]string{}
	look := func(comm string, pid int) string {
		if !isSmbd(comm) {
			return ""
		}
		r, ok := memo[pid]
		if !ok {
			if r = m.o.Remote(pid); r == "" {
				r = commAddr(comm)
			}
			memo[pid] = r
		}
		return r
	}
	if at.Trigger != nil {
		if r := look(at.Trigger.Proc.Comm, at.Trigger.Proc.PID); r != "" {
			at.Trigger.Proc.Remote = r
		}
	}
	for _, list := range [][]Client{at.Clients, at.Dirtiers} {
		for i := range list {
			if r := look(list[i].Proc, list[i].PID); r != "" {
				list[i].Remote = r
			}
		}
	}
}
