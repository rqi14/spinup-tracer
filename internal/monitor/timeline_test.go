package monitor

import (
	"reflect"
	"testing"
)

func segs(t *testing.T, trs []Transition, ws []Wake, now float64, hours int) DiskTimeline {
	t.Helper()
	return Timeline(trs, ws, nil, []string{"d"}, now, hours).Disks["d"]
}

func TestTimelineWindowStartsMidSegmentAndClipsBothEnds(t *testing.T) {
	trs := []Transition{
		{T: 100, Disk: "d", To: "asleep", Base: true},
		{T: 4000, Disk: "d", To: "awake"},
		{T: 5000, Disk: "d", To: "asleep"},
	}
	got := segs(t, trs, nil, 8000, 1) // window [4400, 8000]: starts inside the awake segment
	want := []Segment{{4400, 5000, "awake"}, {5000, 8000, "asleep"}}
	if !reflect.DeepEqual(got.Segments, want) {
		t.Errorf("segments = %+v", got.Segments)
	}
	if tl := Timeline(trs, nil, nil, []string{"d"}, 8000, 1); tl.From != 4400 || tl.To != 8000 {
		t.Errorf("from/to = %v %v", tl.From, tl.To)
	}
}

func TestTimelineRestartGapIsUnknown(t *testing.T) {
	trs := []Transition{
		{T: 1000, Disk: "d", To: "asleep", Base: true},
		{T: 2000, Disk: "d", To: "awake"},
		{T: 5000, Disk: "d", To: "awake", Base: true, GapFrom: 3000}, // restart: 3000..5000 not observed
		{T: 6000, Disk: "d", To: "asleep"},
	}
	got := segs(t, trs, nil, 7000, 2) // window [-200, 7000]
	want := []Segment{{-200, 1000, "unknown"}, {1000, 2000, "asleep"}, {2000, 3000, "awake"}, {3000, 5000, "unknown"}, {5000, 6000, "awake"}, {6000, 7000, "asleep"}}
	if !reflect.DeepEqual(got.Segments, want) {
		t.Errorf("segments = %+v", got.Segments)
	}
}

func TestTimelineMergesSameStateAndHandlesNoHistory(t *testing.T) {
	trs := []Transition{
		{T: 1000, Disk: "d", To: "asleep", Base: true},
		{T: 2000, Disk: "d", To: "asleep"}, // duplicate state: must merge
		{T: 3000, Disk: "d", To: "awake"},
	}
	got := segs(t, trs, nil, 4000, 1).Segments
	want := []Segment{{400, 1000, "unknown"}, {1000, 3000, "asleep"}, {3000, 4000, "awake"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("merged = %+v", got)
	}
	none := Timeline(nil, nil, nil, []string{"d", "e"}, 4000, 1)
	for _, n := range []string{"d", "e"} {
		if s := none.Disks[n].Segments; len(s) != 1 || s[0] != (Segment{400, 4000, "unknown"}) {
			t.Errorf("%s with no history: %+v", n, s)
		}
	}
	// A disk whose history is entirely before the window is one segment in its last state.
	old := []Transition{{T: 10, Disk: "d", To: "asleep", Base: true}}
	if s := segs(t, old, nil, 100000, 1).Segments; len(s) != 1 || s[0].State != "asleep" || s[0].T0 != 100000-3600 {
		t.Errorf("old = %+v", s)
	}
}

func TestTimelineWakesInsideAndOutsideTheWindow(t *testing.T) {
	trs := []Transition{{T: 0, Disk: "d", To: "asleep", Base: true}}
	ws := []Wake{{ID: 1, T: 100, Disk: "d"}, {ID: 2, T: 5000, Disk: "d"}, {ID: 3, T: 5500, Disk: "other"}, {ID: 4, T: 9000, Disk: "d"}}
	got := segs(t, trs, ws, 8000, 1) // window [4400, 8000]
	if len(got.Wakes) != 1 || got.Wakes[0].ID != 2 || got.Wakes[0].Summary != "not captured" {
		t.Errorf("wakes = %+v", got.Wakes)
	}
}

func TestTimelineUsualSleep(t *testing.T) {
	const day = 86400.0
	now := 9 * day
	trs := []Transition{{T: 0, Disk: "d", To: "asleep", Base: true}}
	for i := 1.0; i < 8; i++ { // awake for 6 hours a day, on the last day for 3
		trs = append(trs, Transition{T: i * day, Disk: "d", To: "awake"}, Transition{T: i*day + 6*3600, Disk: "d", To: "asleep"})
	}
	trs = append(trs, Transition{T: 8 * day, Disk: "d", To: "awake"}, Transition{T: 8*day + 3*3600, Disk: "d", To: "asleep"})
	if d := segs(t, trs, nil, now, 24); d.Slept != 21*3600 || d.Seen != day || d.Usual == nil || *d.Usual != 0.75 {
		t.Errorf("%+v", d)
	}
	if d := segs(t, trs, nil, now, 72); d.Usual != nil { // the 7 days before that are not known
		t.Errorf("72 h: %v", *d.Usual)
	}
	trs[0].T = 2.5 * day // recorded for less than a week before
	if d := segs(t, trs[5:], nil, now, 24); d.Usual != nil {
		t.Errorf("short history: %v", *d.Usual)
	}
	if d := segs(t, nil, nil, now, 24); d.Slept != 0 || d.Seen != 0 || d.Usual != nil {
		t.Errorf("none: %+v", d)
	}
}

func TestTimelineBridgesAShortRestart(t *testing.T) {
	for _, c := range []struct {
		back float64
		to   string
		want []Segment
	}{
		{3002, "awake", []Segment{{1000, 4000, "awake"}}},
		{3002, "asleep", []Segment{{1000, 3000, "awake"}, {3000, 3002, "unknown"}, {3002, 4000, "asleep"}}},
		{3016, "awake", []Segment{{1000, 3000, "awake"}, {3000, 3016, "unknown"}, {3016, 4000, "awake"}}},
	} {
		trs := []Transition{{T: 1000, Disk: "d", To: "awake", Base: true}, {T: c.back, Disk: "d", To: c.to, Base: true, GapFrom: 3000}}
		if got := segs(t, trs, nil, 4000, 1).Segments[1:]; !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v %s: %+v", c.back, c.to, got)
		}
	}
}
