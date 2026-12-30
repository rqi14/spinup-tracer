package monitor

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"spinuptracer/internal/attrib"
)

const iniFixture = `["parity"]
idx="0"
name="parity"
device="sdb"
rotational="1"
spundown="1"
type="Parity"
["disk1"]
idx="1"
name="disk1"
device="sdd"
rotational="1"
spundown="0"
type="Data"
deviceSb="md1p1"
fsType="xfs"
["disk2"]
idx="2"
name="disk2"
device="sde"
rotational="1"
spundown="1"
type="Data"
deviceSb="md2p1"
["disk3"]
idx="3"
name="disk3"
device=""
rotational=""
spundown="0"
type="Data"
["cache"]
name="cache"
device="nvme0n1"
rotational="0"
spundown="0"
type="Cache"
fsStatus="Mounted"
fsType="btrfs"
["tank"]
name="tank"
device="sdx"
rotational="1"
spundown="1"
type="Cache"
["flash"]
name="flash"
device="sda"
rotational="1"
type="Flash"
`

type clk struct{ t float64 }

func (c *clk) now() float64 { return c.t }

type env struct {
	m     *Monitor
	c     *clk
	dir   string
	ini   string
	mdst  string
	sysfs string
}

func newEnv(t *testing.T, data string) *env {
	t.Helper()
	dir := t.TempDir()
	e := &env{c: &clk{1_000_000}, dir: dir, ini: filepath.Join(dir, "disks.ini"), mdst: filepath.Join(dir, "mdstat"), sysfs: filepath.Join(dir, "block")}
	must(t, os.WriteFile(e.ini, []byte(iniFixture), 0o644))
	must(t, os.WriteFile(e.mdst, []byte("sbName=x\nrdevReads.0=10\nrdevWrites.0=11\nrdevReads.1=20\nrdevWrites.1=21\nrdevReads.2=30\nrdevWrites.2=31\n"), 0o644))
	for name, dev := range map[string]string{"md1p1": "9:1", "md2p1": "9:2", "sdx": "8:112", "sdx1": "8:113", "sdxa": "8:200", "sdx2": "8:114"} {
		must(t, os.MkdirAll(filepath.Join(e.sysfs, name), 0o755))
		must(t, os.WriteFile(filepath.Join(e.sysfs, name, "dev"), []byte(dev+"\n"), 0o644))
	}
	e.m = New(Options{DataDir: data, DisksIni: e.ini, Mdstat: e.mdst, SysClassBlock: e.sysfs, Defer: -1, Clock: e.c.now})
	must(t, e.m.Discover())
	return e
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func dev(maj, min uint32) uint32 { return maj<<20 | min }

var allCtr = map[string]Counters{"disk1": {100, 50}, "parity": {10, 10}, "disk2": {5, 5}}

func st(disk1, parity, disk2 string) map[string]string {
	return map[string]string{"disk1": disk1, "parity": parity, "disk2": disk2}
}

func (e *env) asleepAll() {
	e.m.Observe(allCtr, st("asleep", "asleep", "asleep"))
	e.c.t += 100
	e.m.Observe(allCtr, st("asleep", "asleep", "asleep"))
}

func TestDiscoverFromDisksIni(t *testing.T) {
	e := newEnv(t, "")
	var names []string
	for _, n := range e.m.order {
		names = append(names, n)
	}
	if got := strings.Join(names, ","); got != "parity,disk1,disk2,tank" {
		t.Fatalf("tracked = %s", got)
	}
	// disk3 (no device), cache (non-rotational) and flash must be absent.
	for _, n := range []string{"disk3", "cache", "flash"} {
		if e.m.disks[n] != nil {
			t.Errorf("%s should not be tracked", n)
		}
	}
	if len(e.m.disks["parity"].devs) != 0 {
		t.Error("parity has no devs of its own")
	}
	if got := e.m.disks["disk1"].devs; len(got) != 1 || got[0] != dev(9, 1) {
		t.Errorf("disk1 devs = %v", got)
	}
	// Pool: device itself plus sdx1/sdx2, but not the look-alike sdxa.
	if got := e.m.disks["tank"].devs; len(got) != 3 {
		t.Errorf("tank devs = %v", got)
	}
	all := e.m.Devs()
	if len(all) != 5 { // 9:1, 9:2, 8:112, 8:113, 8:114
		t.Errorf("Devs = %v", all)
	}
}

func TestParseINIAndMdstat(t *testing.T) {
	c := parseMdstat("sbName=x\nrdevReads.0=10\nrdevWrites.0=11\nrdevReads.1=20\nrdevWrites.1=21\nrdevReads.7=1\n")
	if c[0] != (Counters{10, 11}) || c[1] != (Counters{20, 21}) {
		t.Fatalf("counters = %v", c)
	}
	if _, ok := c[7]; ok {
		t.Error("a disk with reads but no writes must not appear")
	}
	s := parseINI("[\"parity\"]\r\nspundown=\"1\"\r\n[disk1]\r\nspundown=\"0\"\r\n")
	if len(s) != 2 || s[0].kv["spundown"] != "1" || s[1].name != "disk1" {
		t.Fatalf("ini = %v", s)
	}
}

func TestSampleReadsRealFilesAndSkipsUnchanged(t *testing.T) {
	e := newEnv(t, "")
	must(t, e.m.Sample())
	if s := e.m.stateJSON()["disks"].(map[string]diskState); s["disk1"].State != "awake" || s["parity"].State != "asleep" {
		t.Fatalf("states = %v", s)
	}
	if s := e.m.stateJSON()["disks"].(map[string]diskState); s["tank"].Reads != nil || *s["disk1"].Reads != 20 {
		t.Fatalf("pool disks must have null counters: %+v", s)
	}
	// Identical bytes: the second pass must not even look at them (poison the cache to prove it).
	e.m.lastStates["disk2"] = "awake"
	must(t, e.m.Sample())
	if e.m.disks["disk2"].state != "asleep" {
		t.Error("unchanged files were re-parsed")
	}
	e.c.t += 10
	must(t, os.WriteFile(e.ini, []byte(strings.Replace(iniFixture, "[\"disk2\"]\nidx=\"2\"\nname=\"disk2\"\ndevice=\"sde\"\nrotational=\"1\"\nspundown=\"1\"", "[\"disk2\"]\nidx=\"2\"\nname=\"disk2\"\ndevice=\"sde\"\nrotational=\"1\"\nspundown=\"0\"", 1)), 0o644))
	must(t, e.m.Sample())
	if len(e.m.wakes) != 1 || e.m.wakes[0].Disk != "disk2" {
		t.Fatalf("wakes = %+v", e.m.wakes)
	}
}

func TestStatsAcrossMidnightAndRestartGap(t *testing.T) {
	loc := time.FixedZone("x", 8*3600)
	day0 := float64(1_800_000_000/86400*86400 - 8*3600)
	T := func(h float64) float64 { return day0 + h*3600 }
	trs := []Transition{
		{T: T(0), Disk: "d", To: "asleep", Base: true},
		{T: T(6), Disk: "d", To: "awake"},
		{T: T(7), Disk: "d", To: "asleep"},
		{T: T(30), Disk: "d", To: "awake"},
		{T: T(31), Disk: "d", To: "asleep"},
		{T: T(40), Disk: "d", To: "asleep", Base: true, GapFrom: T(32)}, // restart: T(32)..T(40) not counted
	}
	s := ComputeStats(trs, T(41), 7, loc)["d"]
	if len(s) != 2 {
		t.Fatalf("days = %v", s)
	}
	d0, d1 := s["2027-01-15"], s["2027-01-16"]
	if d0.AsleepMin == 0 { // pick the days by order instead of hard-coding dates
		for k := range s {
			t.Log(k, s[k])
		}
	}
	var keys []string
	for k := range s {
		keys = append(keys, k)
	}
	if keys[0] > keys[1] {
		keys[0], keys[1] = keys[1], keys[0]
	}
	d0, d1 = s[keys[0]], s[keys[1]]
	if d0.AsleepMin != (6+17)*60 || d0.AwakeMin != 60 || d0.Wakes != 1 || d0.LongestSleepMin != 23*60 || *d0.AsleepPct != 96 {
		t.Errorf("day0 = %+v", d0)
	}
	if d1.AwakeMin != 60 || d1.AsleepMin != 6*60+60+60 || d1.Wakes != 1 || d1.Sleeps != 1 {
		t.Errorf("day1 = %+v", d1)
	}
}

func TestWakeWithFuseTriggerAndLaterOtherClient(t *testing.T) {
	e := newEnv(t, "")
	e.asleepAll()
	t0 := e.c.t + 10
	e.c.t = t0
	e.m.Observe(map[string]Counters{"disk1": {108, 50}, "parity": {10, 10}, "disk2": {5, 5}}, st("asleep", "asleep", "asleep"))
	trig := attrib.Access{T: t0 + 0.1, Dev: dev(9, 1), Disk: true, Bytes: 4096, Ino: 0x18407D751, Path: "/mnt/user/m/x.mkv", Via: "fuse", Op: 15,
		Proc: attrib.Proc{PID: 777, Comm: "python3", Container: "bazarr", Cmd: "python3 main.py"}}
	e.m.OnAccess(trig)
	for i := 0; i < 20; i++ { // a busier process that came later must not outrank the trigger's client
		e.m.OnAccess(attrib.Access{T: t0 + 1 + float64(i)*0.1, Dev: dev(9, 1), Disk: true, Bytes: 8192, Via: "direct", Proc: attrib.Proc{PID: 5, Comm: "rsync"}})
	}
	e.m.OnAccess(attrib.Access{T: t0 + 1, Dev: dev(9, 2), Disk: true, Via: "direct", Proc: attrib.Proc{Comm: "other-disk"}}) // other disk: ignored
	e.c.t = t0 + 6
	e.m.Observe(allCtr, st("awake", "asleep", "asleep"))
	if len(e.m.wakes) != 1 {
		t.Fatalf("wakes = %d", len(e.m.wakes))
	}
	w := e.m.wakes[0]
	if w.Disk != "disk1" || !w.HadIO || w.Reads != 8 {
		t.Fatalf("wake = %+v", w)
	}
	if w.T != trig.T {
		t.Errorf("wake time %v, want trigger time %v", w.T, trig.T)
	}
	var at Attribution
	must(t, json.Unmarshal(w.Attribution, &at))
	if at.Trigger == nil || at.Trigger.Proc.Comm != "python3" {
		t.Fatalf("trigger = %+v", at.Trigger)
	}
	if len(at.Clients) != 2 || at.Clients[0].Proc != "python3" || at.Clients[0].Container != "bazarr" || at.Clients[0].Ops["READ"] != 1 || at.Clients[1].Proc != "rsync" || at.Clients[1].N != 20 {
		t.Errorf("clients = %+v", at.Clients)
	}
	if len(at.Files) == 0 || at.Files[0].Ino != "0x18407d751" || at.Files[0].Path != "/mnt/user/m/x.mkv" || at.Files[0].Dev != "9:1" {
		t.Errorf("files = %+v", at.Files)
	}
	if at.BlockKB["W"] != 0 || at.BlockKB["R"] != 4+160 {
		t.Errorf("block_kb = %v", at.BlockKB)
	}
}

func TestParityWakeByKernelWriteListsRecentDirtiers(t *testing.T) {
	e := newEnv(t, "")
	e.m.o.DirtyLookback = 60 * time.Second
	e.asleepAll()
	now := e.c.t + 100
	e.c.t = now
	kw := attrib.Access{T: now - 1, Dev: dev(9, 2), Disk: true, Write: true, Bytes: 4096, Via: "kernel", Proc: attrib.Proc{Comm: "kworker/u8:1", Kernel: true}}
	e.m.OnAccess(kw)
	dirt := func(t float64, comm string, d uint32) attrib.Access {
		return attrib.Access{T: t, Dev: d, Disk: false, Write: true, Bytes: 1000, Via: "fuse", Op: 16, Proc: attrib.Proc{Comm: comm, Container: "ctr"}}
	}
	recent := dirt(now-30, "recent-writer", dev(9, 2)) // within lookback
	recent.Ino, recent.Path = 5, "/mnt/disk2/new.txt"
	e.m.OnAccess(recent)
	e.m.OnAccess(dirt(now-30, "wrong-disk-writer", dev(8, 9))) // not a data disk
	e.m.OnAccess(dirt(now-200, "old-writer", dev(9, 2)))       // outside lookback
	// A read on a data disk never wakes parity and must not become the trigger.
	e.m.OnAccess(attrib.Access{T: now - 5, Dev: dev(9, 1), Disk: true, Write: false, Via: "direct", Proc: attrib.Proc{Comm: "reader"}})
	e.m.Observe(allCtr, st("asleep", "awake", "asleep"))
	w := e.m.wakes[0]
	if w.Disk != "parity" {
		t.Fatalf("wake = %+v", w)
	}
	var at Attribution
	must(t, json.Unmarshal(w.Attribution, &at))
	if at.Trigger == nil || at.Trigger.Proc.Comm != "kworker/u8:1" {
		t.Fatalf("trigger = %+v", at.Trigger)
	}
	if len(at.Dirtiers) != 1 || at.Dirtiers[0].Proc != "recent-writer" || at.Dirtiers[0].Container != "ctr" {
		t.Errorf("dirtiers = %+v", at.Dirtiers)
	}
	if len(at.Files) != 1 || at.Files[0].Path != "/mnt/disk2/new.txt" || at.Files[0].RW != "W" {
		t.Errorf("the written file must be named: %+v", at.Files)
	}
}

func TestWakeWithoutAccessesListsExecsNotNoise(t *testing.T) {
	e := newEnv(t, "")
	e.asleepAll()
	e.c.t += 5
	e.m.OnExec(attrib.ExecRec{T: e.c.t - 2, Exe: "/usr/sbin/smartctl", Proc: attrib.Proc{PID: 4242}})
	e.m.OnExec(attrib.ExecRec{T: e.c.t - 2, Exe: "/usr/bin/sleep"})
	e.m.OnExec(attrib.ExecRec{T: e.c.t - 2, Exe: "/bin/bash"})
	e.m.OnExec(attrib.ExecRec{T: e.c.t - 100, Exe: "/usr/bin/hdparm"}) // too old for the window
	e.c.t += 3
	e.m.Observe(allCtr, st("asleep", "awake", "asleep"))
	w := e.m.wakes[0]
	if w.HadIO {
		t.Error("had_io should be false")
	}
	var at Attribution
	must(t, json.Unmarshal(w.Attribution, &at))
	if at.Trigger != nil || len(at.Execs) != 1 || at.Execs[0].Exe != "smartctl" {
		t.Errorf("attribution = %+v", at)
	}
}

func TestPauseAndNote(t *testing.T) {
	e := newEnv(t, "")
	e.asleepAll()
	e.m.Pause(30)
	if !e.m.Paused() {
		t.Fatal("not paused")
	}
	e.c.t += 5
	e.m.Observe(allCtr, st("awake", "asleep", "asleep"))
	w := e.m.wakes[len(e.m.wakes)-1]
	if !w.Paused || len(w.Attribution) != 0 {
		t.Errorf("paused wake = %+v", w)
	}
	if e.m.stateJSON()["disks"].(map[string]diskState)["disk1"].State != "awake" {
		t.Error("state sampling must continue while paused")
	}
	e.m.Resume()
	if e.m.Paused() {
		t.Fatal("still paused")
	}
	e.m.Observe(allCtr, st("asleep", "asleep", "asleep"))
	e.m.Note("testing Bazarr", 10)
	e.c.t += 5
	e.m.Observe(allCtr, st("awake", "asleep", "asleep"))
	w = e.m.wakes[len(e.m.wakes)-1]
	if !w.Expected || w.Note == nil || *w.Note != "testing Bazarr" {
		t.Errorf("noted wake = %+v", w)
	}
}

func TestPauseAutoResumes(t *testing.T) {
	e := newEnv(t, "")
	e.m.Pause(1)
	e.c.t += 61
	if e.m.Paused() {
		t.Fatal("pause did not expire")
	}
}

func TestDeferredAttributionFinalizedByHousekeeping(t *testing.T) {
	e := newEnv(t, "")
	e.m.o.Defer = 20 * time.Second
	e.asleepAll()
	e.m.Observe(allCtr, st("awake", "asleep", "asleep"))
	if len(e.m.wakes[0].Attribution) != 0 {
		t.Fatal("attribution must wait for the defer time")
	}
	e.m.OnAccess(attrib.Access{T: e.c.t + 1, Dev: dev(9, 1), Disk: true, Via: "direct", Proc: attrib.Proc{Comm: "late"}}) // arrives during the defer
	e.c.t += 21
	e.m.housekeep()
	if !strings.Contains(string(e.m.wakes[0].Attribution), `"late"`) {
		t.Errorf("attribution = %s", e.m.wakes[0].Attribution)
	}
}

func TestPersistenceRoundTripAndRestartGap(t *testing.T) {
	dir := t.TempDir()
	e := newEnv(t, dir)
	e.asleepAll()
	e.c.t += 5
	e.m.Observe(allCtr, st("awake", "asleep", "asleep"))
	must(t, e.m.Save())
	saved := e.c.t
	if _, err := os.Stat(filepath.Join(dir, "state.json.tmp")); err == nil {
		t.Error("temp file left behind")
	}
	e2 := newEnv(t, dir)
	e2.c.t = saved + 3600
	e2.m.o.Clock = e2.c.now
	if len(e2.m.wakes) != 1 || e2.m.lastSeen != saved {
		t.Fatalf("loaded wakes=%d last_seen=%v", len(e2.m.wakes), e2.m.lastSeen)
	}
	e2.m.Observe(nil, map[string]string{"disk1": "awake"})
	base := e2.m.transitions[len(e2.m.transitions)-1]
	if !base.Base || base.GapFrom != saved || len(e2.m.wakes) != 1 {
		t.Errorf("baseline = %+v wakes=%d", base, len(e2.m.wakes))
	}
}

func TestSinceSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	e := newEnv(t, dir)
	e.m.Observe(nil, map[string]string{"disk1": "asleep"})
	e.c.t += 100
	e.m.Observe(nil, map[string]string{"disk1": "awake"})
	wokeAt := e.c.t
	must(t, e.m.Save())
	e2 := newEnv(t, dir)
	e2.c.t = e.c.t + 3600
	e2.m.Observe(nil, map[string]string{"disk1": "awake"})
	if s := e2.m.disks["disk1"].since; s != wokeAt {
		t.Errorf("since = %v, want %v (not the restart time)", s, wokeAt)
	}
	e2.m.Observe(nil, map[string]string{"disk1": "asleep"})
	if e2.m.disks["disk1"].since != e2.c.t {
		t.Error("a real state change must use the new time")
	}
}

