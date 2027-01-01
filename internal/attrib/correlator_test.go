package attrib

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"spinuptracer/internal/trace"
)

type fakeRes struct {
	comms   map[int]string
	kernel  map[int]bool
	lookups map[int]int
	execs   map[int]string
}

func newFake() *fakeRes {
	return &fakeRes{comms: map[int]string{}, kernel: map[int]bool{}, lookups: map[int]int{}, execs: map[int]string{}}
}

func (f *fakeRes) Lookup(tid int, comm string) Proc {
	f.lookups[tid]++
	if n, ok := f.comms[tid]; ok {
		comm = n
	} else if e, ok := f.execs[tid]; ok {
		comm = filepath.Base(e)
	}
	return Proc{PID: tid, Comm: comm, Kernel: f.kernel[tid]}
}
func (f *fakeRes) NoteExec(pid int, exe string) { f.execs[pid] = exe }

const dev91 = 9<<20 | 1

func send_(t float64, tid int, req uint64, op int) trace.Event {
	return trace.Event{T: t, Kind: trace.KindFuseSend, TID: tid, Comm: "<...>", Conn: 47, Req: req, Op: op}
}
func end_(t float64, tid int, req uint64) trace.Event {
	return trace.Event{T: t, Kind: trace.KindFuseEnd, TID: tid, Conn: 47, Req: req} // no comm, as in the raw buffer
}
func blk(t float64, tid int, comm string, bytes int64) trace.Event {
	return trace.Event{T: t, Kind: trace.KindBlock, TID: tid, Comm: comm, Dev: dev91, Bytes: bytes}
}
func xread(t float64, tid int, ino uint64) trace.Event {
	return trace.Event{T: t, Kind: trace.KindXfsRead, TID: tid, Comm: "shfs", Dev: dev91, Ino: ino, Bytes: 4096}
}

func feed(c *Correlator, evs ...trace.Event) (all []Access) {
	for _, e := range evs {
		a, _ := c.Feed(e)
		all = append(all, a...)
	}
	return
}

func TestFuseReadWithSpinUp(t *testing.T) {
	f := newFake()
	f.comms[500] = "jellyfin"
	c := warm(New(f), 10, 11)
	acc := feed(c, send_(100, 500, 1, 15), xread(100.001, 10, 0x77), blk(100.002, 10, "shfs", 262144), end_(112.5, 10, 1))
	if len(acc) != 1 {
		t.Fatalf("want 1 access, got %+v", acc)
	}
	a := acc[0]
	if a.Proc.Comm != "jellyfin" || a.Via != "fuse" || a.Op != 15 || a.Ino != 0x77 || a.Bytes != 262144 || !a.Disk || a.Meta || a.T != 100.002 {
		t.Fatalf("bad access %+v", a)
	}
	if s, p := c.Stats(); s != 0 || p != 0 {
		t.Fatalf("leak: %d %d", s, p)
	}
}

// A thread of the NFS server works for one client after the other.
func TestNFSClient(t *testing.T) {
	f := newFake()
	f.comms[900], f.comms[901], f.comms[51] = "nfsd", "cp", "shfs"
	c := New(f)
	nfs := func(t float64, tid int, addr string) trace.Event {
		return trace.Event{T: t, Kind: trace.KindNFS, TID: tid, Name: addr}
	}
	acc := feed(c, nfs(1, 900, "192.0.2.7"), blk(1.1, 900, "nfsd", 4096), nfs(2, 900, "192.0.2.8"), blk(2.1, 900, "nfsd", 4096), blk(3, 901, "cp", 4096),
		nfs(4, 900, "192.0.2.9"), send_(4.1, 900, 7, 15), xread(4.2, 51, 5), blk(4.3, 51, "shfs", 4096), end_(4.4, 51, 7))
	var got []string
	for _, a := range acc {
		got = append(got, a.Via+" "+a.Proc.Comm+" "+a.Proc.Remote)
	}
	if s := strings.Join(got, "|"); s != "direct nfsd 192.0.2.7|direct nfsd 192.0.2.8|direct cp |fuse nfsd 192.0.2.9" {
		t.Fatal(s)
	}
}

