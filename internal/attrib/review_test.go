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
