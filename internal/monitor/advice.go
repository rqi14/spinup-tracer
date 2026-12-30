package monitor

import (
	"cmp"
	"fmt"
	"math"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// Suggestions worked out from the history. The plugin only points things out; it changes nothing by itself.

// Advice is one suggestion.
type Advice struct {
	ID    string  `json:"id"`              // stays the same while the suggestion does, so that a page can remember it was hidden
	Kind  string  `json:"kind"`            // files, never, idle, together, wait or delay
	Text  string  `json:"text"`            // what was seen, and what it would save
	How   string  `json:"how"`             // what to do
	Lose  string  `json:"lose"`            // what one loses by that
	Saves float64 `json:"saves_per_week"`  // wake-ups; below 0 when there would be more of them
	Hours float64 `json:"hours,omitempty"` // more sleep in the period, all disks added up; below 0 for less
	Days  float64 `json:"days"`            // the period

	score float64 // for the order
	keys  []string
	disks []string
}

const (
	adviceDays = 14
	minHistory = 5    // days
	sameTime   = 10.0 // minutes: a job that starts at a fixed time reaches the disk within this
	waitMax    = 20 * 3600
	maxJobs    = 12 // every pair is tried: 12 take a fraction of a second, 60 would take many
	minSaved   = 3  // wake-ups in the period, over all disks together
	maxAdvice  = 10 // the page shows the first ones that were not hidden
)

type useEvent struct {
	t   float64
	key string
}

// daily is a job that comes back at the same time of day.
type daily struct {
	key string
	at  float64 // minutes after midnight
	evs []useEvent
}

// poissonTail is the chance of n or more events where lambda are expected.
func poissonTail(n int, lambda float64) float64 {
	p, sum := math.Exp(-lambda), 0.0
	for i := 0; i < n; i++ {
		sum += p
		p *= lambda / float64(i+1)
	}
	return max(0, 1-sum)
}

// dailyJobs finds the times of day at which one program came back on more days than chance explains.
func dailyJobs(evs []useEvent, days float64, loc *time.Location) (out []daily) {
	if float64(len(evs)) > 3*days { // busy all day: not a job with a time
		return nil
	}
	for len(evs) >= 3 {
		best, bestDays := -1.0, 0
		in := func(from float64, e useEvent) bool { return math.Mod(minuteOf(e.t, loc)-from+1440, 1440) < sameTime }
		for _, s := range evs {
			seen, from := map[string]bool{}, minuteOf(s.t, loc)
			for _, e := range evs {
				if in(from, e) {
					seen[time.Unix(int64(e.t), 0).In(loc).Format("0102")] = true
				}
			}
			if len(seen) > bestDays {
				best, bestDays = from, len(seen)
			}
		}
		// Three times the number of windows in a day, because they can start anywhere.
		if bestDays < 3 || 3*1440/sameTime*poissonTail(bestDays, float64(len(evs))*sameTime/1440) > 0.02 {
			return out
		}
		j, rest := daily{key: evs[0].key, at: best}, []useEvent(nil)
		for _, e := range evs {
			if in(best, e) {
				j.evs = append(j.evs, e)
			} else {
				rest = append(rest, e)
			}
		}
		out, evs = append(out, j), rest
	}
	return out
}

func clock(min float64) string { return fmt.Sprintf("%02d:%02d", int(min)/60, int(min)%60) }

// count puts a rounded number before a word: "1 day", "9 days".
func count(n float64, what string) string {
	if n = math.Round(n); n != 1 {
		what += "s"
	}
	return fmt.Sprintf("%.0f %s", n, what)
}

func list(s []string) string {
	if len(s) < 2 {
		return strings.Join(s, "")
	}
	return strings.Join(s[:len(s)-1], ", ") + " and " + s[len(s)-1]
}

// use is one stretch in which a program used a disk, as recorded.
type use struct {
	disk, key string
	a, b      float64
}

// replay counts how often the disks have to wake for these uses: whenever one begins after the spin-down delay of the
// one before has passed. Comparing two replays tells what a change would have done on every disk, not just on one.
func replay(us []use, delay map[string]float64) map[string]int {
	if by := func(x, y use) int { return cmp.Compare(x.a, y.a) }; !slices.IsSortedFunc(us, by) {
		us = slices.Clone(us)
		slices.SortStableFunc(us, by)
	}
	n, until := map[string]int{}, map[string]float64{}
	for _, u := range us {
		if end, ok := until[u.disk]; !ok || u.a > end {
			n[u.disk]++
		}
		until[u.disk] = max(until[u.disk], u.b+delay[u.disk])
	}
	return n
}

func total(us []use, delay map[string]float64) (n int) {
	for _, c := range replay(us, delay) {
		n += c
	}
	return n
}

// run is one run of a job: the uses that belong to it, as indexes into the history.
type run struct {
	at    float64
	uses  []int
	disks map[string]bool
}

type job struct {
	key   string
	at    float64 // minutes after midnight
	disks []string
	runs  []run
}

const runLen = 2 * 3600 // what a program begins to use this long after its start still belongs to the run

// joined puts the uses of all programs that are no jobs together: only when they hold a disk matters, and there can be
// very many of them. The kernel's own stay apart, see awakeWithout.
func joined(us []use, jobs map[string][]float64, delay map[string]float64) (out []use) {
	type class struct {
		disk   string
		kernel bool
	}
	last := map[class]int{}
	for _, u := range us { // sorted by time
		if jobs[u.key] != nil {
			out = append(out, u)
			continue
		}
		c := class{u.disk, !isProgram(u.key)}
		if i, ok := last[c]; ok && u.a <= out[i].b+delay[u.disk] {
			out[i].b = max(out[i].b, u.b)
			continue
		}
		if u.key = "program:"; c.kernel {
			u.key = systemKey
		}
		last[c] = len(out)
		out = append(out, u)
	}
	return out
}

func isProgram(key string) bool {
	return key != systemKey && key != commandsKey && !strings.HasPrefix(key, "unknown:")
}

// findJobs returns the programs that run at a fixed time of day, with the disks they need, and the history their runs
// refer to.
func findJobs(us []use, delay map[string]float64, days float64, loc *time.Location) (_ []use, out []job) {
	evs := map[string][]useEvent{}
	for _, u := range us { // sorted by time
		if !isProgram(u.key) {
			continue
		}
		if e := evs[u.key]; len(e) == 0 || u.a-e[len(e)-1].t >= sameTime*60 {
			evs[u.key] = append(e, useEvent{u.a, u.key})
		}
	}
	all := map[string][]float64{}
	for key, ev := range evs {
		for _, d := range dailyJobs(ev, days, loc) {
			for _, e := range d.evs {
				all[key] = append(all[key], e.t)
			}
		}
	}
	us = joined(us, all, delay)
	for key, starts := range all {
		sort.Float64s(starts)
		var runs []run
		for _, t := range starts {
			if len(runs) > 0 && t-runs[len(runs)-1].at < runLen { // the same run getting to its next disk
				continue
			}
			r := run{at: t, disks: map[string]bool{}}
			for i, u := range us {
				if u.key != key || u.a > t+runLen || u.b < t {
					continue
				}
				r.disks[u.disk] = true
				if u.a >= t {
					r.uses = append(r.uses, i)
				}
			}
			runs = append(runs, r)
		}
		for _, j := range splitByTime(key, runs, loc) {
			n := map[string]int{}
			for _, r := range j.runs {
				for d := range r.disks {
					n[d]++
				}
			}
			for d, c := range n {
				if 2*c >= len(j.runs) {
					j.disks = append(j.disks, d)
				}
			}
			sortDisks(j.disks)
			out = append(out, j)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].at != out[j].at {
			return out[i].at < out[j].at
		}
		return out[i].key < out[j].key
	})
	return us, out
}

