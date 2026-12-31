package monitor

import (
	"cmp"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"

	"spinuptracer/internal/attrib"
)

// Who keeps a disk awake. Every read or write starts Unraid's spin-down delay again, so a program holds a disk from
// its first access until the delay after its last one. Accesses closer together than the delay are one span: a program
// that copies for hours, or looks at a file every 20 minutes, takes 16 bytes.

const (
	defaultDelay = 1800 // seconds; used when the setting cannot be read, and to join accesses on a disk that never spins down
	maxSpans     = 2000 // per disk and program
	maxUsers     = 300  // programs per disk
	usesKeep     = 90 * 86400
	maxLabels    = 4096
)

type span [2]int64 // first and last access, unix seconds

type lastUse struct {
	T        float64  `json:"t"`
	Who      string   `json:"who"`
	Programs []string `json:"programs,omitempty"`
	File     string   `json:"file,omitempty"`
	Write    bool     `json:"write"`
	key      string
	from     string // the machine it came from
}

type devUser struct {
	d          *disk
	writesOnly bool // a parity disk: only writes to the data disk reach it
}

// devUse is what an access to one device needs. A busy program makes thousands of accesses a second while spans are
// kept in seconds, so one that repeats an access noted less than half a second ago is skipped.
type devUse struct {
	users  []devUser
	recent [4]struct {
		t           float64
		pid         int
		write, disk bool
		remote      string
	}
	next int
}

func (u *devUse) repeated(a *attrib.Access) bool {
	for i := range u.recent {
		if x := &u.recent[i]; x.pid == a.Proc.PID && x.remote == a.Proc.Remote && x.write == a.Write && x.disk == a.Disk && a.T-x.t < 0.5 && a.T >= x.t {
			return true
		}
	}
	x := &u.recent[u.next]
	x.t, x.pid, x.write, x.disk, x.remote = a.T, a.Proc.PID, a.Write, a.Disk, a.Proc.Remote
	u.next = (u.next + 1) % len(u.recent)
	return false
}

// about tells the user which program a short name stands for.
type about struct {
	Cmd   string             `json:"cmd"`                // command line of the process seen last; of the script, if it belongs to one
	Runs  string             `json:"runs,omitempty"`     // what that script ran
	By    string             `json:"by,omitempty"`       // what started it
	Title string             `json:"title,omitempty"`    // of a VM, see vmKey
	File  map[string]string  `json:"file,omitempty"`     // disk -> file used last
	App   map[string]appUse  `json:"app,omitempty"`      // disk -> files of Docker or VMs used there
	From  map[string][]visit `json:"machines,omitempty"` // disk -> where it came from, the latest first

	rhythm map[string]*rhythm // disk -> when it came
}

// appShares are the shares in which Unraid keeps the files of containers and VMs.
var appShares = []string{"appdata", "system", "domains"}

type appUse struct {
	Share string `json:"share"`
	First int64  `json:"first"` // seen, without two weeks in between
	Last  int64  `json:"last"`
}

// noteApp notes when path is in one of appShares on that disk itself.
func (b *about) noteApp(disk, path string, t int64) {
	p, ok := strings.CutPrefix(path, "/mnt/")
	on, p, _ := strings.Cut(p, "/")
	share, _, in := strings.Cut(p, "/")
	if !ok || on != disk || !in || !contains(appShares, share) {
		return
	}
	if b.App == nil {
		b.App = map[string]appUse{}
	}
	a := b.App[disk]
	if a.Share != share && t-a.Last < 86400 { // it uses both: stay with one, or neither would be seen for long
		return
	}
	if t-a.Last > adviceDays*86400 || a.Share != share {
		a.First = t
	}
	b.App[disk] = appUse{share, a.First, t}
}

func (b *about) note(p *attrib.Proc) {
	lines := append([]string{p.Cmd}, p.Parents...)
	if lines[0] == "" {
		lines[0] = p.Comm
	}
	at := 0
	if p.Container == "" {
		for i, l := range lines {
			if strings.HasPrefix(origin(l, nil), "in ") {
				at = i
				break
			}
		}
	}
	b.Cmd, b.Runs, b.By = clip(lines[at], 200), "", ""
	if at > 0 {
		b.Runs = clip(lines[0], 200)
	}
	for _, l := range lines[at+1:] {
		if starter(l) != "ssh" { // "over ssh" says that already
			b.By = clip(l, 200)
			break
		}
	}
}

