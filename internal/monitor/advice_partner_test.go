package monitor

import (
	"testing"
	"time"
)

// Two jobs do not run on the same days: what moving one of them does on the days without the other counts too.
func TestTogetherCountsDaysWithoutThePartner(t *testing.T) {
	delay := map[string]float64{"disk1": 1800}
	at := func(day, min int) float64 { return float64(day*86400 + min*60) }
	var us []use
	add := func(key string, t float64) { us = append(us, use{"disk1", key, t, t}) }
	for d := 0; d < 7; d++ {
		if d < 3 {
			add("container:a", at(d, 120))
			add("container:b", at(d, 180))
		} else {
			add("container:b", at(d, 180))
			add("smbd", at(d, 185))
		}
	}
	mk := func(key string) (j job) {
		j.key, j.disks = key, []string{"disk1"}
		for i, u := range us {
			if u.key == key {
				j.at = minuteOf(u.a, time.UTC)
				j.runs = append(j.runs, run{u.a, []int{i}, map[string]bool{"disk1": true}})
			}
		}
		return
	}
	a := together(us, []job{mk("container:a"), mk("container:b")}, nil, delay, map[string]float64{}, 7)
	if a != nil && a.ID == "together:container:a:b (container)" {
		t.Error("advises a change that costs wake-ups")
	}
}
