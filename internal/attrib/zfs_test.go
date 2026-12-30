package attrib

import (
	"testing"

	"spinuptracer/internal/trace"
)

func TestZfsFile(t *testing.T) {
	r := newPathRes()
	r.comms[1], r.comms[500], r.comms[600] = "cat", "client", "writer"
	c := warm(New(r), 10)
	c.SetAsleep(func(uint32) bool { return true })
	c.SetWriteWakes(func(uint32) bool { return true })
	zblk := func(t float64, tid int) trace.Event {
		e := blk(t, tid, "", 4096)
		e.Ino, e.FS = 0x77, 50
		return e
	}
	check := func(what string, acc []Access, via, comm string, disk bool) {
		t.Helper()
		if len(acc) != 1 || acc[0].Via != via || acc[0].Proc.Comm != comm || acc[0].Disk != disk || acc[0].Dev != dev91 || acc[0].FS != 50 || acc[0].Ino != 0x77 || acc[0].Path == "" || acc[0].Bytes != 4096 {
			t.Errorf("%s: %+v", what, acc)
		}
	}
	check("direct", feed(c, zblk(1, 1)), "direct", "cat", true)
	check("user share", feed(c, send_(2, 500, 1, 15), zblk(2.1, 10), end_(2.2, 10, 1)), "fuse", "client", true)
	check("write", feed(c, trace.Event{T: 3, Kind: trace.KindXfsWrite, TID: 600, Dev: dev91, FS: 50, Ino: 0x77, Bytes: 4096}), "direct", "writer", false)
	if r.calls[pathKey{50, 0x77}] != 1 || len(r.calls) != 1 {
		t.Errorf("looked up %v", r.calls)
	}
}

// Each dataset has its own inode numbers, and one can be mounted inside another.
func TestNestedDatasets(t *testing.T) {
	r := NewProcResolver(t.TempDir(), "")
	r.UseOps(&inoOps{Ops: r.ops, inos: map[string]uint64{"/mnt/tank/k/a": 2}})
	r.SetDirs(map[uint32]string{48: "/mnt/tank", 50: "/mnt/tank/k"})
	r.NoteOpen("/mnt/tank/k/a")
	if a, b := r.PathOf(1, 50, 2), r.PathOf(1, 48, 2); a != "/mnt/tank/k/a" || b != "" {
		t.Errorf("%q %q", a, b)
	}
}
