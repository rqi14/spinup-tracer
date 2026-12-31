package monitor

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"spinuptracer/internal/attrib"
	"spinuptracer/internal/trace"
)

type fakeResolver map[int]attrib.Proc

func (f fakeResolver) Lookup(tid int, _ string) attrib.Proc { return f[tid] }
func (fakeResolver) NoteArgs(int, string)                   {}
func (fakeResolver) NoteExec(int, string)                   {}
func (fakeResolver) NoteFork(int, int, string)              {}

func TestPoolIO(t *testing.T) {
	proc, sys := t.TempDir(), t.TempDir()
	write := func(p, s string) {
		must(t, os.MkdirAll(filepath.Dir(p), 0o755))
		must(t, os.WriteFile(p, []byte(s), 0o644))
	}
	io := func(pid int, r, w int64) {
		write(filepath.Join(proc, fmt.Sprint(pid), "io"),
			fmt.Sprintf("rchar: 1\nwchar: 2\nsyscr: 3\nsyscw: 4\nread_bytes: %d\nwrite_bytes: %d\ncancelled_write_bytes: 9\n", r, w))
	}
	stat := func(r, w int64) {
		write(filepath.Join(sys, "nvme0n1", "stat"), fmt.Sprintf("1 0 %d 0 1 0 %d 0 0 0 0\n", r/512, w/512))
	}
	ini := filepath.Join(t.TempDir(), "disks.ini")
	write(ini, iniFixture)
	c := &clk{t: 1000}
	m := New(Options{DisksIni: ini, Mdstat: filepath.Join(proc, "none"), SysClassBlock: sys, Proc: proc, Clock: c.now, Resolver: fakeResolver{
		10: {Comm: "db", Container: "app"}, 11: {Comm: "worker", Container: "app", Cmd: "worker --big"},
		20: {Comm: "shfs"}, 30: {Comm: "kworker", Kernel: true}, 40: {Comm: "rsync"}, 50: {Comm: "smbd"}, 60: {Comm: "rclone"}, 70: {Comm: "backup.sh"}, 71: {Comm: "b3sum"},
	}})
	must(t, m.Discover())
	m.SetTraceStatus(true, 0, true)

	m.OnShare(20, 50, true, false, 1<<40) // nobody is looking: not counted
	io(10, 5000, 0)
	io(20, 0, 0)
	io(30, 0, 0)
	io(40, 1000, 1000)
	io(50, 0, 0)
	io(70, 0, 0)
	io(71, 1<<40, 0)
	write(filepath.Join(proc, "71", "status"), "Name:\tb3sum\nTgid:\t71\nPPid:\t70\n")
	stat(0, 0)
	c.t += 2
	m.Tick()
	if m.pool.prevT != 0 {
		t.Fatal("sampled although nobody asked")
	}

	if r := m.PoolIO(); r.Ready || len(r.Devices) != 1 || r.Devices[0].Name != "cache" {
		t.Fatalf("first answer %+v", r)
	}
	c.t += 2
	m.Tick() // baseline

	io(10, 5000+20000, 0)
	io(11, 0, 80000)               // started since the baseline
	io(20, 0, 400000)              // shfs: replaced by its clients
	io(30, 0, 900000)              // kernel thread
	io(40, 1000+60000, 1000+50000) // 40000 read and all writes were on the array, the reads from thread 41
	write(filepath.Join(proc, "41", "status"), "Name:\trsync\nTgid:\t40\nPid:\t41\n")
	// The child of 70 exits: the kernel adds its lifetime total to the parent. Only 6000 bytes are new.
	must(t, os.RemoveAll(filepath.Join(proc, "71")))
	io(70, 1<<40+6000, 0)
	stat(1<<20, 2<<20)
	m.OnShare(20, 50, true, false, 400000)
	m.OnShare(20, 50, true, true, 700000)  // to an array disk
	m.OnShare(20, 50, false, true, 1<<40)  // from an array disk
	m.OnShare(60, 50, false, false, 1<<40) // another FUSE server
	io(50, 0, 1100000)                     // the kernel counts both writes for the client
	m.OnAccess(attrib.Access{T: c.t, Dev: trace.MkDev(9, 1), Disk: true, Bytes: 40000, Proc: attrib.Proc{PID: 41}, Via: "direct"})
	m.OnAccess(attrib.Access{T: c.t, Dev: trace.MkDev(9, 1), Write: true, Bytes: 50000, Proc: attrib.Proc{PID: 40}, Via: "direct"})
	c.t += 2
	m.Tick()

	r := m.PoolIO()
	want := []PoolProcRate{
		{"Network access", "", 0, 200000},
		{"Container app", "worker --big", 10000, 40000},
		{"Program rsync", "", 10000, 0},
		{"Program backup.sh", "", 3000, 0},
	}
	if !r.Ready || !r.Traced || fmt.Sprint(r.Procs) != fmt.Sprint(want) {
		t.Errorf("got  %+v\nwant %+v", r, want)
	}
	if d := r.Devices[0]; d.Read != 1<<19 || d.Write != 1<<20 {
		t.Errorf("device %+v", d)
	}

	c.t += 20 // nobody asked for longer than poolWatch
	m.Tick()
	if m.pool.until != 0 || m.pool.prevProc != nil {
		t.Error("still measuring after the page was closed")
	}
}
