package attrib

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"spinuptracer/internal/appconf"
)

const (
	procTTL        = 60 * time.Second // pids are reused; short enough to not matter
	nodeCap        = 20000
	maxParents     = 8
	chainTTL       = 10 * time.Second
	ancKeep        = time.Hour // how long an ancestor that is gone is remembered
	chainMissTTL   = 2 * time.Second
	chainCap       = 2048
	ParentLen      = 160
	pathTTL        = 60 * time.Second
	dockerRetry    = 2 * time.Second
	mapCap         = 4096
	maxScansPerSec = 5
	maxFDs         = 4096
	maxDirFDs      = 16384                  // the newest ones matter there, and they come last
	maxProcRead    = 4096                   // of a file in /proc: a program can make its own command line gigabytes long
	maxMaskTime    = 200 * time.Millisecond // per second
	pfKthread      = 0x00200000             // PF_KTHREAD in /proc/<tid>/stat flags
)

type procEnt struct {
	p     Proc
	exp   time.Time
	named bool // looked up for an event that had the name
}

// node is what is known about a pid: from fork and exec events, or read while it ran. It is what remains when the
// process is over, and holds until another process with that pid is forked.
type node struct {
	ppid      int
	comm, exe string
	args      string // its command line, NUL separated and not masked: see cmd
	next      string // the arguments of an exec that is under way
	cont      string // container, when known: inherited at fork, or learned while the process was alive
	seen      time.Time
	born      time.Time // when its fork was seen
}

type pathKey struct {
	dev uint32
	ino uint64
}
type ancKey struct {
	pid  int // the starting ancestor: the task's parent
	want bool
}
type ancEnt struct {
	parents           []string
	container, remote string
	exp               time.Time
}

// ancProc is a live ancestor as read from /proc. Many processes share the upper part of their ancestry
// (a shell, crond, sshd), so each ancestor is read once per chainTTL, not once per chain.
type ancProc struct {
	label, comm, shim string // shim: container id, when this is a container runtime shim
	ppid              int
	stop              bool // kernel thread or unreadable: the walk ends here
	exp               time.Time
}
type dirKey struct {
	tid int
	dev uint32
}
type pathEnt struct {
	path string
	exp  time.Time
}

// ProcResolver implements Resolver from /proc and the docker socket. It never touches array disks.
type ProcResolver struct {
	root string
	sock string
	ops  Ops              // what needs root
	now  func() time.Time // tests replace it

	mu         sync.Mutex
	cache      map[int]procEnt
	nodes      map[int]node
	names      map[string]string // docker container id -> name
	lastFetch  time.Time
	paths      map[pathKey]pathEnt
	dirs       map[dirKey]pathEnt
	chains     map[ancKey]ancEnt // memoized ancestor walks, see ancestry
	chainOrder []ancKey
	ancs       map[int]ancProc
	ssh        map[int]sshEnt // sshd session pid -> client, see ssh.go
	readlink   func(string) (string, error)
	readFile   func(string) ([]byte, error) // readProc; tests count calls
	mounts     map[uint32]string            // see SetMounts
	diskDirs   map[uint32]string            // see SetDirs
	opens      []string                     // see NoteOpen
	inos       map[inoKey]pathEnt
	scans      budget
	sshScans   budget
	inoAsks    budget
}

func NewProcResolver(procRoot, dockerSock string) *ProcResolver {
	r := &ProcResolver{
		root:     procRoot,
		now:      time.Now,
		sock:     dockerSock,
		cache:    map[int]procEnt{},
		nodes:    map[int]node{},
		names:    map[string]string{},
		paths:    map[pathKey]pathEnt{},
		inos:     map[inoKey]pathEnt{},
		dirs:     map[dirKey]pathEnt{},
		ssh:      map[int]sshEnt{},
		chains:   map[ancKey]ancEnt{},
		ancs:     map[int]ancProc{},
		readlink: os.Readlink,
		readFile: readProc,
	}
	r.ops = localOps{r}
	return r
}

// capMap keeps a map bounded: expired entries first, then arbitrary ones.
func capMap[V any](m map[int]V, max int, expired func(V) bool) {
	if len(m) < max {
		return
	}
	for k, v := range m {
		if expired(v) {
			delete(m, k)
		}
	}
	for k := range m {
		if len(m) < max*3/4 {
			return
		}
		delete(m, k)
	}
}

// roomForNode keeps the table bounded. A busy server fills it within minutes, so what still runs has to stay: the last
// write of a long copy is looked at when the copy is over. Of the others the oldest go. (r.mu held)
func (r *ProcResolver) roomForNode() {
	if len(r.nodes) < nodeCap {
		return
	}
	pids := make([]int, 0, len(r.nodes))
	for pid := range r.nodes {
		pids = append(pids, pid)
	}
	sort.Slice(pids, func(i, j int) bool { return r.nodes[pids[i]].seen.Before(r.nodes[pids[j]].seen) })
	for _, evenRunning := range []bool{false, true} {
		for _, pid := range pids {
			if len(r.nodes) < nodeCap*3/4 {
				return
			}
			if !evenRunning {
				if _, err := os.Stat(filepath.Join(r.root, strconv.Itoa(pid))); err == nil {
					continue
				}
			}
			delete(r.nodes, pid)
		}
	}
}

