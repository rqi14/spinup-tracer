package monitor

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"spinuptracer/internal/attrib"
	"spinuptracer/internal/helper"
)

// What a container with access to appdata could put in place of the history.
func TestHostileHistory(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "state.json")
	load := func(what string) {
		t.Helper()
		done := make(chan error, 1)
		go func() { _, err := DirStore(d).Load(); done <- err }()
		select {
		case err := <-done:
			if err == nil {
				t.Errorf("%s: read", what)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: hangs", what)
		}
		os.Remove(p)
	}
	syscall.Mkfifo(p, 0o600)
	load("pipe")
	os.Symlink("/dev/zero", p)
	load("link")
	os.WriteFile(p, nil, 0o600)
	os.Truncate(p, helper.MaxState+1)
	load("huge")

}

// privateMnt gives the calling test an empty /mnt of its own. The thread is never unlocked, so it ends with the test.
func privateMnt(t *testing.T) {
	t.Helper()
	runtime.LockOSThread()
	if err := syscall.Unshare(syscall.CLONE_FS | syscall.CLONE_NEWNS); err != nil {
		t.Skip("needs root:", err)
	}
	must(t, syscall.Mount("", "/", "", syscall.MS_REC|syscall.MS_PRIVATE, ""))
	if err := syscall.Mount("tmpfs", "/mnt", "tmpfs", 0, ""); err != nil {
		t.Skip("cannot mount here:", err)
	}
}

func TestLinkToTheArray(t *testing.T) {
	privateMnt(t)
	l := filepath.Join(t.TempDir(), "link")
	os.Symlink("/mnt/user", l)
	os.MkdirAll("/mnt/user", 0o755)
	if err := DirStore(l).Save([]byte("{}")); err == nil || !strings.Contains(err.Error(), "array") {
		t.Errorf("a link to the array: %v", err)
	}
}

func TestInsaneHistory(t *testing.T) {
	s := &badStore{data: []byte(`{"transitions":[{"t":1000,"disk":"disk1","to":"asleep"},{"t":1e300,"disk":"disk1","to":"awake"},{"t":-5,"disk":"disk1","to":"awake"}],
"wakes":[{"id":1,"t":1e300,"disk":"disk1"},{"id":2,"t":1500,"disk":"disk1"}],"notes":[{"t0":0,"t1":1e18}],
"busy":{"disk1":{"from":-9223372036854775808,"pct":"AQID"},"disk2":null},
"uses":{"disk1":{"a":[[-9223372036854775808,9223372036854775807]],"b":[[5,9],[9,5]],"c":[]},"disk2":null},"uses_from":1e300,"last_seen":1e300,"wake_seq":9223372036854775807}`)}
	m := New(Options{DataDir: "/x", Store: s, Defer: -1})
	if len(m.transitions) != 1 || len(m.wakes) != 1 || len(m.notes) != 0 || len(m.busy) != 0 || m.wakeSeq != 1<<40 || m.lastSeen != 1000 ||
		len(m.uses.spans["disk1"]) != 1 || len(m.uses.spans["disk1"]["b"]) != 1 {
		t.Errorf("%+v %+v %+v %+v %v %v %+v", m.transitions, m.wakes, m.notes, m.busy, m.wakeSeq, m.lastSeen, m.uses.spans)
	}
	for _, u := range []string{"state", "stats", "timeline", "culprits", "advice", "wakes"} {
		if c, _, b := m.Serve("GET", "/api/"+u, nil); c != 200 {
			t.Errorf("%s: %d %s", u, c, b)
		}
	}
}

func TestExecsAreCapped(t *testing.T) {
	m := New(Options{Store: &badStore{}, Defer: -1})
	for i := 0; i < 3*maxExecs; i++ {
		m.OnExec(attrib.ExecRec{T: float64(i), Exe: "/bin/x"})
	}
	if n := len(m.execs); n > maxExecs || m.execs[n-1].T != 3*maxExecs-1 {
		t.Errorf("%d", n)
	}
}

func TestDataDirIsChecked(t *testing.T) {
	d := t.TempDir()
	real, link := filepath.Join(d, "real"), filepath.Join(d, "link")
	os.Mkdir(real, 0o700)
	os.Symlink(real, link)
	if err := DirStore(link).Save([]byte("{}")); err == nil || !strings.Contains(err.Error(), "is a link") {
		t.Errorf("link: %v", err)
	}
	s := DirStore(filepath.Join(real, "new"))
	if b, err := s.Load(); b != nil || err != nil {
		t.Errorf("none yet: %q %v", b, err)
	}
	if err := s.Save([]byte(`{"a":1}`)); err != nil {
		t.Error(err)
	}
	if b, err := s.Load(); string(b) != `{"a":1}` || err != nil {
		t.Errorf("%q %v", b, err)
	}
	if err := s.Corrupt(); err != nil {
		t.Error(err)
	}
}

func TestPoolNotMounted(t *testing.T) {
	privateMnt(t)
	os.MkdirAll("/mnt/nopool", 0o755)
	s := DirStore("/mnt/nopool/appdata/spinuptracer")
	if err := s.Save(nil); err == nil || !strings.Contains(err.Error(), "not mounted") {
		t.Errorf("no pool: %v", err)
	}
	if _, err := s.Load(); err == nil {
		t.Error("no pool: a new history would begin")
	}
}

func TestCorruptThatFails(t *testing.T) {
	s := &stuckStore{badStore{data: []byte("{broken")}}
	m := New(Options{DataDir: "/x", Store: s, Defer: -1})
	if err := m.Save(); err == nil || s.saved != 0 {
		t.Error("overwritten", err)
	}
}

type stuckStore struct{ badStore }

func (*stuckStore) Corrupt() error { return os.ErrPermission }

// Unassigned Devices keeps a small tmpfs on /mnt/disks; the folder of a disk that is not mounted yet is only that.
func TestDiskNotMountedOnTmpfs(t *testing.T) {
	privateMnt(t)
	os.MkdirAll("/mnt/disks", 0o755)
	if err := syscall.Mount("tmpfs", "/mnt/disks", "tmpfs", 0, ""); err != nil {
		t.Skip("cannot mount here:", err)
	}
	defer syscall.Unmount("/mnt/disks", 0)
	os.Mkdir("/mnt/disks/usb", 0o755)
	if err := DirStore("/mnt/disks/usb/x").Save(nil); err == nil || !strings.Contains(err.Error(), "not mounted") {
		t.Errorf("%v", err)
	}
	if err := syscall.Mount("/sys", "/mnt/disks/usb", "", syscall.MS_BIND, ""); err != nil {
		t.Fatal(err)
	}
	defer syscall.Unmount("/mnt/disks/usb", 0)
	if err := poolMounted("/mnt/disks/usb/x"); err != nil {
		t.Errorf("mounted: %v", err)
	}
}

func TestFailedSaveIsShown(t *testing.T) {
	s := &failStore{err: os.ErrPermission}
	m := New(Options{DataDir: "/x", Store: s, Defer: -1})
	m.Save()
	if e := m.stateJSON()["history_error"]; e != os.ErrPermission.Error() || !m.dirty {
		t.Errorf("%v %v", e, m.dirty)
	}
	s.err = nil
	m.Save()
	if e := m.stateJSON()["history_error"]; e != "" {
		t.Errorf("%v", e)
	}
}

type failStore struct {
	badStore
	err error
}

func (s *failStore) Save([]byte) error { return s.err }
