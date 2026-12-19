package monitor

import (
	"encoding/json"
	"fmt"
	"path"
	"sort"

	"spinuptracer/internal/attrib"
)

// Attribution is what we store in Wake.Attribution for wakes recorded by this version.
type Attribution struct {
	Trigger  *attrib.Access   `json:"trigger"`
	Clients  []Client         `json:"clients"`
	Files    []File           `json:"files"`
	Dirtiers []Client         `json:"dirtiers"`
	Execs    []ExecCount      `json:"execs"`
	BlockKB  map[string]int64 `json:"block_kb"`
	Summary  string           `json:"summary"` // one plain-English sentence naming the root cause
}

type Client struct {
	Proc      string         `json:"proc"`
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
	Name string `json:"name,omitempty"` // only when there is no path: the file name looked up
	RW   string `json:"rw"`
	N    int    `json:"n"`
}

type ExecCount struct {
	Exe       string   `json:"exe"`
	Container string   `json:"container"`
	Parents   []string `json:"parents,omitempty"`
	N         int      `json:"n"`
}

// Windows around the moment the state flip was observed (disks.ini lags the real spin-up by up to ~15 s).
const (
	winBefore     = 45.0 // accesses: before the flip
	winAfter      = 5.0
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
}

func keyOf(a attrib.Access) clientKey {
	return clientKey{a.Proc.Comm, a.Proc.Container, a.Proc.Cmd, a.Via, a.Proc.Kernel}
}

// groupClients sums accesses per process. The trigger's group (if any) is listed first, then by count.
func groupClients(list []attrib.Access, trigger *attrib.Access) []Client {
	idx := map[clientKey]*Client{}
	var cs []*Client
	for _, a := range list {
		k := keyOf(a)
		c := idx[k]
		if c == nil {
			c = &Client{Proc: k.proc, Container: k.container, Cmd: k.cmd, Via: k.via, Kernel: k.kernel, Ops: map[string]int{},
				Parents: a.Proc.Parents, T: a.T}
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
		return trigger != nil && (clientKey{c.Proc, c.Container, c.Cmd, c.Via, c.Kernel}) == tk
	}
	sort.SliceStable(cs, func(i, j int) bool {
		if fi, fj := first(cs[i]), first(cs[j]); fi != fj {
			return fi
		}
		return cs[i].N > cs[j].N
	})
	out := make([]Client, 0, len(cs))
	for i, c := range cs {
		if i == 8 {
			break
		}
		out = append(out, *c)
	}
	return out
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
	for _, n := range m.notes {
		if n.T0 <= w.T && w.T <= n.T1 {
			text := n.Text
			w.Note, w.Expected = &text, true
		}
	}
	d := m.disks[w.Disk]
	if w.Paused || d == nil {
		return // attribution stays null: tracing was off
	}
	at := m.attribute(d, w.Observed)
	if at.Trigger != nil {
		w.T = at.Trigger.T
	}
	at.Summary = summarize(at, d.typ == "Parity")
	if b, err := json.Marshal(at); err == nil {
		w.Attribution = b
	}
}

func (m *Monitor) attribute(d *disk, flip float64) *Attribution {
	devs, writesOnly := m.devSet(d)
	var in []attrib.Access
	for _, a := range m.acc {
		if a.Disk && devs[a.Dev] && a.T >= flip-winBefore && a.T <= flip+winAfter && (a.Write || !writesOnly) {
			in = append(in, a)
		}
	}
	sort.SliceStable(in, func(i, j int) bool { return in[i].T < in[j].T })
	at := &Attribution{Clients: []Client{}, Files: []File{}, Dirtiers: []Client{}, Execs: []ExecCount{}, BlockKB: map[string]int64{"R": 0, "W": 0}}
	if len(in) > 0 {
		t := in[0]
		at.Trigger = &t
		at.Clients = groupClients(in, at.Trigger)
		type fk struct {
			dev  uint32
			ino  uint64
			rw   string
			name string
		}
		files, order := map[fk]*File{}, []*File{}
		for _, a := range in {
			if a.Write {
				at.BlockKB["W"] += a.Bytes / 1024
			} else {
				at.BlockKB["R"] += a.Bytes / 1024
			}
			if a.Ino == 0 && a.Name == "" {
				continue
			}
			rw := "R"
			if a.Write {
				rw = "W"
			}
			k := fk{a.Dev, a.Ino, rw, ""}
			if a.Ino == 0 {
				k.name = a.Name // lookups carry no inode: one entry per name
			}
			f := files[k]
			if f == nil {
				f = &File{Dev: devString(a.Dev), RW: rw}
				if a.Ino != 0 {
					f.Ino = fmt.Sprintf("0x%x", a.Ino)
				}
				files[k] = f
				order = append(order, f)
			}
			f.N += max(a.N, 1)
			if f.Path == "" {
				f.Path = a.Path
			}
			if f.Name == "" && a.Path == "" {
				f.Name = a.Name
			}
		}
		sort.SliceStable(order, func(i, j int) bool { return order[i].N > order[j].N })
		for i, f := range order {
			if i == 6 {
				break
			}
			at.Files = append(at.Files, *f)
		}
		// A kernel thread writing is only the delayed half of an earlier write(): list who dirtied the disk.
		if t.Write && (t.Via == "kernel" || t.Proc.Kernel) {
			var dirt []attrib.Access
			lb := m.o.DirtyLookback.Seconds()
			for _, a := range m.acc {
				if !a.Disk && devs[a.Dev] && a.T >= t.T-lb && a.T <= t.T {
					dirt = append(dirt, a)
				}
			}
			at.Dirtiers = groupClients(dirt, nil)
		}
		return at
	}
	// No data access at all (e.g. a SMART command): list programs started around the flip.
	type ek struct{ exe, ctr string }
	counts, order := map[ek]*ExecCount{}, []*ExecCount{}
	for _, e := range m.execs {
		if e.T < flip-execWinBefore || e.T > flip+winAfter {
			continue
		}
		k := ek{path.Base(e.Exe), e.Proc.Container}
		c := counts[k]
		if c == nil {
			c = &ExecCount{Exe: k.exe, Container: k.ctr, Parents: e.Proc.Parents}
			counts[k] = c
			order = append(order, c)
		}
		c.N++
	}
	sort.SliceStable(order, func(i, j int) bool { return order[i].N > order[j].N })
	for i, c := range order {
		if i == 6 {
			break
		}
		at.Execs = append(at.Execs, *c)
	}
	return at
}