func (r *ProcResolver) NoteExec(pid int, exe string) {
	now := r.now()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.roomForNode()
	n := r.nodes[pid] // keeps the ppid learned at fork time
	n.exe, n.args, n.next, n.seen = exe, n.next, "", now
	r.nodes[pid] = n
	delete(r.cache, pid) // a cached "gone" answer for this pid is now stale
	delete(r.ancs, pid)
	delete(r.chains, ancKey{pid, true})
	delete(r.chains, ancKey{pid, false})
}

func (r *ProcResolver) NoteArgs(pid int, args string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := r.nodes[pid]
	if _, ok := r.nodes[pid]; !ok {
		r.roomForNode()
	}
	n.next, n.seen = args, r.now()
	r.nodes[pid] = n // NoteExec, which follows, keeps the size of the map
}

// cmd is the best that is known about what a process ran that is gone.
func (n node) cmd() string {
	if n.args != "" {
		return cmdString([]byte(n.args))
	}
	return n.exe
}

func (r *ProcResolver) NoteFork(parent, child int, childComm string) {
	now := r.now()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.roomForNode()
	if n, ok := r.nodes[parent]; ok { // still at work: a script can run for hours before the command that matters
		n.seen = now
		r.nodes[parent] = n
	}
	r.nodes[child] = node{ppid: parent, comm: childComm, cont: r.nodes[parent].cont, seen: now, born: now}
	delete(r.cache, child) // pid reuse: drop what we knew about the previous owner
	delete(r.ancs, child)
	delete(r.chains, ancKey{child, true})
	delete(r.chains, ancKey{child, false})
	delete(r.ssh, child)
}

// Forget drops what is known about processes, after a time without events: numbers may have been given to others.
func (r *ProcResolver) Forget() {
	r.mu.Lock()
	defer r.mu.Unlock()
	clear(r.cache)
	clear(r.nodes)
	clear(r.chains)
	r.chainOrder = nil
	clear(r.ancs)
	clear(r.ssh)
}

// Parent returns who forked pid (for a thread: the thread that created it) if the fork was seen recently, else 0.
func (r *ProcResolver) Parent(pid int) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.nodes[pid].ppid
}

// noteAlive remembers what was read about a process while it ran, for when it is over and for its descendants.
func (r *ProcResolver) noteAlive(pid, ppid int, comm, args, cont string) {
	r.mu.Lock()
	n, ok := r.nodes[pid]
	if !ok { // older than the daemon
		r.roomForNode()
	}
	if n.exe == "" { // not seen to start: what was read last counts
		n.ppid, n.args = ppid, args
	}
	n.comm = comm // a thread or kernel worker names itself after it was started
	n.seen = r.now()
	if cont != "" {
		n.cont = cont
	}
	r.nodes[pid] = n
	r.mu.Unlock()
}

// otherName: the kernel says comm with an event, and p, looked up before, is a process that is gone. comm is the program
// it ran since, or p has only the name of the process that forked it.
func (p Proc) otherName(n node, comm string) bool {
	return filepath.Base(n.exe) == comm || n.exe == "" && n.args == "" && p.Cmd == "" && !p.Kernel
}

func (r *ProcResolver) Lookup(tid int, comm string) Proc {
	now := r.now()
	r.mu.Lock()
	if e, ok := r.cache[tid]; ok && now.Before(e.exp) && (e.p.Comm != "" || comm == "") { // now it has a name
		if comm != "" && comm != unknownComm && comm != e.p.Comm && e.p.otherName(r.nodes[tid], comm) {
			r.mu.Unlock()
			return r.readGone(tid, comm)
		}
		if !e.named && comm != "" && comm != unknownComm && comm != e.p.Comm && !e.p.Kernel { // it ran another program by the time it was looked up
			e.p.Comm, e.p.Cmd = comm, ""
		}
		r.mu.Unlock()
		return e.p
	}
	r.mu.Unlock()

	p := r.read(tid, comm)

	r.mu.Lock()
	capMap(r.cache, mapCap, func(e procEnt) bool { return now.After(e.exp) })
	r.cache[tid] = procEnt{p, now.Add(procTTL), comm != "" && comm != unknownComm}
	r.mu.Unlock()
	return p
}

// readProc reads the beginning of a file in /proc.
func readProc(name string) ([]byte, error) { return readMax(name, maxProcRead) }

func readMax(name string, max int64) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, max))
}

func trunc(s string, n int) string {
	if len(s) > n {
		s = strings.ToValidUTF8(s[:n], "")
	}
	return s
}

// How Plex uses its converter shows only far behind in the command: for a player, or to look for intros.
var plexUse = regexp.MustCompile(`-f (ssegment|dash)\b|-segment_list\b|-manifest_name\b|/Transcode/Detection/`)

// shortCmd is the command line as it is recorded.
func shortCmd(cmd string) string {
	s := trunc(cmd, 200)
	if len(cmd) > len(s) && strings.Contains(s, "Plex Transcoder") {
		if m := plexUse.FindString(cmd); m != "" && !plexUse.MatchString(s) {
			s += " … " + m
		}
	}
	return s
}

// The same few programs are looked up over and over, and masking is the expensive part.
var (
	cmdMu    sync.Mutex
	cmdCache = map[string]string{}
	maskSec  int64
	maskTime time.Duration // spent in this second
)

