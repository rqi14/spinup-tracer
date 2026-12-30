package monitor

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"spinuptracer/internal/attrib"
)

func TestSummarize(t *testing.T) {
	cron := []string{"/bin/bash /scripts/sync.sh", "crond"}
	cases := []struct {
		name   string
		at     *Attribution
		parity bool
		want   string // exact
	}{
		{"paused: no attribution", nil, false, ""},
		{"fuse read through the user share", &Attribution{
			Trigger: &attrib.Access{Via: "fuse", Op: 15, Path: "/mnt/disk2/photos/a.jpg", Proc: attrib.Proc{Comm: "cat", Container: "backup", Parents: cron}},
			Clients: []Client{{ReadKB: 1434}}},
			false, `cat in container "backup", started by /bin/bash /scripts/sync.sh ← crond, read /mnt/disk2/photos/a.jpg (1.4 MB in all) through the user share`},
		{"direct directory listing on the host", &Attribution{
			Trigger: &attrib.Access{Via: "direct", Meta: true, Name: "Thumbs.db", Proc: attrib.Proc{Comm: "find", Parents: []string{"/boot/config/plugins/user.scripts/scripts/nightly/script"}}},
			Clients: []Client{{}}},
			false, `find (host), started by /boot/config/plugins/user.scripts/scripts/nightly/script, accessed file-system metadata (looked up "Thumbs.db") directly on the disk`},
		{"fuse READDIR", &Attribution{
			Trigger: &attrib.Access{Via: "fuse", Op: 28, Meta: true, Name: "Thumbs.db", Proc: attrib.Proc{Comm: "find"}},
			Clients: []Client{{Proc: "find"}, {Proc: "find", PID: 9}, {Proc: "cp"}, {Proc: "find", Container: "a"}, {Proc: "kworker/u16:9", Kernel: true}}},
			false, `find (host), listed a directory (looked up "Thumbs.db") through the user share (2 other programs used the disk while it was starting up)`},
		{"direct write with only an inode", &Attribution{
			Trigger: &attrib.Access{Via: "direct", Write: true, Ino: 0xabc, Proc: attrib.Proc{Comm: "rsync", Container: "vm:win11"}},
			Clients: []Client{{WriteKB: 12}}},
			false, `rsync in VM "win11", wrote inode 0xabc (12 KB in all) directly on the disk`},
		{"kernel write-back with a dirtier", &Attribution{
			Trigger:  &attrib.Access{T: 112, Via: "kernel", Write: true, Proc: attrib.Proc{Comm: "kworker/u8:1", Kernel: true}},
			Dirtiers: []Client{{Proc: "qbittorrent-nox", Container: "qbittorrent", T: 100}, {Proc: "x"}}},
			false, `qbittorrent-nox in container "qbittorrent", wrote data that the system saved to the disk 12 s later (1 other process also wrote)`},
		{"kernel write-back, dirtier unknown", &Attribution{
			Trigger: &attrib.Access{Via: "kernel", Write: true, Proc: attrib.Proc{Comm: "kworker", Kernel: true}}},
			false, "the system saved data to the disk; the program that wrote it was not seen"},
		{"parity wake", &Attribution{
			Trigger:  &attrib.Access{T: 50, Via: "kernel", Write: true, Proc: attrib.Proc{Comm: "kworker", Kernel: true}},
			Dirtiers: []Client{{Proc: "sonarr", Container: "sonarr", T: 49.8}}},
			true, `sonarr in container "sonarr", wrote data that the system saved to the disk moments later; parity wakes whenever a data disk is written`},
		{"unknown client", &Attribution{
			Trigger: &attrib.Access{Via: "direct", Path: "/mnt/disk1/x", Proc: attrib.Proc{PID: 77}}},
			false, "an unidentified process (pid 77), read /mnt/disk1/x directly on the disk"},
		{"no I/O but execs", &Attribution{
			Execs: []ExecCount{{Exe: "smartctl", Parents: []string{"smartd"}}, {Exe: "hdparm", Container: "tools"}}},
			false, `no I/O seen; programs started just before: smartctl [started by smartd], hdparm in container "tools"`},
		{"nothing at all", &Attribution{}, false,
			"nothing identified: no disk I/O and no new programs were seen around the wake (a command that reads no data, or tracing missed it)"},
	}
	for _, c := range cases {
		if got := summarize(c.at, c.parity); got != c.want {
			t.Errorf("%s:\n got  %q\n want %q", c.name, got, c.want)
		}
	}
}