// procLabel is the cause key of a process, valid while the rest is the same: pids are used again.
type procLabel struct {
	comm, container, cmd, parent, key string
}

type dirtier struct {
	key, from string
	t         float64
}

// useBook is the part of Monitor that this file owns; m.mu guards it.
type useBook struct {
	spans  map[string]map[string][]span // disk -> program (cause key) -> spans
	from   float64                      // when recording began
	byDev  map[uint32]*devUse
	labels map[int]procLabel  // by pid
	dirt   map[uint32]dirtier // who wrote to the page cache of a device last
	about  map[string]*about  // cause key -> what else is known
	delays float64            // when the spin-down delays were read

	defDelay    int64 // of the server, in seconds
	defKnown    bool
	writeMethod string // how the array writes, md_write_method: "1" = turbo write
	tz          string // time zone of the server, timeZone; "" = not known
}

// group is what a user can act on: the container, VM or script, or else the program.
func (c cause) group() (typ, name string) {
	switch {
	case c.kind == "unattributed" || c.kind == "no-io/unknown" || c.kind == "unseen":
		return "unknown", ""
	case c.kind == arrayType:
		return arrayType, c.name
	case strings.HasPrefix(c.container, "vm:"):
		return "vm", vmKey(c.container[3:])
	case strings.HasPrefix(c.container, attrib.Unnamed):
		return "image", c.container[len(attrib.Unnamed):]
	case c.container != "": // before the names below, which a program can give itself
		return "container", c.container
	case c.name == "?": // the client of a user share request was not seen
		return "unknown", ""
	case c.kind == "kernel" || strings.HasPrefix(c.name, "kworker/"):
		return "system", ""
	case strings.HasPrefix(c.origin, "in plugin "):
		return "plugin", c.origin[10:]
	case strings.HasPrefix(c.origin, "in "):
		return "script", c.origin[3:]
	}
	typ, name = "program", c.name
	if strings.HasPrefix(c.origin, "(") && c.origin != "(host)" {
		typ = strings.Trim(c.origin, "()")
		if c.job != "" {
			return typ, c.job
		}
	}
	switch {
	case basics[c.name]:
		name = basicName
	case name == "" && typ == "program": // over before anything could be learned about it
		return "unknown", ""
	}
	return typ, name
}

// basics are the small steps of a script. Without the script their names say nothing, and one script would show up as
// five programs that each kept the disk awake for the same hours. So they are one entry when the script is not known.
var basics = setOf("rm", "mkdir", "rmdir", "chmod", "chown", "ln", "mv", "cp", "cat", "touch", "stat", "ls", "sync", "tail", "head",
	"dd", "install", "truncate", "setfattr", "getfattr", "bash", "sh", "wc", "readlink", "realpath", "mktemp", "test", "df",
	"tr", "cut", "sort", "uniq", "tee", "xargs", "basename", "dirname", "env", "sleep", "seq",
	"sshd", "sshd-session") // these two when they are about to start the command

const basicName = "basic commands"

const commandsKey = "program:" + basicName

// moveVMs gives the VMs in what an earlier version recorded the keys of now, see vmKey.
func moveVMs(by map[string][]span) {
	for k, s := range by {
		if name, ok := strings.CutPrefix(k, "vm:"); ok && vmKey(name) != name {
			delete(by, k)
			to := "vm:" + vmKey(name)
			all := append(by[to], s...)
			slices.SortFunc(all, byStart)
			by[to] = all
		}
	}
}

// mergeBasics joins what an earlier version recorded for each of them.
func mergeBasics(by map[string][]span) {
	for _, typ := range []string{"program:", "ssh:", "unknown:"} {
		to := typ + basicName
		if typ == "unknown:" { // programs without a name
			to = typ
		}
		all := by[to]
		n := len(all)
		for k, s := range by {
			if name, ok := strings.CutPrefix(k, typ); ok && basics[name] || to == typ && k == "program:" {
				all = append(all, s...)
				delete(by, k)
			}
		}
		if len(all) == n {
			continue
		}
		sort.Slice(all, func(i, j int) bool { return all[i][0] < all[j][0] })
		out := all[:1]
		for _, s := range all[1:] {
			if l := &out[len(out)-1]; s[0]-l[1] <= defaultDelay {
				l[1] = max(l[1], s[1])
			} else {
				out = append(out, s)
			}
		}
		by[to] = out
	}
}

