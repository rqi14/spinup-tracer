package attrib

import (
	"strings"
	"testing"
)

func TestReviewMissingEnd(t *testing.T) {
	f := newFake()
	f.comms[500], f.comms[501] = "reader", "later"
	c := warm(New(f), 10)
	// Thread 10 completes request 1 during a trace gap. Request 2 has no disk I/O.
	a := feed(c, send_(100, 500, 1, 15), blk(101, 10, "shfs", 4096), send_(112, 501, 2, 3), end_(113, 10, 2))
	for _, v := range a {
		if v.Proc.PID == 501 {
			t.Errorf("%s got %.0f block despite sending at 112", v.Proc.Comm, v.T)
		}
	}
}

func TestReviewMask(t *testing.T) {
	for _, cmd := range []string{"tool\x00--password\x00-sampleValue", "curl\x00-u\x00bob:abc'sampleValue", "curl\x00-H\x00X-API-Key: sampleValue"} {
		if got := cmdString([]byte(cmd)); strings.Contains(got, "sampleValue") {
			t.Errorf("still visible: %s", got)
		}
	}
}