func TestTwoThreadsNoCrossAttribution(t *testing.T) {
	f := newFake()
	f.comms[500], f.comms[501] = "a", "b"
	c := warm(New(f), 10, 11)
	acc := feed(c,
		send_(1, 500, 1, 15), send_(1, 501, 2, 15),
		blk(1.1, 10, "shfs", 512), blk(1.2, 11, "shfs", 1024),
		end_(1.3, 11, 2), end_(1.4, 10, 1))
	// thread 11's end arrived first: thread 10's event must wait for its own end
	if len(acc) != 2 || acc[0].Proc.Comm != "b" || acc[0].Bytes != 1024 || acc[1].Proc.Comm != "a" || acc[1].Bytes != 512 {
		t.Fatalf("%+v", acc)
	}
}

func TestMetadataOnly(t *testing.T) {
	f := newFake()
	f.comms[500] = "ls"
	c := warm(New(f), 10, 11)
	acc := feed(c, send_(1, 500, 1, 1), blk(1.1, 10, "shfs", 4096), end_(1.2, 10, 1))
	if len(acc) != 1 || !acc[0].Meta || acc[0].Op != 1 || acc[0].Ino != 0 || acc[0].Proc.Comm != "ls" {
		t.Fatalf("%+v", acc)
	}
}

func TestSeveralFilesPutBytesOnMeta(t *testing.T) {
	c := warm(New(newFake()), 10)
	acc := feed(c, send_(1, 500, 1, 15), xread(1.1, 10, 1), xread(1.2, 10, 2), blk(1.3, 10, "shfs", 1000), end_(1.4, 10, 1))
	if len(acc) != 3 || !acc[0].Meta || acc[0].Bytes != 1000 || acc[1].Bytes != 0 || acc[2].Bytes != 0 {
		t.Fatalf("%+v", acc)
	}
}

func TestCacheHitDropped(t *testing.T) {
	c := warm(New(newFake()), 10)
	if acc := feed(c, send_(1, 500, 1, 15), xread(1.1, 10, 1), end_(1.2, 10, 1)); len(acc) != 0 {
		t.Fatalf("%+v", acc)
	}
}

func TestDirectReader(t *testing.T) {
	f := newFake()
	f.comms[900] = "rsync"
	c := New(f)
	acc := feed(c, xread(1, 900, 0x5), blk(1.01, 900, "rsync", 4096), blk(50, 900, "rsync", 512))
	if len(acc) != 2 || acc[0].Via != "direct" || acc[0].Proc.Comm != "rsync" || acc[0].Ino != 0x5 || acc[0].Meta {
		t.Fatalf("%+v", acc)
	}
	if !acc[1].Meta || acc[1].Ino != 0 { // lastFile too old
		t.Fatalf("stale file attached: %+v", acc[1])
	}
}

func TestKernelWriteAndDirtier(t *testing.T) {
	f := newFake()
	f.kernel[77] = true
	f.comms[77] = "kworker/u8:2"
	f.comms[500] = "cp"
	c := warm(New(f), 10, 11)
	acc := feed(c, blk(5, 77, "kworker/u8:2", 8192))
	if len(acc) != 1 || acc[0].Via != "kernel" || !acc[0].Disk {
		t.Fatalf("%+v", acc)
	}
	w := trace.Event{T: 2.1, Kind: trace.KindXfsWrite, TID: 10, Comm: "shfs", Dev: dev91, Ino: 9, Bytes: 100}
	m := trace.Event{T: 2.2, Kind: trace.KindXfsMeta, TID: 10, Comm: "shfs", Dev: dev91}
	acc = feed(c, send_(2, 500, 3, 16), w, m, end_(2.3, 10, 3))
	if len(acc) != 2 || acc[0].Disk || !acc[0].Write || acc[0].Ino != 9 || acc[0].Proc.Comm != "cp" || acc[1].Disk || !acc[1].Meta || acc[1].Proc.Comm != "cp" {
		t.Fatalf("%+v", acc)
	}
}

