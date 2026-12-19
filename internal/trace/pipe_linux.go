//go:build linux

package trace

import (
	"os/exec"
	"syscall"
)

// pipe is a raw non-blocking fd: os.File would register it with the runtime poller and block in Read.
type pipe struct{ fd int }

func openPipe(path string) (pipe, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	return pipe{fd}, err
}

// read returns 0, nil when the pipe is empty (EAGAIN).
func (p pipe) read(b []byte) (int, error) {
	for {
		n, err := syscall.Read(p.fd, b)
		switch err {
		case nil:
			return n, nil
		case syscall.EAGAIN:
			return 0, nil
		case syscall.EINTR:
			continue
		}
		return 0, err
	}
}

func (p pipe) close() { syscall.Close(p.fd) }

func mountTracefs(root string) error {
	return exec.Command("mount", "-t", "tracefs", "nodev", root).Run()
}
