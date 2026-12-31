package monitor

import (
	"testing"

	"spinuptracer/internal/appconf"
)

func TestAppRuns(t *testing.T) {
	e := newEnv(t, "")
	now := e.c.t
	run := func(start, end float64) appconf.Task {
		return appconf.Task{Name: "RefreshLibrary", At: "03:00", Days: 1, Start: start, End: end}
	}
	note := func(r ...appconf.Task) {
		e.m.mu.Lock()
		e.m.noteAppsLocked(map[string][]appconf.Task{"jf": r})
		e.m.mu.Unlock()
	}
	note(run(now-5000, now-4000))
	note(run(now-500, now-400), run(now+5000, now+6000), run(now-10, now-20)) // the app keeps the last run only; the others are nonsense
	note(run(now-500, now-400))
	if r := e.m.apps.runs["jf"]; len(r) != 2 || r[0].Start != now-5000 {
		t.Fatalf("%+v", r)
	}
	for at, want := range map[float64]int{now - 4500: 1, now - 3950: 1, now - 3000: 0, now - 503: 1, now: 0} {
		if got := e.m.runsAtLocked("jf", at); len(got) != want {
			t.Errorf("%v: %v", at-now, got)
		}
	}
	if len(e.m.runsAtLocked("other", now-450)) != 0 {
		t.Error("another container")
	}
}
