package monitor

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// Suggestions worked out from the history. The plugin only points things out; it changes nothing by itself.

// Advice is one suggestion. Saves is the number of wake-ups a week it would have avoided in the past two weeks.
type Advice struct {
	ID    string  `json:"id"`   // stays the same while the suggestion does, so that a page can remember it was hidden
	Text  string  `json:"text"` // what was seen, and what it would save
	How   string  `json:"how"`  // what to do
	Saves float64 `json:"saves_per_week"`
}

const (
	adviceDays = 14
	minHistory = 5    // days
	sameTime   = 10.0 // minutes: a job that starts at a fixed time reaches the disk within this
	waitMax    = 20 * 3600
	maxJobs    = 20 // every pair is tried: 20 take a fraction of a second, 60 would take many
	minSaved   = 3  // wake-ups in the period, over all disks together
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

func times(n float64) string {
	if r := int(n + 0.5); r > 1 {
		return fmt.Sprintf("%d times", r)
	}
	return "once"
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
	us = append([]use(nil), us...)
	sort.SliceStable(us, func(i, j int) bool { return us[i].a < us[j].a })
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
			sort.Strings(j.disks)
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

// together: jobs with disks in common that would wake them less often if they started at the same time.
func together(us []use, jobs []job, delay map[string]float64, weeks float64) (a *Advice, used map[string]bool) {
	base := total(us, delay)
	for _, to := range jobs {
		cur, n, moved := us, base, []job{}
		for _, j := range jobs {
			if d := math.Abs(apart(to.at, j.at)); j.key == to.key || d < sameTime || d > 180 {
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
		saves := float64(base-n) / weeks
		if len(moved) == 0 || a != nil && saves <= a.Saves {
			continue
		}
		used = map[string]bool{to.key: true}
		var parts, names []string
		for _, j := range moved {
			used[j.key] = true
			names = append(names, groupLabel(j.key))
			parts = append(parts, fmt.Sprintf("%s starts at about %s and uses %s", groupLabel(j.key), clock(j.at), list(j.disks)))
		}
		parts = append(parts, fmt.Sprintf("%s starts at about %s and uses %s", groupLabel(to.key), clock(to.at), list(to.disks)))
		a = &Advice{ID: "together:" + to.key + ":" + strings.Join(names, ","), Saves: saves,
			Text: fmt.Sprintf("%s. All started at about %s, the disks would wake about %s less a week.", list(parts), clock(to.at), times(saves)),
			How:  fmt.Sprintf("Change the time of %s to that of %s, where it is set.", list(names), groupLabel(to.key))}
	}
	return a, used
}

// onlyRuns: the script does not also run at other times. A line in it would hold up those runs too, and could let two
// of them go on at the same moment.
func onlyRuns(us []use, j job) bool {
	other, last := 0, -1e18
	for _, u := range us {
		if u.key != j.key {
			continue
		}
		in := false
		for _, r := range j.runs {
			in = in || u.b >= r.at && u.a <= r.at+runLen
		}
		if !in {
			if u.a-last > runLen {
				other++
			}
			last = u.a
		}
	}
	return 5*other <= len(j.runs)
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

// ownScripts returns the scripts that belong to the user: they are kept on the flash drive or a pool, while those of
// the system are in memory. Only the user's own can take another line.
func ownScripts(wakes []Wake, cron []cronJob) map[string]bool {
	own := map[string]bool{}
	note := func(cmd string) {
		cmd = strings.NewReplacer(`"`, "", `'`, "").Replace(cmd)
		if strings.Contains(cmd, "/boot/config/plugins/user.scripts/scripts/") || strings.Contains(cmd, "/tmp/user.scripts/") || strings.Contains(cmd, "/mnt/") || strings.Contains(cmd, "/boot/") {
			j := scriptKey(cmd)
			own[j] = own[j] || strings.HasPrefix(j, "script:")
		}
	}
	for i := range cron {
		note(cron[i].cmd)
	}
	for i := range wakes {
		for _, p := range causeOf(wakes[i]).chain {
			note(p)
		}
	}
	return own
}

// canWait: a script that could have waited until something else had woken all the disks it needs.
func canWait(us []use, jobs []job, own, skip map[string]bool, delay map[string]float64, weeks, now float64) (a *Advice) {
	base := total(us, delay)
	for _, j := range jobs {
		if skip[j.key] || !own[j.key] || len(j.disks) == 0 || !onlyRuns(us, j) {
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
		if saves := float64(saved) / weeks; saved >= minSaved && 2*found >= runs && (a == nil || saves > a.Saves) {
			it := "it awake"
			if len(j.disks) > 1 {
				it = "them all awake at the same time"
			}
			a = &Advice{ID: "wait:" + j.key, Saves: saves,
				Text: fmt.Sprintf("%s runs at about %s and uses %s. On %d of %d days within 20 hours something else had %s. Waiting for that, the disks would wake about %s less a week.", groupLabel(j.key), clock(j.at), list(j.disks), found, runs, it, times(saves)),
				How:  "If it is not urgent, put this line at the start of the script: spinuptracer wait " + strings.Join(j.disks, " ") + " --max 20h"}
		}
	}
	return a
}

// longerDelay works out what a longer spin-down delay would have done: a sleep shorter than the extra time would not
// have happened, and every other one would have begun that much later.
func longerDelay(disk string, segs []Segment, delay, weeks float64) (a *Advice) {
	prevSaved, prevCost := 0.0, 0.0
	for _, d := range []float64{45, 60, 120, 180} {
		more, saved, cost, sleeps := d*60-delay, 0.0, 0.0, 0.0
		if more < 600 {
			continue
		}
		for i, s := range segs {
			if s.State != "asleep" || i == 0 || segs[i-1].State != "awake" || i+1 == len(segs) || segs[i+1].State != "awake" {
				continue
			}
			if p := segs[i-1]; i > 1 && p.T1-p.T0 < delay-120 { // put to sleep by hand: the delay has no say in that
				continue
			}
			sleeps++
			if l := s.T1 - s.T0; l < more {
				saved++
				cost += l
			} else {
				cost += more
			}
		}
		// Worth it: a fifth of the wake-ups gone, and each one, compared with the next shorter delay, for at most an
		// hour more awake.
		if saved < 4 || saved < sleeps/5 || saved <= prevSaved || cost-prevCost > (saved-prevSaved)*3600 {
			continue
		}
		prevSaved, prevCost = saved, cost
		a = &Advice{ID: fmt.Sprintf("delay:%s:%.0f", disk, d), Saves: saved / weeks,
			Text: fmt.Sprintf("%s often wakes soon after it fell asleep. With a spin-down delay of %.0f instead of %.0f minutes it would wake about %s less a week, and be awake about %.0f hours longer.", disk, d, delay/60, times(saved/weeks), cost/3600/weeks),
			How:  fmt.Sprintf("Main, click %s, Spin down delay.", disk)}
	}
	return a
}

// smallWrites: a program whose writes to a data disk keep waking the parity disk.
func smallWrites(parity string, wakes []Wake, weeks, now float64) (a *Advice) {
	n, last := map[string]float64{}, map[string]*Wake{}
	for i := range wakes {
		if w := &wakes[i]; w.Disk == parity && causeOf(*w).kind != "no-io" { // a guess: nothing was seen being written
			n[w.group]++
			last[w.group] = w
		}
	}
	for k, c := range n {
		// The mover has to write to the array, a command run over ssh has no settings, and what stopped days ago is over.
		if c < 4 || strings.HasPrefix(k, "ssh:") || now-last[k].T > 4*86400 || k == "" || !isProgram(k) || strings.Contains(k, "mover") || a != nil && (c/weeks < a.Saves || c/weeks == a.Saves && k > a.ID) {
			continue
		}
		var at Attribution
		how := "If you have an SSD pool, make it the primary storage of the share it writes to; the mover then takes the files to the array."
		if json.Unmarshal(last[k].Attribution, &at) == nil && len(at.Dirtiers) > 0 && at.Dirtiers[0].Via == "direct" {
			how = "It writes to /mnt/disk... directly. Written to an SSD pool first, the files could go to the array together."
		}
		a = &Advice{ID: k, Saves: c / weeks, How: how,
			Text: fmt.Sprintf("%s wrote to the array and woke %s by that about %s a week.", groupLabel(k), parity, times(c/weeks))}
	}
	if a != nil {
		a.ID = "writes:" + a.ID
	}
	return a
}

// AdviceList is what the page shows. Suggestions about jobs need to know every disk a job uses, also those that were
// awake already, and so days on which that was recorded.
type AdviceList struct {
	Advice []Advice `json:"advice"`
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

// advise returns the suggestions that would have saved most, at most three.
func (m *Monitor) advise() AdviceList {
	m.mu.Lock()
	now := m.clock()
	m.readDelaysLocked(now)
	from := now - adviceDays*86400
	var wakes []Wake
	for i := range m.wakes {
		if w := &m.wakes[i]; w.T >= from && !w.Expected && len(w.Attribution) > 0 {
			w.groupLocked()
			wakes = append(wakes, *w)
		}
	}
	trs := append([]Transition(nil), m.transitions...)
	since := max(from, m.uses.from)
	delay, never := map[string]float64{}, map[string]bool{}
	var us []use
	var data, parity []string
	for _, n := range m.order {
		d := m.disks[n]
		if d.typ == "Parity" {
			parity = append(parity, n)
		} else {
			data = append(data, n)
		}
		if never[n] = !d.delayKnown || d.delay == 0; never[n] {
			continue
		}
		delay[n] = float64(d.delay)
		for k, s := range m.uses.spans[n] {
			for _, v := range s {
				if float64(v[1]) >= since {
					us = append(us, use{n, k, float64(v[0]), float64(v[1])})
				}
			}
		}
	}
	loc := m.loc
	m.mu.Unlock()

	out := AdviceList{Advice: []Advice{}, Days: max(0, now-since) / 86400, Need: minHistory, Fixed: []Fixed{}}
	cron := parseCrontab(m.o.CronLines())
	if len(wakes) > 0 {
		out.Fixed = fixedJobs(wakes, cron, (now-wakes[0].T)/86400, loc)
	}
	add := func(a *Advice) {
		if a != nil {
			out.Advice = append(out.Advice, *a)
		}
	}
	if out.Days >= minHistory {
		// Where the replay does not come out near what really happened (disks put to sleep by hand, tracing paused),
		// it cannot tell what a change would do either.
		var ok []use
		got := replay(us, delay)
		fits := map[string]bool{}
		for d := range delay {
			real := 0
			for _, tr := range trs {
				if tr.Disk == d && tr.To == "awake" && !tr.Base && tr.T >= since {
					real++
				}
			}
			fits[d] = math.Abs(float64(got[d]-real)) <= max(2, float64(real)/4)
		}
		for _, u := range us {
			if fits[u.disk] {
				ok = append(ok, u)
			}
		}
		sort.Slice(ok, func(i, j int) bool {
			if ok[i].a != ok[j].a {
				return ok[i].a < ok[j].a
			}
			return ok[i].disk+ok[i].key < ok[j].disk+ok[j].key
		})
		// A job that uses a disk which is left out is left out too: what is known of it is not all.
		var jobs []job
		ok, found := findJobs(ok, delay, out.Days, loc)
	next:
		for _, j := range found {
			for _, u := range us {
				if u.key == j.key && !fits[u.disk] {
					continue next
				}
			}
			jobs = append(jobs, j)
		}
		sort.SliceStable(jobs, func(i, j int) bool { return len(jobs[i].runs) > len(jobs[j].runs) })
		jobs = jobs[:min(len(jobs), maxJobs)]
		sort.SliceStable(jobs, func(i, j int) bool { return jobs[i].at < jobs[j].at })
		weeks := out.Days / 7
		a, used := together(ok, jobs, delay, weeks)
		add(a)
		add(canWait(ok, jobs, ownScripts(wakes, cron), used, delay, weeks, now))
	}
	if len(wakes) > 0 && now-wakes[0].T >= minHistory*86400 {
		weeks := (now - wakes[0].T) / 86400 / 7
		for _, n := range parity { // follows the data disks
			if !never[n] {
				add(smallWrites(n, wakes, weeks, now))
			}
		}
		for _, n := range data {
			if !never[n] {
				add(longerDelay(n, segments(trs, n, wakes[0].T, now), delay[n], weeks))
			}
		}
	}
	sort.SliceStable(out.Advice, func(i, j int) bool { return out.Advice[i].Saves > out.Advice[j].Saves })
	out.Advice = out.Advice[:min(len(out.Advice), 3)]
	return out
}