func TestEndWithUnknownSend(t *testing.T) {
	c := warm(New(newFake()), 10)
	acc := feed(c, blk(1, 10, "shfs", 512), end_(1.1, 10, 99))
	if len(acc) != 1 || acc[0].Proc.Comm != "?" || acc[0].Via != "fuse" {
		t.Fatalf("%+v", acc)
	}
}

func TestOutOfOrder(t *testing.T) {
	f := newFake()
	f.comms[500] = "x"
	c := warm(New(f), 10, 11)
	// block printed before the xfs read that was stamped earlier (seen in the real capture)
	acc := feed(c, send_(1, 500, 1, 15), blk(1.3, 10, "shfs", 512), xread(1.2, 10, 4), end_(1.4, 10, 1))
	if len(acc) != 1 || acc[0].Ino != 4 || acc[0].T != 1.3 {
		t.Fatalf("%+v", acc)
	}
	// a disk event stamped before the end but printed after it still belongs to that request
	acc = feed(c, send_(2, 500, 2, 15), end_(2.5, 10, 2), blk(2.4, 10, "shfs", 512))
	if len(acc) != 1 || acc[0].Proc.Comm != "x" {
		t.Fatalf("late event: %+v", acc)
	}
	// a later event stays pending for the next request
	if acc = feed(c, blk(3, 10, "shfs", 1)); len(acc) != 0 {
		t.Fatalf("%+v", acc)
	}
}

func TestFlushTimeouts(t *testing.T) {
	c := warm(New(newFake()), 10)
	feed(c, end_(1, 10, 1), send_(2, 500, 5, 15), blk(10, 10, "shfs", 512))
	if s, p := c.Stats(); s != 1 || p != 1 {
		t.Fatalf("%d %d", s, p)
	}
	if acc := c.Flush(129); len(acc) != 0 {
		t.Fatalf("early flush %+v", acc)
	}
	acc := c.Flush(131)
	if len(acc) != 1 || acc[0].Proc.Comm != "?" || acc[0].Via != "fuse" {
		t.Fatalf("%+v", acc)
	}
	if s, p := c.Stats(); s != 0 || p != 0 {
		t.Fatalf("%d %d", s, p)
	}
}

func TestHolding(t *testing.T) {
	c := New(newFake())
	any := func(uint32, bool) bool { return true }
	feed(c, send_(2, 500, 5, 28), blk(3, 10, "shfs", 512))
	if c.Holding(any) == nil || c.Holding(func(dev uint32, write bool) bool { return write }) != nil {
		t.Fatal("a read of an unfinished request is held")
	}
	if acc := feed(c, end_(60, 10, 5)); len(acc) != 1 || acc[0].Proc.PID != 500 || c.Holding(any) != nil { // several disks later
		t.Fatalf("%+v", acc)
	}
}

func TestServerThreadLearnedByComm(t *testing.T) {
	c := warm(New(newFake()), 10)
	// thread 99 has not answered anything yet
	if acc := feed(c, blk(2, 99, "shfs", 512)); len(acc) != 0 {
		t.Fatalf("new shfs thread treated as direct: %+v", acc)
	}
	// unknown comm, never ended: direct
	if acc := feed(c, blk(2, 98, "<...>", 512)); len(acc) != 1 || acc[0].Via != "direct" {
		t.Fatalf("%+v", acc)
	}
}

func TestNoLookupPerSend(t *testing.T) {
	f := newFake()
	c := warm(New(f), 10, 11)
	for i := 0; i < 100; i++ {
		feed(c, send_(1, 500, uint64(i), 3), end_(1.1, 10, uint64(i)))
	}
	if len(f.lookups) != 0 {
		t.Fatalf("lookups: %v", f.lookups)
	}
}

