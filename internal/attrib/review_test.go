package attrib

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"spinuptracer/internal/trace"
)

func TestReviewMissingEnd(t *testing.T) {
	f := newFake()
	f.comms[500], f.comms[501] = "reader", "later"
	c := warm(New(f), 10)
	// Thread 10 completes request 1 during a trace gap. Request 2 has no disk I/O.
	a := feed(c, send_(100, 500, 1, 15), blk(101, 10, "shfs", 4096), send_(112, 501, 2, 3), end_(113, 10, 2))
	for _, v := range a {
		if v.Proc.PID == 501 {
			t.Errorf("%s got %.0f block despite sending at 112", v.Proc.Comm, v.T)
		}
	}
}

func TestReviewMask(t *testing.T) {
	for _, cmd := range []string{"tool\x00--password\x00-sampleValue", "curl\x00-u\x00bob:abc'sampleValue", "curl\x00-H\x00X-API-Key: sampleValue"} {
		if got := cmdString([]byte(cmd)); strings.Contains(got, "sampleValue") {
			t.Errorf("still visible: %s", got)
		}
	}
}

func TestReviewLaterExec(t *testing.T) {
	r, m, _ := newMemResolver()
	// At drain time the same PID has already exec'd sleep. Feed in trace order.
	m.add(51, 1, "sleep\x0060\x00", "sleep", "0::/\n")
	c := New(r)
	got := feed(c, trace.Event{T: 1, Kind: trace.KindArgs, ExecPID: 51, Args: "bash\x00backup.sh\x00"},
		trace.Event{T: 1.01, Kind: trace.KindExec, TID: 51, Exe: "/bin/bash"},
		blk(1.02, 51, "bash", 4096),
		trace.Event{T: 1.03, Kind: trace.KindExec, TID: 51, Exe: "/bin/sleep"})
	if got[0].Proc.Comm != "bash" {
		t.Errorf("block comm bash before sleep exec: %+v", got[0].Proc)
	}
}

func TestReviewChain(t *testing.T) {
	r, _, _ := newMemResolver()
	r.NoteFork(1, 51, "init")
	r.NoteExec(51, "/opt/first.sh")
	r.NoteFork(51, 52, "first.sh")
	r.NoteExec(52, "/bin/find")
	if r.Lookup(52, "").Parents[0] != "/opt/first.sh" {
		t.Fatal("setup")
	}
	r.NoteExec(51, "/opt/next.sh")
	r.NoteFork(51, 53, "next.sh")
	r.NoteExec(53, "/bin/cat")
	if p := r.Lookup(53, ""); p.Parents[0] != "/opt/next.sh" {
		t.Errorf("after exec next.sh: %+v", p)
	}
}

func TestReviewReusedPeer(t *testing.T) {
	r, root := sshTree(t, map[int]int{300: 777}, tcpHeader+tcpLine(0, "090200C0:C350", "01", 777), tcpHeader)
	now := time.Now()
	r.now = func() time.Time { return now }
	if p := r.Lookup(320, ""); p.Remote != "ssh alice from 192.0.2.9" {
		t.Fatal(p)
	}
	now = now.Add(5 * time.Minute)
	r.NoteFork(299, 300, "sshd-session")
	fakeProc(t, root, 300, 299, "sshd-session: bob@pts/1\x00", "sshd-session", "0::/\n", 0)
	r.readlink = func(s string) (string, error) { return "socket:[888]", nil }
	writeFile(t, filepath.Join(root, "net", "tcp"), tcpHeader+tcpLine(0, "0A0200C0:C350", "01", 888))
	fakeProc(t, root, 321, 300, "ls\x00", "ls", "0::/\n", 0)
	if p := r.Lookup(321, ""); p.Remote != "ssh bob from 192.0.2.10" {
		t.Errorf("new socket .10: %s", p.Remote)
	}
}

func TestReviewStalledDir(t *testing.T) {
	r := &dirRes{fakeRes: newFake(), dirs: map[int]string{500: "/mnt/user/unrelated"}}
	c := warm(New(r), 10)
	c.SetAsleep(func(uint32) bool { return true })
	// Request 1 is on another connection. Send 2 was not captured, but its end is present.
	other := send_(100, 500, 1, 28)
	other.Conn = 99
	feed(c, other, blk(100.2, 10, "shfs", 4096))
	c.Flush(103)
	got := feed(c, end_(112, 10, 2))
	if got[0].Path != "" {
		t.Errorf("end on connection 47, only candidate on 99: %+v", got[0])
	}
}

