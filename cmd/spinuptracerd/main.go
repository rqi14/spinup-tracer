// spinuptracerd records when spinning disks wake up and which process woke them. See DESIGN.md.
package main

import (
	"context"
	"errors"
	"log"
	"maps"
	"net"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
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

func sockPath() string { return env("ST_SOCKET", "/var/run/spinuptracer.sock") }
func instance() string { return env("ST_INSTANCE", "spinuptracerd") }

// The program runs as two processes, see internal/helper: the one that is started keeps root and does very little, and
// starts the other, which does the work without root.
func main() {
	runtime.GOMAXPROCS(1)   // one P: no idle-P spinning, no parallel GC workers; the load is a few events a second
	debug.SetGCPercent(100) // 400 let the process grow to ~190 MB under load (measured); a normal target costs little CPU
	if len(os.Args) > 1 && os.Args[1] == "worker" {
		workerMain()
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "cleanup" { // for the rc script, when the helper could not do it itself
		dir := trace.Dir(instance())
		if _, err := os.Stat(filepath.Dir(dir)); os.IsNotExist(err) {
			return // no tracefs: nothing can be on
		}
		var err error
		for range 10 { // busy until the worker has noticed that the helper is gone
			if err = trace.Remove(dir); err == nil {
				return
			}
			time.Sleep(200 * time.Millisecond)
		}
		log.Fatalf("spinuptracer: removing the trace instance: %v", err)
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
	if s := os.Getenv("ST_SHARED"); s != "" {
		keeps(errors.New("it shares the network and the process ids of the server: " + s))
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
	dirs := first.Dirs()
	openDirs := slices.Sorted(maps.Values(dirs))
	var pools []trace.Zpool
	if os.Getenv("ST_ZFS") != "" { // experimental
		pools = first.ZFS(dirs, mounts)
	}

	// Tracing is optional at runtime: without it the daemon still records sleep/wake state.
	var sess *trace.Session
	var err error
	if devs := first.Devs(); len(devs) == 0 {
		log.Print("spinuptracer: no tracked device numbers; state tracking only")
	} else if s, err := trace.Open(trace.Config{Devs: devs, Btrfs: btrfs, Dirs: openDirs, ZFS: pools, Instance: instance()}); err != nil {
		log.Printf("spinuptracer: tracing unavailable, state tracking only: %v", err)
	} else {
		sess = s
		log.Printf("spinuptracer: tracing %d devices, events: %v", len(devs), sess.Active())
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
	var api net.Listener
	var pages map[string]httpd.Page
	if os.Getenv("ST_API_PORT") != "" {
		if api, err = apiListener(); err != nil {
			log.Printf("spinuptracer: the API for dashboards is off: %v", err)
		}
		pages = widgetPages()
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
	res.SetDirs(dirs)
	apps := hc.Apps
	if os.Getenv("ST_APPS") == "" {
		apps = nil
	}
	mon := monitor.New(monitor.Options{
		Apps:          apps,
		DataDir:       os.Getenv("ST_DATA"),
		DirtyLookback: time.Duration(lookback) * time.Second,
		Remote:        attrib.NewSmbStatus(hc.SmbStatus).Remote,
		Resolver:      res,
		ZFS:           pools,
		Store:         hc,
		ProcIO:        hc.ProcIO,
		CronLines:     hc.Cron,
		Isolation:     isolation,
		APIError:      os.Getenv("ST_API_ERROR"),
	})
	if err := mon.Discover(); err != nil {
		log.Fatalf("spinuptracer: reading the disk list: %v", err)
	}
	corr := attrib.New(res)
	corr.SetAsleep(mon.DevAsleep) // lock-free; lets the correlator resolve paths while the disk is still spinning up

	corr.SetWriteWakes(mon.WriteWakes)
	corr.SetNaming(mon.JustWoke)
	corr.SetShare(mon.OnShare)
	mon.SetHolding(corr.Holding)
	go func() { log.Printf("spinuptracer: api stopped: %v", httpd.Serve(ln, mon.Serve)) }()
	if api != nil {
		// The numbers only: nothing on the network can read names of programs or files, or change anything.
		go httpd.ServeKeyed(api, os.Getenv("ST_API_KEY"), pages, func(method, p string, q url.Values) (int, string, []byte) {
			switch p {
			case "/api/summary", "/api/widget":
			case "/metrics":
				p = "/api/metrics"
			default:
				p = "" // not found
			}
			return mon.Serve(method, p, q)
		})
	}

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
	var lost, lostSeen uint64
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
					if want {
						corr.Forget()
					}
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
			if n != lostSeen {
				lostSeen = n
				corr.Lost()
			}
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

// widgetPages reads the files of the widget for other dashboards. They hold no data: the browser asks for that with the key.
func widgetPages() map[string]httpd.Page {
	exe, _ := os.Executable()
	pages := map[string]httpd.Page{}
	for path, file := range map[string]string{"/widget": "widget.html", "/widget.js": "widget.js", "/tile.js": "tile.js", "/timeline.js": "timeline.js"} {
		b, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "include", file))
		if err != nil {
			log.Printf("spinuptracer: no widget for other dashboards: %v", err)
			return nil
		}
		typ := "text/javascript; charset=utf-8"
		if path == "/widget" {
			typ = "text/html; charset=utf-8"
		}
		pages[path] = httpd.Page{Type: typ, Body: b}
	}
	return pages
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
		return monitor.MoveDataDir(old, dir)
	}
	return dir
}
