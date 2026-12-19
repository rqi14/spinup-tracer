package monitor

import (
	"encoding/json"
	"testing"

	"spinuptracer/internal/attrib"
)

func smbWake(t *testing.T, e *env, comm string, pid int) Attribution {
	t.Helper()
	e.asleepAll()
	e.c.t += 5
	e.m.OnAccess(attrib.Access{T: e.c.t, Dev: dev(9, 1), Disk: true, Bytes: 1434 * 1024, Path: "/mnt/user/photos/a.jpg", Via: "fuse", Op: 15,
		Proc: attrib.Proc{PID: pid, Comm: comm}})
	e.m.Observe(allCtr, st("awake", "asleep", "asleep"))
	var at Attribution
	must(t, json.Unmarshal(e.m.wakes[len(e.m.wakes)-1].Attribution, &at))
	return at
}

func TestSmbdWakeNamesUserAndMachine(t *testing.T) {
	e := newEnv(t, "")
	var calls []int
	e.m.o.Remote = func(pid int) string { calls = append(calls, pid); return "alice@laptop (192.0.2.7)" }
	at := smbWake(t, e, "smbd", 4242)
	want := "smbd for alice@laptop (192.0.2.7), read /mnt/user/photos/a.jpg (1.4 MB) through the user share"
	if at.Summary != want {
		t.Errorf("summary = %q", at.Summary)
	}
	if at.Trigger.Proc.Remote != "alice@laptop (192.0.2.7)" || at.Clients[0].Remote != "alice@laptop (192.0.2.7)" {
		t.Errorf("trigger/client remote: %+v %+v", at.Trigger.Proc, at.Clients[0])
	}
	if len(calls) != 1 || calls[0] != 4242 {
		t.Errorf("lookups = %v, want exactly one for the shared pid", calls)
	}
}

func TestSmbdLookupFailureFallsBackToCommAddress(t *testing.T) {
	e := newEnv(t, "")
	e.m.o.Remote = func(int) string { return "" }
	at := smbWake(t, e, "smbd[192.0.2.9]", 7)
	if at.Clients[0].Remote != "192.0.2.9" {
		t.Errorf("remote = %q", at.Clients[0].Remote)
	}
	e2 := newEnv(t, "")
	e2.m.o.Remote = func(int) string { return "" }
	if at := smbWake(t, e2, "smbd[192.168.1.", 7); at.Clients[0].Remote != "" { // comm cut at 15 chars
		t.Errorf("truncated address must not be used: %q", at.Clients[0].Remote)
	}
}

func TestRemoteOnlyForSmbdAndOnlyWhenEnabled(t *testing.T) {
	e := newEnv(t, "")
	e.m.o.Remote = func(int) string { t.Error("must not be called for a non-smbd process"); return "x" }
	if at := smbWake(t, e, "cat", 1); at.Clients[0].Remote != "" {
		t.Errorf("remote = %q", at.Clients[0].Remote)
	}
	off := newEnv(t, "") // Options.Remote nil: feature off, even for smbd[addr]
	if at := smbWake(t, off, "smbd[192.0.2.9]", 1); at.Clients[0].Remote != "" {
		t.Errorf("remote = %q", at.Clients[0].Remote)
	}
}

func TestSmbdSessionsOfDifferentUsersAreNotMerged(t *testing.T) {
	e := newEnv(t, "")
	e.m.o.Remote = func(pid int) string { return map[int]string{1: "alice@a", 2: "bob@b"}[pid] }
	e.asleepAll()
	e.c.t += 5
	for _, pid := range []int{1, 2} {
		e.m.OnAccess(attrib.Access{T: e.c.t, Dev: dev(9, 1), Disk: true, Bytes: 4096, Via: "fuse", Op: 15, Proc: attrib.Proc{PID: pid, Comm: "smbd"}})
	}
	e.m.Observe(allCtr, st("awake", "asleep", "asleep"))
	var at Attribution
	must(t, json.Unmarshal(e.m.wakes[0].Attribution, &at))
	if len(at.Clients) != 2 || at.Clients[0].Remote != "alice@a" || at.Clients[1].Remote != "bob@b" {
		t.Errorf("clients = %+v", at.Clients)
	}
}
