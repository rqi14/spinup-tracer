package trace

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"path"
	"strconv"
	"strings"
)

// Binary decoding of per_cpu/cpuN/trace_pipe_raw. The text trace_pipe merges all CPU buffers and
// formats every event in the kernel (measured 6.6 us/event); raw pages are copied out as-is and decoded
// here (a fraction of that), which is what keeps the daemon's power cost down.
//
// Everything layout-specific (event ids, field offsets, page header) is read from the live tracefs
// format files at Open, because it differs between kernels. Little-endian is assumed (x86_64).

var le = binary.LittleEndian

const (
	commitMask   = 1<<30 - 1
	missedEvents = 1 << 31 // page follows a gap: events were overwritten
	missedStored = 1 << 30 // ... and the count is stored in the 8 bytes right after the data (commit does not include them)

	typePadding = 29
	typeExtend  = 30
	typeAbs     = 31
)

type field struct{ off, size int }

type format struct {
	id     int
	fields map[string]field
}

// parseFormat reads an events/<sys>/<name>/format file. Only "ID:" and the field lines matter.
func parseFormat(text string) (format, error) {
	f := format{id: -1, fields: map[string]field{}}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if v, ok := strings.CutPrefix(line, "ID:"); ok {
			f.id, _ = strconv.Atoi(strings.TrimSpace(v))
			continue
		}
		decl, ok := strings.CutPrefix(line, "field:")
		if !ok {
			continue
		}
		parts := strings.Split(decl, ";")
		if len(parts) < 3 {
			continue
		}
		words := strings.Fields(parts[0])
		if len(words) == 0 {
			continue
		}
		name := words[len(words)-1] // "char rwbs[10]" -> "rwbs[10]", "__data_loc char[] filename" -> "filename"
		if i := strings.IndexByte(name, '['); i >= 0 {
			name = name[:i]
		}
		var fl field
		for _, p := range parts[1:] {
			k, v, _ := strings.Cut(strings.TrimSpace(p), ":")
			n, _ := strconv.Atoi(v)
			switch k {
			case "offset":
				fl.off = n
			case "size":
				fl.size = n
			}
		}
		f.fields[name] = fl
	}
	if f.id < 0 {
		return f, fmt.Errorf("format has no ID")
	}
	return f, nil
}

// evDef says where to find each wanted field in one event's payload (-1 = not present).
type evDef struct {
	kind                  Kind
	print                 bool
	dev, ino, count, nsec int
	rwbs, rwbsLen         int
	comm, commLen         int
	conn, unique, opcode  int
	fname, pid, buf       int
	ppid                  int
	last                  int
	args                  [maxArgs]int
	need                  int // payload bytes required before any field is read
}

type layout struct {
	pageSize int
	dataOff  int
	defs     []*evDef // indexed by event id
	comms    map[string]string
	btrfs    []Btrfs
	zfs      []Zpool
	onPrint  func(buf []byte) // set only by SelfTest
}

// newLayout validates the page header: u64 timestamp at 0, 8-byte commit at 8, data from dataOff.
func newLayout(headerPage string) (*layout, error) {
	f, err := parseFormat("ID: 0\n" + headerPage)
	if err != nil {
		return nil, err
	}
	ts, c, d := f.fields["timestamp"], f.fields["commit"], f.fields["data"]
	if ts != (field{0, 8}) || c != (field{8, 8}) || d.off < 16 || d.size <= 0 {
		return nil, fmt.Errorf("trace: unsupported ring buffer page header %+v", f.fields)
	}
	return &layout{pageSize: d.off + d.size, dataOff: d.off, comms: map[string]string{}}, nil
}