// splitByTime tells the runs of one program at different times of day apart.
func splitByTime(key string, runs []run, loc *time.Location) (out []job) {
next:
	for _, r := range runs {
		m := minuteOf(r.at, loc)
		for i := range out {
			if math.Abs(apart(m, out[i].at)) <= 60 {
				out[i].runs = append(out[i].runs, r)
				continue next
			}
		}
		out = append(out, job{key: key, at: m, runs: []run{r}})
	}
	kept := out[:0]
	for _, j := range out {
		if len(j.runs) >= 3 {
			kept = append(kept, j)
		}
	}
	return kept
}

func minuteOf(t float64, loc *time.Location) float64 {
	l := time.Unix(int64(t), 0).In(loc)
	return float64(l.Hour()*60+l.Minute()) + float64(l.Second())/60
}

// apart is b-a on the clock, -720 to 720 minutes.
func apart(b, a float64) float64 { return math.Mod(b-a+2160, 1440) - 720 }

// move returns the history with a run started at another time.
func move(us []use, r run, by float64) []use {
	us = append([]use(nil), us...)
	for _, i := range r.uses {
		us[i].a += by
		us[i].b += by
	}
	return us
}

// regular: it still runs, and may be moved. What a container does at about the same time of day can be somebody who
// watches a film every evening, so there it has to be as exact as a clock.
func (j *job) regular(now float64, loc *time.Location) bool {
	typ, _, _ := strings.Cut(j.key, ":")
	if !nameable(j.key) || now-j.runs[len(j.runs)-1].at >= 4*86400 {
		return false
	}
	if typ != "container" {
		return true
	}
	var off []float64
	for _, r := range j.runs {
		off = append(off, apart(minuteOf(r.at, loc), j.at))
	}
	slices.Sort(off)
	mid, n := off[len(off)/2], 0
	for _, x := range off {
		if math.Abs(x-mid) <= 3 {
			n++
		}
	}
	return len(off) >= 5 && 5*n >= 4*len(off)
}

