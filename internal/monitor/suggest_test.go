package monitor

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"spinuptracer/internal/attrib"
)

// idleEnv is adviceEnv with the amounts moved: next to nothing in the 5 minutes of a use, and nothing else.
func idleEnv(t *testing.T) (e *env, put func(day, hour, mins float64, key string, disks ...string), settle func()) {
	e, put, old := adviceEnv(t)
	e.m.o.VarIni = filepath.Join(e.dir, "var.ini")
	e.vars(t, "30", "auto")
	return e, put, func() {
		old()
		for _, d := range e.m.order {
			l := &BusyLog{}
			for s := int64(day0) / busyStep; s < int64(e.c.t)/busyStep; s++ {
				l.set(s, 0)
			}
			for _, s := range e.m.uses.spans[d] {
				for _, v := range s {
					for x := v[0] / busyStep; x <= v[1]/busyStep && x < int64(e.c.t)/busyStep; x++ {
						l.set(x, 20)
					}
				}
			}
			e.m.moved[d] = l
		}
	}
}

func (e *env) vars(t *testing.T, delay, method string) {
	must(t, os.WriteFile(e.m.o.VarIni, []byte("spindownDelay=\""+delay+"\"\nmd_write_method=\""+method+"\"\n"), 0o644))
	e.m.uses.delays = 0
}

func (e *env) replaceIni(t *testing.T, old, new string) {
	b, err := os.ReadFile(e.ini)
	must(t, err)
	must(t, os.WriteFile(e.ini, []byte(strings.Replace(string(b), old, new, 1)), 0o644))
	e.m.uses.delays = 0
}

// every: a use each so many hours, from one day to another.
func every(put func(day, hour, mins float64, key string, disks ...string), a, b, hours float64, key string, disks ...string) {
	for x := a * 24; x < b*24; x += hours {
		put(0, x, 0, key, disks...)
	}
}

// ask returns the suggestions, after looking at the wording of each.
func (e *env) ask(t *testing.T) []Advice {
	t.Helper()
	as := e.m.advise().Advice
	for _, a := range as {
		all := a.Text + a.How + a.Lose
		if a.Lose == "" || a.How == "" || a.Days <= 0 || a.Kind == "" || !strings.HasPrefix(a.ID, a.Kind) {
			t.Errorf("incomplete: %+v", a)
		}
		for _, w := range []string{"/mnt/", "a week", "times less", "times more", "%!", "NaN", "  "} {
			if strings.Contains(all, w) {
				t.Errorf("%q in %+v", w, a)
			}
		}
	}
	return as
}

