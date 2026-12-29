package monitor

import (
	"encoding/json"
	"math/rand"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"spinuptracer/internal/attrib"
)

const minute = 60.0

// adviceEnv is a server with ten days of recorded uses. put adds a use of some minutes, and settle works out the
// matching history of the disks.
func adviceEnv(t *testing.T) (e *env, put func(day, hour, mins float64, key string, disks ...string), settle func()) {
	e = newEnv(t, t.TempDir())
	e.m.loc = utc8
	e.c.t = day0 + 11*86400
	e.m.uses.from = day0
	e.m.o.CronLines = func() []string {
		return []string{"0 0 31 2 * /boot/copy.sh", "0 0 31 2 * bash /boot/s", "0 0 31 2 * bash /boot/u"}
	} // so that copy.sh is a script of the user
	must(t, os.WriteFile(e.ini, []byte(strings.ReplaceAll(iniFixture, "type=", "spindownDelay=\"30\"\ntype=")), 0o644))
	put = func(day, hour, mins float64, key string, disks ...string) {
		for _, d := range disks {
			a := int64(day0 + day*86400 + hour*3600)
			if e.m.uses.spans[d] == nil {
				e.m.uses.spans[d] = map[string][]span{}
			}
			e.m.uses.spans[d][key] = append(e.m.uses.spans[d][key], span{a, a + int64(mins*minute)})
		}
	}
	settle = func() {
		e.m.transitions = nil
		for d, by := range e.m.uses.spans {
			var us []use
			for k, s := range by {
				for _, v := range s {
					us = append(us, use{d, k, float64(v[0]), float64(v[1])})
				}
			}
			sort.Slice(us, func(i, j int) bool { return us[i].a < us[j].a })
			until := 0.0
			for _, u := range us {
				if u.a > until {
					if until > 0 {
						e.m.transitions = append(e.m.transitions, Transition{T: until, Disk: d, To: "asleep"})
					}
					e.m.transitions = append(e.m.transitions, Transition{T: u.a, Disk: d, To: "awake"})
				}
				until = max(until, u.b+1800)
			}
			e.m.transitions = append(e.m.transitions, Transition{T: until, Disk: d, To: "asleep"})
		}
	}
	return e, put, settle
}

func has(as []Advice, id string) *Advice {
	for i := range as {
		if strings.HasPrefix(as[i].ID, id) {
			return &as[i]
		}
	}
	return nil
}

func TestReplayCountsWakeups(t *testing.T) {
	d := map[string]float64{"x": 1800, "y": 600}
	n := replay([]use{{"x", "b", 5000, 5010}, {"x", "a", 0, 4000}, {"x", "a", 100, 200}, {"x", "c", 6811, 6811}, {"y", "a", 0, 10}, {"y", "a", 700, 710}}, d)
	if n["x"] != 2 || n["y"] != 2 {
		t.Error(n)
	}
}

func TestAdviceJobsOneAfterTheOther(t *testing.T) {
	e, put, settle := adviceEnv(t)
	for d := 0.0; d < 10; d++ {
		put(d, 3.1+d/100, 5, "container:media", "disk1", "disk2")
		put(d, 4.5, 5, "container:photos", "disk1")
	}
	settle()
	a := has(e.m.advise().Advice, "together")
	if a == nil || !strings.Contains(a.Text, "media (container) starts at about 03:0") || !strings.Contains(a.Text, "uses disk1 and disk2") ||
		!strings.Contains(a.Text, "photos (container) starts at about 04:30 and uses disk1") || a.Saves < 6 || a.Saves > 7 {
		t.Fatalf("%+v", a)
	}
}

