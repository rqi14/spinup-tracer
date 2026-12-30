package monitor

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"
	"testing"
)

type ev struct {
	t   float64
	key string
	kb  float64
}

const dly = 1800.0

func awakeOf(evs []ev, dl float64) (out []cut) {
	for _, e := range evs {
		if n := len(out); n > 0 && e.t <= out[n-1].b {
			out[n-1].b = max(out[n-1].b, e.t+dl)
		} else {
			out = append(out, cut{e.t, e.t + dl})
		}
	}
	return
}
func hoursAwake(c []cut) (s float64) {
	for _, x := range c {
		s += (x.b - x.a) / 3600
	}
	return
}

type hist struct {
	sp    map[string][]span
	aw    []cut
	moved *BusyLog
	kb    map[int64]float64
	evs   []ev
}

func build(evs []ev, dl, from, now float64) hist {
	sort.Slice(evs, func(i, j int) bool { return evs[i].t < evs[j].t })
	h := hist{sp: map[string][]span{}, kb: map[int64]float64{}, moved: &BusyLog{}, evs: evs}
	for _, e := range evs {
		h.kb[int64(e.t)/busyStep] += e.kb
		if e.key == "" {
			continue
		}
		s, t := h.sp[e.key], int64(e.t)
		if n := len(s); n > 0 && t-s[n-1][1] <= int64(dl) {
			s[n-1][1] = t
		} else {
			h.sp[e.key] = append(s, span{t, t})
		}
	}
	for s := int64(from)/busyStep - 1; s <= int64(now)/busyStep; s++ {
		h.moved.set(s, movedCode(h.kb[s]))
	}
	for _, c := range awakeOf(evs, dl) {
		if c.a < now {
			h.aw = append(h.aw, cut{c.a, min(c.b, now)})
		}
	}
	return h
}

type gen func(r *rand.Rand, day float64) []ev

func stream(key string, kbit, buf, hours float64) gen {
	return func(r *rand.Rand, d float64) (o []ev) {
		if r.Float64() < .3 {
			return
		}
		t0 := day0 + d*86400 + 68400 + r.Float64()*7200
		for t := t0; t < t0+hours*3600; t += buf * 8000 / kbit {
			o = append(o, ev{t, key, buf * 1024})
		}
		return
	}
}
func poll(key string, every, kb float64) gen {
	return func(r *rand.Rand, d float64) (o []ev) {
		for t := day0 + d*86400 + r.Float64()*min(every, 3600); t < day0+(d+1)*86400; t += every * (.95 + r.Float64()*.1) {
			o = append(o, ev{t, key, 1 + r.Float64()*kb})
		}
		return
	}
}
func bulk(key string, hour, mins float64) gen {
	return func(r *rand.Rand, d float64) (o []ev) {
		t0 := day0 + d*86400 + hour*3600 + r.Float64()*60
		for t := t0; t < t0+mins*60; t += 5 {
			o = append(o, ev{t, key, 100000})
		}
		return
	}
}

// person: small looks at random between two hours, and at night on some days
func person(key string, from, to, mean, night, kb float64) gen {
	return func(r *rand.Rand, d float64) (o []ev) {
		for x := from*3600 + r.ExpFloat64()*mean; x < to*3600; x += r.ExpFloat64() * mean {
			o = append(o, ev{day0 + d*86400 + x, key, 1 + r.Float64()*kb})
		}
		if r.Float64() < night {
			o = append(o, ev{day0 + d*86400 + (1.5+4*r.Float64())*3600, key, 1 + r.Float64()*kb})
		}
		return
	}
}
func routine(key string, sd float64, hours ...float64) gen {
	return func(r *rand.Rand, d float64) (o []ev) {
		for _, h := range hours {
			o = append(o, ev{day0 + (d+(h+r.NormFloat64()*sd)/24)*86400, key, 100})
		}
		return
	}
}
func events(r *rand.Rand, days int, gs ...gen) (evs []ev) {
	for d := 0; d < days; d++ {
		for _, g := range gs {
			for _, e := range g(r, float64(d)) {
				if e.t >= day0 {
					evs = append(evs, e)
				}
			}
		}
	}
	return
}

