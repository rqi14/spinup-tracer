package monitor

import (
	"slices"
	"strings"
	"testing"

	"spinuptracer/internal/attrib"
)

// The same program has the same name wherever it is shown, with the machine it came from.
func TestOneNameEverywhere(t *testing.T) {
	for _, c := range []struct {
		p    attrib.Proc
		want string
	}{
		{attrib.Proc{PID: 5, Comm: "rsync", Cmd: "rsync --server .", Parents: []string{"sshd-session: root@notty"}, Remote: "ssh root from 192.0.2.9"}, "SSH commands from 192.0.2.9"},
		{attrib.Proc{PID: 5, Comm: "smbd[192.0.2.7]", Cmd: "smbd"}, "Network access from 192.0.2.7"},
		{attrib.Proc{PID: 5, Comm: "ffprobe", Cmd: "ffprobe /x", Container: "image:vendor/media"}, "Unnamed container vendor/media"},
		{attrib.Proc{PID: 5, Comm: "sync.sh", Cmd: "/bin/bash /x/sync.sh", Parents: []string{"sshd-session: root@notty"}, Remote: "ssh root from 192.0.2.9"}, "Script sync.sh"},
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
		if got, _ := causeOf(e.m.wakes[0]).short(); got != c.want {
			t.Errorf("wake-up: %q, want %q", got, c.want)
		}
	}
}

func TestAddVisit(t *testing.T) {
	var l []visit
	for i, r := range []string{"192.0.2.7", "alice@laptop (192.0.2.7)", "192.0.2.70", "192.0.2.7", "", "ssh root from 192.0.2.9", "ssh root from 192.0.2.9", "bob@192.0.2.70"} {
		l = addVisit(l, r, int64(i))
	}
	l = addVisit(l, "192.0.2.9", 2) // known late: it does not come first
	if got := machines(l, 0); !slices.Equal(got, []string{"bob@192.0.2.70", "ssh root from 192.0.2.9", "alice@laptop (192.0.2.7)"}) || l[1].T != 6 {
		t.Errorf("%v", l)
	}
	if got := machines(l, 5); len(got) != 2 {
		t.Errorf("since 5: %q", got)
	}
	for i := range 9 {
		l = addVisit(l, string(rune('a'+i)), int64(10+i))
	}
	if l = addVisit(l, "old", 1); len(l) != maxFrom || l[0].From != "i" {
		t.Errorf("%v", l)
	}
}

// Two machines use the same program on different disks: neither disk names the other machine.
func TestMachinePerDisk(t *testing.T) {
	e := newEnv(t, "")
	names := map[int]string{5: "alice@laptop (192.0.2.7)", 6: "bob@192.0.2.8"}
	e.m.o.Remote = func(pid int) string { return names[pid] }
	e.asleepAll()
	use := func(minor uint32, pid int, addr string) {
		e.m.OnAccess(attrib.Access{T: e.c.t, Dev: dev(9, minor), Disk: true, Via: "direct", Path: "/mnt/x", Proc: attrib.Proc{PID: pid, Comm: "smbd[" + addr, Cmd: "smbd", Remote: addr}})
		e.c.t += 2
	}
	use(1, 5, "192.0.2.7")
	e.m.Observe(map[string]Counters{"disk1": {200, 50}}, st("awake", "asleep", "asleep"))
	e.c.t += 600
	use(2, 6, "192.0.2.8")
	e.m.Observe(map[string]Counters{"disk1": {200, 50}, "disk2": {200, 50}}, st("awake", "asleep", "awake"))
	e.c.t += 600
	e.m.Observe(map[string]Counters{"disk1": {200, 50}, "disk2": {200, 50}}, st("awake", "asleep", "awake"))
	use(1, 5, "192.0.2.7")
	for d, want := range map[string]string{"disk1": "Network access from alice@laptop (192.0.2.7)", "disk2": "Network access from bob@192.0.2.8"} {
		if got := e.m.Holders(d, 24).Users[0].Who; got != want {
			t.Errorf("timeline of %s: %q, want %q", d, got, want)
		}
		if got := e.m.stateJSON()["disks"].(map[string]diskState)[d].Last.Who; got != want {
			t.Errorf("card of %s: %q, want %q", d, got, want)
		}
		if got := e.m.Causes(7, d, 5, false).Culprits[0].Who; got != want {
			t.Errorf("top causes of %s: %q, want %q", d, got, want)
		}
	}
	if got, want := e.m.Causes(7, "", 5, false).Culprits[0].Who, "Network access from alice@laptop (192.0.2.7) and 1 other"; got != want {
		t.Errorf("top causes: %q, want %q", got, want)
	}
}