func TestPythonStateFileLoadsAndRoundTrips(t *testing.T) {
	dir := t.TempDir()
	old := `{"transitions":[{"t":100,"disk":"disk1","to":"asleep","legacy":true},{"t":200,"disk":"disk1","to":"awake","legacy":true}],
"wakes":[{"id":1,"t":200,"observed":200,"disk":"disk1","paused":false,"reads":5,"writes":0,"had_io":true,"note":null,"expected":false,"legacy":true,"attribution":null},
{"id":7,"t":300,"observed":311,"disk":"parity","paused":false,"reads":0,"writes":2,"had_io":true,"note":"n","expected":true,"mystery":{"a":1},
 "attribution":{"clients":[{"proc":"ffprobe","container":"bazarr","cmd":"x","ops":{"READ":7},"total":7,"hits":6}],"inodes":[{"dev":"9,1","ino":"0x1","rw":"R","n":1}],"block_kb":{"R":1,"W":0,"other":0},"execs":[]}}],
"notes":[{"t0":1,"t1":2,"text":"t","kind":"note"}],"wake_seq":7,"last_seen":400.5}`
	must(t, os.WriteFile(filepath.Join(dir, "state.json"), []byte(old), 0o644))
	e := newEnv(t, dir)
	if len(e.m.wakes) != 2 || e.m.wakeSeq != 7 || e.m.lastSeen != 400.5 || !e.m.wakes[0].Legacy {
		t.Fatalf("loaded = %+v seq=%d", e.m.wakes, e.m.wakeSeq)
	}
	must(t, e.m.Save())
	b, _ := os.ReadFile(filepath.Join(dir, "state.json"))
	var back struct{ Wakes []map[string]json.RawMessage }
	must(t, json.Unmarshal(b, &back))
	if string(back.Wakes[1]["mystery"]) != `{"a":1}` || !strings.Contains(string(back.Wakes[1]["attribution"]), `"inodes"`) {
		t.Errorf("unknown fields lost: %v", back.Wakes[1])
	}
	// And the API serves the old shape as is.
	rr := get(e.m, "/api/wakes/7")
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), `"hits":6`) {
		t.Errorf("api: %d %s", rr.Code, rr.Body)
	}
}