// find runs the whole detector on one disk.
func find(evs []ev, days int, dl float64) (out map[string]spare, h hist) {
	now := day0 + float64(days)*86400
	h = build(evs, dl, day0, now)
	can := func(k string) bool {
		return strings.HasPrefix(k, "container:") && dayAndNight(h.sp[k], dl, day0, now)
	}
	out = map[string]spare{}
	for k, p := range idleOn(h.sp, dl, h.aw, h.moved, can) {
		if s := spareOf(p, h.aw, float64(strings.Count(k, "\x00")+1)*dl/3600, now, strings.Count(k, "\x00")+1); s.steady(now) {
			out[k] = s
		}
	}
	return
}

func TestMovedCode(t *testing.T) {
	if movedCode(0) != 0 || movedCode(2047) != smallSlot || movedCode(2048) != smallSlot+1 || movedCode(1e12) != 100 {
		t.Error(movedCode(2047), movedCode(2048))
	}
	for kb := 1.0; kb < 1e7; kb *= 1.37 {
		if x := movedKB(int(movedCode(kb))); x < kb*.999 || x > 1.4*kb+1 {
			t.Error(kb, x)
		}
	}
}

// Once a day instead must save at least what is said, for one program or for a set.
func TestNeverMoreThanTrue(t *testing.T) {
	t.Parallel()
	for _, dl := range []float64{900, 1800, 3600, 10800} {
		said, real, over, worst, woke, fired, sets := 0.0, 0.0, 0, 0.0, 0, 0, 0
		for n := 0; n < 100; n++ {
			r := rand.New(rand.NewSource(int64(n)))
			gs := []gen{poll("container:g", 300*math.Pow(2, r.Float64()*5), 800)}
			for _, o := range []gen{stream("container:g", 4000, 60, 2), bulk("script:b", 3, 40), bulk("", 5, 200), poll("container:h", 900+r.Float64()*9000, 800), poll("container:i", 1200+r.Float64()*5000, 300), stream("program:smbd", 8000, 20, 2)} {
				if r.Intn(2) == 0 {
					gs = append(gs, o)
				}
			}
			evs := events(r, 7, gs...)
			got, h := find(evs, 7, dl)
			for k, s := range got {
				fired++
				if strings.Contains(k, "\x00") {
					sets++
				}
				set, seen := strings.Split(k, "\x00"), map[string]bool{}
				var rest []ev
				for _, e := range h.evs { // the same history, with the small visits of the set once a day
					if d := fmt.Sprint(e.key, int((e.t-day0)/86400)); contains(set, e.key) && h.moved.at(int64(e.t)/busyStep) <= smallSlot {
						if seen[d] {
							continue
						}
						seen[d] = true
					}
					rest = append(rest, e)
				}
				a, b := build(append([]ev(nil), evs...), dl, day0, day0+7*86400), build(rest, dl, day0, day0+7*86400)
				truth := hoursAwake(a.aw) - hoursAwake(b.aw)
				said, real = said+s.hours, real+truth
				if s.hours > truth+.05 {
					over++
					worst = max(worst, s.hours-truth)
				}
				if s.wakes > len(a.aw)-len(b.aw) {
					woke += s.wakes - len(a.aw) + len(b.aw)
				}
			}
		}
		if over > 0 || woke > 0 || fired < 50 || sets < 5 || said < .6*real {
			t.Errorf("delay %3.0f: %d suggestions (%d sets), said %.0f of %.0f true hours, too much %d (worst %.1f h), wake-ups too optimistic %d", dl/60, fired, sets, said, real, over, worst, woke)
		}
	}
}