// A session that comes while the disk starts did not wake it.
func TestLocalWakeNotCreditedToSession(t *testing.T) {
	w := Wake{Disk: "disk1", Attribution: []byte(`{"trigger":{"via":"direct","who":{"proc":"rsync","cmd":"rsync /a /b"}},"clients":[{"proc":"rsync","cmd":"rsync /a /b"},{"proc":"rsync","cmd":"rsync --server","remote":"ssh root from 192.0.2.9","parents":["rsync --server","sshd-session: root@notty"]}],"summary":"x"}`)}
	if who, _, _ := w.words(); who != "Program rsync" {
		t.Errorf("%q", who)
	}
}

func TestNFSClientsApart(t *testing.T) {
	a := func(addr string) attrib.Access {
		return attrib.Access{Disk: true, Via: "direct", Proc: attrib.Proc{PID: 900, Comm: "nfsd", Remote: addr}}
	}
	one, two := a("192.0.2.7"), a("192.0.2.8")
	cs := groupClients([]attrib.Access{one, one, two}, &two)
	if len(cs) != 2 || cs[0].Remote != "192.0.2.8" || cs[1].Remote != "192.0.2.7" || cs[1].N != 2 {
		t.Fatalf("%+v", cs)
	}
	if s, _ := describe("nfsd", "", "", two.Proc.Remote, nil, 0); s != "nfsd for 192.0.2.8" {
		t.Error(s)
	}
}

// Two computers used the disk: the timeline does not say one of them for a moment that was the other's.
func TestHoldersSeveralComputers(t *testing.T) {
	e := newEnv(t, "")
	e.asleepAll()
	e.m.Observe(allCtr, st("awake", "asleep", "asleep"))
	for _, from := range []string{"192.0.2.7", "192.0.2.8"} {
		e.c.t += 600
		e.m.OnAccess(attrib.Access{T: e.c.t, Dev: dev(9, 1), Disk: true, Via: "direct", Proc: attrib.Proc{PID: 5, Comm: "smbd[" + from + "]", Cmd: "smbd"}})
	}
	if u := e.m.Holders("disk1", 24).Users[0]; u.Who != "Network access" || len(u.From) != 2 {
		t.Errorf("%+v", u)
	}
}

// Another user on the same computer.
func TestChangedSMB(t *testing.T) {
	e := newEnv(t, "")
	m := e.m
	e.asleepAll()
	m.o.Remote = func(pid int) string {
		if pid == 501 {
			return "alice@192.0.2.7"
		}
		return "bob@192.0.2.7"
	}
	for _, pid := range []int{501, 502} {
		e.c.t += 3600
		m.Observe(allCtr, st("asleep", "asleep", "asleep"))
		e.c.t += 120
		m.OnAccess(attrib.Access{T: e.c.t, Dev: dev(9, 1), Disk: true, Via: "direct", Proc: attrib.Proc{Comm: "smbd", PID: pid, Remote: "192.0.2.7"}})
		e.c.t += 2
		m.Observe(allCtr, st("awake", "asleep", "asleep"))
	}
	got := m.stateJSON()["disks"].(map[string]diskState)["disk1"].Last.Who
	if !strings.Contains(got, "bob") {
		t.Error(got)
	}
}
