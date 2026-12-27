package monitor

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDefaultDataDir(t *testing.T) {
	d := t.TempDir()
	ini, cfg := filepath.Join(d, "disks.ini"), filepath.Join(d, "appdata.cfg")
	pool := func(name, rot, status string) string {
		return "[\"" + name + "\"]\nname=\"" + name + "\"\ntype=\"Cache\"\nrotational=\"" + rot + "\"\nfsStatus=\"" + status + "\"\n"
	}
	os.WriteFile(ini, []byte(pool("cache", "0", "Mounted")+pool("hdd", "1", "Mounted")+pool("off", "0", "-")+pool("ssd", "0", "Mounted")), 0o644)
	const c, s = "/mnt/cache/appdata/spinuptracer", "/mnt/ssd/appdata/spinuptracer"
	for _, x := range []struct{ name, cfg, dir, old string }{
		{"issue 3", "shareUseCache=\"only\"\r\nshareCachePool=\"ssd\"\r\n", s, c},
		{"prefer", "shareUseCache=\"prefer\"\nshareCachePool=\"ssd\"\n", s, c},
		{"first pool", "shareUseCache=\"only\"\nshareCachePool=\"cache\"\n", c, ""},
		{"no pool named", "shareUseCache=\"only\"\nshareCachePool=\"\"\n", c, ""},
		{"on the array", "shareUseCache=\"no\"\nshareCachePool=\"ssd\"\n", c, ""},
		{"hard disk pool", "shareUseCache=\"only\"\nshareCachePool=\"hdd\"\n", "", c},
		{"unmounted pool", "shareUseCache=\"only\"\nshareCachePool=\"off\"\n", "", c},
		{"no settings", "", c, ""},
	} {
		os.Remove(cfg)
		if x.cfg != "" {
			os.WriteFile(cfg, []byte(x.cfg), 0o644)
		}
		if dir, old := DefaultDataDir(ini, cfg); dir != x.dir || old != x.old {
			t.Errorf("%s: %q, %q", x.name, dir, old)
		}
	}
	if dir, _ := DefaultDataDir(filepath.Join(d, "none"), cfg); dir != "" {
		t.Errorf("without disks.ini: %q", dir)
	}
}

func TestMoveDataDir(t *testing.T) {
	setup := func() (root, old, dir string) {
		root = t.TempDir()
		old, dir = filepath.Join(root, "cache", "appdata", "spinuptracer"), filepath.Join(root, "ssd", "appdata", "spinuptracer")
		os.MkdirAll(old, 0o755)
		os.WriteFile(filepath.Join(old, "state.json"), []byte("stray"), 0o600)
		return
	}
	is := func(p, want string) {
		t.Helper()
		if b, _ := os.ReadFile(p); string(b) != want {
			t.Errorf("%s = %q, want %q", filepath.Base(p), b, want)
		}
	}
	root, old, dir := setup()
	MoveDataDir(old, dir)
	is(filepath.Join(dir, "state.json"), "stray")
	if _, err := os.Stat(filepath.Join(root, "cache", "appdata")); !os.IsNotExist(err) {
		t.Error("the empty appdata folder should be gone")
	}
	MoveDataDir(old, dir) // nothing left to do
	is(filepath.Join(dir, "state.json"), "stray")

	// Somebody else's data stays, and so does the folder it is in.
	root, old, dir = setup()
	os.WriteFile(filepath.Join(root, "cache", "appdata", "other"), []byte("x"), 0o600)
	MoveDataDir(old, dir)
	is(filepath.Join(root, "cache", "appdata", "other"), "x")

	// Both places have a history: the newer wins, the older is kept.
	for _, age := range []time.Duration{-time.Hour, time.Hour} {
		_, old, dir = setup()
		os.MkdirAll(dir, 0o755)
		f := filepath.Join(dir, "state.json")
		os.WriteFile(f, []byte("mine"), 0o600)
		os.Chtimes(f, time.Now().Add(age), time.Now().Add(age))
		MoveDataDir(old, dir)
		if age < 0 {
			is(f, "stray")
			is(f+".old", "mine")
		} else {
			is(f, "mine")
			is(f+".old", "stray")
		}
	}
}
