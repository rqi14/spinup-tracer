package monitor

import "fmt"

// tradeDelay works out what a longer spin-down delay would have done on one disk since its delay was last changed. It is
// a trade, so it is only offered when each wake-up avoided costs at most half an hour awake, in both halves of the time.
func tradeDelay(segs []Segment, delay float64, noted func(a, b float64) bool) (mins, saved, hours float64) {
	var pairs []float64 // lengths of the sleeps that the delay began and a use ended
	var at []float64
	var tails []Segment
	for i, s := range segs {
		if s.State != "asleep" || i == 0 || segs[i-1].State != "awake" || noted(s.T0, s.T0) || noted(s.T1, s.T1) {
			continue
		}
		if p := segs[i-1]; i > 1 && p.T1-p.T0 < delay-120 { // put to sleep by hand: the delay has no say in that
			continue
		}
		if i+1 == len(segs) || segs[i+1].State != "awake" { // no use ended it: it would only have begun later
			tails = append(tails, s)
			continue
		}
		pairs, at = append(pairs, s.T1-s.T0), append(at, s.T0)
	}
	if len(pairs) == 0 {
		return
	}
	mid, slept := (segs[0].T0+segs[len(segs)-1].T1)/2, 0.0
	for _, l := range pairs {
		slept += l
	}
	prevN, prevCost := 0.0, 0.0
	for _, m := range []float64{30, 45, 60, 120, 180} {
		more, n, cost := m*60-delay, [2]float64{}, [2]float64{}
		if more < 600 {
			continue
		}
		for i, l := range pairs {
			h := 0
			if at[i] > mid {
				h = 1
			}
			if l < more {
				n[h]++
			}
			cost[h] += min(l, more)
		}
		for _, s := range tails {
			h := 0
			if s.T0 > mid {
				h = 1
			}
			cost[h] += min(s.T1-s.T0, more)
		}
		all, sum := n[0]+n[1], cost[0]+cost[1]
		if min(n[0], n[1]) < 2 || all < float64(len(pairs))/5 || cost[0] > n[0]*1800 || cost[1] > n[1]*1800 || 2*sum > slept || all <= prevN || sum-prevCost > (all-prevN)*1800 {
			continue
		}
		mins, saved, hours, prevN, prevCost = m, all, sum/3600, all, sum
	}
	return
}

// longerDelays suggests it for disks that no other suggestion is about. Parity follows the data disks.
func (h *history) longerDelays(skip []string) (out []Advice) {
	for _, d := range h.disks {
		if d.typ == "Parity" || !d.known || d.delay == 0 || contains(skip, d.name) {
			continue
		}
		segs := segments(h.trs, d.name, max(h.now-adviceDays*86400, d.since), h.now)
		if len(segs) > 0 && segs[0].State == "unknown" {
			segs = segs[1:]
		}
		if len(segs) == 0 || h.days(segs[0].T0) < 7 {
			continue
		}
		if _, seen := slept(segs); seen < 0.8*7*86400 { // mostly not running: too little to go by
			continue
		}
		mins, saved, hours := tradeDelay(segs, d.delay, h.noted)
		if mins == 0 {
			continue
		}
		long, short := delayWords(mins*60), delayWords(d.delay)
		if mins < 60 {
			long = fmt.Sprint(mins) // "45 instead of 30 minutes"
		}
		days := h.days(segs[0].T0)
		saves := saved * 7 / days
		out = append(out, Advice{ID: "delay:" + d.name, Kind: "delay", Saves: saves, Hours: -hours, Days: days, score: saves,
			Text: fmt.Sprintf("%s often wakes soon after it fell asleep. With a delay of %s instead of %s there would have been about %.0f fewer wake-ups in the last %s, but %s would have been awake about %s longer.",
				d.name, long, short, saved, count(days, "day"), d.name, count(max(1, hours), "hour")),
			How:  fmt.Sprintf("Main, click %s, Spin down delay.", d.name),
			Lose: "A little more power: this saves waiting, not electricity."})
	}
	return out
}

func delayWords(secs float64) string {
	if secs == 3600 {
		return "1 hour"
	} else if secs > 3600 {
		return fmt.Sprintf("%g hours", secs/3600)
	}
	return fmt.Sprintf("%g minutes", secs/60)
}