func TestReviewReuseInode(t *testing.T) {
	r, _, _ := newMemResolver()
	const a, b = "/mnt/disk1/old", "/mnt/disk1/new"
	o := &inoOps{Ops: r.ops, inos: map[string]uint64{a: 77}}
	r.UseOps(o)
	r.SetDirs(map[uint32]string{dev91: "/mnt/disk1"})
	c := New(r)
	c.SetAsleep(func(uint32) bool { return true })
	read := func(ts float64, name string) Access {
		x := xread(ts, 51, 77)
		x.Comm = ""
		return feed(c, trace.Event{T: ts - .001, TID: 51, Kind: trace.KindOpen, Name: name}, x, blk(ts+.001, 51, "cat", 4096))[0]
	}
	if x := read(100, a); x.Path != a {
		t.Fatal(x)
	}
	delete(o.inos, a)
	o.inos[b] = 77
	c.Flush(102)
	if x := read(103, b); x.Path != b {
		t.Errorf("new open %s inode 77: %s, calls=%d", b, x.Path, o.asked)
	}
}

func TestReviewBtrfsMount(t *testing.T) {
	root := t.TempDir()
	// A different device is mounted inside the btrfs tree. Only its file is open.
	fakeDirTree(t, root, 51, map[int]string{3: "/mnt/disk1/usb/wrong"}, nil, "/", map[string]uint32{"3": 8<<20 | 1}, map[int]int{3: 257})
	writeFile(t, filepath.Join(root, "51", "mountinfo"), "2 0 0:1 / / rw - rootfs rootfs rw\n80 2 0:44 / /mnt/disk1 rw - btrfs /dev/md1p1 rw\n103 80 8:1 / /mnt/disk1/usb rw - ext4 /dev/sda1 rw\n")
	r := NewProcResolver(root, "")
	r.SetMounts(map[uint32]string{dev91: "/mnt/disk1"})
	if got := r.PathOf(51, dev91, 257); got != "" {
		t.Errorf("dev 9:1 got file on 8:1: %s", got)
	}
}

func TestReviewFDReuse(t *testing.T) {
	root := t.TempDir()
	fakeDirTree(t, root, 51, map[int]string{3: "/mnt/disk1/new"}, nil, "/", map[string]uint32{"3": dev91}, map[int]int{3: 99})
	// fd 3 changed from old (inode 88) to new (99) after readlink and before fdinfo.
	next := readLink
	readLink = func(p string) (string, error) { readLink = next; return "/mnt/disk1/old", nil }
	r := NewProcResolver(root, "")
	if got := r.PathOf(51, dev91, 99); got == "/mnt/disk1/old" {
		t.Errorf("inode 99 received prior fd's path %s", got)
	}
}

func TestReviewMaskRar(t *testing.T) {
	for _, tool := range []string{"rar", "unrar"} {
		raw := tool + "\x00x\x00-pExample42\x00/mnt/disk1/a.rar\x00"
		if got := cmdString([]byte(raw)); strings.Contains(got, "Example42") {
			t.Errorf("argv %s, flat %s", got, MaskSecrets(strings.ReplaceAll(raw, "\x00", " ")))
		}
	}
}

func TestReviewArgsCap(t *testing.T) {
	r := NewProcResolver(t.TempDir(), "")
	c := New(r)
	for i := 0; i < 2*nodeCap; i++ {
		c.Feed(trace.Event{Kind: trace.KindArgs, TID: i + 20, ExecPID: i + 20, Args: "x\x00"})
	}
	if len(r.nodes) > nodeCap {
		t.Errorf("only argv enabled: %d nodes, cap %d", len(r.nodes), nodeCap)
	}
}

func TestReviewChainContainer(t *testing.T) {
	r, m, _ := newMemResolver()
	m.add(51, 1, "first\x00", "first", dockerCg)
	r.NoteFork(51, 52, "first")
	r.NoteExec(52, "/bin/find")
	if p := r.Lookup(52, ""); p.Container != "jellyfin" {
		t.Fatal(p)
	}
	// Fork is known but the new parent has not needed a Lookup yet.
	r.NoteFork(1, 51, "init")
	m.add(51, 1, "second\x00", "second", "0::/\n")
	r.NoteFork(51, 53, "second")
	r.NoteExec(53, "/bin/cat")
	if p := r.Lookup(53, ""); p.Container != "" {
		t.Errorf("host child after PID reuse: %+v", p)
	}
}

