package monitor

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"spinuptracer/internal/attrib"
)

// A benchmark for the suggestions. Each case is a small server: disks with a spin-down delay, and programs that read and
// write them. What happens is handed to the daemon the way the kernel trace and emhttp would (OnAccess, Observe, a save
// and a restart), /api/advice is asked, and every suggestion is then carried out in the model, which is run again: what
// was promised has to come true. The model knows nothing of the code that works the suggestions out.
//
// Only the amounts moved (`moved` in state.json) are put into the saved history directly, as reading thousands of files
// for each server would take minutes. TestScenarioRecording goes the long way, once, and compares.

const scnSeeds = 5

// ---------------------------------------------------------------- the model

type scnProg struct {
	key  string // the cause key the daemon must arrive at
	proc attrib.Proc
}

// scnDo is what a program does on a visit.
type scnDo struct {
	disks []string
	kb    float64 // per disk
	write bool
	small bool   // it could as well be done once a day
	path  string // file on that disk, below /mnt/<disk>/
}

type scnAct struct {
	p     *scnProg // nil: the array itself, which no trace shows
	visit int      // the same for everything done in one visit, or in one run of a job
	t     float64
	disk  string
	late  float64 // seconds until a write leaves the memory
	scnDo
}

type scnServer struct {
	r          *rand.Rand
	from, now  float64
	data       []string
	def        float64            // the default delay, in seconds; 0 = never
	delay      map[string]float64 // of the disks that have their own
	before     float64            // the default until changed
	changed    float64            // 0 = it never was
	pool       bool               // there is an SSD pool
	turbo      bool               // reconstruct write
	cron       []string
	acts       []scnAct
	pauses     []float64 // when tracing was paused for 12 hours
	noted      []float64 // when a note for half an hour began
	movedSince float64   // before that a version ran which did not record the amounts
	visits     int
	pid        int
}

func scnNew(seed int64, days float64) *scnServer {
	r := rand.New(rand.NewSource(seed))
	from := day0 + r.Float64()*12*3600
	return &scnServer{r: r, from: from, now: from + days*86400, data: []string{"disk1", "disk2", "disk3"}, def: 1800,
		delay: map[string]float64{}, pool: true, pid: 1000}
}

func (s *scnServer) all() []string { return append([]string{"parity"}, s.data...) }

func (s *scnServer) prog(key string, p attrib.Proc) *scnProg {
	s.pid++
	p.PID = s.pid
	return &scnProg{key, p}
}

func (s *scnServer) container(name string) *scnProg {
	return s.prog("container:"+name, attrib.Proc{Comm: name[:min(len(name), 15)], Cmd: "/app/" + name, Container: name})
}

func (s *scnServer) vm(name string) *scnProg {
	return s.prog("vm:"+name, attrib.Proc{Comm: "qemu-system-x86", Container: "vm:" + name})
}

func (s *scnServer) plugin(name, file string) *scnProg {
	return s.prog("plugin:"+name, attrib.Proc{Comm: "find", Cmd: "find .", Parents: []string{"/bin/bash /usr/local/emhttp/plugins/" + name + "/" + file}})
}

// script is one of User Scripts, with its line in the crontab.
func (s *scnServer) script(name, expr string) *scnProg {
	s.cron = append(s.cron, expr+" /usr/local/emhttp/plugins/user.scripts/startCustom.php /boot/config/plugins/user.scripts/scripts/"+name+"/script > /dev/null 2>&1")
	return s.prog("script:"+name, attrib.Proc{Comm: "rsync", Cmd: "rsync -a", Parents: []string{"/bin/bash /tmp/user.scripts/tmpScripts/" + name + "/script"}})
}

func (s *scnServer) smbd() *scnProg {
	return s.prog("program:smbd", attrib.Proc{Comm: "smbd", Cmd: "/usr/sbin/smbd -D"})
}

func (s *scnServer) kernel() *scnProg {
	return s.prog(systemKey, attrib.Proc{Comm: "kworker/u8:1", Kernel: true})
}

func (s *scnServer) mover() *scnProg { return s.plugin("ca.mover.tuning", "age_mover start") }

// at adds what is done at one moment.
func (s *scnServer) at(p *scnProg, t float64, do scnDo) {
	if t < s.from || t >= s.now {
		return
	}
	for i, d := range do.disks {
		s.acts = append(s.acts, scnAct{p, s.visits, t + float64(i)*.7, d, 1 + 29*s.r.Float64(), do})
	}
}

// every: again and again with a break of some minutes, from one day of the history to another.
func (s *scnServer) every(p *scnProg, a, b, mins float64, do scnDo) {
	for t := s.from + a*86400 + s.r.Float64()*mins*60; t < min(s.now, s.from+b*86400); t += mins * 60 * (.95 + .1*s.r.Float64()) {
		s.visits++
		s.at(p, t, do)
	}
}

// clockwork: started by cron, every so many minutes counted from midnight.
func (s *scnServer) clockwork(p *scnProg, mins float64, do scnDo) {
	for t := day0; t < s.now; t += mins * 60 {
		s.visits++
		s.at(p, t+1+20*s.r.Float64(), do)
	}
}

// chance: at any time, on average with such a break.
func (s *scnServer) chance(p *scnProg, mins float64, do scnDo) {
	for t := s.from + s.r.ExpFloat64()*mins*60; t < s.now; t += s.r.ExpFloat64() * mins * 60 {
		s.visits++
		s.at(p, t, do)
	}
}

// people look at something between two hours of the day, now and then, and on some nights too.
func (s *scnServer) people(p *scnProg, from, to, mins, night float64, do scnDo) {
	for d := day0; d < s.now; d += 86400 {
		for x := from*3600 + s.r.ExpFloat64()*mins*60; x < to*3600; x += s.r.ExpFloat64() * mins * 60 {
			s.visits++
			s.at(p, d+x, do)
		}
		if s.r.Float64() < night {
			s.visits++
			s.at(p, d+(1.5+4*s.r.Float64())*3600, do)
		}
	}
}

// job runs once a day at an hour, give or take a minute, for some minutes.
func (s *scnServer) job(p *scnProg, hour, mins float64, do scnDo) {
	for d := day0; d < s.now; d += 86400 {
		s.long(p, d+hour*3600+60*s.r.Float64(), mins, do)
	}
}

// long: without a break from a moment on.
func (s *scnServer) long(p *scnProg, t, mins float64, do scnDo) {
	s.visits++
	for x := 0.0; x < mins; x++ {
		s.at(p, t+x*60, do)
	}
}

// films: on some evenings two hours at 4 Mbit/s.
func (s *scnServer) films(p *scnProg, chance float64, disks ...string) {
	for d := day0; d < s.now; d += 86400 {
		if s.r.Float64() < chance {
			s.long(p, d+(19+2*s.r.Float64())*3600, 120, scnDo{disks: disks[s.r.Intn(len(disks)):][:1], kb: 30000})
		}
	}
}

type scnIO struct {
	t    float64
	disk string
	kb   float64
}