func TestExec(t *testing.T) {
	f := newFake()
	c := warm(New(f), 10, 11)
	_, ex := c.Feed(trace.Event{T: 1, Kind: trace.KindExec, TID: 5, Comm: "<...>", Exe: "/usr/bin/find", ExecPID: 5})
	if ex == nil || ex.Exe != "/usr/bin/find" || ex.Proc.Comm != "find" {
		t.Fatalf("%+v", ex)
	}
}

// ---- replay of the real captures with a throwaway line reader (independent of trace.ParseLine) ----

func readCapture(t *testing.T, name string) []trace.Event {
	t.Helper()
	fh, err := os.Open(filepath.Join("..", "trace", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	var evs []trace.Event
	sc := bufio.NewScanner(fh)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 6 {
			continue
		}
		i := strings.LastIndexByte(f[0], '-')
		tid, _ := strconv.Atoi(f[0][i+1:])
		ts, _ := strconv.ParseFloat(strings.TrimSuffix(f[3], ":"), 64)
		e := trace.Event{T: ts, TID: tid, Comm: f[0][:i]}
		kv := func(k string) string {
			for j, s := range f {
				if s == k && j+1 < len(f) {
					return f[j+1]
				}
			}
			return ""
		}
		num := func(s string) uint64 { v, _ := strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 64); return v }
		dec := func(s string) uint64 { v, _ := strconv.ParseUint(s, 10, 64); return v }
		switch strings.TrimSuffix(f[4], ":") {
		case "fuse_request_send":
			e.Kind, e.Conn, e.Req, e.Op = trace.KindFuseSend, uint32(dec(kv("connection"))), dec(kv("req")), int(dec(kv("opcode")))
		case "fuse_request_end":
			e.Kind, e.Conn, e.Req = trace.KindFuseEnd, uint32(dec(kv("connection"))), dec(kv("req"))
		case "xfs_file_buffered_read":
			e.Kind, e.Dev, e.Ino, e.Bytes = trace.KindXfsRead, dev91, num(kv("ino")), int64(num(kv("bytecount")))
		case "block_bio_queue":
			e.Kind, e.Dev, e.Bytes = trace.KindBlock, dev91, int64(dec(f[9]))*512
		case "xfs_buf_read":
			// metadata buffer read by a task (the capture has no block events for the host find):
			// treated as a disk-side event only so the direct path can be exercised.
			e.Kind, e.Dev, e.Bytes = trace.KindBlock, dev91, int64(num(kv("bbcount")))*512
		case "sched_process_exec":
			p := strings.TrimPrefix(kv2(f, "pid="), "pid=")
			e.Kind, e.Exe, e.ExecPID = trace.KindExec, strings.TrimPrefix(kv2(f, "filename="), "filename="), int(dec(p))
		default:
			continue
		}
		evs = append(evs, e)
	}
	return evs
}

func kv2(f []string, prefix string) string {
	for _, s := range f {
		if strings.HasPrefix(s, prefix) {
			return s
		}
	}
	return ""
}

func replay(c *Correlator, evs []trace.Event) (all []Access) {
	for _, e := range evs {
		a, _ := c.Feed(e)
		all = append(all, a...)
	}
	return append(all, c.Flush(1e12)...)
}

