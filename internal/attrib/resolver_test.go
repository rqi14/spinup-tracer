package attrib

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	dockerID = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
)

// fakeProc creates <root>/<pid>/{cmdline,comm,cgroup,stat}.
func fakeProc(t *testing.T, root string, pid, ppid int, cmdline, comm, cgroup string, flags uint64) {
	t.Helper()
	d := filepath.Join(root, strconv.Itoa(pid))
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	w := func(n, s string) {
		if err := os.WriteFile(filepath.Join(d, n), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w("cmdline", cmdline)
	w("comm", comm+"\n")
	w("cgroup", cgroup)
	w("stat", strconv.Itoa(pid)+" ("+comm+") S "+strconv.Itoa(ppid)+" 1 1 0 -1 "+strconv.FormatUint(flags, 10)+" 0 0\n")
}

func TestResolverContainerVMKernel(t *testing.T) {
	root := t.TempDir()
	fakeProc(t, root, 100, 1, "/usr/bin/qbittorrent-nox\x00--webui-port=8080\x00", "qbittorrent-nox", "0::/docker/"+dockerID+"\n", 0x400000)
	fakeProc(t, root, 101, 1, "/usr/bin/qemu-system-x86_64\x00", "qemu-system-x86", `0::/machine.slice/machine-qemu\x2d3\x2dWin\x2d11\x20pro.scope`+"\n", 0)
	fakeProc(t, root, 102, 1, "/usr/bin/qemu", "qemu", "0::/machine/qemu-2-Ubuntu.libvirt-qemu\n", 0)
	fakeProc(t, root, 103, 1, "", "kworker/u8:2", "0::/\n", pfKthread)
	fakeProc(t, root, 106, 2, "", "nfsd", "0::/\n", pfKthread) // works for a network client
	fakeProc(t, root, 104, 1, "", "zombie", "0::/\n", 0)       // empty cmdline but not a kernel thread
	fakeProc(t, root, 105, 1, "/bin/x", "x", "0::/\n", 0)

	r := NewProcResolver(root, filepath.Join(root, "no-docker.sock"))
	p := r.Lookup(100, "<...>")
	if p.Comm != "qbittorrent-nox" || p.Cmd != "/usr/bin/qbittorrent-nox --webui-port=8080" || p.Container != dockerID[:12] || p.Kernel {
		t.Fatalf("%+v", p)
	}
	if p := r.Lookup(101, "qemu"); p.Container != "vm:Win-11 pro" {
		t.Fatalf("%+v", p)
	}
	if p := r.Lookup(102, "qemu"); p.Container != "vm:Ubuntu" {
		t.Fatalf("%+v", p)
	}
	if n := vmName("vm:Windows11,a", []byte("qemu\x00-name\x00guest=Windows 11,,a,debug-threads=on\x00-S\x00")); n != "vm:Windows 11,a" {
		t.Errorf("full name of a guest: %q", n)
	}
	if p := r.Lookup(103, "kworker"); !p.Kernel || p.Container != "" {
		t.Fatalf("%+v", p)
	}
	if p := r.Lookup(106, "nfsd"); p.Kernel || len(p.Parents) != 0 {
		t.Fatalf("%+v", p)
	}
	if p := r.Lookup(104, "z"); p.Kernel {
		t.Fatalf("%+v", p)
	}
	if p := r.Lookup(105, "x"); p.Container != "" || p.Kernel || p.Cmd != "/bin/x" {
		t.Fatalf("%+v", p)
	}
	// without a readable stat the empty cmdline decides
	os.Remove(filepath.Join(root, "103", "stat"))
	r2 := NewProcResolver(root, "")
	if p := r2.Lookup(103, "kworker"); !p.Kernel {
		t.Fatalf("%+v", p)
	}
}

func TestResolverGoneAndExec(t *testing.T) {
	r := NewProcResolver(t.TempDir(), "")
	if p := r.Lookup(4242, "sh"); p.PID != 4242 || p.Comm != "sh" || p.Cmd != "" {
		t.Fatalf("%+v", p)
	}
	r.NoteExec(4242, "/usr/sbin/smartctl") // also invalidates the cached miss
	if p := r.Lookup(4242, "<...>"); p.Comm != "smartctl" || p.Cmd != "/usr/sbin/smartctl" {
		t.Fatalf("%+v", p)
	}
	// it is still the same process, however long ago that was: another one with this pid would have been forked
	now := time.Now()
	r.now = func() time.Time { return now.Add(24 * time.Hour) }
	if p := r.Lookup(4242, ""); p.Comm != "smartctl" {
		t.Fatalf("%+v", p)
	}
	r.NoteFork(1, 4242, "cron")
	if p := r.Lookup(4242, ""); p.Comm != "cron" || p.Cmd != "" {
		t.Fatalf("%+v", p)
	}
}

func TestResolverCommFromProc(t *testing.T) {
	root := t.TempDir()
	fakeProc(t, root, 7, 1, "/bin/find\x00/mnt\x00", "find", "0::/\n", 0)
	if p := NewProcResolver(root, "").Lookup(7, "<...>"); p.Comm != "find" {
		t.Fatalf("%+v", p)
	}
}

func TestResolverDockerNames(t *testing.T) {
	dir, err := os.MkdirTemp("", "dw")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	sock := filepath.Join(dir, "d.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Skip("unix sockets unavailable:", err)
	}
	hits := 0
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits++
		w.Write([]byte(`[{"Id":"` + dockerID + `","Names":["/qbittorrent"]}]`))
	})}
	go srv.Serve(l)
	defer srv.Close()

	root := t.TempDir()
	fakeProc(t, root, 100, 1, "/x", "x", "0::/docker/"+dockerID+"\n", 0)
	other := "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
	fakeProc(t, root, 101, 1, "/y", "y", "0::/system.slice/docker-"+other+".scope\n", 0)
	r := NewProcResolver(root, sock)
	if p := r.Lookup(100, "x"); p.Container != "qbittorrent" {
		t.Fatalf("%+v", p)
	}
	// unknown id: no second fetch within 10 s, falls back to the short id
	if p := r.Lookup(101, "y"); p.Container != other[:12] {
		t.Fatalf("%+v", p)
	}
	if hits != 1 {
		t.Fatalf("docker queried %d times", hits)
	}
}