// sure: the replay was wrong by at most half of what it promises. off is by how many wake-ups it misses what happened.
func sure(saved int, disks []string, off map[string]float64) bool {
	sum := 0.0
	for _, d := range disks {
		sum += off[d]
	}
	return saved >= minSaved && float64(saved) >= 2*sum
}

// together: jobs with disks in common that would wake them less often if they started at the same time.
func together(us []use, jobs []job, cron []cronJob, delay, off map[string]float64, days float64) (a *Advice) {
	same := func(a, b string) bool { // they start together already, and one only gets to the disks later
		for i := range cron {
			for k := range cron {
				if cron[i].key == a && cron[k].key == b && cron[i].expr == cron[k].expr {
					return true
				}
			}
		}
		return false
	}
	base := total(us, delay)
	for _, to := range jobs {
		cur, n, moved := us, base, []job{}
		for _, j := range jobs {
			if d := math.Abs(apart(to.at, j.at)); j.key == to.key || slices.ContainsFunc(moved, func(x job) bool { return x.key == j.key }) || d < sameTime || d > 180 || same(j.key, to.key) {
				continue
			}
			next := cur
			for _, r := range j.runs {
				by := apart(to.at, j.at) * 60 // the new time holds on days without the other job too
				for _, q := range to.runs {
					if math.Abs(q.at-r.at) < 4*3600 {
						by = q.at - r.at
						break
					}
				}
				next = move(next, r, by)
			}
			if c := total(next, delay); c <= n-minSaved {
				cur, n, moved = next, c, append(moved, j)
			}
		}
		keys, disks := []string{to.key}, slices.Clone(to.disks)
		for _, j := range moved {
			keys, disks = append(keys, j.key), append(disks, j.disks...)
		}
		slices.Sort(disks)
		disks = slices.Compact(disks)
		saves := float64(base-n) * 7 / days
		if len(moved) == 0 || a != nil && saves <= a.Saves || !sure(base-n, disks, off) {
			continue
		}
		var parts, names []string
		for _, j := range moved {
			names = append(names, groupLabel(j.key))
			parts = append(parts, fmt.Sprintf("%s first uses %s at about %s", groupLabel(j.key), list(j.disks), clock(j.at)))
		}
		parts = append(parts, fmt.Sprintf("%s first uses %s at about %s", groupLabel(to.key), list(to.disks), clock(to.at)))
		a = &Advice{ID: "together:" + to.key + ":" + strings.Join(names, ","), Kind: "together", Saves: saves, Days: days, score: saves, keys: keys, disks: disks,
			Text: fmt.Sprintf("%s. Had all begun at about %s, there would have been about %d fewer wake-ups in the last %s.", list(parts), clock(to.at), base-n, count(days, "day")),
			How:  fmt.Sprintf("Change the time of %s to that of %s, where it is set.", list(names), groupLabel(to.key)),
			Lose: "They then run at the same time. Check first that none needs another to be finished, and that none stops another, as a backup that stops containers does."}
	}
	return a
}

// onlyRuns: the script does not also run at other times. A line in it would hold up those runs too, and could let two
// of them go on at the same moment.
func onlyRuns(us []use, j job) bool {
	for _, u := range us {
		if u.key != j.key {
			continue
		}
		in := false
		for _, r := range j.runs {
			in = in || u.b >= r.at && u.a <= r.at+runLen
		}
		if !in {
			return false
		}
	}
	return true
}

