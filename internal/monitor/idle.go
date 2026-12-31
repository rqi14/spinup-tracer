package monitor

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
)

// Disks kept awake for next to nothing, and what could be done about it.

const (
	smallSlot = 44 // code of 2 MB in 5 minutes, see movedCode: speech at 64 kbit/s is 2.4 MB, any film far more
	minIdle   = 3  // days on which it was seen, and hours saved, before something is said
	nightGap  = 3.25 * 3600
	maxSet    = 4 // more changes than that nobody makes
)

type piece struct {
	cut
	kb float64 // at most
}

// idleHold cuts from solo the time after every 5 minutes in which the disk moved more than a little, or is not known to
// have moved little, whoever did it. What is left was awake time for next to nothing.
func idleHold(solo []cut, delay float64, moved *BusyLog) (out []piece) {
	for _, c := range solo {
		a, kb := c.a, 0.0
		put := func(b float64) {
			if b > a {
				out = append(out, piece{cut{a, b}, kb})
			}
			kb = 0
		}
		for s := int64(c.a-delay) / busyStep; s <= int64(c.b)/busyStep; s++ { // one shortly before still holds the disk
			if v := moved.at(s); v < 0 || v > smallSlot {
				put(min(float64(s*busyStep), c.b))
				a = max(a, float64((s+1)*busyStep)+delay)
			} else if float64((s+1)*busyStep) > c.a {
				kb += movedKB(v)
			}
		}
		put(c.b)
	}
	return out
}

// dayAndNight: on most days it never left the disk alone for longer than nightGap. People sleep, programs do not.
func dayAndNight(s []span, delay, from, now float64) bool {
	if delay >= nightGap {
		return false
	}
	first := now
	for _, x := range s {
		if float64(x[1]) >= from {
			first = min(first, float64(x[0]))
		}
	}
	if now-first >= 5*86400 {
		from = max(from, first)
	}
	days := int((now - from) / 86400)
	bad, at := make([]bool, days+1), from
	gap := func(a, b float64) {
		if b-a > nightGap {
			for d := int((a - from) / 86400); d <= int((b-from)/86400) && d < days; d++ {
				bad[d] = true
			}
		}
	}
	s = append([]span(nil), s...)
	sort.Slice(s, func(i, j int) bool { return s[i][0] < s[j][0] })
	for _, x := range s {
		if float64(x[1]) < from {
			continue
		}
		gap(at, float64(x[0]))
		at = max(at, float64(x[1]))
	}
	gap(at, now)
	good := 0
	for _, b := range bad[:days] {
		if !b {
			good++
		}
	}
	return good >= minIdle && 3*good >= 2*days
}

// spare is what one visit a day instead would have saved on one disk.
type spare struct {
	day         map[int]float64 // hours by day, counted back from now
	hours, kb   float64
	kept        float64 // hours it held the disk for next to nothing
	wakes       int
	bare        int // wakes, if it were not used at all instead: below 0 when there would be more of them
	first, last float64
}

// visits a day are left, which hold the disk for visit hours together.
func spareOf(ps []piece, awake []cut, visit, now float64, visits int) (r spare) {
	r.day = map[int]float64{}
	i := 0
	for _, p := range ps {
		for i < len(awake) && awake[i].b < p.b {
			i++
		}
		if i < len(awake) {
			alone, done := p.a <= awake[i].a+120, p.b >= awake[i].b-120
			if alone && done {
				r.wakes++ // the disk woke for this only
			} else if !alone && !done {
				r.wakes-- // without it the disk would have slept in between
			}
		}
		if r.first == 0 {
			r.first = p.a
		}
		r.last, r.kb, r.kept = p.b, r.kb+p.kb, r.kept+(p.b-p.a)/3600
		for a := p.a; a < p.b; {
			d := int((now - a) / 86400) // the day ends at now-d*86400
			b := min(p.b, now-float64(d)*86400)
			if b <= a {
				d--
				b = min(p.b, now-float64(d)*86400)
			}
			r.day[d] += (b - a) / 3600
			a = b
		}
	}
	for d, h := range r.day {
		r.day[d] = max(0, h-visit)
		r.hours += r.day[d]
	}
	r.bare = r.wakes
	r.wakes -= visits * len(r.day)
	return r
}

