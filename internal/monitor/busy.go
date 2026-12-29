package monitor

import "math"

const (
	busyStep    = 300          // seconds per value
	busyKeep    = 30 * 24 * 12 // values kept per disk: the 720 hours the timeline can show
	busyUnknown = 255
	sampleSecs  = 2 // the daemon samples every 2 seconds; a sample with a read or write counts as this much use
)

// BusyLog holds, per 5 minutes, the percentage of the awake time in which a disk was read or written.
type BusyLog struct {
	From int64  `json:"from"` // number of the first 5 minutes, counted from the epoch
	Pct  []byte `json:"pct"`  // 0..100, or busyUnknown when the disk was asleep or not watched
}

func (l *BusyLog) set(slot int64, pct byte) {
	if len(l.Pct) == 0 || slot-l.From-int64(len(l.Pct)) >= busyKeep {
		l.From, l.Pct = slot, l.Pct[:0]
	}
	i := slot - l.From
	if i < 0 {
		return // the clock was set back
	}
	for int64(len(l.Pct)) <= i {
		l.Pct = append(l.Pct, busyUnknown)
	}
	l.Pct[i] = pct
	if n := len(l.Pct) - busyKeep; n > 0 {
		l.From += int64(n)
		l.Pct = append(l.Pct[:0], l.Pct[n:]...)
	}
}

// at returns the value of the 5 minutes that contain slot.
func (l *BusyLog) at(slot int64) int {
	if l == nil || slot < l.From || slot-l.From >= int64(len(l.Pct)) || l.Pct[slot-l.From] > 100 {
		return -1
	}
	return int(l.Pct[slot-l.From])
}

// busyUpTo brings the log of d up to date. Call it before the state of d changes and before reading the log.
func (m *Monitor) busyUpTo(d *disk, now float64) {
	if !d.hasCtr || d.state != "awake" || now < d.busyMark || now-d.busyMark > busyKeep*busyStep {
		d.busyMark, d.busySecs, d.awakeSecs = now, 0, 0
		return
	}
	l := m.busy[d.name]
	if l == nil {
		l = &BusyLog{}
		m.busy[d.name] = l
	}
	for {
		slot := int64(d.busyMark) / busyStep
		end := float64((slot + 1) * busyStep)
		d.awakeSecs += min(now, end) - d.busyMark
		if d.awakeSecs > 0 {
			l.set(slot, byte(min(100, math.Ceil(100*d.busySecs/max(d.awakeSecs, sampleSecs)))))
		}
		if now < end {
			d.busyMark = now
			return
		}
		d.busyMark, d.busySecs, d.awakeSecs = end, 0, 0
	}
}

// busyLocked returns a copy of the logs, up to date.
func (m *Monitor) busyLocked(now float64) map[string]*BusyLog {
	for _, n := range m.order {
		m.busyUpTo(m.disks[n], now)
	}
	c := make(map[string]*BusyLog, len(m.busy))
	for n, l := range m.busy {
		c[n] = &BusyLog{l.From, append([]byte(nil), l.Pct...)}
	}
	return c
}
