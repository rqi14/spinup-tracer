package monitor

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"spinuptracer/internal/attrib"
	"spinuptracer/internal/trace"
)

// After a suspend, disks.ini can still say for a moment what was true before it.
func TestResumeWithOldStates(t *testing.T) {
	e := newEnv(t, "")
	set := func(v string) {
		b, err := os.ReadFile(e.ini)
		must(t, err)
		ls, cur := strings.Split(string(b), "\n"), ""
		for i, l := range ls {
			if strings.HasPrefix(l, "[") {
				cur = l
			}
			if strings.HasPrefix(l, "spundown") && cur == `["disk1"]` {
				ls[i] = `spundown="` + v + `"`
			}
		}
		must(t, os.WriteFile(e.ini, []byte(strings.Join(ls, "\n")), 0o644))
	}
	ticks := func(n int) {
		for range n {
			e.c.t += 2
			e.m.Tick()
		}
	}
	set("0")
	ticks(1)
	e.m.disks["disk1"].lastIO = e.c.t
	set("1")
	ticks(5)
	n := len(e.m.wakes)
	e.c.t += 8 * 3600
	ticks(4)
	set("0")
	ticks(1)
	if len(e.m.wakes) != n || e.m.disks["disk1"].woke != 0 || e.m.disks["disk1"].lastIO != 0 {
		t.Errorf("a wake-up that nobody saw: %+v", e.m.wakes)
	}
	set("1")
	ticks(20)
	set("0")
	ticks(1)
	if len(e.m.wakes) != n+1 {
		t.Error("a later wake-up is missing")
	}
}

// A backup that fills the ring must not push out what tells the cause of a wake-up.
func TestFullRingKeepsTheCause(t *testing.T) {
	for _, mode := range []string{"late", "dirty", "parity"} {
		t.Run(mode, func(t *testing.T) {
			e := newEnv(t, "")
			e.m.o.Defer = 20 * time.Second
			e.m.Tick() // disk1 awake, parity & disk2 asleep
			start := e.c.t
			put := func(tm float64, minor uint32, who string, block, write bool, n int) {
				for i := range n {
					a := attrib.Access{T: start + tm + float64(i)*.00001, Ino: uint64(i + 1), Dev: dev(9, minor), Disk: block, Write: write, Bytes: 4096, Via: "direct", Proc: attrib.Proc{PID: int(who[0]), Comm: who}}
					if who == "kernel" {
						a.Via = "kernel"
						a.Proc.Kernel = true
					}
					if who == "finder" {
						a.Via = "fuse"
					}
					e.m.OnAccess(a)
				}
			}
			if mode == "dirty" {
				put(1, 2, "old", false, true, 500)
			}
			if mode == "parity" {
				put(1, 1, "old", false, true, 500)
			}
			e.c.t += 80
			if mode == "late" {
				put(74, 2, "later", true, false, 500)
				put(65, 2, "finder", true, false, 1) // emitted on FuseEnd
			} else {
				minor := uint32(2)
				if mode == "parity" {
					minor = 1
				}
				put(69, minor, "finder", false, true, 1)
				put(70, minor, "kernel", true, true, 1)
			}
			p, d := "asleep", "awake"
			if mode == "parity" {
				p, d = "awake", "asleep"
			}
			e.m.Observe(nil, st("awake", p, d))
			put(81, 1, "backup", true, false, 150000)
			e.c.t += 21
			e.m.housekeep()
			w := e.m.wakes[0]
			if got := causeOf(w).name; got != "finder" {
				t.Errorf("got %q: %s", got, w.decoded().Summary)
			}
			if len(e.m.acc) > maxAccesses {
				t.Error(len(e.m.acc))
			}
		})
	}
}

