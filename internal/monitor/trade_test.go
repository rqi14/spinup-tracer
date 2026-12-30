package monitor

import (
	"math/rand"
	"testing"
)

func segsOf(aw []cut) (o []Segment) {
	for i, c := range aw {
		if i > 0 {
			o = append(o, Segment{aw[i-1].b, c.a, "asleep"})
		}
		o = append(o, Segment{c.a, c.b, "awake"})
	}
	return
}

func TestTrade(t *testing.T) {
	for _, x := range []struct {
		n      string
		lo, hi int
		g      []gen
	}{{"40 min poller", 0, 2, []gen{poll("g", 2400, 1)}}, {"3 h poller", 0, 2, []gen{poll("g", 10800, 1)}}, {"household 15 min", 100, 200, []gen{person("g", 7, 23, 900, 0, 1)}}, {"household 40 min", 0, 2, []gen{person("g", 7, 23, 2400, 0, 1)}}, {"household 2 h", 0, 2, []gen{person("g", 7, 23, 7200, 0, 1)}}, {"nightly", 0, 2, []gen{bulk("g", 3, 30)}}} {
		n, bad := 0, 0
		by := map[float64]int{}
		for s := int64(0); s < 200; s++ {
			evs := events(rand.New(rand.NewSource(s)), 7, x.g...)
			a := awakeOf(evs, dly)
			m, saved, hours := tradeDelay(segsOf(a), dly, func(a, b float64) bool { return false })
			if m == 0 {
				continue
			}
			n++
			by[m]++
			b := awakeOf(evs, m*60)
			b[len(b)-1].b -= m*60 - dly
			if d := float64(len(a)-len(b)) - saved; d != 0 {
				bad++
			}
			if d := hoursAwake(b) - hoursAwake(a) - hours; d > .05 || d < -.05 {
				bad++
			}
		}
		if n < x.lo || n > x.hi || bad > 0 {
			t.Errorf("%s: suggested in %d of 200 %v, wrong %d", x.n, n, by, bad)
		}
	}
}