// What counts are the disks a job uses, not the one it was seen to wake.
func TestAdviceMovingAJobMustNotCostElsewhere(t *testing.T) {
	e, put, settle := adviceEnv(t)
	for d := 0.0; d < 10; d++ {
		put(d, 3, 5, "container:a", "disk1", "disk2")
		put(d, 3.1, 5, "container:c", "disk2") // a goes with c already
		put(d, 4.5, 5, "container:b", "disk1")
		put(d, 4.6, 5, "container:x", "parity")
		put(d, 3.05, 5, "container:b2", "parity") // b and b2 are no help to each other
	}
	settle()
	as := e.m.advise().Advice
	for _, a := range as {
		if strings.HasPrefix(a.ID, "together") && a.Saves > 14.1 {
			t.Errorf("counted twice: %+v", a)
		}
	}
	// different disks: nothing in common, nothing to gain
	e, put, settle = adviceEnv(t)
	for d := 0.0; d < 10; d++ {
		put(d, 3, 5, "container:a", "disk1")
		put(d, 4.5, 5, "container:b", "disk2")
	}
	settle()
	if as := e.m.advise().Advice; has(as, "together") != nil {
		t.Errorf("%+v", as)
	}
	// moving a to b saves disk1 but a then wakes disk2 alone, and moving b to a makes b wake disk2 once more
	us := []use{}
	for d := 0.0; d < 10; d++ {
		at := d * 86400
		us = append(us, use{"disk1", "a", at, at}, use{"disk2", "a", at, at}, use{"disk2", "c", at + 60, at + 60}, use{"disk1", "b", at + 7200, at + 7200}, use{"disk2", "b", at + 7200, at + 7200}, use{"disk2", "e", at + 7260, at + 7260})
	}
	delay := map[string]float64{"disk1": 1800, "disk2": 1800}
	var r run
	for i, u := range us[:6] {
		if u.key == "a" {
			r.uses = append(r.uses, i)
		}
	}
	if x := total(us, delay) - total(move(us, r, 7200), delay); x != 1 { // disk1 once less; disk2 still wakes for c
		t.Errorf("saved %d", x)
	}
}

func TestAdviceScriptThatCanWait(t *testing.T) {
	e, put, settle := adviceEnv(t)
	for d := 0.0; d < 10; d++ {
		put(d, 2.8, 5, "script:copy.sh", "disk2")
		if d < 7 {
			put(d, 8+d*1.7, 5, "program:smbd", "disk2")
		}
	}
	settle()
	a := has(e.m.advise().Advice, "wait:")
	if a == nil || !strings.Contains(a.Text, "On 7 of 10 days within 20 hours something else had it awake") || !strings.HasSuffix(a.How, "spinuptracer wait disk2 --max 20h") {
		t.Fatalf("%+v", a)
	}
}

func TestAdviceWaitNeedsAllDisksAtOnce(t *testing.T) {
	// two disks, which other programs use at different times: waiting for one would only wake the other
	e, put, settle := adviceEnv(t)
	for d := 0.0; d < 10; d++ {
		put(d, 2.8, 5, "script:copy.sh", "disk1", "disk2")
		put(d, 9+d/2, 5, "program:smbd", "disk1")
		put(d, 15+d/2, 5, "program:smbd", "disk2")
	}
	settle()
	if a := has(e.m.advise().Advice, "wait:"); a != nil {
		t.Errorf("%+v", a)
	}
	// now both at once on most days
	e, put, settle = adviceEnv(t)
	for d := 0.0; d < 10; d++ {
		put(d, 2.8, 5, "script:copy.sh", "disk1", "disk2")
		put(d, 9+d/2, 5, "program:smbd", "disk1")
		put(d, 9.2+d/2, 5, "container:photos", "disk2")
	}
	settle()
	a := has(e.m.advise().Advice, "wait:")
	if a == nil || !strings.HasSuffix(a.How, "spinuptracer wait disk1 disk2 --max 20h") || !strings.Contains(a.Text, "had them all awake at the same time") || a.Saves < 12 {
		t.Errorf("%+v", a)
	}
}

// The other disk was awake already whenever the job ran, so that no wake-up tells it was needed.
func TestAdviceKnowsDisksThatWereAwake(t *testing.T) {
	e, put, settle := adviceEnv(t)
	for d := 0.0; d < 10; d++ {
		put(d, 2, 60, "program:download", "disk1")
		put(d, 2.8, 5, "script:copy.sh", "disk1", "disk2")
		put(d, 9+d/2, 5, "program:smbd", "disk1", "disk2")
	}
	settle()
	a := has(e.m.advise().Advice, "wait:")
	if a == nil || !strings.HasSuffix(a.How, "wait disk1 disk2 --max 20h") {
		t.Errorf("%+v", a)
	}
}