func TestPathOf(t *testing.T) {
	root := t.TempDir()
	fakeDirTree(t, root, 55, map[int]string{2: "socket:[99]", 3: "/data/x", 4: "/mnt/disk1/other", 5: "/mnt/disk1/file-a"}, nil, "/",
		map[string]uint32{"3": 7, "4": dev91, "5": dev91}, map[int]int{2: 0x99, 3: 0x99, 4: 0x98, 5: 0x99}) // 3: the same number elsewhere
	r := NewProcResolver(root, "")
	for i := 0; i < 2; i++ { // the second time from the cache
		if got := r.PathOf(55, dev91, 0x99); got != "/mnt/disk1/file-a" {
			t.Fatalf("got %q", got)
		}
		os.RemoveAll(filepath.Join(root, "55"))
	}
	// misses are cached too, and scans are rate-limited
	for i := 0; i < 20; i++ {
		r.PathOf(55, dev91, uint64(1000+i))
	}
	if len(r.paths) > maxScansPerSec+1 {
		t.Fatalf("%d scans in one second", len(r.paths))
	}
}

const dockerCg = "0::/docker/" + dockerID + "\n"

func TestAncestryLive(t *testing.T) {
	root := t.TempDir()
	fakeProc(t, root, 200, 1, "/usr/sbin/crond\x00-f\x00", "crond", "0::/\n", 0)
	fakeProc(t, root, 300, 200, "sh\x00/boot/config/plugins/user.scripts/scripts/x/script\x00", "sh", "0::/\n", 0)
	fakeProc(t, root, 301, 300, "sh\x00/boot/config/plugins/user.scripts/scripts/x/script\x00", "sh", "0::/\n", 0) // self-fork: skipped
	fakeProc(t, root, 400, 301, "find\x00/mnt/disk1\x00", "find", "0::/\n", 0)
	p := NewProcResolver(root, "").Lookup(400, "<...>")
	want := []string{"sh /boot/config/plugins/user.scripts/scripts/x/script", "/usr/sbin/crond -f"}
	if p.Cmd != "find /mnt/disk1" || strings.Join(p.Parents, "|") != strings.Join(want, "|") {
		t.Fatalf("%+v", p)
	}
}