// cmdString turns /proc/<pid>/cmdline into text, with passwords masked. Every recorded command line comes from here.
func cmdString(raw []byte) string {
	cmdMu.Lock()
	s, ok := cmdCache[string(raw)]
	if sec := time.Now().Unix(); sec != maskSec {
		maskSec, maskTime = sec, 0
	}
	busy := maskTime > maxMaskTime
	cmdMu.Unlock()
	if ok {
		return s
	}
	key := string(raw)
	if len(raw) > 1000 { // longer than what is kept: a secret cut in half may not be recognized
		raw = raw[:1000:1000]
		for _, q := range []byte(`"'`) { // the end of a quoted value was cut off
			if bytes.Count(raw, []byte{q})%2 == 1 {
				raw = append(raw, q)
				break
			}
		}
	}
	if busy && needsMask(string(raw)) { // a flood of programs, each with another command line: only what is harmless
		words := strings.FieldsFunc(string(raw), func(c rune) bool { return c == 0 || c == ' ' })
		n := min(1, len(words))
		for n < len(words) && !needsMask(strings.Join(words[:n+1], " ")) {
			n++
		}
		return trunc(strings.ToValidUTF8(strings.Join(words[:n], " "), "")+" …", 400)
	}
	t0 := time.Now()
	s = trunc(strings.ToValidUTF8(strings.TrimSpace(maskArgs(strings.TrimRight(string(raw), "\x00"))), ""), 600)
	cmdMu.Lock()
	maskTime += time.Since(t0)
	if len(cmdCache) >= 256 {
		clear(cmdCache)
	}
	cmdCache[key] = s
	cmdMu.Unlock()
	return s
}

// readStat parses /proc/<tid>/stat (comm, ppid, task flags). comm may contain spaces and ')', so parse from the last ')'.
func (r *ProcResolver) readStat(dir string) (comm string, ppid int, flags uint64, ok bool) {
	b, err := r.readFile(filepath.Join(dir, "stat"))
	if err != nil {
		return "", 0, 0, false
	}
	s := string(b)
	i, j := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
	if i < 0 || j < i {
		return "", 0, 0, false
	}
	f := strings.Fields(s[j+1:]) // state ppid pgrp session tty tpgid flags
	if len(f) < 7 {
		return "", 0, 0, false
	}
	ppid, _ = strconv.Atoi(f[1])
	flags, err = strconv.ParseUint(f[6], 10, 64)
	return s[i+1 : j], ppid, flags, err == nil
}

func (r *ProcResolver) read(tid int, comm string) Proc {
	dir := filepath.Join(r.root, strconv.Itoa(tid))
	unknown := comm == unknownComm || comm == ""
	raw, err := r.readFile(filepath.Join(dir, "cmdline"))
	if err != nil { // already gone: the usual case for short-lived children of a script (we look up to 2 s late)
		return r.readGone(tid, comm)
	}
	cmd := cmdString(raw)
	scomm, ppid, fl, ok := r.readStat(dir)
	if unknown {
		if ok {
			comm = scomm
		} else if b, err := r.readFile(filepath.Join(dir, "comm")); err == nil {
			comm = strings.TrimSpace(string(b))
		} else { // it ended between the two reads
			return r.readGone(tid, "")
		}
	}
	p := Proc{PID: tid, Comm: comm, Cmd: shortCmd(cmd), Kernel: cmd == ""}
	if ok { // empty cmdline alone also matches zombies and exiting tasks
		p.Kernel = fl&pfKthread != 0
	}
	if !p.Kernel {
		if cg, err := r.readFile(filepath.Join(dir, "cgroup")); err == nil {
			p.Container = vmName(r.container(string(cg)), raw)
		}
		if ok {
			p.Parents, _, p.Remote = r.ancestry(ppid, p.Cmd, false)
			if (p.Comm == "smbd" || strings.HasPrefix(p.Comm, "smbd[")) && p.Container == "" { // one process per client
				p.Remote = r.peer(tid, 0)
			}
		}
	}
	if ok {
		r.noteAlive(tid, ppid, p.Comm, string(raw), p.Container)
	}
	if p.Comm == "nfsd" { // a kernel thread, but it works for a client on the network: as much a cause as smbd
		p.Kernel = false
	}
	return p
}

// parentOf returns the number of n's parent, 0 when that number belongs to a younger process by now. (r.mu held)
func (r *ProcResolver) parentOf(n node) int {
	if !n.born.IsZero() && r.nodes[n.ppid].born.After(n.born) {
		return 0
	}
	return n.ppid
}

// readGone is read for a process that is over: all there is comes from the fork/exec table.
func (r *ProcResolver) readGone(tid int, comm string) Proc {
	r.mu.Lock()
	n, ok := r.nodes[tid]
	parent := r.parentOf(n)
	r.mu.Unlock()
	p := Proc{PID: tid, Comm: comm}
	if !ok {
		return p
	}
	p.Cmd, p.Container = shortCmd(n.cmd()), n.cont
	if comm == unknownComm || comm == "" {
		p.Comm = n.comm // stale (the parent's name until exec), so exe wins below
		if n.exe != "" {
			p.Comm = filepath.Base(n.exe)
		}
	}
	p.Kernel = n.ppid == 2 && p.Comm != "nfsd" // 2 = kthreadd, which starts the kernel's own; see read about nfsd
	// The dead process's cgroup is unreadable; its nearest living ancestor is in the same container.
	var c string
	p.Parents, c, p.Remote = r.ancestry(parent, p.Cmd, p.Container == "")
	if p.Container == "" {
		p.Container = c
	}
	return p
}

