package helper

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"spinuptracer/internal/appconf"
)

func work() *Work {
	return &Work{
		OpenFile: func(tid int, dev uint32, ino uint64, mount string) string {
			if tid == 13 {
				panic("boom")
			}
			return "/mnt/disk1/<\u00e9>\x01 \xff" + mount
		},
		Inodes:      func(p []string) []uint64 { return []uint64{uint64(len(p)), 1 << 60} },
		ReadDir:     func(tid int, dev uint32, mount string) string { return "/dir" },
		SSHAddr:     func(pid, ppid int) string { return "192.0.2.9" },
		DockerNames: func() map[string]string { return map[string]string{"a": "b"} },
		SmbStatus:   func() (string, error) { return "", errors.New("no smbstatus") },
		ProcIO:      func() [][3]int64 { return [][3]int64{{1, 2, 1 << 60}} },
		Cron:        func() []string { return []string{"x"} },
		Apps:        func() (map[string][]appconf.Task, error) { return map[string][]appconf.Task{"a": {{Name: "x"}}}, nil },
		Load:        func() ([]byte, error) { return []byte(strings.Repeat("s", 5<<20)), nil },
		Save:        func(b []byte) error { return nil },
		Corrupt:     func() error { return nil },
	}
}

func pair(t *testing.T, w *Work) (*Client, net.Conn, chan error, chan error) {
	a, b := net.Pipe()
	served, lost := make(chan error, 1), make(chan error, 1)
	go func() { served <- Serve(a, w); a.Close() }()
	c := NewClient(b, func(err error) { lost <- err })
	t.Cleanup(func() { b.Close() })
	return c, b, served, lost
}

func TestAllOperations(t *testing.T) {
	saved := 0
	w := work()
	w.Save = func(b []byte) error { saved = len(b); return nil }
	c, _, _, _ := pair(t, w)
	if s := c.OpenFile(1, 2, 3, "/m"); !strings.HasPrefix(s, "/mnt/disk1/<\u00e9>\x01 ") || !strings.HasSuffix(s, "/m") {
		t.Errorf("%q", s)
	}
	if n := c.Inodes([]string{"a", "b"}); len(n) != 2 || n[0] != 2 || n[1] != 1<<60 {
		t.Errorf("%v", n)
	}
	if c.ReadDir(1, 2, "") != "/dir" || c.SSHAddr(1, 2) != "192.0.2.9" || c.DockerNames()["a"] != "b" || c.Cron()[0] != "x" {
		t.Error("wrong answer")
	}
	if _, err := c.SmbStatus(); err == nil || err.Error() != "no smbstatus" {
		t.Error(err)
	}
	if x := c.ProcIO(); !reflect.DeepEqual(x, [][3]int64{{1, 2, 1 << 60}}) {
		t.Error(x)
	}
	if b, err := c.Load(); err != nil || len(b) != 5<<20 {
		t.Error(len(b), err)
	}
	if err := c.Save(make([]byte, 7<<20)); err != nil || saved != 7<<20 {
		t.Error(err, saved)
	}
	if err := c.Corrupt(); err != nil {
		t.Error(err)
	}
	if s := c.OpenFile(13, 0, 0, ""); s != "" { // a panic is one failed answer
		t.Error(s)
	}
	if c.ReadDir(1, 2, "") != "/dir" {
		t.Error("dead after a panic")
	}
}

// One operation that hangs must not hold up the others, nor pile up.
func TestHangingOperation(t *testing.T) {
	defer func(d time.Duration) { callTimeout = d }(callTimeout)
	callTimeout = 200 * time.Millisecond
	w := work()
	hang, n := make(chan struct{}), 0
	var mu sync.Mutex
	w.SSHAddr = func(int, int) string { mu.Lock(); n++; mu.Unlock(); <-hang; return "late" }
	c, _, _, _ := pair(t, w)
	for i := 0; i < 2*atOnce; i++ {
		if s := c.SSHAddr(1, 1); s != "" {
			t.Error(s)
		}
	}
	mu.Lock()
	if n != atOnce {
		t.Errorf("%d at once", n)
	}
	mu.Unlock()
	if c.ReadDir(1, 2, "") != "/dir" {
		t.Error("held up")
	}
	close(hang)
	time.Sleep(50 * time.Millisecond)
	if s := c.SSHAddr(1, 1); s != "late" { // late answers to earlier calls were dropped, not mixed up
		t.Errorf("%q", s)
	}
}

