package attrib

import (
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	procTTL        = 60 * time.Second // pids are reused; short enough to not matter
	nodeTTL        = 10 * time.Minute
	nodeCap        = 20000
	maxParents     = 6
	parentLen      = 160
	pathTTL        = 60 * time.Second
	dockerRetry    = 10 * time.Second
	mapCap         = 4096
	maxScansPerSec = 5
	maxFDs         = 4096
	pfKthread      = 0x00200000 // PF_KTHREAD in /proc/<tid>/stat flags
)

type procEnt struct {
	p   Proc
	exp time.Time
}

// node is what fork and exec events taught us about a pid, so ancestry survives short-lived processes.
type node struct {
	ppid      int
	comm, exe string
	exp       time.Time
}
type pathKey struct {
	dev uint32
	ino uint64
}
type pathEnt struct {
	path string
	exp  time.Time
}

// ProcResolver implements Resolver from /proc and the docker socket. It never touches array disks.
type ProcResolver struct {
	root string
	sock string
	now  func() time.Time // tests replace it

	mu        sync.Mutex
	cache     map[int]procEnt
	nodes     map[int]node
	names     map[string]string // docker container id -> name
	lastFetch time.Time
	paths     map[pathKey]pathEnt
	scanSec   int64
	scans     int
}

func NewProcResolver(procRoot, dockerSock string) *ProcResolver {
	return &ProcResolver{
		root:  procRoot,
		now:   time.Now,
		sock:  dockerSock,
		cache: map[int]procEnt{},
		nodes: map[int]node{},
		names: map[string]string{},
		paths: map[pathKey]pathEnt{},
	}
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

func (r *ProcResolver) NoteExec(pid int, exe string) {
	now := r.now()
	r.mu.Lock()
	defer r.mu.Unlock()
	capMap(r.nodes, nodeCap, func(n node) bool { return now.After(n.exp) })
	n := r.nodes[pid] // keeps the ppid learned at fork time
	n.exe, n.exp = exe, now.Add(nodeTTL)
	r.nodes[pid] = n
	delete(r.cache, pid) // a cached "gone" answer for this pid is now stale
}

func (r *ProcResolver) NoteFork(parent, child int, childComm string) {
	now := r.now()
	r.mu.Lock()
	defer r.mu.Unlock()
	capMap(r.nodes, nodeCap, func(n node) bool { return now.After(n.exp) })
	r.nodes[child] = node{ppid: parent, comm: childComm, exp: now.Add(nodeTTL)}
	delete(r.cache, child) // pid reuse: drop what we knew about the previous owner
}

func (r *ProcResolver) Lookup(tid int, comm string) Proc {
	now := r.now()
	r.mu.Lock()
	if e, ok := r.cache[tid]; ok && now.Before(e.exp) {
		r.mu.Unlock()
		return e.p
	}
	r.mu.Unlock()

	p := r.read(tid, comm)

	r.mu.Lock()
	capMap(r.cache, mapCap, func(e procEnt) bool { return now.After(e.exp) })
	r.cache[tid] = procEnt{p, now.Add(procTTL)}
	r.mu.Unlock()
	return p
}

func trunc(s string, n int) string {
	if len(s) > n {
		s = strings.ToValidUTF8(s[:n], "")
	}
	return s
}

func cmdString(raw []byte) string {
	if len(raw) > 400 {
		raw = raw[:400]
	}
	return strings.ToValidUTF8(strings.TrimSpace(strings.ReplaceAll(string(raw), "\x00", " ")), "")
}

// readStat parses /proc/<tid>/stat. comm may contain spaces and ')', so parse from the last ')'.
func readStat(dir string) (ppid int, flags uint64, ok bool) {
	b, err := os.ReadFile(filepath.Join(dir, "stat"))
	if err != nil {
		return 0, 0, false
	}
	s := string(b)
	i := strings.LastIndexByte(s, ')')
	if i < 0 {
		return 0, 0, false
	}
	f := strings.Fields(s[i+1:]) // state ppid pgrp session tty tpgid flags
	if len(f) < 7 {
		return 0, 0, false
	}
	ppid, _ = strconv.Atoi(f[1])
	flags, err = strconv.ParseUint(f[6], 10, 64)
	return ppid, flags, err == nil
}

func (r *ProcResolver) read(tid int, comm string) Proc {
	dir := filepath.Join(r.root, strconv.Itoa(tid))
	unknown := comm == unknownComm || comm == ""
	raw, err := os.ReadFile(filepath.Join(dir, "cmdline"))
	if err != nil { // already gone: the usual case for short-lived children of a script (we look up to 2 s late)
		r.mu.Lock()
		n, ok := r.nodes[tid]
		if ok && !r.now().Before(n.exp) {
			ok = false
		}
		r.mu.Unlock()
		p := Proc{PID: tid, Comm: comm}
		if !ok {
			return p
		}
		p.Cmd = n.exe
		if unknown {
			p.Comm = n.comm // stale (the parent's name until exec), so exe wins below
			if n.exe != "" {
				p.Comm = filepath.Base(n.exe)
			}
		}
		// The dead process's cgroup is unreadable; its nearest living ancestor is in the same container.
		p.Parents, p.Container = r.ancestry(n.ppid, p.Cmd, true)
		return p
	}
	cmd := cmdString(raw)
	if unknown {
		if b, err := os.ReadFile(filepath.Join(dir, "comm")); err == nil {
			comm = strings.TrimSpace(string(b))
		}
	}
	p := Proc{PID: tid, Comm: comm, Cmd: trunc(cmd, 200), Kernel: cmd == ""}
	ppid, fl, ok := readStat(dir)
	if ok { // empty cmdline alone also matches zombies and exiting tasks
		p.Kernel = fl&pfKthread != 0
	}
	if !p.Kernel {
		if cg, err := os.ReadFile(filepath.Join(dir, "cgroup")); err == nil {
			p.Container = r.container(string(cg))
		}
		if ok {
			p.Parents, _ = r.ancestry(ppid, p.Cmd, false)
		}
	}
	return p
}

func isShim(name string) bool {
	return strings.HasPrefix(name, "containerd-shim") || name == "conmon" || name == "runc"
}

// ancestry walks up from pid (the task's parent), nearest first. A live ancestor is read from /proc;
// a dead one comes from the fork/exec table. It stops before pid 1, at kernel threads and at a
// container runtime shim (which would only say "docker"). wantContainer also returns the container of the
// first live ancestor.
func (r *ProcResolver) ancestry(pid int, self string, wantContainer bool) (parents []string, container string) {
	prev := trunc(self, parentLen)
	for i := 0; i < 32 && pid > 1 && len(parents) < maxParents; i++ {
		var label string
		var next int
		dir := filepath.Join(r.root, strconv.Itoa(pid))
		if raw, err := os.ReadFile(filepath.Join(dir, "cmdline")); err == nil {
			ppid, fl, ok := readStat(dir)
			if !ok || fl&pfKthread != 0 {
				break
			}
			comm := ""
			if b, err := os.ReadFile(filepath.Join(dir, "comm")); err == nil {
				comm = strings.TrimSpace(string(b))
			}
			if isShim(comm) {
				break
			}
			label, next = cmdString(raw), ppid
			if label == "" {
				label = comm
			}
			if wantContainer { // only the first live ancestor counts
				wantContainer = false
				if cg, err := os.ReadFile(filepath.Join(dir, "cgroup")); err == nil {
					container = r.container(string(cg))
				}
			}
		} else {
			r.mu.Lock()
			n, ok := r.nodes[pid]
			r.mu.Unlock()
			if !ok || !r.now().Before(n.exp) {
				break
			}
			name := n.comm
			if n.exe != "" {
				label, name = n.exe, filepath.Base(n.exe)
				if len(name) > 15 {
					name = name[:15] // comm is 15 chars
				}
			}
			// No exec seen: a plain fork (or a thread), the same program as its parent, which comes next.
			if isShim(name) {
				break
			}
			next = n.ppid
		}
		if label = trunc(label, parentLen); label != "" && label != prev {
			parents = append(parents, label)
			prev = label
		}
		pid = next
	}
	return parents, container
}

func (r *ProcResolver) container(cgroup string) string {
	if id := dockerCID(cgroup); id != "" {
		return r.dockerName(id)
	}
	// UNVERIFIED on a real Unraid box: libvirt guest cgroup spellings (systemd-escaped scope, cgroupfs path).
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
		if m := r.fetchNames(); m != nil {
			r.mu.Lock()
			r.names = m
			n, ok = r.names[id]
			r.mu.Unlock()
		}
	}
	if !ok {
		return id[:12] // never "" : that would read as "host"
	}
	return n
}

