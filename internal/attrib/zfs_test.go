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

// A block without a file does not get that of the one before.
func TestZfsNoFileCarriedOver(t *testing.T) {
	c := New(newPathRes())
	c.SetAsleep(func(uint32) bool { return true })
	a := blk(1, 10, "reader", 4096)
	a.Ino, a.FS = 0x77, 50
	for _, dt := range []float64{.1, 1.5} {
		// a second read on this member was left unlabelled by trace (unknown dataset or expired)
		got := feed(c, a, blk(1+dt, 10, "reader", 4096))
		if got[1].Ino != 0 {
			t.Errorf("after %gs got %+v", dt, got[1])
		}
	}
}

// Each dataset has its own inode numbers.
func TestZfsShareTwoDatasets(t *testing.T) {
	for _, write := range []bool{false, true} {
		c := warm(New(newFake()), 10)
		a := blk(1.1, 10, "shfs", 4096)
		a.Ino, a.FS = 63, 48
		op := 15
		if write {
			a.Kind = trace.KindXfsWrite
			a.Dev = 48
			op = 16
		}
		b := a
		b.FS, b.T = 50, 1.2
		got := feed(c, send_(1, 500, 1, op), a, b, end_(2, 10, 1))
		seen := map[uint32]bool{}
		for _, x := range got {
			seen[x.FS] = true
		}
		if !seen[48] || !seen[50] {
			t.Errorf("write=%v merged %+v", write, got)
		}
	}
}

// The first block of the request is of no file: the file that follows is not put down for it.
func TestZfsFirstBlockOfNoFile(t *testing.T) {
	f := newFake()
	f.comms[500] = "cat"
	c := warm(New(f), 10)
	b := blk(100.2, 10, "shfs", 8192)
	b.Ino, b.FS = 42, 7
	a := feed(c, send_(100, 500, 1, 15), blk(100.1, 10, "shfs", 4096), b, end_(100.3, 10, 1))
	if len(a) != 2 || a[0].Ino != 0 || !a[0].Meta || a[0].T != 100.1 || a[1].Ino != 42 {
		t.Errorf("%+v", a)
	}
}