// The end of a request was lost: what it read is not the next caller's.
func TestLostEndLeavesNoUser(t *testing.T) {
	for _, tc := range []struct {
		name string
		send float64
		late bool
	}{
		{"clear", 112, false}, {"late", 112, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := warm(New(newFake()), 10)
			tracked := false
			c.SetShare(func(_, _ int, _, onDisk bool, _ int64) { tracked = onDisk })
			finish := end_(113, 10, 2)
			finish.Bytes = 4112
			a, b, io := send_(100, 500, 1, 15), send_(tc.send, 501, 2, 15), blk(101, 10, "shfs", 4096)
			events := []trace.Event{a, io, b, finish}
			if tc.late {
				events = []trace.Event{a, b, finish, io}
			}
			out := feed(c, events...)
			if len(out) != 1 || out[0].Proc.PID == 501 {
				t.Errorf("old access attributed to new caller: %+v", out)
			}
			if tracked {
				t.Errorf("new read counted as tracked despite no disk activity of its own")
			}
		})
	}
}

func TestMaskValuesWithQuotesAndDashes(t *testing.T) {
	for _, a := range []string{"sh|-c|tool --password -privateValue", "sh|-c|curl -u \"me:a'privateValue\" https://h/", "curl|-H|X-API-Key: a'privateValue", "curl|-u|me:a'privateValue", "curl|-u|:privateValue", "tool|--password|-privateValue"} {
		if got := cmdString([]byte(strings.ReplaceAll(a, "|", "\x00"))); strings.Contains(got, "privateValue") {
			t.Errorf("left visible in %q", got)
		}
	}
}

// A pre-start shell was read as a live child's parent, then exited before its own I/O was drained.
func TestGoneAncestor(t *testing.T) {
	r, m, now := newMemResolver()
	m.add(51, 1, "bash\x00-s", "bash", "0::/\n")
	m.add(52, 51, "cat", "cat", "0::/\n")
	if len(r.Lookup(52, "").Parents) == 0 {
		t.Fatal("parent not seen")
	}
	clear(m.files)
	*now = now.Add(44 * time.Second)
	if p := r.Lookup(51, ""); p.Comm != "bash" || p.Cmd != "bash -s" {
		t.Errorf("lost shell: %+v", p)
	}
	r.NoteFork(1, 51, "other")
	if p := r.Lookup(51, ""); p.Comm != "other" {
		t.Errorf("reused PID: %+v", p)
	}
}

func TestReusedServerTID(t *testing.T) {
	c := New(NewProcResolver(t.TempDir(), ""))
	meta := trace.Event{T: 2, TID: 51, Kind: trace.KindXfsMeta, Dev: dev91}
	// The old server has an unanswered request. Its TID is reused by rm.
	old := feed(c, end_(1, 51, 1), meta, trace.Event{T: 3, Kind: trace.KindFork, PPID: 40, ChildPID: 51, ChildComm: "bash"})
	if len(old) != 1 || old[0].Proc.Comm != "?" || old[0].T != 2 {
		t.Errorf("old work: %+v", old)
	}
	meta.T = 5
	a := feed(c, trace.Event{T: 4, Kind: trace.KindExec, TID: 51, Exe: "/bin/rm"}, meta)
	if len(a) != 1 || a[0].Via != "direct" || a[0].Proc.Comm != "rm" {
		t.Errorf("new task: %+v", a)
	}
	if _, n := c.Stats(); n != 0 {
		t.Errorf("%d pending", n)
	}
}

// The shell ran another program while recording was paused, then another child of it was seen.
func TestStaleExec(t *testing.T) {
	r, m, now := newMemResolver()
	m.add(51, 1, "bash\x00/boot/old.sh", "bash", "0::/")
	m.add(52, 51, "cat", "cat", "0::/")
	r.Lookup(52, "")
	*now = now.Add(35 * time.Minute)
	m.add(51, 1, "rsync\x00src\x00dst", "rsync", "0::/")
	m.add(53, 51, "ssh", "ssh", "0::/")
	r.Lookup(53, "")
	clear(m.files)
	if p := r.Lookup(51, ""); p.Comm != "rsync" || p.Cmd != "rsync src dst" {
		t.Errorf("%+v", p)
	}
}