// awakeWithout is the first moment from t on, before end, at which other programs hold all the disks awake; -1 if none.
func awakeWithout(us []use, r run, key string, disks []string, delay map[string]float64, end float64) float64 {
	own := map[int]bool{}
	for _, i := range r.uses {
		own[i] = true
	}
	hold := map[string][]cut{}
	for i, u := range us {
		// What only the kernel did can be an echo of the job itself.
		if !own[i] && u.key != key && isProgram(u.key) {
			hold[u.disk] = append(hold[u.disk], cut{u.a, u.b + delay[u.disk]})
		}
	}
	held := func(t float64) bool {
		for _, d := range disks {
			ok := false
			for _, c := range hold[d] {
				ok = ok || c.a <= t && t < c.b
			}
			if !ok {
				return false
			}
		}
		return true
	}
	if held(r.at) {
		return r.at
	}
	best := -1.0
	for _, d := range disks { // all become awake at the moment the last of them does
		for _, c := range hold[d] {
			if c.a > r.at && c.a < end && (best < 0 || c.a < best) && held(c.a) {
				best = c.a
			}
		}
	}
	return best
}

// userFile: the script that a command line runs is the user's own, and in a place where reading it wakes no disk: the flash
// drive or an SSD pool. Those of the system are in memory.
func userFile(cmd string, disks []*diskHistory) bool {
	if strings.Contains(cmd, "/boot/config/plugins/user.scripts/scripts/") || strings.Contains(cmd, "/tmp/user.scripts/") {
		return true
	}
	for i, w := range strings.Fields(cmd) {
		if i == 0 && interpreters[path.Base(w)] != "" || strings.HasPrefix(w, "-") {
			continue
		}
		if strings.HasPrefix(w, "/boot/") {
			return true
		}
		p, ok := strings.CutPrefix(w, "/mnt/")
		pool, _, sub := strings.Cut(p, "/")
		return ok && sub && !contains([]string{"user", "user0", "disks", "remotes", "addons", "rootshare"}, pool) &&
			!slices.ContainsFunc(disks, func(d *diskHistory) bool { return d.name == pool })
	}
	return false
}

// ownScripts returns the shell scripts that can take another line, see userFile.
func ownScripts(wakes []Wake, cron []cronJob, disks []*diskHistory) map[string]bool {
	own := map[string]bool{}
	note := func(cmd string) {
		cmd = unquote.Replace(cmd)
		if userFile(cmd, disks) {
			j := scriptKey(cmd)
			own[j] = own[j] || strings.HasPrefix(j, "script:") && !notShell.MatchString(cmd)
		}
	}
	for i := range cron {
		note(cron[i].cmd)
	}
	for i := range wakes {
		for _, p := range wakes[i].chain {
			note(p)
		}
	}
	return own
}

var notShell = regexp.MustCompile(`(?:^|[/\s])(?:python[0-9.]*|perl|php|ruby|node)\s|\.(?:py|pl|php|rb|js)(?:\s|$)`)

// canWait: a script that could have waited until something else had woken all the disks it needs.
func canWait(us []use, jobs []job, own map[string]bool, skip []string, often func(key string) bool, delay, off map[string]float64, days, now float64) (a *Advice) {
	base := total(us, delay)
	for _, j := range jobs {
		if contains(skip, j.key) || !own[j.key] || often(j.key) || len(j.disks) == 0 || !onlyRuns(us, j) {
			continue
		}
		cur, found, runs := us, 0, 0
		for _, r := range j.runs {
			end := r.at + waitMax
			t := awakeWithout(cur, r, j.key, j.disks, delay, end)
			if t < 0 && end > now { // not known yet
				continue
			}
			runs++
			if t < 0 {
				t = end
			} else {
				found++
			}
			cur = move(cur, r, t-r.at)
		}
		saved := base - total(cur, delay)
		if saves := float64(saved) * 7 / days; sure(saved, j.disks, off) && 2*found >= runs && (a == nil || saves > a.Saves) {
			it := "it awake"
			if len(j.disks) > 1 {
				it = "them all awake at the same time"
			}
			a = &Advice{ID: "wait:" + j.key, Kind: "wait", Saves: saves, Days: days, score: saves, keys: []string{j.key}, disks: j.disks,
				Text: fmt.Sprintf("%s runs at about %s and uses %s. On %d of %d days within 20 hours something else had %s. Waiting for that, there would have been about %d fewer wake-ups in the last %s.", groupLabel(j.key), clock(j.at), list(j.disks), found, runs, it, saved, count(days, "day")),
				How:  "If it is not urgent, add this as the second line of the script, below #!/bin/bash: spinuptracer wait " + strings.Join(j.disks, " ") + " --max 20h",
				Lose: "It can run up to 20 hours later, also when you start it by hand. If the array is stopped meanwhile it goes on waiting, so it has to check afterwards that its folders are there."}
		}
	}
	return a
}