func TestPeopleAndMachines(t *testing.T) {
	t.Parallel()
	type c struct {
		n   string
		set int // of so many programs; 0 = nothing may be said, -1 = either is right
		g   []gen
	}
	one := func(n string, set int, g ...gen) c { return c{n, set, g} }
	k := "container:g"
	for _, x := range []c{
		one("P 3 looks an evening", 0, routine(k, .7, 19, 20.5, 22)), one("P 06-01 household", 0, person(k, 6, 25, 900, 0, 200)),
		one("P 07-24, night 30%", 0, person(k, 7, 24, 900, .3, 200)), one("P 07-24, night 60%", 0, person(k, 7, 24, 900, .6, 200)),
		one("P 07 13 19", 0, routine(k, .25, 7, 13, 19)), one("P 06 14 22", 0, routine(k, .25, 6, 14, 22)), one("P every 2 h 7-21", 0, routine(k, .2, 7, 9, 11, 13, 15, 17, 19, 21)),
		one("P day and night shifts 06-01+01-06 60%", 0, person(k, 6, 25, 900, .6, 200)),
		one("P film", 0, stream(k, 4000, 60, 2)), one("P music all day", 0, stream(k, 320, 5, 16)),
		one("M 5 min", 1, poll(k, 300, 100)), one("M 20 min", 1, poll(k, 1200, 100)), one("M 60 min", 1, poll(k, 3600, 100)), one("M 3 h", -1, poll(k, 10800, 100)), one("M 6 h", -1, poll(k, 21600, 100)),
		one("M random 20 min", 1, person(k, 0, 24, 1200, 0, 100)), one("M random 60 min", -1, person(k, 0, 24, 3600, 0, 100)),
		one("M 20 min + film", 1, poll(k, 1200, 100), stream(k, 4000, 60, 2)), one("M 20 min + smb evening", 1, poll(k, 1200, 100), stream("program:smbd", 8000, 20, 2)),
		one("M 2 pollers", 2, poll(k, 1200, 100), poll("container:h", 1500, 100)), one("M 2 pollers + rare", 2, poll(k, 1200, 100), poll("container:h", 1500, 100), poll("container:rare", 30000, 100)),
		one("M 3 pollers", 3, poll(k, 1200, 100), poll("container:h", 1500, 100), poll("container:i", 1300, 100)), one("M 4 pollers", 4, poll(k, 1200, 100), poll("container:h", 1500, 100), poll("container:i", 1300, 100), poll("container:j", 1400, 100)),
		one("M scan 4 MB", -1, poll(k, 1200, 8000)),
	} {
		for _, days := range []int{3, 4, 7, 14} {
			f, rare, few := 0, 0, 0
			for s := int64(0); s < 100; s++ {
				got, _ := find(events(rand.New(rand.NewSource(s)), days, x.g...), days, dly)
				if len(got) > 0 {
					f++
				}
				names := 0
				for k := range got {
					names = max(names, strings.Count(k, "\x00")+1)
					rare += strings.Count(k, "rare")
				}
				if names < x.set {
					few++
				}
			}
			if x.set == 0 && f > 2 || x.set > 0 && (f < 99 || few > 1) || rare > 0 {
				t.Errorf("%s, %d days: %d of 100, %d with too few names, the rare one named %d times", x.n, days, f, few, rare)
			}
		}
	}
}

