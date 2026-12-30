package monitor

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"spinuptracer/internal/helper"
)

// Store keeps the history, state.json in the data directory.
type Store interface {
	Load() ([]byte, error) // nil, nil when there is none yet
	Save([]byte) error
	Corrupt() error // put an unreadable history aside
}

// DirStore is a data directory that this process can reach. Others can often write to appdata, so nothing in it is
// trusted: everything goes through the opened directory, which must not be a link.
type DirStore string

func (d DirStore) open() (*os.Root, error) {
	real, err := filepath.EvalSymlinks(string(d))
	if err != nil {
		return nil, err
	}
	if err := ValidateDataDir(real); err != nil {
		return nil, err
	}
	li, err := os.Lstat(string(d))
	if err != nil {
		return nil, err
	}
	r, err := os.OpenRoot(string(d))
	if err != nil {
		return nil, err
	}
	if fi, err := r.Stat("."); err != nil || !os.SameFile(li, fi) {
		r.Close()
		return nil, fmt.Errorf("%s is a link; set the data directory to %s", string(d), real)
	}
	return r, nil
}

const stateName = "state.json"

func (d DirStore) Load() ([]byte, error) {
	if err := poolMounted(string(d)); err != nil {
		return nil, err
	}
	r, err := d.open()
	if os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	defer r.Close()
	li, err := r.Lstat(stateName)
	if os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	bad := errors.New(stateName + " is not a file of a usual size")
	if !li.Mode().IsRegular() || li.Size() > helper.MaxState {
		return nil, bad
	}
	f, err := r.OpenFile(stateName, os.O_RDONLY|syscall.O_NONBLOCK, 0) // a pipe is not waited for
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil || !os.SameFile(li, fi) { // exchanged in between
		return nil, bad
	}
	b, err := io.ReadAll(io.LimitReader(f, helper.MaxState+1))
	if err == nil && len(b) > helper.MaxState {
		err = bad
	}
	if err == nil && li.Mode().Perm()&0o077 != 0 {
		_ = f.Chmod(0o600) // written by a version before 2026.12.26b, readable by others
	}
	return b, err
}

func (d DirStore) Corrupt() error {
	r, err := d.open()
	if err != nil {
		return err
	}
	defer r.Close()
	return r.Rename(stateName, stateName+".corrupt")
}

func (d DirStore) Save(b []byte) error { return d.write(stateName, b, false) }

// write makes a new file and renames it. keep: a file that has the name already becomes name.old.
func (d DirStore) write(name string, b []byte, keep bool) error {
	if err := poolMounted(string(d)); err != nil {
		return err
	}
	if err := os.MkdirAll(string(d), 0o700); err != nil {
		return err
	}
	r, err := d.open()
	if err != nil {
		return err
	}
	defer r.Close()
	tmp := name + ".tmp"
	// Never open a file or link that is already there.
	if err := r.Remove(tmp); err != nil && !os.IsNotExist(err) {
		return err
	}
	f, err := r.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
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
	if err == nil && keep {
		if err = r.Rename(name, name+".old"); os.IsNotExist(err) {
			err = nil
		}
	}
	if err == nil {
		err = r.Rename(tmp, name)
	}
	if err == nil {
		if f, e := r.Open("."); e == nil { // a new name lasts through a power failure only with this; not every file system can
			_ = f.Sync()
			f.Close()
		}
	}
	if err != nil {
		_ = r.Remove(tmp)
	}
	return err
}
