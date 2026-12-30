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
	Pct  []byte `json:"pct"`  // 0..100, or busyUnknown when the disk was asleep or not watched; or a movedCode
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

// movedCode packs an amount of data into a byte: four steps for every doubling, rounded up; 100 is 32 GB or more.
func movedCode(kb float64) byte { return byte(min(100, math.Ceil(4*math.Log2(1+max(0, kb))))) }

func movedKB(c int) float64 { return math.Exp2(float64(c)/4) - 1 }

// sampleMoved notes every 5 minutes how much each disk has read and written since the last time, whoever did it: one
// small file of the kernel per disk, which a sleeping disk does not notice. What was not watched from the first to the
// last second stays unknown. It is no reason to save: an idle server must not write its history every hour.
func (m *Monitor) sampleMoved() {
	slot := int64(m.clock()) / busyStep
	if slot == m.movedAt {
		return
	}
	was, prev := m.movedAt, m.movedPrev
	if m.movedAt = slot; was == 0 { // just started: these 5 minutes have begun without it
		return
	}
	var devs []poolDev
	m.mu.Lock()
	for _, n := range m.order {
		devs = append(devs, poolDev{name: n, device: m.disks[n].device})
	}
	m.mu.Unlock()
	cur := m.readDevs(devs)
	m.movedPrev = cur
	if slot != was+1 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, d := range devs {
		a, ok := prev[d.device]
		b, ok2 := cur[d.device]
		if !ok || !ok2 || b.r < a.r || b.w < a.w {
			continue
		}
		l := m.moved[d.name]
		if l == nil {
			l = &BusyLog{}
			m.moved[d.name] = l
		}
		l.set(was, movedCode(float64(b.r-a.r+b.w-a.w)/1024))
	}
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