// steady: seen on several days, not mostly on one of them, all along, and still going on.
func (r *spare) steady(now float64) bool {
	n, most, late := 0, 0.0, 0.0
	mid := (now - (r.first+r.last)/2) / 86400
	for d, h := range r.day {
		if h > 0 {
			n++
		}
		most = max(most, h)
		if float64(d)+.5 < mid {
			late += h
		}
	}
	return r.day[0]+r.day[1] > 0 && n >= minIdle && 2*most <= r.hours && 4*min(late, r.hours-late) >= r.hours && now-r.last < 3*86400 && r.hours >= 3 && r.hours >= 3*(now-r.first)/86400/7
}

func merged(spans map[string][]span, set []string) map[string][]span {
	m := map[string][]span{}
	for k, s := range spans {
		if contains(set, k) {
			m["set"] = append(m["set"], s...)
		} else {
			m[k] = s
		}
	}
	return m
}

func hoursOf(ps []piece) (h float64) {
	for _, p := range ps {
		h += (p.b - p.a) / 3600
	}
	return h
}

// idleOn finds who holds one disk for next to nothing: programs that do so alone, or else the two or three that only
// do so together. can tells which programs may be named.
func idleOn(spans map[string][]span, delay float64, awake []cut, moved *BusyLog, can func(key string) bool) map[string][]piece {
	var sum0, seen float64
	any, named := map[string][]span{}, map[string][]span{}
	for k, s := range spans {
		any["x"] = append(any["x"], s...)
		if k == systemKey {
			k = "program:kernel"
		}
		named[k] = s
	}
	spans = named
	for _, c := range awake {
		sum0 += c.b - c.a
	}
	if h := holdTimes(any, delay, awake)["x"]; h != nil {
		seen = h.total
	}
	if sum0-seen > max(3600, sum0/10) {
		return nil
	}
	out, hold := map[string][]piece{}, holdTimes(spans, delay, awake)

	var set []string
	sum := 0.0
	for k, h := range hold {
		if can(k) {
			set = append(set, k)
			if p := idleHold(h.solo, delay, moved); len(p) > 0 {
				out[k] = p
				sum += hoursOf(p)
			}
		}
	}
	if len(set) < 2 {
		return out
	}
	sort.Slice(set, func(i, j int) bool {
		a, b := hold[set[i]].total, hold[set[j]].total
		return a > b || a == b && set[i] < set[j]
	})
	try := func(n int) []piece {
		if h := holdTimes(merged(spans, set[:n]), delay, awake)["set"]; h != nil {
			return idleHold(h.solo, delay, moved)
		}
		return nil
	}
	all := hoursOf(try(len(set)))
	if sum >= all/2 {
		return out
	}
	for n := 2; n <= min(maxSet, len(set)); n++ {
		if p := try(n); hoursOf(p) >= .9*all {
			names := append([]string(nil), set[:n]...)
			sort.Strings(names)
			return map[string][]piece{strings.Join(names, "\x00"): p}
		}
	}
	return nil // more changes than anybody makes: no suggestion
}

// couldSleep: hours of sleep that a delay would have allowed while the disk was awake, from the amounts moved alone.
func couldSleep(moved *BusyLog, delay, from, now float64, awake []cut) (h float64) {
	n := 0.0
	for s := int64(from) / busyStep; s <= int64(now)/busyStep; s++ {
		if s < int64(now)/busyStep && moved.at(s) == 0 {
			n++
			continue
		}
		b := float64(s * busyStep)
		for _, c := range awake {
			h += max(0, min(b, c.b)-max(b-n*busyStep+delay, c.a)) / 3600
		}
		n = 0
	}
	return
}

// idleUses returns who used a disk, or nil when nothing can be said about what kept it awake.
func (h *history) idleUses(d *diskHistory) map[string][]span {
	sum := 0.0
	for _, c := range d.awake {
		sum += c.b - c.a
	}
	if !d.known || d.delay == 0 || d.moved == nil || sum < minIdle*3600 {
		return nil
	}
	// Uses of parity that are joined over a longer delay than that of this disk would hide who else woke it.
	if p := h.parity(); d.typ == "Data" && p != nil && h.method != "0" && h.method != "auto" &&
		(h.method != "1" || p.delay > d.delay || p.delay == 0 && d.delay < defaultDelay) {
		return nil
	}
	return h.usesOf(d)
}

