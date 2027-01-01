package trace

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeTree builds a tracefs-like directory with the real format files for the given events and 2 CPUs.
func fakeTree(t *testing.T, events ...string) string {
	t.Helper()
	root := t.TempDir()
	inst := filepath.Join(root, "instances", "spinuptracer")
	os.WriteFile(filepath.Join(root, "tracing_on"), []byte("0"), 0o644)
	copyFmt := func(src, dst string) {
		b, err := os.ReadFile(filepath.Join(rawDir, "formats", filepath.FromSlash(src)))
		if err != nil {
			t.Fatal(err)
		}
		dst = filepath.Join(inst, "events", filepath.FromSlash(dst))
		os.MkdirAll(filepath.Dir(dst), 0o755)
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	copyFmt("header_page", "header_page")
	copyFmt("ftrace/print/format", "ftrace/print/format")
	for _, e := range events {
		copyFmt(e+"/format", e+"/format")
	}
	for _, c := range []string{"cpu0", "cpu1"} {
		os.MkdirAll(filepath.Join(inst, "per_cpu", c), 0o755)
		// An empty file reads like an empty pipe.
		if err := os.WriteFile(filepath.Join(inst, "per_cpu", c, "trace_pipe_raw"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(inst, "per_cpu", c, "stats"), nil, 0o644)
	}
	return root
}

func readf(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, "instances", "spinuptracer", filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func fakeCfg(root string, up float64) Config {
	return Config{Root: root, Devs: []uint32{MkDev(9, 1), MkDev(9, 2)}, uptime: func() (float64, error) { return up, nil }, release: "6.18.1-x"}
}

func TestOpenFilters(t *testing.T) {
	root := fakeTree(t, "block/block_bio_queue", "xfs/xfs_file_buffered_read", "fuse/fuse_request_send", "fuse/fuse_request_end", "sched/sched_process_exec")
	// Stale opcode filter from a previous run must be cleared.
	os.WriteFile(filepath.Join(root, "instances", "spinuptracer", "events", "fuse", "fuse_request_send", "filter"), []byte("opcode == 15"), 0o644)
	s, err := Open(fakeCfg(root, 100))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	wantFlt := "dev == 9437185 || dev == 9437186"
	if got := readf(t, root, "events/block/block_bio_queue/filter"); got != wantFlt {
		t.Errorf("block filter %q", got)
	}
	if got := readf(t, root, "events/xfs/xfs_file_buffered_read/filter"); got != wantFlt {
		t.Errorf("xfs filter %q", got)
	}
	if got := readf(t, root, "events/fuse/fuse_request_send/filter"); got != "0" {
		t.Errorf("fuse filter not cleared: %q", got)
	}
	for f, want := range map[string]string{"trace_clock": "boot", "buffer_size_kb": "4096", "tracing_on": "1", "events/block/block_bio_queue/enable": "1"} {
		if got := readf(t, root, f); got != want {
			t.Errorf("%s = %q, want %q", f, got, want)
		}
	}
	// Optional xfs events that do not exist are skipped, not created and not an error.
	if _, err := os.Stat(filepath.Join(root, "instances", "spinuptracer", "events", "xfs", "xfs_trans_commit")); err == nil {
		t.Error("missing event was created")
	}
	if !s.FuseTracepoints() {
		t.Error("fuse tracepoints should be active")
	}
	if got := len(s.Active()); got != 5 {
		t.Errorf("active = %v", s.Active())
	}
	if got := readf(t, root, "buffer_percent"); got != "25" {
		t.Errorf("buffer_percent = %q", got)
	}
}

const argvFormat = `name: argv
ID: 1999
format:
	field:unsigned short common_type;	offset:0;	size:2;	signed:0;
	field:unsigned char common_flags;	offset:2;	size:1;	signed:0;
	field:unsigned char common_preempt_count;	offset:3;	size:1;	signed:0;
	field:int common_pid;	offset:4;	size:4;	signed:1;

	field:unsigned long __probe_ip;	offset:8;	size:8;	signed:0;
	field:u64 n;	offset:16;	size:8;	signed:0;
	field:__data_loc char[] a0;	offset:24;	size:4;	signed:1;
	field:__data_loc char[] a1;	offset:28;	size:4;	signed:1;
	field:__data_loc char[] a2;	offset:32;	size:4;	signed:1;
	field:__data_loc char[] a3;	offset:36;	size:4;	signed:1;
	field:__data_loc char[] a4;	offset:40;	size:4;	signed:1;
	field:__data_loc char[] a5;	offset:44;	size:4;	signed:1;
`

func TestArgvProbe(t *testing.T) {
	root := fakeTree(t, "block/block_bio_queue", "sched/sched_process_exec")
	dyn := filepath.Join(root, "dynamic_events")
	const other = "p:other/probe do_exit\n"
	os.WriteFile(dyn, []byte(other), 0o644)
	dir := filepath.Join(root, "instances", "spinuptracer", "events", "spinuptracer", "argv")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "format"), []byte(argvFormat), 0o644)
	s, err := Open(fakeCfg(root, 100))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !slices.Contains(s.Active(), "spinuptracer/argv") || readf(t, root, "events/spinuptracer/argv/enable") != "1" {
		t.Error(s.Active())
	}
	b, _ := os.ReadFile(dyn)
	if got := string(b); !strings.HasPrefix(got, other+"-:spinuptracer/argv\n-:spinuptracer/open\n-:spinuptracer/unlink\n-:spinuptracer/rmdir\n-:spinuptracer/rename\n-:spinuptracer/fuse_queue\n-:spinuptracer/fuse_done\n-:spinuptracer/zfs_read\n-:spinuptracer/zfs_write\n-:spinuptracer/zfs_tx\np:spinuptracer/argv start_thread n=+u0(%dx):u64 a0=+u0(+u8(%dx)):ustring a1=+u0(+u16(%dx)):ustring") {
		t.Errorf("%s", got) // others' probes must stay, and an old one of ours must go first
	}
	if got := probeGroup("spinup-tracer.2"); got != "spinup_tracer_2" {
		t.Error(got)
	}

	ev := func(n uint64, args ...string) []byte {
		p := make([]byte, 48)
		le.PutUint16(p, 1999)
		le.PutUint32(p[4:], 77)
		le.PutUint64(p[16:], n)
		for i, a := range args {
			le.PutUint32(p[24+4*i:], uint32(len(p))|uint32(len(a)+1)<<16)
			p = append(append(p, a...), 0)
		}
		return p
	}
	e, ok := s.l.event(ev(2, "bash", "/opt/a b.sh", "", "TOKEN=secret"), 1)
	if !ok || e.Kind != KindArgs || e.ExecPID != 77 || e.Args != "bash\x00/opt/a b.sh\x00" { // the environment stays out
		t.Errorf("%v %+v", ok, e)
	}
	if e, ok := s.l.event(ev(9, "1", "2", "3", "4", "5", "6"), 1); !ok || e.Args != "1\x002\x003\x004\x005\x006\x00" {
		t.Errorf("%v %+v", ok, e)
	}
	if e, _ := s.l.event(ev(1, strings.Repeat("x", 3000)), 1); len(e.Args) != maxArgsLen {
		t.Error(len(e.Args))
	}
	for _, n := range []uint64{0, 1 | 0xffd00000<<32} { // a 32-bit stack
		if e, ok := s.l.event(ev(n, "x"), 1); ok {
			t.Errorf("%d: %+v", n, e)
		}
	}
	if _, ok := s.l.event(ev(1, "x")[:40], 1); ok {
		t.Error("short event accepted")
	}
}

func TestOpenProbe(t *testing.T) {
	root := fakeTree(t, "block/block_bio_queue")
	dyn := filepath.Join(root, "dynamic_events")
	os.WriteFile(dyn, nil, 0o644)
	dir := filepath.Join(root, "instances", "spinuptracer", "events", "spinuptracer", "open")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "format"), []byte(strings.NewReplacer("name: argv", "name: open", "1999", "1998", "u64 n;", "u64 x;", " a0;", " path;").Replace(argvFormat)), 0o644)
	cfg := fakeCfg(root, 100)
	cfg.Dirs = []string{"/mnt/disk1", `/mnt/a"b`, "/mnt/disk2"}
	s, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got := readf(t, root, "events/spinuptracer/open/filter"); got != `path ~ "/mnt/disk1/*" || path ~ "/mnt/disk2/*"` {
		t.Error(got)
	}
	ev := func(path string) []byte {
		p := make([]byte, 48)
		le.PutUint16(p, 1998)
		le.PutUint32(p[24:], uint32(len(p))|uint32(len(path)+1)<<16)
		return append(append(p, path...), 0)
	}
	if e, ok := s.l.event(ev("/mnt/disk1/a b"), 1); !ok || e.Kind != KindOpen || e.Name != "/mnt/disk1/a b" {
		t.Errorf("%v %+v", ok, e)
	}
	if e, ok := s.l.event(ev("(fault)"), 1); ok {
		t.Errorf("%+v", e)
	}
}