func TestAdviceNeedsRecordsThatFit(t *testing.T) {
	for _, c := range []string{"short", "wrong", "never"} {
		e, put, settle := adviceEnv(t)
		for d := 0.0; d < 10; d++ {
			put(d, 2.8, 5, "script:copy.sh", "disk1")
			put(d, 9+d/2, 5, "program:smbd", "disk1")
		}
		settle()
		if has(e.m.advise().Advice, "wait:") == nil {
			t.Fatal("no suggestion to begin with")
		}
		switch c {
		case "short": // recorded for less than the days needed
			e.m.uses.from = e.c.t - 4*86400
		case "wrong": // the disk woke far more often than the records explain
			for i := 0.0; i < 30; i++ {
				e.m.transitions = append(e.m.transitions, Transition{T: day0 + i*20000, Disk: "disk1", To: "awake"})
			}
		case "never":
			must(t, os.WriteFile(e.ini, []byte(strings.ReplaceAll(iniFixture, "type=", "spindownDelay=\"0\"\ntype=")), 0o644))
			e.m.uses.delays = 0
		}
		if as := e.m.advise(); len(as.Advice) != 0 || c == "short" && as.Days > 4.01 {
			t.Errorf("%s: %+v", c, as)
		}
	}
}

func TestAdviceSmallWrites(t *testing.T) {
	e, _, _ := adviceEnv(t)
	id := 0
	add := func(day, hour float64, p attrib.Proc) {
		id++
		at := &Attribution{Trigger: &attrib.Access{Via: "kernel", Write: true, Proc: attrib.Proc{Comm: "kworker/1:1", Kernel: true}},
			Clients: []Client{{Proc: p.Comm}}, Dirtiers: []Client{{Proc: p.Comm, Container: p.Container, Parents: p.Parents, Via: "direct"}}}
		w := wakeAt(id, day0+day*86400+hour*3600, "parity", nil)
		w.Attribution, _ = json.Marshal(at)
		e.m.wakes = append(e.m.wakes, w)
	}
	for d := 1.0; d <= 6; d++ {
		add(d, 5+d*2.3, attrib.Proc{Comm: "app", Container: "notes"})
		add(d-1, 1, attrib.Proc{Comm: "old", Container: "gone"})
		add(d-1, 2, attrib.Proc{Comm: "old", Container: "gone"})
		for i := 0.0; i < 3; i++ {
			add(d, 10+i, attrib.Proc{Comm: "cat", Cmd: "cat", Parents: []string{"bash -c cat >/mnt/disk1/x", "sshd-session: root@notty"}})
		}
		add(d, 3.6, attrib.Proc{Comm: "rsync", Parents: []string{"/usr/local/emhttp/plugins/ca.mover.tuning/age_mover start"}})
	}
	e.c.t = day0 + 9.5*86400 // "gone" was last seen on day 5
	a := has(e.m.advise().Advice, "writes:")
	if a == nil || !strings.Contains(a.Text, "notes (container)") || !strings.Contains(a.How, "directly") {
		t.Errorf("%+v", a)
	}
}

func TestAdviceLongerDelay(t *testing.T) {
	var segs []Segment
	at := 0.0
	for i := 0; i < 10; i++ { // asleep 10 minutes, or 5 hours
		l := 600.0
		if i%2 == 0 {
			l = 18000
		}
		segs = append(segs, Segment{at, at + 3600, "awake"}, Segment{at + 3600, at + 3600 + l, "asleep"})
		at += 3600 + l
	}
	segs = append(segs, Segment{at, at + 1, "awake"})
	a := longerDelay("disk1", segs, 1800, 1)
	if a == nil || a.Saves != 5 || !strings.Contains(a.Text, "delay of 45 instead of 30") {
		t.Errorf("%+v", a)
	}
	for i := range segs { // only long sleeps: nothing to gain
		if segs[i].State == "asleep" && segs[i].T1-segs[i].T0 < 18000 {
			segs[i].State = "awake"
		}
	}
	if a := longerDelay("disk1", segs, 1800, 1); a != nil {
		t.Errorf("%+v", a)
	}
}