// ios is what the disks have to do for it. A write reaches parity too, and the old contents are read first; with turbo
// write all the other disks are read instead.
func (s *scnServer) ios(acts []scnAct) (out []scnIO) {
	for _, a := range acts {
		if !a.write {
			out = append(out, scnIO{a.t, a.disk, a.kb})
			continue
		}
		t, kb := a.t+a.late, 2*a.kb
		if s.turbo {
			kb = a.kb
			for _, d := range s.data {
				if d != a.disk {
					out = append(out, scnIO{t, d, kb})
				}
			}
		}
		out = append(out, scnIO{t, a.disk, kb}, scnIO{t, "parity", kb})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].t < out[j].t })
	return out
}

func (s *scnServer) delayAt(disk string, t float64) float64 {
	if v, ok := s.delay[disk]; ok {
		return v
	}
	if t < s.changed {
		return s.before
	}
	return s.def
}

// awake says when each disk is awake if this is done. late: how long after the delay it really stops.
func (s *scnServer) awake(acts []scnAct, late func() float64) map[string][][2]float64 {
	out := map[string][][2]float64{}
	for _, d := range s.all() {
		if s.delayAt(d, s.now) == 0 {
			out[d] = [][2]float64{{s.from, s.now}}
		}
	}
	for _, x := range s.ios(acts) {
		if x.t >= s.now || s.delayAt(x.disk, s.now) == 0 {
			continue
		}
		l, end := out[x.disk], x.t+s.delayAt(x.disk, x.t)+late()
		if n := len(l); n > 0 && x.t <= l[n-1][1] {
			l[n-1][1] = max(l[n-1][1], end)
		} else {
			l = append(l, [2]float64{x.t, end})
		}
		out[x.disk] = l
	}
	return out
}

// sums adds up the hours awake and the wake-ups of some disks since a moment.
func (s *scnServer) sums(aw map[string][][2]float64, since float64, disks []string) (hours float64, wakes int) {
	for _, d := range disks {
		for _, c := range aw[d] {
			hours += max(0, min(c[1], s.now)-max(c[0], since)) / 3600
			if c[0] >= since && s.delayAt(d, s.now) > 0 {
				wakes++
			}
		}
	}
	return
}

// The model against answers worked out by hand.
func TestScenarioModel(t *testing.T) {
	s := scnNew(1, 1)
	a, b := s.container("a"), s.container("b")
	at := func(p *scnProg, min float64, write bool) {
		s.visits++
		s.at(p, s.from+min*60, scnDo{disks: []string{"disk1"}, kb: 10, write: write, small: true})
		s.acts[len(s.acts)-1].late = 0
	}
	at(a, 0, false)
	at(a, 20, false) // awake until minute 50
	at(b, 60, true)  // until 90, parity too
	at(a, 100, false)
	want := func(what string, acts []scnAct, d string, hours float64, wakes int) {
		t.Helper()
		if h, w := s.sums(s.awake(acts, func() float64 { return 0 }), s.from, []string{d}); math.Abs(h-hours) > 1e-6 || w != wakes {
			t.Errorf("%s: %s awake %.3f h with %d wake-ups, want %.3f and %d", what, d, h, w, hours, wakes)
		}
	}
	want("as it is", s.acts, "disk1", 110./60, 3)
	want("as it is", s.acts, "parity", .5, 1)
	want("a once a day", s.onceADay([]string{"container:a"}, false), "disk1", 1, 2)
	want("without a", s.without([]string{"container:a"}, false), "disk1", .5, 1)
	s.turbo = true
	want("turbo write", s.acts, "disk2", .5, 1)
	s.def = 3600
	want("an hour", s.acts, "disk1", 160./60, 1)
	s.delay["disk1"] = 0
	want("never", s.acts, "disk1", 24, 0)
}

// ---------------------------------------------------------------- what a suggestion would change

func (s *scnServer) onceADay(keys []string, writes bool) (out []scnAct) {
	first := map[string]int{}
	for _, a := range slices.SortedStableFunc(slices.Values(s.acts), func(a, b scnAct) int { return cmp.Compare(a.t, b.t) }) {
		if a.p != nil && a.small && slices.Contains(keys, a.p.key) && (a.write || !writes) {
			k := fmt.Sprint(a.p.key, int((a.t-s.from)/86400))
			if v, ok := first[k]; ok && v != a.visit {
				continue
			}
			first[k] = a.visit
		}
		out = append(out, a)
	}
	return out
}

func (s *scnServer) without(keys []string, writes bool) (out []scnAct) {
	for _, a := range s.acts {
		if a.p == nil || !a.small || !slices.Contains(keys, a.p.key) || writes && !a.write {
			out = append(out, a)
		}
	}
	return out
}

// runs returns the start of every run of a job.
func (s *scnServer) runs(key string) map[int]float64 {
	out := map[int]float64{}
	for _, a := range s.acts {
		if a.p != nil && a.p.key == key {
			if t, ok := out[a.visit]; !ok || a.t < t {
				out[a.visit] = a.t
			}
		}
	}
	return out
}

// shifted moves whole runs by some seconds.
func (s *scnServer) shifted(by map[int]float64) []scnAct {
	out := slices.Clone(s.acts)
	for i := range out {
		out[i].t += by[out[i].visit]
	}
	return out
}

// nameable are the programs a suggestion may name.
func (s *scnServer) nameable(writes bool) (keys []string) {
	for _, a := range s.acts {
		if a.p == nil || slices.Contains(keys, a.p.key) || writes && !a.write || strings.Contains(a.p.key, "mover") {
			continue
		}
		if typ, _, _ := strings.Cut(a.p.key, ":"); typ == "container" || typ == "plugin" || typ == "script" || typ == "cron" {
			keys = append(keys, a.p.key)
		}
	}
	return keys
}

type scnAdvice struct {
	ID    string  `json:"id"`
	Kind  string  `json:"kind"`
	Text  string  `json:"text"`
	How   string  `json:"how"`
	Lose  string  `json:"lose"`
	Saves float64 `json:"saves_per_week"`
	Hours float64 `json:"hours"`
	Days  float64 `json:"days"`
}

type scnList struct {
	Advice []scnAdvice `json:"advice"`
	Note   string      `json:"note"`
}

var scnDelay = regexp.MustCompile(`delay of (\d+)( hours?)?( minutes?)? instead of`)