// Nor may the first disks take all the room.
func TestFullRingKeepsEveryDisk(t *testing.T) {
	m := New(Options{})
	m.acc = make([]attrib.Access, 0, maxAccesses)
	for i := 1; i <= 30; i++ {
		name := string(rune('A' + i))
		m.disks[name] = &disk{state: "asleep", devs: []uint32{uint32(i)}}
		for _, write := range []bool{true, false} {
			for range 500 {
				m.acc = append(m.acc, attrib.Access{Dev: uint32(i), T: 1, Disk: true, Write: write})
			}
		}
	}
	m.acc = m.acc[:maxAccesses]
	m.trimAccLocked()
	if len(m.acc) > 75000 {
		t.Fatal("unbounded trim")
	}
	for _, a := range m.acc {
		if a.Dev == 30 {
			return
		}
	}
	t.Error("all evidence lost for last device")
}

// Many threads that read an awake data disk do not push out the one write that woke parity.
func TestFullRingReadsLeaveTheWrite(t *testing.T) {
	for _, disks := range []int{4, 8, 20} {
		m := New(Options{})
		m.disks["parity"] = &disk{name: "parity", typ: "Parity", state: "asleep"}
		for i := 1; i <= disks; i++ {
			name := string(rune('A' + i))
			m.order = append(m.order, name)
			m.disks[name] = &disk{name: name, typ: "Data", state: "awake", devs: []uint32{uint32(i)}}
		}
		m.acc = make([]attrib.Access, 0, maxAccesses)
		for i := range 40000 {
			m.acc = append(m.acc, attrib.Access{Dev: 1, T: 1, Disk: true, Proc: attrib.Proc{PID: 100 + i%400}})
		}
		m.acc = append(m.acc, attrib.Access{Dev: 1, T: 1, Write: true, Proc: attrib.Proc{PID: 7}}, attrib.Access{Dev: 1, T: 1, Disk: true, Write: true, Proc: attrib.Proc{PID: 8}})
		for len(m.acc) < maxAccesses {
			m.acc = append(m.acc, attrib.Access{Dev: 1, T: 2, Disk: true, Proc: attrib.Proc{PID: 100}})
		}
		m.trimAccLocked()
		writes := 0
		for _, a := range m.acc {
			if a.Write {
				writes++
			}
		}
		if writes != 2 {
			t.Errorf("%d disks: %d of 2 writes kept", disks, writes)
		}
	}
}

// Only a suspended server is a gap, not a daemon that had to wait for something.
func TestHeldUpIsNoGap(t *testing.T) {
	for _, pause := range []bool{false, true} {
		e := newEnv(t, "")
		e.m.Tick()
		if pause {
			e.m.Pause(10)
		}
		e.c.t += 65
		e.m.running = func() time.Duration { return 65 * time.Second } // the clock went on, and so did the server
		if !pause {
			e.m.OnAccess(attrib.Access{Disk: true, Dev: dev(9, 2), T: e.c.t - 10, Proc: attrib.Proc{Comm: "reader"}})
		}
		must(t, os.WriteFile(e.ini, []byte(strings.Replace(iniFixture, "device=\"sde\"\nrotational=\"1\"\nspundown=\"1\"", "device=\"sde\"\nrotational=\"1\"\nspundown=\"0\"", 1)), 0600))
		e.m.Tick()
		if len(e.m.wakes) != 1 {
			t.Errorf("pause=%v: missed asleep->awake after busy tick: %v", pause, e.m.wakes)
		}
	}
}

func TestNoteCoversTheCause(t *testing.T) {
	e := newEnv(t, "")
	e.asleepAll()
	e.m.Note("expected", 1)
	e.c.t += 55
	e.m.OnAccess(attrib.Access{Disk: true, T: e.c.t, Dev: dev(9, 1), Proc: attrib.Proc{Comm: "reader"}})
	e.c.t += 10
	e.m.Observe(allCtr, st("awake", "asleep", "asleep"))
	w := e.m.wakes[0]
	if !w.Expected {
		t.Errorf("wake %v inside note %+v shown in Top causes", w.T, e.m.notes)
	}
}

func TestMoveToItself(t *testing.T) {
	d := t.TempDir()
	must(t, os.WriteFile(filepath.Join(d, stateName), []byte("{}"), 0600))
	use := MoveDataDir(d, d)
	b, err := os.ReadFile(filepath.Join(use, stateName))
	if string(b) != "{}" || err != nil {
		t.Errorf("active history %q err %v", b, err)
	}
}

