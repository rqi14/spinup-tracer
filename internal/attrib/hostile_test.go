package attrib

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"spinuptracer/internal/trace"
)

func TestHugeCommandLine(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "7"), 0o755)
	f, _ := os.Create(filepath.Join(root, "7", "cmdline"))
	f.WriteString("evil\x00x\x00")
	f.Truncate(1 << 30)
	f.Close()
	t0 := time.Now()
	if p := NewProcResolver(root, "").Lookup(7, "evil"); !strings.HasPrefix(p.Cmd, "evil x") || time.Since(t0) > time.Second {
		t.Errorf("%q in %v", p.Cmd, time.Since(t0))
	}
}

func TestMaskFlood(t *testing.T) {
	defer func() { maskSec = 0 }()
	t0, short := time.Now(), 0
	for i := 0; i < 3000; i++ {
		s := cmdString([]byte(fmt.Sprintf("app%d\x00--password=hunter2\x00%s", i, strings.Repeat("key=a token ", 80))))
		if strings.Contains(s, "hunter2") || !strings.HasPrefix(s, "app") {
			t.Fatal(s)
		}
		if strings.HasSuffix(s, " …") {
			short++
		}
	}
	if d := time.Since(t0); short < 1000 || d > 5*time.Second {
		t.Errorf("%d cut short, took %v", short, d)
	}
}

func TestPendingIsCapped(t *testing.T) {
	c := New(&fakeRes{})
	c.Feed(trace.Event{Kind: trace.KindFuseEnd, T: 1, TID: 5, Comm: "srv", Conn: 1, Req: 1})
	for i := 0; i < 80000; i++ {
		c.Feed(trace.Event{Kind: trace.KindXfsWrite, T: 2, TID: 5, Comm: "srv", Dev: 9, Ino: uint64(i + 1), Bytes: 1})
	}
	t0 := time.Now()
	if n := len(c.Flush(200)); n != maxPend || time.Since(t0) > 2*time.Second {
		t.Errorf("%d in %v", n, time.Since(t0))
	}
	if _, p := c.Stats(); p != 0 {
		t.Errorf("%d pending", p)
	}
}

func TestOverBudgetKeepsTheScript(t *testing.T) {
	defer func() { maskSec, maskTime = 0, 0 }()
	for time.Now().Nanosecond() > 9e8 { // not across the end of a second
		time.Sleep(10 * time.Millisecond)
	}
	maskSec, maskTime = time.Now().Unix(), time.Second
	for in, want := range map[string]string{
		"/bin/bash|/boot/x/script|--password=hunter2|a": "/bin/bash /boot/x/script …",
		"sh|-c|curl -u bob:hunter2 h":                   "sh -c …",
		"mysql|-phunter2":                               "mysql …",
		"smbclient|//h/s|-U|bob%hunter2":                "smbclient //h/s -U …",
		"/bin/bash|/boot/plain/script|now":              "/bin/bash /boot/plain/script now",
	} {
		if got := cmdString([]byte(strings.ReplaceAll(in, "|", "\x00"))); got != want {
			t.Errorf("%q", got)
		}
	}
}
