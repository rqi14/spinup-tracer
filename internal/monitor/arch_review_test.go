package monitor

import (
	"bytes"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"spinuptracer/internal/attrib"
)

// An unreadable history is reported once, not on every tick from an hour later on.
func TestNoSaveAttemptsAfterFailedLoad(t *testing.T) {
	e := newEnv(t, "")
	var out bytes.Buffer
	log.SetOutput(&out)
	defer log.SetOutput(os.Stderr)
	m := New(Options{DataDir: "/x", Store: &badStore{load: errors.New("busy")}, DisksIni: e.ini, Mdstat: e.mdst, SysClassBlock: e.sysfs, Defer: -1, Clock: e.c.now})
	must(t, m.Discover())
	m.Note("x", 1)
	e.c.t += saveEvery + 10
	for i := 0; i < 5; i++ {
		e.c.t += 2
		m.Tick()
	}
	if n := strings.Count(out.String(), "could not be read"); n != 1 {
		t.Errorf("logged %d times", n)
	}
}

// Two scripts run by the same interpreter from the same parent are two causes.
func TestCausesKeepScriptsApart(t *testing.T) {
	for _, order := range [][]string{{"backup", "index"}, {"index", "backup"}} {
		e := newEnv(t, "")
		for i, s := range order {
			e.asleepAll()
			e.c.t += 5000
			e.m.OnAccess(attrib.Access{T: e.c.t, Dev: dev(9, 1), Disk: true, Via: "direct", Path: "/mnt/disk1/f",
				Proc: attrib.Proc{PID: 10 + i, Comm: "python3", Cmd: "python3 /opt/" + s + ".py", Parents: []string{"crond"}}})
			e.c.t += 2
			e.m.Observe(map[string]Counters{"disk1": {int64(e.c.t), 50}}, st("awake", "asleep", "asleep"))
			e.c.t += 3000
		}
		r := e.m.Causes(7, "", 20, false)
		if len(r.Culprits) != 2 || r.Culprits[0].Count != 1 || r.Culprits[1].Count != 1 {
			t.Errorf("%v: %+v", order, r.Culprits)
		}
	}
}

// A use that goes on, and a disk that is busy without a known program, are news to save as well.
func TestContinuingUseIsSaved(t *testing.T) {
	dir := t.TempDir()
	e := newEnv(t, dir)
	must(t, e.m.Sample())
	a := attrib.Access{Dev: dev(9, 1), Disk: true, Via: "direct", Path: "/mnt/disk1/f", Proc: attrib.Proc{PID: 10, Comm: "sh", Container: "poller"}}
	use := func() { a.T = e.c.t; e.m.OnAccess(a) }
	use()
	must(t, e.m.Save())
	e.c.t += 1200
	use()
	if !e.m.dirty {
		t.Error("the longer use is not saved")
	}
	c := Counters{100, 50}
	e.m.Observe(map[string]Counters{"disk1": c}, nil)
	must(t, e.m.Save())
	e.c.t += 2
	e.m.Observe(map[string]Counters{"disk1": c}, nil)
	if e.m.dirty {
		t.Error("nothing happened")
	}
	c.Reads++
	e.c.t += 2
	e.m.Observe(map[string]Counters{"disk1": c}, nil)
	if !e.m.dirty {
		t.Error("activity is not saved")
	}
}

// Saving to a pool uses that pool. That alone must not be a reason to save again, or it would never sleep.
func TestSavingIsNoReasonToSave(t *testing.T) {
	m := New(Options{DataDir: "/mnt/tank/appdata/spinuptracer", Store: &badStore{}, Clock: func() float64 { return 1 }})
	d := &disk{name: "tank", state: "awake", delay: 7200}
	m.disks["tank"] = d
	m.useAt(d, systemKey, 1000)
	m.dirty = false
	if m.useAt(d, systemKey, 4600); m.dirty {
		t.Error("would save every hour for ever")
	}
}

// The last program on a disk card is from this awake period, and really the last.
func TestLastProgramIsTheLast(t *testing.T) {
	e := newEnv(t, "")
	last := func() string {
		if l := e.m.stateJSON()["disks"].(map[string]diskState)["disk1"].Last; l != nil {
			return l.Who
		}
		return ""
	}
	acc := func(at float64, ctr string) {
		e.m.OnAccess(attrib.Access{T: at, Dev: dev(9, 1), Disk: true, Via: "direct", Path: "/mnt/disk1/" + ctr, Proc: attrib.Proc{PID: len(ctr), Comm: "x", Container: ctr}})
	}
	e.m.Observe(allCtr, st("awake", "asleep", "asleep"))
	t0 := e.c.t
	acc(t0+10, "newer")
	acc(t0+5, "old")
	if !strings.Contains(last(), "newer") {
		t.Errorf("an older use took its place: %q", last())
	}
	e.c.t = t0 + 4000
	e.m.Observe(allCtr, st("asleep", "asleep", "asleep"))
	acc(t0+3000, "late")
	e.c.t = t0 + 8000
	e.m.Observe(allCtr, st("awake", "asleep", "asleep"))
	if last() != "" {
		t.Errorf("from before the sleep: %q", last())
	}
	acc(e.c.t, "now")
	if !strings.Contains(last(), "now") {
		t.Errorf("%q", last())
	}
}

// A changed spin-down delay counts from then on, whether or not somebody has the page open.
func TestDelayIsReadWithoutThePage(t *testing.T) {
	e := newEnv(t, "")
	v := filepath.Join(e.dir, "var.ini")
	e.m.o.VarIni = v
	must(t, os.WriteFile(v, []byte("spindownDelay=\"60\"\n"), 0o644))
	e.c.t += 61
	e.m.Tick()
	was := e.m.disks["disk1"].delay
	must(t, os.WriteFile(v, []byte("spindownDelay=\"15\"\n"), 0o644))
	e.c.t += 61
	e.m.Tick()
	if now := e.m.disks["disk1"].delay; now != 900 {
		t.Errorf("delay %d, before %d", now, was)
	}
}

// A copy that fails leaves the history that is there, and the newer one stays in use.
func TestMoveDataDirFails(t *testing.T) {
	root := t.TempDir()
	old, dir := filepath.Join(root, "cache", "appdata", "st"), filepath.Join(root, "ssd", "appdata", "st")
	must(t, os.MkdirAll(old, 0o755))
	must(t, os.MkdirAll(filepath.Join(dir, "state.json.tmp", "x"), 0o755)) // in the way of the copy
	must(t, os.WriteFile(filepath.Join(dir, "state.json"), []byte("older"), 0o600))
	must(t, os.Chtimes(filepath.Join(dir, "state.json"), time.Unix(1000, 0), time.Unix(1000, 0)))
	must(t, os.WriteFile(filepath.Join(old, "state.json"), []byte("newer"), 0o600))
	if use := MoveDataDir(old, dir); use != old {
		t.Errorf("uses %s", use)
	}
	for p, want := range map[string]string{filepath.Join(old, "state.json"): "newer", filepath.Join(dir, "state.json"): "older"} {
		if b, _ := os.ReadFile(p); string(b) != want {
			t.Errorf("%s: %q", p, b)
		}
	}
}