// judge carries a suggestion out in the model. It returns the hours or wake-ups said and true, and what is wrong.
func (s *scnServer) judge(a scnAdvice) (said, real float64, bad string) {
	span := a.Days + .05
	if a.Days == math.Trunc(a.Days) { // rounded
		span = a.Days + .5
	}
	since := max(s.from, s.now-span*86400)
	exact := func() float64 { return 0 }
	was := s.awake(s.acts, exact)
	disks := s.all()
	gain := func(acts []scnAct, disks []string) (float64, float64) {
		h0, w0 := s.sums(was, since, disks)
		h1, w1 := s.sums(s.awake(acts, exact), since, disks)
		return h0 - h1, float64(w0 - w1)
	}
	fewer := a.Saves * a.Days / 7
	_, rest, _ := strings.Cut(a.ID, ":")
	switch a.Kind {
	case "idle":
		disks = slices.DeleteFunc(disks, func(d string) bool { return !strings.Contains(a.Text, d) })
		if len(disks) == 0 {
			return 0, 0, "names no disk"
		}
		keys := strings.Split(rest, ",")
		after, none := []scnAct(nil), []scnAct(nil)
		if rest == "parity" { // to the pool, and to the array with the mover once a night
			disks, keys = []string{"parity"}, s.nameable(true)
			none = s.without(keys, true)
			c := *s
			c.acts = none
			c.job(s.mover(), 3.7, 1, scnDo{disks: []string{"disk1"}, kb: 5000, write: true})
			after = c.acts
		} else {
			for _, k := range keys {
				if !slices.Contains(s.nameable(false), k) {
					return 0, 0, "names " + k
				}
			}
			after, none = s.onceADay(keys, false), s.without(keys, false)
		}
		h, w := gain(after, disks)
		_, w0 := gain(none, disks)
		switch {
		case a.Hours > h+.1:
			bad = fmt.Sprintf("%.1f hours said, %.1f true", a.Hours, h)
		case a.Hours < 3 || a.Hours < h/3:
			bad = fmt.Sprintf("only %.1f hours said, %.1f true", a.Hours, h)
		case fewer > 0 && fewer > w+1:
			bad = fmt.Sprintf("%.1f fewer wake-ups said, %.0f true", fewer, w)
		case -w0 > 1.1*max(0, -fewer)+3+float64(len(disks)): // a lower bound: a disk seen to stop late hides some
			bad = fmt.Sprintf("%.0f more wake-ups not said (%.1f)", -w0, fewer)
		}
		return a.Hours, h, bad
	case "files":
		var keys []string
		for _, x := range s.acts {
			if x.p != nil && x.path != "" && !slices.Contains(keys, x.p.key) {
				keys = append(keys, x.p.key)
			}
		}
		h, _ := gain(s.without(keys, false), disks)
		if h < 3 || a.Hours > h+.1 {
			bad = fmt.Sprintf("%.1f hours said, %.1f true", a.Hours, h)
		}
		return a.Hours, h, bad
	case "never":
		c := *s
		c.delay = map[string]float64{} // back to the default
		h0, _ := s.sums(was, since, disks)
		h1, _ := s.sums(c.awake(s.acts, exact), since, disks)
		if h := h0 - h1; a.Hours > h+.1 || a.Hours < 3 || a.Hours < h/2 {
			bad = fmt.Sprintf("%.1f hours said, %.1f true", a.Hours, h)
		}
		return a.Hours, h0 - h1, bad
	case "together", "wait":
		by := map[int]float64{}
		if a.Kind == "together" {
			p := strings.SplitN(rest, ":", 3) // type, name, labels of the ones to move
			if len(p) < 3 {
				return 0, 0, "strange ID"
			}
			to := s.runs(p[0] + ":" + p[1])
			for _, k := range s.nameable(false) {
				if !slices.Contains(strings.Split(p[2], ","), groupLabel(k)) {
					continue
				}
				for v, t := range s.runs(k) {
					for _, u := range to {
						if math.Abs(u-t) < 4*3600 {
							by[v] = u - t
						}
					}
				}
			}
		} else {
			_, args, _ := strings.Cut(a.How, "spinuptracer wait ")
			args, _, _ = strings.Cut(args, " --max")
			others := s.awake(s.withoutJob(rest), exact)
			need := strings.Fields(args)
			for v, t := range s.runs(rest) {
				// The command looks again and again, and gives up after 20 hours.
				at := t
				for ; at < t+20*3600; at += 20 {
					ok := true
					for _, d := range need {
						ok = ok && slices.ContainsFunc(others[d], func(c [2]float64) bool { return c[0] <= at && at < c[1] })
					}
					if ok {
						break
					}
				}
				by[v] = at - t
			}
		}
		if len(by) == 0 {
			return 0, 0, "moves nothing"
		}
		_, w := gain(s.shifted(by), disks)
		if math.Abs(fewer-w) > 2.5 {
			bad = fmt.Sprintf("%.1f fewer wake-ups said, %.0f true", fewer, w)
		}
		return fewer, w, bad
	case "delay":
		m := scnDelay.FindStringSubmatch(a.Text)
		if m == nil || !slices.Contains(disks, rest) {
			return 0, 0, "no delay or disk that can be read"
		}
		n, _ := strconv.ParseFloat(m[1], 64)
		if m[2] == "" {
			n /= 60
		}
		c := *s
		c.delay = map[string]float64{rest: n * 3600}
		h0, w0 := s.sums(was, since, []string{rest})
		h1, w1 := s.sums(c.awake(s.acts, exact), since, []string{rest})
		if w := float64(w0 - w1); math.Abs(fewer-w) > max(2.5, w/5) || h1-h0 > 1.15*-a.Hours+1 {
			bad = fmt.Sprintf("%.1f fewer wake-ups for %.1f hours said, %.0f for %.1f true", fewer, -a.Hours, w, h1-h0)
		}
		return fewer, float64(w0 - w1), bad
	}
	return 0, 0, "unknown kind " + strconv.Quote(a.Kind)
}

func (s *scnServer) withoutJob(key string) (out []scnAct) {
	for _, a := range s.acts {
		if a.p == nil || a.p.key != key {
			out = append(out, a)
		}
	}
	return out
}

// ---------------------------------------------------------------- the daemon

type scnStore struct{ b []byte }

func (s *scnStore) Load() ([]byte, error) { return s.b, nil }
func (s *scnStore) Save(b []byte) error   { s.b = b; return nil }
func (s *scnStore) Corrupt() error        { return nil }

func scnSys(t *testing.T) string {
	dir := t.TempDir()
	for i := 0; i <= 3; i++ {
		must(t, os.MkdirAll(filepath.Join(dir, scnDevice(i)), 0o755))
		p := filepath.Join(dir, fmt.Sprintf("md%dp1", i))
		must(t, os.MkdirAll(p, 0o755))
		must(t, os.WriteFile(filepath.Join(p, "dev"), []byte(fmt.Sprintf("9:%d\n", i)), 0o644))
	}
	return dir
}

func scnMinutes(secs float64) string { // as Unraid writes it
	if h := secs / 3600; h == math.Trunc(h) && h < 10 {
		return fmt.Sprint(h)
	}
	return fmt.Sprint(secs / 60)
}

func scnDevice(i int) string { return "sd" + string(rune('b'+i)) }

func (s *scnServer) ini(state map[string]string) []byte {
	var b strings.Builder
	for i, d := range s.all() {
		typ, own, down := "Data", "-1", 0
		if i == 0 {
			typ = "Parity"
		}
		if v, ok := s.delay[d]; ok {
			own = scnMinutes(v)
		}
		if state[d] == "asleep" {
			down = 1
		}
		fmt.Fprintf(&b, "[%q]\nidx=\"%d\"\nname=%q\ndevice=%q\nrotational=\"1\"\nspundown=\"%d\"\ntype=%q\nspindownDelay=%q\n", d, i, d, scnDevice(i), down, typ, own)
		if i > 0 {
			fmt.Fprintf(&b, "deviceSb=\"md%dp1\"\n", i)
		}
	}
	if s.pool {
		b.WriteString("[\"cache\"]\nname=\"cache\"\ndevice=\"nvme0n1\"\nrotational=\"0\"\nspundown=\"0\"\ntype=\"Cache\"\nfsStatus=\"Mounted\"\n")
	}
	return []byte(b.String())
}