func TestClockSetBack(t *testing.T) {
	e := newEnv(t, "")
	e.m.Tick()
	e.c.t += 30
	e.m.Tick()
	e.c.t -= 120
	must(t, os.WriteFile(e.ini, []byte(strings.Replace(iniFixture, "device=\"sde\"\nrotational=\"1\"\nspundown=\"1\"", "device=\"sde\"\nrotational=\"1\"\nspundown=\"0\"", 1)), 0600))
	e.m.Tick()
	for range 65 {
		e.c.t += 2
		e.m.Tick()
	}
	d := e.m.Widget(1).Timeline.Disks["disk2"]
	if d.Segments[len(d.Segments)-1].State != e.m.disks["disk2"].state {
		t.Errorf("current %s, segments %+v", e.m.disks["disk2"].state, d.Segments)
	}
}

// After the clock was set back by an hour a sleeping disk still gets its cause.
func TestClockSetBackCause(t *testing.T) {
	e := newEnv(t, "")
	e.c.t = 1e6
	e.m.Observe(allCtr, st("asleep", "asleep", "asleep"))
	e.m.noticeGap()
	e.c.t += 30
	e.m.Observe(allCtr, st("awake", "asleep", "asleep"))
	e.c.t += 30
	e.m.Observe(allCtr, st("asleep", "asleep", "asleep"))
	e.m.countAt = e.c.t
	e.c.t -= 3600
	e.m.noticeGap()
	e.c.t += 30
	e.m.OnAccess(attrib.Access{T: e.c.t, Dev: dev(9, 1), Disk: true, Via: "direct", Proc: attrib.Proc{PID: 9, Comm: "cat"}})
	e.m.Observe(allCtr, st("awake", "asleep", "asleep"))
	w := e.m.wakes[len(e.m.wakes)-1]
	if !strings.Contains(string(w.Attribution), "cat") {
		t.Errorf("%+v %s", w, w.Attribution)
	}
}

// A day that begins at 01:00.
func TestNoMidnight(t *testing.T) {
	z, err := time.LoadLocation("America/Santiago")
	must(t, err)
	from := float64(time.Date(2026, 9, 5, 12, 0, 0, 0, z).Unix())
	now := float64(time.Date(2026, 9, 6, 12, 0, 0, 0, z).Unix())
	days := ComputeStats([]Transition{{T: from, Disk: "d", To: "asleep"}}, now, 1, z)["d"]
	if len(days) != 1 || days["2026-09-06"].AsleepMin != 660 {
		t.Errorf("one day returned %+v", days)
	}
}

func TestLongestSleepOverARestart(t *testing.T) {
	trs := []Transition{{T: 1000, Disk: "d", To: "asleep"}, {T: 40010, Disk: "d", To: "asleep", Base: true, GapFrom: 40000}, {T: 80000, Disk: "d", To: "awake"}}
	if s := ComputeStats(trs, 81000, 1, time.UTC)["d"]["1970-01-01"]; s.LongestSleepMin != 1316.7 {
		t.Errorf("%+v", s)
	}
	trs[1].GapFrom = 30000 // a real gap
	if s := ComputeStats(trs, 81000, 1, time.UTC)["d"]["1970-01-01"]; s.LongestSleepMin != 666.5 {
		t.Errorf("%+v", s)
	}
}

func TestMidnightTwice(t *testing.T) {
	loc, err := time.LoadLocation("Atlantic/Azores")
	if err != nil {
		t.Skip(err)
	}
	from := time.Date(2026, 10, 25, 12, 0, 0, 0, loc)
	if d := from.Sub(dayStart(float64(from.Unix()), loc)); d != 13*time.Hour {
		t.Errorf("the day began %v before noon", d)
	}
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, loc)
	s := ComputeStats([]Transition{{T: float64(from.Unix()) - 3*86400, Disk: "d", To: "asleep"}}, float64(now.Unix()), 3, loc)["d"]
	if s["2026-10-24"].AsleepMin != 1440 || s["2026-10-25"].AsleepMin != 1500 {
		t.Errorf("%+v", s)
	}
}