func TestAncestryStopsAtKernelThreadAndLimits(t *testing.T) {
	root := t.TempDir()
	fakeProc(t, root, 50, 2, "", "kworker/u8:1", "0::/\n", pfKthread)
	prev := 50
	for pid := 60; pid < 60+9; pid++ { // 9 distinct ancestors above the task
		fakeProc(t, root, pid, prev, "proc"+strconv.Itoa(pid)+"\x00", "p", "0::/\n", 0)
		prev = pid
	}
	fakeProc(t, root, 100, prev, "leaf\x00", "leaf", "0::/\n", 0)
	p := NewProcResolver(root, "").Lookup(100, "leaf")
	if len(p.Parents) != maxParents || p.Parents[0] != "proc68" {
		t.Fatalf("%v", p.Parents)
	}
	// a kernel thread as parent ends the chain
	fakeProc(t, root, 101, 50, "x\x00", "x", "0::/\n", 0)
	if p := NewProcResolver(root, "").Lookup(101, "x"); len(p.Parents) != 0 {
		t.Fatalf("%v", p.Parents)
	}
}

func TestAncestryFromTableWhenAllGone(t *testing.T) {
	root := t.TempDir()
	// only the cron daemon is still alive, in a container; script and find already exited
	fakeProc(t, root, 200, 1, "/usr/sbin/crond\x00", "crond", dockerCg, 0)
	r := NewProcResolver(root, filepath.Join(root, "none.sock"))
	r.NoteFork(200, 300, "crond")
	r.NoteExec(300, "/bin/bash")
	r.NoteFork(300, 400, "bash")
	r.NoteFork(400, 401, "bash") // bash forks itself: same exe, skipped
	r.NoteExec(401, "/bin/bash")
	r.NoteFork(401, 500, "bash")
	r.NoteExec(500, "/usr/bin/find")

	p := r.Lookup(500, "<...>")
	if p.Comm != "find" || p.Cmd != "/usr/bin/find" || p.PID != 500 {
		t.Fatalf("%+v", p)
	}
	if strings.Join(p.Parents, "|") != "/bin/bash|/usr/sbin/crond" {
		t.Fatalf("parents %v", p.Parents)
	}
	if p.Container != dockerID[:12] {
		t.Fatalf("container from live ancestor: %q", p.Container)
	}
}

func TestAncestryHostAncestorMeansNoContainer(t *testing.T) {
	root := t.TempDir()
	fakeProc(t, root, 200, 1, "/usr/sbin/crond\x00", "crond", "0::/\n", 0)
	r := NewProcResolver(root, "")
	r.NoteFork(200, 300, "crond")
	r.NoteExec(300, "/usr/bin/stat")
	if p := r.Lookup(300, ""); p.Container != "" || p.Comm != "stat" {
		t.Fatalf("%+v", p)
	}
}

func TestAncestryStopsAtShim(t *testing.T) {
	root := t.TempDir()
	fakeProc(t, root, 250, 1, "/usr/bin/containerd-shim-runc-v2\x00-namespace\x00moby\x00", "containerd-shim", "0::/\n", 0)
	fakeProc(t, root, 260, 250, "/init\x00", "init", dockerCg, 0)
	fakeProc(t, root, 270, 260, "/bin/sh\x00-c\x00backup.sh\x00", "sh", dockerCg, 0)
	fakeProc(t, root, 280, 270, "tar\x00cf\x00x\x00", "tar", dockerCg, 0)
	r := NewProcResolver(root, "")
	p := r.Lookup(280, "tar")
	if strings.Join(p.Parents, "|") != "/bin/sh -c backup.sh|/init" {
		t.Fatalf("live: %v", p.Parents)
	}
	// same with the dead tar known only from events; the shim is recognised by its exe name too
	r2 := NewProcResolver(root, "")
	r2.NoteFork(270, 290, "sh")
	r2.NoteExec(290, "/usr/bin/tar")
	r2.NoteFork(250, 295, "containerd-shim")
	r2.NoteExec(295, "/usr/bin/containerd-shim-runc-v2")
	r2.NoteFork(295, 296, "x")
	r2.NoteExec(296, "/bin/true")
	p = r2.Lookup(296, "")
	if len(p.Parents) != 0 {
		t.Fatalf("shim included: %v", p.Parents)
	}
	if p = r2.Lookup(290, ""); strings.Join(p.Parents, "|") != "/bin/sh -c backup.sh|/init" {
		t.Fatalf("%v", p.Parents)
	}
}