func TestSummarizeLongParentsAreClipped(t *testing.T) {
	long := strings.Repeat("é", 300)
	got := summarize(&Attribution{Trigger: &attrib.Access{Via: "direct", Proc: attrib.Proc{Comm: "x", Parents: []string{long, "a", "b", "c", "d"}}}}, false)
	if strings.Contains(got, long) || strings.Contains(got, " ← d") || !strings.Contains(got, "…") {
		t.Errorf("summary = %q", got)
	}
}

// End to end: the finalized wake JSON carries summary, parents and the file name.
func TestWakeRecordCarriesSummaryParentsAndName(t *testing.T) {
	e := newEnv(t, "")
	e.asleepAll()
	t0 := e.c.t + 1
	e.c.t = t0
	who := attrib.Proc{PID: 9, Comm: "find", Parents: []string{"/boot/x/script", "crond"}}
	e.m.OnAccess(attrib.Access{T: t0, Dev: dev(9, 1), Disk: true, Meta: true, Bytes: 4096, Name: "Thumbs.db", Via: "direct", Proc: who})
	e.m.OnAccess(attrib.Access{T: t0 + 0.5, Dev: dev(9, 1), Disk: true, Bytes: 4096, Ino: 7, Path: "/mnt/disk1/p", Via: "direct", Proc: who})
	e.c.t += 3
	e.m.Observe(allCtr, st("awake", "asleep", "asleep"))
	var at struct {
		Summary string
		Clients []struct{ Parents []string }
		Files   []File
	}
	must(t, json.Unmarshal(e.m.wakes[0].Attribution, &at))
	if !strings.HasPrefix(at.Summary, "find (host), started by /boot/x/script ← crond, ") {
		t.Errorf("summary = %q", at.Summary)
	}
	if len(at.Clients) != 1 || len(at.Clients[0].Parents) != 2 {
		t.Errorf("clients = %+v", at.Clients)
	}
	var sawName, sawPath bool
	for _, f := range at.Files {
		sawName = sawName || (f.Name == "Thumbs.db" && f.Ino == "" && f.Path == "")
		sawPath = sawPath || (f.Path == "/mnt/disk1/p" && f.Name == "")
	}
	if !sawName || !sawPath {
		t.Errorf("files = %+v", at.Files)
	}
}

func TestDevAsleep(t *testing.T) {
	e := newEnv(t, "")
	d1, d2, tank := dev(9, 1), dev(9, 2), dev(8, 113)
	if e.m.DevAsleep(d1) {
		t.Error("nothing sampled yet: nothing is known to be asleep")
	}
	e.m.Observe(nil, map[string]string{"disk1": "awake", "disk2": "asleep", "parity": "asleep", "tank": "asleep"})
	if e.m.DevAsleep(d1) || !e.m.DevAsleep(d2) || !e.m.DevAsleep(tank) {
		t.Errorf("asleep: disk1=%v disk2=%v tank=%v", e.m.DevAsleep(d1), e.m.DevAsleep(d2), e.m.DevAsleep(tank))
	}
	if !e.m.WriteWakes(d1) || !e.m.WriteWakes(d2) || e.m.WriteWakes(dev(8, 0)) {
		t.Error("parity sleeps: a write to any data disk wakes something")
	}
	if e.m.DevAsleep(dev(8, 0)) {
		t.Error("untracked dev is never asleep")
	}
	e.c.t += 10
	e.m.Observe(nil, map[string]string{"disk2": "awake", "disk1": "asleep"})
	if !e.m.DevAsleep(d1) || e.m.DevAsleep(d2) {
		t.Error("set must follow state flips")
	}
}

func TestIdleTickAllocations(t *testing.T) {
	e := newEnv(t, "")
	must(t, e.m.Sample()) // first pass parses and records the baseline
	e.m.Tick()
	n := testing.AllocsPerRun(200, e.m.Tick)
	t.Logf("allocations per idle tick: %v", n)
	// Two os.Open+Close pairs are all that is left (the File objects); parsing, comparing and the
	// housekeeping allocate nothing.
	if n > 8 {
		t.Errorf("idle tick allocates %v times", n)
	}
	if len(e.m.wakes) != 0 {
		t.Error("an idle tick must not invent wakes")
	}
}

