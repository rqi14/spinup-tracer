package monitor

import (
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"spinuptracer/internal/attrib"
	"spinuptracer/internal/trace"
)

// ZFS returns the pools on tracked disks, for trace.Config. It adds the mount points of their datasets to dirs, by the device
// number of the dataset, and to mounts those of the pools, by member: see ProcResolver. Reads only /proc.
// ponytail: looked up once, so a dataset made later has no file names until the next start (its programs are still named).
func (m *Monitor) ZFS(dirs, mounts map[uint32]string) []trace.Zpool {
	v, _ := os.ReadFile(m.o.ZFSVersion)
	if !strings.HasPrefix(string(v), "2.4.") { // the probes read its structures, which other versions can have changed
		if len(v) > 0 {
			log.Printf("spinuptracer: files and writers on ZFS are only known for version 2.4, not for %s", strings.TrimSpace(string(v)))
		}
		return nil
	}
	type mnt struct {
		dir string
		dev uint32
	}
	sets := map[string]mnt{} // by dataset
	oct := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	b, _ := os.ReadFile(filepath.Join(m.o.Proc, "self", "mountinfo"))
	for _, l := range strings.Split(string(b), "\n") {
		// 54 46 0:44 / /mnt/disk2 rw,noatime shared:8 - zfs disk2 rw,xattr
		left, right, _ := strings.Cut(l, " - ")
		f, g := strings.Fields(left), strings.Fields(right)
		if len(f) < 5 || len(g) < 2 || g[0] != "zfs" || f[3] != "/" {
			continue
		}
		minor, ok := strings.CutPrefix(f[2], "0:")
		if n, err := strconv.ParseUint(minor, 10, 20); ok && err == nil {
			sets[oct.Replace(g[1])] = mnt{oct.Replace(f[4]), uint32(n)}
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	lag := 5.0 // the default
	if b, err := os.ReadFile("/sys/module/zfs/parameters/zfs_txg_timeout"); err == nil {
		if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && n > 0 {
			lag = float64(n)
		}
	}
	var out []trace.Zpool
	for name, root := range sets {
		if strings.ContainsAny(name, `/"\`) || root.dir != "/mnt/"+name {
			continue
		}
		p := trace.Zpool{Name: name, Dev: root.dev, Sets: map[uint64]uint32{}, Lag: lag + 3}
		for n, d := range m.disks {
			// Unraid calls the disks of a pool tank, tank2, tank3 and allows no digit at the end of a pool's name.
			if n == name || d.typ == "Cache" && strings.TrimRight(n, "0123456789") == name {
				p.Devs = append(p.Devs, d.devs...)
			}
		}
		if len(p.Devs) == 0 {
			continue
		}
		for _, d := range p.Devs {
			mounts[d] = root.dir
		}
		files, _ := filepath.Glob(filepath.Join(m.o.Proc, "spl", "kstat", "zfs", name, "objset-0x*"))
		for _, f := range files {
			id, err := strconv.ParseUint(strings.TrimPrefix(filepath.Base(f), "objset-0x"), 16, 64)
			b, _ := os.ReadFile(f)
			_, s, _ := strings.Cut(string(b), "\ndataset_name")
			s, _, _ = strings.Cut(strings.TrimLeft(s, " "), "\n")
			_, set, _ := strings.Cut(s, " ") // after the type of the value
			if x, ok := sets[strings.TrimLeft(set, " ")]; ok && err == nil {
				p.Sets[id], dirs[x.dev] = x.dev, x.dir
			}
		}
		out = append(out, p)
	}
	return out
}

// zpoolOf returns the ZFS pool that has one of these devices; Dev is 0 if there is none.
func (m *Monitor) zpoolOf(devs ...uint32) trace.Zpool {
	for _, p := range m.o.ZFS {
		for _, d := range p.Devs {
			for _, x := range devs {
				if x == d {
					return p
				}
			}
		}
	}
	return trace.Zpool{}
}

// delayedWrite: what this kernel thread did can be the saving of an earlier change. On ZFS a scrub reads from a kernel thread
// too; only txg_sync looks up where there is room before it writes.
func (m *Monitor) delayedWrite(a attrib.Access) bool {
	return a.Write || a.Proc.Comm == "txg_sync" || m.zpoolOf(a.Dev).Dev == 0
}

// dirtyOf tells under which device number the writes of programs to dev are recorded, and for how many seconds one can be
// what a kernel thread writes now. ZFS starts to save changes after its timeout at the latest, which rarely takes long, so
// what was written before is on the disk, and something else woke it.
func (m *Monitor) dirtyOf(dev uint32) (uint32, float64) {
	lb := m.o.DirtyLookback.Seconds()
	if p := m.zpoolOf(dev); p.Dev != 0 {
		return p.Dev, min(lb, p.Lag)
	}
	return dev, lb
}
