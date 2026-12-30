package monitor

import (
	"math"
	"sort"
	"time"
)

// DayStats is one disk's sleep accounting for one local calendar day.
type DayStats struct {
	AsleepMin       float64 `json:"asleep_min"`
	AwakeMin        float64 `json:"awake_min"`
	AsleepPct       *int    `json:"asleep_pct"` // nil when nothing was observed that day
	Wakes           int     `json:"wakes"`
	Sleeps          int     `json:"sleeps"`
	LongestSleepMin float64 `json:"longest_sleep_min"` // of the sleeps that began on this day; it can go on into the next
}

func round1(x float64) float64 { return math.Round(x*10) / 10 }

func dayStart(t float64, loc *time.Location) time.Time {
	u := time.Unix(int64(math.Floor(t)), 0).In(loc)
	return midnight(u.Year(), u.Month(), u.Day(), loc)
}

// midnight is when that day begins. In a few zones the clocks change at midnight, so that it comes twice or not at all.
func midnight(y int, m time.Month, d int, loc *time.Location) time.Time {
	t := time.Date(y, m, d, 0, 0, 0, 0, loc)
	if x := t.Add(-time.Hour); x.Hour() == 0 {
		return x
	}
	if t.Hour() == 23 { // the day begins at 01:00
		return t.Add(time.Hour)
	}
	return t
}

// ComputeStats turns time-ordered transitions into per-day sleep accounting, with days cut at local
// midnight of loc. The first record after a restart is a baseline (Base): the previous segment only runs
// until GapFrom, and the gap up to the restart is not counted because the disk state then is unknown.
func ComputeStats(trs []Transition, now float64, days int, loc *time.Location) map[string]map[string]DayStats {
	today := time.Unix(int64(now), 0).In(loc)
	horizon := midnight(today.Year(), today.Month(), today.Day()-(days-1), loc)
	hz := float64(horizon.Unix())
	per := map[string][]Transition{}
	for _, tr := range trs {
		per[tr.Disk] = append(per[tr.Disk], tr)
	}
	out := map[string]map[string]DayStats{}
	for disk, list := range per {
		rows := map[string]*DayStats{}
		row := func(t float64) *DayStats {
			k := time.Unix(int64(math.Floor(t)), 0).In(loc).Format("2006-01-02")
			if rows[k] == nil {
				rows[k] = &DayStats{}
			}
			return rows[k]
		}
		began, seen := 0.0, 0.0 // the sleep that goes on, and until when the disk was seen
		for i, tr := range list {
			end := now
			if i+1 < len(list) {
				end = tr.until(list[i+1])
			}
			if !tr.Base && tr.T >= hz {
				if tr.To == "awake" {
					row(tr.T).Wakes++
				} else {
					row(tr.T).Sleeps++
				}
			}
			if i == 0 || list[i-1].To != "asleep" || seen < tr.T { // else a restart, too short to be a gap
				began = tr.T
			}
			seen = end
			if tr.To == "asleep" && end > tr.T && began >= hz {
				r := row(began)
				r.LongestSleepMin = math.Max(r.LongestSleepMin, (end-began)/60)
			}
			for t := math.Max(tr.T, hz); t < end; {
				u := time.Unix(int64(math.Floor(t)), 0).In(loc)
				cut := math.Min(end, float64(midnight(u.Year(), u.Month(), u.Day()+1, loc).Unix()))
				if cut <= t { // never seen, but it must go on
					cut = math.Min(end, t+3600)
				}
				if tr.To == "asleep" {
					row(t).AsleepMin += (cut - t) / 60
				} else {
					row(t).AwakeMin += (cut - t) / 60
				}
				t = cut
			}
		}
		res := map[string]DayStats{}
		keys := make([]string, 0, len(rows))
		for k := range rows {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			r := *rows[k]
			if tot := r.AsleepMin + r.AwakeMin; tot > 0 {
				p := int(math.Round(100 * r.AsleepMin / tot))
				r.AsleepPct = &p
			}
			r.AsleepMin, r.AwakeMin, r.LongestSleepMin = round1(r.AsleepMin), round1(r.AwakeMin), round1(r.LongestSleepMin)
			res[k] = r
		}
		out[disk] = res
	}
	return out
}
