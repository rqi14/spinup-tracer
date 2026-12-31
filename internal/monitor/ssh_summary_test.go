package monitor

import (
	"encoding/json"
	"strings"
	"testing"

	"spinuptracer/internal/attrib"
)

func TestSummaryChainCapAndSSHSession(t *testing.T) {
	parents := []string{"-bash", "sshd-session: root@pts/0", "sshd: /usr/sbin/sshd -D [listener]", "p4", "p5", "p6", "p7", "p8"}
	at := &Attribution{Trigger: &attrib.Access{Via: "direct", Meta: true, Path: "/mnt/disk1/x",
		Proc: attrib.Proc{Comm: "find", Parents: parents, Remote: "ssh root from 192.0.2.9"}}}
	want := "find accessed something in /mnt/disk1/x directly on the disk; run over ssh by root from 192.0.2.9"
	if got := summarize(at, ""); got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
	step := []string{"bash -c mkdir -p '/mnt/disk1/x'; chown a:b '/mnt/disk1/x'; cat > '/mnt/di", "sshd-session: root@notty", "sshd: /usr/sbin/sshd"}
	if who, from := describe("cat", "cat", "", "ssh root from 192.0.2.9", step, 0); who+from != "cat; run over ssh by root from 192.0.2.9 in one command with mkdir and chown" {
		t.Error(who + from)
	}
	if got := chain(parents[:4]); strings.Contains(got, "more") {
		t.Errorf("exactly 4 parents need no suffix: %q", got)
	}
	if got := chain(parents[:5]); !strings.HasSuffix(got, " (+1 more)") {
		t.Errorf("5 parents: %q", got)
	}
}

func TestSSHRemoteSurvivesFinalizeAndFullChainIsKept(t *testing.T) {
	e := newEnv(t, "")
	e.m.o.Remote = func(int) string { return "" } // smb logic on, finds nothing: must not erase the ssh origin
	var parents []string
	for _, p := range []string{"-bash", "sshd-session: root@pts/0", "x3", "x4", "x5", "x6", "x7", "x8"} {
		parents = append(parents, p+" "+strings.Repeat("z", 150)) // longer than the summary's 100-char clip
	}
	e.asleepAll()
	e.c.t += 5
	e.m.OnAccess(attrib.Access{T: e.c.t, Dev: dev(9, 1), Disk: true, Bytes: 4096, Path: "/mnt/disk1/a", Via: "direct",
		Proc: attrib.Proc{PID: 5, Comm: "cat", Parents: parents, Remote: "ssh root from 192.0.2.9"}})
	e.m.Observe(allCtr, st("awake", "asleep", "asleep"))
	var at Attribution
	must(t, json.Unmarshal(e.m.wakes[0].Attribution, &at))
	if at.Trigger.Proc.Remote != "ssh root from 192.0.2.9" || at.Clients[0].Remote != "ssh root from 192.0.2.9" {
		t.Errorf("remote lost: %+v / %+v", at.Trigger.Proc.Remote, at.Clients[0].Remote)
	}
	if len(at.Trigger.Proc.Parents) != 8 || len(at.Clients[0].Parents) != 8 {
		t.Errorf("parents = %d / %d", len(at.Trigger.Proc.Parents), len(at.Clients[0].Parents))
	}
	if !strings.Contains(at.Summary, "; run over ssh by root from 192.0.2.9") {
		t.Errorf("summary = %q", at.Summary)
	}
	// Verbose text prints every ancestor, unclipped.
	text := get(e.m, "/api/wakes/1?format=text&verbose=1").Body.String()
	line := ""
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, "started by: ") {
			line = l
		}
	}
	if strings.Count(line, " ← ") != 7 || !strings.Contains(line, strings.Repeat("z", 150)) {
		t.Errorf("verbose chain = %q", line)
	}
	// Culprits: grouped on the nearest parent only, and the ssh origin is listed as a remote.
	cs := Culprits(e.m.wakes, e.c.t+10, 7, "", 20, false, utc8)
	if len(cs) != 1 || !strings.Contains(cs[0].Who, "← -bash") {
		t.Fatalf("culprits = %+v", cs)
	}
	if len(cs[0].Remotes) != 1 || cs[0].Remotes[0] != "ssh root from 192.0.2.9" {
		t.Errorf("remotes = %v", cs[0].Remotes)
	}
	if strings.Contains(cs[0].Who, "sshd-session") {
		t.Errorf("only the nearest parent belongs in the label: %q", cs[0].Who)
	}
}