func TestHourlySaveOnlyWhenChanged(t *testing.T) {
	dir := t.TempDir()
	e := newEnv(t, dir)
	must(t, e.m.Sample())
	e.m.Save()
	statePath := dir + "/state.json"
	if err := os.Remove(statePath); err != nil {
		t.Fatal(err)
	}
	e.c.t += saveEvery + 10
	e.m.countAt = e.c.t // as if it had looked all the time
	e.m.Tick()
	if _, err := os.Stat(statePath); err == nil {
		t.Fatal("nothing changed: the hourly save must be skipped")
	}
	e.m.Note("x", 1)
	e.m.Tick()
	if _, err := os.Stat(statePath); err != nil {
		t.Fatal("a change must be saved on the next due tick")
	}
}

// Bug 1: a kernel write 13 s before the spin-down must not become the trigger or the wake time of the next
// wake, and counter changes from before the spin-down must not be carried into it.
func TestWakeIgnoresEverythingBeforeTheSpindown(t *testing.T) {
	e := newEnv(t, "")
	base := e.c.t
	awake := map[string]string{"disk1": "awake", "parity": "asleep", "disk2": "asleep"}
	asleep := map[string]string{"disk1": "asleep", "parity": "asleep", "disk2": "asleep"}
	e.m.Observe(map[string]Counters{"disk1": {100, 50}}, awake)

	e.c.t = base + 1
	e.m.OnAccess(attrib.Access{T: base + 1, Dev: dev(9, 1), Disk: true, Write: true, Bytes: 4096, Via: "kernel", Proc: attrib.Proc{Comm: "kworker/1:0", Kernel: true}})
	e.m.OnExec(attrib.ExecRec{T: base + 2, Exe: "/usr/sbin/smartctl", Proc: attrib.Proc{PID: 1}}) // still awake: not a cause
	e.m.Observe(map[string]Counters{"disk1": {103, 53}}, awake)                                   // the last writes before sleeping

	e.c.t = base + 14
	e.m.Observe(map[string]Counters{"disk1": {103, 53}}, asleep) // spin-down seen
	asleepAt := e.c.t

	e.c.t = base + 32 // woken by a read
	wakeT := e.c.t
	e.m.OnAccess(attrib.Access{T: wakeT, Dev: dev(9, 1), Disk: true, Bytes: 8192, Via: "direct", Proc: attrib.Proc{Comm: "cat"}})
	e.m.OnExec(attrib.ExecRec{T: wakeT - 1, Exe: "/usr/bin/hdparm", Proc: attrib.Proc{PID: 2}})
	e.m.Observe(map[string]Counters{"disk1": {105, 53}}, asleep)
	e.c.t = base + 41
	e.m.Observe(map[string]Counters{"disk1": {105, 53}}, awake)

	w := e.m.wakes[0]
	if w.T != wakeT {
		t.Errorf("wake time %v, want %v (the first access after the spin-down)", w.T, wakeT)
	}
	if w.Reads != 2 || w.Writes != 0 {
		t.Errorf("reads/writes = %d/%d, want 2/0: counters from before the spin-down were carried over", w.Reads, w.Writes)
	}
	var at Attribution
	must(t, json.Unmarshal(w.Attribution, &at))
	if at.Trigger == nil || at.Trigger.Proc.Comm != "cat" || len(at.Clients) != 1 {
		t.Errorf("trigger = %+v clients = %+v (asleep at %v)", at.Trigger, at.Clients, asleepAt)
	}
}