func isShim(name string) bool {
	return strings.HasPrefix(name, "containerd-shim") || name == "conmon" || name == "runc"
}

// runtimeNoise: runc's re-exec of itself and its init stage say nothing about who started the work.
func runtimeNoise(label string) bool {
	first, _, _ := strings.Cut(label, " ")
	return strings.HasPrefix(label, "/proc/self/fd/") || strings.HasPrefix(first, "runc:") || filepath.Base(first) == "runc"
}

// shimID finds the container id in a containerd shim's argv. UNVERIFIED on a real box: containerd-shim-runc-v2
// is started as "-namespace moby -id <64 hex> -address ...", so any element after "-id" (or "-id=<id>") that
// looks like a 64-hex id is taken.
func shimID(raw []byte) string {
	args := strings.Split(string(raw), "\x00")
	for i, a := range args {
		id := ""
		switch {
		case (a == "-id" || a == "--id") && i+1 < len(args):
			id = args[i+1]
		case strings.HasPrefix(a, "-id="):
			id = a[4:]
		case strings.HasPrefix(a, "--id="):
			id = a[5:]
		}
		if len(id) == 64 && isHex(id) {
			return id
		}
	}
	return ""
}

// ancestry walks up from pid (the task's parent), nearest first. A live ancestor is read from /proc;
// a dead one comes from the fork/exec table. It stops before pid 1, at kernel threads and at a
// container runtime shim (which would only say "docker"). wantContainer also returns the container of the
// first live ancestor.
func (r *ProcResolver) ancestry(pid int, self string, wantContainer bool) (parents []string, container, remote string) {
	now := r.now()
	k := ancKey{pid, wantContainer}
	r.mu.Lock()
	e, ok := r.chains[k]
	r.mu.Unlock()
	if !ok || !now.Before(e.exp) {
		var usedTable bool
		e.parents, e.container, e.remote, usedTable = r.walk(pid, wantContainer)
		// A dead ancestor's table entry can still gain information (an exec), so answers that rest on it are
		// short-lived; a chain read entirely from /proc stays valid longer.
		ttl := chainTTL
		if usedTable {
			ttl = chainMissTTL
		}
		e.exp = now.Add(ttl)
		r.mu.Lock()
		r.putChain(k, e, now)
		r.mu.Unlock()
	}
	parents = e.parents                                           // shared, read-only
	if len(parents) > 0 && parents[0] == trunc(self, ParentLen) { // a shell that forks itself
		parents = parents[1:]
	}
	if len(parents) > maxParents {
		parents = parents[:maxParents]
	}
	return parents, e.container, e.remote
}

// putChain stores a chain, bounded to chainCap: expired entries go first, then the oldest (r.mu held).
func (r *ProcResolver) putChain(k ancKey, e ancEnt, now time.Time) {
	if _, exists := r.chains[k]; !exists {
		if len(r.chains) >= chainCap {
			for kk, v := range r.chains {
				if !now.Before(v.exp) {
					delete(r.chains, kk)
				}
			}
			for len(r.chains) >= chainCap*3/4 && len(r.chainOrder) > 0 {
				delete(r.chains, r.chainOrder[0])
				r.chainOrder = r.chainOrder[1:]
			}
		}
		r.chainOrder = append(r.chainOrder, k)
		if len(r.chainOrder) > chainCap*2 { // stale keys of entries deleted above
			live := r.chainOrder[:0]
			for _, kk := range r.chainOrder {
				if _, ok := r.chains[kk]; ok {
					live = append(live, kk)
				}
			}
			r.chainOrder = live
		}
	}
	r.chains[k] = e
}

// live returns what /proc says about an ancestor, or said while it was there; ok is false when it was never seen.
func (r *ProcResolver) live(pid int) (a ancProc, ok bool) {
	now := r.now()
	r.mu.Lock()
	a, ok = r.ancs[pid]
	r.mu.Unlock()
	if ok && now.Before(a.exp) {
		return a, true
	}
	dir := filepath.Join(r.root, strconv.Itoa(pid))
	raw, err := r.readFile(filepath.Join(dir, "cmdline"))
	if err != nil { // gone, but seen while it ran: a new process with this pid would have replaced the entry
		return a, ok && now.Before(a.exp.Add(ancKeep))
	}
	comm, ppid, fl, ok := r.readStat(dir)
	if !ok || fl&pfKthread != 0 {
		return ancProc{stop: true}, true
	}
	a = ancProc{label: cmdString(raw), comm: comm, ppid: ppid, exp: now.Add(chainTTL)}
	if a.label == "" {
		a.label = comm
	}
	if isShim(comm) {
		a.shim = shimID(raw)
	}
	r.mu.Lock()
	capMap(r.ancs, chainCap, func(e ancProc) bool { return !now.Before(e.exp) })
	r.ancs[pid] = a
	r.mu.Unlock()
	cont := ""
	if cg, err := r.readFile(filepath.Join(dir, "cgroup")); err == nil {
		cont = vmName(r.container(string(cg)), raw)
	}
	r.noteAlive(pid, ppid, comm, string(raw), cont) // a shell older than the daemon can write something itself, and end
	return a, true
}

