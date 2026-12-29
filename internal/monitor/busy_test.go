package monitor

import (
	"reflect"
	"testing"
)

func TestBusyLog(t *testing.T) {
	dir := t.TempDir()
	e := newEnv(t, dir)
	reads := int64(0)
	run := func(from, to float64, state string, every float64) { // a read every `every` seconds; 0 = none
		for x := from; x < to; x += 2 {
			e.c.t = x
			if every > 0 && int(x-from)%int(every) == 0 {
				reads++
			}
			e.m.Observe(map[string]Counters{"disk1": {Reads: reads}}, map[string]string{"disk1": state})
		}
	}
	const s = 3000000 // start of a 5-minute step
	run(s, s+300, "awake", 0)
	run(s+300, s+600, "awake", 2)   // all the time
	run(s+600, s+900, "awake", 100) // now and then
	run(s+900, s+1000, "awake", 2)  // busy until it sleeps
	run(s+1000, s+1500, "asleep", 0)
	run(s+1500, s+1600, "awake", 0)
	e.c.t = s + 1700 // nothing changes, so Observe is not called
	tl := Timeline(e.m.transitions, nil, e.m.busyLocked(e.c.t), []string{"disk1"}, e.c.t, 1)
	b := tl.Disks["disk1"].Busy
	if b == nil || b.Step != 300 || b.From != float64(int64(tl.From)/300*300) {
		t.Fatalf("busy = %+v", b)
	}
	want := []int{0, 100, 2, 100, -1, 0}
	if got := b.Pct[len(b.Pct)-6:]; !reflect.DeepEqual(got, want) {
		t.Errorf("pct = %v, want %v", got, want)
	}
	if b.Pct[0] != -1 {
		t.Errorf("before the first sample: %v", b.Pct[0])
	}
	// It survives a restart, and the time in between stays unknown.
	must(t, e.m.Save())
	m := New(Options{DataDir: dir, DisksIni: e.ini, Mdstat: e.mdst, SysClassBlock: e.sysfs, Defer: -1, Clock: e.c.now})
	must(t, m.Discover())
	e.c.t = s + 3000
	for i := 0; i < 2; i++ {
		m.Observe(map[string]Counters{"disk1": {Reads: 1}}, map[string]string{"disk1": "awake"})
		e.c.t += 2
	}
	l := m.busyLocked(e.c.t)["disk1"]
	for i, w := range []int{0, 100, 2, 100, -1, 0, -1, -1, -1, -1, 0} {
		if got := l.at(s/300 + int64(i)); got != w {
			t.Errorf("after restart, step %d = %d, want %d", i, got, w)
		}
	}
	// Old values are dropped, a long gap does not grow the log.
	l.set(s/300+busyKeep+2, 7)
	if len(l.Pct) != busyKeep || l.at(s/300+busyKeep+2) != 7 || l.at(s/300) != -1 {
		t.Errorf("kept %d", len(l.Pct))
	}
	l.set(s/300+10*busyKeep, 8)
	if len(l.Pct) != 1 {
		t.Errorf("after a long gap: %d", len(l.Pct))
	}
}
