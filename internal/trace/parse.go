package trace

import (
	"math"
	"strconv"
	"strings"
)

// ParseLine parses one trace_pipe line. T is the timestamp exactly as printed (boot-clock seconds with
// trace_clock=boot). Hot path: thousands of lines per second on a low-power box, so no regexp and
// only the Comm/Exe strings are allocated. Events we do not enable (xfs_buf_read, ...) are rejected
// before any other work is done.
//
// Line shape:   "  comm-TID   [cpu] flags TS: event: args"
func ParseLine(line string) (Event, bool) {
	cs, ce := cpuColumn(line)
	if cs < 0 {
		return Event{}, false
	}
	// "flags TS: event: args"
	rest := strings.TrimLeft(line[ce+1:], " ")
	sp := strings.IndexByte(rest, ' ')
	if sp < 0 {
		return Event{}, false
	}
	rest = strings.TrimLeft(rest[sp:], " ")
	c := strings.IndexByte(rest, ':')
	if c < 0 {
		return Event{}, false
	}
	ts, err := strconv.ParseFloat(rest[:c], 64)
	if err != nil {
		return Event{}, false
	}
	rest = strings.TrimLeft(rest[c+1:], " ")
	c = strings.IndexByte(rest, ':')
	if c < 0 {
		return Event{}, false
	}
	name, args := rest[:c], rest[c+1:] // args keeps its leading space so every key can be searched as " key "

	var e Event
	switch name {
	case "block_bio_queue":
		e.Kind = KindBlock
	case "xfs_file_buffered_read", "xfs_file_direct_read":
		e.Kind = KindXfsRead
	case "xfs_file_buffered_write", "xfs_file_direct_write":
		e.Kind = KindXfsWrite
	case "xfs_trans_commit":
		e.Kind = KindXfsMeta
	case "fuse_request_send":
		e.Kind = KindFuseSend
	case "fuse_request_end":
		e.Kind = KindFuseEnd
	case "sched_process_exec":
		e.Kind = KindExec
	default:
		return Event{}, false
	}

	// Task: comms may contain dashes, spaces and colons; the id is what follows the LAST dash.
	head := strings.TrimSpace(line[:cs])
	d := strings.LastIndexByte(head, '-')
	if d <= 0 {
		return Event{}, false
	}
	tid, err := strconv.Atoi(head[d+1:])
	if err != nil {
		return Event{}, false
	}
	e.T, e.TID = ts, tid
	e.Comm = strings.Clone(head[:d])

	switch e.Kind {
	case KindBlock:
		// " 9,1 RA 24523393752 + 512 [shfs]"
		devTok, r := token(args)
		rwbs, r := token(r)
		_, r = token(r) // sector
		_, r = token(r) // "+"
		nsec, _ := token(r)
		maj, min, ok := strings.Cut(devTok, ",")
		if !ok {
			return Event{}, false
		}
		a, err1 := strconv.ParseUint(maj, 10, 32)
		b, err2 := strconv.ParseUint(min, 10, 32)
		n, err3 := strconv.ParseInt(nsec, 10, 64)
		if err1 != nil || err2 != nil || err3 != nil || n < 0 || n > math.MaxInt64/512 {
			return Event{}, false
		}
		e.Dev = MkDev(uint32(a), uint32(b))
		e.Write = strings.IndexByte(rwbs, 'W') >= 0
		e.Bytes = n * 512
	case KindXfsRead, KindXfsWrite, KindXfsMeta:
		e.Dev, _ = devField(args) // lenient: xfs_trans_commit only promises "dev M:m"
		if e.Kind == KindXfsMeta {
			break
		}
		e.Ino, _ = numField(args, " ino ")
		// bytecount on 6.x; plain count on older kernels. " count " cannot match inside "bytecount".
		b, ok := numField(args, " bytecount ")
		if !ok {
			b, _ = numField(args, " count ")
		}
		if b > math.MaxInt64 {
			return Event{}, false
		}
		e.Bytes = int64(b)
	case KindFuseSend, KindFuseEnd:
		conn, ok1 := numField(args, " connection ")
		req, ok2 := numField(args, " req ")
		if !ok1 || !ok2 || conn > math.MaxUint32 {
			return Event{}, false
		}
		e.Conn, e.Req = uint32(conn), req
		n, _ := numField(args, " len ")
		if n > math.MaxInt64 {
			return Event{}, false
		}
		e.Bytes = int64(n)
		if e.Kind == KindFuseSend {
			op, _ := numField(args, " opcode ")
			if op > math.MaxInt {
				return Event{}, false
			}
			e.Op = int(op)
		}
	case KindExec:
		i := strings.Index(args, " filename=")
		if i < 0 {
			return Event{}, false
		}
		f := args[i+len(" filename="):]
		if j := strings.Index(f, " pid="); j >= 0 { // a path may hold spaces, so cut at " pid=" not at the first space
			f = f[:j]
		}
		e.Exe = strings.Clone(f)
		e.ExecPID = e.TID
		if p, ok := numField(args, " pid="); ok {
			if p > math.MaxInt {
				return Event{}, false
			}
			e.ExecPID = int(p)
		}
	}
	return e, true
}

// cpuColumn finds "[ddd]". A comm could in theory contain brackets, so require digits inside; the
// block event's trailing "[shfs]" never matches because it is not numeric and comes later anyway.
func cpuColumn(line string) (start, end int) {
	for i := 0; i < len(line); i++ {
		if line[i] != '[' {
			continue
		}
		j := i + 1
		for j < len(line) && line[j] >= '0' && line[j] <= '9' {
			j++
		}
		if j > i+1 && j < len(line) && line[j] == ']' {
			return i, j
		}
	}
	return -1, -1
}

// token splits off the first space-delimited word.
func token(s string) (tok, rest string) {
	s = strings.TrimLeft(s, " ")
	i := strings.IndexByte(s, ' ')
	if i < 0 {
		return s, ""
	}
	return s[:i], s[i:]
}

// numField returns the number following key (decimal, or hex with 0x prefix; both appear in tracepoint formats).
func numField(args, key string) (uint64, bool) {
	i := strings.Index(args, key)
	if i < 0 {
		return 0, false
	}
	v, _ := token(args[i+len(key):])
	v, hex := strings.CutPrefix(v, "0x")
	base := 10
	if hex {
		base = 16
	}
	n, err := strconv.ParseUint(v, base, 64)
	return n, err == nil
}

// devField parses " dev 9:1".
func devField(args string) (uint32, bool) {
	i := strings.Index(args, " dev ")
	if i < 0 {
		return 0, false
	}
	v, _ := token(args[i+len(" dev "):])
	maj, min, ok := strings.Cut(v, ":")
	if !ok {
		return 0, false
	}
	a, err1 := strconv.ParseUint(maj, 10, 32)
	b, err2 := strconv.ParseUint(min, 10, 32)
	if err1 != nil || err2 != nil {
		return 0, false
	}
	return MkDev(uint32(a), uint32(b)), true
}
