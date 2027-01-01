package monitor

import (
	"slices"
	"sort"
	"strings"
	"time"
)

// Culprit is one recurring cause of wake-ups, aggregated over many wake records.
type Culprit struct {
	Who     string         `json:"who"`  // short human label: `find in container "backup" ← /bin/sh /scripts/nightly.sh`
	Kind    string         `json:"kind"` // user-share | direct | write-back | kernel | no-io | no-io/unknown | unattributed
	Count   int            `json:"count"`
	PerDisk map[string]int `json:"per_disk"`
	First   float64        `json:"first"`
	Last    float64        `json:"last"`
	Hours   [24]int        `json:"hours"` // wake counts by local hour of day: a cron-like schedule shows up as a spike
	Example struct {
		ID      int    `json:"id"`
		Summary string `json:"summary"`
	} `json:"example"` // the most recent wake of this group
	Remotes  []string `json:"remotes,omitempty"`  // machines it came from, at most 5
	Programs []string `json:"programs,omitempty"` // what ran, as far as the title does not say it; at most 8
	visits   []visit

	// Set on an entry of Causes, which stands for everything one container, VM, script or program did.
	Type         string             `json:"type,omitempty"` // container | vm | plugin | script | ssh | cron | at | web | terminal | program | system | unknown
	Name         string             `json:"name,omitempty"`
	Cmd          string             `json:"cmd,omitempty"`       // command line seen last; of the script, if it is one
	Runs         string             `json:"runs,omitempty"`      // what that script ran
	By           string             `json:"by,omitempty"`        // what started it
	Uses         int                `json:"uses,omitempty"`      // separate periods of use, more than the spin-down delay apart
	Apps         map[string]string  `json:"apps,omitempty"`      // disk -> share, for files of containers and VMs that it uses there
	Every        int64              `json:"every_s,omitempty"`   // seconds from one visit to the next, when it comes back regularly
	Estimated    bool               `json:"estimated,omitempty"` // part of it is from before the recording: awake_h is a minimum, alone_h not known
	AwakeH       float64            `json:"awake_h"`             // hours it kept disks awake, the delay after each use included, summed over the disks
	AloneH       float64            `json:"alone_h"`             // of these, hours nothing else did
	AwakePerDisk map[string]float64 `json:"awake_per_disk,omitempty"`
	Parts        []Culprit          `json:"parts,omitempty"` // its different ways to wake a disk, most frequent first
}

type cause struct {
	kind, name, container, parent string
	remotes                       []string
	origin                        string   // for a program on the host, see origin()
	job                           string   // for a remote login, see jobName()
	chain                         []string // command lines of the parents, nearest first
}

func (c cause) key() string {
	return strings.Join([]string{c.kind, c.name, c.container, c.parent}, "\x00")
}

func (c cause) label() string {
	switch c.kind {
	case "unattributed":
		return "unattributed"
	case "kernel":
		return "kernel threads (no user process seen)"
	case "unseen":
		return "program not seen"
	case "no-io/unknown":
		return "no I/O seen, program unknown"
	}
	s := c.name
	if c.container != "" {
		s += " " + where(c.container)
	}
	if c.parent != "" {
		s += " ← " + c.parent
	}
	return s
}

// short names a cause for the lists: the title it has in Top causes, and the programs that did it.
func (c cause) short() (who string, programs []string) {
	typ, name := c.group()
	key := groupKey(typ, name)
	who = whoLabel(key, c.remotes)
	if typ == "unknown" || typ == "system" || typ == arrayType {
		return who, nil
	}
	// The key lists the programs of the command. Its line is recorded up to a length, so the one that used the disk can be missing.
	programs = programsOf(key)
	if typ != "vm" && !strings.HasPrefix(c.name, "sshd") && !contains(strings.Split(name, ", "), c.name) {
		programs = addNames(programs, c.name)
	}
	if c.kind == "no-io" {
		who += ", probably"
	}
	return who, programs
}

// wrappers only run another program: naming them as the cause hides the script behind them.
var wrappers = map[string]bool{"timeout": true, "nice": true, "ionice": true, "env": true, "nohup": true,
	"setsid": true, "stdbuf": true, "chrt": true, "taskset": true}

// nearest names the closest parent that says something about the cause.
func nearest(parents []string) string {
	if len(parents) == 0 {
		return ""
	}
	for _, p := range parents {
		cmd, _, _ := strings.Cut(p, " ")
		if !wrappers[cmd[strings.LastIndexByte(cmd, '/')+1:]] {
			return clip(p, 100)
		}
	}
	return clip(parents[0], 100)
}

func viaKind(via string) string {
	switch via {
	case "fuse":
		return "user-share"
	case "direct":
		return "direct"
	}
	return "direct"
}

// causeOf reduces a wake record to a stable identity of what woke the disk: the same script or container
// doing the same thing gives the same cause every night, whatever files it touched.
func causeOf(w Wake) cause { return causeFrom(w.decoded()) }

func causeFrom(at *Attribution) cause {
	c := causeIn(at)
	if strings.HasPrefix(c.container, "vm:") { // its threads have names such as "CPU 0/KVM"
		c.name = "qemu"
	}
	return c
}