func TestOpenWithoutFuseOrXfs(t *testing.T) {
	root := fakeTree(t, "block/block_bio_queue", "sched/sched_process_exec")
	s, err := Open(fakeCfg(root, 1))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.FuseTracepoints() {
		t.Error("FuseTracepoints should be false")
	}
	if got := strings.Join(s.Active(), ","); got != "block/block_bio_queue,sched/sched_process_exec" {
		t.Errorf("active = %s", got)
	}
}

func TestOpenErrors(t *testing.T) {
	if _, err := Open(fakeCfg(fakeTree(t, "sched/sched_process_exec"), 1)); err == nil {
		t.Error("missing block tracepoint must fail")
	}
	cfg := fakeCfg(fakeTree(t, "block/block_bio_queue"), 1)
	cfg.Devs = nil
	if _, err := Open(cfg); err == nil {
		t.Error("empty Devs must fail")
	}
	root := fakeTree(t, "block/block_bio_queue")
	os.WriteFile(filepath.Join(root, "instances", "spinuptracer", "events", "header_page"), []byte("\tfield: u64 timestamp;\toffset:0;\tsize:8;\tsigned:0;\n\tfield: local_t commit;\toffset:8;\tsize:4;\tsigned:1;\n\tfield: char data;\toffset:12;\tsize:4084;\tsigned:0;\n"), 0o644)
	if _, err := Open(fakeCfg(root, 1)); err == nil {
		t.Error("unsupported page header must fail")
	}
}