// Use at random times must not be taken for a job with a time.
func TestAdviceNoPatternInRandomUse(t *testing.T) {
	rnd, found := rand.New(rand.NewSource(1)), 0
	for n := 0; n < 200; n++ {
		var evs []useEvent
		for i := 0; i < 3+n%38; i++ {
			evs = append(evs, useEvent{day0 + rnd.Float64()*14*86400, "x"})
		}
		if len(dailyJobs(evs, 14, utc8)) > 0 {
			found++
		}
	}
	if found > 8 {
		t.Errorf("%d of 200 random histories looked like a daily job", found)
	}
}

// Neither may a server used at random lead to a suggestion about jobs.
func TestAdviceQuietOnRandomHistory(t *testing.T) {
	found := 0
	for n := 0; n < 100; n++ {
		rnd := rand.New(rand.NewSource(int64(n)))
		e, put, settle := adviceEnv(t)
		for _, k := range []string{"container:a", "container:b", "script:c", "program:d"} {
			for i := 0; i < 4+rnd.Intn(25); i++ {
				put(0, rnd.Float64()*240, 5, k, []string{"disk1", "disk2"}[rnd.Intn(2)])
			}
		}
		settle()
		as := e.m.advise().Advice
		if has(as, "together") != nil || has(as, "wait") != nil {
			found++
		}
	}
	if found > 3 {
		t.Errorf("%d of 100", found)
	}
}

// A big server: 40 programs with 14 days of uses, 15 of them daily jobs.
func BenchmarkAdvise(b *testing.B) {
	t := &testing.T{}
	e, put, settle := adviceEnv(t)
	e.c.t = day0 + 14.5*86400
	rnd := rand.New(rand.NewSource(1))
	disks := []string{"disk1", "disk2", "parity"}
	for d := 0.0; d < 14; d++ {
		for j := 0; j < 15; j++ {
			put(d, float64(j)/2, 5, "script:"+string(rune('a'+j)), disks[j%3], disks[(j+1)%3])
		}
		for k := 0; k < 40; k++ {
			for i := 0; i < 80; i++ {
				put(d, float64(i)*0.3+rnd.Float64()/10, 1, "container:"+string(rune('A'+k)), disks[rnd.Intn(3)])
			}
		}
	}
	settle()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		e.m.advise()
	}
}

// Joining the uses of the other programs must not change what a replay counts.
func TestJoinedCountsTheSame(t *testing.T) {
	delay := map[string]float64{"disk1": 1800, "disk2": 900}
	for n := 0; n < 200; n++ {
		rnd := rand.New(rand.NewSource(int64(n)))
		var us []use
		for i := 0; i < 5+rnd.Intn(200); i++ {
			a := rnd.Float64() * 5 * 86400
			us = append(us, use{[]string{"disk1", "disk2"}[rnd.Intn(2)], []string{"script:j", "container:a", "container:b", systemKey, "unknown:"}[rnd.Intn(5)], a, a + rnd.Float64()*4000})
		}
		sort.Slice(us, func(i, j int) bool { return us[i].a < us[j].a })
		js := joined(us, map[string][]float64{"script:j": {1}}, delay)
		a, b := replay(us, delay), replay(js, delay)
		if a["disk1"] != b["disk1"] || a["disk2"] != b["disk2"] || len(js) > len(us) {
			t.Fatalf("%d: %v %v", n, a, b)
		}
	}
}

// simulate is a second, plain model to check the suggestions against: a clock, disks that fall asleep, and one script
// that waits as the command does. It returns the number of wake-ups.
func simulate(others []use, runs [][]use, wait []string, delay float64) (n int) {
	const step = 20.0
	last := map[string]float64{"disk1": -1e9, "disk2": -1e9, "parity": -1e9}
	type pending struct {
		at   float64
		uses []use
	}
	var active []use
	var queue []pending
	for _, r := range runs {
		queue = append(queue, pending{r[0].a, r})
	}
	oi := 0
	for t := day0; t < day0+12*86400; t += step {
		for ; oi < len(others) && others[oi].a <= t; oi++ {
			active = append(active, others[oi])
		}
		keep := active[:0]
		for _, u := range active {
			if u.a <= t {
				if t-last[u.disk] > delay {
					n++
				}
				last[u.disk] = t
			}
			if u.b > t {
				keep = append(keep, u)
			}
		}
		active = keep
		for len(queue) > 0 && queue[0].at <= t {
			q, all := queue[0], true
			for _, d := range wait {
				all = all && t-last[d] <= delay
			}
			if !all && t < q.at+waitMax {
				break
			}
			for _, u := range q.uses {
				active = append(active, use{u.disk, u.key, u.a + t - q.at, u.b + t - q.at})
			}
			queue = queue[1:]
		}
	}
	return n
}

