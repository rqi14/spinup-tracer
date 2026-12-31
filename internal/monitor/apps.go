package monitor

import (
	"log"
	"os"
	"slices"

	"spinuptracer/internal/appconf"
)

// For those who allow it: when the common apps do their scheduled work, read from their own settings by the helper.
// An app keeps only the last run of a task, or those of a day, so the runs are noted here while they are to be had.
type appBook struct {
	now  map[string][]appconf.Task // container -> its tasks, as last read
	runs map[string][]appconf.Task // container -> runs, oldest first
	due  int                       // readings still to do: something used a disk
	next float64
	busy bool
}

const (
	appsEvery = 600  // seconds
	maxRuns   = 300  // per container
	runSlack  = 5.0  // the clocks of file and event
	runTail   = 60.0 // what a task wrote reaches the disk a little later
)

// SSDPools lists the mount points of the SSD pools.
func SSDPools(disksIni string) (out []string) {
	b, err := os.ReadFile(disksIni)
	if err != nil {
		return nil
	}
	for _, s := range parseINI(string(b)) {
		if s.kv["type"] == "Cache" && s.kv["rotational"] == "0" && s.kv["fsStatus"] == "Mounted" {
			out = append(out, "/mnt/"+s.name)
		}
	}
	return out
}

// readApps asks the helper every 10 minutes, but only after a container has used a disk: twice, because a task is
// noted when it ends.
func (m *Monitor) readApps() {
	if m.o.Apps == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if now := m.clock(); m.apps.busy || m.apps.due == 0 || now < m.apps.next {
		return
	} else {
		m.apps.next = now + appsEvery
	}
	m.apps.due--
	m.apps.busy = true
	go func() {
		got, err := m.o.Apps()
		if err != nil {
			log.Printf("spinuptracer: reading the schedules of the apps: %v", err)
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		m.apps.busy = false
		if err == nil {
			m.noteAppsLocked(got)
		}
	}()
}

func (m *Monitor) noteAppsLocked(got map[string][]appconf.Task) {
	latest := map[string][]appconf.Task{}
	now := m.clock()
	for c, tasks := range got {
		runs, seen := m.apps.runs[c], map[string]bool{}
		for i := len(tasks) - 1; i >= 0; i-- { // of several runs the last one stands for the task
			if t := tasks[i]; !seen[t.Name] {
				seen[t.Name] = true
				latest[c] = append(latest[c], t)
			}
		}
		for _, t := range tasks {
			if t.Start <= 0 || t.End < t.Start || t.End > now+60 || t.End < now-30*86400 {
				continue
			}
			if !slices.ContainsFunc(runs, func(r appconf.Task) bool { return r.Name == t.Name && r.Start == t.Start }) {
				runs = append(runs, t)
				m.dirty = true
			}
		}
		slices.SortStableFunc(runs, func(a, b appconf.Task) int {
			switch {
			case a.Start < b.Start:
				return -1
			case a.Start > b.Start:
				return 1
			}
			return 0
		})
		if m.apps.runs == nil {
			m.apps.runs = map[string][]appconf.Task{}
		}
		m.apps.runs[c] = runs[max(0, len(runs)-maxRuns):]
	}
	m.apps.now = latest
}

// runsAtLocked lists what the container's app was doing by itself at that time, as far as the app has noted it.
func (m *Monitor) runsAtLocked(container string, t float64) (out []appconf.Task) {
	for _, r := range m.apps.runs[container] {
		if r.Start-runSlack <= t && t <= r.End+runTail {
			out = append(out, r)
		}
	}
	return out
}
