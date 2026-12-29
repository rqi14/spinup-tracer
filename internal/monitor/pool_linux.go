package monitor

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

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
		if err == nil && st.Dev != mnt.Dev {
			return nil
		}
		if err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("%s: %w", d, err)
		}
	}
	return fmt.Errorf("the disk or pool of %s is not mounted", dir)
}
