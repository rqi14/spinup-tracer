package main

import (
	"errors"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"spinuptracer/internal/attrib"
	"spinuptracer/internal/helper"
	"spinuptracer/internal/monitor"
	"spinuptracer/internal/trace"
)

const dockerSock = "/var/run/docker.sock"

// helperMain is the process that keeps root: it starts the worker, does the few things in helper.Work for it, and
// cleans up when it is gone. It does not look at trace events, the history or requests from the web page.
func helperMain() int {
	sig := make(chan os.Signal, 2)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)

	dir := dataDir(os.Getenv("ST_DATA"))
	os.Setenv("ST_DATA", dir)
	if monitor.ValidateDataDir(dir) != nil {
		dir = "" // the worker finds the same and shows it
	}
	store := monitor.DirStore(dir)
	noDir := errors.New("no data directory")
	ops := attrib.NewProcResolver("/proc", dockerSock).LocalOps()
	work := &helper.Work{
		OpenFile: ops.OpenFile, ReadDir: ops.ReadDir, SSHAddr: ops.SSHAddr, DockerNames: ops.DockerNames,
		SmbStatus: func() (string, error) { b, err := attrib.RunSmbStatus(); return string(b), err },
		ProcIO:    func() [][3]int64 { return monitor.ReadProcIO("/proc") },
		Cron:      func() []string { return monitor.ReadCron(monitor.CronFiles) },
		Load: func() ([]byte, error) {
			if dir == "" {
				return nil, noDir
			}
			return store.Load()
		},
		Save: func(b []byte) error {
			if dir == "" {
				return noDir
			}
			return store.Save(b)
		},
		Corrupt: func() error {
			if dir == "" {
				return noDir
			}
			return store.Corrupt()
		},
	}

	if err := trace.Mount(); err != nil {
		log.Printf("spinuptracer: %v", err) // the worker goes on without
	}
	cmd, conn, err := startWorker()
	if err != nil {
		log.Printf("spinuptracer: starting the worker: %v", err)
		return 1
	}
	served := make(chan struct{})
	go func() {
		defer close(served)
		if err := helper.Serve(conn, work); err != nil {
			log.Printf("spinuptracer: helper: %v", err)
			_ = cmd.Process.Kill() // it sent nonsense
		}
	}()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var stop syscall.Signal
	var again *time.Ticker
	var tick, late <-chan time.Time
	for {
		select {
		case s := <-sig:
			stop = s.(syscall.Signal)
			_ = cmd.Process.Signal(stop)
			if late == nil {
				late = time.After(8 * time.Second) // the rc script waits 10
				again = time.NewTicker(500 * time.Millisecond)
				tick = again.C
			}
			continue
		case <-tick: // it is process 1 of its own, which misses a signal that comes before it listens
			_ = cmd.Process.Signal(stop)
			continue
		case <-late:
			log.Print("spinuptracer: the worker does not stop, killing it")
			_ = cmd.Process.Kill()
			continue
		case err = <-done:
		}
		break
	}
	select { // a save that is still being written
	case <-served:
	case <-time.After(3 * time.Second):
	}
	os.Remove(sockPath())
	for _, i := range []string{instance(), scriptInstance()} {
		if e := trace.Remove(trace.Dir(i)); e != nil {
			log.Printf("spinuptracer: removing the trace instance: %v", e)
		}
	}
	if err != nil {
		var x *exec.ExitError
		if !errors.As(err, &x) || x.ExitCode() != 1 { // 1: it said why
			log.Printf("spinuptracer: the worker ended: %v", err)
		}
		return 1
	}
	return 0
}
