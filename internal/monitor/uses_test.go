package monitor

import (
	"encoding/json"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strings"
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
	if l := s.Disks["disk1"].Last; l == nil || l.Who != "Container media" || !l.Write || l.File != "/mnt/disk1/f" {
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

// One program wakes the disk, another looks in a minute before it would sleep: each is behind the delay after its own access.
func TestHoldTimesSecondProgramJustBeforeSleep(t *testing.T) {
	h := holdTimes(map[string][]span{"a": {{0, 0}}, "b": {{29 * 60, 29 * 60}}}, 30*60, []cut{{0, 59 * 60}})
	for k, x := range h {
		if x.total != 30*60 || x.alone != 29*60 {
			t.Errorf("%s = %+v", k, *x)
		}
	}
}

func TestDelayedWriteCause(t *testing.T) {
	kw := attrib.Proc{PID: 3, Comm: "kworker/u8:1", Kernel: true}
	at := func(write bool, d ...Client) *Attribution {
		return &Attribution{Trigger: &attrib.Access{T: 100, Via: "kernel", Disk: true, Meta: true, Write: write, Proc: kw}, Dirtiers: d}
	}
	nfsd, ctr, own := Client{Proc: "nfsd", Kernel: true, Via: "fuse", T: 92}, Client{Proc: "cp", Container: "backup", T: 92}, Client{Proc: "xfsaild/md1p1", Kernel: true}
	for want, a := range map[string]*Attribution{
		"program:nfsd":     at(true, own, nfsd), // a kernel thread that works for a client on the network
		"container:backup": at(false, ctr),      // the save begins with a read
		"system:":          at(true, own),
	} {
		w := wakeAt(1, 100, "disk1", a)
		if got := groupKey(causeOf(w).group()); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	if got := summarize(at(false, ctr), ""); got != `cp in container "backup" changed files on the disk; 8 s later the system saved data to it, probably this` {
		t.Error(got)
	}
	if got := summarize(at(false, own), ""); got != "kworker/u8:1 (host) accessed file-system metadata" {
		t.Error(got)
	}
}

func TestTextHasNoControlCharacters(t *testing.T) {
	e := newEnv(t, t.TempDir())
	evil := "x\x1b]0;t\a\r\n#9  fake"
	a := fuseAt(evil, evil, []string{evil}, evil)
	a.Trigger.Proc.Cmd, a.Files = evil, []File{{Path: evil}}
	e.m.wakes = []Wake{wakeAt(1, e.c.t, "disk1", a)}
	for _, p := range []string{"/api/wakes", "/api/wakes/1", "/api/culprits"} {
		_, _, b := e.m.Serve("GET", p, url.Values{"format": {"text"}, "verbose": {"1"}})
		if !strings.Contains(string(b), "fake") || strings.ContainsAny(string(b), "\x1b\a\r") || strings.Contains(string(b), "\n#9") {
			t.Errorf("%s: %q", p, b)
		}
	}
}

// A disk set to never spin down is awake because of the setting: no program gets hours for it.
func TestNeverSpinDownIsNobodysFault(t *testing.T) {
	e := newEnv(t, t.TempDir())
	e.asleepAll()
	e.m.Observe(map[string]Counters{"disk1": {108, 50}, "parity": {10, 10}, "disk2": {105, 5}}, st("awake", "asleep", "awake"))
	for i := uint32(1); i <= 2; i++ {
		e.m.OnAccess(attrib.Access{T: e.c.t, Dev: dev(9, i), Disk: true, Via: "direct", Proc: attrib.Proc{PID: 9, Comm: "sh", Container: "poller"}})
	}
	e.c.t += 3600
	e.m.mu.Lock()
	e.m.uses.delays = e.c.t // keep the values set here
	e.m.disks["disk1"].delay, e.m.disks["disk1"].delayKnown = 0, true
	e.m.mu.Unlock()
	r := e.m.Causes(7, "", 20, false)
	if len(r.Never) != 1 || r.Never[0] != "disk1" || r.AwakeH["disk1"] != 0 {
		t.Errorf("never = %v, awake = %v", r.Never, r.AwakeH)
	}
	found := false
	for _, c := range r.Culprits {
		if c.Name == "poller" {
			found = c.AwakePerDisk["disk1"] == 0 && c.AwakePerDisk["disk2"] > 0
		}
	}
	if !found {
		t.Errorf("%+v", r.Culprits)
	}
}

// The system's own reads and writes while a program uses the disk are not hours of their own.
func TestSystemCountsOnlyWhatNoProgramExplains(t *testing.T) {
	for alone, want := range map[bool]float64{false: 0, true: 0.5} {
		e := newEnv(t, t.TempDir())
		e.asleepAll()
		e.m.Observe(map[string]Counters{"disk1": {108, 50}, "parity": {10, 10}, "disk2": {5, 5}}, st("awake", "asleep", "asleep"))
		t0 := e.c.t
		use := func(at float64, via string, p attrib.Proc) {
			e.m.OnAccess(attrib.Access{T: at, Dev: dev(9, 1), Disk: true, Via: via, Proc: p})
		}
		use(t0, "direct", attrib.Proc{PID: 9, Comm: "cp", Container: "copy"})
		use(t0+10, "kernel", attrib.Proc{PID: 3, Comm: "kworker/u8:1", Kernel: true})
		use(t0+20, "direct", attrib.Proc{PID: 9, Comm: "cp", Container: "copy"})
		if alone {
			use(t0+4000, "kernel", attrib.Proc{PID: 3, Comm: "kworker/u8:1", Kernel: true})
		}
		e.c.t = t0 + 7200
		got := 0.0
		for _, c := range e.m.Causes(7, "disk1", 20, false).Culprits {
			if c.Type == "system" {
				got = c.AwakeH
			}
		}
		if math.Abs(got-want) > 0.01 {
			t.Errorf("alone %v: %v h, want %v", alone, got, want)
		}
	}
}

func TestHolders(t *testing.T) {
	dir := t.TempDir()
	e := newEnv(t, dir)
	now := int64(e.c.t)
	d := e.m.disks["disk1"]
	d.delay, d.delayKnown = 1800, true
	e.m.uses.spans["disk1"] = map[string][]span{
		"container:media": {{now - 90000, now - 89000}, {now - 3000, now - 2000}},
		"script:backup":   {{now - 9000, now - 100}},
		"program:old":     {{now - 95000, now - 94000}},
	}
	code, _, b := e.m.Serve("GET", "/api/holders", url.Values{"disk": {"disk1"}, "hours": {"24"}})
	var h Holders
	must(t, json.Unmarshal(b, &h))
	if code != 200 || h.Hold != 1800 || h.Never || len(h.Users) != 2 || h.Users[0].Who != "Script backup" ||
		h.Users[1].Who != "Container media" || len(h.Users[1].Spans) != 1 || h.Users[1].Spans[0] != (span{now - 3000, now - 2000}) {
		t.Errorf("%d %s", code, b)
	}
	e.m.OnAccess(attrib.Access{T: float64(now), Dev: dev(9, 1), Disk: true, Via: "direct", Path: "/mnt/disk1/f",
		Proc: attrib.Proc{PID: 9, Comm: "cp", Cmd: "cp a b", Parents: []string{"bash /x/night.sh", "sshd: root", "crond"}}})
	e.m.uses.about["program:gone"] = &about{}
	must(t, e.m.Save()) // survives a restart, except for programs without any use
	m2 := New(Options{DataDir: dir, DisksIni: e.m.o.DisksIni, Mdstat: e.m.o.Mdstat, SysClassBlock: e.m.o.SysClassBlock, Clock: e.m.o.Clock})
	must(t, m2.Discover())
	for _, m := range []*Monitor{e.m, m2} {
		found := false
		for _, x := range m.Holders("disk1", 24).Users {
			found = found || x.Cmd == "bash /x/night.sh" && x.Runs == "cp a b" && x.By == "crond" && x.File == "/mnt/disk1/f"
		}
		if !found || len(m.uses.about) != 1 {
			t.Errorf("no command and file: %+v", m.Holders("disk1", 24).Users)
		}
	}
	var sf stateFile
	must(t, json.Unmarshal([]byte(`{"about":{"a":null,"b":{"cmd":"x"}}}`), &sf))
	if sf.sane(); len(sf.About) != 1 || sf.About["b"].File == nil {
		t.Errorf("about = %+v", sf.About)
	}
	for _, q := range []url.Values{{}, {"disk": {"nope"}}, {"disk": {"disk1"}, "hours": {"721"}}} {
		if code, _, _ := e.m.Serve("GET", "/api/holders", q); code != 400 {
			t.Errorf("%v: %d", q, code)
		}
	}
	d.delay = 0
	if h := e.m.Holders("disk1", 24); !h.Never || len(h.Users) != 0 {
		t.Errorf("never: %+v", h)
	}
}

func TestBasicCommandsAreOneEntry(t *testing.T) {
	by := map[string][]span{"program:rm": {{100, 200}, {9000, 9100}}, "program:mv": {{150, 260}}, "program:find": {{1, 2}}, "script:rm": {{5, 6}},
		"ssh:ln": {{1, 2}}, "ssh:chown": {{3, 4}}, "ssh:mkdir, chown": {{3, 4}}}
	for range 2 {
		mergeBasics(by)
		if s := by["program:basic commands"]; len(by) != 5 || len(s) != 2 || s[0] != (span{100, 260}) || s[1] != (span{9000, 9100}) || len(by["ssh:basic commands"]) != 1 {
			t.Errorf("%v", by)
		}
	}
	for _, x := range []struct {
		c    cause
		want string
	}{
		{cause{kind: "direct", name: "rm", origin: "(host)"}, "program:basic commands"},
		{cause{kind: "direct", name: "rm", origin: "(ssh)"}, "ssh:basic commands"},
		{cause{kind: "direct", name: "rm", origin: "(ssh)", job: "mkdir, rm"}, "ssh:mkdir, rm"},
		{cause{kind: "direct", name: "rm", origin: "(at)"}, "at:basic commands"},
		{cause{kind: "direct", name: "rsync", origin: "(cron)"}, "cron:rsync"},
		{cause{kind: "direct", name: "rm", origin: "in nightly.sh"}, "script:nightly.sh"},
		{cause{kind: "direct", name: "rm", container: "media", origin: "(host)"}, "container:media"},
		{cause{kind: "direct", name: "find", origin: "(host)"}, "program:find"},
	} {
		if k := groupKey(x.c.group()); k != x.want {
			t.Errorf("%+v: %s", x.c, k)
		}
	}
}

func TestNoNameIsUnknown(t *testing.T) {
	if typ, name := (cause{kind: "direct"}).group(); typ != "unknown" || name != "" {
		t.Fatal(typ, name)
	}
	by := map[string][]span{"program:": {{100, 200}}, "unknown:": {{150, 300}}, "program:mc": {{1, 2}}}
	mergeBasics(by)
	if len(by) != 2 || len(by["unknown:"]) != 1 || by["unknown:"][0] != (span{100, 300}) {
		t.Fatal(by)
	}
}

// A pid that is used again by a program of the same name belongs to another script.
func TestReusedPidGetsItsOwnLabel(t *testing.T) {
	u := useBook{labels: map[int]procLabel{}, about: map[string]*about{}}
	rm := func(script string) string {
		return u.keyOf(&attrib.Proc{PID: 7, Comm: "rm", Cmd: "rm x", Parents: []string{"bash " + script}})
	}
	if a, b, c := rm("/opt/old.sh"), rm("/opt/new.sh"), rm("/opt/new.sh"); a != "script:old.sh" || b != "script:new.sh" || c != b {
		t.Fatal(a, b, c)
	}
}

// The login program is how a command got here, never what it was.
func TestLoginProgramIsNotTheName(t *testing.T) {
	sess := []string{"/usr/libexec/sshd-session", "sshd-session: root@notty", "sshd: /usr/sbin/sshd [listener] 0 of 10-100 startups"}
	u := useBook{labels: map[int]procLabel{}, about: map[string]*about{}}
	for i, p := range []attrib.Proc{
		{Comm: "tr", Cmd: "/usr/bin/tr", Parents: append([]string{"/bin/bash"}, sess...)},
		{Comm: "sshd-session", Cmd: sess[1], Parents: sess[2:]}, // about to start the command
		{Comm: "sshd-session", Cmd: sess[0], Parents: sess[1:]},
		{Comm: "bash", Cmd: "bash -s", Parents: sess[1:]},
	} {
		p.PID = i + 1
		if k := u.keyOf(&p); k != "ssh:"+basicName {
			t.Errorf("%d: %s", i, k)
		}
	}
	if k := u.keyOf(&attrib.Proc{PID: 9, Comm: "sftp-server", Cmd: "/usr/libexec/sftp-server", Parents: sess[1:]}); k != "ssh:sftp-server" {
		t.Error(k)
	}
	by := map[string][]span{"ssh:sshd-session": {{1, 2}}, "ssh:find": {{1, 2}}}
	if mergeBasics(by); len(by) != 2 || by["ssh:"+basicName] == nil {
		t.Error(by)
	}
}

func TestFreshWakeIsNotCalledUnknown(t *testing.T) {
	w := Wake{Pending: true}
	if _, _, s := w.words(); strings.Contains(s, "not captured") {
		t.Fatal(s)
	}
	s := stateFile{Wakes: []Wake{{ID: 1, T: 1.7e9, Pending: true}}}
	if s.sane(); len(s.Wakes) != 1 || s.Wakes[0].Pending {
		t.Fatalf("%+v", s.Wakes)
	}
}