func TestParallelCallsGetTheirOwnAnswers(t *testing.T) {
	w := work()
	w.ReadDir = func(tid int, dev uint32, mount string) string { return strings.Repeat("x", tid) }
	c, _, _, _ := pair(t, w)
	var wg sync.WaitGroup
	for i := 1; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if n := len(c.ReadDir(i, 0, "")); n != i && n != 0 { // 0: busy
				t.Errorf("%d got %d", i, n)
			}
		}()
	}
	wg.Wait()
}

func TestServeRefusesWhatIsNoRequest(t *testing.T) {
	frame := func(n uint32, s string) string { return string(binary.BigEndian.AppendUint32(nil, n)) + s }
	for name, in := range map[string]string{
		"too long":  frame(1<<31, "x"),
		"cut short": frame(100, "{}"),
		"no json":   frame(3, "abc"),
		"half":      "\x00",
		"types":     frame(11, `{"tid":"1"}`),
	} {
		a, b := net.Pipe()
		go io.Copy(io.Discard, b)
		done := make(chan error, 1)
		go func() { done <- Serve(a, work()) }()
		go func() { io.WriteString(b, in); b.Close() }()
		select {
		case err := <-done:
			if err == nil {
				t.Errorf("%s: no error", name)
			}
		case <-time.After(2 * time.Second):
			t.Errorf("%s: still serving", name)
		}
	}
	c, b, served, lost := pair(t, work())
	if _, err := c.call(request{Op: "rm -rf"}); err == nil || err.Error() != "unknown operation" {
		t.Error(err)
	}
	b.Close()
	if err := <-served; err != nil && err != io.EOF && !errors.Is(err, io.ErrClosedPipe) {
		t.Error(err)
	}
	<-lost
	if _, err := c.call(request{Op: "dir"}); err == nil {
		t.Error("answered without a helper")
	}
}

func FuzzServe(f *testing.F) {
	f.Add([]byte("\x00\x00\x00\x1a" + `{"id":1,"op":"dir","tid":5}`))
	f.Add([]byte("\xff\xff\xff\xff"))
	f.Fuzz(func(t *testing.T, in []byte) {
		_ = Serve(struct {
			io.Reader
			io.Writer
		}{strings.NewReader(string(in)), io.Discard}, work())
	})
}

// A worker that never reads its answers must not make the helper pile them up.
func TestWorkerThatDoesNotRead(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	w := work()
	var n atomic.Int32
	w.ReadDir = func(int, uint32, string) string { n.Add(1); return strings.Repeat("x", 1<<16) }
	go Serve(a, w)
	b.SetWriteDeadline(time.Now().Add(500 * time.Millisecond))
	for i := 0; i < 1000; i++ {
		if writeMsg(b, request{ID: uint64(i), Op: "dir"}) != nil {
			break
		}
	}
	if n.Load() > inFlight {
		t.Errorf("%d answers", n.Load())
	}
}

func TestStateOnlyWithSave(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	done := make(chan error, 1)
	go func() { done <- Serve(a, work()) }()
	go writeMsg(b, request{Op: "dir", State: []byte("x")})
	if <-done == nil {
		t.Error("taken")
	}
}

// Serve ends only when the last save is written, even if the worker is gone.
func TestServeWaitsForTheSave(t *testing.T) {
	a, b := net.Pipe()
	w := work()
	started := make(chan struct{})
	var saved atomic.Bool
	w.Save = func([]byte) error { close(started); time.Sleep(300 * time.Millisecond); saved.Store(true); return nil }
	done := make(chan error, 1)
	go func() { done <- Serve(a, w) }()
	writeMsg(b, request{Op: "save", State: []byte("x")})
	<-started
	b.Close()
	if <-done; !saved.Load() {
		t.Error("did not wait")
	}
}

func TestHistoryTooLarge(t *testing.T) {
	c, _, _, _ := pair(t, work())
	if err := c.Save(make([]byte, MaxState+1)); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Error(err)
	}
	if c.ReadDir(1, 2, "") != "/dir" {
		t.Error("the helper is gone")
	}
}
