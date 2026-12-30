package attrib

import (
	"path"
	"strings"
)

// maxOpens is how many of the files opened last are remembered until somebody asks for a name.
const maxOpens = 512

// maxInoAsks per second: a program that goes through many files makes one request for each.
const maxInoAsks = 50

type inoKey struct {
	dir string // where the disk is mounted
	ino uint64
}

// SetDirs tells where the tracked devices are mounted. Call it before use.
func (r *ProcResolver) SetDirs(m map[uint32]string) { r.diskDirs = m }

// NoteOpen remembers the path of a file on a tracked disk that a program (for a user share: shfs) opened. The disk events
// that follow carry its inode number only, and by the time they are read the file is often closed again.
func (r *ProcResolver) NoteOpen(p string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.opens) >= 2*maxOpens {
		r.opens = append(r.opens[:0], r.opens[maxOpens:]...)
	}
	r.opens = append(r.opens, p)
}

// openedPath names an inode if it is that of a file opened lately. The numbers of all noted paths are asked for together,
// and only now: while the disks are awake nobody wants to know.
func (r *ProcResolver) openedPath(dev uint32, ino uint64) string {
	dir := r.diskDirs[dev]
	if dir == "" {
		return ""
	}
	r.mu.Lock()
	var ask []string
	if len(r.opens) > 0 && r.inoAsks.take(r.now(), maxInoAsks) {
		ask, r.opens = r.opens[max(0, len(r.opens)-maxOpens):], nil
	}
	r.mu.Unlock()
	var got []uint64
	if len(ask) > 0 {
		got = r.ops.Inodes(ask)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	if len(r.inos)+len(got) > mapCap {
		clear(r.inos)
	}
	if len(got) == len(ask) {
		for i, p := range ask {
			best := "" // a ZFS dataset can be mounted inside another one, and each has its own inode numbers
			for _, d := range r.diskDirs {
				if len(d) > len(best) && strings.HasPrefix(p, d+"/") {
					best = d
				}
			}
			if got[i] != 0 && best != "" {
				r.inos[inoKey{best, got[i]}] = pathEnt{p, now.Add(pathTTL)}
			}
		}
	}
	if e, ok := r.inos[inoKey{dir, ino}]; ok && now.Before(e.exp) {
		return e.path
	}
	return ""
}

// inodes is Ops.Inodes. The paths come from the process without root: only plain ones, and not too many.
func inodes(paths []string) []uint64 {
	out := make([]uint64, len(paths))
	for i, p := range paths[:min(len(paths), maxOpens)] {
		if strings.HasPrefix(p, "/mnt/") && path.Clean(p) == p && !strings.ContainsRune(p, 0) {
			out[i] = cachedInode(p)
		}
	}
	return out
}