// The playback capture is a sample: only ~45% of its FuseEnds have their FuseSend in the file (the
// rest were lost when it was cut). So the check is against ground truth computed independently by
// looking ahead in the file, not against a fixed percentage.
func TestReplayPlayback(t *testing.T) {
	evs := readCapture(t, "playback.trace")
	type k struct {
		conn uint32
		req  uint64
	}
	sent := map[k]bool{}
	learned := map[int]bool{}
	learnedComm := map[string]bool{}
	var wantKnown, wantUnknown int64
	var ends, endsKnown int
	for i, e := range evs {
		switch e.Kind {
		case trace.KindFuseSend:
			sent[k{e.Conn, e.Req}] = true
		case trace.KindFuseEnd:
			learned[e.TID], learnedComm[e.Comm] = true, true
			ends++
			if sent[k{e.Conn, e.Req}] {
				endsKnown++
			}
		case trace.KindBlock:
			if !learned[e.TID] && !learnedComm[e.Comm] {
				continue // thread not yet recognised: the correlator treats it as direct
			}
			ok := false
			for j := i + 1; j < len(evs); j++ {
				n := evs[j]
				if n.Kind == trace.KindFuseEnd && n.TID == e.TID {
					// the send is before the end in file order; check the whole prefix
					for _, s := range evs[:j] {
						if s.Kind == trace.KindFuseSend && s.Conn == n.Conn && s.Req == n.Req && s.T <= e.T+.001 {
							ok = true
							break
						}
					}
					break
				}
			}
			if ok {
				wantKnown += e.Bytes
			} else {
				wantUnknown += e.Bytes
			}
		}
	}
	acc := replay(New(newFake()), evs)
	var gotKnown, gotUnknown int64
	for _, a := range acc {
		if a.Via != "fuse" || !a.Disk {
			continue
		}
		if a.Proc.Comm == "?" {
			gotUnknown += a.Bytes
		} else if a.Proc.PID != 876770 {
			t.Fatalf("wrong client %+v", a)
		} else {
			gotKnown += a.Bytes
		}
	}
	t.Logf("ends with send in file: %d/%d; block bytes known %d unknown %d", endsKnown, ends, gotKnown, gotUnknown)
	if gotKnown == 0 || gotKnown != wantKnown || gotUnknown != wantUnknown {
		t.Fatalf("known %d (want %d), unknown %d (want %d)", gotKnown, wantKnown, gotUnknown, wantUnknown)
	}
}

func TestReplayDirectFind(t *testing.T) {
	f := newFake()
	c := New(f)
	acc := replay(c, readCapture(t, "direct_find.trace"))
	var fuse, known, find int
	for _, a := range acc {
		switch {
		case a.Via == "fuse" && a.Disk:
			fuse++
			if a.Proc.Comm != "?" {
				known++
			}
		case a.Via == "direct" && a.Proc.Comm == "find":
			find++
		}
	}
	t.Logf("fuse %d known %d, find direct %d", fuse, known, find)
	if fuse == 0 || float64(known) < 0.95*float64(fuse) {
		t.Fatalf("only %d of %d resolved", known, fuse)
	}
	if find == 0 {
		t.Fatal("find not seen as direct")
	}
}

// ---- benchmark: ~2800 send/end pairs and ~1300 disk-side events per simulated second ----

func BenchmarkFeed(b *testing.B) {
	f := newFake()
	f.comms[500] = "jellyfin"
	c := New(f)
	c.SetAsleep(func(uint32) bool { return false }) // production: awake disks, predicate cost only
	for i := 10; i < 20; i++ {
		warm(c, i)
	}
	var evs []trace.Event
	var req uint64
	for i := 0; i < 2800; i++ {
		req++
		ts := float64(i) / 2800
		tid := 10 + i%10
		evs = append(evs, send_(ts, 500, req, 15))
		if i%2 == 0 { // 1300+ disk-side events: a read event plus a block event on every other request
			evs = append(evs, xread(ts+1e-5, tid, uint64(i%7)+1), blk(ts+2e-5, tid, "shfs", 4096))
		}
		if i%14 == 0 {
			evs = append(evs, lookup(ts+3e-5, tid, 0x55, "name"))
		}
		if i%56 == 0 {
			evs = append(evs, trace.Event{T: ts, Kind: trace.KindFork, TID: 500, PPID: 500, ChildPID: 9000 + i%100, ChildComm: "sh"})
		}
		evs = append(evs, end_(ts+1e-4, tid, req))
	}
	b.ReportAllocs()
	b.ResetTimer()
	n := 0
	for i := 0; i < b.N; i++ {
		off := float64(i)
		for _, e := range evs {
			e.T += off
			c.Feed(e)
		}
		n += len(evs)
		if i%10 == 0 {
			c.Flush(off)
		}
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(n), "ns/event")
}