// add registers the event whose format file is text. name selects which fields are read.
func (l *layout) add(name, text string) error {
	f, err := parseFormat(text)
	if err != nil {
		return err
	}
	d := &evDef{dev: -1, ino: -1, count: -1, nsec: -1, rwbs: -1, comm: -1, conn: -1, unique: -1, opcode: -1, fname: -1, pid: -1, buf: -1, ppid: -1, last: -1}
	var missing string
	get := func(n string, dst *int) {
		fl, ok := f.fields[n]
		if !ok {
			missing = n
			return
		}
		*dst = fl.off
		if end := fl.off + fl.size; end > d.need {
			d.need = end
		}
	}
	switch name {
	case "block/block_bio_queue":
		d.kind = KindBlock
		get("dev", &d.dev)
		get("nr_sector", &d.nsec)
		get("rwbs", &d.rwbs)
		get("comm", &d.comm)
		d.rwbsLen, d.commLen = f.fields["rwbs"].size, f.fields["comm"].size
	case "xfs/xfs_file_buffered_read", "xfs/xfs_file_direct_read":
		d.kind = KindXfsRead
		l.xfsFile(d, f, get)
	case "xfs/xfs_file_buffered_write", "xfs/xfs_file_direct_write":
		d.kind = KindXfsWrite
		l.xfsFile(d, f, get)
	case "xfs/xfs_trans_commit":
		d.kind = KindXfsMeta
		get("dev", &d.dev)
	case "fuse/fuse_request_send":
		d.kind = KindFuseSend
		get("connection", &d.conn)
		get("unique", &d.unique)
		get("opcode", &d.opcode)
		d.count = optional(f, "len")
	case "fuse/fuse_request_end":
		d.kind = KindFuseEnd
		get("connection", &d.conn)
		get("unique", &d.unique)
		d.count = optional(f, "len")
	case "sched/sched_process_exec":
		d.kind = KindExec
		get("filename", &d.fname)
		get("pid", &d.pid)
	case "sched/sched_process_fork":
		d.kind = KindFork
		get("parent_pid", &d.ppid)
		get("child_pid", &d.pid)
		get("child_comm", &d.comm)
		d.commLen = f.fields["child_comm"].size // 4 = a __data_loc, else the name itself (Linux 6.12)
	case "sunrpc/svc_process":
		d.kind = KindNFS
		get("addr", &d.fname)
	case "xfs/xfs_lookup":
		d.kind = KindXfsLookup
		get("dev", &d.dev)
		get("dp_ino", &d.ino)
		get("name", &d.fname)
	case btrfsRead:
		d.kind = KindXfsRead
		get("s_dev", &d.dev)
		get("i_ino", &d.ino)
		get("index", &d.count)
		get("last_index", &d.last)
	case btrfsDirty:
		d.kind = KindXfsWrite
		get("name", &d.comm)
		get("ino", &d.ino)
		d.commLen = f.fields["name"].size
	case "ftrace/print":
		d.print = true
		get("buf", &d.buf)
	default: // our own probes: their group depends on the instance
		switch "/" + path.Base(name) {
		case zfsReadEvent:
			d.kind = kindZfsRead
			get("pool", &d.fname)
			get("ds", &d.conn)
			get("obj", &d.ino)
		case zfsWriteEvent:
			d.kind = KindXfsWrite
			get("pool", &d.fname)
			get("ds", &d.conn)
			get("obj", &d.ino)
			get("n", &d.count)
		case zfsTxEvent:
			d.kind = KindXfsMeta
			get("pool", &d.fname)
		case argvEvent:
			d.kind = KindArgs
			get("n", &d.count)
			for i := range d.args {
				get("a"+strconv.Itoa(i), &d.args[i])
			}
		case openEvent:
			d.kind = KindOpen
			get("path", &d.fname)
		case unlinkEvent, rmdirEvent, renameEvent:
			d.kind = KindGone
			get("path", &d.fname)
		case queueEvent:
			d.kind = kindFuseQueue
			get("req", &d.unique)
		case doneEvent:
			d.kind = kindFuseDone
			get("req", &d.unique)
		default:
			return fmt.Errorf("trace: unknown event %s", name)
		}
	}
	if missing != "" {
		return fmt.Errorf("trace: %s has no field %q", name, missing)
	}
	if f.id >= 1<<16 {
		return fmt.Errorf("trace: event id %d out of range", f.id)
	}
	for len(l.defs) <= f.id {
		l.defs = append(l.defs, nil)
	}
	l.defs[f.id] = d
	return nil
}

// optional returns the offset of a u32 field the event can do without, or -1.
func optional(f format, name string) int {
	if fl, ok := f.fields[name]; ok && fl.size == 4 {
		return fl.off
	}
	return -1
}

func (l *layout) xfsFile(d *evDef, f format, get func(string, *int)) {
	get("dev", &d.dev)
	get("ino", &d.ino)
	if _, ok := f.fields["bytecount"]; ok { // the byte count was renamed between kernels
		get("bytecount", &d.count)
	} else {
		get("count", &d.count)
	}
}