func TestPauseAndLost(t *testing.T) {
	root := fakeTree(t, "block/block_bio_queue")
	s, err := Open(fakeCfg(root, 1))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SetEnabled(false); err != nil || readf(t, root, "tracing_on") != "0" {
		t.Errorf("pause failed: %v", err)
	}
	if _, err := s.SelfTest(); err == nil {
		t.Error("SelfTest while paused must fail")
	}
	for i, n := range []string{"3", "4"} {
		d := filepath.Join(root, "instances", "spinuptracer", "per_cpu", "cpu"+string(rune('0'+i)))
		os.WriteFile(filepath.Join(d, "stats"), []byte("entries: 5\noverrun: "+n+"\ncommit overrun: 0\n"), 0o644)
	}
	if got := s.Lost(); got != 7 {
		t.Errorf("Lost = %d, want 7", got)
	}
}

func appendTo(t *testing.T, path string, data []byte) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	f.Write(data)
}

func cpuPipe(root string, cpu int) string {
	return filepath.Join(root, "instances", "spinuptracer", "per_cpu", "cpu"+string(rune('0'+cpu)), "trace_pipe_raw")
}

// blockPayload: block_bio_queue (id 1485) on dev 9:1, 8 sectors, comm "shfs".
func blockPayload(tid int32) []byte {
	p := make([]byte, 56)
	p[0], p[1] = 1485&0xff, 1485>>8
	copy(p[4:], u32(uint32(tid)))
	copy(p[8:], u32(MkDev(9, 1)))
	copy(p[24:], u32(8))
	copy(p[28:], "RA")
	copy(p[38:], "shfs")
	return p
}

func TestDrainMergesCPUsAndConvertsTime(t *testing.T) {
	root := fakeTree(t, "block/block_bio_queue")
	s, err := Open(fakeCfg(root, 1000)) // boot clock reads 1000 s now
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	sec := uint64(1e9)
	// CPU0 has events at 990.0 and 990.1 s, CPU1 at 990.05 s; the merge must interleave them.
	appendTo(t, cpuPipe(root, 0), page(4096, 990*sec, 0, rec(0, blockPayload(10)), rec(uint32(sec/10), blockPayload(12))))
	appendTo(t, cpuPipe(root, 1), page(4096, 990*sec+sec/20, 0, rec(0, blockPayload(11))))

	var got []Event
	n, err := s.Drain(func(e Event) { got = append(got, e) })
	if err != nil || n != 3 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if got[0].TID != 10 || got[1].TID != 11 || got[2].TID != 12 {
		t.Errorf("order: %d %d %d", got[0].TID, got[1].TID, got[2].TID)
	}
	want := float64(time.Now().UnixNano())/1e9 - 10 // 990 s on the boot clock was 10 s ago
	if d := got[0].T - want; d < -1 || d > 1 {
		t.Errorf("unix T off by %.3f s", d)
	}
	if got[0].Kind != KindBlock || got[0].Comm != "shfs" || got[0].Bytes != 8*512 || got[0].Dev != MkDev(9, 1) {
		t.Errorf("event %+v", got[0])
	}
	if n, _ := s.Drain(func(Event) {}); n != 0 {
		t.Errorf("second drain returned %d events", n)
	}
}

