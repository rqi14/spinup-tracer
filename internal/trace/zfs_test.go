package trace

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const zfsDir = "testdata/zfs"

var testPools = []Zpool{{Name: "tank", Dev: 48, Devs: []uint32{MkDev(8, 16), MkDev(8, 32), MkDev(8, 48)}, Sets: map[uint64]uint32{54: 48, 137: 50}}}

func zfsFormat(t *testing.T, ev string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(zfsDir, ev+".format"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The page was captured from OpenZFS 2.4.1 on Linux 6.18: on a RAIDZ of three disks, cat reads a file (inode 63 of a child
// dataset) that is not in memory, a second cat reads it again, and dd writes a new file of 4 KB (inode 64). Meanwhile python3
// reads from another pool on the first disk.
func TestZfsCapture(t *testing.T) {
	l := &layout{pageSize: 4096, dataOff: 16, comms: map[string]string{}, zfs: testPools}
	for _, ev := range []string{zfsReadEvent, zfsWriteEvent, zfsTxEvent} {
		if err := l.add("spinuptracer"+ev, zfsFormat(t, ev)); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(filepath.Join(rawDir, "formats/block/block_bio_queue/format"))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.add("block/block_bio_queue", strings.Replace(string(b), "ID: 1485", "ID: 1190", 1)); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(zfsDir, "cpu1.raw"))
	if err != nil {
		t.Fatal(err)
	}
	evs, _ := l.decodePage(raw, nil)
	z := newZfsReads(testPools)
	var cats, dds []Event
	cat := map[int]bool{}
	for _, e := range evs {
		if !z.fix(&e) {
			continue
		}
		switch e.T = 0; {
		case e.Comm == "cat":
			cat[e.TID], e.TID = true, 0
			cats = append(cats, e)
		case e.Kind != KindBlock:
			e.TID = 0
			dds = append(dds, e)
		case e.Ino != 0:
			t.Errorf("a read of another pool got a file: %+v", e)
		}
	}
	if want := []Event{
		{Kind: KindBlock, Comm: "cat", Dev: MkDev(8, 16), Bytes: 4096, Ino: 63, FS: 50},
		{Kind: KindBlock, Comm: "cat", Dev: MkDev(8, 48), Bytes: 4096, Ino: 63, FS: 50}}; !reflect.DeepEqual(cats, want) || len(cat) != 1 {
		t.Errorf("read by %d: %+v", len(cat), cats)
	}
	if want := []Event{{Kind: KindXfsMeta, Dev: 48}, {Kind: KindXfsWrite, Dev: 48, Ino: 64, FS: 50, Bytes: 4096}, {Kind: KindXfsMeta, Dev: 48}}; !reflect.DeepEqual(dds, want) {
		t.Errorf("written: %+v", dds)
	}
}

func TestZfsReadBelongsToItsThread(t *testing.T) {
	z := newZfsReads(testPools)
	z.fix(&Event{T: 1, TID: 5, Kind: kindZfsRead, Dev: 48, Ino: 7, FS: 50})
	for _, x := range []struct {
		name string
		e    Event
		want uint64
	}{
		{"its read", Event{T: 1.1, TID: 5, Dev: MkDev(8, 16)}, 7},
		{"another thread, such as a scrub", Event{T: 1.1, TID: 6, Dev: MkDev(8, 16)}, 0},
		{"a write", Event{T: 1.1, TID: 5, Dev: MkDev(8, 16), Write: true}, 0},
		{"a disk that is not in the pool", Event{T: 1.1, TID: 5, Dev: MkDev(9, 1)}, 0},
		{"much later", Event{T: 9, TID: 5, Dev: MkDev(8, 16)}, 0},
	} {
		x.e.Kind = KindBlock
		if !z.fix(&x.e) || x.e.Ino != x.want {
			t.Errorf("%s: %+v", x.name, x.e)
		}
	}
}

func TestZfsProbes(t *testing.T) {
	open := func(pools []Zpool, evs ...string) (string, *Session) {
		root := fakeTree(t, "block/block_bio_queue")
		os.WriteFile(filepath.Join(root, "dynamic_events"), nil, 0o644)
		for _, ev := range evs {
			dir := filepath.Join(root, "instances", "spinuptracer", "events", "spinuptracer", ev)
			os.MkdirAll(dir, 0o755)
			os.WriteFile(filepath.Join(dir, "format"), []byte(zfsFormat(t, ev)), 0o644)
		}
		cfg := fakeCfg(root, 1)
		cfg.ZFS = pools
		s, err := Open(cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return root, s
	}
	root, s := open(append(testPools, Zpool{Name: "disk1"}), "zfs_read", "zfs_write", "zfs_tx")
	if got := readf(t, root, "events/spinuptracer/zfs_read/filter"); got != `(pool == "tank" || pool == "disk1") && comm != "txg_sync" && comm != "dsl_scan_iss"` {
		t.Error(got)
	}
	if len(s.Active()) != 4 {
		t.Error(s.Active())
	}
	if _, s = open(testPools); !slices.Equal(s.Active(), []string{"block/block_bio_queue"}) { // a module without these functions
		t.Error(s.Active())
	}
	root, _ = open(nil)
	if b, _ := os.ReadFile(filepath.Join(root, "dynamic_events")); strings.Contains(string(b), "zfs:") {
		t.Errorf("probes without a pool: %s", b)
	}
}

// What a thread read belongs to one request.
func TestZfsReadEndsWithRequest(t *testing.T) {
	for _, e := range []Event{{Kind: KindFuseEnd, TID: 5, T: 1.01}, {Kind: KindExec, TID: 5, T: 1.01}, {Kind: KindFork, ChildPID: 5, T: 1.01}} {
		z := newZfsReads(testPools)
		z.fix(&Event{Kind: kindZfsRead, T: 1, TID: 5, Dev: 48, Ino: 77, FS: 50})
		z.fix(&e)
		b := Event{Kind: KindBlock, T: 1.2, TID: 5, Dev: MkDev(8, 16)}
		z.fix(&b)
		if b.Ino != 0 {
			t.Errorf("after kind %d got %+v", e.Kind, b)
		}
	}
}
