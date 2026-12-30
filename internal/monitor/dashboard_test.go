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

func TestWidgetAndMetrics(t *testing.T) {
	e := newEnv(t, "")
	e.m.Tick()
	e.m.mu.Lock()
	e.m.disks["disk1"].state = "asleep"
	e.m.uses.tz = "Europe/London"
	e.m.wakes = []Wake{{ID: 7, T: e.c.t - 3600, Disk: "disk1", Attribution: json.RawMessage(`{"confidence":"high","culprit":{"comm":"secret-program"},"summary":"secret-program read /mnt/disk1/secret"}`)}}
	e.m.mu.Unlock()
	rr := do(e.m, "GET", "/api/widget?hours=48")
	var w Widget
	if err := json.Unmarshal(rr.Body.Bytes(), &w); err != nil || rr.Code != 200 {
		t.Fatal(rr.Code, err)
	}
	if ws := w.Timeline.Disks["disk1"].Wakes; len(ws) != 1 || ws[0] != (TimelineWake{T: ws[0].T}) || strings.Contains(rr.Body.String(), "secret") {
		t.Errorf("a wake-up must have its time only: %+v", ws)
	}
	if w.TZ != "Europe/London" || w.State.Disks["disk1"].State != "asleep" || w.Timeline.To-w.Timeline.From != 48*3600 {
		t.Errorf("%+v", w)
	}
	if do(e.m, "GET", "/api/widget?hours=0").Code != 400 || do(e.m, "POST", "/api/metrics").Code != 405 {
		t.Error("bad requests must be refused")
	}

	e.m.mu.Lock()
	d := e.m.disks["disk1"]
	t0 := e.m.countAt
	for _, s := range []struct {
		dt    float64
		state string
	}{{30, "asleep"}, {30, "awake"}, {3600, "asleep"}, {-50, "asleep"}, {10, "asleep"}, {10, ""}} { // an hour not observed, a clock set back
		d.state = s.state
		t0 += s.dt
		e.m.countLocked(t0)
	}
	slept, seen := d.sleptSecs, d.seenSecs
	e.m.recordWake(d, e.c.t)
	d.state = "awake"
	e.m.lost = 3
	e.m.mu.Unlock()
	if slept != 40 || seen != 70 {
		t.Errorf("slept %v of %v s, want 40 of 70", slept, seen)
	}
	e.m.mu.Lock()
	c, before := d.ctr, d.usedSecs
	e.m.mu.Unlock()
	for range 3 {
		c.Reads++
		e.m.Observe(map[string]Counters{"disk1": c}, nil)
	}
	// and one sample without new reads
	e.m.Observe(map[string]Counters{"disk1": c}, nil)
	if used := d.usedSecs - before; used != 3*sampleSecs {
		t.Errorf("used %v s, want %v", used, 3*sampleSecs)
	}
	rr = do(e.m, "GET", "/api/metrics")
	for _, want := range []string{"# TYPE spinuptracer_disk_asleep gauge\n", "\nspinuptracer_disk_asleep{disk=\"disk1\"} 0\n",
		"spinuptracer_disk_asleep_seconds_total{disk=\"disk1\"} 40\n", "spinuptracer_disk_wakeups_total{disk=\"disk1\"} 1\n", "spinuptracer_disk_used_seconds_total{disk=\"disk1\"} ", "\nspinuptracer_lost_events_total 3\n"} {
		if !strings.Contains(rr.Body.String(), want) {
			t.Errorf("no %q in\n%s", want, rr.Body)
		}
	}
	if strings.Contains(rr.Body.String(), "secret") {
		t.Error("a name in the metrics")
	}
}