// After a pause nothing of before is used: not a process number, nor the client of an NFS thread.
func TestForget(t *testing.T) {
	r, m, _ := newMemResolver()
	m.add(51, 1, "bash\x00/boot/old.sh", "bash", "0::/")
	m.add(900, 2, "", "nfsd", "0::/")
	c := New(r)
	feed(c, trace.Event{Kind: trace.KindNFS, TID: 900, Name: "192.0.2.1"})
	if a := feed(c, blk(1, 900, "nfsd", 4096)); a[0].Proc.Remote != "192.0.2.1" {
		t.Fatalf("%+v", a)
	}
	r.Lookup(51, "")
	delete(m.files, "51")
	c.Forget()
	if a := feed(c, blk(2, 900, "nfsd", 4096)); a[0].Proc.Remote != "" {
		t.Errorf("%+v", a)
	}
}

// A fork that is read after the new thread's first disk access does not take that access away from its request.
func TestLateFork(t *testing.T) {
	r, m, _ := newMemResolver()
	m.add(51, 1, "shfs", "shfs", "0::/")
	m.add(52, 1, "cp", "cp", "0::/")
	c := New(r)
	got := feed(c, send_(100, 52, 1, 15), blk(100.002, 51, "shfs", 4096), trace.Event{Kind: trace.KindFork, T: 100.001, PPID: 40, ChildPID: 51, ChildComm: "shfs"}, end_(100.003, 51, 1))
	if len(got) != 1 || got[0].Proc.PID != 52 {
		t.Errorf("%+v", got)
	}
}

// A script in a container that is over does not become one of the server.
func TestGoneContainerScript(t *testing.T) {
	r, m, _ := newMemResolver()
	m.add(51, 50, "bash\x00/app/job.sh", "bash", dockerCg)
	m.add(52, 51, "cat", "cat", dockerCg)
	m.add(50, 49, "supervisord", "supervisord", dockerCg)
	m.add(49, 1, "containerd-shim-runc-v2\x00-id\x00"+dockerID, "containerd-shim", "0::/")
	r.Lookup(52, "")
	clear(m.files)
	p := r.Lookup(51, "")
	if p.Container != "jellyfin" {
		t.Errorf("%+v", p)
	}
}