// groupLocked returns the key of what caused a wake-up; worked out once, as it means decoding the record.
func (w *Wake) groupLocked() string {
	if w.group != "" {
		return w.group
	}
	c := causeOf(*w)
	k := groupKey(c.group())
	if len(w.Attribution) > 0 { // else it may still be filled in
		w.group, w.chain, w.why = k, c.chain, c
		w.who, w.progs, w.said = w.words()
		w.own = ownOf(w.decoded(), k)
	}
	return k
}

func groupKey(typ, name string) string { return typ + ":" + name }

const systemKey = "system:"

// procKey is the key of a process.
func procKey(comm, container, cmd string, parents []string) string {
	return groupKey(cause{kind: "direct", name: normName(comm), container: container, origin: origin(cmd, parents), job: jobName(cmd, parents)}.group())
}

func (u *useBook) keyOf(p *attrib.Proc) string {
	l := procLabel{comm: p.Comm, container: p.Container, cmd: p.Cmd}
	if len(p.Parents) > 0 {
		l.parent = p.Parents[0]
	}
	if old, ok := u.labels[p.PID]; ok {
		if l.key = old.key; l == old {
			return l.key
		}
	}
	if len(u.labels) >= maxLabels {
		clear(u.labels)
	}
	s := procKey(p.Comm, p.Container, p.Cmd, p.Parents)
	b := u.about[s]
	if b == nil {
		if len(u.about) >= maxLabels {
			clear(u.about)
			clear(u.labels)
		}
		b = &about{File: map[string]string{}}
		u.about[s] = b
	}
	l.key = s
	u.labels[p.PID] = l
	b.note(p)
	return s
}

// useAccess notes an access. It runs for every access, so it is mostly one map lookup, and no allocation.
func (m *Monitor) useAccess(a *attrib.Access) {
	u := &m.uses
	on := u.byDev[a.Dev]
	if on == nil || on.repeated(a) {
		return
	}
	var key, from string
	switch {
	case a.Proc.Comm == "?" && a.Proc.Container == "": // the client of a user share request was not seen
		key = "unknown:"
	case a.Via != "kernel":
		key, from = u.keyOf(&a.Proc), cmp.Or(a.Proc.Remote, commAddr(a.Proc.Comm))
		if a.Proc.Container != "" {
			m.apps.due = 2
		}
		if !a.Disk { // the write reaches the disk later, by a kernel thread
			if a.T >= u.dirt[a.Dev].t { // a user share request is known only when it is answered
				u.dirt[a.Dev] = dirtier{key, from, a.T}
			}
		}
	case !a.Disk:
		return
	default:
		key = systemKey
		dev, lb := m.dirtyOf(a.Dev)
		if d, ok := u.dirt[dev]; ok && a.T-d.t <= lb && m.delayedWrite(*a) {
			key, from = d.key, d.from
		}
	}
	info := u.about[key]
	for _, x := range on.users {
		if x.writesOnly && !a.Write {
			continue
		}
		if info != nil && a.Path != "" {
			info.File[x.d.name] = a.Path
			info.noteApp(x.d.name, a.Path, int64(a.T))
		} else if info != nil && a.Name == "" && strings.HasPrefix(key, "vm:") { // most reads of a VM come without the file: it is its disk
			info.noteApp(x.d.name, info.File[x.d.name], int64(a.T))
		}
		if info != nil {
			if from != "" {
				info.visit(x.d.name, from, int64(a.T))
			}
			r := info.rhythm[x.d.name]
			if r == nil {
				if info.rhythm == nil {
					info.rhythm = map[string]*rhythm{}
				}
				r = &rhythm{}
				info.rhythm[x.d.name] = r
			}
			r.note(int64(a.T))
		}
		m.useAt(x.d, key, int64(a.T))
		l := &x.d.last
		if a.T < l.T || a.T < x.d.asleepAt { // known late: something newer is there, or the disk slept since
			continue
		}
		if l.key != key || a.T-l.T > 60 {
			l.File = ""
		}
		l.T, l.key, l.from, l.Write = a.T, key, from, a.Write
		if a.Path != "" {
			l.File = a.Path
		} else if a.Name != "" && l.File == "" {
			l.File = "…/" + a.Name
		}
	}
}