func TestUserFile(t *testing.T) {
	for cmd, want := range map[string]bool{
		"/boot/config/copy.sh -v":      true,
		"/bin/bash /boot/copy.sh":      true,
		"/bin/bash -x /boot/copy.sh":   true,
		"/bin/bash /mnt/cache/copy.sh": false,
		"/usr/local/emhttp/plugins/user.scripts/startCustom.php /boot/config/plugins/user.scripts/scripts/a b/script": true,
		"/bin/bash /mnt/disk1/copy.sh":        false,
		"/mnt/user/scripts/copy.sh":           false,
		"/mnt/tank/copy.sh":                   false,
		"/usr/local/sbin/copy.sh /mnt/cache/": false,
		"/bin/bash /mnt/cache":                false,
		"":                                    false,
	} {
		if got := userFile(cmd); got != want {
			t.Errorf("%q: %v", cmd, got)
		}
	}
}

// The newest user of a machine is the one that is named, not the one with the longest name.
func TestNewestUserOfAMachine(t *testing.T) {
	b := &about{}
	b.visit("disk1", "alice@laptop (192.0.2.7)", 10)
	b.visit("disk2", "192.0.2.7", 11)
	b.visit("disk1", "bob@laptop (192.0.2.7)", 20)
	b.visit("disk2", "192.0.2.7", 21)
	b.visit("disk1", "192.0.2.7", 22)
	if a, c := b.From["disk1"], b.From["disk2"]; len(a) != 1 || a[0].From != "bob@laptop (192.0.2.7)" || a[0].T != 22 || len(c) != 1 || c[0].From != "alice@laptop (192.0.2.7)" {
		t.Errorf("%v %v", a, c)
	}
	if n := b.fullName("192.0.2.7"); n[0] != "bob@laptop (192.0.2.7)" {
		t.Error(n)
	}
	for r, want := range map[string]string{"ssh from 192.0.2.7": "", "ssh root from 192.0.2.7": "root", "laptop (192.0.2.7)": "", "bob@x": "bob"} {
		if got := user(r); got != want {
			t.Errorf("%q: %q", r, got)
		}
	}
}

func TestCronSameCommandTwice(t *testing.T) {
	jobs := parseCrontab([]string{"0 2 * * * /boot/copy.sh", "0 18 * * * /boot/copy.sh"})
	at := func(h int) *cronJob {
		return cronOf(&Wake{T: float64(time.Date(2026, 1, 5, h, 1, 0, 0, time.UTC).Unix()), chain: []string{"/bin/sh -c /boot/copy.sh"}}, jobs, time.UTC)
	}
	if a, b, c := at(2), at(18), at(12); a != &jobs[0] || b != &jobs[1] || c != nil {
		t.Error(a, b, c)
	}
}

// Hours from before the delay was changed stay as they were.
func TestDelayChangeKeepsOldHours(t *testing.T) {
	hours := func(x [3]int64, delay float64) float64 {
		s := map[string][]span{"a": {{1000, 1100}, {50000, 50100}}}
		return holdTimes(oldDelay(s, x), delay, []cut{{0, 100000}})["a"].total
	}
	if a, b, c := hours([3]int64{1800, 0, 0}, 1800), hours([3]int64{7200, 40000, 1800}, 7200), hours([3]int64{600, 40000, 1800}, 600); a != 3800 || b != 1900+7300 || c != 1900+700 {
		t.Error(a, b, c)
	}
}

func TestBytesOfTheFirstFile(t *testing.T) {
	a := &attrib.Access{Path: "/mnt/disk1/cover.jpg", Bytes: 4096, Disk: true}
	if s, total := action(a, &Client{ReadKB: 16384}); s != "read /mnt/disk1/cover.jpg" || total != ", 16.0 MB in total" {
		t.Error(s, total)
	}
	if s, _ := action(a, &Client{ReadKB: 4}); s != "read /mnt/disk1/cover.jpg (4 KB)" {
		t.Error(s)
	}
}

