package monitor

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"spinuptracer/internal/attrib"
)

func TestHoldTimes(t *testing.T) {
	near := func(what string, got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 0.01 {
			t.Errorf("%s = %v, want %v", what, got, want)
		}
	}
	awake := []cut{{0, 1000}, {2000, 2500}}
	h := holdTimes(map[string][]span{
		"a": {{0, 500}},                   // to 600
		"b": {{300, 300}, {950, 950}},     // 300-400, 950-1000 (asleep then)
		"c": {{1990, 2400}, {2380, 2390}}, // 2000-2500, the second span is inside the first
		"d": {{1200, 1300}},               // the disk was asleep
	}, 100, awake)
	near("a", h["a"].total, 600)
	near("a alone", h["a"].alone, 500)
	near("b", h["b"].total, 150)
	near("b alone", h["b"].alone, 50)
	near("c", h["c"].total, 500)
	near("c alone", h["c"].alone, 500)
	if h["d"] != nil {
		t.Errorf("d = %+v", h["d"])
	}
}

func TestParseDelay(t *testing.T) {
	for s, want := range map[string]int64{"0": 0, "15": 900, "45": 2700, "1": 3600, "9": 9 * 3600} {
		if got, ok := parseDelay(s); !ok || got != want {
			t.Errorf("%q = %d %v", s, got, ok)
		}
	}
	for _, s := range []string{"-1", "", "x"} {
		if _, ok := parseDelay(s); ok {
			t.Errorf("%q must mean the default", s)
		}
	}
}

// A container that woke the disk once and another that only looks in every 20 minutes: the second one is why the disk
// does not sleep, although no wake-up names it.
func TestCausesNameWhoKeepsADiskAwake(t *testing.T) {
	dir := t.TempDir()
	e := newEnv(t, dir)
	e.asleepAll()
	t0 := e.c.t
	acc := func(at float64, ctr, comm string, pid int, write, disk bool) {
		via := "direct"
		if comm == "kworker/u8:1" {
			via = "kernel"
		}
		e.m.OnAccess(attrib.Access{T: at, Dev: dev(9, 1), Disk: disk, Write: write, Via: via, Path: "/mnt/disk1/f",
			Proc: attrib.Proc{PID: pid, Comm: comm, Container: ctr, Kernel: via == "kernel"}})
	}
	acc(t0+1, "media", ".NET TP Worker", 10, false, true)
	e.c.t = t0 + 5
	e.m.Observe(map[string]Counters{"disk1": {108, 50}, "parity": {10, 10}, "disk2": {5, 5}}, st("awake", "asleep", "asleep"))
	for i := 1; i <= 9; i++ {
		acc(t0+float64(i)*1200, "poller", "sh", 100+i, false, true)
	}
	// media writes: the kernel thread that writes it out later stands for it, on the parity disk as well
	acc(t0+10810, "media", "ffmpeg", 11, true, false)
	e.c.t = t0 + 10820
	e.m.Observe(nil, st("awake", "awake", "asleep"))
	acc(t0+10840, "", "kworker/u8:1", 3, true, true)
	e.c.t = t0 + 10900

	check := func(m *Monitor) {
		t.Helper()
		r := m.Causes(7, "", 20, false)
		if len(r.Culprits) < 2 || r.Culprits[0].Name != "poller" || r.Culprits[0].Count != 0 {
			t.Fatalf("poller must be first: %+v", r.Culprits)
		}
		p, md := r.Culprits[0], r.Culprits[1]
		// disk1: awake from about t0 to t0+10900; poller from 1200 on, alone except while media holds it (to 1801, from 10810)
		if math.Abs(p.AwakeH-(10900-1200)/3600.0) > 0.01 || math.Abs(p.AloneH-(10810-1801)/3600.0) > 0.01 {
			t.Errorf("poller awake %v alone %v", p.AwakeH, p.AloneH)
		}
		if md.Name != "media" || md.Type != "container" || md.AwakePerDisk["parity"] == 0 || md.Count == 0 {
			t.Errorf("media = %+v", md)
		}
		for _, c := range r.Culprits {
			if c.Type == "system" {
				t.Errorf("the kernel thread wrote for media: %+v", c)
			}
		}
	}
	check(e.m)

	var s struct {
		Disks map[string]diskState `json:"disks"`
	}
	_, _, b := e.m.Serve("GET", "/api/state", nil)
	must(t, json.Unmarshal(b, &s))
	if l := s.Disks["disk1"].Last; l == nil || l.Who != "media (container)" || !l.Write || l.File != "/mnt/disk1/f" {
		t.Errorf("last = %+v", l)
	}

	must(t, e.m.Save()) // the history survives a restart
	m2 := New(Options{DataDir: dir, DisksIni: e.m.o.DisksIni, Mdstat: e.m.o.Mdstat, SysClassBlock: e.m.o.SysClassBlock, Clock: e.m.o.Clock})
	must(t, m2.Discover())
	m2.loc = e.m.loc
	m2.Observe(nil, st("awake", "awake", "asleep"))
	check(m2)
}

func TestKernelWorkerIsTheSystem(t *testing.T) {
	if typ, _ := (cause{kind: "direct", name: "kworker/u16:8", origin: "(host)"}).group(); typ != "system" {
		t.Error(typ)
	}
}

func TestSpinDownDelayFromSettings(t *testing.T) {
	e := newEnv(t, "")
	p := filepath.Join(t.TempDir(), "var.ini")
	must(t, os.WriteFile(p, []byte("a=\"1\"\nspindownDelay=\"45\"\n"), 0o600))
	e.m.o.VarIni, e.m.uses.delays = p, 0
	e.m.readDelaysLocked(e.c.t)
	if d := e.m.disks["disk1"]; d.delay != 2700 || !d.delayKnown {
		t.Errorf("delay = %d %v", d.delay, d.delayKnown)
	}
}

func BenchmarkUseAccess(b *testing.B) {
	m := New(Options{})
	d := &disk{name: "disk1", typ: "Data", devs: []uint32{1}}
	m.disks, m.order = map[string]*disk{"disk1": d}, []string{"disk1"}
	m.rebuildUsersLocked()
	a := [2]attrib.Access{{Dev: 1, Disk: true, Via: "direct", Proc: attrib.Proc{PID: 1, Comm: "cp", Container: "x"}},
		{Dev: 1, Disk: true, Via: "fuse", Path: "/mnt/disk1/a", Proc: attrib.Proc{PID: 2, Comm: "python3", Container: "yy"}}}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		x := &a[i&1]
		x.T = float64(i) / 1e4
		m.useAccess(x)
	}
}
