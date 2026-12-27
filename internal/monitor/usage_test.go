package monitor

import (
	"encoding/json"
	"math"
	"regexp"
	"strings"
	"testing"

	"spinuptracer/internal/attrib"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestUsageRatesConstantLoad(t *testing.T) {
	var r usageRing
	// 0.4% of a core and 5 events/s, sampled every 2 s for 3 minutes: the ring keeps only the last 60 s.
	for i := 0; i <= 90; i++ {
		r.add(usageSample{t: 1000 + 2*float64(i), cpu: 0.008 * float64(i), events: int64(10 * i)})
	}
	cpu, ev := r.rates()
	if !near(cpu, 0.4) || !near(ev, 5) {
		t.Errorf("cpu %v%% events %v/s, want 0.4 and 5", cpu, ev)
	}
	if r.n != usageSamples {
		t.Errorf("ring holds %d samples", r.n)
	}
	a := r.s[(r.i+usageSamples-r.n)%usageSamples]
	b, _ := r.newest()
	if b.t-a.t != 60 {
		t.Errorf("window = %v s, want 60", b.t-a.t)
	}
}

func TestUsageRatesShortWindowAfterStart(t *testing.T) {
	var r usageRing
	if c, e := r.rates(); c != 0 || e != 0 {
		t.Error("no samples: no rates")
	}
	r.add(usageSample{t: 100, cpu: 1, events: 0})
	if c, e := r.rates(); c != 0 || e != 0 {
		t.Error("one sample: no rates")
	}
	r.add(usageSample{t: 104, cpu: 1.02, events: 40}) // 4 s window: 0.5% and 10/s
	if c, e := r.rates(); !near(c, 0.5) || !near(e, 10) {
		t.Errorf("rates = %v %v", c, e)
	}
}

func TestUsageCounterResetStartsOver(t *testing.T) {
	var r usageRing
	r.add(usageSample{t: 100, cpu: 5, events: 1000})
	r.add(usageSample{t: 102, cpu: 5.1, events: 1010})
	r.add(usageSample{t: 104, cpu: 0.0, events: 0}) // counters went backwards: no negative rates
	if c, e := r.rates(); c != 0 || e != 0 || r.n != 1 {
		t.Errorf("after reset: %v %v n=%d", c, e, r.n)
	}
	r.add(usageSample{t: 106, cpu: 0.02, events: 20})
	if c, e := r.rates(); !near(c, 1) || !near(e, 10) {
		t.Errorf("after reset: %v %v", c, e)
	}
	r.add(usageSample{t: 106, cpu: 0.03, events: 30}) // same timestamp: ignored history, no division by zero
	if c, _ := r.rates(); math.IsNaN(c) || math.IsInf(c, 0) {
		t.Error("bad rate")
	}
}

func TestParseStatm(t *testing.T) {
	if got := parseStatm("5000 2560 800 10 0 1500 0\n", 4096); got != 10240 {
		t.Errorf("got %d KB, want 10240", got)
	}
	for _, bad := range []string{"", "5000", "a b c", "1 -3"} {
		if got := parseStatm(bad, 4096); got != 0 {
			t.Errorf("%q -> %d", bad, got)
		}
	}
}

func TestStateCarriesResourceFields(t *testing.T) {
	e := newEnv(t, "")
	e.m.SetLostEvents(7)
	for i := 0; i < 4; i++ {
		e.c.t += 2
		e.m.OnAccess(dummyAccess())
		e.m.Tick()
	}
	var st map[string]any
	rr := get(e.m, "/api/state")
	must(t, json.Unmarshal(rr.Body.Bytes(), &st))
	for _, k := range []string{"cpu_pct", "events_per_s", "rss_kb", "lost_events", "cpu_s", "uptime_s"} {
		if _, ok := st[k]; !ok {
			t.Errorf("state lacks %s: %s", k, rr.Body)
		}
	}
	if st["lost_events"].(float64) != 7 {
		t.Errorf("lost_events = %v", st["lost_events"])
	}
	// 3 events in 6 s of the fake clock (the first tick is the starting sample): 0.5/s... the folding in
	// OnAccess may merge identical accesses, so only require a positive rate below the number sent.
	if ev := st["events_per_s"].(float64); ev <= 0 || ev > 2 {
		t.Errorf("events_per_s = %v", ev)
	}
}

func TestTextTracingLine(t *testing.T) {
	e := newEnv(t, "")
	e.m.SetLostEvents(3)
	line := get(e.m, "/api/state?format=text").Body.String()
	tr := line[strings.Index(line, "tracing"):]
	if !regexp.MustCompile(`^tracing  not working  lag 0\.0s  events (\d+(\.\d)?)/s  cpu \d+\.\d% \(60s\)  mem (\d+ MB|\?)  lost 3 \(last [-0-9: ]+\)\n$`).MatchString(tr) {
		t.Errorf("tracing line = %q", tr)
	}
	// Direct formatting: a known state map.
	st := e.m.stateJSON()
	st["events_per_s"], st["cpu_pct"], st["rss_kb"], st["trace_ok"] = 0.4, 0.44, int64(21*1024+300), true
	got := e.m.textState(st)
	if !strings.Contains(got, "tracing  ok  lag 0.0s  events 0.4/s  cpu 0.4% (60s)  mem 21 MB  lost 3") {
		t.Errorf("got %q", got)
	}
	st["events_per_s"] = 5.0
	if got := e.m.textState(st); !strings.Contains(got, "events 5/s") {
		t.Errorf("got %q", got)
	}
}

func dummyAccess() attrib.Access {
	return attrib.Access{T: 1, Dev: dev(9, 1), Disk: true, Via: "direct"}
}
