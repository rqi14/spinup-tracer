package monitor

import (
	"slices"
	"testing"

	"spinuptracer/internal/attrib"
)

// The same program has the same name wherever it is shown, with the machine it came from.
func TestOneNameEverywhere(t *testing.T) {
	for _, c := range []struct {
		p    attrib.Proc
		want string
	}{
		{attrib.Proc{PID: 5, Comm: "rsync", Cmd: "rsync --server .", Parents: []string{"sshd-session: root@notty"}, Remote: "ssh root from 192.0.2.9"}, "rsync (over ssh from 192.0.2.9)"},
		{attrib.Proc{PID: 5, Comm: "smbd[192.0.2.7]", Cmd: "smbd"}, "smbd for 192.0.2.7"},
		{attrib.Proc{PID: 5, Comm: "ffprobe", Cmd: "ffprobe /x", Container: "image:vendor/media"}, "vendor/media (unnamed container)"},
		{attrib.Proc{PID: 5, Comm: "sync.sh", Cmd: "/bin/bash /x/sync.sh", Parents: []string{"sshd-session: root@notty"}, Remote: "ssh root from 192.0.2.9"}, "sync.sh (script)"},
	} {
		e := newEnv(t, "")
		e.m.o.Remote = func(int) string { return "" }
		e.asleepAll()
		e.m.OnAccess(attrib.Access{T: e.c.t, Dev: dev(9, 1), Disk: true, Via: "direct", Path: "/mnt/disk1/f", Proc: c.p})
		e.c.t += 2
		e.m.Observe(map[string]Counters{"disk1": {200, 50}}, st("awake", "asleep", "asleep"))
		e.c.t += 600
		e.m.Observe(map[string]Counters{"disk1": {200, 50}}, st("awake", "asleep", "asleep"))
		if got := e.m.Holders("disk1", 24).Users[0].Who; got != c.want {
			t.Errorf("timeline: %q, want %q", got, c.want)
		}
		if got := e.m.Causes(7, "", 5, false).Culprits[0].Who; got != c.want {
			t.Errorf("top causes: %q, want %q", got, c.want)
		}
		if got := e.m.stateJSON()["disks"].(map[string]diskState)["disk1"].Last.Who; got != c.want {
			t.Errorf("card: %q, want %q", got, c.want)
		}
		if got := causeOf(e.m.wakes[0]).short(); got != c.want && got != c.want+": "+normName(c.p.Comm) {
			t.Errorf("wake-up: %q, want %q", got, c.want)
		}
	}
}

func TestAddFrom(t *testing.T) {
	var l []string
	for _, r := range []string{"192.0.2.7", "alice@laptop (192.0.2.7)", "192.0.2.70", "192.0.2.7", "", "ssh root from 192.0.2.9", "ssh root from 192.0.2.9"} {
		l = addFrom(l, r)
	}
	if !slices.Equal(l, []string{"ssh root from 192.0.2.9", "alice@laptop (192.0.2.7)", "192.0.2.70"}) {
		t.Errorf("%q", l)
	}
	for i := range 9 {
		l = addFrom(l, string(rune('a'+i)))
	}
	if len(l) != maxFrom || l[0] != "i" {
		t.Errorf("%q", l)
	}
}
