package monitor

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const tmpfs, ramfs = 0x01021994, 0x858458f6

// poolMounted refuses a directory below /mnt whose pool is not mounted: it would be created in memory, and the history
// on the pool replaced by a new one later.
func poolMounted(dir string) error {
	dir = filepath.Clean(dir)
	if !strings.HasPrefix(dir, "/mnt/") {
		return nil
	}
	var mnt, st syscall.Stat_t
	if syscall.Stat("/mnt", &mnt) != nil {
		return nil
	}
	for d := dir; d != "/mnt"; d = filepath.Dir(d) {
		err := syscall.Stat(d, &st)
		if err == nil { // the closest folder that exists
			var fs syscall.Statfs_t
			if st.Dev != mnt.Dev && syscall.Statfs(d, &fs) == nil && fs.Type != tmpfs && fs.Type != ramfs {
				return nil
			}
			break
		}
		if err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("%s: %w", d, err)
		}
	}
	return fmt.Errorf("the disk or pool of %s is not mounted", dir)
}
