package monitor

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSummary(t *testing.T) {
	e := newEnv(t, "")
	e.m.Tick()
	now := e.c.t
	e.m.mu.Lock()
	e.m.order = []string{"disk1", "disk2"}
	e.m.disks["disk1"].state, e.m.disks["disk2"].state = "awake", "asleep"
	e.m.transitions = []Transition{
		{T: now - 20*86400, Disk: "disk1", To: "asleep", Base: true},
		{T: now - 6*3600, Disk: "disk1", To: "awake"},
		{T: now - 20*86400, Disk: "disk2", To: "asleep", Base: true},
	}
	e.m.wakes = []Wake{{ID: 1, T: now - 6*3600, Disk: "disk1"}, {ID: 2, T: now - 3*86400, Disk: "disk1"}}
	e.m.mu.Unlock()
	s := e.m.Summary(24)
	b, _ := json.Marshal(s)
	for _, want := range []string{`"asleep_pct":88,"usual_pct":100,"change_pp":-12,"wakes":1,"disks_asleep":1,"disks_awake":1,"disks_total":2`,
		`{"name":"disk1","state":"awake","asleep_pct":75,"slept_h":18,"wakes":1,"text":"awake, slept 75%"}`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("no %s in %s", want, b)
		}
	}
	if s.LastWake == nil {
		t.Error("no last_wake")
	}

	// Nothing known: null, not 0 %.
	e.m.mu.Lock()
	e.m.transitions, e.m.wakes, e.m.disks["disk1"].state = nil, nil, ""
	e.m.mu.Unlock()
	b, _ = json.Marshal(e.m.Summary(24))
	for _, want := range []string{`"asleep_pct":null,"usual_pct":null,"change_pp":null,"wakes":0`, `"last_wake":null`, `"state":"unknown"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("no %s in %s", want, b)
		}
	}
	for url, code := range map[string]int{"/api/summary": 200, "/api/summary?hours=0": 400, "/api/summary?hours=721": 400} {
		if rr := do(e.m, "GET", url); rr.Code != code {
			t.Errorf("%s = %d", url, rr.Code)
		}
	}
}
