package monitor

import (
	"testing"
	"time"
)

// In Santiago the clocks jump from 00:00 to 01:00 on 2026-09-06, so that day has no midnight.
func TestStatsWhenADayHasNoMidnight(t *testing.T) {
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Skip(err)
	}
	from := float64(time.Date(2026, 9, 5, 12, 0, 0, 0, loc).Unix())
	now := float64(time.Date(2026, 9, 7, 12, 0, 0, 0, loc).Unix())
	done := make(chan map[string]map[string]DayStats, 1)
	go func() {
		done <- ComputeStats([]Transition{{Disk: "disk1", T: from, To: "asleep"}}, now, 7, loc)
	}()
	select {
	case st := <-done:
		if got := st["disk1"]["2026-09-06"].AsleepMin; got != 23*60 {
			t.Errorf("2026-09-06 has %v minutes, want 1380", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ComputeStats does not finish")
	}
}
