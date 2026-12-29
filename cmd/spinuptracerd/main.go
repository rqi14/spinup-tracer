// spinuptracerd records when spinning disks wake up and which process woke them. See DESIGN.md.
package main

import (
	"context"
	"errors"
	"log"
	"net"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"strconv"
	"syscall"
	"time"

	"spinuptracer/internal/attrib"
	"spinuptracer/internal/helper"
	"spinuptracer/internal/httpd"
	"spinuptracer/internal/monitor"
	"spinuptracer/internal/trace"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func sockPath() string       { return env("ST_SOCKET", "/var/run/spinuptracer.sock") }
func instance() string       { return env("ST_INSTANCE", "spinuptracerd") }
func scriptInstance() string { return instance() + "-scripts" }

// The program runs as two processes, see internal/helper: the one that is started keeps root and does very little, and
// starts the other, which does the work without root.
func main() {
	runtime.GOMAXPROCS(1)   // one P: no idle-P spinning, no parallel GC workers; the load is a few events a second
	debug.SetGCPercent(100) // 400 let the process grow to ~190 MB under load (measured); a normal target costs little CPU
	if len(os.Args) > 1 && os.Args[1] == "worker" {
		workerMain()
		return
	}
	os.Exit(helperMain())
}

func workerMain() {
	var isolation string // why something of root is left
	keeps := func(err error) {
		if err != nil && isolation == "" {
			isolation = err.Error()
			log.Printf("spinuptracer: running with less isolation: %v", err)
		}
	}
	mountErr := ownMounts()
	_ = os.WriteFile("/proc/self/comm", []byte("spinuptracerd"), 0) // it would show up as "exe"

	hc := helper.NewClient(helperConn(), func(err error) {
		log.Fatalf("spinuptracer: the helper process is gone (%v), stopping", err)
	})

	// While there still is root: everything that has to be opened with it.
	first := monitor.New(monitor.Options{Store: hc}) // only for the list of disks; the history is read without root
	if err := first.Discover(); err != nil {
		log.Fatalf("spinuptracer: reading the disk list: %v", err)
	}
	btrfs, mounts := first.Btrfs()

	// Tracing is optional at runtime: without it the daemon still records sleep/wake state.
	var sess *trace.Session
	var err error
	if devs := first.Devs(); len(devs) == 0 {
		log.Print("spinuptracer: no tracked device numbers; state tracking only")
	} else if s, err := trace.Open(trace.Config{Devs: devs, Btrfs: btrfs, Instance: instance()}); err != nil {
		log.Printf("spinuptracer: tracing unavailable, state tracking only: %v", err)
	} else {
		sess = s
		log.Printf("spinuptracer: tracing %d devices, events: %v", len(devs), sess.Active())
	}
	var scripts *trace.Session
	if sess != nil {
		if scripts, err = trace.Open(trace.Config{Scripts: true, Instance: scriptInstance()}); err != nil {
			log.Printf("spinuptracer: short scripts may stay unnamed: %v", err)
		}
	}
	traceOK, lag := sess != nil, 0.0
	if sess != nil {
		if d, err := sess.SelfTest(); err != nil {
			log.Printf("spinuptracer: trace self-test failed: %v", err)
			traceOK = false
		} else {
			lag = d.Seconds()
		}
	}
	sock := sockPath()
	os.Remove(sock) // stale socket from an unclean exit
	ln, err := net.Listen("unix", sock)
	if err != nil {
		log.Fatalf("spinuptracer: %v", err)
	}
	if err := os.Chmod(sock, 0o600); err != nil { // stays root's: only root may connect
		log.Fatalf("spinuptracer: %v", err)
	}

	if mountErr == nil {
		mountErr = hideDisks()
	}
	keeps(mountErr)
	if fi, err := os.Stat("/var/local/emhttp/disks.ini"); err == nil && fi.Mode()&4 == 0 {
		keeps(errors.New("disks.ini is readable by root only"))
	} else {
		keeps(dropRoot())
	}
	monitor.HelperPID, _ = strconv.Atoi(os.Getenv("ST_HELPER"))
	log.Print("spinuptracer: started")

	lookback, _ := strconv.Atoi(env("ST_DIRTY_LOOKBACK", "60"))
	res := attrib.NewProcResolver("/proc", dockerSock)
	res.UseOps(hc)
	res.SetMounts(mounts)
	mon := monitor.New(monitor.Options{
		DataDir:       os.Getenv("ST_DATA"),
		DirtyLookback: time.Duration(lookback) * time.Second,
		Remote:        attrib.NewSmbStatus(hc.SmbStatus).Remote,
		Resolver:      res,
		Store:         hc,
		ProcIO:        hc.ProcIO,
		CronLines:     hc.Cron,
		Isolation:     isolation,
	})
	if err := mon.Discover(); err != nil {
		log.Fatalf("spinuptracer: reading the disk list: %v", err)
	}
	if scripts != nil && scripts.Filling() != nil {
		go func() {
			var sec int64
			n := 0
			for range scripts.Filling() {
				if s := time.Now().Unix(); s != sec {
					sec, n = s, 0
				}
				_, _ = scripts.Drain(func(ev trace.Event) { n++; res.NoteScript(ev.ExecPID, ev.Exe) })
				// The first ones are read at once. A storm of them is read in batches, which finds only those that still run.
				if n > 20 {
					time.Sleep(50 * time.Millisecond)
				} else {
					time.Sleep(2 * time.Millisecond)
				}
				scripts.Drained()
			}
		}()
	}
	corr := attrib.New(res)
	corr.SetAsleep(mon.DevAsleep) // lock-free; lets the correlator resolve paths while the disk is still spinning up

	corr.SetWriteWakes(mon.WriteWakes)
	corr.SetShare(mon.OnShare)
	go func() { log.Printf("spinuptracer: api stopped: %v", httpd.Serve(ln, mon.Serve)) }()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	feed := func(ev trace.Event) {
		acc, ex := corr.Feed(ev)
		for _, a := range acc {
			mon.OnAccess(a)
		}
		if ex != nil {
			mon.OnExec(*ex)
		}
	}
	enabled := true
	var lost uint64
	var lostLogged time.Time

	// One ticker for everything: the whole daemon wakes once every 2 seconds. Only when events pour in fast enough
	// to fill the kernel's buffer does the kernel wake it earlier, to read them before they are overwritten.
	var filling <-chan struct{}
	if sess != nil {
		filling = sess.Filling()
	}
	tick := true
	tk := time.NewTicker(2 * time.Second)
	defer tk.Stop()
	for {
		if sess != nil {
			if want := !mon.Paused(); want != enabled {
				if err := sess.SetEnabled(want); err == nil {
					enabled = want
				}
			}
			newest := 0.0
			_, err := sess.Drain(func(ev trace.Event) {
				if ev.T > newest {
					newest = ev.T
				}
				feed(ev)
			})
			now := float64(time.Now().UnixNano()) / 1e9
			for _, a := range corr.Flush(now) {
				mon.OnAccess(a)
			}
			if err != nil {
				if traceOK {
					log.Printf("spinuptracer: trace read: %v", err)
				}
				traceOK = false
			} else if newest > 0 {
				traceOK, lag = true, now-newest
			}
			mon.SetTraceStatus(traceOK, lag, sess.FuseTracepoints())
			n := sess.Lost()
			mon.SetLostEvents(n)
			if n > lost && time.Since(lostLogged) > time.Hour { // the log is in RAM: keep it small
				log.Printf("spinuptracer: the kernel dropped %d trace events before they were read; wake-ups at that time may lack their cause", n-lost)
				lost, lostLogged = n, time.Now()
			}
			if !tick { // answers the signal below
				sess.Drained()
			}
		} else {
			mon.SetTraceStatus(false, 0, false)
		}
		if tick {
			mon.Tick()
		}
		select {
		case <-ctx.Done():
			mon.Stop()
			log.Print("spinuptracer: stopped") // no such line at the end of a log means it crashed or was killed
			return
		case <-tk.C:
			tick = true
		case <-filling:
			tick = false
		}
	}
}

// dataDir picks where state.json lives. An explicit setting wins; otherwise the SSD pool with the appdata
// share, so the state file never lands on (or wakes) a spinning disk. "" means no usable place: keep state in memory.
func dataDir(explicit string) string {
	if explicit != "" {
		return explicit
	}
	dir, old := monitor.DefaultDataDir("/var/local/emhttp/disks.ini", "/boot/config/shares/appdata.cfg")
	if dir == "" {
		log.Print("spinuptracer: the appdata share is not on an SSD pool; the history is kept in memory until a data directory is set")
	} else if old != "" {
		monitor.MoveDataDir(old, dir)
	}
	return dir
}