func (m *Monitor) useAt(d *disk, key string, t int64) {
	by := m.uses.spans[d.name]
	if by == nil {
		by = map[string][]span{}
		m.uses.spans[d.name] = by
	}
	s := by[key]
	if n := len(s); n > 0 && t-s[n-1][1] <= d.hold() {
		if t > s[n-1][1] {
			s[n-1][1] = t
			m.touchedLocked(d)
		}
		return
	}
	if len(s) == 0 && len(by) >= maxUsers {
		oldest, at := "", int64(1<<62)
		for k, v := range by {
			if e := v[len(v)-1][1]; e < at {
				oldest, at = k, e
			}
		}
		delete(by, oldest)
	}
	if len(s) >= maxSpans {
		s = append(s[:0], s[maxSpans/10:]...)
	}
	by[key] = append(s, span{t, t})
	m.dirty = true
}

// hold is how many seconds an access keeps the disk awake.
func (d *disk) hold() int64 {
	if d.delay > 0 {
		return d.delay
	}
	return defaultDelay
}

// oldDelay makes the uses from before the spin-down delay was changed end so much later or earlier that, with the delay of
// now, they hold the disk for as long as they did then. x is an entry of Monitor.delays.
func oldDelay(uses map[string][]span, x [3]int64) map[string][]span {
	if x[2] == 0 {
		return uses
	}
	out := make(map[string][]span, len(uses))
	for k, s := range uses {
		s = slices.Clone(s)
		for i := range s {
			if s[i][1] < x[1] {
				s[i][1] += x[2] - x[0]
			}
		}
		out[k] = s
	}
	return out
}

// parseDelay reads Unraid's setting: 0 = never, 1..9 = hours, else minutes. ok is false for "use the default".
func parseDelay(s string) (secs int64, ok bool) {
	n, err := strconv.ParseInt(s, 10, 32)
	switch {
	case err != nil || n < 0:
		return 0, false
	case n < 10:
		return n * 3600, true
	}
	return n * 60, true
}

// readDelaysLocked picks up the spin-down delays (disks.ini, default in var.ini), at most once a minute.
func (m *Monitor) readDelaysLocked(now float64) {
	if now-m.uses.delays < 60 && now >= m.uses.delays {
		return
	}
	m.uses.delays = now
	def, known, method, tz := int64(0), false, "", ""
	if b, err := os.ReadFile(m.o.VarIni); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			switch k, v, _ := strings.Cut(strings.TrimSpace(l), "="); k {
			case "spindownDelay":
				def, known = parseDelay(strings.Trim(v, `"`))
			case "md_write_method":
				method = strings.Trim(v, `"`)
			case "timeZone":
				tz = strings.Trim(v, `"`)
			}
		}
	}
	m.uses.defDelay, m.uses.defKnown, m.uses.writeMethod, m.uses.tz = def, known, method, tz
	b, err := os.ReadFile(m.o.DisksIni)
	if err != nil {
		return
	}
	for _, s := range parseINI(string(b)) {
		d := m.disks[s.name]
		if d == nil {
			continue
		}
		d.delay, d.ownDelay = parseDelay(s.kv["spindownDelay"])
		if d.delayKnown = true; !d.ownDelay {
			d.delay, d.delayKnown = def, known
		}
		if old, ok := m.delays[s.name]; d.delayKnown && (!ok || old[0] != d.delay) {
			since := int64(now)
			if !ok { // it may have been like this for years
				since = 0
			}
			m.delays[s.name] = [3]int64{d.delay, since, old[0]}
			m.dirty = true
		}
	}
}

// rebuildUsersLocked maps device numbers to the disks an access reaches.
func (m *Monitor) rebuildUsersLocked() {
	m.uses.byDev = map[uint32]*devUse{}
	for _, n := range m.order {
		d := m.disks[n]
		devs, writesOnly := m.devSet(d)
		for dv := range devs {
			if m.uses.byDev[dv] == nil {
				m.uses.byDev[dv] = &devUse{}
			}
			u := m.uses.byDev[dv]
			u.users = append(u.users, devUser{d, writesOnly})
		}
	}
}