// A remote script that runs for a long time ends with a few commands, and is gone before they are looked up.
func TestAncestorSeenEarlierAndGone(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	fakeProc(t, root, 500, 1, "sshd-session: root@notty\x00", "sshd-session", "0::/\n", 0)
	fakeProc(t, root, 510, 500, "bash\x00-s\x00--\x00x\x00", "bash", "0::/\n", 0)
	fakeProc(t, root, 520, 510, "sha256sum\x00x\x00", "sha256sum", "0::/\n", 0)
	r := NewProcResolver(root, "")
	r.now = func() time.Time { return now }
	r.Lookup(520, "sha256sum")
	now = now.Add(20 * time.Minute)
	r.NoteFork(510, 530, "bash")
	r.NoteExec(530, "/usr/bin/mv")
	for _, p := range []string{"500", "510", "520"} {
		if err := os.RemoveAll(filepath.Join(root, p)); err != nil {
			t.Fatal(err)
		}
	}
	if p := r.Lookup(530, ""); p.Comm != "mv" || strings.Join(p.Parents, "|") != "bash -s -- x|sshd-session: root@notty" {
		t.Fatalf("%+v", p)
	}
	// the pid was given to another process since
	r.NoteFork(1, 510, "init")
	now = now.Add(time.Minute)
	r.NoteFork(510, 531, "init")
	r.NoteExec(531, "/usr/bin/mv")
	if p := r.Lookup(531, ""); len(p.Parents) != 0 {
		t.Fatalf("%+v", p)
	}

	// a parent only known from events stays known while it starts programs
	r2 := NewProcResolver(root, "")
	r2.now = func() time.Time { return now }
	r2.NoteFork(1, 600, "x")
	r2.NoteExec(600, "/boot/job.sh")
	for i := 0; i < 5; i++ {
		now = now.Add(7 * time.Minute)
		r2.NoteFork(600, 610+i, "job.sh")
		r2.NoteExec(610+i, "/usr/bin/rm")
	}
	if p := r2.Lookup(614, ""); strings.Join(p.Parents, "|") != "/boot/job.sh" {
		t.Fatalf("%+v", p)
	}
}

// "bash x.sh" ends within milliseconds; its command line was read when it started, the fork and exec events come later.
func TestShortScriptKeepsItsName(t *testing.T) {
	r := NewProcResolver(t.TempDir(), "")
	r.NoteFork(1, 800, "sh")
	r.NoteArgs(800, "bash\x00/opt/copy.sh\x00--password=abc\x00")
	r.NoteExec(800, "/usr/bin/bash")
	r.NoteFork(800, 801, "bash")
	r.NoteArgs(801, "dd\x00if=/mnt/disk1/a\x00")
	r.NoteExec(801, "/usr/bin/dd")
	if p := r.Lookup(801, ""); p.Comm != "dd" || p.Cmd != "dd if=/mnt/disk1/a" || strings.Join(p.Parents, "|") != "bash /opt/copy.sh --password=***" {
		t.Fatalf("%+v", p)
	}
	r.NoteExec(800, "/usr/bin/rsync") // "exec rsync" at the end of it, whose arguments were lost: not those of the script
	if p := r.Lookup(800, ""); p.Cmd != "/usr/bin/rsync" {
		t.Fatalf("%+v", p)
	}
	r.NoteFork(1, 800, "sh") // the pid is used again
	r.NoteExec(800, "/usr/bin/bash")
	if p := r.Lookup(800, ""); p.Cmd != "/usr/bin/bash" {
		t.Fatalf("%+v", p)
	}
}

func TestForkOfThread(t *testing.T) {
	root := t.TempDir()
	fakeProc(t, root, 700, 1, "/usr/bin/python3\x00job.py\x00", "python3", "0::/\n", 0)
	r := NewProcResolver(root, "")
	r.NoteFork(700, 701, "python3") // a thread of 700 that has since exited
	p := r.Lookup(701, "<...>")
	if p.Comm != "python3" || len(p.Parents) != 1 || p.Parents[0] != "/usr/bin/python3 job.py" {
		t.Fatalf("%+v", p)
	}
}

