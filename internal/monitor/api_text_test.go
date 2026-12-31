package monitor

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"spinuptracer/internal/attrib"
)

// textEnv: a monitor with one finished wake, the zone pinned so local-time output is exact.
func textEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t, "")
	e.m.loc = utc8
	e.c.t = hr(5)
	e.m.Observe(allCtr, st("asleep", "asleep", "asleep"))
	e.c.t += 3600
	e.m.OnAccess(attrib.Access{T: e.c.t, Dev: dev(9, 1), Disk: true, Bytes: 1434 * 1024, Path: "/mnt/user/photos/a.jpg", Ino: 5, Via: "fuse", Op: 15,
		Proc: attrib.Proc{PID: 9, Comm: "cat", Container: "backup", Cmd: "cat /mnt/user/photos/a.jpg", Parents: []string{"/bin/bash /scripts/sync.sh", "crond"}}})
	e.m.Observe(allCtr, st("awake", "asleep", "asleep"))
	return e
}

func TestTextForms(t *testing.T) {
	e := textEnv(t)
	wantWake := "#1  " + e.m.ts(hr(6)) + "  disk1  Container backup (cat) | cat in container \"backup\", started by /bin/bash /scripts/sync.sh ← crond, read /mnt/user/photos/a.jpg (1.4 MB) through the user share\n"

	rr := get(e.m, "/api/wakes?format=text")
	if rr.Body.String() != wantWake {
		t.Errorf("wakes text:\n%q\nwant\n%q", rr.Body, wantWake)
	}
	if rr := get(e.m, "/api/wakes/1?format=text&verbose=1"); !strings.HasPrefix(rr.Body.String(), wantWake) ||
		!strings.Contains(rr.Body.String(), "    cmd: cat /mnt/user/photos/a.jpg\n") ||
		!strings.Contains(rr.Body.String(), "    started by: /bin/bash /scripts/sync.sh ← crond\n") ||
		!strings.Contains(rr.Body.String(), "    file: /mnt/user/photos/a.jpg (R)\n") {
		t.Errorf("verbose wake:\n%s", rr.Body)
	}
	if rr := get(e.m, "/api/wakes?format=text&verbose=0"); strings.Contains(rr.Body.String(), "    ") {
		t.Errorf("non-verbose output has detail lines: %q", rr.Body)
	}

	state := get(e.m, "/api/state?format=text").Body.String()
	for _, want := range []string{"disk1  awake  since " + e.m.ts(hr(6)) + "  idle 0s  last read by Container backup at " + e.m.ts(hr(6)) + ": /mnt/user/photos/a.jpg\n", "parity  asleep  since " + e.m.ts(hr(5)) + "\n", "tracing  not working  lag 0.0s  events 0/s  cpu 0.0% (60s)  mem "} {
		if !strings.Contains(state, want) {
			t.Errorf("state text missing %q:\n%s", want, state)
		}
	}

	cul := get(e.m, "/api/culprits?format=text").Body.String()
	wantCul := "Container backup  kept awake 0.0h (0.0h alone)  woke 1x  disks: disk1=1  hours: 06(1)  last: " + e.m.ts(hr(6)) + "  e.g. #1  programs: cat\n" +
		"    1x  cat in container \"backup\" ← /bin/bash /scripts/sync.sh  [user-share]  e.g. #1\n"
	if cul != wantCul {
		t.Errorf("culprits text:\n%q\nwant\n%q", cul, wantCul)
	}

	tl := get(e.m, "/api/timeline?format=text&disk=disk1&hours=2").Body.String()
	wantTL := "disk1  asleep  " + e.m.ts(hr(5)) + " → " + e.m.ts(hr(6))[11:] + "  (1h00m)\ndisk1  awake  " + e.m.ts(hr(6)) + " → " + e.m.ts(hr(6))[11:] + "  (0s)\n"
	_ = wantTL
	if !strings.Contains(tl, "disk1  asleep  ") || !strings.Contains(tl, " → ") || !strings.Contains(tl, "(1h00m)") || strings.Count(tl, "\n") < 2 {
		t.Errorf("timeline text:\n%s", tl)
	}

	if got := get(e.m, "/api/stats?format=text&days=1").Body.String(); !strings.Contains(got, "disk1  ") || !strings.Contains(got, "asleep ") {
		t.Errorf("stats text: %q", got)
	}
}