// Each condition is broken alone, and nothing may be said any more.
func TestIdleNeedsEverything(t *testing.T) {
	const app = "container:app"
	for _, x := range []struct {
		name string
		id   string // what is said before
		use  func(put func(day, hour, mins float64, key string, disks ...string))
		do   func(e *env)
	}{
		{"unknown volume", "", nil, func(e *env) { delete(e.m.moved, "disk1") }},
		{"a volume", "", nil, func(e *env) {
			for s := range e.m.moved["disk1"].Pct {
				e.m.moved["disk1"].Pct[s] = smallSlot + 1
			}
		}},
		{"one dominant day", "", nil, func(e *env) {
			for d := 0; d < 11; d++ {
				a := int64(day0) + int64(d)*86400 + 5400
				if d != 5 {
					e.m.uses.spans["disk1"]["program:smbd"] = append(e.m.uses.spans["disk1"]["program:smbd"], span{a, a + 81000})
				}
			}
		}},
		{"stopped 3 days ago", "", nil, func(e *env) {
			s := e.m.uses.spans["disk1"][app]
			for float64(s[len(s)-1][1]) > e.c.t-3*86400 {
				s = s[:len(s)-1]
			}
			e.m.uses.spans["disk1"][app] = s
			e.m.transitions = append(e.m.transitions, Transition{T: float64(s[len(s)-1][1]) + 1800, Disk: "disk1", To: "asleep"})
		}},
		{"delay just changed", "", nil, func(e *env) { e.m.delays["disk1"] = [3]int64{1800, int64(e.c.t) - 2*86400} }},
		{"pause", "", nil, func(e *env) {
			e.m.notes = append(e.m.notes, Note{T0: day0, T1: e.c.t - 2*86400, Kind: "pause"})
		}},
		{"unknown write method", "", nil, func(e *env) { e.vars(t, "30", "x") }},
		{"no write method", "", nil, func(e *env) { e.vars(t, "30", "") }},
		{"unknown delay", "", nil, func(e *env) {
			e.replaceIni(t, "[\"disk1\"]", "[\"disk1\"]\nspindownDelay=\"-1\"\nx")
			must(t, os.Remove(e.m.o.VarIni))
			b, _ := os.ReadFile(e.ini)
			must(t, os.WriteFile(e.ini, []byte(strings.ReplaceAll(string(b), "spindownDelay=\"30\"", "")), 0o644))
		}},
		{"no pool", "idle:parity", func(put func(day, hour, mins float64, key string, disks ...string)) {
			rnd := rand.New(rand.NewSource(1))
			for d := 0.0; d < 11; d++ {
				for h := 9.0; h < 23; h += 1.6 {
					put(d, h+rnd.Float64(), 0, app, "parity")
				}
			}
		}, func(e *env) { e.m.pool.devs = nil }},
	} {
		e, put, settle := idleEnv(t)
		if x.use == nil {
			every(put, 0, 11, 1./3, app, "disk1")
		} else {
			x.use(put)
		}
		settle()
		if x.id == "" {
			x.id = "idle:" + app
		}
		if has(e.ask(t), x.id) == nil {
			t.Errorf("%s: nothing said to begin with", x.name)
		}
		x.do(e)
		if as := e.ask(t); has(as, "idle") != nil {
			t.Errorf("%s: %+v", x.name, as)
		}
	}
	for key, want := range map[string]bool{app: true, "plugin:dynamix.cache.dirs": true, "script:x": true, "cron:x": true, "program:smbd": false, "plugin:dynamix": false,
		"plugin:dynamix.docker.manager": false, "plugin:ca.mover.tuning": false, "script:mover": false, "vm:win": false, systemKey: false, "unknown:": false, "ssh:rsync": false} {
		e, put, settle := idleEnv(t)
		every(put, 0, 11, 1./3, key, "disk1")
		settle()
		if as := e.ask(t); (has(as, "idle:"+key) != nil) != want {
			t.Errorf("%s: %+v", key, as)
		}
	}
}