func (s *scnServer) varIni(def float64) []byte {
	method := "auto"
	if s.turbo {
		method = "1"
	}
	return []byte(fmt.Sprintf("spindownDelay=%q\nmd_write_method=%q\n", scnMinutes(def), method))
}

// scnReadAt is when the daemon notices that a new 5 minutes has begun: it looks every 2 seconds.
func scnReadAt(slot int64) float64 { return float64(slot*300) + float64(slot*7919%200)/100 }

func (s *scnServer) moved() map[string]*BusyLog {
	kb := map[string]map[int64]float64{}
	for _, d := range s.all() {
		kb[d] = map[int64]float64{}
	}
	for _, x := range s.ios(s.acts) {
		slot := int64(x.t) / 300
		if x.t < scnReadAt(slot) {
			slot--
		}
		kb[x.disk][slot] += x.kb
	}
	out := map[string]*BusyLog{}
	for d := range kb {
		out[d] = &BusyLog{}
		for i := int64(max(s.from, s.movedSince))/300 + 1; i < int64(s.now)/300; i++ {
			out[d].set(i, byte(min(100, math.Ceil(4*math.Log2(1+kb[d][i])))))
		}
	}
	return out
}

// record plays the history to a daemon, restarts it and asks for suggestions. With files everything comes through the
// files of emhttp and the kernel, and the daemon is not restarted.
func (s *scnServer) record(t *testing.T, sys string, files bool) (scnList, []byte) {
	t.Helper()
	dir, now, store := t.TempDir(), s.from, &scnStore{}
	ini, vars, md := filepath.Join(dir, "disks.ini"), filepath.Join(dir, "var.ini"), filepath.Join(dir, "mdstat")
	state, count, kb := map[string]string{}, map[string]Counters{}, map[string]float64{}
	for _, d := range s.all() {
		if state[d] = "asleep"; s.delayAt(d, s.now) == 0 {
			state[d] = "awake"
		}
		count[d] = Counters{}
	}
	written := map[string]string{} // files are slow on some systems
	put := func(p string, b []byte) {
		if string(b) != written[p] {
			must(t, os.WriteFile(p, b, 0o644))
			written[p] = string(b)
		}
	}
	put(ini, s.ini(state))
	put(vars, s.varIni(s.delayAt("", s.from)))
	start := func() *Monitor {
		m := New(Options{DataDir: "/x", Store: store, DisksIni: ini, VarIni: vars, Mdstat: md, SysClassBlock: sys, Defer: -1,
			Clock: func() float64 { return now }, CronLines: func() []string { return s.cron }})
		m.loc = utc8
		must(t, m.Discover())
		return m
	}
	m := start()
	look := func() { // one pass of the daemon
		if !files {
			m.Observe(count, state)
			m.housekeep()
			return
		}
		var b strings.Builder
		for i, d := range s.all() {
			fmt.Fprintf(&b, "rdevReads.%d=%d\nrdevWrites.%d=%d\n", i, count[d].Reads, i, count[d].Writes)
			put(filepath.Join(sys, scnDevice(i), "stat"), []byte(fmt.Sprintf("  %d 0 %.0f 0  0 0 0 0 0 0 0\n", count[d].Reads, 2*kb[d])))
		}
		put(md, []byte(b.String()))
		put(ini, s.ini(state))
		m.countAt = now // as if it had looked every 2 seconds
		m.Tick()
	}
	look()

	type step struct {
		t  float64
		do func()
	}
	var steps []step
	add := func(t float64, do func()) { steps = append(steps, step{t, do}) }
	access := func(a attrib.Access) {
		if !m.Paused() { // tracing is off
			m.OnAccess(a)
		}
	}
	for i := range s.acts {
		a := &s.acts[i]
		if a.p == nil {
			continue
		}
		n, _ := strconv.Atoi(strings.TrimPrefix(a.disk, "disk"))
		x := attrib.Access{T: a.t, Dev: dev(9, uint32(n)), Disk: !a.write, Write: a.write, Meta: a.path == "", Bytes: int64(a.kb * 1024), Proc: a.p.proc, Via: "direct"}
		echo := x
		echo.T, echo.Disk, echo.Via, echo.Meta, echo.Proc = a.t+a.late, true, "kernel", false, attrib.Proc{PID: 77, Comm: "kworker/u8:3", Kernel: true}
		if a.p.key == systemKey {
			add(echo.T, func() { access(echo) })
			continue
		}
		add(a.t, func() {
			// The name of a file is only looked up at these times, see Correlator.eager.
			if a.path != "" && (m.DevAsleep(x.Dev) || x.Write && m.WriteWakes(x.Dev) || m.JustWoke(x.Dev, x.Write, x.T)) {
				x.Path, x.Ino = "/mnt/"+a.disk+"/"+a.path, uint64(1000+a.p.proc.PID)
			}
			access(x)
		})
		if a.write && echo.T < s.now {
			add(echo.T, func() { access(echo) })
		}
	}
	for _, x := range s.ios(s.acts) {
		add(x.t, func() {
			c := count[x.disk]
			c.Reads++
			count[x.disk] = c
			kb[x.disk] += x.kb
		})
	}
	flip := func(t float64, d, to string) {
		if math.Mod(t, 300) < 3 { // not before the reading at scnReadAt
			t += 3
		}
		if t < s.now {
			add(t, func() { state[d] = to; look() })
		}
	}
	awake := s.awake(s.acts, func() float64 { return 2 + 58*s.r.Float64() }) // seen late
	for _, d := range s.all() {
		if s.delayAt(d, s.now) == 0 {
			continue
		}
		for _, c := range awake[d] {
			flip(c[0]+4+6*s.r.Float64(), d, "awake")
			flip(c[1], d, "asleep")
		}
	}
	for _, p := range s.pauses {
		add(p, func() { m.Pause(720) })
	}
	for _, p := range s.noted {
		add(p, func() { m.Note("x", 30) })
	}
	if s.changed > 0 {
		add(s.changed, func() {
			put(vars, s.varIni(s.def))
			put(ini, append(s.ini(state), '\n'))
			must(t, m.Sample())
		})
	}
	if files {
		for i := int64(s.from)/300 + 1; i <= int64(s.now)/300; i++ {
			if at := scnReadAt(i); at < s.now {
				add(at, look)
			}
		}
	}
	sort.SliceStable(steps, func(i, j int) bool { return steps[i].t < steps[j].t })
	for _, x := range steps {
		now = x.t
		x.do()
	}
	now = s.now
	m.Stop()
	if !files {
		var all map[string]json.RawMessage
		must(t, json.Unmarshal(store.b, &all))
		all["moved"], _ = json.Marshal(s.moved())
		store.b, _ = json.Marshal(all)
		now += 5
		m = start()
		m.Observe(count, state)
	}
	code, _, body := m.Serve("GET", "/api/advice", nil)
	var out scnList
	if err := json.Unmarshal(body, &out); err != nil || code != 200 {
		t.Fatalf("%d %v %s", code, err, body)
	}
	return out, store.b
}