// pruneUsesLocked forgets spans older than usesKeep. Called before saving.
func (m *Monitor) pruneUsesLocked(now float64) {
	cut := int64(now) - usesKeep
	for _, by := range m.uses.spans {
		for k, s := range by {
			i := 0
			for i < len(s) && s[i][1] < cut {
				i++
			}
			if i == len(s) {
				delete(by, k)
			} else if i > 0 {
				by[k] = append([]span(nil), s[i:]...)
			}
		}
	}
	for k := range m.uses.about {
		used := false
		for _, by := range m.uses.spans {
			used = used || by[k] != nil
		}
		if !used {
			delete(m.uses.about, k)
			clear(m.uses.labels) // a process that is still known by its label gets a new entry
		}
	}
}

// ---------------------------------------------------------------- query

type held struct {
	total float64 // seconds the disk was awake with this program holding it
	alone float64 // of these, seconds nothing else held it: what removing the program would have saved
	solo  []cut   // when that was
}

type cut struct{ a, b float64 }

// holdTimes works out for one disk how long each program held it, within the awake pieces.
func holdTimes(spans map[string][]span, delay float64, awake []cut) map[string]*held {
	type edge struct {
		t    float64
		id   int
		open bool
	}
	var edges []edge
	var hs []*held // by id
	kernel, out := -1, map[string]*held{}
	for key, s := range spans {
		if !slices.IsSortedFunc(s, byStart) {
			s = slices.Clone(s)
			slices.SortFunc(s, byStart)
		}
		h, i := &held{}, 0
		var end float64 // spans of one program can overlap: count a moment once
		for _, x := range s {
			a, b := max(float64(x[0]), end), float64(x[1])+delay
			if b <= a {
				continue
			}
			end = b
			for i < len(awake) && awake[i].b <= a {
				i++
			}
			for j := i; j < len(awake) && awake[j].a < b; j++ {
				p, q := max(a, awake[j].a), min(b, awake[j].b)
				if q > p {
					h.total += q - p
					edges = append(edges, edge{p, len(hs), true}, edge{q, len(hs), false})
				}
			}
		}
		if h.total > 0 {
			if key == systemKey {
				kernel = len(hs)
			}
			out[key], hs = h, append(hs, h)
		}
	}
	slices.SortFunc(edges, func(a, b edge) int { return cmp.Compare(a.t, b.t) })
	// How many programs hold the disk, and the sum of their ids: when it is one, the sum tells which. The kernel works
	// for the programs, late: that does not make it another user of the disk.
	active, programs, sum, prev := make([]int, len(hs)), 0, 0, 0.0
	for _, e := range edges {
		id := -1
		if programs == 1 {
			id = sum
		} else if programs == 0 && kernel >= 0 && active[kernel] > 0 {
			id = kernel
		}
		if id >= 0 && e.t > prev {
			h := hs[id]
			h.alone += e.t - prev
			if n := len(h.solo); n > 0 && h.solo[n-1].b == prev {
				h.solo[n-1].b = e.t
			} else {
				h.solo = append(h.solo, cut{prev, e.t})
			}
		}
		prev = e.t
		was := active[e.id] > 0 // edges at the same moment can come in any order
		if e.open {
			active[e.id]++
		} else {
			active[e.id]--
		}
		if is := active[e.id] > 0; is != was && e.id != kernel {
			if is {
				programs, sum = programs+1, sum+e.id
			} else {
				programs, sum = programs-1, sum-e.id
			}
		}
	}
	return out
}

func byStart(a, b span) int { return cmp.Compare(a[0], b[0]) }

// awakePieces returns when the disk was awake, without the times covered by a note or a pause unless expected is set.
func awakePieces(trs []Transition, notes []Note, name string, from, now float64, expected bool) (out []cut) {
	for _, s := range segments(trs, name, from, now) {
		if s.State == "awake" {
			out = append(out, cut{s.T0, s.T1})
		}
	}
	if expected {
		return out
	}
	for _, n := range notes {
		var next []cut
		for _, c := range out {
			if n.T1 <= c.a || n.T0 >= c.b {
				next = append(next, c)
				continue
			}
			if n.T0 > c.a {
				next = append(next, cut{c.a, n.T0})
			}
			if n.T1 < c.b {
				next = append(next, cut{n.T1, c.b})
			}
		}
		out = next
	}
	return out
}

// Holders says who kept one disk awake and when, for the pop-up of the timeline.
type Holders struct {
	From  float64  `json:"from"`               // nothing is known before this
	Hold  int64    `json:"hold"`               // seconds an access keeps the disk awake
	Never bool     `json:"never"`              // set to never spin down: the setting keeps it awake, no program
	Was   int64    `json:"hold_was,omitempty"` // the same before hold_since, when the delay was changed
	Since int64    `json:"hold_since,omitempty"`
	Users []Holder `json:"users"` // the one that held it longest first
}