// decodePage appends the events of one ring-buffer page to dst (T in boot-clock seconds, like ParseLine)
// and returns how many events the kernel reports as lost before this page. Pure function of its input.
func (l *layout) decodePage(page []byte, dst []Event) ([]Event, uint64) {
	if len(page) < l.dataOff {
		return dst, 0
	}
	ts := le.Uint64(page)
	commit := le.Uint64(page[8:])
	size := int(commit & commitMask)
	var lost uint64
	if commit&missedEvents != 0 {
		lost = 1 // count unknown unless the kernel stored it
		if commit&missedStored != 0 && l.dataOff+size+8 <= len(page) {
			lost = le.Uint64(page[l.dataOff+size:])
		}
	}
	end := l.dataOff + size
	if end > len(page) {
		end = len(page)
	}
	for pos := l.dataOff; pos+4 <= end; {
		h := le.Uint32(page[pos:])
		tl, delta := h&31, uint64(h>>5)
		switch {
		case tl == typePadding:
			if delta == 0 || pos+8 > end { // time_delta 0: the rest of the page is unused
				return dst, lost
			}
			pos += 4 + int(le.Uint32(page[pos+4:]))
		case tl == typeExtend:
			if pos+8 > end {
				return dst, lost
			}
			ts += delta + uint64(le.Uint32(page[pos+4:]))<<27
			pos += 8
		case tl == typeAbs:
			if pos+8 > end {
				return dst, lost
			}
			ts = delta | uint64(le.Uint32(page[pos+4:]))<<27
			pos += 8
		default:
			var payload []byte
			if tl == 0 { // array[0] = payload length including array[0] itself
				if pos+8 > end {
					return dst, lost
				}
				n := int(le.Uint32(page[pos+4:]))
				if n < 4 || pos+4+n > end {
					return dst, lost
				}
				payload = page[pos+8 : pos+4+n]
				pos += 4 + n
			} else {
				n := int(tl) * 4
				if pos+4+n > end {
					return dst, lost
				}
				payload = page[pos+4 : pos+4+n]
				pos += 4 + n
			}
			ts += delta
			if e, ok := l.event(payload, ts); ok {
				dst = append(dst, e)
			}
		}
	}
	return dst, lost
}

func (l *layout) event(p []byte, ts uint64) (Event, bool) {
	if len(p) < 8 {
		return Event{}, false
	}
	id := int(le.Uint16(p))
	if id >= len(l.defs) || l.defs[id] == nil {
		return Event{}, false
	}
	d := l.defs[id]
	if d.print {
		if l.onPrint != nil && d.buf <= len(p) {
			b := p[d.buf:]
			l.onPrint(b)
		}
		return Event{}, false
	}
	if len(p) < d.need {
		return Event{}, false
	}
	e := Event{T: float64(ts) / 1e9, Kind: d.kind, TID: int(int32(le.Uint32(p[4:])))}
	if d.last >= 0 || d.kind == KindXfsWrite && d.commLen > 0 {
		return l.btrfsEvent(d, p, e)
	}
	if d.kind == kindZfsRead || d.dev < 0 && (d.kind == KindXfsWrite || d.kind == KindXfsMeta) {
		return l.zfsEvent(d, p, e)
	}
	switch d.kind {
	case KindBlock:
		e.Dev = le.Uint32(p[d.dev:])
		e.Bytes = int64(le.Uint32(p[d.nsec:])) * 512
		for _, c := range p[d.rwbs : d.rwbs+d.rwbsLen] {
			if c == 0 {
				break
			}
			if c == 'W' {
				e.Write = true
			}
		}
		e.Comm = l.intern(cstr(p[d.comm : d.comm+d.commLen]))
	case KindXfsRead, KindXfsWrite:
		e.Dev = le.Uint32(p[d.dev:])
		e.Ino = le.Uint64(p[d.ino:])
		e.Bytes = int64(le.Uint64(p[d.count:]))
	case KindXfsMeta:
		e.Dev = le.Uint32(p[d.dev:])
	case KindFuseSend, KindFuseEnd:
		e.Conn = le.Uint32(p[d.conn:])
		e.Req = le.Uint64(p[d.unique:])
		if d.kind == KindFuseSend {
			e.Op = int(le.Uint32(p[d.opcode:]))
		}
		if d.count >= 0 && d.count+4 <= len(p) {
			e.Bytes = int64(le.Uint32(p[d.count:]))
		}
	case kindFuseQueue, kindFuseDone:
		e.Req = le.Uint64(p[d.unique:])
	case KindExec:
		str, ok := dataLoc(p, d.fname)
		if !ok {
			return Event{}, false
		}
		e.Exe = l.intern(str)
		e.ExecPID = int(int32(le.Uint32(p[d.pid:])))
	case KindFork:
		str, ok := cstr(p[d.comm:d.comm+d.commLen]), true
		if d.commLen == 4 {
			str, ok = dataLoc(p, d.comm)
		}
		if !ok {
			return Event{}, false
		}
		e.PPID = int(int32(le.Uint32(p[d.ppid:])))
		e.ChildPID = int(int32(le.Uint32(p[d.pid:])))
		e.ChildComm = l.intern(str)
	case KindArgs:
		// What follows the last argument on the stack is the environment, which can hold secrets: never read past n.
		n := le.Uint64(p[d.count:])
		if n == 0 || n > 1<<24 { // a 32-bit program: its stack looks different
			return Event{}, false
		}
		var b []byte
		for _, a := range d.args[:min(n, maxArgs)] {
			str, ok := dataLoc(p, a)
			if !ok {
				return Event{}, false
			}
			b = append(append(b, str...), 0)
			if len(b) > maxArgsLen {
				b = b[:maxArgsLen]
				break
			}
		}
		e.Args, e.ExecPID = string(b), e.TID
	case KindOpen, KindGone:
		str, ok := dataLoc(p, d.fname)
		if !ok || !bytes.HasPrefix(str, []byte("/")) { // the kernel could not read it
			return Event{}, false
		}
		e.Name = string(str)
	case KindNFS:
		str, ok := dataLoc(p, d.fname)
		if !ok {
			return Event{}, false
		}
		e.Name = l.intern(host(str))
	case KindXfsLookup:
		str, ok := dataLoc(p, d.fname)
		if !ok {
			return Event{}, false
		}
		e.Dev = le.Uint32(p[d.dev:])
		e.Ino = le.Uint64(p[d.ino:])
		e.Name = l.intern(str)
	}
	return e, true
}

