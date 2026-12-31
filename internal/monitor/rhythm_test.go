package monitor

import "testing"

func TestRhythm(t *testing.T) {
	visits := func(gaps ...int64) int64 {
		var r rhythm
		at := int64(1e9)
		r.note(at)
		for _, g := range gaps {
			at += g
			for i := int64(0); i < 5; i++ { // some accesses in a row are one visit
				r.note(at + i)
			}
		}
		return r.every()
	}
	for _, c := range []struct {
		name string
		gaps []int64
		want int64
	}{
		{"every 20 minutes", []int64{1200, 1203, 1198, 1200, 1210, 1195, 1200, 1200, 1201, 1200, 1200, 1200, 1200, 1200}, 1200},
		{"one missing", []int64{1200, 1200, 2400, 1200, 1200, 1200, 1200}, 1200},
		{"somebody watching films", []int64{4000, 90000, 700, 12000, 300, 40000, 2500, 8000}, 0},
		{"too few", []int64{1200, 1200, 1200}, 0},
		{"busy all the time", []int64{70, 70, 70, 70, 70, 70, 70, 70}, 0},
	} {
		if got := visits(c.gaps...); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}
