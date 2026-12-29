package monitor

import (
	"os"
	"path/filepath"
)

// Store keeps the history, state.json in the data directory.
type Store interface {
	Load() ([]byte, error) // nil, nil when there is none yet
	Save([]byte) error
	Corrupt() error // put an unreadable history aside
}

// DirStore is a data directory that this process can reach.
type DirStore string

func (d DirStore) file(name string) string { return filepath.Join(string(d), name) }

func (d DirStore) Load() ([]byte, error) {
	p := d.file("state.json")
	b, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if fi, e := os.Lstat(p); err == nil && e == nil && fi.Mode().Perm()&0o077 != 0 {
		_ = d.Save(b) // written by a version before 2026.12.26b, readable by others
	}
	return b, err
}

func (d DirStore) Corrupt() error {
	return os.Rename(d.file("state.json"), d.file("state.json.corrupt"))
}

// Save writes a new file and renames it.
func (d DirStore) Save(b []byte) error {
	if err := os.MkdirAll(string(d), 0o700); err != nil {
		return err
	}
	tmp := d.file("state.json.tmp")
	// Appdata is often writable by others: never open a file or symlink that is already there.
	if err := os.Remove(tmp); err != nil && !os.IsNotExist(err) {
		return err
	}
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, d.file("state.json"))
}