// A busy server starts a hundred programs a second and fills the table in minutes. What still runs must stay in it:
// a copy that ends after hours does its last write as it ends, and is gone when that write is looked at.
func TestNodeTableKeepsWhatRuns(t *testing.T) {
	root := t.TempDir()
	r := NewProcResolver(root, "")
	now := time.Now()
	r.now = func() time.Time { return now }
	fakeProc(t, root, 50, 1, "/usr/bin/rsync\x00-a\x00", "rsync", "0::/\n", 0) // older than the daemon
	r.Lookup(50, "")
	r.NoteFork(1, 60, "sh")
	r.NoteExec(60, "/usr/bin/cp")
	fakeProc(t, root, 60, 1, "/usr/bin/cp\x00", "cp", "0::/\n", 0)
	for i := 0; i < nodeCap*2; i++ {
		now = now.Add(10 * time.Millisecond)
		r.NoteFork(1, 1000+i, "x"+strconv.Itoa(i))
		if len(r.nodes) > nodeCap {
			t.Fatalf("table grew to %d", len(r.nodes))
		}
	}
	for _, pid := range []string{"50", "60"} {
		if err := os.RemoveAll(filepath.Join(root, pid)); err != nil {
			t.Fatal(err)
		}
	}
	if p := r.Lookup(50, ""); p.Comm != "rsync" || p.Cmd != "/usr/bin/rsync -a" {
		t.Errorf("%+v", p)
	}
	if p := r.Lookup(60, ""); p.Comm != "cp" {
		t.Errorf("%+v", p)
	}
	for i := nodeCap * 5 / 4; i < nodeCap*2; i++ { // of those that ended the latest stay
		if r.nodes[1000+i].comm == "" {
			t.Fatalf("%d is gone", i)
		}
	}
}

func TestNameLearnedLate(t *testing.T) {
	r := NewProcResolver(t.TempDir(), "")
	r.Lookup(70, "") // a file system event has no name
	if p := r.Lookup(70, "tar"); p.Comm != "tar" {
		t.Errorf("%+v", p)
	}
	r.NoteFork(2, 71, "kthreadd") // a kernel worker that is over
	if p := r.Lookup(71, ""); !p.Kernel {
		t.Errorf("%+v", p)
	}
}

func TestContainerFromShimID(t *testing.T) {
	root := t.TempDir()
	fakeProc(t, root, 250, 1, "/usr/bin/containerd-shim-runc-v2\x00-namespace\x00moby\x00-id\x00"+dockerID+"\x00-address\x00/run/containerd/containerd.sock\x00", "containerd-shim", "0::/\n", 0)
	r := NewProcResolver(root, "")
	r.names[dockerID] = "indexer"
	// runc's init stage (re-exec of itself) and the container's sh are gone, and so is head
	r.NoteFork(250, 260, "runc")
	r.NoteExec(260, "/proc/self/fd/6")
	r.NoteFork(260, 270, "runc")
	r.NoteExec(270, "/bin/sh")
	r.NoteFork(270, 300, "sh")
	r.NoteExec(300, "/usr/bin/head")
	p := r.Lookup(300, "")
	if p.Container != "indexer" || p.Comm != "head" {
		t.Fatalf("%+v", p)
	}
	if strings.Join(p.Parents, "|") != "/bin/sh" {
		t.Fatalf("runtime noise not filtered: %v", p.Parents)
	}
	// lenient parsing, and no id: no container
	if shimID([]byte("shim\x00-id="+dockerID+"\x00")) != dockerID || shimID([]byte("shim\x00-id\x00short\x00")) != "" {
		t.Fatal("shimID")
	}
}

func TestRuntimeNoise(t *testing.T) {
	for _, l := range []string{"/proc/self/fd/6", "runc:[2:INIT]", "/usr/bin/runc init", "runc"} {
		if !runtimeNoise(l) {
			t.Errorf("%q should be noise", l)
		}
	}
	if runtimeNoise("/bin/sh -c runc.sh") || runtimeNoise("/usr/bin/runcheck") {
		t.Error("false positive")
	}
}

