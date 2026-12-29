package attrib

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	smbTimeout = 3 * time.Second
	smbTTL     = 30 * time.Second
)

// smbWait bounds how long Remote waits for a run; a variable for the tests.
var smbWait = smbTimeout + time.Second

// SmbStatus maps a Samba session process id to "user@machine" by running `smbstatus -p`. It is only called
// when a wake-up is finalized and smbd is involved, never per trace event; the parsed table is cached for 30 s
// (failures too, so a missing or hanging binary is tried once per interval).
type SmbStatus struct {
	run func(ctx context.Context) ([]byte, error) // replaced by tests
	now func() time.Time

	mu    sync.Mutex
	at    time.Time
	table map[int]string
	busy  chan []byte // a run that has not returned yet
}

// RunSmbStatus needs root.
func RunSmbStatus() ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), smbTimeout)
	defer cancel()
	return exec.CommandContext(ctx, "smbstatus", "-p").Output()
}

// NewSmbStatus takes who runs the command: RunSmbStatus, or the helper process.
func NewSmbStatus(run func() ([]byte, error)) *SmbStatus {
	return &SmbStatus{run: func(context.Context) ([]byte, error) { return run() }, now: time.Now}
}

// Remote returns e.g. "alice@laptop (192.0.2.7)" for the smbd process pid, or "" if unknown.
func (s *SmbStatus) Remote(pid int) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if now := s.now(); s.table == nil || now.Sub(s.at) >= smbTTL {
		// The caller holds the monitor's lock, so the wait must end even if the process cannot be killed
		// (stuck in the kernel). Such a run is left behind, and no second one is started next to it.
		wait := time.Duration(0) // an earlier run is still stuck: only look whether it has ended
		if s.busy == nil {
			wait = smbWait
			ch := make(chan []byte, 1)
			s.busy = ch
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), smbTimeout)
				defer cancel()
				out, err := s.run(ctx)
				if err != nil {
					out = nil
				}
				ch <- out
			}()
		}
		s.table, s.at = map[int]string{}, now
		select {
		case out := <-s.busy:
			s.busy = nil
			s.table = parseSmbstatus(string(out))
		case <-time.After(wait):
		}
	}
	return s.table[pid]
}

// parseSmbstatus reads the text form of `smbstatus -p` (the JSON form is missing on older Samba):
//
//	PID     Username     Group        Machine                          Protocol Version ...
//	12345   alice        users        192.0.2.7 (ipv4:192.0.2.7:50123) SMB3_11 ...
//
// Lines whose first field is not a number (banner, header, dashes) are skipped.
func parseSmbstatus(out string) map[int]string {
	t := map[int]string{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		pid, err := strconv.Atoi(f[0])
		if err != nil {
			continue
		}
		who := f[1] + "@" + f[3]
		if len(f) > 4 {
			if addr := parenAddr(f[4]); addr != "" && addr != f[3] {
				who += " (" + addr + ")"
			}
		}
		t[pid] = who
	}
	return t
}

// parenAddr extracts ADDR from "(ipv4:ADDR:PORT)" or "(ipv6:[ADDR]:PORT)".
func parenAddr(s string) string {
	s = strings.TrimSuffix(strings.TrimPrefix(s, "("), ")")
	_, rest, ok := strings.Cut(s, ":")
	if !ok {
		return ""
	}
	if strings.HasPrefix(rest, "[") {
		a, _, _ := strings.Cut(rest[1:], "]")
		return a
	}
	if i := strings.LastIndexByte(rest, ':'); i > 0 {
		return rest[:i]
	}
	return rest
}