// ---------------------------------------------------------------- the cases

type scnCase struct {
	name  string
	days  float64
	build func(s *scnServer)

	first   string   // ID, or how it begins, of the suggestion that must come first; "" = there must be none
	also    []string // others that may be there. A longer delay always may, unless not says so, if it comes true
	not     []string
	how     string // must be part of its how; with "!" in front: must not
	text    string
	note    string // must be part of the note
	useless string // changing only this program must save next to nothing in the model
}

func scnRead(kb float64, disks ...string) scnDo { return scnDo{disks: disks, kb: kb, small: true} }

func scnWrite(kb float64, disks ...string) scnDo {
	return scnDo{disks: disks, kb: kb, small: true, write: true}
}

func (d scnDo) in(path string) scnDo { d.path = path; return d }

const scnEnd = 99 // days: until now

var scnFind = []scnCase{
	{name: "a container looks every 20 minutes", days: 9, first: "idle:container:sonarr", text: "Container sonarr", how: "once a day", build: func(s *scnServer) {
		s.every(s.container("sonarr"), 0, scnEnd, 20, scnRead(300, "disk1"))
		s.films(s.container("jellyfin"), .7, "disk2", "disk3")
	}},
	{name: "hourly looks beside films on the same disk", days: 10, first: "idle:container:photos", text: "fewer wake-ups", build: func(s *scnServer) {
		s.every(s.container("photos"), 0, scnEnd, 60, scnRead(200, "disk1"))
		s.films(s.container("jellyfin"), .7, "disk1")
	}},
	{name: "looks beside films, a big copy at night and people", days: 9, first: "idle:container:sonarr", build: func(s *scnServer) {
		s.every(s.container("sonarr"), 0, scnEnd, 25, scnRead(200, "disk1"))
		s.films(s.container("jellyfin"), .6, "disk1")
		s.job(s.script("copy", "0 3 * * *"), 3, 40, scnDo{disks: []string{"disk1"}, kb: 400000})
		s.people(s.smbd(), 9, 23, 200, 0, scnRead(4000, "disk1", "disk2"))
	}},
	{name: "folder caching on every disk", days: 9, first: "idle:plugin:dynamix.cache.dirs", text: "disk3", how: "fewer folders", build: func(s *scnServer) {
		s.every(s.plugin("dynamix.cache.dirs", "scripts/cache_dirs -w"), 0, scnEnd, 10, scnRead(40, "disk1", "disk2", "disk3"))
		s.films(s.container("jellyfin"), .5, "disk1")
	}},
	{name: "a script of the server every 20 minutes", days: 9, first: "idle:script:report", how: "every 20 minutes", build: func(s *scnServer) {
		s.clockwork(s.script("report", "*/20 * * * *"), 20, scnRead(100, "disk1", "disk2"))
		s.people(s.smbd(), 9, 23, 300, 0, scnRead(9000, "disk3"))
	}},
	{name: "a script of the server four times a day", days: 10, first: "idle:script:check", how: "several times a day", build: func(s *scnServer) {
		s.clockwork(s.script("check", "0 */6 * * *"), 360, scnRead(100, "disk1", "disk2", "disk3"))
		s.films(s.container("jellyfin"), .5, "disk1")
	}},
	{name: "a log on the array, and an SSD pool", days: 9, first: "idle:container:logger", text: "parity", how: "Primary storage", build: func(s *scnServer) {
		s.every(s.container("logger"), 0, scnEnd, 12, scnWrite(20, "disk2"))
		s.films(s.container("jellyfin"), .6, "disk1")
	}},
	{name: "a log on the array, no pool", days: 9, first: "idle:container:logger", text: "parity", how: "!Primary storage", build: func(s *scnServer) {
		s.pool = false
		s.every(s.container("logger"), 0, scnEnd, 12, scnWrite(20, "disk2"))
	}},
	{name: "five containers write now and then", days: 14, first: "idle:parity", text: "parity", how: "Primary storage", build: func(s *scnServer) {
		for i, n := range []string{"notes", "photos", "paperless", "recorder", "gitea"} {
			s.chance(s.container(n), 330, scnWrite(60, s.data[i%3]))
		}
	}},
	{name: "people save small files on the array", days: 10, first: "idle:parity", text: "Container nextcloud", how: "Primary storage", build: func(s *scnServer) {
		s.people(s.container("nextcloud"), 7, 24, 60, .2, scnWrite(200, "disk1", "disk2"))
	}},
	{name: "turbo write: one log keeps all disks awake", days: 9, first: "idle:container:logger", text: "disk3", build: func(s *scnServer) {
		s.turbo = true
		s.every(s.container("logger"), 0, scnEnd, 20, scnWrite(30, "disk1"))
	}},
	{name: "a delay of three hours", days: 10, first: "idle:container:photos", build: func(s *scnServer) {
		s.def = 3 * 3600
		s.every(s.container("photos"), 0, scnEnd, 60, scnRead(200, "disk2"))
	}},
	{name: "new since six days", days: 14, first: "idle:container:sonarr", build: func(s *scnServer) {
		s.every(s.container("sonarr"), 7.5, scnEnd, 20, scnRead(300, "disk1"))
		s.films(s.container("jellyfin"), .7, "disk1", "disk2")
	}},
	{name: "four days of records", days: 4, first: "idle:container:sonarr", not: []string{"delay"}, build: func(s *scnServer) {
		s.every(s.container("sonarr"), 0, scnEnd, 15, scnRead(300, "disk1"))
	}},
	{name: "two causes on different disks, the bigger one first", days: 9, first: "idle:container:sonarr", also: []string{"idle:container:photos"}, build: func(s *scnServer) {
		s.every(s.container("photos"), 0, scnEnd, 60, scnRead(300, "disk3"))
		s.every(s.container("sonarr"), 0, scnEnd, 20, scnRead(300, "disk1", "disk2"))
	}},
	{name: "Docker files on the array", days: 10, first: "files", text: "appdata on disk1", how: "Mover action = Array to pool", build: func(s *scnServer) {
		j := s.container("jellyfin")
		s.every(j, 0, scnEnd, 12, scnRead(60, "disk1").in("appdata/jellyfin/library.db"))
		s.every(s.container("immich"), 0, scnEnd, 9, scnWrite(30, "disk1").in("appdata/immich/db.log"))
		s.every(s.container("notes"), 0, scnEnd, 15, scnRead(20, "disk1").in("appdata/notes/notes.db"))
		s.films(j, .6, "disk2")
	}},
	{name: "a VM on the array", days: 9, first: "files", text: "domains on disk2", build: func(s *scnServer) {
		s.every(s.vm("win"), 0, scnEnd, 6, scnWrite(80, "disk2").in("domains/win/vdisk1.img"))
		s.films(s.container("jellyfin"), .5, "disk1")
	}},
	{name: "one disk set to never", days: 9, first: "never", text: "disk3", how: "Spin down delay", build: func(s *scnServer) {
		s.delay["disk3"] = 0
		s.films(s.container("jellyfin"), .8, "disk1", "disk2")
		s.people(s.smbd(), 18, 23, 100, 0, scnRead(5000, "disk3"))
	}},
	{name: "turbo write: moving one job would cost another its partner", days: 11, first: "together:script:backup", text: "Script sync|!media", build: func(s *scnServer) {
		s.turbo = true
		s.job(s.script("sync", "0 4 * * *"), 4, 5, scnDo{disks: []string{"disk1"}, kb: 20000})
		s.job(s.script("backup", "0 5 * * *"), 5, 5, scnDo{disks: []string{"disk3"}, kb: 20000, write: true})
		s.job(s.script("media", "12 5 * * *"), 5.2, 5, scnDo{disks: []string{"disk1", "disk2"}, kb: 20000})
	}},
	{name: "turbo write and Docker files on the array", days: 10, first: "files", build: func(s *scnServer) {
		s.turbo = true
		s.every(s.container("immich"), 0, scnEnd, 9, scnWrite(30, "disk1").in("appdata/immich/db.log"))
	}},
	{name: "a script that runs twice, and a job between", days: 11, first: "together", build: func(s *scnServer) {
		p := s.script("sync", "0 2 * * *")
		s.cron = append(s.cron, strings.Replace(s.cron[len(s.cron)-1], "0 2 * * *", "12 4 * * *", 1))
		s.job(p, 2, 5, scnDo{disks: []string{"disk1"}, kb: 20000})
		s.job(p, 4.2, 5, scnDo{disks: []string{"disk1"}, kb: 20000})
		s.job(s.container("media"), 3.1, 5, scnDo{disks: []string{"disk1"}, kb: 20000})
	}},
	{name: "a container that scans and writes", days: 10, first: "idle:container:photos", how: "set that to once a day", build: func(s *scnServer) {
		p := s.container("photos")
		s.every(p, 0, scnEnd, 20, scnRead(300, "disk1"))
		s.every(p, 0, scnEnd, 50, scnWrite(100, "disk1"))
	}},
	{name: "a poller, and notes that cut the time", days: 10, first: "idle:container:sonarr", text: "!fewer wake-ups", build: func(s *scnServer) {
		s.every(s.container("sonarr"), 0, scnEnd, 20, scnRead(300, "disk1"))
		for d := day0; d < s.now; d += 8 * 3600 {
			if d > s.from {
				s.noted = append(s.noted, d)
			}
		}
	}},
	{name: "two jobs one after the other", days: 11, first: "together", text: "Starting them together at about", build: func(s *scnServer) {
		s.job(s.container("media"), 3.1, 5, scnDo{disks: []string{"disk1", "disk2"}, kb: 20000})
		s.job(s.container("photos"), 4.5, 5, scnDo{disks: []string{"disk1"}, kb: 20000})
		s.films(s.smbd(), .5, "disk1")
	}},
	{name: "a script that can wait", days: 11, first: "wait:script:copy", text: "fewer wake-ups", how: "spinuptracer wait disk2 --max 20h", build: func(s *scnServer) {
		s.job(s.script("copy", "50 2 * * *"), 2.834, 6, scnDo{disks: []string{"disk2"}, kb: 20000})
		s.films(s.smbd(), 1, "disk2")
	}},
	{name: "a delay a little too short", days: 12, first: "delay:disk1", text: "instead of 30 minutes", build: func(s *scnServer) {
		p := s.smbd()
		for d := day0; d < s.now; d += 86400 {
			t := d + (18+s.r.Float64())*3600
			for i := 0; i < 5; i++ {
				s.long(p, t, 1, scnDo{disks: []string{"disk1"}, kb: 9000})
				t += (34 + 7*s.r.Float64()) * 60
			}
		}
	}},
}