func TestContainerInheritedThroughTable(t *testing.T) {
	root := t.TempDir()
	fakeProc(t, root, 270, 1, "/bin/sh\x00", "sh", dockerCg, 0)
	r := NewProcResolver(root, "")
	r.names[dockerID] = "indexer"
	if p := r.Lookup(270, "sh"); p.Container != "indexer" { // resolved while alive
		t.Fatalf("%+v", p)
	}
	r.NoteFork(270, 300, "sh")
	r.NoteFork(300, 301, "sh")
	r.NoteExec(301, "/usr/bin/head")
	os.RemoveAll(filepath.Join(root, "270")) // everything is gone now
	if p := r.Lookup(301, ""); p.Container != "indexer" {
		t.Fatalf("inherited at fork: %+v", p)
	}
	// a dead ancestor that was resolved alive after its child forked still counts
	r.NoteFork(999, 400, "x")
	r.noteAlive(999, 1, "x", "", "other")
	r.NoteExec(400, "/bin/true")
	if p := r.Lookup(400, ""); p.Container != "other" {
		t.Fatalf("learned from ancestor: %+v", p)
	}
}

// fakeDirTree makes <root>/<tid>/{fd/N, fdinfo/N, cwd} as plain files/dirs and fakes readlink; devOf by fd number,
// or cwd. Nothing below fd or cwd can be stat'ed: only /proc may be asked.
func fakeDirTree(t *testing.T, root string, tid int, fds map[int]string, isDir map[int]bool, cwd string, devOf map[string]uint32, inos ...map[int]int) {
	t.Helper()
	base := filepath.Join(root, strconv.Itoa(tid))
	os.MkdirAll(filepath.Join(base, "fd"), 0o755)
	os.MkdirAll(filepath.Join(base, "fdinfo"), 0o755)
	mounts := "2 0 0:1 / / rw - rootfs rootfs rw\n" + fmt.Sprintf("1 0 %d:%d / %s rw - xfs /dev/x rw\n", devOf["cwd"]>>20, devOf["cwd"]&0xfffff, cwd)
	links := map[string]string{filepath.Join(base, "cwd"): cwd}
	for n, target := range fds {
		s := strconv.Itoa(n)
		os.WriteFile(filepath.Join(base, "fd", s), nil, 0o644)
		ino, fl := 1, "0100000"
		if len(inos) > 0 {
			ino = inos[0][n]
		}
		if isDir[n] {
			fl = "02200000"
		}
		os.WriteFile(filepath.Join(base, "fdinfo", s), []byte("pos:\t0\nflags:\t"+fl+fmt.Sprintf("\nmnt_id:\t%d\nino:\t%d\n", 100+n, ino)), 0o644)
		mounts += fmt.Sprintf("%d 0 %d:%d / /m%d rw - xfs /dev/x rw\n", 100+n, devOf[s]>>20, devOf[s]&0xfffff, n)
		links[filepath.Join(base, "fd", s)] = target
	}
	os.WriteFile(filepath.Join(base, "mountinfo"), []byte(mounts), 0o644)
	oldL := readLink
	t.Cleanup(func() { readLink = oldL })
	readLink = func(p string) (string, error) {
		if v, ok := links[p]; ok {
			return v, nil
		}
		return "", os.ErrNotExist
	}
}

func TestDirOfDirectScan(t *testing.T) {
	root := t.TempDir()
	fakeDirTree(t, root, 900,
		map[int]string{
			3: "/mnt/disk2/a", 5: "/mnt/disk2/a/b", 7: "/mnt/disk2/a/f.txt", // 7 is a file
			8: "/mnt/disk1/x", // directory on another device
			9: "/mnt/user/y",  // user share: must be skipped without a stat
		},
		map[int]bool{3: true, 5: true, 8: true, 9: true},
		"/mnt/disk2", map[string]uint32{"3": dev91, "5": dev91, "7": dev91, "8": 9<<20 | 2, "9": dev91, "cwd": dev91})
	r := NewProcResolver(root, "")
	if got := r.DirOf(900, dev91); got != "/mnt/disk2/a/b" {
		t.Fatalf("highest dir fd on the device should win: %q", got)
	}
	// without any directory fd the cwd is used
	root2 := t.TempDir()
	fakeDirTree(t, root2, 901, map[int]string{4: "/mnt/disk2/f"}, nil, "/mnt/disk2/work", map[string]uint32{"4": dev91, "cwd": dev91})
	if got := NewProcResolver(root2, "").DirOf(901, dev91); got != "/mnt/disk2/work" {
		t.Fatalf("cwd fallback: %q", got)
	}
	// cwd on another device: nothing
	root3 := t.TempDir()
	fakeDirTree(t, root3, 902, nil, nil, "/root", map[string]uint32{"cwd": 9<<20 | 7})
	if got := NewProcResolver(root3, "").DirOf(902, dev91); got != "" {
		t.Fatalf("%q", got)
	}
}

