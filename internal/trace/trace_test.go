package trace

import (
	"bufio"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestParseLine(t *testing.T) {
	tests := []struct {
		name string
		line string
		want Event
		ok   bool
	}{
		{"block read", `            shfs-76614   [001] ..... 769244.478979: block_bio_queue: 9,1 RA 24523393752 + 512 [shfs]`,
			Event{T: 769244.478979, Kind: KindBlock, TID: 76614, Comm: "shfs", Dev: MkDev(9, 1), Bytes: 512 * 512}, true},
		{"block write", `  kworker/u8:3-1234  [002] ..... 10.5: block_bio_queue: 9,2 WS 100 + 8 [kworker/u8:3]`,
			Event{T: 10.5, Kind: KindBlock, TID: 1234, Comm: "kworker/u8:3", Dev: MkDev(9, 2), Write: true, Bytes: 8 * 512}, true},
		{"xfs read buffered", `            shfs-76614   [002] ..... 769248.746136: xfs_file_buffered_read: dev 9:1 ino 0x580000094 disize 0x258c9cc7e pos 0x239766000 bytecount 0x9000`,
			Event{T: 769248.746136, Kind: KindXfsRead, TID: 76614, Comm: "shfs", Dev: MkDev(9, 1), Ino: 0x580000094, Bytes: 0x9000}, true},
		{"xfs read direct old count hex", `  rsync-5   [000] ..... 1.0: xfs_file_direct_read: dev 9:2 ino 0x10 size 0x20 offset 0x0 count 0x1000`,
			Event{T: 1, Kind: KindXfsRead, TID: 5, Comm: "rsync", Dev: MkDev(9, 2), Ino: 0x10, Bytes: 0x1000}, true},
		{"xfs read old count decimal", `  rsync-5   [000] ..... 1.0: xfs_file_buffered_read: dev 9:2 ino 0x10 size 0x20 offset 0x0 count 4096`,
			Event{T: 1, Kind: KindXfsRead, TID: 5, Comm: "rsync", Dev: MkDev(9, 2), Ino: 0x10, Bytes: 4096}, true},
		{"xfs write", `  cp-9   [000] ..... 2.0: xfs_file_direct_write: dev 9:1 ino 0xff disize 0x0 pos 0x0 bytecount 0x200`,
			Event{T: 2, Kind: KindXfsWrite, TID: 9, Comm: "cp", Dev: MkDev(9, 1), Ino: 0xff, Bytes: 0x200}, true},
		{"xfs trans commit", `  cp-9   [000] ..... 3.0: xfs_trans_commit: dev 9:1 tid 0x1234 flags 0x0 caller xfs_vn_update_time+0x5c`,
			Event{T: 3, Kind: KindXfsMeta, TID: 9, Comm: "cp", Dev: MkDev(9, 1)}, true},
		{"fuse send", `           <...>-876770  [003] ...1. 769248.745798: fuse_request_send: connection 47 req 17846679712 opcode 3 (FUSE_GETATTR) len 56 `,
			Event{T: 769248.745798, Kind: KindFuseSend, TID: 876770, Comm: "<...>", Conn: 47, Req: 17846679712, Op: 3, Bytes: 56}, true},
		{"fuse end", `            shfs-76611   [002] ..... 769248.745998: fuse_request_end: connection 47 req 17846679712 len 120 error 0`,
			Event{T: 769248.745998, Kind: KindFuseEnd, TID: 76611, Comm: "shfs", Conn: 47, Req: 17846679712, Bytes: 120}, true},
		{"exec", `           <...>-882069  [001] ..... 769248.768609: sched_process_exec: filename=/usr/bin/curl pid=882069 old_pid=882069`,
			Event{T: 769248.768609, Kind: KindExec, TID: 882069, Comm: "<...>", Exe: "/usr/bin/curl", ExecPID: 882069}, true},
		{"exec path with space", `  bash-7  [001] ..... 5.0: sched_process_exec: filename=/tmp/my tool pid=8 old_pid=7`,
			Event{T: 5, Kind: KindExec, TID: 7, Comm: "bash", Exe: "/tmp/my tool", ExecPID: 8}, true},
		{"comm with colon comma dash", `  dmx0:mov,mp4,m4-881234  [001] ..... 7.25: fuse_request_send: connection 47 req 9 opcode 15 (FUSE_READ) len 80`,
			Event{T: 7.25, Kind: KindFuseSend, TID: 881234, Comm: "dmx0:mov,mp4,m4", Conn: 47, Req: 9, Op: 15, Bytes: 80}, true},
		{"comm with space", `  .NET TP Worker-123  [001] ..... 8.5: fuse_request_send: connection 47 req 10 opcode 1 (FUSE_LOOKUP) len 90`,
			Event{T: 8.5, Kind: KindFuseSend, TID: 123, Comm: ".NET TP Worker", Conn: 47, Req: 10, Op: 1, Bytes: 90}, true},
		{"comm with brackets text", `  weird [x]-33  [001] ..... 9.5: fuse_request_end: connection 1 req 2 len 3 error 0`,
			Event{T: 9.5, Kind: KindFuseEnd, TID: 33, Comm: "weird [x]", Conn: 1, Req: 2, Bytes: 3}, true},
		{"ignored xfs_buf_read", `  shfs-1  [000] ..... 1.0: xfs_buf_read: dev 9:1 daddr 0x1 bbcount 0x8`, Event{}, false},
		{"marker", `  echo-1  [000] ..... 1.0: tracing_mark_write: hello`, Event{}, false},
		{"garbage", `hello`, Event{}, false},
		{"empty", ``, Event{}, false},
		{"no tid", `  shfs  [000] ..... 1.0: fuse_request_end: connection 1 req 2 len 3 error 0`, Event{}, false},
	}
	for _, tc := range tests {
		got, ok := ParseLine(tc.line)
		if ok != tc.ok || got != tc.want {
			t.Errorf("%s:\n got  %+v %v\n want %+v %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

func TestParseLineBounds(t *testing.T) {
	const prefix = "task-1 [001] ..... 1.0: "
	tooBig := strconv.FormatUint(uint64(math.MaxInt)+1, 10)
	for _, args := range []string{
		"block_bio_queue: 9,1 R 0 + 18014398509481984",
		"block_bio_queue: 9,1 R 0 + -1",
		"xfs_file_buffered_read: bytecount 0x8000000000000000",
		"xfs_file_direct_write: count 9223372036854775808",
		"fuse_request_end: connection 4294967296 req 1",
		"fuse_request_end: connection 1 req 1 len 9223372036854775808",
		"fuse_request_send: connection 1 req 1 opcode " + tooBig,
		"sched_process_exec: filename=/bin/sh pid=" + tooBig,
	} {
		if _, ok := ParseLine(prefix + args); ok {
			t.Errorf("accepted %s", args)
		}
	}
	e, ok := ParseLine(prefix + "fuse_request_send: connection 4294967295 req 0xffffffffffffffff len 0x7fffffffffffffff opcode " + strconv.Itoa(math.MaxInt))
	if !ok || e.Conn != math.MaxUint32 || e.Req != math.MaxUint64 || e.Bytes != math.MaxInt64 || e.Op != math.MaxInt {
		t.Errorf("valid limits: %+v, ok=%v", e, ok)
	}
}

func countFile(t *testing.T, name string) (kinds map[Kind]int, ignored int) {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	kinds = map[Kind]int{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		e, ok := ParseLine(sc.Text())
		switch {
		case ok:
			kinds[e.Kind]++
		case strings.Contains(sc.Text(), " xfs_buf_read:"):
			ignored++
		default:
			t.Errorf("%s: unexpected unparsed line %q", name, sc.Text())
		}
	}
	return kinds, ignored
}

func TestTestdata(t *testing.T) {
	for _, tc := range []struct {
		file                             string
		block, xfs, send, end, exec, buf int
	}{
		{"playback.trace", 153, 357, 911, 1073, 6, 0},
		{"direct_find.trace", 150, 368, 791, 791, 58, 342},
	} {
		k, ign := countFile(t, tc.file)
		got := [6]int{k[KindBlock], k[KindXfsRead], k[KindFuseSend], k[KindFuseEnd], k[KindExec], ign}
		want := [6]int{tc.block, tc.xfs, tc.send, tc.end, tc.exec, tc.buf}
		if got != want {
			t.Errorf("%s: block/xfsRead/send/end/exec/ignored = %v, want %v", tc.file, got, want)
		}
		if k[KindXfsWrite]+k[KindXfsMeta] != 0 {
			t.Errorf("%s: unexpected xfs write/meta events", tc.file)
		}
	}
}

func BenchmarkParseLine(b *testing.B) {
	lines := []string{
		`           <...>-876770  [003] ...1. 769248.745798: fuse_request_send: connection 47 req 17846679712 opcode 3 (FUSE_GETATTR) len 56 `,
		`            shfs-76611   [002] ..... 769248.745998: fuse_request_end: connection 47 req 17846679712 len 120 error 0`,
		`            shfs-76614   [002] ..... 769248.746136: xfs_file_buffered_read: dev 9:1 ino 0x580000094 disize 0x258c9cc7e pos 0x239766000 bytecount 0x9000`,
		`            shfs-76614   [001] ..... 769244.478979: block_bio_queue: 9,1 RA 24523393752 + 512 [shfs]`,
		`            shfs-76614   [001] ..... 769244.478979: xfs_buf_read: dev 9:1 daddr 0x1 bbcount 0x8 hold 1 pincount 0 lock 0 flags READ|TRYLOCK caller xfs_buf_get_map`,
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		ParseLine(lines[i%len(lines)])
	}
}