type Holder struct {
	Who      string   `json:"who"`
	Programs []string `json:"programs,omitempty"` // see programsOf
	Type     string   `json:"type"`
	Cmd      string   `json:"cmd,omitempty"` // see about
	Runs     string   `json:"runs,omitempty"`
	By       string   `json:"by,omitempty"`
	From     []string `json:"remotes,omitempty"`
	File     string   `json:"file,omitempty"` // used last on this disk
	Spans    []span   `json:"spans"`          // first and last access of each period of use
	total    int64
}

const maxHolders = 100 // programs in one answer

func (m *Monitor) Holders(disk string, hours int) Holders {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.clock()
	m.readDelaysLocked(now)
	d := m.disks[disk]
	from := int64(now) - int64(hours)*3600
	res := Holders{From: max(m.uses.from, float64(from)), Hold: d.hold(), Never: d.delayKnown && d.delay == 0, Users: []Holder{}}
	if res.Never {
		return res
	}
	if x := m.delays[disk]; x[2] > 0 {
		res.Since, res.Was = x[1], x[2]
	}
	for key, spans := range m.uses.spans[disk] {
		typ, _, _ := strings.Cut(key, ":")
		h := Holder{Type: typ, Programs: programsOf(key)}
		if b := m.uses.about[key]; b != nil {
			h.Cmd, h.Runs, h.By, h.From, h.File = b.Cmd, b.Runs, b.By, machines(b.From[disk], from), b.File[disk]
		}
		h.Who = whoLabel(key, h.From)
		if len(h.From) > 1 { // which of them it was at a certain moment is not recorded
			h.Who = whoLabel(key, nil)
		}
		for _, s := range spans {
			hold := res.Hold
			if s[1] < res.Since {
				hold = res.Was
			}
			if s[1]+hold > from {
				h.Spans = append(h.Spans, s)
				h.total += s[1] + hold - max(s[0], from)
			}
		}
		if h.Spans != nil {
			res.Users = append(res.Users, h)
		}
	}
	sort.Slice(res.Users, func(i, j int) bool {
		a, b := &res.Users[i], &res.Users[j]
		return a.total > b.total || a.total == b.total && a.Who < b.Who
	})
	res.Users = res.Users[:min(len(res.Users), maxHolders)]
	return res
}

type CauseList struct {
	Culprits  []Culprit          `json:"culprits"`
	Never     []string           `json:"never,omitempty"` // disks set to never spin down: the setting keeps them awake, no program
	More      int                `json:"more,omitempty"`  // causes left out, and their wake-ups
	MoreWakes int                `json:"more_wakes,omitempty"`
	Days      int                `json:"days"`
	AwakeH    map[string]float64 `json:"awake_h"`       // per disk: hours awake in these days
	From      float64            `json:"recorded_from"` // before this, a wake-up counts as one spin-down delay
}