// warm teaches the correlator that these tids are FUSE server threads (a thread is only
// recognised once it has emitted a FuseEnd; the real stream is continuous so this is the steady state).
func warm(c *Correlator, tids ...int) *Correlator {
	for _, t := range tids {
		c.Feed(end_(0, t, 1<<40+uint64(t)))
	}
	return c
}

func (f *fakeRes) NoteArgs(pid int, args string)           {}
func (f *fakeRes) NoteFork(parent, child int, comm string) {}

type pathRes struct {
	*fakeRes
	calls map[pathKey]int
	tids  []int
	paths map[uint64]string
}

func (p *pathRes) PathOf(tid int, dev uint32, ino uint64) string {
	p.calls[pathKey{dev, ino}]++
	p.tids = append(p.tids, tid)
	return p.paths[ino]
}

func newPathRes() *pathRes {
	return &pathRes{fakeRes: newFake(), calls: map[pathKey]int{}, paths: map[uint64]string{0x77: "/mnt/disk1/Movies/a.mkv"}}
}

func lookup(t float64, tid int, dir uint64, name string) trace.Event {
	return trace.Event{T: t, Kind: trace.KindXfsLookup, TID: tid, Dev: dev91, Ino: dir, Name: name}
}

func TestLookupNameOnMetadataRequest(t *testing.T) {
	f := newFake()
	f.comms[500] = "ls"
	c := warm(New(f), 10)
	acc := feed(c, send_(1, 500, 1, 1), lookup(1.05, 10, 0x55, "a"), lookup(1.06, 10, 0x56, "b"), blk(1.1, 10, "shfs", 4096), end_(1.2, 10, 1))
	if len(acc) != 1 || !acc[0].Meta || acc[0].Name != "b" || acc[0].Ino != 0x56 {
		t.Fatalf("%+v", acc)
	}
	// a request with a file inode keeps it and gets no name
	acc = feed(c, send_(2, 500, 2, 15), lookup(2.05, 10, 0x55, "a"), xread(2.1, 10, 0x77), blk(2.2, 10, "shfs", 4096), end_(2.3, 10, 2))
	if len(acc) != 1 || acc[0].Ino != 0x77 || acc[0].Name != "" {
		t.Fatalf("%+v", acc)
	}
	// lookups alone emit nothing and leave no pending events behind
	if acc = feed(c, send_(3, 500, 3, 1), lookup(3.1, 10, 0x55, "a"), end_(3.2, 10, 3)); len(acc) != 0 {
		t.Fatalf("%+v", acc)
	}
	if _, p := c.Stats(); p != 0 {
		t.Fatalf("pending %d", p)
	}
}

func TestLookupNameDirect(t *testing.T) {
	f := newFake()
	f.comms[900] = "find"
	c := New(f)
	acc := feed(c, lookup(1, 900, 0x55, "Movies"), blk(1.5, 900, "find", 4096), blk(20, 900, "find", 4096))
	if len(acc) != 2 || acc[0].Name != "Movies" || acc[0].Ino != 0x55 || !acc[0].Meta {
		t.Fatalf("%+v", acc)
	}
	if acc[1].Name != "" { // too old
		t.Fatalf("stale name %+v", acc[1])
	}
}

func TestForkEventReachesResolver(t *testing.T) {
	r := &forkRes{fakeRes: newFake()}
	New(r).Feed(trace.Event{Kind: trace.KindFork, TID: 5, PPID: 5, ChildPID: 6, ChildComm: "sh"})
	if r.got != [3]any{5, 6, "sh"} {
		t.Fatalf("%v", r.got)
	}
}

type forkRes struct {
	*fakeRes
	got [3]any
}

func (f *forkRes) NoteFork(p, c int, comm string) { f.got = [3]any{p, c, comm} }

