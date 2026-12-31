package monitor

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"spinuptracer/internal/appconf"
)

type diskState struct {
	State  string   `json:"state"` // "asleep" | "awake" | "unknown" (not sampled yet)
	Since  *float64 `json:"since"`
	Reads  *int64   `json:"reads"`
	Writes *int64   `json:"writes"`
	Type   string   `json:"type"`

	Delay *int64   `json:"delay_s,omitempty"` // Unraid's spin-down delay, 0 = never
	Idle  *float64 `json:"idle_s,omitempty"`  // awake disks: seconds since the last read or write
	Last  *lastUse `json:"last,omitempty"`    // awake disks: the last program that used it
}

func (m *Monitor) stateJSON() map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.clock()
	m.readDelaysLocked(now)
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
		if d.delayKnown {
			v := d.delay
			s.Delay = &v
		}
		if d.state == "awake" {
			io := d.lastIO
			if !d.hasCtr { // the disks of a pool have no counters
				io = max(io, d.last.T)
			}
			if io > 0 {
				v := max(0, now-io)
				s.Idle = &v
			}
			if d.last.T > 0 {
				l := d.last
				l.Who = whoLabel(l.key, m.uses.about[l.key].fullName(l.from))
				l.Programs = programsOf(l.key)
				s.Last = &l
			}
		}
		disks[n] = s
	}
	var pu *float64
	if paused {
		until := m.pausedUntil // a copy: the caller reads it without the lock
		pu = &until
	}
	hist := "" // why the history is not saved
	if m.dataDirErr != nil {
		hist = m.dataDirErr.Error()
	} else if m.saveErr != nil {
		hist = m.saveErr.Error()
	}
	cpuPct, perSec := m.usage.rates()
	return map[string]any{
		"cpu_pct": cpuPct, "events_per_s": perSec, "lost_events": m.lost, "lost_at": m.lostAt, "rss_kb": rssKB(),
		"isolation":     m.o.Isolation, // what could not be given up of root and the disks; "" = nothing is left
		"history_error": hist,
		"history_dir":   m.o.DataDir, // "" = in memory only
		"recorded_from": m.recordedFromLocked(),
		"api_error":     m.o.APIError,
		"now":           now, "uptime_s": int64(now - m.started), "paused": paused, "paused_until": pu,
		"trace_ok": m.traceOK, "trace_lag_s": m.traceLag, "fuse_tracepoints": m.fuseTP,
		"events": m.events, "disks": disks, "wakes_total": len(m.wakes), "cpu_s": cpuSeconds(),
	}
}