func TestIdleRemedies(t *testing.T) {
	custom := func(when, name string) string {
		return when + " /usr/local/emhttp/plugins/user.scripts/startCustom.php /boot/config/plugins/user.scripts/scripts/" + name + "/script > /dev/null 2>&1"
	}
	for _, x := range []struct {
		key, how string
		lines    []string
	}{
		{"script:report", "starts it every 20 minutes. If", []string{custom("*/20 * * * *", "report")}}, // no wake-up is on record
		{"script:report", "starts it every 20 minutes. If", []string{custom("*/20 * * * *", "report"), custom("*/20 * * * *", "report")}},
		{"script:report", "starts it several times a day. If", []string{custom("*/20 * * * *", "report"), custom("0 * * * *", "report")}},
		{"script:report", "starts it several times a day. If", []string{custom("*/20 1-22 * * *", "report")}},
		{"script:report", "If it scans", []string{custom("0 3 * * *", "report")}}, // that is not what keeps the disk awake
		{"script:report", "starts it several times a day. If", []string{custom("0 1 * * *", "report"), custom("0 7 * * *", "report"), custom("0 13 * * *", "report")}},
		{"cron:look", "starts it every 20 minutes. If", []string{"*/20 * * * * /usr/bin/look -a /x"}},
		{"cron:look", "If it scans", []string{"0 3 * * * /usr/bin/look -a /x"}}, // it says nothing of several times
		{"cron:look", "If it scans", nil},
		{"container:cache_dirs", "Let it include fewer folders.", nil},
		{"container:syncthing", "Full Rescan Interval", nil},
	} {
		e, put, settle := idleEnv(t)
		e.m.o.CronLines = func() []string { return x.lines }
		every(put, 0, 11, 1./3, x.key, "disk1")
		settle()
		if a := has(e.ask(t), "idle:"+x.key); a == nil || !strings.Contains(a.How, x.how) {
			t.Errorf("%s %q: %+v", x.key, x.lines, a)
		}
	}

	// Seldom, but by a schedule: no need to look like a program that never pauses.
	e, put, settle := idleEnv(t)
	e.m.o.CronLines = func() []string { return []string{custom("0 */4 * * *", "report")} }
	every(put, 0, 11, 4, "script:report", "disk1")
	settle()
	if a := has(e.ask(t), "idle:script:report"); a == nil || !strings.Contains(a.Text, "fewer wake-ups") || a.Saves <= 0 {
		t.Errorf("%+v", a)
	}

	// A writer that also looks now and then.
	e, put, settle = idleEnv(t)
	for x, n := 0.0, 0; x < 11*24; x, n = x+1./3, n+1 {
		if put(0, x, 0, "container:log", "disk1"); n%10 > 0 {
			put(0, x, 0, "container:log", "parity")
		}
	}
	settle()
	if a := has(e.ask(t), "idle:container:log"); a == nil || !strings.HasPrefix(a.How, "Shares, the share it writes to") || !strings.Contains(a.Text, "kept disk1 and parity awake") || !strings.Contains(a.Text, "(added up)") {
		t.Errorf("%+v", a)
	}

	// Two programs with the same remedy, and one of the server's schedules: each named once.
	e, put, settle = idleEnv(t)
	e.m.o.CronLines = func() []string { return []string{custom("*/20 * * * *", "report")} }
	every(put, 0, 11, .3, "container:a", "disk1")
	every(put, 0, 11, .31, "container:b", "disk1")
	every(put, 0, 11, 1./3, "script:report", "disk1")
	settle()
	if a := has(e.ask(t), "idle:container:a,container:b,script:report"); a == nil || strings.Count(a.How, "If it scans") != 1 || !strings.Contains(a.How, "starts report (script) every 20 minutes") ||
		!strings.Contains(a.Text, "together kept disk1 awake") || !strings.HasSuffix(a.Text, "Changing only some of them saves little.") || strings.Count(a.Lose, "up to a day") != 1 {
		t.Errorf("%+v", a)
	}

	// Five that write to the array now and then: one card.
	e, put, settle = idleEnv(t)
	rnd := rand.New(rand.NewSource(2))
	for i := 0; i < 5; i++ {
		for x := rnd.Float64() * 5; x < 11*24; x += 2 + 7*rnd.Float64() {
			put(0, x, 0, fmt.Sprint("container:", i), "parity")
		}
	}
	settle()
	if as := e.ask(t); len(as) != 1 || as[0].ID != "idle:parity" || !strings.Contains(as[0].Text, " and 3 more, at different times, kept parity awake for about ") {
		t.Errorf("%+v", as)
	}

	// A disk that never slept may have another reason too.
	e, put, settle = idleEnv(t)
	every(put, 0, 11, 1./3, "container:a", "disk1")
	settle()
	e.m.transitions = e.m.transitions[:1]
	if a := has(e.ask(t), "idle:container:a"); a == nil || !strings.Contains(a.Text, "disk1 was never seen asleep: check first that it can spin down.") {
		t.Errorf("%+v", a)
	}
}