func (r *ProcResolver) fetchNames() map[string]string {
	c, err := net.DialTimeout("unix", r.sock, 2*time.Second)
	if err != nil {
		return nil
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * time.Second))
	io.WriteString(c, "GET /containers/json HTTP/1.0\r\n\r\n")
	raw, _ := io.ReadAll(c)
	_, body, _ := strings.Cut(string(raw), "\r\n\r\n")
	var list []struct {
		ID    string
		Names []string
	}
	if json.Unmarshal([]byte(body), &list) != nil {
		return nil
	}
	m := make(map[string]string, len(list))
	for _, c := range list {
		if len(c.Names) > 0 {
			m[c.ID] = strings.TrimPrefix(c.Names[0], "/")
		}
	}
	return m
}

// PathOf finds the path of (dev, ino) among the open fds of a FUSE server process, best effort.
// stat() through /proc/<tid>/fd/N reaches the open inode without a path walk, so no disk I/O.
// /proc/<tid>/fd of a thread shows the shared fd table, so the tgid is not needed.
// Results, including misses, are cached; the number of scans per second is capped.
func (r *ProcResolver) PathOf(serverTID int, dev uint32, ino uint64) string {
	now := r.now()
	k := pathKey{dev, ino}
	r.mu.Lock()
	if e, ok := r.paths[k]; ok && now.Before(e.exp) {
		r.mu.Unlock()
		return e.path
	}
	if sec := now.Unix(); sec != r.scanSec {
		r.scanSec, r.scans = sec, 0
	}
	if r.scans >= maxScansPerSec {
		r.mu.Unlock()
		return ""
	}
	r.scans++
	r.mu.Unlock()

	p := r.scanFDs(serverTID, dev, ino)

	r.mu.Lock()
	if len(r.paths) >= mapCap {
		clear(r.paths)
	}
	r.paths[k] = pathEnt{p, now.Add(pathTTL)}
	r.mu.Unlock()
	return p
}

func (r *ProcResolver) scanFDs(tid int, dev uint32, ino uint64) string {
	dir := filepath.Join(r.root, strconv.Itoa(tid), "fd")
	ents, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for i, e := range ents {
		if i >= maxFDs {
			break
		}
		p := filepath.Join(dir, e.Name())
		fi, err := os.Stat(p)
		if err != nil {
			continue
		}
		if d, n, ok := devInoOf(fi); ok && n == ino && d == dev {
			if t, err := os.Readlink(p); err == nil {
				return t
			}
		}
	}
	return ""
}

// kernelDev converts a userspace st_dev (glibc/new_encode_dev layout) to the kernel-internal
// major<<20|minor used by trace events.
func kernelDev(st uint64) uint32 {
	major := (st >> 8) & 0xfff
	minor := (st & 0xff) | ((st >> 12) & 0xfff00)
	return uint32(major<<20 | minor)
}
