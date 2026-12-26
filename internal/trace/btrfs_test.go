package trace

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

var testBtrfs = []Btrfs{{Dev: MkDev(9, 1), SDev: 66, BDI: "btrfs-3"}, {Dev: MkDev(9, 2), SDev: 70, BDI: "btrfs-10"}}

func TestBtrfsFilters(t *testing.T) {
	events := []string{"block/block_bio_queue", btrfsRead, btrfsDirty}
	root := fakeTree(t, events...)
	cfg := fakeCfg(root, 1)
	cfg.Btrfs = testBtrfs
	s, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if got := readf(t, root, "events/"+btrfsRead+"/filter"); got != "s_dev == 66 || s_dev == 70" {
		t.Errorf("read filter %q", got)
	}
	if got := readf(t, root, "events/"+btrfsDirty+"/filter"); got != `name == "btrfs-3" || name == "btrfs-10"` {
		t.Errorf("write filter %q", got)
	}

	root = fakeTree(t, events...)
	s, err = Open(fakeCfg(root, 1)) // no btrfs disk: these busy events must stay off
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := os.Stat(filepath.Join(root, "instances", "spinuptracer", "events", filepath.FromSlash(btrfsRead), "enable")); err == nil {
		t.Error("page cache event enabled without a btrfs disk")
	}
}

// Payload offsets are those of the format files captured from a 6.18 kernel.
func TestBtrfsEvents(t *testing.T) {
	l := &layout{comms: map[string]string{}, btrfs: testBtrfs}
	id := map[string]uint16{}
	for _, n := range []string{btrfsRead, btrfsDirty} {
		b, err := os.ReadFile(filepath.Join(rawDir, "formats", filepath.FromSlash(n), "format"))
		if err != nil {
			t.Fatal(err)
		}
		if err := l.add(n, string(b)); err != nil {
			t.Fatal(err)
		}
		f, _ := parseFormat(string(b))
		id[n] = uint16(f.id)
	}
	read := func(sdev uint32) []byte {
		p := make([]byte, 40)
		binary.LittleEndian.PutUint16(p, id[btrfsRead])
		binary.LittleEndian.PutUint32(p[4:], 77)
		binary.LittleEndian.PutUint64(p[8:], 257)
		binary.LittleEndian.PutUint32(p[16:], sdev)
		binary.LittleEndian.PutUint64(p[24:], 10)
		binary.LittleEndian.PutUint64(p[32:], 42)
		return p
	}
	dirty := func(bdi string, ino uint64) []byte {
		p := make([]byte, 64)
		binary.LittleEndian.PutUint16(p, id[btrfsDirty])
		binary.LittleEndian.PutUint32(p[4:], 77)
		copy(p[8:], bdi)
		binary.LittleEndian.PutUint64(p[40:], ino)
		return p
	}
	for _, tc := range []struct {
		name string
		p    []byte
		want Event
		ok   bool
	}{
		{"read", read(70), Event{Kind: KindXfsRead, TID: 77, Dev: MkDev(9, 2), Ino: 257, Bytes: 32 * 4096}, true},
		{"read elsewhere", read(5), Event{}, false},
		{"write", dirty("btrfs-3", 258), Event{Kind: KindXfsWrite, TID: 77, Dev: MkDev(9, 1), Ino: 258, Bytes: 4096}, true},
		{"metadata", dirty("btrfs-10", btrfsBtreeIno), Event{Kind: KindXfsMeta, TID: 77, Dev: MkDev(9, 2)}, true},
		{"write elsewhere", dirty("btrfs-1", 258), Event{}, false},
	} {
		if got, ok := l.event(tc.p, 0); got != tc.want || ok != tc.ok {
			t.Errorf("%s: %+v %v", tc.name, got, ok)
		}
	}
}
