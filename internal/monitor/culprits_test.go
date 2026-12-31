package monitor

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"spinuptracer/internal/attrib"
)

var utc8 = time.FixedZone("x", 8*3600)

// wakeAt builds a stored wake whose attribution is at.
func wakeAt(id int, t float64, disk string, at *Attribution) Wake {
	w := Wake{ID: id, T: t, Observed: t, Disk: disk}
	if at != nil {
		at.Summary = summarize(at, false)
		w.Attribution, _ = json.Marshal(at)
	}
	return w
}

func fuseAt(comm, container string, parents []string, remote string) *Attribution {
	p := attrib.Proc{PID: 1, Comm: comm, Container: container, Parents: parents, Remote: remote}
	return &Attribution{Trigger: &attrib.Access{Via: "fuse", Op: 15, Path: "/mnt/user/x", Proc: p}, Clients: []Client{{Proc: comm, Remote: remote}}}
}

// day0 is some local midnight in utc8, so hour-of-day arithmetic in the tests is exact.
var day0 = float64(1_800_000_000/86400*86400 - 8*3600)

func hr(h float64) float64 { return day0 + h*3600 }

func TestCulpritsGroupingAndOrder(t *testing.T) {
	nightly := []string{"/bin/sh /scripts/nightly.sh", "crond"}
	ws := []Wake{
		wakeAt(1, hr(3.1), "disk1", fuseAt("find", "backup", nightly, "")),
		wakeAt(2, hr(27.2), "disk1", fuseAt("find", "backup", nightly, "")),                        // next night, same cause
		wakeAt(3, hr(27.5), "disk2", fuseAt("find", "backup", nightly, "")),                        // other disk, same cause
		wakeAt(4, hr(10), "disk1", fuseAt("find", "backup", []string{"/bin/sh /other.sh"}, "")),    // other parent: other cause
		wakeAt(5, hr(11), "disk1", fuseAt("smbd[192.0.2.7]", "", nil, "alice@laptop (192.0.2.7)")), // smbd[ip] normalised
		wakeAt(6, hr(12), "disk1", fuseAt("smbd", "", nil, "bob@desk (192.0.2.8)")),
		wakeAt(7, hr(13), "disk1", fuseAt("smbd[192.0.2.9]", "", nil, "carol@tv (192.0.2.9)")),
	}
	got := Culprits(ws, hr(30), 7, "", 20, false, utc8)
	if len(got) != 3 {
		t.Fatalf("groups = %+v", got)
	}
	g := got[0]
	if g.Who != `find in container "backup" ← /bin/sh /scripts/nightly.sh` || g.Count != 3 || g.Kind != "user-share" {
		t.Errorf("top = %+v", g)
	}
	if g.PerDisk["disk1"] != 2 || g.PerDisk["disk2"] != 1 || g.First != hr(3.1) || g.Last != hr(27.5) {
		t.Errorf("per disk / first / last: %+v", g)
	}
	if g.Example.ID != 3 || !strings.HasPrefix(g.Example.Summary, "find in container") {
		t.Errorf("example = %+v", g.Example)
	}
	// Hours are local to the pinned zone: 03:06 -> 3, 27:12 -> 03, 27:30 -> 03.
	if g.Hours[3] != 3 || sum(g.Hours[:]) != 3 {
		t.Errorf("hours = %v", g.Hours)
	}
	smb := got[1]
	if smb.Who != "smbd" || smb.Count != 3 || len(smb.Remotes) != 3 {
		t.Errorf("smb group = %+v", smb)
	}
}

func sum(a []int) (n int) {
	for _, x := range a {
		n += x
	}
	return
}

func TestCulpritsWriteBackIsAttributedToTheDirtier(t *testing.T) {
	at := &Attribution{LookbackS: 60,
		Trigger:  &attrib.Access{T: 10, Via: "kernel", Write: true, Proc: attrib.Proc{Comm: "kworker", Kernel: true}},
		Dirtiers: []Client{{Proc: "kworker/1:0", Kernel: true}, {Proc: "qbittorrent-nox", Container: "qbittorrent", Parents: []string{"s6-svscan"}}}}
	kernelOnly := &Attribution{Trigger: at.Trigger, Dirtiers: []Client{{Proc: "kworker/1:0", Kernel: true}}}
	ws := []Wake{wakeAt(1, hr(1), "disk1", at), wakeAt(2, hr(2), "disk1", at), wakeAt(3, hr(3), "disk1", kernelOnly)}
	got := Culprits(ws, hr(5), 7, "", 20, false, utc8)
	if len(got) != 2 || got[0].Kind != "write-back" || got[0].Who != `qbittorrent-nox in container "qbittorrent" ← s6-svscan` || got[0].Count != 2 {
		t.Fatalf("got %+v", got)
	}
	if got[1].Kind != "kernel" || got[1].Who != "kernel threads (no user process seen)" {
		t.Errorf("kernel-only group = %+v", got[1])
	}
}