// Bug 1, second case: a wake without I/O (SMART query) after a disk that had counter changes just before
// sleeping; the exec window starts at the spin-down and a note covering the real wake time must match.
func TestNoIOWakeIsNotDatedByPreSleepCounters(t *testing.T) {
	e := newEnv(t, "")
	base := e.c.t
	awake := map[string]string{"disk1": "awake", "parity": "asleep", "disk2": "asleep"}
	asleep := map[string]string{"disk1": "asleep", "parity": "asleep", "disk2": "asleep"}
	e.m.Observe(map[string]Counters{"disk1": {1, 1}}, awake)
	e.c.t = base + 1
	e.m.Observe(map[string]Counters{"disk1": {4, 4}}, awake) // counter change just before sleeping
	e.c.t = base + 15
	e.m.Observe(map[string]Counters{"disk1": {4, 4}}, asleep)
	e.m.OnExec(attrib.ExecRec{T: base + 10, Exe: "/usr/sbin/smartctl", Proc: attrib.Proc{PID: 7}}) // before the spin-down
	e.c.t = base + 50
	e.m.OnExec(attrib.ExecRec{T: base + 49, Exe: "/usr/bin/sdparm", Proc: attrib.Proc{PID: 8}})
	e.m.Note("checking SMART", 5) // covers [base+50, base+350]
	e.m.Observe(map[string]Counters{"disk1": {4, 4}}, awake)

	w := e.m.wakes[0]
	if w.HadIO || w.Reads != 0 || w.Writes != 0 {
		t.Errorf("wake = %+v: pre-sleep counter changes leaked in", w)
	}
	if w.T != base+50 || !w.Expected {
		t.Errorf("t=%v expected=%v, want t=%v and the note to match", w.T, w.Expected, base+50)
	}
	var at Attribution
	must(t, json.Unmarshal(w.Attribution, &at))
	if len(at.Execs) != 1 || at.Execs[0].Exe != "sdparm" {
		t.Errorf("execs = %+v: the pre-spin-down smartctl must not be listed", at.Execs)
	}
}

// Bug 1 boundary: with no known asleep time (disk already asleep when the daemon started) nothing is clamped.
func TestUnknownAsleepTimeKeepsOldWindow(t *testing.T) {
	e := newEnv(t, "")
	e.m.Observe(nil, map[string]string{"disk1": "asleep"})
	e.c.t += 30
	e.m.OnAccess(attrib.Access{T: e.c.t - 20, Dev: dev(9, 1), Disk: true, Via: "direct", Proc: attrib.Proc{Comm: "early"}})
	e.m.Observe(nil, map[string]string{"disk1": "awake"})
	var at Attribution
	must(t, json.Unmarshal(e.m.wakes[0].Attribution, &at))
	if at.Trigger == nil || at.Trigger.Proc.Comm != "early" {
		t.Errorf("trigger = %+v", at.Trigger)
	}
}

// Bug 2: a one-off smartctl must outrank programs that run all the time, even ones that ran far more often
// and even hdparm, which is on the interesting list but is polled constantly by Unraid itself.
func TestNoIOExecsRankedByUnusualnessNotCount(t *testing.T) {
	e := newEnv(t, "")
	e.asleepAll()
	e.c.t += 200
	flip := e.c.t
	for ts := flip - 170; ts < flip; ts += 2 {
		e.m.OnExec(attrib.ExecRec{T: ts, Exe: "/sbin/btrfs", Proc: attrib.Proc{PID: 1}})
	}
	for ts := flip - 170; ts < flip; ts += 3 {
		e.m.OnExec(attrib.ExecRec{T: ts, Exe: "/usr/sbin/hdparm", Proc: attrib.Proc{PID: 2}})
	}
	for ts := flip - 170; ts < flip; ts += 7 {
		e.m.OnExec(attrib.ExecRec{T: ts, Exe: "/usr/local/emhttp/plugins/dynamix/include/notify", Proc: attrib.Proc{PID: 3, Container: ""}})
	}
	e.m.OnExec(attrib.ExecRec{T: flip - 20, Exe: "/usr/bin/oneoff-tool", Proc: attrib.Proc{PID: 4}})
	e.m.OnExec(attrib.ExecRec{T: flip - 9, Exe: "/usr/sbin/smartctl", Proc: attrib.Proc{PID: 5, Parents: []string{"/bin/bash /boot/scripts/health-check.sh"}}})
	e.m.Observe(allCtr, st("asleep", "awake", "asleep"))

	var at Attribution
	must(t, json.Unmarshal(e.m.wakes[0].Attribution, &at))
	if len(at.Execs) == 0 || at.Execs[0].Exe != "smartctl" || at.Execs[0].Background {
		t.Fatalf("execs = %+v", at.Execs)
	}
	if at.Execs[1].Exe != "oneoff-tool" {
		t.Errorf("programs seen only inside the window come next: %+v", at.Execs)
	}
	for _, x := range at.Execs[2:] {
		if !x.Background {
			t.Errorf("%s should be marked background", x.Exe)
		}
	}
	if len(at.Execs) > 6 {
		t.Errorf("%d execs listed", len(at.Execs))
	}
	if !strings.HasPrefix(at.Summary, "no I/O seen; programs started just before: smartctl [started by /bin/bash /boot/scripts/health-check.sh], oneoff-tool, ") {
		t.Errorf("summary = %q", at.Summary)
	}
}