func TestAdviceComesTrue(t *testing.T) {
	waits, moves := 0, 0
	for n := 0; n < 60; n++ {
		rnd := rand.New(rand.NewSource(int64(n)))
		e, put, settle := adviceEnv(t)
		// each job has its hour and its disks; people use the server in the evening
		sets := [][]string{{"disk1"}, {"disk2"}, {"disk1", "disk2"}, {"disk1", "parity"}, {"disk1", "disk2", "parity"}}
		keys := []string{"script:s", "container:a", "container:b", "script:u"}
		hours := []float64{1 + rnd.Float64()*2, 3 + rnd.Float64()*2, 3 + rnd.Float64()*4, 6 + rnd.Float64()*3}
		for i, k := range keys {
			ds := sets[rnd.Intn(len(sets))]
			for d := 0.0; d < 10; d++ {
				put(d, hours[i]+rnd.Float64()/30, 1+rnd.Float64()*50, k, ds...)
			}
		}
		for d := 0.0; d < 11; d++ {
			for i := rnd.Intn(4); i > 0; i-- {
				put(d, 12+rnd.Float64()*11, rnd.Float64()*90, "program:smbd", sets[rnd.Intn(len(sets))]...)
			}
		}
		settle()
		// what was recorded, apart from one job
		split := func(key string) (others []use, runs [][]use) {
			byDay := map[int][]use{}
			for d, by := range e.m.uses.spans {
				for k, s := range by {
					for _, v := range s {
						u := use{d, k, float64(v[0]), float64(v[1])}
						if k == key {
							byDay[int((u.a-day0)/86400)] = append(byDay[int((u.a-day0)/86400)], u)
						} else {
							others = append(others, u)
						}
					}
				}
			}
			sort.Slice(others, func(i, j int) bool { return others[i].a < others[j].a })
			for d := 0; d < 11; d++ {
				if len(byDay[d]) > 0 {
					runs = append(runs, byDay[d])
				}
			}
			return others, runs
		}
		as := e.m.advise()
		weeks := as.Days / 7
		if a := has(as.Advice, "wait:"); a != nil {
			waits++
			key := strings.TrimPrefix(a.ID, "wait:")
			f := strings.Fields(a.How[strings.Index(a.How, "tracer wait ")+12:])
			others, runs := split(key)
			got := simulate(others, runs, nil, 1800) - simulate(others, runs, f[:len(f)-2], 1800)
			if d := float64(got) - a.Saves*weeks; d < -2 || d > 2 {
				t.Errorf("%d: %s: said %.1f, came to %d\n%s\n%s", n, a.ID, a.Saves*weeks, got, a.Text, a.How)
			}
		}
		if a := has(as.Advice, "together:"); a != nil {
			moves++
			p := strings.SplitN(strings.TrimPrefix(a.ID, "together:"), ":", 3) // type, name, the ones to move
			to := p[0] + ":" + p[1]
			_, runs := split(to)
			var before, after []use
			for _, k := range append([]string{"program:smbd"}, keys...) {
				_, rs := split(k)
				for _, r := range rs {
					for _, u := range r {
						before = append(before, u)
						if strings.Contains(","+p[2]+",", ","+groupLabel(k)+",") {
							by := runs[int((u.a-day0)/86400)][0].a - r[0].a
							u.a, u.b = u.a+by, u.b+by
						}
						after = append(after, u)
					}
				}
			}
			for _, l := range [][]use{before, after} {
				sort.Slice(l, func(i, j int) bool { return l[i].a < l[j].a })
			}
			got := simulate(before, nil, nil, 1800) - simulate(after, nil, nil, 1800)
			if d := float64(got) - a.Saves*weeks; d < -2 || d > 2 {
				t.Errorf("%d: %s: said %.1f, came to %d\n%s\n%s", n, a.ID, a.Saves*weeks, got, a.Text, a.How)
			}
		}
	}
	t.Logf("checked %d waits, %d moves", waits, moves)
	if waits < 10 || moves < 10 {
		t.Errorf("only %d waits and %d moves were checked", waits, moves)
	}
}