func (h *history) parity() *diskHistory {
	for _, d := range h.disks {
		if d.typ == "Parity" {
			return d
		}
	}
	return nil
}

// usesOf returns who used a disk. With turbo write, every write to the array reads all data disks.
func (h *history) usesOf(d *diskHistory) map[string][]span {
	p := h.parity()
	if d.typ != "Data" || p == nil || h.method != "1" {
		return d.spans
	}
	uses := map[string][]span{}
	for k, s := range d.spans {
		uses[k] = s
	}
	for k, s := range p.spans {
		uses[k] = slices.Concat(uses[k], s)
	}
	return uses
}

// idleOf is what one program, or a set of them, was found to do on some disks.
type idleOf struct {
	keys          []string
	sets          int
	disks         []*diskHistory
	spare                 // summed up
	parity, other float64 // most hours saved on one disk
}

func (e *idleOf) add(o *idleOf) {
	for _, k := range o.keys {
		if !contains(e.keys, k) {
			e.keys = append(e.keys, k)
		}
	}
	for _, d := range o.disks {
		if !slices.Contains(e.disks, d) {
			e.disks = append(e.disks, d)
		}
	}
	e.hours, e.kept, e.kb, e.wakes, e.bare = e.hours+o.hours, e.kept+o.kept, e.kb+o.kb, e.wakes+o.wakes, e.bare+o.bare
	e.parity, e.other = max(e.parity, o.parity), max(e.other, o.other)
}

// often: the schedules of the server start it more than once on most days.
func (h *history) often(key string) bool {
	n, ok := h.perDay[key]
	if !ok {
		for i := range h.cron {
			if j := &h.cron[i]; j.key == key {
				for t := h.now - 7*86400; t < h.now; t += 60 {
					if j.fires(time.Unix(int64(t), 0).In(h.loc)) {
						n += 1. / 7
					}
				}
			}
		}
		if h.perDay == nil {
			h.perDay = map[string]float64{}
		}
		h.perDay[key] = n
	}
	return n >= 1.5
}

// visit is how many hours one run of a program holds a disk. A run is only as long as it looks when there are several
// a day: something that comes back within the delay all day long looks like a single one.
func (h *history) visit(d *diskHistory, uses []span) float64 {
	var l []float64
	for _, s := range uses {
		if float64(s[0]) >= d.from {
			l = append(l, float64(s[1]-s[0]))
		}
	}
	if slices.Sort(l); float64(len(l)) < 1.5*h.days(d.from) {
		return d.delay / 3600
	}
	return (l[len(l)/2] + d.delay) / 3600
}

// idle returns the suggestions about disks kept awake for next to nothing. The programs in files are dealt with there.
func (h *history) idle(files []Advice) (out []Advice) {
	bySet := map[string]*idleOf{}
	for _, d := range h.disks {
		uses := h.idleUses(d)
		can := func(k string) bool {
			for _, f := range files {
				if contains(f.keys, k) && (d.typ == "Parity" || d.typ == "Data" && h.method == "1" || contains(f.disks, d.name)) {
					return false
				}
			}
			// Every use of parity is a write, and an SSD pool helps whoever is behind it.
			return nameable(k) && (d.typ == "Parity" && h.pool || h.often(k) || dayAndNight(uses[k], d.delay, d.from, h.now))
		}
		for set, ps := range idleOn(uses, d.delay, d.awake, d.moved, can) {
			o := &idleOf{keys: strings.Split(set, "\x00"), disks: []*diskHistory{d}}
			visit := 0.0
			for _, k := range o.keys {
				visit += h.visit(d, uses[k])
			}
			if o.spare = spareOf(ps, d.awake, visit, h.now, len(o.keys)); !o.steady(h.now) {
				continue
			}
			woke := 0 // the ends of a note look like wake-ups, too
			for _, t := range h.trs {
				if t.Disk == d.name && t.To == "awake" && !t.Base && t.T >= d.from {
					woke++
				}
			}
			o.wakes, o.bare = min(o.wakes, woke), min(o.bare, woke)
			if o.hours+.5*float64(o.bare) <= 0 { // more wake-ups than the sleep is worth
				continue
			}
			if d.typ == "Parity" {
				o.parity = o.hours
			} else {
				o.other = o.hours
			}
			if bySet[set] == nil {
				bySet[set] = &idleOf{sets: 1}
			}
			bySet[set].add(o)
		}
	}
	all := slices.SortedFunc(maps.Values(bySet), func(a, b *idleOf) int {
		return cmp.Or(cmp.Compare(b.hours, a.hours), slices.Compare(a.keys, b.keys))
	})
	var parity *idleOf
	for _, e := range all {
		if h.pool && e.other == 0 { // one change of the shares is good for all of them
			if parity == nil {
				parity = &idleOf{}
			}
			parity.add(e)
			parity.sets++
			continue
		}
		out = append(out, h.idleAdvice("idle:"+strings.Join(e.keys, ","), e))
	}
	if parity != nil {
		out = append(out, h.idleAdvice("idle:parity", parity))
	}
	return out
}

