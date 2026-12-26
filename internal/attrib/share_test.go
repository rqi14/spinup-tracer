package attrib

import (
	"fmt"
	"testing"

	"spinuptracer/internal/trace"
)

// Only data requests are reported, without the message headers, and with whether a tracked disk was involved.
func TestShareIO(t *testing.T) {
	c := New(NewProcResolver(t.TempDir(), ""))
	var got []string
	c.SetShare(func(server, tid int, write, tracked bool, n int64) {
		got = append(got, fmt.Sprint(server, tid, write, tracked, n))
	})
	req, now := uint64(0), 0.0
	do := func(op int, sendLen, endLen int64, onDisk bool) {
		req++
		now++
		c.Feed(trace.Event{T: now, Kind: trace.KindFuseSend, TID: 7, Comm: "app", Conn: 1, Req: req, Op: op, Bytes: sendLen})
		if onDisk {
			c.Feed(trace.Event{T: now + .1, Kind: trace.KindXfsRead, TID: 99, Dev: 1, Ino: 5, Bytes: 4096})
		}
		c.Feed(trace.Event{T: now + .2, Kind: trace.KindFuseEnd, TID: 99, Conn: 1, Req: req, Bytes: endLen})
	}
	do(1, 60, 144, false)      // lookup
	do(15, 80, 4096+16, false) // read
	do(15, 80, 4096+16, true)  // read of a file on a spinning disk
	do(16, 8192+80, 24, false) // write
	do(15, 80, 16, false)      // read at end of file
	if want := "[99 7 false false 4096 99 7 false true 4096 99 7 true false 8192]"; fmt.Sprint(got) != want {
		t.Errorf("got %v, want %s", got, want)
	}
}