func TestDrainRealFixtures(t *testing.T) {
	root := fakeTree(t, "block/block_bio_queue", "xfs/xfs_file_buffered_read", "xfs/xfs_file_buffered_write",
		"xfs/xfs_file_direct_read", "xfs/xfs_file_direct_write", "xfs/xfs_trans_commit",
		"fuse/fuse_request_send", "fuse/fuse_request_end", "sched/sched_process_exec")
	for c := 0; c < 2; c++ {
		os.WriteFile(cpuPipe(root, c), rawFile(t, c), 0o644)
	}
	s, err := Open(fakeCfg(root, 1e6))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var last float64
	n, err := s.Drain(func(e Event) {
		if e.T < last {
			t.Fatal("events out of order")
		}
		last = e.T
	})
	l := fixtureLayout(t)
	var want int
	for c := 0; c < 2; c++ {
		evs, _ := decodeAll(l, rawFile(t, c), nil)
		want += len(evs)
	}
	if err != nil || n != want || n < 1000 {
		t.Errorf("n=%d want %d err=%v", n, want, err)
	}
}

func TestSelfTest(t *testing.T) {
	root := fakeTree(t, "block/block_bio_queue")
	s, err := Open(fakeCfg(root, 50))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	inst := filepath.Join(root, "instances", "spinuptracer")
	// Stand-in for the kernel: turn whatever lands in trace_marker into an ftrace/print record (id 5)
	// on CPU 1, preceded by a real block event on CPU 0.
	go func() {
		for {
			b, _ := os.ReadFile(filepath.Join(inst, "trace_marker"))
			if len(b) > 0 {
				appendTo(t, cpuPipe(root, 0), page(4096, 49e9, 0, rec(0, blockPayload(5))))
				appendTo(t, cpuPipe(root, 1), page(4096, 49e9+1e8, 0, rec(0, printPayload(5, string(b)))))
				return
			}
			time.Sleep(2 * time.Millisecond)
		}
	}()
	lag, err := s.SelfTest()
	if err != nil {
		t.Fatal(err)
	}
	if lag <= 0 || lag > 900*time.Millisecond {
		t.Errorf("lag %v", lag)
	}
	// The real event read during the self test is not lost.
	var n int
	s.Drain(func(Event) { n++ })
	if n != 1 {
		t.Errorf("queued events delivered = %d, want 1", n)
	}
}

func TestSelfTestTimeout(t *testing.T) {
	root := fakeTree(t, "block/block_bio_queue")
	s, err := Open(fakeCfg(root, 50))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.SelfTest(); err == nil {
		t.Error("expected timeout error")
	}
}

// Events traced after Drain began wait for the next call, so no CPU's stream can overtake another's between calls.
func TestDrainStopsAtItsStart(t *testing.T) {
	root := fakeTree(t, "block/block_bio_queue")
	up := 100.0
	cfg := fakeCfg(root, 0)
	cfg.uptime = func() (float64, error) { return up, nil }
	s, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	sec := uint64(1e9)
	appendTo(t, cpuPipe(root, 0), page(4096, 99*sec, 0, rec(0, blockPayload(1))))
	appendTo(t, cpuPipe(root, 1), page(4096, 99*sec+1, 0, rec(0, blockPayload(2)), rec(uint32(2e6), blockPayload(3)), rec(uint32(1e8), blockPayload(5)), rec(uint32(1e8), blockPayload(5))))
	var got []int
	drain := func() {
		t.Helper()
		if _, err := s.Drain(func(e Event) { got = append(got, e.TID) }); err != nil {
			t.Fatal(err)
		}
	}
	up = 99.05
	drain()
	appendTo(t, cpuPipe(root, 0), page(4096, 99*sec+6e7, 0, rec(0, blockPayload(4))))
	up = 101
	drain()
	if want := []int{1, 2, 3, 4, 5, 5}; !slices.Equal(got, want) {
		t.Errorf("order %v, want %v", got, want)
	}
}

