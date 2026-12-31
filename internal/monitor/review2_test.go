package monitor

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"spinuptracer/internal/attrib"
)

// The path of a request without a file is only a folder that the program has open.
func TestChangedFileIsNotTheOpenFolder(t *testing.T) {
	for want, a := range map[string]attrib.Access{
		`rm (host) deleted "old.nfo"`:           {Op: 10, Meta: true, Path: "/mnt/user/m/shows", Name: "old.nfo"},
		`rm (host) deleted a file or folder`:    {Op: 10, Meta: true, Path: "/mnt/user/m/shows"},
		`rm (host) deleted a folder`:            {Op: 11, Meta: true, Path: "/mnt/user/m/shows"},
		`rm (host) deleted /mnt/user/m/old.nfo`: {Op: 10, Path: "/mnt/user/m/old.nfo"},
	} {
		a.Via, a.Proc = "fuse", attrib.Proc{Comm: "rm"}
		if got := summarize(&Attribution{Trigger: &a}, ""); !strings.HasPrefix(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestOthersLeavesOutTheSameScript(t *testing.T) {
	by := []string{"/bin/bash /boot/config/plugins/user.scripts/scripts/tidy/script", "/usr/sbin/crond"}
	at := &Attribution{Trigger: &attrib.Access{Proc: attrib.Proc{Comm: "find", Cmd: "find /mnt/disk1", Parents: by}},
		Clients: []Client{{Proc: "find", Parents: by}, {Proc: "tail", Cmd: "tail x", Parents: by}, {Proc: "?"}, {Proc: "kworker", Kernel: true}, {Proc: "smbd", Cmd: "smbd"}}}
	if n := others(at); n != 1 {
		t.Errorf("%d other programs, want 1 (smbd)", n)
	}
}

// Asking a disk something without waking it is not a cause.
func TestHarmlessQuestionsAreBackground(t *testing.T) {
	m := &Monitor{}
	add := func(at float64, exe, cmd string, parents ...string) {
		m.execs = append(m.execs, attrib.ExecRec{T: at, Exe: exe, Proc: attrib.Proc{Cmd: cmd, Parents: parents}})
	}
	add(100, "/usr/sbin/smartctl", "smartctl -n standby -A /dev/sdb", "a")
	add(100, "/usr/sbin/smartctl", "smartctl --nocheck=standby -A /dev/sdb", "b")
	add(100, "/usr/sbin/hdparm", "hdparm -C /dev/sdb", "c")
	add(100, "/usr/sbin/smartctl", "smartctl -A /dev/sdb", "d")
	add(100, "/usr/sbin/hdparm", "hdparm -I /dev/sdb", "e")
	var woke []string
	for _, c := range m.rankExecs(90, 110) {
		if !c.Background {
			woke = append(woke, c.Parents[0])
		}
	}
	if slices.Sort(woke); !slices.Equal(woke, []string{"d", "e"}) {
		t.Errorf("could have woken it: %v", woke)
	}
}

func TestCausesLeftOutAreCounted(t *testing.T) {
	e := newEnv(t, "")
	for i, p := range []string{"aa", "bb", "cc"} {
		e.m.wakes = append(e.m.wakes, Wake{ID: i + 1, Disk: "disk1", T: e.c.t - 100, Observed: e.c.t - 100,
			Attribution: rawAt(&Attribution{Trigger: &attrib.Access{Via: "direct", Proc: attrib.Proc{Comm: p, Cmd: "/usr/bin/" + p}}, Summary: p + " read x"})})
	}
	if r := e.m.Causes(7, "", 1, false); r.More != 2 || r.MoreWakes != 2 || len(r.Culprits) != 1 {
		t.Errorf("%+v", r)
	}
}

// A name in letters other than ours is a name too, and stays after a restart.
func TestVMNamesInOtherScripts(t *testing.T) {
	if a, b := vmKey("虚拟机"), vmKey("服务器"); a == b || a == "" || vmKey(a) != a {
		t.Errorf("%q %q", a, b)
	}
}

func rawAt(at *Attribution) json.RawMessage {
	b, _ := json.Marshal(at)
	return b
}

func TestNameOfUnraidsOwnServices(t *testing.T) {
	for _, c := range []struct {
		cmd     string
		parents []string
		want    string
	}{
		{"smartctl -a -j /dev/sdb", []string{"/bin/sh -c smartctl -a -j /dev/sdb;", "/usr/local/bin/node /usr/local/unraid-api/dist/main.js"}, "Unraid API"},
		{"/usr/bin/docker pull x", []string{"/usr/bin/php /usr/local/emhttp/plugins/dynamix.docker.manager/scripts/dockerupdate", "/usr/bin/php /usr/local/emhttp/plugins/ca.update.applications/scripts/updateDocker.php"}, "Plugin ca.update.applications"},
		{"/usr/bin/docker pull x", []string{"/usr/bin/php /usr/local/emhttp/plugins/dynamix.docker.manager/scripts/dockerupdate", "/usr/sbin/crond"}, "Plugin dynamix.docker.manager"},
	} {
		if got := whoLabel(procKey("x", "", c.cmd, c.parents), nil); got != c.want {
			t.Errorf("%v: %q, want %q", c.parents, got, c.want)
		}
	}
}
