package monitor

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"spinuptracer/internal/trace"
)

func TestBtrfsDiscovery(t *testing.T) {
	proc, sys, fs := t.TempDir(), t.TempDir(), t.TempDir()
	write := func(p, s string) {
		must(t, os.MkdirAll(filepath.Dir(p), 0o755))
		must(t, os.WriteFile(p, []byte(s), 0o644))
	}
	ini := filepath.Join(t.TempDir(), "disks.ini")
	write(ini, iniFixture)
	for n, d := range map[string]string{"md1p1": "9:1", "md2p1": "9:2", "nvme0n1p1": "259:3"} {
		write(filepath.Join(sys, n, "dev"), d+"\n")
	}
	write(filepath.Join(proc, "self", "mountinfo"), `51 46 9:1 / /mnt/disk1 rw,noatime shared:6 - xfs /dev/md1p1 rw
52 46 0:43 / /mnt/disk2 rw,noatime shared:7 - btrfs /dev/md2p1 rw,subvol=/
54 46 0:44 / /mnt/cache rw,noatime shared:8 - btrfs /dev/nvme0n1p1 rw,subvol=/
99 46 0:43 /sub /var/x rw - btrfs /dev/md2p1 rw,subvol=/sub
`)
	for i, n := range []string{"md2p1", "nvme0n1p1"} {
		u := filepath.Join(fs, fmt.Sprint("uuid", i))
		must(t, os.MkdirAll(filepath.Join(u, "devices", n), 0o755))
		if err := os.Symlink(fmt.Sprint("../../../devices/virtual/bdi/btrfs-", i+4), filepath.Join(u, "bdi")); err != nil {
			t.Skip("symlinks unavailable:", err)
		}
	}
	m := New(Options{DisksIni: ini, SysClassBlock: sys, SysFsBtrfs: fs, Proc: proc})
	must(t, m.Discover())
	got, mounts := m.Btrfs()
	want := []trace.Btrfs{{Dev: trace.MkDev(9, 2), SDev: 43, BDI: "btrfs-4"}} // the array disk only, not the SSD pool
	if fmt.Sprint(got) != fmt.Sprint(want) || len(mounts) != 1 || mounts[trace.MkDev(9, 2)] != "/mnt/disk2" {
		t.Errorf("got %+v %v", got, mounts)
	}
}