// walk is the ancestor walk behind the chain cache. usedTable reports that the answer rests on the fork/exec table.
func (r *ProcResolver) walk(pid int, wantContainer bool) (parents []string, container, remote string, usedTable bool) {
	prev := ""
	for i := 0; i < 32 && pid > 1 && len(parents) <= maxParents; i++ { // one extra: ancestry may drop the first
		var label string
		var next int
		if a, ok := r.live(pid); ok {
			if a.stop {
				break
			}
			if isShim(a.comm) {
				if wantContainer && a.shim != "" {
					container = r.dockerName(a.shim)
				}
				break
			}
			label, next = a.label, a.ppid
			if remote == "" { // an ssh session among the ancestors: where did it come from?
				if user, ok := sshSessionUser(label); ok {
					remote = r.sshRemote(pid, next, user)
				}
			}
			if wantContainer { // only the first live ancestor counts
				wantContainer = false
				if cg, err := r.readFile(filepath.Join(r.root, strconv.Itoa(pid), "cgroup")); err == nil {
					container = r.container(string(cg))
				} else {
					r.mu.Lock()
					container = r.nodes[pid].cont
					r.mu.Unlock()
				}
			}
		} else {
			usedTable = true
			r.mu.Lock()
			n, ok := r.nodes[pid]
			parent := r.parentOf(n)
			r.mu.Unlock()
			if !ok {
				break
			}
			name := n.comm
			label = n.cmd()
			if n.exe != "" {
				name = filepath.Base(n.exe)
				if len(name) > 15 {
					name = name[:15] // comm is 15 chars
				}
			}
			// No exec seen: a plain fork (or a thread), the same program as its parent, which comes next.
			if isShim(name) {
				break
			}
			if wantContainer && n.cont != "" {
				wantContainer, container = false, n.cont
			}
			next = parent
		}
		if label = trunc(label, ParentLen); label != "" && label != prev && !runtimeNoise(label) {
			parents = append(parents, label)
			prev = label
		}
		pid = next
	}
	return parents, container, remote, usedTable
}

func (r *ProcResolver) container(cgroup string) string {
	if id := dockerCID(cgroup); id != "" {
		return r.dockerName(id)
	}
	// The guests of libvirt. Unraid 7.4 has the second form; the first is that of systems with systemd.
	name, ok := between(cgroup, `machine-qemu\x2d`, `.scope`)
	if ok {
		_, name, ok = strings.Cut(name, `\x2d`) // drop the numeric id
	} else if name, ok = between(cgroup, "/machine/qemu-", ".libvirt-qemu"); ok {
		_, name, ok = strings.Cut(name, "-")
	}
	if !ok || name == "" || strings.Contains(name, "/") {
		return ""
	}
	return "vm:" + unescapeX(name)
}

// vmName puts the full name of a guest in place of the one from its cgroup, where libvirt leaves out spaces and more:
// "-name guest=Windows 11,debug-threads=on" on the command line of qemu.
func vmName(cont string, cmdline []byte) string {
	if !strings.HasPrefix(cont, "vm:") {
		return cont
	}
	name, ok := between(string(cmdline), "-name\x00guest=", "\x00")
	if !ok {
		return cont
	}
	name = strings.ReplaceAll(name, ",,", "\x01") // how qemu writes a comma in a value
	name, _, _ = strings.Cut(name, ",")
	return "vm:" + strings.ReplaceAll(name, "\x01", ",")
}

// dockerCID finds "docker/<64 hex>" or "docker-<64 hex>" in a cgroup path.
func dockerCID(cgroup string) string {
	for i := 0; i+7+64 <= len(cgroup); i++ {
		if cgroup[i:i+6] == "docker" && (cgroup[i+6] == '/' || cgroup[i+6] == '-') {
			id := cgroup[i+7 : i+7+64]
			if isHex(id) {
				return id
			}
		}
	}
	return ""
}

func isHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// between returns the text between the first prefix and the next suffix after it.
func between(s, prefix, suffix string) (string, bool) {
	_, rest, ok := strings.Cut(s, prefix)
	if !ok {
		return "", false
	}
	mid, _, ok := strings.Cut(rest, suffix)
	return mid, ok
}

