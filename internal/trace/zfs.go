package trace

import "strings"

// Experimental. ZFS has no tracepoints in the modules that servers ship, and its file system hides the disk behind it.
// What was measured with OpenZFS 2.4 (see DESIGN.md):
//
//   - The first read of an idle disk is queued by the thread that asked for the file, not by a thread of ZFS, so the block
//     event names the program already. A read that memory (the ARC) answers gets nowhere near a disk and has no block event.
//   - zio_read runs in that thread right before, only after the ARC did not have the block, and knows the file.
//   - Writes reach the disk seconds later from threads of ZFS. Every change commits a transaction in the program's thread.
//
// The probes read structures of the zfs module at fixed offsets, so they are only set for the version these were checked with,
// see Monitor.ZFS.
const (
	zfsReadEvent  = "/zfs_read"
	zfsWriteEvent = "/zfs_write"
	zfsTxEvent    = "/zfs_tx"
	zfsGap        = 1.0 // seconds between zio_read and the block event it is for
)

var zfsProbes = map[string]string{
	// zio_read(pio, spa, bp, data, size, done, private, priority, flags, bookmark): a spa begins with the name of the pool, a
	// bookmark with the numbers of the dataset and the object, which is the inode number.
	zfsReadEvent: "zfs:zio_read pool=+0(%si):string ds=+0(+32(%sp)):u64 obj=+8(+32(%sp)):u64",
	// zfs_log_write(zilog, tx, txtype, zp, off, resid, ...), also called when nothing is logged. tx_pool->dp_spa,
	// tx_objset->os_dsl_dataset->ds_object, zp->z_id. ds_object comes after a lock, so its offset depends on the kernel.
	zfsWriteEvent: "zfs:zfs_log_write pool=+0(+0(+40(%si))):string ds=+328(+0(+24(%si))):u64 obj=+0(%cx):u64 n=%r9:u64",
	// dmu_tx_commit(tx): any change, such as a file that was created, renamed or removed.
	zfsTxEvent: "zfs:dmu_tx_commit pool=+0(+0(+40(%di))):string",
}

// Zpool is an imported pool on tracked disks.
type Zpool struct {
	Name string
	Dev  uint32            // the (anonymous) device number of its root dataset; stands for the pool in events about writes
	Devs []uint32          // the block devices of its members
	Sets map[uint64]uint32 // mounted datasets: number inside the pool -> device number
	Lag  float64           // seconds after which a change has reached the disks
}

// zfsFilter drops other pools, and the threads that write out what others changed or that check the pool, in the kernel.
func zfsFilter(pools []Zpool) string {
	var p []string
	for _, z := range pools {
		p = append(p, `pool == "`+z.Name+`"`)
	}
	return "(" + strings.Join(p, " || ") + `) && comm != "txg_sync" && comm != "dsl_scan_iss"`
}

func (l *layout) zfsEvent(d *evDef, p []byte, e Event) (Event, bool) {
	name, ok := dataLoc(p, d.fname)
	if !ok {
		return Event{}, false
	}
	for _, z := range l.zfs {
		if z.Name != string(name) {
			continue
		}
		e.Dev = z.Dev
		if d.conn >= 0 {
			if e.FS = z.Sets[le.Uint64(p[d.conn:])]; e.FS != 0 {
				e.Ino = le.Uint64(p[d.ino:])
			}
		}
		if d.count >= 0 {
			e.Bytes = int64(le.Uint64(p[d.count:]))
		}
		return e, true
	}
	return Event{}, false
}

// zfsReads puts the file into the block event that follows in the same thread.
type zfsReads struct {
	pool map[uint32]uint32 // member -> Zpool.Dev
	last map[int]Event     // by thread
}

func newZfsReads(pools []Zpool) *zfsReads {
	z := &zfsReads{map[uint32]uint32{}, map[int]Event{}}
	for _, p := range pools {
		for _, d := range p.Devs {
			z.pool[d] = p.Dev
		}
	}
	return z
}

// fix reports whether the event is one to deliver.
func (z *zfsReads) fix(e *Event) bool {
	switch e.Kind {
	case KindFuseEnd, KindExec: // the thread goes on with something else
		delete(z.last, e.TID)
	case KindFork: // a number that is used again
		delete(z.last, e.ChildPID)
	case kindZfsRead:
		if len(z.last) >= maxQueue {
			clear(z.last)
		}
		z.last[e.TID] = *e
		return false
	case KindBlock:
		// The entry stays: one read of a RAIDZ takes several disks.
		if r, ok := z.last[e.TID]; ok && !e.Write && r.Dev == z.pool[e.Dev] && e.T >= r.T && e.T-r.T <= zfsGap {
			e.Ino, e.FS = r.Ino, r.FS
		}
	}
	return true
}