func TestCulpritsNoIOAndOldFormats(t *testing.T) {
	noio := &Attribution{Execs: []ExecCount{{Exe: "hdparm", Background: true}, {Exe: "smartctl", Container: "tools", Parents: []string{"/bin/bash /boot/h.sh"}}}}
	noUnknown := &Attribution{Execs: []ExecCount{{Exe: "hdparm", Background: true}}}
	empty := &Attribution{}
	oldClients := json.RawMessage(`{"clients":[{"proc":"ffprobe","container":"bazarr","cmd":"x","ops":{"READ":7},"total":7,"hits":6}],"inodes":[{"dev":"9,1","ino":"0x1","rw":"R","n":1}],"block_kb":{"R":1,"W":0,"other":0},"execs":[]}`)
	paused := wakeAt(5, hr(5), "disk1", nil)
	paused.Paused = true
	ws := []Wake{
		wakeAt(1, hr(1), "disk1", noio),
		wakeAt(2, hr(2), "disk1", noUnknown),
		wakeAt(3, hr(3), "disk1", empty),
		{ID: 4, T: hr(4), Disk: "disk1", Attribution: oldClients},
		paused,
		{ID: 6, T: hr(6), Disk: "disk1", Legacy: true, Attribution: json.RawMessage("null")},
	}
	by := map[string]Culprit{}
	for _, c := range Culprits(ws, hr(10), 7, "", 20, false, utc8) {
		by[c.Kind+"|"+c.Who] = c
	}
	for _, k := range []string{
		`no-io|smartctl in container "tools" ← /bin/bash /boot/h.sh`,
		"no-io/unknown|no I/O seen, program unknown",
		`user-share|ffprobe in container "bazarr"`, // old record: first client; via unknown -> direct below
		"unattributed|unattributed",
	} {
		if _, ok := by[k]; !ok && k != `user-share|ffprobe in container "bazarr"` {
			t.Errorf("missing group %q in %v", k, keys(by))
		}
	}
	if c := by["unattributed|unattributed"]; c.Count != 2 {
		t.Errorf("paused and null records are both unattributed: %+v", c)
	}
	if c := by[`direct|ffprobe in container "bazarr"`]; c.Count != 1 || !strings.Contains(c.Example.Summary, "older record") {
		t.Errorf("old-format fallback: %+v", by)
	}
	if c := by["no-io/unknown|no I/O seen, program unknown"]; c.Count != 2 {
		t.Errorf("background-only execs and an empty record: %+v", c)
	}
}

func keys(m map[string]Culprit) (k []string) {
	for x := range m {
		k = append(k, x)
	}
	return
}

func TestCulpritsFiltersExpectedDiskLimitWindow(t *testing.T) {
	a := fuseAt("a", "", nil, "")
	b := fuseAt("b", "", nil, "")
	c := fuseAt("c", "", nil, "")
	exp := wakeAt(1, hr(1), "disk1", a)
	exp.Expected = true
	ws := []Wake{exp, wakeAt(2, hr(2), "disk1", a), wakeAt(3, hr(3), "disk2", b), wakeAt(4, hr(4), "disk1", c), wakeAt(5, hr(-24*10), "disk1", c)}
	now := hr(10)
	if got := Culprits(ws, now, 7, "", 20, false, utc8); len(got) != 3 || got[0].Count != 1 {
		t.Errorf("expected wake excluded and the 10-day-old wake outside the window: %+v", got)
	}
	for _, g := range Culprits(ws, now, 7, "", 20, false, utc8) {
		if g.Who == "a" && g.Count != 1 {
			t.Errorf("a counted the expected wake: %+v", g)
		}
	}
	for _, g := range Culprits(ws, now, 7, "", 20, true, utc8) {
		if g.Who == "a" && g.Count != 2 {
			t.Errorf("expected=1 must include it: %+v", g)
		}
	}
	if got := Culprits(ws, now, 7, "disk2", 20, false, utc8); len(got) != 1 || got[0].Who != "b" {
		t.Errorf("disk filter: %+v", got)
	}
	if got := Culprits(ws, now, 7, "", 2, false, utc8); len(got) != 2 {
		t.Errorf("limit: %d groups", len(got))
	}
	if got := Culprits(ws, now, 30, "", 20, false, utc8); got[0].Who != "c" || got[0].Count != 2 {
		t.Errorf("30-day window includes the old wake: %+v", got)
	}
}

