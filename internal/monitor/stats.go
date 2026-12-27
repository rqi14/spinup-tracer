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
	LongestSleepMin float64 `json:"longest_sleep_min"`
}

func round1(x float64) float64 { return math.Round(x*10) / 10 }

func dayStart(t float64, loc *time.Location) time.Time {
	u := time.Unix(int64(math.Floor(t)), 0).In(loc)
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, loc)
}

// ComputeStats turns time-ordered transitions into per-day sleep accounting, with days cut at local
// midnight of loc. The first record after a restart is a baseline (Base): the previous segment only runs
// until GapFrom, and the gap up to the restart is not counted because the disk state then is unknown.
func ComputeStats(trs []Transition, now float64, days int, loc *time.Location) map[string]map[string]DayStats {
	horizon := dayStart(now, loc).AddDate(0, 0, -(days - 1))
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
		for i, tr := range list {
			end := now
			if i+1 < len(list) {
				nx := list[i+1]
				end = nx.T
				if nx.Base {
					gf := nx.GapFrom
					if gf == 0 {
						gf = tr.T
					}
					end = math.Min(math.Max(gf, tr.T), nx.T)
				}
			}
			if !tr.Base && tr.T >= hz {
				if tr.To == "awake" {
					row(tr.T).Wakes++
				} else {
					row(tr.T).Sleeps++
				}
			}
			if tr.To == "asleep" && end > tr.T && tr.T >= hz {
				r := row(tr.T)
				r.LongestSleepMin = math.Max(r.LongestSleepMin, (end-tr.T)/60)
			}
			for t := math.Max(tr.T, hz); t < end; {
				cut := math.Min(end, float64(dayStart(t, loc).AddDate(0, 0, 1).Unix()))
				if cut <= t { // no midnight on this day (clocks change at 00:00 in some zones): dayStart is 23:00 the day before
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