func TestAdviceFiles(t *testing.T) {
	const app = "container:app"
	seen := func(e *env, key, share string, first, last float64, disks ...string) {
		b := e.m.uses.about[key]
		if b == nil {
			b = &about{File: map[string]string{}, App: map[string]appUse{}}
			e.m.uses.about[key] = b
		}
		for _, d := range disks {
			b.App[d] = appUse{share, int64(day0 + first*86400), int64(day0 + last*86400)}
		}
	}
	files := func(name string, want string, do func(e *env, put func(day, hour, mins float64, key string, disks ...string)), after func(e *env)) *Advice {
		e, put, settle := idleEnv(t)
		do(e, put)
		settle()
		if after != nil {
			after(e)
		}
		as := e.ask(t)
		a := has(as, "files")
		if (a != nil) != (want != "") || a != nil && !strings.Contains(a.Text, want) {
			t.Errorf("%s: %+v", name, as)
		}
		if a != nil && has(as, "idle") != nil {
			t.Errorf("%s: said twice: %+v", name, as)
		}
		return a
	}
	normal := func(e *env, put func(day, hour, mins float64, key string, disks ...string)) {
		every(put, 0, 11, .2, app, "disk1", "parity")
		seen(e, app, "appdata", 1, 10.5, "disk1")
	}
	files("one container", "app (container) uses files of the share appdata on disk1. It kept disk1 awake for about ", normal, nil)
	files("no pool", "", normal, func(e *env) { e.m.pool.devs = nil })
	files("disk that never sleeps", "on disk1", normal, func(e *env) {
		i := slices.IndexFunc(e.m.transitions, func(t Transition) bool { return t.Disk == "disk1" })
		e.m.transitions = e.m.transitions[i : i+1]
	})
	files("films from the same disk", "", normal, func(e *env) {
		for s := range e.m.moved["disk1"].Pct {
			e.m.moved["disk1"].Pct[s] = 70
		}
	})
	files("seen once", "", func(e *env, put func(day, hour, mins float64, key string, disks ...string)) {
		normal(e, put)
		seen(e, app, "appdata", 10, 10, "disk1")
	}, nil)
	files("seen long ago", "", func(e *env, put func(day, hour, mins float64, key string, disks ...string)) {
		normal(e, put)
		seen(e, app, "appdata", 0, 3.9, "disk1")
	}, nil)
	files("a backup at night", "", func(e *env, put func(day, hour, mins float64, key string, disks ...string)) {
		for d := 0.0; d < 11; d++ {
			put(d, 3, 50, app, "disk1")
		}
		seen(e, app, "appdata", 1, 10.5, "disk1")
	}, nil)
	a := files("three disks", "use files of the shares appdata and domains on disk1, disk2 and disk3. Together they kept ", func(e *env, put func(day, hour, mins float64, key string, disks ...string)) {
		b, err := os.ReadFile(e.ini)
		must(t, err)
		must(t, os.WriteFile(e.ini, []byte(strings.Replace(string(b), "device=\"\"\nrotational=\"\"", "device=\"sdq\"\nrotational=\"1\"", 1)), 0o644))
		must(t, e.m.Discover())
		every(put, 0, 11, .2, app, "disk1", "disk3")
		every(put, 0, 11, .2, "vm:win", "disk2", "disk3")
		every(put, 0, 11, .3, "container:b", "disk1")
		seen(e, app, "appdata", 1, 10.5, "disk1", "disk3")
		seen(e, "container:b", "appdata", 1, 10.5, "disk1")
		seen(e, "vm:win", "domains", 1, 10.5, "disk2", "disk3")
	}, nil)
	if a != nil && (!strings.Contains(a.Text, " and 1 more use") || !strings.Contains(a.How, "Shares, appdata and domains: Primary")) {
		t.Errorf("%+v", a)
	}
}

// Files that belong to containers or VMs are noted for the disk they are on.
func TestAppFilesNoted(t *testing.T) {
	e := newEnv(t, "")
	see := func(day float64, path string) *about {
		e.c.t = day0 + day*86400
		e.m.OnAccess(attrib.Access{T: e.c.t, Dev: dev(9, 1), Disk: true, Write: true, Path: path, Via: "direct", Proc: attrib.Proc{PID: 5, Comm: "db", Container: "db"}})
		return e.m.uses.about["container:db"]
	}
	for _, p := range []string{"/mnt/disk1/films/appdata/x", "/mnt/user/appdata/x", "/mnt/disk12/appdata/x", "/mnt/disk1/appdata2/x", "/mnt/disk1/system", "/appdata/x", "/mnt/disk2/appdata/x"} {
		if b := see(0, p); len(b.App) != 0 {
			t.Errorf("%s: %+v", p, b.App)
		}
	}
	see(1, "/mnt/disk1/system/docker/docker.img")
	if b := see(9, "/mnt/disk1/appdata/db/x"); len(b.App) != 1 || b.App["disk1"] != (appUse{"appdata", int64(day0) + 9*86400, int64(day0) + 9*86400}) {
		t.Errorf("%+v", b.App)
	}
	if b := see(9.5, "/mnt/disk1/system/x"); b.App["disk1"].Share != "appdata" {
		t.Errorf("%+v", b.App)
	}
	if b := see(24, "/mnt/disk1/domains/db/x"); b.App["disk1"].First != int64(day0)+24*86400 {
		t.Errorf("%+v", b.App)
	}
}

