package trace

import (
	"bufio"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const rawDir = "testdata/raw"

func fixtureLayout(t testing.TB) *layout {
	t.Helper()
	hp, err := os.ReadFile(filepath.Join(rawDir, "formats", "header_page"))
	if err != nil {
		t.Fatal(err)
	}
	l, err := newLayout(string(hp))
	if err != nil {
		t.Fatal(err)
	}
	for _, tp := range append(tracepoints[:len(tracepoints):len(tracepoints)], tpDef{name: "ftrace/print"}) {
		b, err := os.ReadFile(filepath.Join(rawDir, "formats", filepath.FromSlash(tp.name), "format"))
		if err != nil {
			t.Fatal(err)
		}
		if err := l.add(tp.name, string(b)); err != nil {
			t.Fatal(err)
		}
	}
	return l
}

func rawFile(t testing.TB, cpu int) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(rawDir, "cpu"+string(rune('0'+cpu))+".raw"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func decodeAll(l *layout, raw []byte, dst []Event) ([]Event, uint64) {
	var lost, m uint64
	for off := 0; off+l.pageSize <= len(raw); off += l.pageSize {
		dst, m = l.decodePage(raw[off:off+l.pageSize], dst)
		lost += m
	}
	return dst, lost
}

type goldKey struct {
	kind Kind
	tid  int
	us   int64
}

func TestRawMatchesText(t *testing.T) {
	l := fixtureLayout(t)
	if l.pageSize != 4096 || l.dataOff != 16 {
		t.Fatalf("page %d data %d", l.pageSize, l.dataOff)
	}
	f, err := os.Open(filepath.Join(rawDir, "trace.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	text := map[goldKey][]Event{}
	nText := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		if strings.HasPrefix(sc.Text(), "#") {
			continue
		}
		if e, ok := ParseLine(sc.Text()); ok {
			k := goldKey{e.Kind, e.TID, int64(math.Round(e.T * 1e6))}
			text[k] = append(text[k], e)
			nText++
		}
	}

	var all []Event
	var lost uint64
	for cpu := 0; cpu < 4; cpu++ {
		raw := rawFile(t, cpu)
		if len(raw)%l.pageSize != 0 {
			t.Fatalf("cpu%d.raw is not a whole number of pages", cpu)
		}
		var evs []Event
		var m uint64
		evs, m = decodeAll(l, raw, nil)
		lost += m
		if !sort.SliceIsSorted(evs, func(i, j int) bool { return evs[i].T < evs[j].T }) {
			t.Errorf("cpu%d events not time-ordered", cpu)
		}
		all = append(all, evs...)
	}
	if lost != 0 {
		t.Logf("fixture reports %d lost events", lost)
	}
	if len(all) != nText {
		t.Fatalf("raw decoded %d events, text has %d", len(all), nText)
	}

	// Comm is only carried by block events; compare it there, ignore it elsewhere.
	norm := func(e Event) Event {
		e.T = 0
		if e.Kind != KindBlock {
			e.Comm = ""
		}
		return e
	}
	kinds := map[Kind]int{}
	for _, r := range all {
		kinds[r.Kind]++
		matched := false
		for _, us := range []int64{int64(math.Round(r.T * 1e6)), int64(math.Round(r.T*1e6)) - 1, int64(math.Round(r.T*1e6)) + 1} {
			k := goldKey{r.Kind, r.TID, us}
			for i, c := range text[k] {
				if norm(c) == norm(r) {
					text[k] = append(text[k][:i], text[k][i+1:]...)
					matched = true
					break
				}
			}
			if matched {
				break
			}
		}
		if !matched {
			t.Fatalf("no text event for raw %+v", r)
		}
	}
	for k, rest := range text {
		if len(rest) != 0 {
			t.Errorf("text events without raw match: %v %+v", k, rest)
		}
	}
	t.Logf("matched %d events: %v", len(all), kinds)
}

// ---- synthetic pages: paths the fixtures may not cover (extend, absolute, padding, long records)

func u32(v uint32) []byte { b := make([]byte, 4); binary.LittleEndian.PutUint32(b, v); return b }
func u64(v uint64) []byte { b := make([]byte, 8); binary.LittleEndian.PutUint64(b, v); return b }

func cat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// rec encodes a data event; payloads over 112 bytes use the type_len==0 form.
func rec(delta uint32, payload []byte) []byte {
	for len(payload)%4 != 0 {
		payload = append(payload, 0)
	}
	if len(payload) <= 112 {
		return cat(u32(delta<<5|uint32(len(payload)/4)), payload)
	}
	return cat(u32(delta<<5), u32(uint32(len(payload)+4)), payload)
}

// page builds a full-size page: header (ts, commit) + records.
func page(size int, ts uint64, commitFlags uint64, records ...[]byte) []byte {
	data := cat(records...)
	p := make([]byte, size)
	copy(p, u64(ts))
	copy(p[8:], u64(uint64(len(data))|commitFlags))
	copy(p[16:], data)
	return p
}

func fuseEndPayload(id uint16, tid int32, conn uint32, req uint64) []byte {
	p := make([]byte, 32)
	binary.LittleEndian.PutUint16(p, id)
	binary.LittleEndian.PutUint32(p[4:], uint32(tid))
	binary.LittleEndian.PutUint32(p[8:], conn)
	binary.LittleEndian.PutUint64(p[16:], req)
	return p
}

func printPayload(id uint16, text string) []byte {
	p := make([]byte, 16, 16+len(text)+1)
	binary.LittleEndian.PutUint16(p, id)
	return append(append(p, text...), 0)
}

func TestDecodeSyntheticPaths(t *testing.T) {
	l := fixtureLayout(t)
	endID := uint16(496)
	longText := strings.Repeat("x", 200)
	var printed []string
	l.onPrint = func(b []byte) { printed = append(printed, string(cstr(b))) }

	pg := page(4096, 1000, 0,
		rec(5, fuseEndPayload(endID, 1, 47, 1)),              // t=1005
		cat(u32(0<<5|typeExtend), u32(1)),                    // +1<<27
		rec(3, fuseEndPayload(endID, 2, 47, 2)),              // t=1005+134217728+3
		cat(u32(7<<5|typePadding), u32(12), make([]byte, 8)), // padding: skipped, no time change
		rec(2, printPayload(5, longText)),                    // tl==0 record, not an Event
		cat(u32(500<<5|typeAbs), u32(0)),                     // absolute ts = 500
		rec(4, fuseEndPayload(endID, 3, 47, 3)),              // t=504
		cat(u32(0<<5|typePadding)),                           // end of data
		rec(1, fuseEndPayload(endID, 9, 47, 9)),              // must not be reached
	)
	// commit covers everything we wrote, so the null padding is what stops decoding.
	evs, lost := l.decodePage(pg, nil)
	if lost != 0 || len(evs) != 3 {
		t.Fatalf("lost %d events %+v", lost, evs)
	}
	want := []float64{1005, 1005 + 134217728 + 3, 504}
	for i, e := range evs {
		if math.Abs(e.T*1e9-want[i]) > 1 || e.Kind != KindFuseEnd || e.Req != uint64(i+1) || e.TID != i+1 {
			t.Errorf("event %d: %+v", i, e)
		}
	}
	if len(printed) != 1 || printed[0] != longText {
		t.Errorf("print events: %q", printed)
	}

	// Missed-events flag, with and without the stored count.
	_, lost = l.decodePage(page(4096, 1, missedEvents, rec(1, fuseEndPayload(endID, 1, 1, 1))), nil)
	if lost != 1 {
		t.Errorf("missed flag: lost=%d", lost)
	}
	// As in the kernel: the count follows the data and commit does not cover it.
	stored := page(4096, 1, missedEvents|missedStored, rec(1, fuseEndPayload(endID, 1, 1, 1)))
	copy(stored[16+int(binary.LittleEndian.Uint64(stored[8:])&commitMask):], u64(42))
	evs, lost = l.decodePage(stored, nil)
	if lost != 42 || len(evs) != 1 {
		t.Errorf("stored count: lost=%d events=%d", lost, len(evs))
	}
	// Truncated / garbage input must not panic.
	l.decodePage(pg[:20], nil)
	l.decodePage(make([]byte, 8), nil)
}

func BenchmarkDecodeFixtures(b *testing.B) {
	l := fixtureLayout(b)
	raws := make([][]byte, 4)
	for i := range raws {
		raws[i] = rawFile(b, i)
	}
	var evs []Event
	total := 0
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		total = 0
		for _, r := range raws {
			evs, _ = decodeAll(l, r, evs[:0])
			total += len(evs)
		}
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64(total), "ns/event")
	b.ReportMetric(float64(total), "events/op")
}

func dataLocWord(off, n int) uint32 { return uint32(off) | uint32(n)<<16 }

func TestDecodeNFS(t *testing.T) {
	l := fixtureLayout(t)
	// The kernel writes the port behind the address.
	for addr, want := range map[string]string{"192.0.2.7:845": "192.0.2.7", "[2001:db8::7]:845": "2001:db8::7", "192.0.2.7": "192.0.2.7", "2001:db8::7": "2001:db8::7", "": ""} {
		b := make([]byte, 32, 64)
		binary.LittleEndian.PutUint16(b, 2079) // id from the real format fixture
		binary.LittleEndian.PutUint32(b[4:], 900)
		binary.LittleEndian.PutUint32(b[28:], dataLocWord(32, len(addr)+1))
		b = append(append(b, addr...), 0)
		for len(b)%4 != 0 {
			b = append(b, 0)
		}
		evs, _ := l.decodePage(page(4096, 5000, 0, rec(1, b)), nil)
		if len(evs) != 1 || evs[0].Kind != KindNFS || evs[0].TID != 900 || evs[0].Name != want {
			t.Fatalf("%s: %+v", addr, evs)
		}
	}
}

// In Linux 6.12 (Unraid 7.1, 7.2) the names in this event are arrays of 16 characters.
func TestDecodeForkFixedNames(t *testing.T) {
	l := fixtureLayout(t)
	if err := l.add("sched/sched_process_fork", `name: sched_process_fork
ID: 311
format:
	field:unsigned short common_type;	offset:0;	size:2;	signed:0;
	field:int common_pid;	offset:4;	size:4;	signed:1;

	field:char parent_comm[16];	offset:8;	size:16;	signed:0;
	field:pid_t parent_pid;	offset:24;	size:4;	signed:1;
	field:char child_comm[16];	offset:28;	size:16;	signed:0;
	field:pid_t child_pid;	offset:44;	size:4;	signed:1;
`); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 48)
	binary.LittleEndian.PutUint16(b, 311)
	binary.LittleEndian.PutUint32(b[4:], 700)
	copy(b[8:], "bash")
	binary.LittleEndian.PutUint32(b[24:], 700)
	copy(b[28:], "bash")
	binary.LittleEndian.PutUint32(b[44:], 701)
	evs, _ := l.decodePage(page(4096, 5000, 0, rec(1, b)), nil)
	if len(evs) != 1 || evs[0].PPID != 700 || evs[0].ChildPID != 701 || evs[0].ChildComm != "bash" {
		t.Fatalf("%+v", evs)
	}
}

func TestDecodeForkAndLookup(t *testing.T) {
	l := fixtureLayout(t)
	forkID, lookID := uint16(110), uint16(980) // ids from the real format fixtures

	fork := make([]byte, 24, 64)
	binary.LittleEndian.PutUint16(fork, forkID)
	binary.LittleEndian.PutUint32(fork[4:], 700) // emitting task = parent
	binary.LittleEndian.PutUint32(fork[8:], dataLocWord(24, 3))
	binary.LittleEndian.PutUint32(fork[12:], 700) // parent_pid
	binary.LittleEndian.PutUint32(fork[16:], dataLocWord(27, 5))
	binary.LittleEndian.PutUint32(fork[20:], 701) // child_pid
	fork = append(fork, "sh\x00find\x00"...)

	look := make([]byte, 32, 64)
	binary.LittleEndian.PutUint16(look, lookID)
	binary.LittleEndian.PutUint32(look[4:], 900)
	binary.LittleEndian.PutUint32(look[8:], MkDev(9, 1))
	binary.LittleEndian.PutUint64(look[16:], 0x580000094)
	binary.LittleEndian.PutUint32(look[24:], 8) // namelen
	binary.LittleEndian.PutUint32(look[28:], dataLocWord(32, 9))
	look = append(look, "movie.mkv\x00"...)

	evs, _ := l.decodePage(page(4096, 5000, 0, rec(1, fork), rec(2, look), rec(1, fork[:20])), nil)
	if len(evs) != 2 {
		t.Fatalf("%+v", evs) // the truncated third record must be dropped, not decoded
	}
	f := evs[0]
	if f.Kind != KindFork || f.TID != 700 || f.PPID != 700 || f.ChildPID != 701 || f.ChildComm != "find" {
		t.Errorf("fork: %+v", f)
	}
	e := evs[1]
	if e.Kind != KindXfsLookup || e.TID != 900 || e.Dev != MkDev(9, 1) || e.Ino != 0x580000094 || e.Name != "movie.mkv" {
		t.Errorf("lookup: %+v", e)
	}
}

func TestOpenEnablesForkAndLookup(t *testing.T) {
	root := fakeTree(t, "block/block_bio_queue", "sched/sched_process_fork", "xfs/xfs_lookup")
	s, err := Open(fakeCfg(root, 1))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got := readf(t, root, "events/xfs/xfs_lookup/filter"); got != "dev == 9437185 || dev == 9437186" {
		t.Errorf("lookup filter %q", got)
	}
	if got := readf(t, root, "events/sched/sched_process_fork/filter"); got != "0" {
		t.Errorf("fork filter %q", got)
	}
	if got := strings.Join(s.Active(), ","); got != "block/block_bio_queue,xfs/xfs_lookup,sched/sched_process_fork" && got != "block/block_bio_queue,sched/sched_process_fork,xfs/xfs_lookup" {
		t.Errorf("active %s", got)
	}
}
