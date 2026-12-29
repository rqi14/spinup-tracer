package attrib

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// On the real /proc: an open file and an open directory are found by device and inode.
func TestRealOpenFiles(t *testing.T) {
	dir := t.TempDir()
	if d := os.Getenv("ST_TEST_DIR"); d != "" { // another file system
		dir = d
	}
	name := filepath.Join(dir, "a file")
	f, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(name)
	defer f.Close()
	var st syscall.Stat_t
	syscall.Fstat(int(f.Fd()), &st)
	dev := uint32(st.Dev>>8&0xfff)<<20 | uint32(st.Dev&0xff|st.Dev>>12&0xfff00)
	mounts := map[uint32]string{}
	if d := os.Getenv("ST_TEST_DIR"); d != "" && NewProcResolver("/proc", "").mountsOf(os.Getpid()).ofPath(d) != dev {
		t.Log("files report another device than the mount table (btrfs): matched by path")
		mounts[dev] = d
	}
	r := NewProcResolver("/proc", "")
	r.SetMounts(mounts)
	if got := r.PathOf(os.Getpid(), dev, st.Ino); got != name {
		t.Errorf("file: %q", got)
	}
	if got := r.PathOf(os.Getpid(), dev+1, st.Ino); got != "" {
		t.Errorf("other device: %q", got)
	}
	d, err := syscall.Open(dir, syscall.O_DIRECTORY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.DirOf(os.Getpid(), dev); got != dir {
		t.Errorf("directory: %q", got)
	}
	syscall.Close(d)
	old, _ := os.Getwd()
	defer os.Chdir(old)
	os.Chdir(dir)
	r = NewProcResolver("/proc", "")
	r.SetMounts(mounts)
	if got := r.DirOf(os.Getpid(), dev); got != dir {
		t.Errorf("cwd: %q", got)
	}
}