func TestAdviseIsKeptForTenMinutes(t *testing.T) {
	e, _, _ := adviceEnv(t)
	a := e.m.Advise().Days
	e.c.t += 300
	if b := e.m.Advise().Days; b != a {
		t.Error("worked out again after 5 minutes")
	}
	e.c.t += 301
	if b := e.m.Advise().Days; b == a {
		t.Error("not worked out again after 10 minutes")
	}
}

func TestFixedJobs(t *testing.T) {
	e, _, _ := adviceEnv(t)
	e.m.uses.from = e.c.t // recorded since just now: the list does not need it
	id := 0
	add := func(day, hour float64, disk, container string, expected bool) {
		id++
		w := wakeAt(id, day0+day*86400+hour*3600, disk, &Attribution{Trigger: &attrib.Access{Via: "direct", Proc: attrib.Proc{Comm: "x", Container: container}}, Clients: []Client{{Proc: "x", Container: container}}})
		w.Expected = expected
		e.m.wakes = append(e.m.wakes, w)
	}
	for d := 0.0; d < 8; d++ {
		if d < 4 {
			add(d, -0.05+d/60, "disk1", "midnight", false) // 23:57 to 00:00
		}
		add(d, 2.84+d/100, "disk2", "backup", false)
		if d > 4 {
			add(d, 2.85+d/100, "parity", "backup", false)
		}
		add(d, 3+d*2.3, "disk1", "people", false)
		add(d, 21, "disk1", "marked", true)
	}
	sort.Slice(e.m.wakes, func(i, j int) bool { return e.m.wakes[i].T < e.m.wakes[j].T })
	f := e.m.advise().Fixed
	if len(f) != 2 || f[0].Who != "backup (container)" || f[0].At != "02:50" || f[0].Woke["disk2"] != 8 || f[0].Woke["parity"] != 3 || f[0].Days != 8 || f[1].Who != "midnight (container)" || f[1].At != "23:57" || f[1].Woke["disk1"] != 4 {
		t.Errorf("%+v", f)
	}
	_, _, body := e.m.Serve("GET", "/api/advice", map[string][]string{"format": {"text"}})
	if !strings.Contains(string(body), "about 02:50 (seen)  backup (container)  days: 8  woke: disk2=8 parity=3  last: ") {
		t.Errorf("%s", body)
	}
}

// Only a script of the user, that runs once a day, can wait.
func TestAdviceWaitNotForEveryScript(t *testing.T) {
	for key, want := range map[string]bool{"script:copy.sh": true, "script:mover": false, "script:trim.sh": false, "plugin:some.mover": false, "container:x": false, "twice": false} {
		e, put, settle := adviceEnv(t)
		e.m.o.CronLines = func() []string {
			return []string{"40 3 * * * /usr/local/sbin/mover &> /dev/null", "0 3 * * * /boot/copy.sh", "30 4 * * * /etc/cron.daily/trim.sh"}
		}
		k := key
		if key == "twice" {
			k = "script:copy.sh"
		}
		for d := 0.0; d < 10; d++ {
			put(d, 2.8, 5, k, "disk1")
			if key == "twice" {
				put(d, 5.8, 5, k, "disk1")
			}
			put(d, 9+d/2, 5, "program:smbd", "disk1")
		}
		settle()
		if a := has(e.m.advise().Advice, "wait:"); (a != nil) != want {
			t.Errorf("%s: %+v", key, a)
		}
	}
}

// Hundreds of jobs must not keep the daemon busy.
func TestAdviceManyJobs(t *testing.T) {
	e, put, settle := adviceEnv(t)
	for j := 0; j < 250; j++ {
		for d := 0.0; d < 10; d++ {
			put(d, 1+float64(j)/50, 2, "container:"+strconv.Itoa(j), "disk1", "disk2")
		}
	}
	settle()
	t0 := time.Now()
	e.m.advise()
	if d := time.Since(t0); d > 3*time.Second {
		t.Errorf("took %v", d)
	}
}
