//go:build !linux

package trace

import (
	"errors"
	"io"
	"os"
)

// Non-Linux builds exist only so the package and its tests compile on the dev machine; the pipe is a
// plain file in the fake tracefs tree used by tests.
type pipe struct{ f *os.File }

func openPipe(path string) (pipe, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) { // fake trees may not have created it yet
		if err = os.WriteFile(path, nil, 0o644); err == nil {
			f, err = os.Open(path)
		}
	}
	return pipe{f}, err
}

func (p pipe) read(b []byte) (int, error) {
	n, err := p.f.Read(b)
	if err == io.EOF {
		err = nil
	}
	return n, err
}

func (p pipe) close() { p.f.Close() }

func mountTracefs(string) error { return errors.New("tracefs needs Linux") }
