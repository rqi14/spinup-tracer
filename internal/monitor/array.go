package monitor

import (
	"encoding/json"
	"strconv"
	"strings"
)

// What the array does by itself: a parity check, a rebuild. The md driver reads below the device that is traced, so no
// program is ever seen doing it, but /proc/mdstat says that it is at work.
type arrayWork struct {
	name  string        // "" = nothing
	since int64         // when it began, as Unraid notes it; 0 = not known
	pos   int64         // how far it is, in KB
	size  map[int]int64 // by md index, in KB: a smaller disk is done earlier
}

const arrayType = "array"

// What it means for the disks, for the record of a wake-up.
var arrayDoes = map[string]string{
	"Parity check": "a parity check was running: Unraid reads all disks of the array to compare them with the parity",
	"Read check":   "a read check was running: Unraid reads all data disks",
	"Parity sync":  "a parity sync was running: Unraid reads all data disks and writes the parity",
	"Disk rebuild": "a disk rebuild was running: Unraid reads all other disks of the array and writes the new one",
}

func parseArrayWork(text string) (w arrayWork) {
	kv := map[string]string{}
	w.size = map[int]int64{}
	for _, l := range strings.Split(text, "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(l), "=")
		if i, ok := strings.CutPrefix(k, "rdevSize."); ok {
			n, err := strconv.Atoi(i)
			if size, err2 := strconv.ParseInt(v, 10, 64); err == nil && err2 == nil {
				w.size[n] = size
			}
		} else if strings.HasPrefix(k, "mdResync") || k == "sbSynced" {
			kv[k] = v
		}
	}
	num := func(k string) int64 { n, _ := strconv.ParseInt(kv[k], 10, 64); return n }
	if num("mdResync") <= 0 { // not running, or paused
		return w
	}
	switch what, on, _ := strings.Cut(kv["mdResyncAction"], " "); {
	case what == "check" && on != "":
		w.name = "Parity check"
	case what == "check":
		w.name = "Read check"
	case what == "recon" && strings.Contains(on, "D"):
		w.name = "Disk rebuild"
	case what == "recon":
		w.name = "Parity sync"
	}
	w.pos, w.since = num("mdResyncPos"), num("sbSynced")
	return w
}

// arrayUseLocked notes that the array itself used a disk just now.
func (m *Monitor) arrayUseLocked(d *disk, now float64) {
	w := &m.array
	if w.name == "" || d.idx < 0 || now < m.pausedUntil || w.size[d.idx] > 0 && w.pos >= w.size[d.idx] {
		return
	}
	key := groupKey(arrayType, w.name)
	from := now
	if !d.arraySeen && w.since > 0 && d.state == "awake" { // it was at work before the plugin started
		from = min(now, max(float64(w.since), d.since))
		if s := m.uses.spans[d.name][key]; len(s) > 0 {
			from = max(from, float64(s[len(s)-1][1]))
		}
	}
	m.useAt(d, key, int64(from))
	if s := m.uses.spans[d.name][key]; from < now {
		s[len(s)-1][1] = int64(now)
	}
	if !d.arraySeen {
		d.arraySeen = true
		m.nameArrayWakesLocked(d)
	}
	if l := &d.last; now >= l.T {
		*l = lastUse{T: now, key: key}
	}
}

// arrayAtLocked returns what the array was doing when it woke the disk at t, seen awake at seen.
func (m *Monitor) arrayAtLocked(d *disk, at *Attribution, t, seen float64) string {
	for k, s := range m.uses.spans[d.name] {
		name, ok := strings.CutPrefix(k, arrayType+":")
		if !ok {
			continue
		}
		for _, x := range s { // sampled every 2 seconds; a program that came before it is the cause
			if a := float64(x[0]); a <= seen+winAfter && float64(x[1]) >= t && (at.Trigger == nil || at.Trigger.T >= a-2*sampleSecs) {
				return name
			}
		}
	}
	return ""
}

// nameArrayWakesLocked completes records from before the plugin knew that the array was at work.
func (m *Monitor) nameArrayWakesLocked(d *disk) {
	for i := range m.wakes {
		w := &m.wakes[i]
		if w.Disk != d.name || w.Pending || !w.HadIO || w.T < float64(m.array.since)-10 || m.array.since == 0 {
			continue
		}
		at := w.decoded()
		if at == nil || at.Trigger != nil || at.Array != "" || len(at.Clients) > 0 {
			continue
		}
		if at.Array = m.arrayAtLocked(d, at, w.T, w.Observed); at.Array == "" {
			continue
		}
		at.Summary, at.Execs = arrayDoes[at.Array], []ExecCount{}
		if b, err := json.Marshal(at); err == nil {
			w.Attribution, w.group, w.said = b, "", ""
			w.groupLocked()
			m.dirty = true
		}
	}
}