// Removing one of several causes saves nothing here: only the set is worth a word, or nobody.
var scnOverlap = []scnCase{
	{name: "two containers, each enough to keep the disk awake", days: 9, first: "idle:container:radarr,container:sonarr", text: "together kept", useless: "container:sonarr", build: func(s *scnServer) {
		s.every(s.container("sonarr"), 0, scnEnd, 20, scnRead(200, "disk1"))
		s.every(s.container("radarr"), 0, scnEnd, 24, scnRead(200, "disk1"))
	}},
	{name: "three containers", days: 9, first: "idle:container:bazarr,container:radarr,container:sonarr", text: "saves little", useless: "container:radarr", build: func(s *scnServer) {
		s.every(s.container("sonarr"), 0, scnEnd, 20, scnRead(200, "disk1"))
		s.every(s.container("radarr"), 0, scnEnd, 24, scnRead(200, "disk1"))
		s.every(s.container("bazarr"), 0, scnEnd, 22, scnRead(200, "disk1"))
		s.films(s.container("jellyfin"), .7, "disk1")
	}},
	{name: "five containers: more changes than anybody makes", days: 9, useless: "container:e", build: func(s *scnServer) {
		for i, n := range []string{"a", "b", "c", "d", "e"} {
			s.every(s.container(n), 0, scnEnd, 19+float64(i), scnRead(200, "disk1"))
		}
	}},
	{name: "a computer on the network does the same", days: 9, useless: "container:sonarr", build: func(s *scnServer) {
		s.every(s.container("sonarr"), 0, scnEnd, 20, scnRead(200, "disk1"))
		s.every(s.smbd(), 0, scnEnd, 10, scnRead(50, "disk1"))
	}},
	{name: "the kernel writes to docker.img on the same disk", days: 9, useless: "container:sonarr", build: func(s *scnServer) {
		s.every(s.container("sonarr"), 0, scnEnd, 20, scnRead(200, "disk1"))
		s.every(s.kernel(), 0, scnEnd, 9, scnWrite(50, "disk1"))
	}},
	{name: "turbo write for the network reads the disk anyway", days: 9, useless: "container:sonarr", build: func(s *scnServer) {
		s.turbo = true
		s.every(s.container("sonarr"), 0, scnEnd, 20, scnRead(200, "disk1"))
		s.every(s.smbd(), 0, scnEnd, 8, scnWrite(50, "disk2"))
	}},
	{name: "something that no trace shows uses the disk too", days: 9, useless: "container:sonarr", build: func(s *scnServer) {
		s.every(s.container("sonarr"), 0, scnEnd, 120, scnRead(200, "disk1"))
		s.every(nil, 0, scnEnd, 15, scnRead(50, "disk1"))
	}},
}