// unescapeX decodes systemd's \xNN escapes.
func unescapeX(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s)+0 && s[i+1] == 'x' {
			if n, err := strconv.ParseUint(s[i+2:i+4], 16, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func (r *ProcResolver) dockerName(id string) string {
	r.mu.Lock()
	n, ok := r.names[id]
	retry := !ok && r.now().Sub(r.lastFetch) >= dockerRetry
	if retry {
		r.lastFetch = r.now()
	}
	r.mu.Unlock()
	if retry {
		if m := r.ops.DockerNames(); m != nil {
			r.mu.Lock()
			if len(r.names) >= mapCap {
				clear(r.names)
			}
			for k, v := range m { // those that are gone keep their name: what they did is still being worked out
				r.names[k] = v
			}
			n, ok = r.names[id]
			r.mu.Unlock()
		}
	}
	if !ok {
		return id[:12] // never "" : that would read as "host"
	}
	return n
}

// fetchNames asks for all containers: a new one counts as "created", not as running, when its first process shows up.
func (r *ProcResolver) fetchNames() map[string]string {
	list := r.containers()
	if list == nil {
		return nil
	}
	m := make(map[string]string, len(list))
	for _, c := range list {
		if len(c.Names) > 0 {
			m[c.ID] = containerName(strings.TrimPrefix(c.Names[0], "/"), c.Image, c.Labels)
		}
	}
	return m
}

type container struct {
	ID, Image string
	Names     []string
	Labels    map[string]string
	Mounts    []struct{ Source, Destination string }
}

// Containers lists them for appconf.
func (r *ProcResolver) Containers() (out []appconf.Container, err error) {
	list := r.containers()
	if list == nil {
		return nil, errors.New("no answer from docker")
	}
	for _, c := range list {
		if len(c.Names) == 0 {
			continue
		}
		x := appconf.Container{Name: containerName(strings.TrimPrefix(c.Names[0], "/"), c.Image, c.Labels), Image: c.Image}
		x.Zone = func() *time.Location { return r.zone(c) }
		for _, m := range c.Mounts {
			x.Mounts = append(x.Mounts, [2]string{m.Source, m.Destination})
		}
		out = append(out, x)
	}
	return out, nil
}

// zone is the time zone of a container, nil when it is not known. Of what docker says, only TZ is looked at.
func (r *ProcResolver) zone(c container) *time.Location {
	var x struct{ Config struct{ Env []string } }
	if json.Unmarshal(r.docker("/containers/"+c.ID+"/json"), &x) != nil {
		return nil
	}
	for _, e := range x.Config.Env {
		if tz, ok := strings.CutPrefix(e, "TZ="); ok && tz != "" {
			l, err := time.LoadLocation(tz)
			if err != nil {
				return nil
			}
			return l
		}
	}
	for _, m := range c.Mounts {
		if m.Destination == "/etc/localtime" || m.Destination == "/etc/timezone" {
			return time.Local
		}
	}
	return time.UTC
}

func (r *ProcResolver) containers() (list []container) {
	if json.Unmarshal(r.docker("/containers/json?all=1"), &list) != nil {
		return nil
	}
	return list
}

func (r *ProcResolver) docker(path string) []byte {
	c, err := net.DialTimeout("unix", r.sock, 2*time.Second)
	if err != nil {
		return nil
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * time.Second))
	io.WriteString(c, "GET "+path+" HTTP/1.0\r\n\r\n")
	raw, _ := io.ReadAll(c)
	_, body, _ := strings.Cut(string(raw), "\r\n\r\n")
	return []byte(body)
}

// Unnamed begins the name of a container that docker had to name itself. It is called by its image: the random name is
// another one for every "docker run", and says nothing.
const Unnamed = "image:"

// moby/moby, pkg/namesgenerator: most of the names that docker makes up, an adjective and a surname.
var madeUp = regexp.MustCompile(`^(?:admiring|adoring|affectionate|agitated|amazing|angry|awesome|beautiful|blissful|bold|boring|brave|busy|` +
	`charming|clever|compassionate|competent|condescending|confident|cool|cranky|crazy|dazzling|determined|distracted|dreamy|eager|ecstatic|` +
	`elastic|elated|elegant|eloquent|epic|exciting|fervent|festive|flamboyant|focused|friendly|frosty|funny|gallant|gifted|goofy|gracious|` +
	`great|happy|hardcore|heuristic|hopeful|hungry|infallible|inspiring|intelligent|interesting|jolly|jovial|keen|kind|laughing|loving|lucid|` +
	`magical|modest|musing|mystifying|naughty|nervous|nice|nifty|nostalgic|objective|optimistic|peaceful|pedantic|pensive|practical|priceless|` +
	`quirky|quizzical|recursing|relaxed|reverent|romantic|sad|serene|sharp|silly|sleepy|stoic|strange|stupefied|suspicious|sweet|tender|thirsty|` +
	`trusting|unruffled|upbeat|vibrant|vigilant|vigorous|wizardly|wonderful|xenodochial|youthful|zealous|zen)_(?:` +
	`agnesi|albattani|allen|almeida|antonelli|archimedes|ardinghelli|aryabhata|austin|babbage|banach|banzai|` +
	`bardeen|bartik|bassi|beaver|bell|benz|bhabha|bhaskara|black|blackburn|blackwell|bohr|booth|borg|bose|bouman|` +
	`boyd|brahmagupta|brattain|brown|buck|burnell|cannon|carson|cartwright|carver|cerf|chandrasekhar|chaplygin|` +
	`chatelet|chatterjee|chaum|chebyshev|clarke|cohen|colden|cori|cray|curie|curran|darwin|davinci|dewdney|dhawan|` +
	`diffie|dijkstra|dirac|driscoll|dubinsky|easley|edison|einstein|elbakyan|elgamal|elion|ellis|engelbart|euclid|` +
	`euler|faraday|feistel|fermat|fermi|feynman|franklin|gagarin|galileo|galois|ganguly|gates|gauss|germain|` +
	`goldberg|goldstine|goldwasser|golick|goodall|gould|greider|grothendieck|haibt|hamilton|haslett|hawking|` +
	`hellman|hermann|herschel|hertz|heyrovsky|hodgkin|hofstadter|hoover|hopper|hugle|hypatia|ishizaka|` +
	`jackson|jang|jemison|jennings|jepsen|johnson|joliot|jones|kalam|kapitsa|kare|keldysh|keller|kepler|khayyam|` +
	`khorana|kilby|kirch|knuth|kowalevski|lalande|lamarr|lamport|leakey|leavitt|lederberg|lehmann|lewin|` +
	`lichterman|liskov|lovelace|lumiere|mahavira|margulis|matsumoto|maxwell|mayer|mccarthy|mcclintock|mclaren|` +
	`mclean|mcnulty|meitner|mendel|mendeleev|meninsky|merkle|mestorf|mirzakhani|montalcini|moore|morse|moser|` +
	`murdock|napier|nash|neumann|newton|nightingale|nobel|noether|northcutt|noyce|panini|pare|pascal|pasteur|` +
	`payne|perlman|pike|poincare|poitras|proskuriakova|ptolemy|raman|ramanujan|rhodes|ride|ritchie|robinson|` +
	`roentgen|rosalind|rubin|saha|sammet|sanderson|satoshi|shamir|shannon|shaw|shirley|shockley|shtern|sinoussi|` +
	`snyder|solomon|spence|stonebraker|sutherland|swanson|swartz|swirles|taussig|tesla|tharp|thompson|torvalds|tu|` +
	`turing|varahamihira|vaughan|villani|visvesvaraya|volhard|wescoff|wilbur|wiles|williams|williamson|wilson|` +
	`wing|wozniak|wright|wu|yalow|yonath|zhukovsky)[0-9]?$`)

func containerName(name, image string, labels map[string]string) string {
	if !madeUp.MatchString(name) || labels["net.unraid.docker.managed"] != "" || labels["com.docker.compose.project"] != "" {
		return name
	}
	image, _, _ = strings.Cut(image, "@")
	if i := strings.LastIndexByte(image, ':'); i > strings.LastIndexByte(image, '/') { // the tag; a port has a / after it
		image = image[:i]
	}
	if image == "" || image == "sha256" || isHex(image) { // it has no name either
		return name
	}
	return Unnamed + image
}

// SetMounts tells where the file systems are mounted whose files do not report the block device they live on:
// every btrfs subvolume has a device number of its own. Call it before use.
func (r *ProcResolver) SetMounts(m map[uint32]string) { r.mounts = m }

// mountTab is where the file systems are mounted, as one process sees them.
type mountTab struct {
	byID map[string]uint32 // mount id, as in fdinfo -> device
	dirs map[string]uint32
}

// mountsOf reads the mount table of a process. With it, what fdinfo says about an open file is enough to tell which disk
// it is on. A stat would ask the file system: a FUSE or network file system that does not answer would hang us, and the
// user share could wake another disk to answer.
func (r *ProcResolver) mountsOf(tid int) mountTab {
	own, t := r.readMounts("self"), r.readMounts(strconv.Itoa(tid))
	if _, ok := t.dirs["/"]; !ok { // a program in a chroot does not see what is mounted outside of it
		t.dirs = own.dirs
	}
	for id, dev := range own.byID { // the ids are the same everywhere
		t.byID[id] = dev
	}
	return t
}

func (r *ProcResolver) readMounts(pid string) mountTab {
	t := mountTab{map[string]uint32{}, map[string]uint32{}}
	b, _ := readMax(filepath.Join(r.root, pid, "mountinfo"), 1<<20)
	oct := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l) // id parent major:minor root mountpoint
		if len(f) < 5 {
			continue
		}
		ma, mi, _ := strings.Cut(f[2], ":")
		major, e1 := strconv.ParseUint(ma, 10, 12)
		minor, e2 := strconv.ParseUint(mi, 10, 20)
		if e1 == nil && e2 == nil {
			dev := uint32(major<<20 | minor)
			t.byID[f[0]], t.dirs[oct.Replace(f[4])] = dev, dev
		}
	}
	return t
}