// Causes ranks what woke the disks and kept them awake: one entry per container, VM, script or program, most hours first.
func (m *Monitor) Causes(days int, disk string, limit int, expected bool) CauseList {
	m.mu.Lock()
	now := m.clock()
	m.readDelaysLocked(now)
	wakes := append([]Wake(nil), m.wakes...)
	trs := append([]Transition(nil), m.transitions...)
	notes := append([]Note(nil), m.notes...)
	res := CauseList{Days: days, AwakeH: map[string]float64{}, From: m.uses.from}
	spans, delay, change := map[string]map[string][]span{}, map[string]float64{}, map[string][3]int64{}
	for _, n := range m.order {
		if disk != "" && disk != n {
			continue
		}
		if d := m.disks[n]; d.delayKnown && d.delay == 0 {
			res.Never = append(res.Never, n)
			continue
		}
		spans[n], delay[n], change[n] = map[string][]span{}, float64(m.disks[n].hold()), m.delays[n]
		for k, s := range m.uses.spans[n] {
			spans[n][k] = append([]span(nil), s...)
		}
	}
	from := now - float64(days)*86400
	known, visits, every := make(map[string]about, len(m.uses.about)), map[string][]visit{}, map[string]int64{}
	for k, b := range m.uses.about {
		known[k] = about{Cmd: b.Cmd, Runs: b.Runs, By: b.By, App: map[string]appUse{}}
		for n, a := range b.App {
			// Twice at least an hour apart: not somebody who only looked something up there.
			if (disk == "" || n == disk) && float64(a.Last) >= from && a.Last-a.First >= 3600 && m.disks[n] != nil {
				known[k].App[n] = a
			}
		}
		for n, r := range b.rhythm {
			if e := r.every(); e > 0 && (disk == "" || n == disk) && float64(r.last) >= from && (every[k] == 0 || e < every[k]) {
				every[k] = e
			}
		}
		for n, l := range b.From {
			for _, v := range l {
				if (disk == "" || n == disk) && float64(v.T) >= from {
					visits[k] = addVisit(visits[k], v.From, v.T)
				}
			}
		}
	}
	m.mu.Unlock()

	groups := map[string]*Culprit{}
	get := func(key string) *Culprit {
		g := groups[key]
		if g == nil {
			typ, name, _ := strings.Cut(key, ":")
			g = &Culprit{Type: typ, Name: name, Programs: programsOf(key), PerDisk: map[string]int{}, AwakePerDisk: map[string]float64{},
				Cmd: known[key].Cmd, Runs: known[key].Runs, By: known[key].By, visits: visits[key], Every: every[key]}
			for n, a := range known[key].App {
				if g.Apps == nil {
					g.Apps = map[string]string{}
				}
				g.Apps[n] = a.Share
			}
			groups[key] = g
		}
		return g
	}
	parts, keys := culprits(wakes, now, days, disk, expected, m.loc)
	for i, p := range parts { // most frequent first
		g := get(keys[i])
		if g.Count == 0 {
			g.Kind, g.First = p.Kind, p.First
		}
		g.Count += p.Count
		for d, n := range p.PerDisk {
			g.PerDisk[d] += n
		}
		for h, n := range p.Hours {
			g.Hours[h] += n
		}
		g.First = min(g.First, p.First)
		if p.Last >= g.Last {
			g.Last, g.Example = p.Last, p.Example
		}
		for _, v := range p.visits {
			g.visits = addVisit(g.visits, v.From, v.T)
		}
		g.Programs = addNames(g.Programs, p.Programs...)
		p.Programs = nil
		g.Parts = append(g.Parts, p)
	}
	for _, w := range wakes { // a wake-up from before the recording, or without a use that was seen, holds the disk for at least one delay
		if s := spans[w.Disk]; s != nil && w.T >= from && (expected || !w.Expected) {
			c := causeOf(w)
			if w.T >= res.From && !strings.HasPrefix(c.kind, "no-io") && c.kind != "unseen" {
				continue
			}
			k := groupKey(c.group())
			s[k] = append(s[k], span{int64(w.T), int64(w.T)})
			if w.T < res.From {
				get(k).Estimated = true
			}
		}
	}
	for n, s := range spans {
		awake := awakePieces(trs, notes, n, from, now, expected)
		sum := 0.0
		for _, c := range awake {
			sum += c.b - c.a
		}
		res.AwakeH[n] = sum / 3600
		for k, h := range holdTimes(oldDelay(s, change[n]), delay[n], awake) {
			if k == systemKey { // it works for the programs that use the disk: only what none of them explains is its own
				h.total = h.alone
			}
			if groups[k] == nil && h.total < 60 {
				continue
			}
			g := get(k)
			g.AwakeH += h.total / 3600
			g.AloneH += h.alone / 3600
			g.AwakePerDisk[n] = h.total / 3600
			for _, x := range s[k] {
				if float64(x[1]) >= from {
					g.Uses++
				}
			}
		}
	}
	out := make([]Culprit, 0, len(groups))
	for k, g := range groups {
		g.Remotes = machines(g.visits, 0)
		g.Who = whoLabel(k, g.Remotes)
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := &out[i], &out[j]
		if ua, ub := a.Type == "unknown", b.Type == "unknown"; ua != ub { // says nothing about a cause
			return ub
		}
		if a.AwakeH != b.AwakeH {
			return a.AwakeH > b.AwakeH
		}
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		return a.Who < b.Who
	})
	if len(out) > limit {
		for _, c := range out[limit:] {
			res.MoreWakes += c.Count
		}
		res.More = len(out) - limit
		out = out[:limit]
	}
	res.Culprits = out
	return res
}
