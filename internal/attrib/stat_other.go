//go:build !linux

package attrib

import "os"

// Path lookup needs Linux stat fields; elsewhere it finds nothing (tests override this).
var devInoOf = func(os.FileInfo) (uint32, uint64, bool) { return 0, 0, false }