func TestEagerPathOnlyWhenAsleep(t *testing.T) {
	r := newPathRes()
	r.comms[500] = "jellyfin"
	c := warm(New(r), 10)
	asleep := true
	c.SetAsleep(func(dev uint32) bool { return asleep && dev == dev91 })

	// two file events for the same inode while the disk sleeps: one scan, done at the file event
	// (the end arrives 12 s later, when the file would already be closed)
	evs := []trace.Event{send_(100, 500, 1, 15), xread(100.0, 10, 0x77), xread(100.1, 10, 0x77), blk(100.2, 10, "shfs", 4096)}
	feed(c, evs...)
	if n := r.calls[pathKey{dev91, 0x77}]; n != 1 || r.tids[0] != 10 {
		t.Fatalf("calls %v tids %v", r.calls, r.tids)
	}
	acc := feed(c, end_(112, 10, 1))
	if len(acc) != 1 || acc[0].Path != "/mnt/disk1/Movies/a.mkv" {
		t.Fatalf("%+v", acc)
	}

	// disk awake: no scan at all, and no path unless one is cached from before
	asleep = false
	acc = feed(c, send_(200, 500, 2, 15), xread(200, 10, 0x88), blk(200.1, 10, "shfs", 4096), end_(200.2, 10, 2))
	if len(acc) != 1 || acc[0].Path != "" || r.calls[pathKey{dev91, 0x88}] != 0 {
		t.Fatalf("%+v %v", acc, r.calls)
	}

	// direct reader, asleep: own tid is scanned
	asleep = true
	r.paths[0x99] = "/mnt/disk1/b"
	x := xread(300, 900, 0x99)
	x.Comm = "rsync"
	acc = feed(c, x, blk(300.1, 900, "rsync", 4096))
	if r.tids[len(r.tids)-1] != 900 {
		t.Fatalf("tids %v", r.tids)
	}
	if len(acc) != 1 || acc[0].Via != "direct" || acc[0].Path == "" {
		t.Fatalf("%+v", acc)
	}
	// cached entries age out
	c.Flush(300 + 61)
	if len(c.paths) != 0 {
		t.Fatalf("paths not pruned: %v", c.paths)
	}
}

func TestNoScanWithoutSetAsleep(t *testing.T) {
	r := newPathRes()
	c := warm(New(r), 10)
	feed(c, send_(1, 500, 1, 15), xread(1, 10, 0x77), blk(1.1, 10, "shfs", 4096), end_(1.2, 10, 1))
	if len(r.calls) != 0 {
		t.Fatalf("%v", r.calls)
	}
}

type dirRes struct {
	*fakeRes
	calls []dirCall
	dirs  map[int]string
}
type dirCall struct {
	tid int
	dev uint32
}

func (d *dirRes) DirOf(tid int, dev uint32) string {
	d.calls = append(d.calls, dirCall{tid, dev})
	return d.dirs[tid]
}

func TestDirectScanPath(t *testing.T) {
	r := &dirRes{fakeRes: newFake(), dirs: map[int]string{900: "/mnt/disk2/backup"}}
	r.comms[900] = "find"
	c := New(r)
	asleep := false
	c.SetAsleep(func(uint32) bool { return asleep })
	if acc := feed(c, blk(1, 900, "find", 4096)); len(acc) != 1 || acc[0].Path != "" || len(r.calls) != 0 {
		t.Fatalf("awake: %+v %v", acc, r.calls)
	}
	asleep = true
	acc := feed(c, blk(5, 900, "find", 4096))
	if len(acc) != 1 || !acc[0].Meta || acc[0].Path != "/mnt/disk2/backup" || len(r.calls) != 1 || r.calls[0] != (dirCall{900, dev91}) {
		t.Fatalf("asleep: %+v %v", acc, r.calls)
	}
	// a block that belongs to a file read does not scan directories
	r.calls = nil
	acc = feed(c, xread(10, 900, 0x5), blk(10.01, 900, "find", 4096))
	if len(acc) != 1 || acc[0].Meta || len(r.calls) != 0 {
		t.Fatalf("%+v %v", acc, r.calls)
	}
}