// AdviceList is what the page shows. Suggestions about jobs need to know every disk a job uses, also those that were
// awake already, and so days on which that was recorded.
type AdviceList struct {
	Advice []Advice `json:"advice"`
	Note   string   `json:"note,omitempty"` // why there are none, or not more
	Days   float64  `json:"recorded_days"`
	Need   int      `json:"needed_days"`
	Fixed  []Fixed  `json:"fixed"`
}

// Fixed is a job that wakes disks: started by a schedule of the host, or seen at the same time of day again and again.
// It comes from the wake-ups alone, which are kept from the first day on, so it says which disks the job woke, not which
// others it uses.
type Fixed struct {
	At       string         `json:"at,omitempty"`       // hh:mm
	Schedule string         `json:"schedule,omitempty"` // in words, when it is known
	Cron     string         `json:"cron,omitempty"`     // the expression
	Who      string         `json:"who"`
	Woke     map[string]int `json:"woke"` // wake-ups per disk
	Days     int            `json:"days"`
	Last     float64        `json:"last"`
	days     map[string]bool
}

func (f *Fixed) add(w *Wake, loc *time.Location) {
	if f.Woke == nil {
		f.Woke, f.days = map[string]int{}, map[string]bool{}
	}
	f.Woke[w.Disk]++
	f.Last = max(f.Last, w.T)
	f.days[time.Unix(int64(w.T), 0).In(loc).Format("0102")] = true
	f.Days = len(f.days)
}

// fixedJobs lists them by time of day. One wake-up is enough when a schedule explains it, else it takes 3 days.
func fixedJobs(all []Wake, cron []cronJob, days float64, loc *time.Location) []Fixed {
	type entry struct {
		j   *cronJob
		key string
	}
	planned := map[entry]*Fixed{}
	var wakes []Wake
	for i := range all {
		w := &all[i]
		j := cronOf(w, cron, loc)
		if j == nil {
			wakes = append(wakes, *w)
			continue
		}
		e := entry{j, w.group}
		if planned[e] == nil {
			when, at := j.words()
			planned[e] = &Fixed{At: at, Schedule: when, Cron: j.expr, Who: groupLabel(w.group)}
		}
		planned[e].add(w, loc)
	}
	evs := map[string][]useEvent{}
	for _, w := range wakes { // sorted by time; one run can wake several disks
		if e := evs[w.group]; isProgram(w.group) && (len(e) == 0 || w.T-e[len(e)-1].t >= sameTime*60) {
			evs[w.group] = append(e, useEvent{w.T, w.group})
		}
	}
	out := []Fixed{}
	for _, f := range planned {
		out = append(out, *f)
	}
	for key, ev := range evs {
		for _, d := range dailyJobs(ev, days, loc) {
			f := Fixed{At: clock(d.at), Who: groupLabel(key)}
			for i := range wakes {
				if w := &wakes[i]; w.group == key && math.Mod(minuteOf(w.T, loc)-d.at+1440, 1440) < sameTime {
					f.add(w, loc)
				}
			}
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := &out[i], &out[j]
		if a.At != b.At {
			return a.At != "" && (b.At == "" || a.At < b.At) // without a time of its own: last
		}
		return a.Who+a.Cron < b.Who+b.Cron
	})
	return out
}

// Advise returns the suggestions, worked out at most every ten minutes: they change slowly, and a page can ask often.
func (m *Monitor) Advise() AdviceList {
	m.adviceMu.Lock()
	defer m.adviceMu.Unlock()
	if now := m.clock(); m.adviceAt == 0 || now-m.adviceAt >= 600 || now < m.adviceAt {
		m.advice, m.adviceAt = m.advise(), now
	}
	return m.advice
}

