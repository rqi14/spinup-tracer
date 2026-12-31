package monitor

import (
	"encoding/json"
	"strings"
	"testing"

	"spinuptracer/internal/attrib"
)

// A disk that the array driver reads leaves no trace event: whatever was started at that moment is not the cause.
func TestUsedButNotSeen(t *testing.T) {
	m := New(Options{Clock: func() float64 { return 1000 }})
	d := &disk{name: "disk2", typ: "Data", devs: []uint32{9}}
	m.disks["disk2"] = d
	m.order = []string{"disk2"}
	m.execs = []attrib.ExecRec{{T: 995, Exe: "/usr/bin/speedtest"}}
	for used, want := range map[bool]int{true: 0, false: 1} {
		if at := m.attribute(d, 1000, 0, used); len(at.Execs) != want {
			t.Errorf("used %v: %+v", used, at.Execs)
		}
	}
	for tracing, want := range map[bool]string{true: "no program was seen", false: "tracing was not working"} {
		m.SetTraceStatus(tracing, 0, tracing)
		m.wakes = []Wake{{ID: 1, T: 1000, Observed: 1000, Disk: "disk2", HadIO: true, Pending: true}}
		m.pend[1] = 1020
		m.finalizeLocked(1)
		var at Attribution
		if json.Unmarshal(m.wakes[0].Attribution, &at) != nil || !strings.Contains(at.Summary, want) || title(causeOf(m.wakes[0])) != "Cause unknown" {
			t.Errorf("%s", m.wakes[0].Attribution)
		}
	}
}

// A record stays open while a request that used the disk still waits for the next one, but not for ever.
func TestRecordWaitsForTheRequest(t *testing.T) {
	now := 1000.0
	m := New(Options{Clock: func() float64 { return now }})
	m.disks["disk1"] = &disk{name: "disk1", typ: "Data", devs: []uint32{9}}
	m.order = []string{"disk1"}
	held := true
	m.SetHolding(func(match func(uint32, bool) bool) *attrib.Access {
		if held && match(9, false) {
			return &attrib.Access{T: now}
		}
		return nil
	})
	open := func() bool { m.housekeep(); return len(m.pend) == 1 }
	start := func() {
		m.wakes = []Wake{{ID: 1, T: now, Observed: now, Disk: "disk1", Pending: true}}
		m.pend[1] = now + 20
	}
	start()
	if now += 40; !open() {
		t.Error("closed while the request was held")
	}
	if held = false; open() {
		t.Error("open although the request is finished")
	}
	held = true
	start()
	if now += 76; open() {
		t.Error("open for longer than the rings reach")
	}
}

func TestCauseNames(t *testing.T) {
	for _, c := range []struct{ rec, want string }{
		{`{"trigger":{"via":"fuse","who":{"proc":"?"}}}`, "Cause unknown"},
		{`{"trigger":{"via":"kernel","who":{"proc":"btrfs-transacti","kernel":true}}}`, "The system itself"},
		{`{"trigger":{"via":"direct","who":{"proc":"kworker/0:1","container":"evil"}}}`, "Container evil (kworker/0:1)"},
		{`{"trigger":{"via":"fuse","who":{"proc":"tar","container":"backup"}},"clients":[{"proc":"tar","container":"backup"},{"proc":"smbd","remote":"alice@laptop"}]}`, "Container backup (tar)"},
	} {
		if got := title(causeOf(Wake{Attribution: json.RawMessage(c.rec)})); got != c.want {
			t.Errorf("%s: %q, want %q", c.rec, got, c.want)
		}
	}
}

func TestPauseSurvivesAndReplaces(t *testing.T) {
	now := 1000.0
	o := Options{Clock: func() float64 { return now }, DataDir: t.TempDir()}
	m := New(o)
	m.Pause(120)
	m.Pause(30)
	if m.notes[0].T1 != now || m.notes[1].T1 != now+1800 {
		t.Errorf("%+v", m.notes)
	}
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	if now += 60; !New(o).Paused() {
		t.Error("the pause ended with the restart")
	}
	if now += 1800; New(o).Paused() {
		t.Error("still paused")
	}
}

func TestNoSaveWhileThePoolSleeps(t *testing.T) {
	m := New(Options{Clock: func() float64 { return 1 }})
	m.o.DataDir = "/mnt/tank/appdata/spinuptracer"
	m.disks["tank"] = &disk{name: "tank", state: "asleep"}
	if !m.dataDirAsleepLocked() {
		t.Error("would wake the pool")
	}
	if m.disks["tank"].state = "awake"; m.dataDirAsleepLocked() {
		t.Error("the pool is awake")
	}
}