// The first access came through a user share and so arrived after many later ones.
func TestFullRingEarliest(t *testing.T) {
	now := 112.0
	m := New(Options{Clock: func() float64 { return now }})
	for i := 1; i <= 20; i++ {
		name := fmt.Sprintf("disk%d", i)
		m.order = append(m.order, name)
		m.disks[name] = &disk{name: name, typ: "Data", state: "asleep", devs: []uint32{uint32(i)}, asleepAt: 1}
	}
	m.disks["disk2"].state = "awake"
	d := m.disks["disk1"]
	m.acc = make([]attrib.Access, 0, maxAccesses)
	for i := range 330 {
		m.OnAccess(attrib.Access{T: 101 + float64(i)*.001, Disk: true, Dev: 1, Ino: uint64(100 + i), Via: "direct", Proc: attrib.Proc{PID: 10 + i%4, Comm: "backup"}})
	}
	m.OnAccess(attrib.Access{T: 100, Disk: true, Dev: 1, Ino: 55, Via: "fuse", Proc: attrib.Proc{PID: 5, Comm: "player"}})
	m.Observe(nil, map[string]string{"disk1": "awake"})
	before := m.attribute(d, 112, 1, true)
	for i := len(m.acc); i <= maxAccesses; i++ {
		m.OnAccess(attrib.Access{T: 112 + float64(i)*.00015, Dev: 2, Ino: uint64(i + 1), Disk: true, Proc: attrib.Proc{PID: 100}})
	}
	now = 134
	m.housekeep()
	after := m.wakes[0].decoded()
	if after.Trigger.Proc.PID != 5 {
		t.Errorf("before %v after %v", before.Trigger, after.Trigger)
	}
}

// A request that hangs was the first to use the disk.
func TestStalledWinner(t *testing.T) {
	e := newEnv(t, "")
	m := e.m
	e.asleepAll()
	m.o.Defer = 20000000000
	c := attrib.New(attrib.NewProcResolver(t.TempDir(), ""))
	m.SetHolding(c.Holding)
	t0 := e.c.t
	give := func(ev trace.Event) {
		a, _ := c.Feed(ev)
		for _, x := range a {
			m.OnAccess(x)
		}
	}
	give(trace.Event{Kind: trace.KindFuseEnd, T: t0 - 2, TID: 10, Req: 100})
	give(trace.Event{Kind: trace.KindFuseSend, T: t0 - 1, TID: 51, Req: 101, Op: 15})
	give(trace.Event{Kind: trace.KindBlock, T: t0, TID: 10, Dev: dev(9, 1), Comm: "shfs", Bytes: 4096})
	give(trace.Event{Kind: trace.KindBlock, T: t0 + 1, TID: 52, Dev: dev(9, 1), Comm: "later", Bytes: 4096})
	for i := 2; i <= 90; i += 2 {
		e.c.t = t0 + float64(i)
		for _, a := range c.Flush(e.c.t) {
			m.OnAccess(a)
		}
		if i == 14 {
			m.Observe(map[string]Counters{"disk1": {200, 50}}, st("awake", "asleep", "asleep"))
		}
		m.housekeep()
	}
	var at Attribution
	if err := json.Unmarshal(m.wakes[0].Attribution, &at); err != nil {
		t.Fatal(err)
	}
	if at.Trigger == nil || at.Trigger.Proc.Comm != "?" || strings.Contains(at.Summary, "later") {
		t.Error("the second reader was not the first: ", at.Summary)
	}
}

// Two NFS clients in turn on one thread.
func TestClientCard(t *testing.T) {
	e := newEnv(t, "")
	e.asleepAll()
	e.m.Observe(allCtr, st("awake", "asleep", "asleep"))
	e.c.t += 10
	for _, addr := range []string{"192.0.2.7", "192.0.2.8"} {
		e.m.OnAccess(attrib.Access{T: e.c.t, Dev: dev(9, 1), Disk: true, Via: "direct", Proc: attrib.Proc{PID: 900, Comm: "nfsd", Remote: addr}})
		e.c.t += .2
	}
	got := e.m.stateJSON()["disks"].(map[string]diskState)["disk1"].Last.Who
	if !strings.Contains(got, ".8") {
		t.Error(got)
	}
}