// Cases in which a version in between was worse than the one before.
func TestCompared(t *testing.T) {
	type E = trace.Event
	t.Run("BlockName", func(t *testing.T) {
		r, _, _ := newMemResolver()
		c := New(r)
		a := feed(c, E{Kind: trace.KindFork, PPID: 1, ChildPID: 500, ChildComm: "bash"}, E{Kind: trace.KindXfsRead, T: 1, TID: 500, Dev: dev91, Ino: 6}, blk(1.01, 500, "du", 4096))
		if len(a) != 1 || a[0].Proc.Comm != "du" {
			t.Errorf("exec missed, exited du: %+v", a)
		}
	})
	t.Run("Gap", func(t *testing.T) {
		r, m, now := newMemResolver()
		m.add(500, 1, "find", "find", dockerCg)
		r.NoteExec(500, "/bin/find")
		r.Lookup(500, "")
		clear(m.files)
		*now = now.Add(20 * time.Minute)
		c := New(r)
		c.Forget() // recording was paused
		a := feed(c, blk(1202, 500, "du", 512))
		if a[0].Proc.Container != "" || a[0].Proc.Cmd != "" {
			t.Errorf("host du: %+v", a)
		}
	})
	t.Run("OffsetChange", func(t *testing.T) {
		f := newFake()
		f.comms[500] = "find"
		c := warm(New(f), 10)
		// boot time send 99.999, block 100.001, end 111; offsets 1000.009 vs 1000.001
		a := feed(c, send_(1100.008, 500, 1, 15), blk(1100.002, 10, "shfs", 4096), end_(1111.001, 10, 1))
		if len(a) != 1 || a[0].Proc.PID != 500 {
			t.Errorf("correct paired client 500: %+v", a)
		}
	})
	t.Run("PathRefresh", func(t *testing.T) {
		r, _, _ := newMemResolver()
		o := reviewOps{r.ops, map[string]uint64{"/mnt/disk1/a": 77, "/mnt/disk1/b": 77}}
		r.SetDirs(map[uint32]string{dev91: "/mnt/disk1"})
		r.UseOps(o)
		c := warm(New(r), 10)
		c.SetAsleep(func(uint32) bool { return true })
		// Hard links. File a remains open while b is read by another task.
		feed(c, send_(100, 500, 1, 15), E{Kind: trace.KindOpen, TID: 10, Name: "/mnt/disk1/a", T: 100.01}, xread(100.02, 10, 77), blk(100.03, 10, "shfs", 4096))
		feed(c, E{Kind: trace.KindOpen, TID: 81, Name: "/mnt/disk1/b", T: 101}, E{Kind: trace.KindXfsRead, TID: 81, T: 101.1, Dev: dev91, Ino: 77})
		a := feed(c, end_(112, 10, 1))
		if len(a) != 1 || a[0].Path != "/mnt/disk1/a" {
			t.Errorf("read a: %+v", a)
		}
	})
	t.Run("ExpiredPath", func(t *testing.T) {
		r, _, now := newMemResolver()
		o := reviewOps{r.ops, map[string]uint64{"/mnt/disk1/a": 77}}
		r.SetDirs(map[uint32]string{dev91: "/mnt/disk1"})
		r.UseOps(o)
		c := warm(New(r), 10)
		c.SetAsleep(func(uint32) bool { return true })
		feed(c, send_(100, 500, 1, 15), E{Kind: trace.KindOpen, TID: 10, T: 100.01, Name: "/mnt/disk1/a"}, xread(100.02, 10, 77), blk(100.03, 10, "shfs", 4096))
		var a []Access
		for i := 102; i < 166; i += 2 {
			*now = now.Add(2 * time.Second)
			a = append(a, c.Flush(float64(i))...)
		}
		a = append(a, feed(c, end_(166, 10, 1))...)
		if len(a) != 1 || a[0].Path != "/mnt/disk1/a" {
			t.Errorf("read a: %+v", a)
		}
	})
	t.Run("NFSClient", func(t *testing.T) {
		f := newFake()
		f.comms[900] = "nfsd"
		c := warm(New(f), 10)
		// The thread starts on the next client's request before the answer of the first one is read.
		a := feed(c, E{Kind: trace.KindNFS, TID: 900, Name: "192.0.2.1"}, send_(100, 900, 1, 15), blk(100.1, 10, "shfs", 4096), E{Kind: trace.KindNFS, TID: 900, Name: "192.0.2.2"}, end_(100.2, 10, 1))
		if len(a) != 1 || a[0].Proc.Remote != "192.0.2.1" {
			t.Errorf("%+v", a)
		}
	})
}

type reviewOps struct {
	Ops
	paths map[string]uint64
}

func (o reviewOps) OpenFile(int, uint32, uint64, string) string { return "" }
func (o reviewOps) ReadDir(int, uint32, string) string          { return "" }
func (o reviewOps) Inodes(ps []string) (out []uint64) {
	for _, p := range ps {
		out = append(out, o.paths[p])
	}
	return out
}

func TestParentRecycled(t *testing.T) {
	r, m, now := newMemResolver()
	m.add(500, 1, "bash\x00long.sh", "bash", "0::/\n")
	m.add(501, 500, "rsync", "rsync", "0::/\n")
	r.NoteFork(1, 500, "init")
	r.NoteExec(500, "/bin/bash")
	r.NoteFork(500, 501, "bash")
	r.NoteExec(501, "/bin/rsync")
	r.Lookup(501, "")
	clear(m.files)
	*now = now.Add(20 * time.Minute)
	// Parent exited early. PID 500 was reused. The old rsync just exited.
	r.NoteFork(1, 500, "init")
	r.NoteExec(500, "/bin/ffmpeg")
	m.add(500, 1, "ffmpeg", "ffmpeg", dockerCg)
	a := feed(New(r), blk(1200, 501, "rsync", 4096))
	if a[0].Proc.Container != "" {
		t.Errorf("host orphan became container process: %+v", a)
	}
}

func TestActualBlock(t *testing.T) {
	r, m, _ := newMemResolver()
	m.add(500, 1, "sleep\x0060", "sleep", "0::/\n")
	// Shell predated tracing, then used exec sleep. /proc shows sleep at drain.
	a := feed(New(r), trace.Event{Kind: trace.KindXfsLookup, T: 1, TID: 500, Dev: dev91, Ino: 6, Name: "movie"}, blk(1.01, 500, "bash", 4096), trace.Event{T: 2, Kind: trace.KindExec, TID: 500, Exe: "/bin/sleep"})
	if a[0].Proc.Comm != "bash" {
		t.Errorf("block named bash: %+v", a)
	}
}