// Bug 3: the process that dirtied the disk is named, not the kernel thread that did most of the flushing.
func TestKernelWritebackNamesUserDirtierNotKworker(t *testing.T) {
	e := newEnv(t, "")
	e.asleepAll()
	e.c.t += 10
	now := e.c.t
	kw := attrib.Proc{Comm: "kworker/1:0-events", Kernel: true}
	for i := 0; i < 4; i++ {
		e.m.OnAccess(attrib.Access{T: now - 3 - float64(i)*0.1, Dev: dev(9, 1), Meta: true, Write: true, Via: "kernel", Proc: kw})
	}
	e.m.OnAccess(attrib.Access{T: now - 2, Dev: dev(9, 1), Meta: true, Write: true, Via: "kernel", Proc: attrib.Proc{Comm: "kworker/2:1-events", Kernel: true}})
	e.m.OnAccess(attrib.Access{T: now - 1.5, Dev: dev(9, 1), Meta: true, Write: true, Via: "direct", Proc: attrib.Proc{Comm: "rm", Parents: []string{"/bin/bash ./run.sh"}}})
	e.m.OnAccess(attrib.Access{T: now - 1, Dev: dev(9, 1), Disk: true, Write: true, Bytes: 4096, Via: "kernel", Proc: kw})
	e.m.Observe(allCtr, st("awake", "asleep", "asleep"))

	var at Attribution
	must(t, json.Unmarshal(e.m.wakes[0].Attribution, &at))
	if len(at.Dirtiers) != 3 || at.Dirtiers[0].Proc != "rm" || !at.Dirtiers[1].Kernel || !at.Dirtiers[2].Kernel {
		t.Fatalf("dirtiers = %+v", at.Dirtiers)
	}
	want := "rm (host), started by /bin/bash ./run.sh, wrote data that the system saved to the disk 1 s later"
	if at.Summary != want {
		t.Errorf("summary = %q, want %q", at.Summary, want)
	}
}

func TestSummarizeKernelOnlyAndListedPath(t *testing.T) {
	kernelOnly := &Attribution{LookbackS: 60,
		Trigger:  &attrib.Access{T: 10, Via: "kernel", Write: true, Proc: attrib.Proc{Comm: "kworker", Kernel: true}},
		Dirtiers: []Client{{Proc: "kworker/1:0", Kernel: true, T: 9}}}
	if got, want := summarize(kernelOnly, false), "the system itself wrote to the disk; no program was seen writing in the last 60 s"; got != want {
		t.Errorf("got %q", got)
	}
	scan := &Attribution{Trigger: &attrib.Access{Via: "direct", Meta: true, Path: "/mnt/disk3/media", Proc: attrib.Proc{Comm: "find"}}}
	if got, want := summarize(scan, false), "find (host), listed /mnt/disk3/media directly on the disk"; got != want {
		t.Errorf("got %q", got)
	}
	named := &Attribution{Trigger: &attrib.Access{Via: "direct", Meta: true, Name: "a.db", Path: "/mnt/disk3/media", Proc: attrib.Proc{Comm: "find"}}}
	if got := summarize(named, false); !strings.Contains(got, `(looked up "a.db")`) {
		t.Errorf("got %q", got)
	}
	bg := &Attribution{Execs: []ExecCount{{Exe: "hdparm", Background: true}}}
	if got := summarize(bg, false); !strings.Contains(got, "also run regularly") {
		t.Errorf("got %q", got)
	}
}

func TestJustWoke(t *testing.T) {
	e := newEnv(t, "")
	d1, d2 := dev(9, 1), dev(9, 2)
	st := func(a, b, p string) { e.m.Observe(nil, map[string]string{"disk1": a, "disk2": b, "parity": p}) }
	st("asleep", "asleep", "asleep")
	if e.m.JustWoke(d1, false, e.m.clock()) {
		t.Error("asleep is not awake")
	}
	st("awake", "asleep", "asleep")
	now := e.m.clock()
	if !e.m.JustWoke(d1, false, now+winAfter) || e.m.JustWoke(d1, false, now+winAfter+1) || e.m.JustWoke(d2, false, now) {
		t.Error("only disk1, and only for as long as its record takes in accesses")
	}
	st("awake", "asleep", "awake")
	if !e.m.JustWoke(d2, true, now) || e.m.JustWoke(d2, false, now) {
		t.Error("parity wakes by writes to any data disk, not by reads")
	}
}
