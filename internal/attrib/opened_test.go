package attrib

import (
	"fmt"
	"testing"
)

type inoOps struct {
	Ops
	inos  map[string]uint64
	asked int
}

func (o *inoOps) Inodes(p []string) []uint64 {
	o.asked++
	out := make([]uint64, len(p))
	for i, x := range p {
		out[i] = o.inos[x]
	}
	return out
}
func (o *inoOps) OpenFile(int, uint32, uint64, string) string { return "" }

// A file that was opened, read and closed between two looks at the buffers still has its name.
func TestClosedFileKeepsItsName(t *testing.T) {
	r := NewProcResolver(t.TempDir(), "")
	o := &inoOps{Ops: r.ops, inos: map[string]uint64{"/mnt/disk1/a": 7, "/mnt/disk2/b": 7, "/mnt/disk2/c": 9}}
	r.UseOps(o)
	r.SetDirs(map[uint32]string{1: "/mnt/disk1", 2: "/mnt/disk2"})
	for p := range o.inos {
		r.NoteOpen(p)
	}
	for _, x := range []struct {
		dev  uint32
		ino  uint64
		want string
	}{{1, 7, "/mnt/disk1/a"}, {2, 7, "/mnt/disk2/b"}, {2, 9, "/mnt/disk2/c"}, {1, 9, ""}, {3, 7, ""}} {
		if got := r.PathOf(1, x.dev, x.ino); got != x.want {
			t.Errorf("%d:%d = %q, want %q", x.dev, x.ino, got, x.want)
		}
	}
	if o.asked != 1 {
		t.Errorf("asked %d times, want once for all", o.asked)
	}
	for i := range 5000 {
		r.NoteOpen(fmt.Sprint("/mnt/disk1/", i))
	}
	if len(r.opens) > 2*maxOpens {
		t.Errorf("%d paths kept", len(r.opens))
	}
}

func TestInodesTakesPlainPathsOnly(t *testing.T) {
	for _, p := range []string{"/etc/shadow", "/mnt/../etc/shadow", "/mnt/disk1/../../etc", "mnt/disk1/a", "/mnt/disk1/a\x00b", ""} {
		if got := inodes([]string{p}); got[0] != 0 {
			t.Errorf("%q: %d", p, got[0])
		}
	}
	if got := inodes(make([]string, 5000)); len(got) != 5000 {
		t.Error("one answer per path")
	}
}