func causeIn(at *Attribution) cause {
	if at == nil ||
		(at.Trigger == nil && len(at.Clients) == 0 && len(at.Execs) == 0 && at.Summary == "") {
		return cause{kind: "unattributed"}
	}
	if at.Array != "" {
		return cause{kind: arrayType, name: at.Array}
	}
	var remotes []string
	add := func(r string) {
		if r == "" {
			return
		}
		for i, have := range remotes { // one computer, once with its name and once without
			if machine(have) == machine(r) {
				if better(r, have, false) {
					remotes[i] = r
				}
				return
			}
		}
		remotes = append(remotes, r)
	}
	if t := at.Trigger; t != nil {
		if at.delayed() {
			for _, d := range at.Dirtiers {
				if d.program() {
					add(d.Remote)
					return cause{"write-back", normName(d.Proc), d.Container, nearest(d.Parents), remotes, origin(d.Cmd, d.Parents), jobName(d.Cmd, d.Parents), d.Parents}
				}
			}
			return cause{kind: "kernel"}
		}
		add(t.Proc.Remote)
		key := procKey(t.Proc.Comm, t.Proc.Container, t.Proc.Cmd, t.Proc.Parents)
		for _, c := range at.Clients { // several sessions of the program that woke it, not who else used the disk
			if c.Remote != "" && procKey(c.Proc, c.Container, c.Cmd, c.Parents) == key {
				add(c.Remote)
			}
		}
		if (t.Via == "kernel" || t.Proc.Kernel) && t.Proc.Comm != "nfsd" {
			return cause{kind: "kernel"}
		}
		return cause{viaKind(t.Via), normName(t.Proc.Comm), t.Proc.Container, nearest(t.Proc.Parents), remotes, origin(t.Proc.Cmd, t.Proc.Parents), jobName(t.Proc.Cmd, t.Proc.Parents), t.Proc.Parents}
	}
	if len(at.Clients) > 0 { // older record without a trigger
		c := at.Clients[at.lead]
		add(c.Remote)
		return cause{viaKind(c.Via), normName(c.Proc), c.Container, nearest(c.Parents), remotes, origin(c.Cmd, c.Parents), jobName(c.Cmd, c.Parents), c.Parents}
	}
	for _, e := range at.Execs {
		if !e.Background {
			return cause{"no-io", e.Exe, e.Container, nearest(e.Parents), nil, origin("", e.Parents), jobName("", e.Parents), e.Parents}
		}
	}
	if at.Summary != "" && !strings.HasPrefix(at.Summary, "no I/O seen") && !strings.HasPrefix(at.Summary, "nothing identified") {
		return cause{kind: "unseen"} // it was used
	}
	return cause{kind: "no-io/unknown"}
}

func normName(n string) string {
	if isSmbd(n) {
		return "smbd"
	}
	return n
}

// culprits groups the wakes of the last `days` days (rolling, counted back from now) by cause. Wakes marked
// expected (a note or a pause covered them) are left out unless includeExpected. disk "" = all disks.
// loc decides what "local hour" means for the histogram. group[i] is the key of the group (see uses.go) of list[i].
func culprits(wakes []Wake, now float64, days int, disk string, includeExpected bool, loc *time.Location) (list []Culprit, group []string) {
	since := now - float64(days)*86400
	groups, keys := map[string]*Culprit{}, map[*Culprit]string{}
	for _, w := range wakes {
		if w.T < since || w.T > now || (disk != "" && w.Disk != disk) || (w.Expected && !includeExpected) {
			continue
		}
		c, in := w.why, w.group // two scripts run by the same interpreter are two causes
		if in == "" {
			c = causeOf(w)
			in = groupKey(c.group())
		}
		k := c.key() + "\x00" + in
		g := groups[k]
		if g == nil {
			_, progs := c.short()
			g = &Culprit{Who: c.label(), Programs: progs, Kind: c.kind, PerDisk: map[string]int{}, First: w.T, Last: w.T}
			groups[k], keys[g] = g, in
		}
		g.Count++
		g.PerDisk[w.Disk]++
		g.First, g.Last = min(g.First, w.T), max(g.Last, w.T)
		g.Hours[time.Unix(int64(w.T), 0).In(loc).Hour()]++
		for _, r := range slices.Backward(c.remotes) { // the one that woke it comes first
			g.visits = addVisit(g.visits, r, int64(w.T))
		}
		if w.T >= g.Last {
			_, _, said := w.words()
			g.Example.ID, g.Example.Summary = w.ID, said
		}
	}
	out := make([]*Culprit, 0, len(groups))
	for _, g := range groups {
		g.Remotes = machines(g.visits, 0)
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool {
		// Wakes nobody could attribute (history from before tracing, paused periods) say nothing about a
		// cause: list them after every real cause however many there are.
		if ui, uj := out[i].Kind == "unattributed", out[j].Kind == "unattributed"; ui != uj {
			return uj
		}
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		if out[i].Last != out[j].Last {
			return out[i].Last > out[j].Last
		}
		return out[i].Who < out[j].Who
	})
	for _, g := range out {
		list, group = append(list, *g), append(group, keys[g])
	}
	return list, group
}

func contains(s []string, x string) bool {
	for _, y := range s {
		if y == x {
			return true
		}
	}
	return false
}

// summaryOf describes a wake-up in a sentence: the stored summary, or what records without one contain.
func summaryOf(w *Wake, at *Attribution) string {
	switch {
	case w.Paused:
		return "tracing was paused; not attributed"
	case at != nil && at.Summary != "":
		return at.Summary
	case at != nil && len(at.Clients) > 0:
		c := at.Clients[at.lead]
		who, from := describe(c.Proc, c.Cmd, c.Container, c.Remote, c.Parents, 0)
		return who + " used the disk" + from + " (older record, no summary)"
	case at != nil && len(at.Execs) > 0:
		return summarizeNoIO(at)
	case w.Legacy:
		return "imported from the old log, no attribution recorded"
	case w.Pending:
		return "just woke up, the cause follows in a moment"
	}
	return "not captured"
}