// history is what the suggestions are worked out from: a copy, so that nothing has to wait meanwhile.
type history struct {
	now, from float64 // from: when the uses recorded begin, or two weeks ago
	loc       *time.Location
	disks     []*diskHistory
	pool      bool    // there is an SSD pool
	method    string  // see useBook.writeMethod
	def       float64 // the default spin-down delay; 0 = never, or not known
	trs       []Transition
	wakes     []Wake
	cron      []cronJob
	notes     []Note // pauses too
	perDay    map[string]float64
}

type diskHistory struct {
	name, typ string
	known     bool // the delay is
	own       bool // it is not the default
	delay     float64
	since     float64 // when it was changed
	asleep    bool
	spans     map[string][]span // by program
	apps      map[string]appUse
	moved     *BusyLog // nil = nothing known

	from  float64 // since when the uses, the amounts moved and the delay are all known
	awake []cut   // from then on, without pauses and notes
}

func (h *history) days(from float64) float64 { return (h.now - from) / 86400 }

func (m *Monitor) history() *history {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.clock()
	m.readDelaysLocked(now)
	from := now - adviceDays*86400
	h := &history{now: now, from: max(from, m.uses.from), loc: m.loc, pool: slices.ContainsFunc(m.pool.devs, func(d poolDev) bool { return d.mounted }), method: m.uses.writeMethod,
		def: float64(m.uses.defDelay), trs: slices.Clone(m.transitions), notes: slices.Clone(m.notes)}
	for i := range m.wakes {
		if w := &m.wakes[i]; w.T >= from && !w.Expected && len(w.Attribution) > 0 {
			w.groupLocked()
			h.wakes = append(h.wakes, *w)
		}
	}
	for _, n := range m.order {
		x := m.disks[n]
		d := &diskHistory{name: n, typ: x.typ, known: x.delayKnown, own: x.ownDelay, delay: float64(x.delay), since: float64(m.delays[n][1]),
			asleep: x.state == "asleep", spans: map[string][]span{}, apps: map[string]appUse{}, from: now}
		for k, s := range m.uses.spans[n] {
			i := 0
			for i < len(s) && float64(s[i][1]) < h.from {
				i++
			}
			if i < len(s) {
				d.spans[k] = slices.Clone(s[i:])
			}
			if b := m.uses.about[k]; b != nil && b.App[n].Last > 0 {
				d.apps[k] = b.App[n]
			}
		}
		if l := m.moved[n]; l != nil {
			d.moved = &BusyLog{l.From, slices.Clone(l.Pct)}
			d.from = min(now, max(h.from, d.since, float64(l.From*busyStep)))
			d.awake = awakePieces(m.transitions, m.notes, n, d.from, now, false)
		}
		h.disks = append(h.disks, d)
	}
	return h
}

// nameable tells which programs a suggestion may be about: those whose settings the user can change. The mover has to
// write to the array, and these three plugins are the web interface of Unraid itself.
func nameable(key string) bool {
	switch key {
	case "plugin:dynamix", "plugin:dynamix.docker.manager", "plugin:dynamix.vm.manager":
		return false
	}
	typ, name, _ := strings.Cut(key, ":")
	return contains([]string{"container", "plugin", "script", "cron"}, typ) && !moverName.MatchString(name)
}

var moverName = regexp.MustCompile(`(?:^|[^a-z])mover`) // not "remover"

// noted: a note or a pause covers a part of this time.
func (h *history) noted(a, b float64) bool {
	return slices.ContainsFunc(h.notes, func(n Note) bool { return n.T0 <= b && a <= n.T1 })
}