func TestCulpritsRemotesCappedAtFive(t *testing.T) {
	var ws []Wake
	for i := 0; i < 8; i++ {
		ws = append(ws, wakeAt(i+1, hr(float64(i)), "disk1", fuseAt("smbd", "", nil, "u@m"+string(rune('a'+i)))))
	}
	got := Culprits(ws, hr(20), 7, "", 20, false, utc8)
	if len(got) != 1 || got[0].Count != 8 || len(got[0].Remotes) != 5 {
		t.Errorf("got %+v", got)
	}
}

func TestUnattributedListedAfterRealCauses(t *testing.T) {
	var ws []Wake
	for i := 0; i < 5; i++ { // many unattributed, one real cause
		ws = append(ws, Wake{ID: i + 1, T: 1000 + float64(i), Disk: "disk1"})
	}
	ws = append(ws, Wake{ID: 9, T: 900, Disk: "disk1", Attribution: json.RawMessage(
		`{"trigger":{"disk":true,"via":"fuse","who":{"proc":"cat"}},"clients":[{"proc":"cat","via":"fuse","n":1}]}`)})
	got := Culprits(ws, 1100, 7, "", 10, false, time.UTC)
	if len(got) < 2 || got[0].Kind == "unattributed" || got[len(got)-1].Kind != "unattributed" {
		t.Fatalf("order = %+v", got)
	}
}

func TestNearestSkipsWrappers(t *testing.T) {
	for want, parents := range map[string][]string{
		"/bin/bash /x/scan.sh":   {"/bin/timeout 30 find /data", "nice -n 19 find /data", "/bin/bash /x/scan.sh", "crond"},
		"/bin/timeout 30 find /": {"/bin/timeout 30 find /"},
		"":                       nil,
	} {
		if got := nearest(parents); got != want {
			t.Errorf("%q: got %q, want %q", parents, got, want)
		}
	}
}

func TestShortCause(t *testing.T) {
	for want, c := range map[string]cause{
		"Container backup (find)":                         {kind: "direct", name: "find", container: "backup", parent: "/x.sh"},
		"Container media":                                 {kind: "direct", name: "media", container: "media"},
		"SSH commands (mkdir, chown)":                     {kind: "direct", name: "chown", origin: "(ssh)", job: "mkdir, chown"},
		"SSH commands from 192.0.2.9 (mkdir, chown, cat)": {kind: "write-back", name: "cat", origin: "(ssh)", job: "mkdir, chown", remotes: []string{"ssh root from 192.0.2.9"}},
		"SSH commands (rm)":                               {kind: "direct", name: "rm", origin: "(ssh)"},
		"Network access from alice@laptop (smbd)":         {kind: "user-share", name: "smbd", origin: "(host)", remotes: []string{"alice@laptop"}},
		"Scheduled job rsync (mv)":                        {kind: "direct", name: "mv", origin: "(cron)", job: "rsync"},
		"Script nightly.sh (cat)":                         {kind: "write-back", name: "cat", origin: "in nightly.sh"},
		"Program smartctl, probably":                      {kind: "no-io", name: "smartctl", origin: "(host)"},
		"The system itself":                               {kind: "kernel"},
		"Cause unknown":                                   {kind: "unattributed"},
	} {
		if got := title(c); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// Culprits is what the tests in this package were written against: the ungrouped list, cut to limit.
func Culprits(wakes []Wake, now float64, days int, disk string, limit int, expected bool, loc *time.Location) []Culprit {
	l, _ := culprits(wakes, now, days, disk, expected, loc)
	return l[:min(limit, len(l))]
}

// title is the cause as the command line prints it.
func title(c cause) string {
	who, programs := c.short()
	if len(programs) > 0 {
		who += " (" + strings.Join(programs, ", ") + ")"
	}
	return who
}
