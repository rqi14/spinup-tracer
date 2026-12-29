package attrib

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

const smbOut = `Samba version 4.22.11
PID     Username     Group        Machine                                   Protocol Version  Encryption           Signing
----------------------------------------------------------------------------------------------------------------------------------------
12345   alice        users        192.0.2.7 (ipv4:192.0.2.7:50123)          SMB3_11           -                    AES-128-GMAC
12346   bob          users        laptop (ipv4:192.0.2.8:50124)             SMB3_11           -                    AES-128-GMAC
12347   carol        users        2001:db8::1 (ipv6:[2001:db8::1]:50125)    SMB3_11           -                    -
`

func fake(out string, err error, runs *int) *SmbStatus {
	now := time.Unix(1000, 0)
	return &SmbStatus{now: func() time.Time { return now },
		run: func(context.Context) ([]byte, error) { *runs++; return []byte(out), err }}
}

func TestSmbstatusRemote(t *testing.T) {
	var runs int
	s := fake(smbOut, nil, &runs)
	for pid, want := range map[int]string{
		12345: "alice@192.0.2.7",        // machine equals the address
		12346: "bob@laptop (192.0.2.8)", // name differs from the address
		12347: "carol@2001:db8::1",      // ipv6 form
		99999: "",                       // not a session
	} {
		if got := s.Remote(pid); got != want {
			t.Errorf("pid %d: %q, want %q", pid, got, want)
		}
	}
	if runs != 1 {
		t.Errorf("smbstatus ran %d times for four lookups, want 1 (cached)", runs)
	}
}

func TestSmbstatusHeaderOnlyAndFailures(t *testing.T) {
	var runs int
	if got := fake("Samba version 4.22.11\nPID Username Group Machine\n-----\n", nil, &runs).Remote(1); got != "" {
		t.Errorf("header only: %q", got)
	}
	if got := fake(smbOut, errors.New(`exec: "smbstatus": executable file not found`), &runs).Remote(12345); got != "" {
		t.Errorf("command missing: %q", got)
	}
	if got := fake(smbOut, context.DeadlineExceeded, &runs).Remote(12345); got != "" {
		t.Errorf("timeout: %q", got)
	}
}

func TestSmbstatusCacheExpiresAndFailureIsCached(t *testing.T) {
	var runs int
	now := time.Unix(1000, 0)
	s := &SmbStatus{now: func() time.Time { return now },
		run: func(context.Context) ([]byte, error) { runs++; return nil, errors.New("down") }}
	s.Remote(1)
	s.Remote(2)
	if runs != 1 {
		t.Errorf("a failed run must be cached too, ran %d times", runs)
	}
	now = now.Add(31 * time.Second)
	s.Remote(1)
	if runs != 2 {
		t.Errorf("cache should expire after 30 s, ran %d times", runs)
	}
}

func TestSmbstatusRealRunnerMissingBinary(t *testing.T) {
	s := NewSmbStatus(RunSmbStatus)
	t.Setenv("PATH", "")
	if got := s.Remote(1); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestSmbstatusStuckRunDoesNotBlock(t *testing.T) {
	defer func(d time.Duration) { smbWait = d }(smbWait)
	smbWait = 20 * time.Millisecond
	now, release := time.Unix(1000, 0), make(chan struct{})
	var runs atomic.Int32
	s := &SmbStatus{now: func() time.Time { return now },
		run: func(context.Context) ([]byte, error) { runs.Add(1); <-release; return []byte(smbOut), nil }}
	for i := 0; i < 3; i++ {
		if got := s.Remote(12345); got != "" {
			t.Fatalf("got %q from a stuck run", got)
		}
		now = now.Add(31 * time.Second)
	}
	if n := runs.Load(); n != 1 {
		t.Errorf("%d runs next to a stuck one", n)
	}
	close(release)
}