// btrfsEvent fills in the two events that stand in for the XFS ones. They name the file system by its own device
// number or its writeback device, so translate that to the block device everything else uses.
func (l *layout) btrfsEvent(d *evDef, p []byte, e Event) (Event, bool) {
	e.Ino = le.Uint64(p[d.ino:])
	if d.last >= 0 {
		e.Bytes = int64(le.Uint64(p[d.last:])-le.Uint64(p[d.count:])) * 4096
		sdev := le.Uint32(p[d.dev:])
		for _, b := range l.btrfs {
			if b.SDev == sdev {
				e.Dev = b.Dev
				return e, true
			}
		}
		return Event{}, false
	}
	name := cstr(p[d.comm : d.comm+d.commLen])
	for _, b := range l.btrfs {
		if b.BDI == string(name) {
			e.Dev, e.Bytes = b.Dev, 4096 // ponytail: one page per event; low with large folios
			if e.Ino == btrfsBtreeIno {
				e.Kind, e.Ino, e.Bytes = KindXfsMeta, 0, 0
			}
			return e, true
		}
	}
	return Event{}, false
}

// dataLoc resolves a __data_loc field (offset in the low 16 bits, length in the high 16) to its string.
func dataLoc(p []byte, field int) ([]byte, bool) {
	loc := le.Uint32(p[field:])
	o, n := int(loc&0xffff), int(loc>>16)
	if o+n > len(p) {
		return nil, false
	}
	return cstr(p[o : o+n]), true
}

func cstr(b []byte) []byte {
	for i, c := range b {
		if c == 0 {
			return b[:i]
		}
	}
	return b
}

// intern avoids one allocation per event for the few distinct comms and executable paths. The map is
// capped so a fork-bomb of unique names cannot grow it without bound.
// host is the address without the port, which is another one each time the client connects: 192.0.2.7:845, [2001:db8::7]:845.
func host(b []byte) []byte {
	i := bytes.LastIndexByte(b, ':')
	if i > 1 && b[0] == '[' && b[i-1] == ']' {
		return b[1 : i-1]
	}
	if i > 0 && bytes.IndexByte(b, ':') == i {
		return b[:i]
	}
	return b
}

func (l *layout) intern(b []byte) string {
	if s, ok := l.comms[string(b)]; ok { // no allocation for the lookup
		return s
	}
	s := string(b)
	if len(l.comms) < 4096 {
		l.comms[s] = s
	}
	return s
}
