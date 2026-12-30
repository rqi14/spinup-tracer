package monitor

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"spinuptracer/internal/attrib"
)

func TestReviewMigration(t *testing.T) {
	root := t.TempDir()
	other, old, dst := filepath.Join(root, "other"), filepath.Join(root, "old"), filepath.Join(root, "new")
	must(t, os.Mkdir(other, 0700))
	src := filepath.Join(other, "state.json")
	must(t, os.WriteFile(src, []byte("{}"), 0600))
	if runtime.GOOS == "windows" {
		must(t, exec.Command("node", "-e", "require('fs').symlinkSync(process.argv[1],process.argv[2],'junction')", other, old).Run())
	} else {
		must(t, os.Symlink(other, old))
	}
	MoveDataDir(old, dst)
	if _, err := os.Stat(src); os.IsNotExist(err) {
		t.Error("moved state out of unrelated directory")
	}
}

func TestReviewLateReader(t *testing.T) {
	e := newEnv(t, "")
	e.m.o.Defer = 20 * time.Second
	e.asleepAll()
	e.c.t += 2
	e.m.Observe(allCtr, st("awake", "asleep", "asleep"))
	e.c.t += 3
	e.m.OnAccess(attrib.Access{T: e.c.t, Dev: dev(9, 1), Disk: true, Via: "direct", Proc: attrib.Proc{PID: 7, Comm: "reader"}})
	e.c.t += 18
	e.m.housekeep()
	w := e.m.wakes[0]
	if w.T > w.Observed {
		t.Errorf("attributed %.0fs after known awake: %s", w.T-w.Observed, w.decoded().Summary)
	}
}

func TestReviewGap(t *testing.T) {
	e := newEnv(t, "")
	e.m.Tick()
	e.c.t += 3600
	e.m.Tick()
	seen := e.m.Widget(1).Timeline.Disks["disk2"].Seen
	if seen != e.m.disks["disk2"].seenSecs {
		t.Errorf("widget observed %.0fs, metrics %.0fs", seen, e.m.disks["disk2"].seenSecs)
	}
}

func TestReviewParity(t *testing.T) {
	e := newEnv(t, "")
	e.asleepAll()
	now := e.c.t
	for i, name := range []string{"other", "other", "writer"} {
		e.m.OnAccess(attrib.Access{T: now - 10 + float64(i), Dev: dev(9, uint32(1+i/2)), Write: true, Via: "direct", Bytes: 4096, Proc: attrib.Proc{PID: 10 + i, Comm: name}})
	}
	e.m.OnAccess(attrib.Access{T: now - 1, Dev: dev(9, 2), Write: true, Disk: true, Via: "kernel", Bytes: 4096, Proc: attrib.Proc{PID: 99, Comm: "kworker", Kernel: true}})
	e.m.Observe(allCtr, st("asleep", "awake", "awake"))
	for _, w := range e.m.wakes {
		if got := causeOf(w).name; got != "writer" {
			t.Errorf("%s credited %s for disk2 write", w.Disk, got)
		}
	}
}

func TestReviewPool(t *testing.T) {
	e := newEnv(t, "")
	store := &badStore{}
	e.m.o.Store = store
	e.m.o.DataDir = "/mnt//tank/appdata/spinuptracer"
	e.m.Tick()
	e.c.t += saveEvery + 2
	e.m.Tick()
	if e.m.disks["tank"].state == "asleep" && store.saved != 0 {
		t.Error("hourly save issued while tank slept")
	}
}

func TestReviewRestart(t *testing.T) {
	dir := t.TempDir()
	e := newEnv(t, dir)
	e.m.Observe(nil, st("asleep", "", ""))
	e.c.t += 60
	e.m.Observe(nil, st("awake", "", ""))
	must(t, e.m.Save())
	e = newEnv(t, dir)
	e.c.t += 300
	e.m.Observe(nil, st("asleep", "", ""))
	must(t, e.m.Save())
	e = newEnv(t, dir)
	e.c.t += 600
	e.m.Observe(nil, st("awake", "", ""))
	if d := e.m.disks["disk1"]; d.since < e.m.lastSeen {
		t.Errorf("awake since %.0f despite known asleep at %.0f", d.since, e.m.lastSeen)
	}
}

// One disk is backed up while another is woken: what woke it must survive a full ring.
func TestReviewBusyRing(t *testing.T) {
	e := newEnv(t, "")
	e.m.o.Defer = 20 * time.Second
	e.asleepAll()
	e.m.Observe(allCtr, st("asleep", "awake", "awake"))
	flood := func(n int) {
		for i := range n {
			e.m.OnAccess(attrib.Access{T: e.c.t, Dev: dev(9, 2), Ino: uint64(i + 1), Disk: true, Via: "direct", Proc: attrib.Proc{PID: 9, Comm: "backup"}})
		}
	}
	flood(1000)
	e.c.t += 5
	e.m.OnAccess(attrib.Access{T: e.c.t, Dev: dev(9, 1), Disk: true, Via: "direct", Proc: attrib.Proc{PID: 7, Comm: "finder"}})
	flood(120000)
	e.c.t += 10
	e.m.Observe(allCtr, st("awake", "awake", "awake"))
	flood(120000)
	e.c.t += 21
	e.m.housekeep()
	if w := e.m.wakes[len(e.m.wakes)-1]; causeOf(w).name != "finder" {
		t.Errorf("%s: %s", w.Disk, w.decoded().Summary)
	}
	if len(e.m.acc) > maxAccesses {
		t.Errorf("%d accesses kept", len(e.m.acc))
	}
}

func TestDropOldest(t *testing.T) {
	got := dropOldest([]Transition{{T: 1, Disk: "quiet"}, {T: 2, Disk: "busy"}, {T: 3, Disk: "busy"}, {T: 4, Disk: "busy"}}, 3)
	if len(got) != 2 || got[0].Disk != "quiet" || got[1].T != 4 {
		t.Errorf("%v", got)
	}
}

// A restart of a few seconds is bridged, in the daily numbers as on the timeline.
func TestStatsRestartAsTimeline(t *testing.T) {
	trs := []Transition{{T: 1000, Disk: "d", To: "asleep"}, {T: 1510, Disk: "d", To: "asleep", Base: true, GapFrom: 1500}}
	if s := ComputeStats(trs, 2000, 1, time.UTC)["d"]["1970-01-01"]; s.AsleepMin*60 < 999 {
		t.Errorf("%+v", s)
	}
}