func TestAdviceNever(t *testing.T) {
	never := func(e *env, disks ...string) {
		for _, d := range disks {
			b, err := os.ReadFile(e.ini)
			must(t, err)
			head, rest, _ := strings.Cut(string(b), "[\""+d+"\"]")
			must(t, os.WriteFile(e.ini, []byte(head+"[\""+d+"\"]"+strings.Replace(rest, "spindownDelay=\"30\"", "spindownDelay=\"0\"", 1)), 0o644))
		}
		e.m.uses.delays = 0
	}
	ask := func(do func(e *env)) *Advice {
		e, put, settle := idleEnv(t)
		for d := 0.0; d < 11; d++ {
			put(d, 20, 120, "container:films", "disk1", "disk2")
		}
		settle()
		never(e, "disk2")
		slept := e.m.transitions
		e.m.transitions = append([]Transition{{T: day0, Disk: "disk2", To: "awake", Base: true}}, slices.DeleteFunc(slices.Clone(slept), func(t Transition) bool { return t.Disk == "disk2" })...)
		do(e)
		if e.m.transitions == nil {
			e.m.transitions = slept
		}
		return has(e.ask(t), "never")
	}
	a := ask(func(e *env) {})
	if a == nil || !strings.HasPrefix(a.Text, "disk2 is set to never spin down; the default is 30 minutes. With that it would have slept for up to about ") || a.Hours > 11*21.5 || a.Hours < 11*21 {
		t.Fatalf("%+v", a)
	}
	check := ask(func(e *env) { // a parity check of 20 hours, of which 2 are the film
		for s := int64(day0+4.5*86400) / busyStep; s < int64(day0+4.5*86400+20*3600)/busyStep; s++ {
			e.m.moved["disk2"].set(s, 90)
		}
	})
	if check == nil || check.Hours > a.Hours-17.4 {
		t.Errorf("a parity check made it %+v", check)
	}
	if b := ask(func(e *env) { e.m.transitions = nil }); b != nil {
		t.Errorf("it was asleep all the same: nothing to gain: %+v", b)
	}
	if a := ask(func(e *env) { e.vars(t, "0", "auto") }); a != nil {
		t.Errorf("the default is never: %+v", a)
	}
	if a := ask(func(e *env) { must(t, os.Remove(e.m.o.VarIni)) }); a != nil {
		t.Errorf("the default is not known: %+v", a)
	}
	if a := ask(func(e *env) { e.m.moved["disk2"].From = int64(e.c.t)/busyStep - 2*288 }); a != nil {
		t.Errorf("two days: %+v", a)
	}
	if a := ask(func(e *env) { // disk1 never slept
		e.m.transitions = []Transition{{T: day0, Disk: "disk1", To: "awake"}, {T: day0, Disk: "disk2", To: "awake"}, {T: day0, Disk: "tank", To: "asleep"}}
	}); a != nil {
		t.Errorf("no other disk of the array slept: %+v", a)
	}
	e, _, _ := idleEnv(t)
	bigIni(t, e, 6)
	e.m.transitions = []Transition{{T: day0, Disk: "disk5", To: "asleep"}}
	for _, d := range e.m.order {
		e.m.moved[d] = &BusyLog{From: int64(day0) / busyStep, Pct: make([]byte, 8*288)}
		if d != "disk5" {
			e.m.transitions = append(e.m.transitions, Transition{T: day0, Disk: d, To: "awake", Base: true})
		}
	}
	never(e, "disk1", "disk2", "disk3", "disk4")
	if as := e.ask(t); len(as) != 0 {
		t.Errorf("set just now: %+v", as)
	}
	clear(e.m.delays)
	e.m.uses.delays = 0
	as := e.ask(t)
	if a := has(as, "never"); a == nil || len(as) != 1 || !strings.HasPrefix(a.Text, "disk1, disk2, disk3 and disk4 are set to never") || !strings.Contains(a.How, "The same for disk2, disk3 and disk4.") {
		t.Errorf("%+v", as)
	}
}

