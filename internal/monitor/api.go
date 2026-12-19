package monitor

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type diskState struct {
	State  string   `json:"state"` // "asleep" | "awake" | "unknown" (not sampled yet)
	Since  *float64 `json:"since"`
	Reads  *int64   `json:"reads"`
	Writes *int64   `json:"writes"`
	Type   string   `json:"type"`
}

func (m *Monitor) stateJSON() map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.clock()
	paused := now < m.pausedUntil
	disks := map[string]diskState{}
	for n, d := range m.disks {
		s := diskState{State: d.state, Type: d.typ}
		if s.State == "" {
			s.State = "unknown"
		} else {
			since := d.since
			s.Since = &since
		}
		if d.hasCtr {
			r, w := d.ctr.Reads, d.ctr.Writes
			s.Reads, s.Writes = &r, &w
		}
		disks[n] = s
	}
	var pu *float64
	if paused {
		pu = &m.pausedUntil
	}
	return map[string]any{
		"now": now, "uptime_s": int64(now - m.started), "paused": paused, "paused_until": pu,
		"trace_ok": m.traceOK, "trace_lag_s": m.traceLag, "fuse_tracepoints": m.fuseTP,
		"events": m.events, "disks": disks, "wakes_total": len(m.wakes), "cpu_s": cpuSeconds(),
	}
}

// intParam reads an optional integer query parameter and enforces lo..hi.
func intParam(q url.Values, name string, def, lo, hi int) (int, error) {
	s := q.Get(name)
	if s == "" {
		return def, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf("%s must be an integer in %d..%d", name, lo, hi)
	}
	return n, nil
}

func (m *Monitor) knownDisk(name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.disks[name]
	return ok
}

// Serve is the whole JSON API, independent of any transport: the daemon's tiny HTTP server and the tests
// both call it. Every input is validated here; query-string parameters only.
func (m *Monitor) Serve(method, p string, q url.Values) (int, []byte) {
	reply := func(code int, v any) (int, []byte) {
		b, err := json.Marshal(v)
		if err != nil {
			return 500, []byte(`{"error":"encoding failed"}`)
		}
		return code, b
	}
	fail := func(code int, format string, a ...any) (int, []byte) {
		return reply(code, map[string]string{"error": fmt.Sprintf(format, a...)})
	}
	p = strings.TrimRight(p, "/")
	var want string
	switch {
	case p == "/api/state", p == "/api/wakes", strings.HasPrefix(p, "/api/wakes/"), p == "/api/stats", p == "/api/notes":
		want = "GET"
	case p == "/api/pause", p == "/api/resume", p == "/api/note":
		want = "POST"
	default:
		return fail(404, "not found")
	}
	if method != want {
		return fail(405, "method not allowed")
	}
	switch {
	case p == "/api/state":
		return reply(200, m.stateJSON())
	case p == "/api/wakes":
		limit, err := intParam(q, "limit", 100, 1, 500)
		if err != nil {
			return fail(400, "%v", err)
		}
		since := 0.0
		if s := q.Get("since"); s != "" {
			since, err = strconv.ParseFloat(s, 64)
			if err != nil || since < 0 || math.IsNaN(since) || math.IsInf(since, 0) {
				return fail(400, "since must be a non-negative number of unix seconds")
			}
		}
		disk := q.Get("disk")
		if disk != "" && !m.knownDisk(disk) {
			return fail(400, "unknown disk %q", disk)
		}
		out := []Wake{}
		m.mu.Lock()
		for i := len(m.wakes) - 1; i >= 0 && len(out) < limit; i-- {
			if x := m.wakes[i]; (disk == "" || x.Disk == disk) && x.T >= since {
				out = append(out, x)
			}
		}
		b, err := json.Marshal(map[string]any{"wakes": out})
		m.mu.Unlock()
		if err != nil {
			return fail(500, "encoding failed")
		}
		return 200, b
	case strings.HasPrefix(p, "/api/wakes/"):
		id, err := strconv.Atoi(strings.TrimPrefix(p, "/api/wakes/"))
		if err != nil || id < 1 {
			return fail(400, "wake id must be a positive integer")
		}
		m.mu.Lock()
		var found *Wake
		for i := len(m.wakes) - 1; i >= 0; i-- {
			if m.wakes[i].ID == id {
				c := m.wakes[i]
				found = &c
				break
			}
		}
		m.mu.Unlock()
		if found == nil {
			return fail(404, "not found")
		}
		return reply(200, found)
	case p == "/api/stats":
		days, err := intParam(q, "days", 7, 1, 90)
		if err != nil {
			return fail(400, "%v", err)
		}
		m.mu.Lock()
		trs := append([]Transition(nil), m.transitions...)
		m.mu.Unlock()
		return reply(200, map[string]any{"stats": ComputeStats(trs, m.clock(), days, m.loc)})
	case p == "/api/notes":
		m.mu.Lock()
		n := m.notes
		if len(n) > 100 {
			n = n[len(n)-100:]
		}
		out := append([]Note{}, n...)
		m.mu.Unlock()
		return reply(200, map[string]any{"notes": out})
	case p == "/api/pause":
		mins, err := intParam(q, "minutes", 60, 1, 720)
		if err != nil {
			return fail(400, "%v", err)
		}
		return reply(200, map[string]any{"paused_until": m.Pause(mins)})
	case p == "/api/resume":
		m.Resume()
		return reply(200, map[string]any{"paused_until": nil})
	default: // /api/note
		mins, err := intParam(q, "minutes", 10, 1, 720)
		if err != nil {
			return fail(400, "%v", err)
		}
		text := q.Get("text")
		if err := checkText(text); err != nil {
			return fail(400, "%v", err)
		}
		m.Note(text, mins)
		return reply(200, map[string]any{"ok": true})
	}
}

func checkText(s string) error {
	if n := utf8.RuneCountInString(s); n < 1 || n > 200 {
		return errors.New("text must be 1..200 characters")
	}
	if !utf8.ValidString(s) {
		return errors.New("text must be valid UTF-8")
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return errors.New("text must not contain control characters")
		}
	}
	return nil
}