// Servers used by people only: 5 programs on each of 4 disks.
func TestServersOfPeople(t *testing.T) {
	t.Parallel()
	for _, days := range []int{3, 4, 7, 14} {
		bad := 0
		for s := int64(0); s < 300; s++ {
			r := rand.New(rand.NewSource(s))
			hit := false
			for d := 0; d < 4; d++ {
				var gs []gen
				for i := 0; i < 5; i++ {
					k := fmt.Sprintf("container:%d", i)
					from := 6 + 4*r.Float64()
					gs = append(gs, []gen{person(k, from, from+8+10*r.Float64(), 600+r.Float64()*9000, r.Float64()*.5, 300), routine(k, r.Float64(), 7+r.Float64()*2, 12+r.Float64()*3, 18+r.Float64()*5), stream(k, 2000, 50, 2)}[r.Intn(3)])
				}
				if got, _ := find(events(r, days, gs...), days, dly); len(got) > 0 {
					hit = true
				}
			}
			if hit {
				bad++
			}
		}
		if bad > 3 {
			t.Errorf("%2d days: %d of 300 servers with people only got a suggestion", days, bad)
		}
	}
}

func BenchmarkIdleOn(b *testing.B) {
	r := rand.New(rand.NewSource(1))
	var gs []gen
	for i := 0; i < 40; i++ {
		gs = append(gs, poll(fmt.Sprintf("container:%d", i), 6500+r.Float64()*4000, 100))
	}
	h := build(events(r, 14, gs...), dly, day0, day0+14*86400)
	n := 0
	for _, s := range h.sp {
		n += len(s)
	}
	b.Logf("%d uses on one disk", n)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		idleOn(h.sp, dly, h.aw, h.moved, func(string) bool { return true })
	}
}

// The old, plain way, to compare with.
func TestHoldTimesPlain(t *testing.T) {
	for n := 0; n < 300; n++ {
		r := rand.New(rand.NewSource(int64(n)))
		sp := map[string][]span{}
		for _, k := range []string{"a", "b", "c", systemKey} {
			for i := 0; i < r.Intn(12); i++ {
				a := int64(r.Intn(400))
				sp[k] = append(sp[k], span{a, a + int64(r.Intn(20))})
			}
		}
		aw := []cut{{5, 130}, {150, 300}, {310, 420}}
		got := holdTimes(sp, 10, aw)
		want, solo := map[string]float64{}, map[string]float64{}
		for x := 0.5; x < 460; x++ {
			in := false
			for _, c := range aw {
				in = in || c.a < x && x < c.b
			}
			var on []string
			sys := false
			for k, s := range sp {
				h := false
				for _, v := range s {
					h = h || float64(v[0]) < x && x < float64(v[1])+10
				}
				if h && in {
					want[k]++
					if k == systemKey {
						sys = true
					} else {
						on = append(on, k)
					}
				}
			}
			if len(on) == 1 {
				solo[on[0]]++
			} else if len(on) == 0 && sys {
				solo[systemKey]++
			}
		}
		for k := range sp {
			g := got[k]
			if g == nil {
				g = &held{}
			}
			sum := 0.0
			for _, c := range g.solo {
				sum += c.b - c.a
			}
			if math.Abs(g.total-want[k]) > .01 || math.Abs(g.alone-solo[k]) > .01 || math.Abs(sum-solo[k]) > .01 {
				t.Fatal(n, k, g, want[k], solo[k])
			}
		}
	}
}

func lagged(aw []cut, r *rand.Rand, now float64) (o []cut) {
	for _, c := range aw {
		c = cut{c.a + r.Float64()*10, min(c.b+2+r.Float64()*58, now)}
		if c.b <= c.a {
			continue
		}
		if n := len(o); n > 0 && c.a <= o[n-1].b {
			o[n-1].b = c.b
			continue
		}
		o = append(o, c)
	}
	return
}

func findLate(evs []ev, days int, dl float64, r *rand.Rand, aw []cut, extra map[string][]span) (map[string]spare, hist, []cut) {
	now := day0 + float64(days)*86400
	h := build(evs, dl, day0, now)
	if aw == nil {
		aw = lagged(h.aw, r, now)
	}
	for k, s := range extra {
		h.sp[k] = append(append([]span(nil), h.sp[k]...), s...)
	}
	can := func(k string) bool {
		return strings.HasPrefix(k, "container:") && dayAndNight(h.sp[k], dl, day0, now)
	}
	out := map[string]spare{}
	for k, p := range idleOn(h.sp, dl, aw, h.moved, can) {
		if s := spareOf(p, aw, float64(strings.Count(k, "\x00")+1)*dl/3600, now, strings.Count(k, "\x00")+1); s.steady(now) {
			out[k] = s
		}
	}
	return out, h, aw
}