// The history holds command lines (possibly passwords), and appdata is writable by others.
func TestStateFileIsPrivateAndLinksAreNotFollowed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs POSIX permissions")
	}
	dir := filepath.Join(t.TempDir(), "data")
	e := newEnv(t, dir)
	must(t, e.m.Save())
	state := filepath.Join(dir, "state.json")
	perm := func(p string) os.FileMode {
		fi, err := os.Lstat(p)
		must(t, err)
		return fi.Mode().Perm()
	}
	if perm(dir) != 0o700 || perm(state) != 0o600 {
		t.Errorf("dir %o file %o, want 700 600", perm(dir), perm(state))
	}

	victim := filepath.Join(t.TempDir(), "victim")
	must(t, os.WriteFile(victim, []byte("keep"), 0o644))
	must(t, os.Symlink(victim, state+".tmp"))
	must(t, e.m.Save())
	if b, _ := os.ReadFile(victim); string(b) != "keep" {
		t.Errorf("wrote through a planted link: %q", b)
	}

	// A file left by an older version is replaced on the first tick, not an hour later.
	must(t, os.Chmod(state, 0o644))
	newEnv(t, dir).m.Tick()
	if perm(state) != 0o600 {
		t.Errorf("old state.json still %o after a tick", perm(state))
	}
}