func TestDirOfUserShareClient(t *testing.T) {
	root := t.TempDir()
	fakeDirTree(t, root, 500,
		map[int]string{3: "/mnt/user/Media", 4: "/mnt/user/Media/Shows", 6: "/mnt/disk1/x", 7: "/mnt/user/Media/f.mkv"},
		map[int]bool{3: true, 4: true, 6: true},
		"/mnt/user/Media/cwd", nil) // no stat is allowed, so no st_dev either
	r := NewProcResolver(root, "")
	if got := r.DirOf(500, 0); got != "/mnt/user/Media/Shows" {
		t.Fatalf("%q", got)
	}
	// cwd fallback, but only under /mnt/user
	root2 := t.TempDir()
	fakeDirTree(t, root2, 501, nil, nil, "/mnt/user/Media/cwd", nil)
	if got := NewProcResolver(root2, "").DirOf(501, 0); got != "/mnt/user/Media/cwd" {
		t.Fatalf("%q", got)
	}
	root3 := t.TempDir()
	fakeDirTree(t, root3, 502, nil, nil, "/home/user", nil)
	if got := NewProcResolver(root3, "").DirOf(502, 0); got != "" {
		t.Fatalf("%q", got)
	}
}

// A process that ends between two reads of /proc still gets its name from the fork/exec table.
func TestEndsWhileBeingRead(t *testing.T) {
	root := t.TempDir()
	r := NewProcResolver(root, "")
	os.MkdirAll(filepath.Join(root, "810"), 0o755)
	os.WriteFile(filepath.Join(root, "810", "cmdline"), nil, 0o644) // its memory is gone already, and stat fails
	r.NoteFork(1, 810, "sh")
	r.NoteExec(810, "/usr/bin/mkdir")
	if p := r.Lookup(810, ""); p.Comm != "mkdir" || p.Kernel {
		t.Fatalf("%+v", p)
	}
}

type nameOps struct {
	Ops
	list []map[string]string
}

func (o *nameOps) DockerNames() map[string]string {
	m := o.list[0]
	o.list = o.list[1:]
	return m
}

// A container that is removed at once keeps its name.
func TestRemovedContainerKeepsItsName(t *testing.T) {
	r := NewProcResolver(t.TempDir(), "")
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	r.UseOps(&nameOps{list: []map[string]string{{a: "backup"}, {b: "web"}}})
	now := time.Now()
	r.now = func() time.Time { return now }
	first := r.dockerName(a)
	now = now.Add(3 * time.Second)
	if second := r.dockerName(b); first != "backup" || second != "web" || r.dockerName(a) != "backup" {
		t.Fatal(first, second, r.dockerName(a))
	}
}

// Whether somebody was watching shows only behind the part that is kept.
func TestShortCmdPlex(t *testing.T) {
	long := "/usr/lib/plexmediaserver/Plex Transcoder -codec:0 h264 -i /media/" + strings.Repeat("a", 250)
	for in, want := range map[string]string{
		long + " -f ssegment -x":                 " … -f ssegment",
		long + " /Transcode/Detection/1 -y":      " … /Transcode/Detection/",
		long + " -y":                             "aaa",
		"ffmpeg " + long[40:] + " -f ssegment -": "aaa",
	} {
		if got := shortCmd(in); !strings.HasSuffix(got, want) || len(got) > 240 {
			t.Errorf("%q, want it to end in %q", got, want)
		}
	}
}