// with kernel I/O and late ends; the truth both for once a day and for no visits at all
func TestFinalNever(t *testing.T) {
	t.Parallel()
	for _, dl := range []float64{900, 1800, 3600, 10800} {
		fired, hOver, wOver, none, said, real, worst := 0, 0, 0, 0, 0.0, 0.0, 0.0
		for n := 0; n < 100; n++ {
			r := rand.New(rand.NewSource(int64(n)))
			gs := []gen{poll("container:g", 300*math.Pow(2, r.Float64()*5), 800)}
			for _, o := range []gen{stream("container:g", 4000, 60, 2), bulk("script:b", 3, 40), bulk(systemKey, 5, 200), poll("container:h", 900+r.Float64()*9000, 800), poll("container:i", 1200+r.Float64()*5000, 300), stream("program:smbd", 8000, 20, 2), poll(systemKey, 3000+r.Float64()*30000, 50)} {
				if r.Intn(2) == 0 {
					gs = append(gs, o)
				}
			}
			evs := events(r, 7, gs...)
			got, h, _ := findLate(evs, 7, dl, r, nil, nil)
			for k, s := range got {
				fired++
				set, seen := strings.Split(k, "\x00"), map[string]bool{}
				var once, no []ev
				for _, e := range h.evs {
					if contains(set, e.key) && h.moved.at(int64(e.t)/busyStep) <= smallSlot {
						if d := fmt.Sprint(e.key, int((e.t-day0)/86400)); !seen[d] {
							seen[d] = true
							once = append(once, e)
						}
						continue
					}
					once, no = append(once, e), append(no, e)
				}
				end := day0 + 7*86400.0
				a, b, c := build(append([]ev(nil), evs...), dl, day0, end), build(once, dl, day0, end), build(no, dl, day0, end)
				tr := hoursAwake(a.aw) - hoursAwake(b.aw)
				said, real = said+s.hours, real+tr
				worst = max(worst, s.hours-tr)
				if s.hours > tr+.05 {
					hOver++
				}
				if s.wakes > len(a.aw)-len(b.aw) {
					wOver++
				}
				if s.hours > hoursAwake(a.aw)-hoursAwake(c.aw)+.05 {
					none++
				}
			}
		}
		if hOver > 0 || wOver > 0 || none > 0 || fired < 50 || said < .6*real {
			t.Errorf("delay %3.0f: %d fired, said %.0f of %.0f h; more than true once a day in %d (worst %.2f h, wake-ups in %d), without in %d", dl/60, fired, said, real, hOver, worst, wOver, none)
		}
	}
}