func TestCorruptStateIsKeptNotOverwritten(t *testing.T) {
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "state.json"), []byte("{not json"), 0o644))
	New(Options{DataDir: dir})
	if _, err := os.Stat(filepath.Join(dir, "state.json.corrupt")); err != nil {
		t.Error("corrupt file should be moved aside")
	}
}

func TestValidateDataDir(t *testing.T) {
	for _, p := range []string{"/mnt/user", "/mnt/user/appdata/x", "/mnt/user0/a", "/mnt/disk1", "/mnt/disk12/x", "/mnt/user/../user/x"} {
		if ValidateDataDir(p) == nil {
			t.Errorf("%s should be refused", p)
		}
	}
	for _, p := range []string{"/mnt/cache/appdata/spinuptracer", "/boot/config/plugins/spinuptracer", "/mnt/disks/x", "/mnt/diskpool/x"} {
		if err := ValidateDataDir(p); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	m := New(Options{DataDir: "/mnt/user/x"})
	if m.Save() == nil {
		t.Error("Save must refuse an array data dir")
	}
}

type resp struct {
	Code int
	Body *bytes.Buffer
}

func get(m *Monitor, target string) resp { return do(m, "GET", target) }

// do calls Serve the way the HTTP server does: split the target into path and query.
func do(m *Monitor, method, target string) resp {
	p, qs, _ := strings.Cut(target, "?")
	q, _ := url.ParseQuery(qs)
	code, _, b := m.Serve(method, p, q)
	return resp{code, bytes.NewBuffer(b)}
}

func TestAPI(t *testing.T) {
	e := newEnv(t, "")
	e.asleepAll()
	var s struct {
		Paused bool                      `json:"paused"`
		Disks  map[string]map[string]any `json:"disks"`
		CPU    *float64                  `json:"cpu_s"`
		Total  int                       `json:"wakes_total"`
	}
	rr := get(e.m, "/api/state")
	must(t, json.Unmarshal(rr.Body.Bytes(), &s))
	if rr.Code != 200 || s.Disks["disk1"]["state"] != "asleep" || s.CPU == nil {
		t.Fatalf("state: %d %s", rr.Code, rr.Body)
	}
	if rr := do(e.m, "POST", "/api/pause?minutes=5"); rr.Code != 200 || !e.m.Paused() {
		t.Errorf("pause: %d %s", rr.Code, rr.Body)
	}
	do(e.m, "POST", "/api/resume")
	if e.m.Paused() {
		t.Error("resume failed")
	}
	if rr := do(e.m, "POST", "/api/note?text=caf%C3%A9&minutes=3"); rr.Code != 200 {
		t.Errorf("note: %d %s", rr.Code, rr.Body)
	}
	if rr := get(e.m, "/api/notes"); !strings.Contains(rr.Body.String(), "café") {
		t.Errorf("notes: %s", rr.Body)
	}
	if rr := get(e.m, "/api/wakes"); !strings.Contains(rr.Body.String(), `"wakes":[]`) {
		t.Errorf("wakes: %s", rr.Body)
	}
	if rr := get(e.m, "/api/stats?days=3"); !strings.Contains(rr.Body.String(), `"disk1"`) {
		t.Errorf("stats: %s", rr.Body)
	}
}

func TestAPIInputValidation(t *testing.T) {
	e := newEnv(t, "")
	cases := []struct {
		method, url string
		code        int
	}{
		{"GET", "/api/wakes?limit=0", 400},
		{"GET", "/api/wakes?limit=501", 400},
		{"GET", "/api/wakes?limit=abc", 400},
		{"GET", "/api/wakes?limit=500", 200},
		{"GET", "/api/wakes?since=-1", 400},
		{"GET", "/api/wakes?since=NaN", 400},
		{"GET", "/api/wakes?disk=nosuch", 400},
		{"GET", "/api/wakes?disk=disk1", 200},
		{"GET", "/api/wakes/abc", 400},
		{"GET", "/api/wakes/99", 404},
		{"GET", "/api/stats?days=0", 400},
		{"GET", "/api/stats?days=91", 400},
		{"GET", "/api/stats?days=90", 200},
		{"POST", "/api/pause?minutes=0", 400},
		{"POST", "/api/pause?minutes=721", 400},
		{"POST", "/api/pause?minutes=720", 200},
		{"POST", "/api/note", 400},
		{"POST", "/api/note?text=", 400},
		{"POST", "/api/note?text=" + strings.Repeat("a", 201), 400},
		{"POST", "/api/note?text=" + strings.Repeat("a", 200), 200},
		{"POST", "/api/note?text=a%0Ab", 400},
		{"POST", "/api/note?text=ok&minutes=0", 400},
		{"POST", "/api/note?text=ok&minutes=721", 400},
		{"GET", "/api/pause", 405},
		{"POST", "/api/state", 405},
		{"GET", "/api/nope", 404},
		{"GET", "/", 404},
	}
	for _, c := range cases {
		rr := do(e.m, c.method, c.url)
		if rr.Code != c.code {
			t.Errorf("%s %s = %d, want %d (%s)", c.method, c.url, rr.Code, c.code, rr.Body)
		}
		if c.code >= 400 && !strings.Contains(rr.Body.String(), `"error"`) {
			t.Errorf("%s %s: error body is not JSON error: %s", c.method, c.url, rr.Body)
		}
	}
}

func TestOldRecordsAreMaskedOnLoad(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, "state.json")
	must(t, os.WriteFile(state, []byte(`{"wakes":[
{"id":7,"t":999000,"disk":"disk1","attribution":{"n":12345678901234567890,"summary":"curl (curl -u bob:hunter2 https://h/)","trigger":{"path":"/a token=keep","who":{"cmd":"app --password hunter2","parents":["bash -c X_TOKEN=hunter2 app"]}}}},
{"id":8,"t":999001,"disk":"disk1","attribution":{"z":1,"summary":"find"}}]}`), 0o600))
	e := newEnv(t, dir)
	e.m.Tick()
	b, err := os.ReadFile(state)
	must(t, err)
	s := string(b)
	if strings.Contains(s, "hunter2") || strings.Count(s, "***") != 3 {
		t.Errorf("not masked: %s", s)
	}
	for _, keep := range []string{"12345678901234567890", "token=keep", `{"z":1,"summary":"find"}`} {
		if !strings.Contains(s, keep) {
			t.Errorf("lost %s in %s", keep, s)
		}
	}
}

