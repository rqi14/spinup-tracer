package main

import (
	"errors"
	"log"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"spinuptracer/internal/appconf"
	"spinuptracer/internal/attrib"
	"spinuptracer/internal/helper"
	"spinuptracer/internal/monitor"
	"spinuptracer/internal/trace"
)

const dockerSock = "/var/run/docker.sock"

// openAPI opens the port on which the worker answers dashboards on the network. nil without an error: switched off.
func openAPI(port, key string) (*os.File, error) {
	if port == "" {
		return nil, nil
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1024 || n > 65535 {
		return nil, errors.New("the port must be 1024 to 65535")
	}
	if len(key) < 16 || len(key) > 128 || strings.Trim(key, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_") != "" {
		return nil, errors.New("the key must be 16 to 128 letters, digits, - or _")
	}
	ln, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return nil, err
	}
	defer ln.Close()
	return ln.(*net.TCPListener).File()
}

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
	res := attrib.NewProcResolver("/proc", dockerSock)
	ops := res.LocalOps()
	work := &helper.Work{
		OpenFile: ops.OpenFile, Inodes: ops.Inodes, ReadDir: ops.ReadDir, SSHAddr: ops.SSHAddr, DockerNames: ops.DockerNames,
		SmbStatus: func() (string, error) { b, err := attrib.RunSmbStatus(); return string(b), err },
		ProcIO:    func() [][3]int64 { return monitor.ReadProcIO("/proc") },
		Cron:      func() []string { return monitor.ReadCron(monitor.CronFiles) },
		Apps: func() (map[string][]appconf.Task, error) {
			if os.Getenv("ST_APPS") == "" {
				return nil, errors.New("not allowed in the settings")
			}
			list, err := res.Containers()
			if err != nil {
				return nil, err
			}
			return appconf.Read(list, monitor.SSDPools("/var/local/emhttp/disks.ini")), nil
		},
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
	api, err := openAPI(os.Getenv("ST_API_PORT"), os.Getenv("ST_API_KEY"))
	os.Setenv("ST_API_ERROR", "")
	if err != nil {
		log.Printf("spinuptracer: the API for dashboards is off: %v", err)
		os.Setenv("ST_API_ERROR", err.Error())
	}
	if api == nil {
		os.Setenv("ST_API_PORT", "")
	}
	cmd, conn, err := startWorker(api)
	if api != nil {
		api.Close() // the worker has it
	}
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
				late = time.After(6 * time.Second) // the rc script waits 10; 3 more for the save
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
	if e := trace.Remove(trace.Dir(instance())); e != nil {
		log.Printf("spinuptracer: removing the trace instance: %v", e)
	}
	select { // a save that is still being written
	case <-served:
	case <-time.After(3 * time.Second):
	}
	os.Remove(sockPath())
	if err != nil {
		var x *exec.ExitError
		if !errors.As(err, &x) || x.ExitCode() != 1 { // 1: it said why
			log.Printf("spinuptracer: the worker ended: %v", err)
		}
		return 1
	}
	return 0
}