func TestFinalCases(t *testing.T) {
	t.Parallel()
	k := "container:g"
	run := func(name string, lo, hi, days int, dl float64, aw []cut, other gen, gs ...gen) {
		f := 0
		for s := int64(0); s < 100; s++ {
			r := rand.New(rand.NewSource(s))
			evs := events(r, days, gs...)
			var x map[string][]span
			a := aw
			if other != nil { // turbo write: every write on the array reads this disk too
				o, now := events(r, days, other), day0+float64(days)*86400
				x = build(append([]ev(nil), o...), dl, day0, now).sp
				a = build(append(append([]ev(nil), evs...), o...), dl, day0, now).aw
			}
			got, _, _ := findLate(evs, days, dl, r, a, x)
			f += len(got)
		}
		if f < lo || f > hi {
			t.Errorf("%s, %d days, delay %.0f: found in %d of 100, want %d to %d", name, days, dl/60, f, lo, hi)
		}
	}
	now := day0 + 9*86400.0
	run("20 min + system 10 min", 0, 0, 9, 1800, nil, nil, poll(k, 1200, 100), poll(systemKey, 600, 50))
	run("60 min + system 10 min", 0, 0, 9, 1800, nil, nil, poll(k, 3600, 100), poll(systemKey, 600, 50))
	run("20 min + turbo by smbd 5 min", 0, 0, 9, 1800, nil, poll("program:smbd", 300, 50), poll(k, 1200, 100))
	run("60 min + turbo by smbd 5 min", 0, 0, 9, 1800, nil, poll("program:smbd", 300, 50), poll(k, 3600, 100))
	run("20 min + turbo by container 5 min", 100, 100, 9, 1800, nil, poll("container:h", 300, 50), poll(k, 1200, 100))
	run("disk cannot sleep, 3 h", 0, 0, 9, 1800, []cut{{day0, now}}, nil, poll(k, 10800, 100))
	run("disk cannot sleep, 20 min", 99, 100, 9, 1800, []cut{{day0, now}}, nil, poll(k, 1200, 100))
	run("poller 1 h", 99, 100, 9, 1800, nil, nil, poll(k, 3600, 100))
	run("poller 2 h", 99, 100, 9, 1800, nil, nil, poll(k, 7200, 100))
	for _, d := range []int{4, 9, 14} {
		run("P 05:30-02:00 5 min", 0, 2, d, 1800, nil, nil, person(k, 5.5, 26, 300, 0, 200))
		run("P 05:30-02:00 20 min", 0, 2, d, 1800, nil, nil, person(k, 5.5, 26, 1200, 0, 200))
		run("P 06-01 + night 60%", 0, 2, d, 1800, nil, nil, person(k, 6, 25, 900, .6, 200))
	}
	run("P 06-01 15 min", 0, 2, 9, 6*3600, nil, nil, person(k, 6, 25, 900, 0, 200))
	run("P 06-01 15 min", 0, 2, 9, 3*3600, nil, nil, person(k, 6, 25, 900, 0, 200))
	run("P 07-23 5 min", 0, 2, 9, 9*3600, nil, nil, person(k, 7, 23, 300, 0, 200))
}

func TestFinalAge(t *testing.T) {
	t.Parallel()
	k := "container:g"
	for age := 7; age <= 13; age++ {
		f := 0
		for s := int64(0); s < 50; s++ {
			r := rand.New(rand.NewSource(s))
			evs := events(r, 14, bulk("script:b", 3, 20))
			for _, e := range events(r, age, poll(k, 1200, 100)) {
				e.t += float64(14-age) * 86400
				evs = append(evs, e)
			}
			if got, _, _ := findLate(evs, 14, dly, r, nil, nil); len(got) > 0 {
				f++
			}
		}
		if f < 50 {
			t.Errorf("new since %d days: found in %d of 50", age, f)
		}
	}
	for after := 0; after <= 6; after++ {
		f := 0
		for s := int64(0); s < 50; s++ {
			r := rand.New(rand.NewSource(s))
			evs := events(r, 9, poll(k, 1200, 100))
			for d := 9; d < 9+after; d++ {
				evs = append(evs, ev{day0 + (float64(d)+.125)*86400, k, 50})
			}
			if got, _, _ := findLate(evs, 9+after, dly, r, nil, nil); len(got) > 0 {
				f++
			}
		}
		if after == 0 && f < 50 || after >= 3 && f > 0 {
			t.Errorf("once a day since %d days: still found in %d of 50", after, f)
		}
	}
}