// bigIni makes it a server with so many data disks.
func bigIni(t *testing.T, e *env, disks int) {
	var b strings.Builder
	b.WriteString("[\"parity\"]\nidx=\"0\"\ndevice=\"sdp\"\nrotational=\"1\"\ntype=\"Parity\"\nspindownDelay=\"30\"\n")
	for i := 1; i <= disks; i++ {
		fmt.Fprintf(&b, "[\"disk%d\"]\nidx=\"%d\"\ndevice=\"sd%c\"\nrotational=\"1\"\ntype=\"Data\"\nspindownDelay=\"30\"\n", i, i, 'a'+i)
	}
	must(t, os.WriteFile(e.ini, []byte(b.String()), 0o644))
	must(t, e.m.Discover())
}

// The page shows the first three that were not hidden, so it has to get more than three.
func TestAdviceMoreThanTheFirstThree(t *testing.T) {
	e, put, settle := idleEnv(t)
	bigIni(t, e, 12)
	for i := 1; i <= 12; i++ {
		every(put, 0, 11, .3+float64(i)/20, fmt.Sprint("container:", i), fmt.Sprint("disk", i))
	}
	settle()
	as := e.ask(t)
	if len(as) != maxAdvice {
		t.Fatalf("%d", len(as))
	}
	for i := range as[1:] {
		if as[i].score < as[i+1].score {
			t.Errorf("%s before %s", as[i].ID, as[i+1].ID)
		}
	}
}

func TestAdviceNote(t *testing.T) {
	e, _, settle := idleEnv(t)
	settle()
	note := func(want string) {
		t.Helper()
		e.m.uses.delays = 0
		if as := e.m.advise(); as.Note != want {
			t.Errorf("%q, want %q", as.Note, want)
		}
	}
	note("Nothing to suggest. Top causes shows what kept the disks awake.")
	e.m.uses.from = e.c.t - 4.5*86400
	note("Most suggestions need 3 to 5 days of records; there are 4 so far.")
	for _, l := range e.m.moved {
		l.From = int64(e.c.t)/busyStep - 300
	}
	note("Most suggestions need 3 to 5 days of records; there is 1 so far.")
	clear(e.m.moved)
	note("Most suggestions need 3 to 5 days of records; there is less than one so far.")
	_, _, body := e.m.Serve("GET", "/api/advice", map[string][]string{"format": {"text"}})
	if !strings.HasSuffix(string(body), "there is less than one so far.\n") {
		t.Errorf("%s", body)
	}
	b, _ := os.ReadFile(e.ini)
	must(t, os.WriteFile(e.ini, []byte(strings.ReplaceAll(string(b), "spindownDelay=\"30\"", "spindownDelay=\"0\"")), 0o644))
	note("All disks are set to never spin down, so nothing can be suggested.")
}