// ofPath returns the device of the closest mount point above p, 0 if unknown.
func (t mountTab) ofPath(p string) uint32 {
	for {
		if d, ok := t.dirs[p]; ok {
			return d
		}
		i := strings.LastIndexByte(p, '/')
		if i < 0 || p == "/" {
			return 0
		}
		p = p[:max(i, 1)]
	}
}

// onDev reports whether a file with device number d, open under the name target, lives on block device dev.
// mount is where dev is mounted if its files do not report it (SetMounts), else "".
func onDev(d, dev uint32, target, mount string) bool {
	if mount != "" {
		return target == mount || strings.HasPrefix(target, mount+"/")
	}
	return d == dev
}

// PathOf finds the path of (dev, ino) among the open fds of a FUSE server process, best effort.
// Only /proc is read, never the file, so no disk I/O.
// /proc/<tid>/fd of a thread shows the shared fd table, so the tgid is not needed.
// Results, including misses, are cached; the number of scans per second is capped.
func (r *ProcResolver) PathOf(serverTID int, dev uint32, ino uint64) string {
	now := r.now()
	k := pathKey{dev, ino}
	p := r.openedPath(dev, ino)
	if p == "" {
		r.mu.Lock()
		if e, ok := r.paths[k]; ok && now.Before(e.exp) {
			r.mu.Unlock()
			return e.path
		}
		r.mu.Unlock()
	}
	if p == "" {
		r.mu.Lock()
		ok := r.scans.take(now, maxScansPerSec)
		r.mu.Unlock()
		if !ok {
			return ""
		}
		p = r.ops.OpenFile(serverTID, dev, ino, r.mounts[dev])
	}

	r.mu.Lock()
	if len(r.paths) >= mapCap {
		clear(r.paths)
	}
	r.paths[k] = pathEnt{p, now.Add(pathTTL)}
	r.mu.Unlock()
	return p
}