func TestFinalNeverDisk(t *testing.T) {
	t.Parallel()
	over, said, real := 0, 0.0, 0.0
	for s := int64(0); s < 300; s++ {
		r := rand.New(rand.NewSource(s))
		evs := events(r, 7, person("a", 8, 23, 600+r.Float64()*9000, .3, 200), bulk("", 3, 60+r.Float64()*600), stream("b", 4000, 60, 2))
		now := day0 + 7*86400.0
		h := build(evs, dly, day0, now)
		x, y := couldSleep(h.moved, dly, day0, now, []cut{{day0, now}}), 168-hoursAwake(h.aw)
		said, real = said+x, real+y
		if x > y+.01 {
			over++
		}
	}
	if over > 0 || said < .9*real {
		t.Errorf("said %.0f of %.0f hours, too much in %d", said, real, over)
	}
}

// The count without the daily visits, against the same history with none of the small visits.
func TestFinalMoreWakes(t *testing.T) {
	t.Parallel()
	for _, dl := range []float64{900, 1800, 3600, 10800} {
		n, worst, saidMore := 0, 0, 0
		for s := 0; s < 100; s++ {
			r := rand.New(rand.NewSource(int64(s)))
			gs := []gen{poll("container:g", 300*math.Pow(2, r.Float64()*5), 800)}
			for _, o := range []gen{stream("container:g", 4000, 60, 2), bulk("script:b", 3, 40), bulk(systemKey, 5, 200), poll("container:h", 900+r.Float64()*9000, 800), stream("program:smbd", 8000, 20, 2), person("program:smbd", 8, 23, 7000, 0, 200)} {
				if r.Intn(2) == 0 {
					gs = append(gs, o)
				}
			}
			evs := events(r, 7, gs...)
			got, h, _ := findLate(evs, 7, dl, r, nil, nil)
			for k, x := range got {
				set := strings.Split(k, "\x00")
				var no []ev
				for _, e := range h.evs {
					if !contains(set, e.key) || h.moved.at(int64(e.t)/busyStep) > smallSlot {
						no = append(no, e)
					}
				}
				end := day0 + 7*86400.0
				more := len(build(no, dl, day0, end).aw) - len(h.aw)
				said := -x.bare
				n++
				worst = max(worst, more-said)
				if said >= 2 {
					saidMore++
				}
			}
		}
		if worst > 3 || n < 50 || saidMore == 0 {
			t.Errorf("delay %3.0f: %d suggestions, up to %d more wake-ups than said, said in %d", dl/60, n, worst, saidMore)
		}
	}
}

// On a parity disk every use is a write, and a pool helps whoever is behind it: no test for a machine there.
func TestParityWriters(t *testing.T) {
	for _, x := range []struct {
		n      string
		lo, hi int
		g      []gen
	}{{"person saves 6 times a day", 90, 100, []gen{person("container:n", 9, 23, 8400, 0, 300)}}, {"nightly 100 KB log", 0, 0, []gen{routine("script:l", .05, 3)}}, {"nightly backup, big", 0, 0, []gen{bulk("script:b", 3, 40)}},
		{"uploads of 400 MB, 4 a day", 0, 0, []gen{person("container:u", 9, 23, 12000, 0, 800000)}}, {"log every 5 min", 100, 100, []gen{poll("container:n", 300, 60)}}, {"5 rare writers", 90, 500, []gen{person("container:1", 8, 24, 20000, 0, 99), person("container:2", 8, 24, 20000, 0, 99), person("container:3", 8, 24, 20000, 0, 99), person("container:4", 8, 24, 20000, 0, 99), person("container:5", 8, 24, 20000, 0, 99)}}} {
		n := 0
		for s := int64(0); s < 100; s++ {
			now := day0 + 9*86400.0
			h := build(events(rand.New(rand.NewSource(s)), 9, x.g...), dly, day0, now)
			for _, p := range idleOn(h.sp, dly, h.aw, h.moved, func(string) bool { return true }) {
				if r := spareOf(p, h.aw, dly/3600., now, 1); r.steady(now) {
					n++
				}
			}
		}
		if n < x.lo || n > x.hi {
			t.Errorf("%s: %d suggestions in 100 histories", x.n, n)
		}
	}
}