func TestSampleMoved(t *testing.T) {
	e := newEnv(t, t.TempDir())
	write := func(dev string, sectors int) {
		must(t, os.MkdirAll(filepath.Join(e.sysfs, dev), 0o755))
		must(t, os.WriteFile(filepath.Join(e.sysfs, dev, "stat"), []byte(fmt.Sprintf(" 5 0 %d 0 7 0 0 0 0 0 0\n", sectors)), 0o644))
	}
	st := func(a string) { e.m.Observe(nil, map[string]string{"disk1": a}) }
	const s = 10000
	tick := func(slot, late int, sectors int) {
		write("sdd", sectors)
		e.c.t = float64(slot*busyStep + late)
		e.m.sampleMoved()
	}
	st("asleep")
	e.m.dirty = false
	tick(s, 100, 800) // started in the middle: these 5 minutes are not known
	tick(s, 200, 900)
	tick(s+1, 1, 1000)
	if e.m.moved["disk1"] != nil {
		t.Error("recorded without a reading at the beginning")
	}
	tick(s+1, 299, 1010)
	tick(s+2, 1, 1000+2*2047) // asleep all the time, and still something is counted
	tick(s+3, 0, 1000+2*2047)
	tick(s+5, 0, 90000) // one was missed
	tick(s+6, 0, 90002)
	tick(s+7, 0, 5) // another disk, or the counters began again
	tick(s+8, 0, 5+2*2048)
	var got []int
	for i := int64(s); i <= s+8; i++ {
		got = append(got, e.m.moved["disk1"].at(i))
	}
	if want := []int{-1, smallSlot, 0, -1, -1, int(movedCode(1)), -1, smallSlot + 1, -1}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if e.m.moved["disk2"] != nil || e.m.dirty {
		t.Error("a disk that cannot be read is not known, and there is nothing to save for it")
	}
}

func TestDelaysSince(t *testing.T) {
	e := newEnv(t, t.TempDir())
	e.m.o.VarIni = filepath.Join(e.dir, "var.ini")
	step := func(disk string, want [3]int64) {
		t.Helper()
		e.c.t += 100
		e.m.mu.Lock()
		e.m.readDelaysLocked(e.c.t)
		e.m.mu.Unlock()
		if got := e.m.delays[disk]; got != want {
			t.Errorf("%v, want %v", got, want)
		}
	}
	step("disk1", [3]int64{}) // no setting can be read
	e.vars(t, "30", "auto")
	step("disk1", [3]int64{1800, 0})
	must(t, os.Remove(e.m.o.VarIni))
	step("disk1", [3]int64{1800, 0})
	e.vars(t, "30", "auto")
	step("disk1", [3]int64{1800, 0})
	e.vars(t, "45", "auto")
	step("disk1", [3]int64{2700, int64(e.c.t) + 100, 1800})
	at := int64(e.c.t)
	e.replaceIni(t, "[\"disk1\"]", "[\"disk1\"]\nspindownDelay=\"45\"") // the same, now its own
	step("disk1", [3]int64{2700, at, 1800})
	must(t, e.m.Save())
	// The clock was wrong then.
	e.c.t = float64(at) - 5000
	m := New(Options{DataDir: e.m.o.DataDir, DisksIni: e.ini, VarIni: e.m.o.VarIni, Mdstat: e.mdst, SysClassBlock: e.sysfs, Defer: -1, Clock: e.c.now})
	if m.delays["disk1"] != [3]int64{2700, at - 5000, 1800} {
		t.Errorf("%v", m.delays)
	}
	// Seen by the look at the files every 2 seconds, not only when somebody asks.
	e.c.t = float64(at) + 200
	e.vars(t, "60", "auto")
	e.replaceIni(t, "spindownDelay=\"45\"", "")
	must(t, e.m.Sample())
	if e.m.delays["disk1"] != [3]int64{3600, at + 200, 2700} {
		t.Errorf("%v", e.m.delays)
	}
}

// Paths are looked up for a disk that never sleeps too, for 20 seconds now and then.
func TestNamingNowAndThen(t *testing.T) {
	e := newEnv(t, "")
	e.m.Observe(nil, map[string]string{"disk1": "awake", "disk2": "awake", "parity": "awake"})
	n := 0
	for x := 6000000.0; x < 6000000+7200; x++ {
		if e.m.JustWoke(dev(9, 1), false, x) {
			n++
		}
	}
	if n != 12*20 {
		t.Errorf("%d seconds in two hours", n)
	}
}