func (h *history) idleAdvice(id string, e *idleOf) Advice {
	who, from := labels(e.keys), h.now
	var disks, unseen []string
	slices.SortStableFunc(e.disks, func(a, b *diskHistory) int { return cmp.Compare(a.typ, b.typ) }) // parity last
	for _, d := range e.disks {
		from, disks = min(from, d.from), append(disks, d.name)
		if !slices.ContainsFunc(h.trs, func(t Transition) bool { return t.Disk == d.name && t.To == "asleep" }) {
			unseen = append(unseen, d.name)
		}
	}
	text, end := who[0]+" alone", ""
	if e.sets > 1 {
		text = some(who) + ", at different times,"
	} else if len(who) > 1 {
		text, end = list(who)+" together", " Changing only some of them saves little."
	}
	sum := ""
	if len(disks) > 1 {
		sum = " (added up)"
	}
	days := h.days(from)
	text += fmt.Sprintf(" kept %s awake for about %s%s in the last %s, while less than %s were read or written. Without these visits, %s would have slept about %s more",
		list(disks), count(e.kept, "hour"), sum, count(days, "day"), amount(e.kb), list(disks), count(e.hours, "hour"))
	shown := 0
	if e.wakes >= 2 {
		shown = e.wakes
		text += fmt.Sprintf(", with about %d fewer wake-ups", shown)
	} else if e.bare <= -2 {
		shown = e.bare
		text += fmt.Sprintf(", but with about %d more wake-ups", -shown)
	}
	text += "." + end
	if len(unseen) > 0 {
		was, it := "was", "it"
		if len(unseen) > 1 {
			was, it = "were", "they"
		}
		text += fmt.Sprintf(" %s %s never seen asleep: check first that %s can spin down.", list(unseen), was, it)
	}
	a := Advice{ID: id, Kind: "idle", Text: text, Saves: float64(shown) * 7 / days, Hours: e.hours, Days: days, keys: e.keys, disks: disks}
	a.score = (e.hours + .5*float64(shown)) * 7 / days
	var hows, loses []string
	for _, k := range e.keys {
		how, lose := h.remedy(k, e)
		if !contains(hows, how) {
			hows = append(hows, how)
		}
		if !contains(loses, lose) {
			loses = append(loses, lose)
		}
	}
	a.How, a.Lose = strings.Join(hows, " "), strings.Join(loses, " ")
	return a
}