// recordedFromLocked: when the first state of a disk was noted.
func (m *Monitor) recordedFromLocked() float64 {
	if len(m.transitions) > 0 {
		return m.transitions[0].T
	}
	return m.started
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

const (
	jsonType = "application/json; charset=utf-8"
	textType = "text/plain; charset=utf-8"
)

// boolParam reads an optional 0/1 query parameter.
func boolParam(q url.Values, name string) (bool, error) {
	switch q.Get(name) {
	case "", "0":
		return false, nil
	case "1":
		return true, nil
	}
	return false, fmt.Errorf("%s must be 0 or 1", name)
}

// sinceParam accepts unix seconds ("1766000000.5") or a duration back from now ("90m", "24h", "7d").
func sinceParam(s string, now float64) (float64, error) {
	if n := len(s); n > 1 && n <= 10 && strings.IndexByte("smhd", s[n-1]) >= 0 && allDigits(s[:n-1]) {
		v, _ := strconv.Atoi(s[:n-1])
		return now - float64(v)*map[byte]float64{'s': 1, 'm': 60, 'h': 3600, 'd': 86400}[s[n-1]], nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, errors.New("since must be unix seconds or a duration such as 90m, 24h, 7d")
	}
	return v, nil
}

// escapeC1 writes the control characters U+007F to U+009F as \u00XX. JSON allows them as they are, but some terminals
// obey them, and "spinuptracer --json" prints names of files and programs.
func escapeC1(b []byte) []byte {
	var out []byte
	last := 0
	for i := 0; i < len(b); i++ {
		n, c := 1, b[i]
		if c == 0xC2 && i+1 < len(b) && b[i+1] >= 0x80 && b[i+1] <= 0x9F {
			n, c = 2, b[i+1]
		} else if c != 0x7F {
			continue
		}
		out = append(append(out, b[last:i]...), fmt.Sprintf("\\u%04x", c)...)
		i += n - 1
		last = i + 1
	}
	if last == 0 {
		return b
	}
	return append(out, b[last:]...)
}

// Serve is the whole API, independent of any transport: the daemon's tiny HTTP server and the tests both call
// it. Every input is validated here; query-string parameters only. JSON is the default; format=text gives the
// compact line-per-record form on the read endpoints. It returns the status, the Content-Type and the body.
func (m *Monitor) Serve(method, p string, q url.Values) (int, string, []byte) {
	reply := func(code int, v any) (int, string, []byte) {
		b, err := json.Marshal(v)
		if err != nil {
			return 500, jsonType, []byte(`{"error":"encoding failed"}`)
		}
		return code, jsonType, escapeC1(b)
	}
	fail := func(code int, format string, a ...any) (int, string, []byte) {
		return reply(code, map[string]string{"error": fmt.Sprintf(format, a...)})
	}
	p = strings.TrimRight(p, "/")
	var want string
	switch {
	case p == "/api/state", p == "/api/wakes", strings.HasPrefix(p, "/api/wakes/"), p == "/api/stats", p == "/api/notes",
		p == "/api/culprits", p == "/api/advice", p == "/api/timeline", p == "/api/summary", p == "/api/widget", p == "/api/metrics", p == "/api/holders", p == "/api/pool-io":
		want = "GET"
	case p == "/api/pause", p == "/api/resume", p == "/api/note":
		want = "POST"
	default:
		return fail(404, "not found")
	}
	if method != want {
		return fail(405, "method not allowed")
	}
	text := false
	switch q.Get("format") {
	case "", "json":
	case "text":
		text = true
	default:
		return fail(400, "format must be json or text")
	}
	verbose, err := boolParam(q, "verbose")
	if err != nil {
		return fail(400, "%v", err)
	}
	// out renders a read endpoint's result as JSON (v) or, with format=text, as the plain-text form.
	out := func(v any, txt func() string) (int, string, []byte) {
		if text {
			return 200, textType, []byte(txt())
		}
		return reply(200, v)
	}
	switch {
	case p == "/api/state":
		st := m.stateJSON()
		return out(st, func() string { return m.textState(st) })
	case p == "/api/wakes":
		limit, err := intParam(q, "limit", 100, 1, 500)
		if err != nil {
			return fail(400, "%v", err)
		}
		since := 0.0
		if s := q.Get("since"); s != "" {
			if since, err = sinceParam(s, m.clock()); err != nil {
				return fail(400, "%v", err)
			}
		}
		disk := q.Get("disk")
		if disk != "" && !m.knownDisk(disk) {
			return fail(400, "unknown disk %q", disk)
		}
		wl, causes := []Wake{}, map[int]string{} // causes: id -> "container:media-server"
		runs := map[int][]appconf.Task{}         // what the app of that container was doing by itself
		m.mu.Lock()
		for i := len(m.wakes) - 1; i >= 0 && len(wl) < limit; i-- {
			if x := &m.wakes[i]; (disk == "" || x.Disk == disk) && x.T >= since {
				wl = append(wl, *x)
				causes[x.ID] = x.groupLocked()
				if c, ok := strings.CutPrefix(causes[x.ID], "container:"); ok {
					if r := m.runsAtLocked(c, x.T); r != nil {
						runs[x.ID] = r
					}
				}
			}
		}
		tasks := m.apps.now // replaced as a whole, never changed
		m.mu.Unlock()
		if text {
			return 200, textType, []byte(m.textWakes(wl, verbose))
		}
		shown := make([]wakeShown, len(wl))
		for i, w := range wl {
			shown[i] = wakeShown{w}
		}
		return reply(200, map[string]any{"wakes": shown, "causes": causes, "runs": runs, "apps": tasks})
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
		return out(wakeShown{*found}, func() string { return m.textWakes([]Wake{*found}, verbose) })
	case p == "/api/stats":
		days, err := intParam(q, "days", 7, 1, 90)
		if err != nil {
			return fail(400, "%v", err)
		}
		m.mu.Lock()
		trs := slices.DeleteFunc(slices.Clone(m.transitions), func(t Transition) bool { return m.disks[t.Disk] == nil }) // removed since
		m.mu.Unlock()
		st := ComputeStats(trs, m.clock(), days, m.loc)
		return out(map[string]any{"stats": st}, func() string { return textStats(st) })
	case p == "/api/culprits":
		days, err := intParam(q, "days", 7, 1, 90)
		if err != nil {
			return fail(400, "%v", err)
		}
		limit, err := intParam(q, "limit", 20, 1, 100)
		if err != nil {
			return fail(400, "%v", err)
		}
		expected, err := boolParam(q, "expected")
		if err != nil {
			return fail(400, "%v", err)
		}
		disk := q.Get("disk")
		if disk != "" && !m.knownDisk(disk) {
			return fail(400, "unknown disk %q", disk)
		}
		cs := m.Causes(days, disk, limit, expected)
		return out(cs, func() string {
			txt := m.textCulprits(cs.Culprits)
			if len(cs.Never) > 0 {
				txt += "set to never spin down, so not counted: " + strings.Join(cs.Never, " ") + "\n"
			}
			return txt
		})
	case p == "/api/advice":
		as := m.Advise()
		return out(as, func() string {
			var b strings.Builder
			if len(as.Fixed) > 0 {
				putf(&b, "Jobs that woke disks (last %d days):\n", adviceDays)
			}
			for _, f := range as.Fixed {
				var ds []string
				for d, n := range f.Woke {
					ds = append(ds, fmt.Sprintf("%s=%d", d, n))
				}
				sortDisks(ds)
				when := f.Schedule + " (cron)"
				if f.Schedule == "" {
					when = "about " + f.At + " (seen)"
				}
				putf(&b, "  %s  %s  days: %d  woke: %s  last: %s\n", when, f.Who, f.Days, strings.Join(ds, " "), m.ts(f.Last))
			}
			for _, a := range as.Advice {
				putf(&b, "- %s\n  %s\n  Downside: %s\n", a.Text, a.How, a.Lose)
			}
			if as.Note != "" {
				putf(&b, "%s\n", as.Note)
			}
			return b.String()
		})
	case p == "/api/summary":
		hours, err := intParam(q, "hours", 24, 1, 720)
		if err != nil {
			return fail(400, "%v", err)
		}
		return reply(200, m.Summary(hours))
	case p == "/api/widget":
		hours, err := intParam(q, "hours", 24, 1, 720)
		if err != nil {
			return fail(400, "%v", err)
		}
		return reply(200, m.Widget(hours))
	case p == "/api/metrics":
		return 200, "text/plain; version=0.0.4; charset=utf-8", m.Metrics()
	case p == "/api/timeline":
		hours, err := intParam(q, "hours", 24, 1, 720)
		if err != nil {
			return fail(400, "%v", err)
		}
		disk := q.Get("disk")
		if disk != "" && !m.knownDisk(disk) {
			return fail(400, "unknown disk %q", disk)
		}
		var names []string
		if disk != "" {
			names = []string{disk}
		}
		tl := m.timeline(names, hours)
		return out(tl, func() string { return m.textTimeline(tl) })
	case p == "/api/holders":
		hours, err := intParam(q, "hours", 24, 1, 720)
		if err != nil {
			return fail(400, "%v", err)
		}
		disk := q.Get("disk")
		if !m.knownDisk(disk) {
			return fail(400, "unknown disk %q", disk)
		}
		return reply(200, m.Holders(disk, hours))
	case p == "/api/pool-io":
		return reply(200, m.PoolIO())
	case p == "/api/notes":
		m.mu.Lock()
		n := m.notes
		if len(n) > 100 {
			n = n[len(n)-100:]
		}
		nl := append([]Note{}, n...)
		m.mu.Unlock()
		return reply(200, map[string]any{"notes": nl})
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