// The history of an older version loads, and an older version finds everything it knows in a new one.
func TestStateBothWays(t *testing.T) {
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "state.json"), []byte(`{"transitions":[{"t":999000,"disk":"disk1","to":"asleep"}],"wakes":[],"notes":[],"busy":{"disk1":{"from":3300,"pct":"AQID"}},
		"uses":{"disk1":{"container:a":[[990000,990100]]}},"uses_from":980000,"about":{"container:a":{"cmd":"a","file":{"disk1":"/mnt/disk1/x"}}},"wake_seq":7,"last_seen":999500,"mask_v":99}`), 0o600))
	e := newEnv(t, dir)
	if e.m.wakeSeq != 7 || len(e.m.transitions) != 1 || e.m.uses.spans["disk1"]["container:a"] == nil || len(e.m.moved) != 0 {
		t.Fatal("an old history was not read")
	}
	e.m.moved["disk1"] = &BusyLog{From: 3000, Pct: []byte{1, 2}}
	e.m.delays["disk1"] = [3]int64{1800, 5}
	e.m.uses.about["container:a"].noteApp("disk1", "/mnt/disk1/appdata/x", 990000)
	must(t, e.m.Save())
	b, err := os.ReadFile(filepath.Join(dir, "state.json"))
	must(t, err)
	var old struct { // as 2026.12.29 has it
		Transitions []Transition        `json:"transitions"`
		Busy        map[string]*BusyLog `json:"busy"`
		Uses        map[string]map[string][]span
		About       map[string]struct {
			Cmd  string
			File map[string]string
		}
		WakeSeq int `json:"wake_seq"`
	}
	must(t, json.Unmarshal(b, &old))
	if old.WakeSeq != 7 || len(old.Transitions) < 1 || old.About["container:a"].File["disk1"] != "/mnt/disk1/x" || len(old.Uses["disk1"]["container:a"]) != 1 || len(old.Busy["disk1"].Pct) != 3 {
		t.Errorf("%s", b)
	}
	e = newEnv(t, dir)
	if e.m.moved["disk1"].at(3001) != 2 || e.m.delays["disk1"][0] != 1800 || e.m.uses.about["container:a"].App["disk1"].Share != "appdata" {
		t.Error("the new parts were not read back")
	}
	// Damaged on purpose: others can write to appdata.
	var s stateFile
	must(t, json.Unmarshal([]byte(`{"moved":{"a":null,"b":{"from":99999999999999,"pct":"AA=="}},"delays":{"a":[-5,3],"b":[1,-1]},"about":{"x":null,"y":{"app":{"disk1":{"share":"<b>","first":1,"last":2},"disk2":{"share":"system","first":-1,"last":2}}}}}`), &s))
	s.sane()
	if len(s.Moved) != 0 || len(s.Delays) != 0 || len(s.About) != 1 || len(s.About["y"].App) != 0 {
		t.Errorf("%+v", s)
	}
}

// As big as it gets: 8 disks, 5000 wake-ups and about 48,000 uses in 14 days, 40 programs, 12 daily jobs.
func BenchmarkAdviseLarge(b *testing.B) {
	t := &testing.T{}
	e, put, settle := idleEnv(t)
	bigIni(t, e, 7)
	rnd := rand.New(rand.NewSource(1))
	for i := 0; i < 28; i++ {
		var on []string
		for d := 1; d <= 7; d++ {
			if rnd.Intn(5) > 0 {
				on = append(on, fmt.Sprint("disk", d))
			}
		}
		for x := rnd.Float64(); x < 11*24; x += .5 + .97*rnd.Float64() {
			put(0, x, 1, fmt.Sprint("container:", i), append(on, "parity")...)
		}
	}
	for j := 0; j < 12; j++ {
		for d := 0.0; d < 11; d++ {
			put(d, float64(j)/2, 5, fmt.Sprint("script:", j), fmt.Sprint("disk", j%7+1), fmt.Sprint("disk", (j+1)%7+1))
		}
	}
	settle()
	n := 0
	for _, by := range e.m.uses.spans {
		for _, s := range by {
			n += len(s)
		}
	}
	at := &Attribution{Trigger: &attrib.Access{Via: "direct", Proc: attrib.Proc{Comm: "x", Container: "1", Parents: []string{"/bin/sh -c x", "/usr/sbin/crond"}}}}
	for i := 0; i < maxWakes; i++ {
		e.m.wakes = append(e.m.wakes, wakeAt(i+1, day0+float64(i)*180, fmt.Sprint("disk", i%7+1), at))
	}
	b.Logf("%d uses", n)
	b.ReportAllocs()
	for b.Loop() {
		e.m.advise()
	}
}