// jobs returns the suggestions about programs that run at a fixed time, without those in skip.
func (h *history) jobs(skip []string) (out []Advice) {
	since := h.from
	for _, d := range h.disks {
		if d.known && d.delay > 0 {
			since = max(since, d.since) // a replay goes by one delay
		}
	}
	days := h.days(since)
	if days < minHistory {
		return nil
	}
	delay, off := map[string]float64{}, map[string]float64{}
	var us, ok []use
	for _, d := range h.disks {
		if !d.known || d.delay == 0 {
			continue
		}
		delay[d.name] = d.delay
		for k, s := range h.usesOf(d) {
			for _, v := range s {
				if float64(v[1]) >= since && !h.noted(float64(v[0]), float64(v[1])) {
					us = append(us, use{d.name, k, float64(v[0]), float64(v[1])})
				}
			}
		}
	}
	slices.SortFunc(us, func(x, y use) int {
		return cmp.Or(cmp.Compare(x.a, y.a), cmp.Compare(x.disk, y.disk), cmp.Compare(x.key, y.key))
	})
	// Where the replay does not come out near what really happened (disks put to sleep by hand, tracing paused),
	// it cannot tell what a change would do either.
	got := replay(us, delay)
	fits := map[string]bool{}
	for d := range delay {
		real := 0
		for _, tr := range h.trs {
			if tr.Disk == d && tr.To == "awake" && !tr.Base && tr.T >= since && !h.noted(tr.T, tr.T) {
				real++
			}
		}
		off[d] = math.Abs(float64(got[d] - real))
		fits[d] = off[d] <= max(2, float64(real)/4)
	}
	for _, u := range us {
		if fits[u.disk] {
			ok = append(ok, u)
		}
	}
	// A job that uses a disk which is left out is left out too: what is known of it is not all.
	bad := map[string]bool{}
	for _, u := range us {
		bad[u.key] = bad[u.key] || !fits[u.disk]
	}
	ok, jobs := findJobs(ok, delay, days, h.loc)
	jobs = slices.DeleteFunc(jobs, func(j job) bool { return bad[j.key] || contains(skip, j.key) || !j.regular(h.now, h.loc) })
	sort.SliceStable(jobs, func(i, j int) bool { return len(jobs[i].runs) > len(jobs[j].runs) })
	jobs = jobs[:min(len(jobs), maxJobs)]
	sort.SliceStable(jobs, func(i, j int) bool { return jobs[i].at < jobs[j].at })
	var used []string
	if a := together(ok, jobs, h.cron, delay, off, days); a != nil {
		out, used = append(out, *a), a.keys
	}
	if a := canWait(ok, jobs, ownScripts(h.wakes, h.cron, h.disks), used, h.often, delay, off, days, h.now); a != nil {
		out = append(out, *a)
	}
	return out
}

// advise returns the suggestions that would have saved most.
func (m *Monitor) advise() AdviceList {
	h := m.history()
	h.cron = parseCrontab(m.o.CronLines())
	out := AdviceList{Advice: []Advice{}, Days: max(0, h.days(h.from)), Need: minHistory, Fixed: []Fixed{}}
	if len(h.wakes) > 0 {
		out.Fixed = fixedJobs(h.wakes, h.cron, h.days(h.wakes[0].T), h.loc)
	}
	as := h.files()
	as = append(as, h.idle(as)...)
	as = append(as, h.never()...)
	var keys, disks []string
	for _, a := range as {
		keys = append(keys, a.keys...)
	}
	as = append(as, h.jobs(keys)...)
	for _, a := range as {
		disks = append(disks, a.disks...)
	}
	as = append(as, h.longerDelays(disks)...)
	rank := map[string]int{"files": 0, "never": 1, "delay": 3}
	slices.SortStableFunc(as, func(a, b Advice) int {
		ra, ok := rank[a.Kind]
		if !ok {
			ra = 2
		}
		rb, ok := rank[b.Kind]
		if !ok {
			rb = 2
		}
		return cmp.Or(ra-rb, cmp.Compare(b.score, a.score), cmp.Compare(a.ID, b.ID))
	})
	out.Advice = append(out.Advice, as[:min(len(as), maxAdvice)]...)
	out.Note = h.note(len(as) == 0)
	return out
}

// note says why there are no suggestions, or perhaps not all.
func (h *history) note(none bool) string {
	array, never, moved := 0, 0, 0.0
	for _, d := range h.disks {
		if d.typ == "Parity" || d.typ == "Data" {
			if array++; d.known && d.delay == 0 {
				never++
			}
		}
		if d.moved != nil {
			moved = max(moved, h.days(float64(d.moved.From*busyStep)))
		}
	}
	uses := h.days(h.from)
	switch {
	case none && array > 0 && never == array:
		return "All disks are set to never spin down, so nothing can be suggested."
	case moved < minIdle || uses < minHistory:
		so := "there is less than one so far"
		if n := math.Floor(min(moved, uses)); n == 1 {
			so = "there is 1 so far"
		} else if n > 1 {
			so = fmt.Sprintf("there are %.0f so far", n)
		}
		return fmt.Sprintf("Most suggestions need %d to %d days of records; %s.", minIdle, minHistory, so)
	case none:
		return "Nothing to suggest. Top causes shows what kept the disks awake."
	}
	return ""
}
