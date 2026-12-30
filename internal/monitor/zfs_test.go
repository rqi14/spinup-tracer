package monitor

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"spinuptracer/internal/attrib"
	"spinuptracer/internal/trace"
)

const zfsIni = `["disk1"]
idx="1"
name="disk1"
device="sdb"
rotational="1"
spundown="0"
type="Data"
deviceSb="md1p1"
["tank"]
name="tank"
device="sdc"
rotational="1"
spundown="0"
type="Cache"
["tank2"]
name="tank2"
device="sdd"
rotational="1"
spundown="0"
type="Cache"
["other"]
name="other"
device="sde"
rotational="1"
spundown="0"
type="Cache"
`

func TestZfs(t *testing.T) {
	proc, sys := t.TempDir(), t.TempDir()
	write := func(p, s string) {
		must(t, os.MkdirAll(filepath.Dir(p), 0o755))
		must(t, os.WriteFile(p, []byte(s), 0o644))
	}
	ini := filepath.Join(t.TempDir(), "disks.ini")
	write(ini, zfsIni)
	for n, d := range map[string]string{"md1p1": "9:1", "sdc": "8:32", "sdd": "8:48", "sde": "8:64"} {
		write(filepath.Join(sys, n, "dev"), d+"\n")
	}
	write(filepath.Join(proc, "self", "mountinfo"), `284 30 0:45 / /mnt/disk1 rw,noatime shared:105 - zfs disk1 rw,xattr
321 30 0:48 / /mnt/tank rw,noatime shared:143 - zfs tank rw,xattr
341 321 0:50 / /mnt/tank/my\040share rw,noatime shared:151 - zfs tank/my\040share rw,xattr
350 30 0:60 / /mnt/ssd rw,noatime shared:152 - zfs ssd rw,xattr
351 30 8:64 / /mnt/other rw,noatime shared:152 - xfs /dev/sde1 rw
`)
	for f, s := range map[string]string{"disk1/objset-0x36": "disk1", "tank/objset-0x36": "tank", "tank/objset-0x89": "tank/my share", "tank/objset-0x90": "tank/not mounted"} {
		write(filepath.Join(proc, "spl", "kstat", "zfs", filepath.FromSlash(f)), "30 1 0x01 7 2160 5 9\nname                            type data\ndataset_name                    7    "+s+"\nwrites                          4    1\n")
	}
	ver := filepath.Join(proc, "version")
	write(ver, "2.3.3-1\n")
	o := Options{DisksIni: ini, SysClassBlock: sys, Proc: proc, Defer: -1, ZFSVersion: ver}
	if x := New(o); x.Discover() != nil || x.ZFS(nil, nil) != nil {
		t.Error("probes for a version they were not checked with")
	}
	write(ver, "2.4.4-1\n")
	first := New(o)
	must(t, first.Discover())
	dirs, mounts := map[uint32]string{}, map[uint32]string{}
	pools := first.ZFS(dirs, mounts)
	slices.SortFunc(pools, func(a, b trace.Zpool) int { return int(a.Dev) - int(b.Dev) })
	for i := range pools {
		slices.Sort(pools[i].Devs)
	}
	want := []trace.Zpool{
		{Name: "disk1", Dev: 45, Devs: []uint32{dev(9, 1)}, Sets: map[uint64]uint32{0x36: 45}, Lag: 8},
		{Name: "tank", Dev: 48, Devs: []uint32{dev(8, 32), dev(8, 48)}, Sets: map[uint64]uint32{0x36: 48, 0x89: 50}, Lag: 8}}
	if fmt.Sprint(pools) != fmt.Sprint(want) || dirs[50] != "/mnt/tank/my share" || mounts[dev(8, 48)] != "/mnt/tank" || len(mounts) != 3 {
		t.Fatalf("got %+v\nwant %+v\n%v %v", pools, want, dirs, mounts)
	}

	// A program writes to the pool. Seconds later the kernel writes to both members, whichever sleeps.
	c := &clk{1_000_000}
	o.ZFS, o.Clock = pools, c.now
	m := New(o)
	must(t, m.Discover())
	state := func(s string) map[string]string {
		return map[string]string{"disk1": s, "tank": s, "tank2": s, "other": s}
	}
	m.Observe(nil, state("asleep"))
	c.t += 100
	m.Observe(nil, state("asleep"))
	if !m.WriteWakes(48) {
		t.Error("a write to the pool wakes its disks")
	}
	kernel := attrib.Proc{PID: 9, Comm: "z_wr_iss", Kernel: true}
	stale := attrib.Access{T: c.t, Dev: 48, Write: true, Via: "direct", Proc: attrib.Proc{PID: 1, Comm: "early"}}
	m.OnAccess(stale) // written out long before
	stale.T, stale.Proc = c.t+20, attrib.Proc{PID: 2, Comm: "culprit"}
	m.OnAccess(stale)
	for _, d := range []uint32{dev(8, 32), dev(8, 48)} {
		m.OnAccess(attrib.Access{T: c.t + 24, Dev: d, Disk: true, Write: true, Via: "kernel", Proc: kernel})
	}
	c.t += 25
	for _, n := range []string{"tank", "tank2"} {
		if at := m.attribute(m.disks[n], c.t, 0, true); len(at.Dirtiers) != 1 || at.Dirtiers[0].Proc != "culprit" {
			t.Errorf("%s: %+v", n, at.Dirtiers)
		}
	}

	// The first block of a cold file belongs to an object without a name.
	p := attrib.Proc{PID: 3, Comm: "cat"}
	m.OnAccess(attrib.Access{T: c.t + 100, Dev: dev(9, 1), Disk: true, Via: "direct", Proc: p, FS: 45, Ino: 34})
	m.OnAccess(attrib.Access{T: c.t + 101, Dev: dev(9, 1), Disk: true, Via: "direct", Proc: p, FS: 45, Ino: 2, Path: "/mnt/disk1/a"})
	if at := m.attribute(m.disks["disk1"], c.t+102, 0, true); at.Trigger.Path != "" || at.Trigger.Ino != 34 || !strings.Contains(summarize(at, false), "read inode 0x22, then /mnt/disk1/a") {
		t.Errorf("%+v %s", at.Trigger, summarize(at, false))
	}

	// A scrub reads from a kernel thread: a program that changed something shortly before did not cause that.
	m.OnAccess(attrib.Access{T: c.t + 200, Dev: 48, Write: true, Meta: true, Via: "direct", Proc: attrib.Proc{PID: 8, Comm: "updater"}})
	for comm, want := range map[string]int{"dsl_scan_iss": 0, "txg_sync": 1} {
		m.acc = m.acc[:len(m.acc):len(m.acc)]
		n := len(m.acc)
		m.OnAccess(attrib.Access{T: c.t + 202, Dev: dev(8, 32), Disk: true, Via: "kernel", Proc: attrib.Proc{PID: 9, Comm: comm, Kernel: true}})
		if at := m.attribute(m.disks["tank"], c.t+203, c.t+150, true); len(at.Dirtiers) != want {
			t.Errorf("%s: %+v", comm, at.Dirtiers)
		}
		m.acc = m.acc[:n]
	}
}
