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

// read returns 0, nil when the pipe is empty (EAGAIN) or its CPU is switched off (ENODEV).
func (p pipe) read(b []byte) (int, error) {
	for {
		n, err := syscall.Read(p.fd, b)
		switch err {
		case nil:
			return n, nil
		case syscall.EAGAIN, syscall.ENODEV:
			return 0, nil
		case syscall.EINTR:
			continue
		}
		return 0, err
	}
}

// watchPipes signals when any pipe is filled to buffer_percent, then waits for rearm. It lives as long as the process.
func watchPipes(pipes []pipe, rearm <-chan struct{}) chan struct{} {
	ep, err := syscall.EpollCreate1(syscall.EPOLL_CLOEXEC)
	if err != nil {
		return nil
	}
	for _, p := range pipes {
		if err := syscall.EpollCtl(ep, syscall.EPOLL_CTL_ADD, p.fd, &syscall.EpollEvent{Events: syscall.EPOLLIN, Fd: int32(p.fd)}); err != nil {
			syscall.Close(ep)
			return nil // e.g. the plain files of the tests
		}
	}
	ch := make(chan struct{})
	go func() {
		evs := make([]syscall.EpollEvent, 1)
		for {
			n, err := syscall.EpollWait(ep, evs, -1)
			if err == syscall.EINTR {
				continue
			} else if err != nil || n == 0 {
				return
			}
			if evs[0].Events&syscall.EPOLLERR != 0 { // its CPU is switched off, and it would report that without end; the ticker still reads it
				_ = syscall.EpollCtl(ep, syscall.EPOLL_CTL_DEL, int(evs[0].Fd), nil)
				continue
			}
			ch <- struct{}{}
			<-rearm
		}
	}()
	return ch
}

func (p pipe) close() { syscall.Close(p.fd) }

func mountTracefs(root string) error {
	return exec.Command("mount", "-t", "tracefs", "nodev", root).Run()
}