var scnQuiet = []scnCase{
	{name: "turbo write: another job wakes the disk first anyway", days: 11, build: func(s *scnServer) {
		s.turbo = true
		s.job(s.script("backup", "0 5 * * *"), 5, 5, scnDo{disks: []string{"disk3"}, kb: 20000, write: true})
		s.job(s.script("media", "12 5 * * *"), 5.2, 5, scnDo{disks: []string{"disk1"}, kb: 20000})
		s.films(s.smbd(), 1, "disk1")
	}},
	{name: "without it the disk would only wake more often", days: 10, build: func(s *scnServer) {
		s.every(s.smbd(), 0, scnEnd, 40, scnRead(50, "disk1"))
		s.every(s.container("sonarr"), 0, scnEnd, 60, scnRead(100, "disk1"))
	}},
	{name: "a script that runs at two and at three would wait twice at once", days: 11, build: func(s *scnServer) {
		s.job(s.script("copy", "0 2,3 * * *"), 2, 65, scnDo{disks: []string{"disk2"}, kb: 20000})
		s.films(s.smbd(), 1, "disk2")
	}},
	{name: "film evenings", days: 14, build: func(s *scnServer) {
		s.films(s.container("jellyfin"), .8, "disk1", "disk2", "disk3")
		s.films(s.smbd(), .3, "disk1", "disk2", "disk3")
	}},
	{name: "a family from 6 to 1 o'clock", days: 9, build: func(s *scnServer) {
		s.people(s.container("photos"), 6, 25, 25, .3, scnRead(300, "disk1"))
		s.people(s.container("nextcloud"), 7, 24, 40, .2, scnRead(300, "disk2"))
		s.people(s.smbd(), 8, 23, 60, 0, scnRead(3000, "disk1", "disk3"))
	}},
	{name: "a holiday", days: 14, build: func(s *scnServer) {
		s.films(s.container("jellyfin"), .9, "disk1", "disk2")
		s.people(s.container("photos"), 7, 23, 60, .1, scnRead(300, "disk1"))
		s.acts = slices.DeleteFunc(s.acts, func(a scnAct) bool { return a.t > s.from+4*86400 && a.t < s.from+11*86400 })
	}},
	{name: "a copy that is made once", days: 9, build: func(s *scnServer) {
		s.long(s.container("importer"), s.from+3*86400, 36*60, scnDo{disks: []string{"disk1"}, kb: 200000, write: true})
		s.films(s.container("jellyfin"), .5, "disk2")
	}},
	{name: "slow small copies for one day and a half", days: 9, build: func(s *scnServer) {
		s.every(s.container("importer"), 7, 8.5, 5, scnRead(300, "disk1"))
		s.films(s.container("jellyfin"), .5, "disk2")
	}},
	{name: "it stopped four days ago", days: 12, build: func(s *scnServer) {
		s.every(s.container("sonarr"), 0, 8, 20, scnRead(300, "disk1"))
		s.films(s.container("jellyfin"), .6, "disk1", "disk2")
	}},
	{name: "the suggestion was followed: once a day since four days", days: 12, build: func(s *scnServer) {
		p := s.container("sonarr")
		s.every(p, 0, 8, 20, scnRead(300, "disk1"))
		s.every(p, 8, scnEnd, 1440, scnRead(300, "disk1"))
	}},
	{name: "a parity check", days: 9, build: func(s *scnServer) {
		s.long(nil, s.from+6*86400, 20*60, scnDo{disks: s.all(), kb: 9000000})
		s.films(s.container("jellyfin"), .6, "disk1", "disk2")
	}},
	{name: "the delay was changed two days ago", days: 12, not: []string{"delay"}, build: func(s *scnServer) {
		s.before, s.changed = 3*3600, s.now-2*86400
		s.every(s.container("sonarr"), 0, scnEnd, 60, scnRead(300, "disk1"))
		s.job(s.container("media"), 3.1, 5, scnDo{disks: []string{"disk2"}, kb: 20000})
		s.job(s.container("photos"), 4.5, 5, scnDo{disks: []string{"disk2"}, kb: 20000})
	}},
	{name: "two days of records", days: 2.2, not: []string{"delay"}, note: "there are 2 so far", build: func(s *scnServer) {
		s.every(s.container("sonarr"), 0, scnEnd, 20, scnRead(300, "disk1"))
		s.films(s.container("jellyfin"), .7, "disk2")
	}},
	{name: "three days, and jobs at night", days: 3.6, not: []string{"delay"}, note: "there are 3 so far", build: func(s *scnServer) {
		s.job(s.container("media"), 3.1, 5, scnDo{disks: []string{"disk1", "disk2"}, kb: 20000})
		s.job(s.container("photos"), 4.5, 5, scnDo{disks: []string{"disk1"}, kb: 20000})
		s.job(s.script("copy", "50 1 * * *"), 1.834, 6, scnDo{disks: []string{"disk2"}, kb: 20000})
		s.films(s.smbd(), 1, "disk2")
	}},
	{name: "the amounts are recorded since yesterday only", days: 10, note: "so far", build: func(s *scnServer) {
		s.movedSince = s.now - 1.5*86400
		s.every(s.container("sonarr"), 0, scnEnd, 20, scnRead(300, "disk1"))
	}},
	{name: "use at any time, some times a day", days: 14, build: func(s *scnServer) {
		s.pool = false
		s.chance(s.container("photos"), 300, scnRead(300, "disk1"))
		s.chance(s.container("notes"), 400, scnRead(300, "disk1", "disk2"))
		s.chance(s.smbd(), 500, scnRead(3000, "disk3"))
	}},
	{name: "torrents day and night", days: 9, build: func(s *scnServer) {
		s.every(s.container("qbittorrent"), 0, scnEnd, 2, scnDo{disks: []string{"disk1"}, kb: 12000})
	}},
	{name: "a radio day and night, and somebody who looks", days: 9, build: func(s *scnServer) {
		s.every(s.container("music"), 0, scnEnd, 1, scnDo{disks: []string{"disk1"}, kb: 2400})
		s.every(s.container("sonarr"), 0, scnEnd, 20, scnRead(200, "disk1"))
	}},
	{name: "a backup and the mover at night", days: 10, build: func(s *scnServer) {
		s.job(s.container("backup"), 2, 50, scnDo{disks: []string{"disk1"}, kb: 200000, write: true, path: "appdata/backup/today.tar"})
		s.job(s.mover(), 2.3, 30, scnDo{disks: []string{"disk1"}, kb: 200000, write: true})
	}},
	{name: "a film at the same time every evening, and a job after it", days: 11, build: func(s *scnServer) {
		p := s.container("jellyfin")
		for d := day0; d < s.now; d += 86400 {
			s.long(p, d+(20.5+.3*(s.r.Float64()-.5))*3600, 100, scnDo{disks: []string{"disk1"}, kb: 30000})
		}
		s.job(s.container("photos"), 23.3, 5, scnDo{disks: []string{"disk1"}, kb: 20000})
	}},
	{name: "one job at night, and nothing else on that disk", days: 11, build: func(s *scnServer) {
		s.job(s.script("copy", "50 2 * * *"), 2.834, 6, scnDo{disks: []string{"disk2"}, kb: 20000})
		s.films(s.container("jellyfin"), .7, "disk1")
	}},
	{name: "two jobs without a disk in common", days: 11, build: func(s *scnServer) {
		s.job(s.container("media"), 3.1, 5, scnDo{disks: []string{"disk1"}, kb: 20000})
		s.job(s.container("photos"), 4.5, 5, scnDo{disks: []string{"disk2"}, kb: 20000})
	}},
	{name: "a computer on the network asks every 10 minutes", days: 9, build: func(s *scnServer) {
		s.every(s.smbd(), 0, scnEnd, 10, scnRead(100, "disk1", "disk2"))
	}},
	{name: "nobody has a spin-down delay", days: 9, not: []string{"delay"}, note: "never spin down", build: func(s *scnServer) {
		s.def = 0
		s.every(s.container("sonarr"), 0, scnEnd, 20, scnRead(300, "disk1"))
	}},
	{name: "tracing paused half of the time", days: 9, build: func(s *scnServer) {
		for d := .1; d < 9; d++ {
			s.pauses = append(s.pauses, s.from+d*86400)
		}
		s.people(s.container("photos"), 8, 23, 60, 0, scnRead(300, "disk1"))
		s.films(s.container("jellyfin"), .6, "disk1")
	}},
}

