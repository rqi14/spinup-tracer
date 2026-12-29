package attrib

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestCachedInode(t *testing.T) {
	d := t.TempDir()
	f := filepath.Join(d, "a")
	if err := os.WriteFile(f, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var st syscall.Stat_t
	if err := syscall.Stat(f, &st); err != nil {
		t.Fatal(err)
	}
	if got := cachedInode(f); got != st.Ino {
		t.Errorf("got %d, want %d", got, st.Ino)
	}
	if err := os.Symlink(f, f+"l"); err != nil {
		t.Fatal(err)
	}
	if got := cachedInode(filepath.Join(d, "none")); got != 0 {
		t.Errorf("missing file: %d", got)
	}
	if got := cachedInode(f + "l"); got == st.Ino {
		t.Error("followed a link")
	}
}
