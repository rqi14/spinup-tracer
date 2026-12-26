package monitor

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"spinuptracer/internal/trace"
)

// Btrfs returns the mounted btrfs file systems on tracked disks and where they are mounted. Reads only
// /proc/self/mountinfo and sysfs. Usually empty: array disks are XFS by default.
func (m *Monitor) Btrfs() ([]trace.Btrfs, map[uint32]string) {
	tracked := map[uint32]bool{}
	for _, d := range m.Devs() {
		tracked[d] = true
	}
	mounts := map[uint32]string{}
	var out []trace.Btrfs
	b, _ := os.ReadFile(filepath.Join(m.o.Proc, "self", "mountinfo"))
	for _, l := range strings.Split(string(b), "\n") {
		// 54 46 0:44 / /mnt/disk2 rw,noatime shared:8 - btrfs /dev/md2p1 rw,...
		left, right, ok := strings.Cut(l, " - ")
		f, g := strings.Fields(left), strings.Fields(right)
		if !ok || len(f) < 5 || len(g) < 2 || g[0] != "btrfs" || f[3] != "/" {
			continue
		}
		name := filepath.Base(g[1])
		dev, ok := m.readDev(name)
		if !ok || !tracked[dev] || mounts[dev] != "" {
			continue
		}
		ma, mi, _ := strings.Cut(f[2], ":")
		major, e1 := strconv.ParseUint(ma, 10, 12)
		minor, e2 := strconv.ParseUint(mi, 10, 20)
		dirs, _ := filepath.Glob(filepath.Join(m.o.SysFsBtrfs, "*", "devices", name))
		if e1 != nil || e2 != nil || len(dirs) != 1 {
			continue
		}
		bdi, err := os.Readlink(filepath.Join(filepath.Dir(filepath.Dir(dirs[0])), "bdi"))
		if err != nil {
			continue
		}
		mounts[dev] = f[4]
		out = append(out, trace.Btrfs{Dev: dev, SDev: trace.MkDev(uint32(major), uint32(minor)), BDI: filepath.Base(bdi)})
	}
	return out, mounts
}