// A full buffer must be read in one call and in constant memory: decoding it all at once once cost over 100 MB.
func TestDrainBacklogMemory(t *testing.T) {
	root := fakeTree(t, "block/block_bio_queue")
	var buf []byte
	const pages, perPage = 1024, 60
	for i := 0; i < pages; i++ {
		var recs [][]byte
		for j := 0; j < perPage; j++ {
			recs = append(recs, rec(1000, blockPayload(7)))
		}
		buf = append(buf, page(4096, 1e9+uint64(i)*1e6, 0, recs...)...)
	}
	for c := 0; c < 2; c++ {
		os.WriteFile(cpuPipe(root, c), buf, 0o644)
	}
	s, err := Open(fakeCfg(root, 1e6))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var a, b runtime.MemStats
	runtime.ReadMemStats(&a)
	n, err := s.Drain(func(Event) {})
	runtime.ReadMemStats(&b)
	if err != nil || n != 2*pages*perPage {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if got := b.TotalAlloc - a.TotalAlloc; got > 1<<20 {
		t.Errorf("drain allocated %d KB", got>>10)
	}
}

// Kernels before 6.18 record a request before it has a number.
func TestFusePair(t *testing.T) {
	for rel, want := range map[string]bool{"6.12.54-Unraid\n": true, "6.17": true, "6.18.1": false, "6.6.68": false, "7.0.1": false, "": false} {
		if unnumbered(rel) != want {
			t.Error(rel)
		}
	}
	root := fakeTree(t, "block/block_bio_queue", "fuse/fuse_request_send", "fuse/fuse_request_end")
	cfg := fakeCfg(root, 100)
	cfg.release = "6.12.54-Unraid"
	os.WriteFile(filepath.Join(root, "dynamic_events"), nil, 0o644)
	probe := func(name, id string) {
		dir := filepath.Join(root, "instances", "spinuptracer", "events", "spinuptracer", name)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "format"), []byte("ID: "+id+"\n\tfield:int common_pid;\toffset:4;\tsize:4;\tsigned:1;\n\tfield:u64 req;\toffset:16;\tsize:8;\tsigned:0;\n"), 0o644)
	}
	probe("fuse_queue", "2001")
	s, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if s.FuseTracepoints() { // it must not claim to work with half of them
		t.Error(s.Active())
	}
	s.closePipes()
	probe("fuse_done", "2002")
	if s, err = Open(cfg); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !s.FuseTracepoints() {
		t.Error(s.Active())
	}
	raw := func(id uint16, tid uint32, req uint64) Event {
		p := make([]byte, 24)
		le.PutUint16(p, id)
		le.PutUint32(p[4:], tid)
		le.PutUint64(p[16:], req)
		e, ok := s.l.event(p, 1)
		if !ok {
			t.Fatal(id)
		}
		return e
	}
	var got []Event
	for _, e := range []Event{
		{Kind: KindFuseSend, TID: 1, Op: 15, Conn: 5}, {Kind: KindFuseSend, TID: 2, Op: 16, Conn: 5},
		raw(2001, 2, 0xffff888000000200), raw(2001, 1, 0xffff888000000100), raw(2001, 3, 7), // 3: the send event was lost
		raw(2002, 9, 0xffff888000000100), {Kind: KindBlock, TID: 9}, {Kind: KindFuseEnd, TID: 9, Conn: 5, Req: 42},
		{Kind: KindFuseEnd, TID: 9, Conn: 5, Req: 44}, // its probe was lost
	} {
		if e, ok := s.pair.fix(e); ok {
			got = append(got, Event{Kind: e.Kind, TID: e.TID, Op: e.Op, Conn: e.Conn, Req: e.Req})
		}
	}
	want := []Event{{Kind: KindFuseSend, TID: 2, Op: 16, Conn: 5, Req: 0xffff888000000200}, {Kind: KindFuseSend, TID: 1, Op: 15, Conn: 5, Req: 0xffff888000000100},
		{Kind: KindBlock, TID: 9}, {Kind: KindFuseEnd, TID: 9, Conn: 5, Req: 0xffff888000000100}, {Kind: KindFuseEnd, TID: 9, Conn: 5, Req: 44}}
	if !slices.Equal(got, want) {
		t.Errorf("%+v", got)
	}
}
