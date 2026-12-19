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
			false, `cat in container "backup", started by /bin/bash /scripts/sync.sh ← crond, read /mnt/disk2/photos/a.jpg (1.4 MB) through the user share`},
		{"direct directory listing on the host", &Attribution{
			Trigger: &attrib.Access{Via: "direct", Meta: true, Name: "Thumbs.db", Proc: attrib.Proc{Comm: "find", Parents: []string{"/boot/config/plugins/user.scripts/scripts/nightly/script"}}},
			Clients: []Client{{}}},
			false, `find (host), started by /boot/config/plugins/user.scripts/scripts/nightly/script, accessed file-system metadata (looked up "Thumbs.db") directly on the disk`},
		{"fuse READDIR", &Attribution{
			Trigger: &attrib.Access{Via: "fuse", Op: 28, Meta: true, Name: "Thumbs.db", Proc: attrib.Proc{Comm: "find"}},
			Clients: []Client{{}, {}, {}}},
			false, `find (host), listed a directory (looked up "Thumbs.db") through the user share (2 other processes also touched the disk)`},
		{"direct write with only an inode", &Attribution{
			Trigger: &attrib.Access{Via: "direct", Write: true, Ino: 0xabc, Proc: attrib.Proc{Comm: "rsync", Container: "vm:win11"}},
			Clients: []Client{{WriteKB: 12}}},
			false, `rsync in VM "win11", wrote inode 0xabc (12 KB) directly on the disk`},
		{"kernel write-back with a dirtier", &Attribution{
			Trigger:  &attrib.Access{T: 112, Via: "kernel", Write: true, Proc: attrib.Proc{Comm: "kworker/u8:1", Kernel: true}},
			Dirtiers: []Client{{Proc: "qbittorrent-nox", Container: "qbittorrent", T: 100}, {Proc: "x"}}},
			false, `kernel write-back; the data was written 12 s earlier by qbittorrent-nox in container "qbittorrent" (and 1 other process)`},
		{"kernel write-back, dirtier unknown", &Attribution{
			Trigger: &attrib.Access{Via: "kernel", Write: true, Proc: attrib.Proc{Comm: "kworker", Kernel: true}}},
			false, "kernel write-back; no process that dirtied this disk was seen in the look-back window"},
		{"parity wake", &Attribution{
			Trigger:  &attrib.Access{T: 50, Via: "kernel", Write: true, Proc: attrib.Proc{Comm: "kworker", Kernel: true}},
			Dirtiers: []Client{{Proc: "sonarr", Container: "sonarr", T: 49.8}}},
			true, `kernel write-back; the data was written moments earlier by sonarr in container "sonarr"; parity wakes whenever a data disk is written`},
		{"unknown client", &Attribution{
			Trigger: &attrib.Access{Via: "direct", Path: "/mnt/disk1/x", Proc: attrib.Proc{PID: 77}}},
			false, "an unidentified process (pid 77), read /mnt/disk1/x directly on the disk"},
		{"no I/O but execs", &Attribution{
			Execs: []ExecCount{{Exe: "smartctl", Parents: []string{"smartd"}}, {Exe: "hdparm", Container: "tools"}}},
			false, `no I/O seen; programs started just before: smartctl [started by smartd], hdparm (in container "tools")`},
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