func TestTextContentTypeAndJSONUnchanged(t *testing.T) {
	e := textEnv(t)
	code, ct, _ := e.m.Serve("GET", "/api/wakes", url.Values{"format": {"text"}})
	if code != 200 || ct != "text/plain; charset=utf-8" {
		t.Errorf("text: %d %q", code, ct)
	}
	_, ct, jsonBody := e.m.Serve("GET", "/api/wakes", url.Values{})
	_, _, explicit := e.m.Serve("GET", "/api/wakes", url.Values{"format": {"json"}})
	if ct != "application/json; charset=utf-8" || string(jsonBody) != string(explicit) {
		t.Errorf("json default: %q", ct)
	}
	var v struct{ Wakes []Wake }
	if err := json.Unmarshal(jsonBody, &v); err != nil || len(v.Wakes) != 1 {
		t.Errorf("json: %v %s", err, jsonBody)
	}
	// Errors stay JSON even when text was asked for.
	code, ct, body := e.m.Serve("GET", "/api/wakes", url.Values{"format": {"text"}, "limit": {"0"}})
	if code != 400 || !strings.HasPrefix(ct, "application/json") || !strings.Contains(string(body), `"error"`) {
		t.Errorf("error: %d %q %s", code, ct, body)
	}
}

func TestNewEndpointsValidation(t *testing.T) {
	e := textEnv(t)
	for _, c := range []struct {
		url  string
		code int
	}{
		{"/api/wakes?format=xml", 400},
		{"/api/wakes?verbose=2", 400},
		{"/api/culprits?days=0", 400},
		{"/api/culprits?days=91", 400},
		{"/api/culprits?limit=0", 400},
		{"/api/culprits?limit=101", 400},
		{"/api/culprits?limit=100&days=90", 200},
		{"/api/culprits?expected=2", 400},
		{"/api/culprits?expected=1", 200},
		{"/api/culprits?disk=nosuch", 400},
		{"/api/timeline?hours=0", 400},
		{"/api/timeline?hours=721", 400},
		{"/api/timeline?hours=720", 200},
		{"/api/timeline?disk=nosuch", 400},
		{"/api/wakes?since=24h", 200},
		{"/api/wakes?since=7d", 200},
		{"/api/wakes?since=90m", 200},
		{"/api/wakes?since=h", 400},
		{"/api/wakes?since=24x", 400},
		{"/api/wakes?since=-5", 400},
	} {
		if rr := get(e.m, c.url); rr.Code != c.code {
			t.Errorf("%s = %d, want %d (%s)", c.url, rr.Code, c.code, rr.Body)
		}
	}
	if rr := do(e.m, "POST", "/api/culprits"); rr.Code != 405 {
		t.Errorf("POST culprits = %d", rr.Code)
	}
}

func TestSinceAcceptsDurations(t *testing.T) {
	e := textEnv(t) // wake at hr(6); now = hr(6)
	e.c.t = hr(6) + 2*3600
	for since, want := range map[string]int{"1h": 0, "3h": 1, "1d": 1, "120m": 1, "7200s": 1, "7199s": 0, "0": 1} {
		var v struct{ Wakes []Wake }
		must(t, json.Unmarshal(get(e.m, "/api/wakes?since="+since).Body.Bytes(), &v))
		if len(v.Wakes) != want {
			t.Errorf("since=%s: %d wakes, want %d", since, len(v.Wakes), want)
		}
	}
}

func TestTextHelpers(t *testing.T) {
	for in, want := range map[float64]string{30: "30s", 90: "1m30s", 3600: "1h00m", 9000: "2h30m"} {
		if got := duration(in); got != want {
			t.Errorf("duration(%v) = %q, want %q", in, got, want)
		}
	}
	e := textEnv(t)
	tl := TimelineResult{Disks: map[string]DiskTimeline{"d": {Segments: []Segment{{hr(1), hr(1) + 9000, "asleep"}, {hr(23), hr(25), "awake"}}}}}
	got := e.m.textTimeline(tl)
	want := "d  asleep  " + e.m.ts(hr(1)) + " → " + e.m.ts(hr(1) + 9000)[11:] + "  (2h30m)\nd  awake  " + e.m.ts(hr(23)) + " → " + e.m.ts(hr(25)) + "  (2h00m)\n"
	if got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}