// remedy tells what to do about one of the programs of e, and what one loses by it.
func (h *history) remedy(key string, e *idleOf) (how, lose string) {
	it, once := "it", "New files, backups or alerts then wait up to a day."
	if len(e.keys) > 1 {
		it = groupLabel(key)
	}
	switch {
	case strings.Contains(key, "cache.dirs") || strings.Contains(key, "cache_dirs"):
		return "Let " + it + " include fewer folders.", "Those folders are read from the disk when somebody opens them."
	case h.often(key):
		return "A schedule of the server starts " + it + " " + h.when(key) + ". If nothing depends on that, such as alerts or fan control, set it to once a day where it is set (your own scripts: Settings, User Scripts).", once
	case h.pool && e.parity > 0 && 2*e.parity >= e.other:
		scan := ""
		if e.other > 0 {
			scan = " If it also scans or checks at an interval, set that to once a day."
		}
		return "Shares, the share it writes to: Primary storage = your SSD pool, Secondary storage = Array, Mover action = pool to Array. Set a minimum free space for the pool first. This helps only for new files written through the share. A log or database that keeps changing needs a share that stays on the pool. Do not do this for backups of the pool itself." + scan,
			"New files have no parity protection until the mover has run, and the pool needs room for all new files of that share."
	}
	how = "If it scans, syncs or checks at an interval, set that to once a day. If it has to be there all the time (sharing files, a database), only keeping its files off this disk helps, for example on an SSD pool. Otherwise leave it as it is."
	if strings.HasPrefix(key, "container:") && strings.Contains(strings.ToLower(key), "syncthing") {
		how += " In Syncthing: the folder, Edit, Advanced, Full Rescan Interval = 86400 (seconds). Leave Watch for Changes on."
	}
	return how, once
}

// when says in words how often the schedules of the server start a program, if they agree and there are words for it.
func (h *history) when(key string) string {
	said := ""
	for i := range h.cron {
		j := &h.cron[i]
		if j.key != key {
			continue
		}
		if w, _ := j.words(); w == j.expr || said != "" && w != said {
			return "several times a day"
		} else {
			said = w
		}
	}
	if said == "" {
		return "several times a day"
	}
	return said
}

// files: containers and VMs that keep an array disk awake day and night, with their own files on it. They are looked at
// as one program, as only moving all of the files lets the disk sleep.
func (h *history) files() []Advice {
	if !h.pool {
		return nil
	}
	var disks, shares []string
	var sum spare
	held, from := map[string]float64{}, h.now
	for _, d := range h.disks {
		uses := h.idleUses(d)
		if d.typ != "Data" || uses == nil {
			continue
		}
		var set, on []string
		for k, a := range d.apps {
			if typ, _, _ := strings.Cut(k, ":"); (typ == "container" || typ == "vm") && a.Last-a.First >= 2*86400 && h.now-float64(a.Last) < 3*86400 && dayAndNight(uses[k], d.delay, d.from, h.now) {
				set, on = append(set, k), append(on, a.Share)
			}
		}
		if len(set) == 0 {
			continue
		}
		ps := idleOn(merged(uses, set), d.delay, d.awake, d.moved, func(k string) bool { return k == "set" })["set"]
		r := spareOf(ps, d.awake, d.delay/3600, h.now, 1)
		if !r.steady(h.now) {
			continue
		}
		disks, shares, from = append(disks, d.name), append(shares, on...), min(from, d.from)
		sum.hours, sum.kept, sum.kb = sum.hours+r.hours, sum.kept+r.kept, sum.kb+r.kb
		for _, k := range set {
			for _, s := range uses[k] {
				held[k] += float64(s[1]-s[0]) + d.delay
			}
		}
	}
	if len(disks) == 0 {
		return nil
	}
	slices.Sort(shares)
	shares = slices.Compact(shares)
	keys := slices.SortedFunc(maps.Keys(held), func(a, b string) int { return cmp.Or(cmp.Compare(held[b], held[a]), cmp.Compare(a, b)) })
	who, they, share, added := " uses", "It", " share ", ""
	if len(keys) > 1 {
		who, they = " use", "Together they"
	}
	if len(shares) > 1 {
		share = " shares "
	}
	if len(disks) > 1 {
		added = " (added up)"
	}
	days := h.days(from)
	return []Advice{{ID: "files", Kind: "files", Days: days, score: sum.hours, keys: keys, disks: disks,
		Text: fmt.Sprintf("%s%s files of the%s%s on %s. %s kept %s awake for about %s%s in the last %s, while less than %s were read or written.",
			some(labels(keys)), who, share, list(shares), list(disks), they, list(disks), count(sum.kept, "hour"), added, count(days, "day"), amount(sum.kb)),
		How:  "Only if the whole share fits on the pool: compare its size on the Shares page with the free space of the pool. Make a backup first. Containers and VMs with a path that names a disk, such as disk1, need the user share there instead: change that first. Shares, " + list(shares) + ": Primary storage = your SSD pool, Secondary storage = Array, Mover action = Array to pool. In Settings, turn off Docker and the VM Manager (stopping the containers is not enough). On the Main page, press the Move button. Wait until it has finished, which can take hours, then turn them on again. Files that exist in both places are not moved.",
		Lose: "It takes room on the pool, and parity does not protect files there, so keep a backup."}}
}