// budget caps fd scans per second (r.mu held).
type budget struct {
	sec int64
	n   int
}

func (b *budget) take(now time.Time, max int) bool {
	if sec := now.Unix(); sec != b.sec {
		b.sec, b.n = sec, 0
	}
	b.n++
	return b.n <= max
}

// fdNames lists the first max entries of an fd directory; the kernel gives them in ascending order.
func fdNames(dir string, max int) []string {
	f, err := os.Open(dir)
	if err != nil {
		return nil
	}
	defer f.Close()
	names, _ := f.Readdirnames(max)
	return names
}

func (r *ProcResolver) scanFDs(tid int, dev uint32, ino uint64, mount string) string {
	base := filepath.Join(r.root, strconv.Itoa(tid))
	var mnts mountTab
	want := strconv.FormatUint(ino, 10)
	for _, n := range fdNames(filepath.Join(base, "fd"), maxFDs) {
		target, err := readLink(filepath.Join(base, "fd", n))
		if err != nil || !strings.HasPrefix(target, "/") { // a socket, a pipe
			continue
		}
		fi := readFdinfo(filepath.Join(base, "fdinfo", n))
		if fi.ino != want {
			continue
		}
		if mnts.byID == nil {
			mnts = r.mountsOf(tid)
		}
		if mount != "" && mnts.dirs[mount] != 0 && mnts.byID[fi.mnt] != mnts.dirs[mount] {
			continue
		}
		if onDev(mnts.byID[fi.mnt], dev, target, mount) {
			if again, err := readLink(filepath.Join(base, "fd", n)); err != nil || again != target {
				continue
			}
			return target
		}
	}
	return ""
}

var readLink = os.Readlink // tests replace it: symlinks need privileges on Windows

func inUserShare(p string) bool { return p == "/mnt/user" || strings.HasPrefix(p, "/mnt/user/") }

const oDirectory = 0o200000 // x86_64

// fdinfo is what the kernel says about an open file by itself, without asking its file system.
type fdinfo struct {
	dir      bool // opened with O_DIRECTORY
	mnt, ino string
}

func readFdinfo(name string) (fi fdinfo) {
	b, err := readProc(name)
	if err != nil {
		return
	}
	for _, l := range strings.Split(string(b), "\n") {
		k, v, _ := strings.Cut(l, ":")
		v = strings.TrimSpace(v)
		switch k {
		case "flags":
			n, err := strconv.ParseUint(v, 8, 64)
			fi.dir = err == nil && n&oDirectory != 0
		case "mnt_id":
			fi.mnt = v
		case "ino":
			fi.ino = v
		}
	}
	return
}

// DirOf names the directory a task is reading right now: the highest-numbered directory fd (the most
// recently opened), else the cwd. dev != 0: the directory must live on that device (a direct scan of a disk);
// dev == 0: it must be under /mnt/user (a client of the user share, whose server thread touches the disk).
// No file is ever stat'ed (see mountsOf). Cached for a few seconds.
func (r *ProcResolver) DirOf(tid int, dev uint32) string {
	now := r.now()
	k := dirKey{tid, dev}
	r.mu.Lock()
	if e, ok := r.dirs[k]; ok && now.Before(e.exp) {
		r.mu.Unlock()
		return e.path
	}
	if !r.scans.take(now, maxScansPerSec) {
		r.mu.Unlock()
		return ""
	}
	r.mu.Unlock()

	p := r.ops.ReadDir(tid, dev, r.mounts[dev])

	r.mu.Lock()
	if len(r.dirs) >= mapCap {
		clear(r.dirs)
	}
	r.dirs[k] = pathEnt{p, now.Add(5 * time.Second)}
	r.mu.Unlock()
	return p
}

func (r *ProcResolver) scanDirs(tid int, dev uint32, mount string) string {
	base := filepath.Join(r.root, strconv.Itoa(tid))
	var mnts mountTab
	if dev != 0 {
		mnts = r.mountsOf(tid)
	}
	ok := func(target string, on uint32) bool {
		return inUserShare(target) == (dev == 0) && (dev == 0 || onDev(on, dev, target, mount))
	}
	var fds []int
	for _, e := range fdNames(filepath.Join(base, "fd"), maxDirFDs) {
		if n, err := strconv.Atoi(e); err == nil {
			fds = append(fds, n)
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(fds)))
	if len(fds) > maxFDs {
		fds = fds[:maxFDs]
	}
	for _, n := range fds {
		s := strconv.Itoa(n)
		target, err := readLink(filepath.Join(base, "fd", s))
		if err != nil || !strings.HasPrefix(target, "/") {
			continue
		}
		if fi := readFdinfo(filepath.Join(base, "fdinfo", s)); fi.dir && ok(target, mnts.byID[fi.mnt]) {
			return target
		}
	}
	if target, err := readLink(filepath.Join(base, "cwd")); err == nil && ok(target, mnts.ofPath(target)) {
		return target
	}
	return ""
}