func TestClientDirForStalledMetadataRequest(t *testing.T) {
	r := &dirRes{fakeRes: newFake(), dirs: map[int]string{500: "/mnt/user/Media/Shows"}}
	r.comms[500] = "ls"
	c := warm(New(r), 10, 11)
	c.SetAsleep(func(uint32) bool { return true })

	feed(c, send_(100, 500, 1, 28), blk(100.2, 10, "shfs", 4096))
	c.Flush(100.5) // too early: the request is not "stuck" yet
	if len(r.calls) != 0 {
		t.Fatalf("%v", r.calls)
	}
	c.Flush(102.2)
	c.Flush(104.2) // asked once per request
	if len(r.calls) != 1 || r.calls[0] != (dirCall{500, 0}) {
		t.Fatalf("%v", r.calls)
	}
	acc := feed(c, end_(112, 10, 1))
	if len(acc) != 1 || !acc[0].Meta || acc[0].Path != "/mnt/user/Media/Shows" || acc[0].Proc.Comm != "ls" {
		t.Fatalf("%+v", acc)
	}
	// state is per request: the next one starts clean
	acc = feed(c, send_(200, 500, 2, 28), blk(200.1, 10, "shfs", 4096), end_(200.2, 10, 2))
	if len(acc) != 1 || acc[0].Path != "" {
		t.Fatalf("%+v", acc)
	}

	// two clients stuck at the same time: the pairing is unknowable, so no guess
	r.calls = nil
	feed(c, send_(300, 500, 3, 28), send_(300.01, 501, 4, 28), blk(300.2, 10, "shfs", 4096))
	c.Flush(303)
	if len(r.calls) != 0 {
		t.Fatalf("guessed among several clients: %v", r.calls)
	}
}

// The disk is up and seen to be up, but the files read right after still go into the record of the wake-up.
func TestNamesJustAfterTheWake(t *testing.T) {
	r := newPathRes()
	r.comms[500] = "jellyfin"
	c := warm(New(r), 10)
	c.SetAsleep(func(uint32) bool { return false })
	c.SetNaming(func(dev uint32, write bool, t float64) bool { return dev == dev91 && !write && t < 150 })
	acc := feed(c, send_(100, 500, 1, 15), xread(100, 10, 0x77), blk(100.1, 10, "shfs", 4096), end_(100.2, 10, 1))
	if len(acc) != 1 || acc[0].Path != "/mnt/disk1/Movies/a.mkv" {
		t.Fatalf("%+v", acc)
	}
	feed(c, send_(200, 500, 2, 15), xread(200, 10, 0x88), blk(200.1, 10, "shfs", 4096), end_(200.2, 10, 2))
	if r.calls[pathKey{dev91, 0x88}] != 0 {
		t.Error("scanned long after the wake-up")
	}
}

// What is deleted or renamed has no file left to ask for its name: our own probes give it, in the thread that does the work.
func TestGone(t *testing.T) {
	gone := func(t float64, tid int, p string) trace.Event {
		return trace.Event{T: t, Kind: trace.KindGone, TID: tid, Name: p}
	}
	c := New(newFake())
	acc := feed(c, end_(1, 7, 1), send_(2, 50, 2, 10), gone(2.1, 7, "/mnt/disk1/a/x.nfo"), blk(2.2, 7, "shfs", 4096), end_(12, 7, 2))
	if len(acc) != 1 || acc[0].Path != "/mnt/disk1/a/x.nfo" || acc[0].Meta || acc[0].Op != 10 {
		t.Errorf("through a user share: %+v", acc)
	}
	acc = feed(c, send_(13, 50, 3, 3), blk(13.2, 7, "shfs", 4096), end_(14, 7, 3)) // the next request of the same thread
	if len(acc) != 1 || acc[0].Path != "" {
		t.Errorf("the name stayed: %+v", acc)
	}
	acc = feed(c, gone(20, 60, "/mnt/disk1/b"), blk(20.1, 60, "rm", 4096), blk(30, 60, "rm", 4096))
	if len(acc) != 2 || acc[0].Path != "/mnt/disk1/b" || acc[1].Path != "" {
		t.Errorf("directly: %+v", acc)
	}
}