// early names containers and VMs with files on an array disk, on the first days: most servers whose disks never sleep have
// this. It says no more than what was seen; from then on files() decides.
func (h *history) early() (out []string) {
	if !h.pool || h.days(h.from) >= minIdle {
		return nil
	}
	for _, d := range h.disks {
		if d.typ != "Data" {
			continue
		}
		share, keys := "", []string(nil)
		for k, a := range d.apps {
			if typ, _, _ := strings.Cut(k, ":"); (typ == "container" || typ == "vm") && a.Last-a.First >= 3*3600 && h.now-float64(a.Last) < 86400 {
				share, keys = max(share, a.Share), append(keys, k)
			}
		}
		if len(keys) > 0 {
			slices.Sort(keys)
			out = append(out, fmt.Sprintf("First finding, not certain yet: %s used files of the share %s on %s again and again. Files of containers and VMs belong on an SSD pool; on an array disk they can keep it awake all day.", some(labels(keys)), share, d.name))
		}
	}
	return out
}

// never: array disks with a setting of their own not to spin down, while others do.
func (h *history) never() []Advice {
	var disks []string
	slept, hours, from := false, 0.0, h.now
	for _, d := range h.disks {
		if d.typ != "Parity" && d.typ != "Data" {
			continue
		}
		if !d.known || !d.own || d.delay != 0 {
			slept = slept || d.asleep || slices.ContainsFunc(h.trs, func(t Transition) bool {
				return t.Disk == d.name && t.To == "asleep" && t.T >= h.now-adviceDays*86400
			})
			continue
		}
		if n := h.days(d.from); n >= minIdle {
			if x := couldSleep(d.moved, h.def, d.from, h.now, d.awake); x >= 3 && x >= 3*n/7 {
				disks, hours, from = append(disks, d.name), hours+x, min(from, d.from)
			}
		}
	}
	if h.def == 0 || !slept || len(disks) == 0 {
		return nil
	}
	is, it, more := "is", "it", ""
	long := fmt.Sprintf("%.0f of the last %s", hours, count((h.now-from)/3600, "hour"))
	if len(disks) > 1 {
		is, it, more = "are", "they", " The same for "+list(disks[1:])+"."
		long = fmt.Sprintf("%s (added up) in the last %s", count(hours, "hour"), count(h.days(from), "day"))
	}
	return []Advice{{ID: "never", Kind: "never", Hours: hours, Days: h.days(from), score: hours, disks: disks,
		Text: fmt.Sprintf("%s %s set to never spin down; the default is %s. With that %s would have slept for up to about %s.", list(disks), is, delayWords(h.def), it, long),
		How:  "If this is not on purpose: Main, click " + disks[0] + ", Spin down delay." + more,
		Lose: "A wait of some seconds when the disk has to start."}}
}

func labels(keys []string) (out []string) {
	for _, k := range keys {
		out = append(out, groupLabel(k))
	}
	return out
}

// some names at most two.
func some(s []string) string {
	if n := len(s) - 2; n > 0 {
		s = []string{s[0], s[1], fmt.Sprintf("%d more", n)}
	}
	return list(s)
}

// amount rounds up to two digits.
func amount(kb float64) string {
	n := max(1, math.Ceil(kb/1024))
	step := math.Pow(10, max(0, math.Floor(math.Log10(n))-1))
	if n = math.Ceil(n/step) * step; n >= 1000 {
		return fmt.Sprintf("%g GB", n/1000)
	}
	return fmt.Sprintf("%g MB", n)
}