// A listed folder is shown although no file was read, and every name looked up in one folder is kept.
// (Accesses of one process within 0.1 s are folded into the first.)
func TestFilesKeepFoldersAndNames(t *testing.T) {
	e := newEnv(t, "")
	e.asleepAll()
	t0 := e.c.t
	for i, a := range []attrib.Access{{Path: "/mnt/disk1/media"}, {Ino: 7, Name: "a"}, {Ino: 7, Name: "b", Path: "/mnt/disk1/media"}, {}} {
		a.T, a.Dev, a.Disk, a.Meta, a.Via, a.Proc = t0+1+float64(i)/5, dev(9, 1), true, true, "direct", attrib.Proc{Comm: "find"}
		e.m.OnAccess(a)
	}
	e.c.t = t0 + 6
	e.m.Observe(map[string]Counters{"disk1": {108, 50}, "parity": {10, 10}, "disk2": {5, 5}}, st("awake", "asleep", "asleep"))
	var at Attribution
	must(t, json.Unmarshal(e.m.wakes[0].Attribution, &at))
	got := ""
	for _, f := range at.Files {
		got += fmt.Sprintf("%s|%s|%s|%d ", f.Path, f.Name, f.Ino, f.N)
	}
	if want := "/mnt/disk1/media|||2 |a|0x7|1 |b|0x7|1 "; got != want {
		t.Errorf("files = %q, want %q", got, want)
	}
}
