package monitor

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// mdWork is /proc/mdstat with n reads done by the array on each disk.
func mdWork(action string, running bool, pos, n int) string {
	size := 0
	if running {
		size = 9000
	}
	s := fmt.Sprintf("sbSynced=%d\nmdState=STARTED\nmdResyncAction=%s\nmdResyncSize=9000\nmdResync=%d\nmdResyncPos=%d\n", 1_000_100, action, size, pos)
	for i, kb := range []int{9000, 9000, 4000} {
		s += fmt.Sprintf("rdevSize.%d=%d\nrdevReads.%d=%d\nrdevWrites.%d=0\n", i, kb, i, n, i)
	}
	return s
}

func TestArrayWorkIsNamed(t *testing.T) {
	for action, want := range map[string]string{"check P": "Parity check", "check P Q": "Parity check", "check": "Read check", "recon P": "Parity sync", "recon D1": "Disk rebuild", "clear": ""} {
		if w := parseArrayWork(mdWork(action, true, 5, 1)); w.name != want || w.since != 1_000_100 {
			t.Errorf("%s: %+v", action, w)
		}
		if w := parseArrayWork(mdWork(action, false, 5, 1)); w.name != "" { // paused, or the last one
			t.Errorf("%s, not running: %+v", action, w)
		}
	}
}

func arrayEnv(t *testing.T) (*env, func(action string, running bool, pos, n int, awake string)) {
	e := newEnv(t, "")
	return e, func(action string, running bool, pos, n int, awake string) {
		t.Helper()
		must(t, os.WriteFile(e.mdst, []byte(mdWork(action, running, pos, n)), 0o644))
		ini := iniFixture
		if awake == "asleep" {
			ini = strings.ReplaceAll(ini, `spundown="0"`, `spundown="1"`)
		} else {
			ini = strings.ReplaceAll(ini, `spundown="1"`, `spundown="0"`)
		}
		must(t, os.WriteFile(e.ini, []byte(ini), 0o644))
		must(t, e.m.Sample())
		e.c.t += 2
	}
}

// A parity check wakes the disks: it is the cause, keeps them awake, and a smaller disk is done earlier.
func TestParityCheckIsTheCause(t *testing.T) {
	e, step := arrayEnv(t)
	step("check P", false, 0, 1, "asleep")
	e.c.t = 1_000_100
	step("check P", true, 1, 1, "asleep")
	step("check P", true, 10, 50, "asleep")
	step("check P", true, 20, 90, "awake")
	for i := range 60 {
		e.c.t += 58
		step("check P", true, 30+i*100, 100+i, "awake")
	}
	n := 0
	for _, w := range e.m.wakes {
		if w.Disk == "tank" {
			continue
		}
		n++
		who, _, said := w.words()
		if who != "Parity check" || !strings.HasPrefix(said, "a parity check was running") || w.groupLocked() != "array:Parity check" {
			t.Errorf("%s: %q %q", w.Disk, who, said)
		}
	}
	if n != 3 {
		t.Errorf("%d wakes: %+v", n, e.m.wakes)
	}
	l := e.m.Causes(1, "", 10, false)
	if len(l.Culprits) == 0 || l.Culprits[0].Who != "Parity check" || l.Culprits[0].Type != "array" || l.Culprits[0].AwakePerDisk["disk1"] < .95 {
		t.Fatalf("%+v", l.Culprits)
	}
	if h := e.m.Holders("disk1", 1); len(h.Users) != 1 || h.Users[0].Who != "Parity check" {
		t.Errorf("%+v", h.Users)
	}
	small := e.m.Holders("disk2", 1).Users[0].Spans[0]
	if big := e.m.Holders("disk1", 1).Users[0].Spans[0]; small[1] >= big[1] || small[1] <= small[0] {
		t.Errorf("the smaller disk %v, the others %v", small, big)
	}
}

// The plugin starts, or is updated, in the middle of a check: the time before counts, and the wake-up gets its name.
func TestParityCheckBeforeTheStart(t *testing.T) {
	e, step := arrayEnv(t)
	step("check P", false, 0, 1, "asleep")
	e.c.t = 1_000_100
	step("", false, 0, 1, "asleep") // as an earlier version saw it
	step("", false, 0, 50, "awake")
	if who, _, _ := e.m.wakes[0].words(); who != "" {
		t.Fatalf("%q", who)
	}
	e.c.t = 1_004_000
	step("check P", true, 3000, 100, "awake")
	step("check P", true, 3010, 110, "awake")
	for _, w := range e.m.wakes {
		if who, _, said := w.words(); w.Disk != "tank" && (who != "Parity check" || strings.Contains(said, "no program")) {
			t.Errorf("%s %q %q", w.Disk, who, said)
		}
	}
	if s := e.m.Holders("disk1", 2).Users[0].Spans[0]; s[1]-s[0] < 3800 {
		t.Errorf("%v", s)
	}
}

// A program that came first is the cause, though a check is at work.
func TestProgramBeforeTheCheck(t *testing.T) {
	e, _ := arrayEnv(t)
	d := e.m.disks["disk1"]
	e.m.useAt(d, "array:Parity check", 5000)
	for at, want := range map[float64]string{4990: "", 5000: "Parity check"} {
		if got := e.m.arrayAtLocked(d, fuseAtT(at), 4990, 5001); got != want {
			t.Errorf("%v: %q", at, got)
		}
	}
}

func fuseAtT(t float64) *Attribution {
	a := fuseAt("cat", "backup", nil, "")
	a.Trigger.T = t
	return a
}