// check returns everything that is wrong with the answer, and what the first suggestion said and what came true.
func (c *scnCase) check(s *scnServer, got scnList) (bad []string, said, real float64) {
	fail := func(f string, a ...any) { bad = append(bad, fmt.Sprintf(f, a...)) }
	begins := func(id string, with []string) bool {
		return slices.ContainsFunc(with, func(w string) bool { return id == w || strings.HasPrefix(id, w+":") })
	}
	late, seen := false, map[string]bool{}
	for i, a := range got.Advice {
		show := fmt.Sprintf("%s: %s", a.ID, a.Text)
		allowed := begins(a.ID, c.also) || c.first != "" && begins(a.ID, []string{c.first}) || strings.HasPrefix(a.ID, "delay:")
		if !allowed || begins(a.ID, c.not) {
			fail("must not be there: %s", show)
		}
		x, y, wrong := s.judge(a)
		if wrong != "" {
			fail("%s: %s", wrong, show)
		}
		if i == 0 {
			said, real = x, y
		}
		if a.Lose == "" || a.How == "" || a.Days <= 0 || a.Days > 14.1 || !begins(a.ID, []string{a.Kind}) || seen[a.ID] {
			fail("incomplete, or twice: %+v", a)
		}
		seen[a.ID] = true
		if strings.Contains(a.Text+a.How+a.Lose, "/mnt/") || strings.Contains(a.Text, "times less") || strings.Contains(a.Text, "times more") {
			fail("wording: %s", show)
		}
		if a.Kind == "delay" {
			late = true
			for _, b := range got.Advice {
				if b.Kind != "delay" && strings.Contains(b.Text, strings.TrimPrefix(a.ID, "delay:")) {
					fail("%s although %s is about that disk", a.ID, b.ID)
				}
			}
		} else if late {
			fail("a delay comes before %s", a.ID)
		}
	}
	if len(got.Advice) > 10 {
		fail("%d suggestions", len(got.Advice))
	}
	if !strings.Contains(got.Note, c.note) {
		fail("note %q", got.Note)
	}
	if c.first == "" {
		return
	}
	if len(got.Advice) == 0 {
		fail("nothing was found, want %s", c.first)
		return
	}
	a := got.Advice[0]
	if !begins(a.ID, []string{c.first}) {
		fail("first is %s, want %s", a.ID, c.first)
		return
	}
	for _, x := range strings.Split(c.text, "|") {
		if not, isNot := strings.CutPrefix(x, "!"); strings.Contains(a.Text, not) == isNot {
			fail("no %q in: %s", x, a.Text)
		}
	}
	if not, isNot := strings.CutPrefix(c.how, "!"); strings.Contains(a.How, not) == isNot && c.how != "" {
		fail("how, want %q: %s", c.how, a.How)
	}
	return
}

func TestScenarios(t *testing.T) {
	sys := scnSys(t)
	type score struct {
		ok         int
		said, real float64
	}
	groups := []struct {
		name  string
		cases []scnCase
	}{{"find", scnFind}, {"overlap", scnOverlap}, {"quiet", scnQuiet}}
	scores := map[string]*score{}
	for _, g := range groups {
		for i := range g.cases {
			scores[g.cases[i].name] = &score{}
		}
	}
	t.Run("on", func(t *testing.T) {
		for _, g := range groups {
			for i := range g.cases {
				c := &g.cases[i]
				t.Run(g.name+"/"+c.name, func(t *testing.T) {
					t.Parallel()
					sc, example := scores[c.name], ""
					for seed := int64(1); seed <= scnSeeds; seed++ {
						s := scnNew(seed, c.days)
						c.build(s)
						if c.useless != "" { // is the case what it says?
							exact := func() float64 { return 0 }
							h0, _ := s.sums(s.awake(s.acts, exact), s.from, s.all())
							h1, _ := s.sums(s.awake(s.without([]string{c.useless}, false), exact), s.from, s.all())
							if h0-h1 > .1*h0 {
								t.Fatalf("the model saves %.1f of %.1f hours without %s", h0-h1, h0, c.useless)
							}
						}
						got, _ := s.record(t, sys, false)
						bad, said, real := c.check(s, got)
						if len(bad) == 0 {
							sc.ok++
							sc.said, sc.real = sc.said+said, sc.real+real
						} else if example == "" {
							example = fmt.Sprintf("server %d: %s", seed, strings.Join(bad, "\n\t"))
						}
					}
					if sc.ok < scnSeeds {
						t.Errorf("%d of %d servers are right\n\t%s", sc.ok, scnSeeds, example)
					}
				})
			}
		}
	})
	for _, g := range groups {
		for _, c := range g.cases {
			sc := scores[c.name]
			t.Logf("%-8s %d/%d  %-58s said %5.1f, true %5.1f", g.name, sc.ok, scnSeeds, c.name, sc.said/scnSeeds, sc.real/scnSeeds)
		}
	}
}

// The long way, through the files of emhttp and the kernel: the amounts recorded must be those the other cases are given,
// and the suggestion the same.
func TestScenarioRecording(t *testing.T) {
	c := scnCase{first: "idle:container:sonarr"}
	t.Parallel()
	s := scnNew(7, 3.5)
	s.every(s.container("sonarr"), 0, scnEnd, 25, scnRead(300, "disk1"))
	s.films(s.smbd(), 1, "disk2")
	s.job(s.script("copy", "0 3 * * *"), 3, 10, scnDo{disks: []string{"disk3"}, kb: 50000, write: true})
	got, saved := s.record(t, scnSys(t), true)
	var state struct {
		Moved map[string]*BusyLog `json:"moved"`
	}
	must(t, json.Unmarshal(saved, &state))
	for d, want := range s.moved() {
		bad := 0
		for i := int64(s.from)/300 + 2; i < int64(s.now)/300; i++ {
			if a, b := state.Moved[d].at(i), want.at(i); a < 0 || (a == 0) != (b == 0) || a-b > 1 || b-a > 1 {
				bad++
			}
		}
		if bad > 0 {
			t.Errorf("%s: %d of %d amounts are missing or wrong", d, bad, len(want.Pct))
		}
	}
	if bad, _, _ := c.check(s, got); len(bad) > 0 {
		t.Error(strings.Join(bad, "\n"))
	}
}
