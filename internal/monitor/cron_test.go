package monitor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"spinuptracer/internal/attrib"
)

func TestParseCron(t *testing.T) {
	for line, want := range map[string]string{ // words | key
		`50 2 * * * /usr/local/emhttp/plugins/user.scripts/startCustom.php "/boot/config/plugins/user.scripts/scripts/nightly copy/script" > /dev/null 2>&1`: "daily 02:50|script:nightly copy",
		`40 3 * * * /usr/local/emhttp/plugins/some.mover/mover start |& logger -t move`:                                                                      "daily 03:40|plugin:some.mover",
		`0 3 * * * php /usr/local/emhttp/plugins/appdata.backup/scripts/backup.php scheduled > /dev/null 2>&1`:                                               "daily 03:00|plugin:appdata.backup",
		`*/5 * * * * /opt/a.sh`:                              "every 5 minutes|script:a.sh",
		`* * * * * /bin/bash /opt/a.sh`:                      "every minute|script:a.sh",
		`*/1 * * * * true`:                                   "every minute|",
		`17 * * * * /opt/a.sh`:                               "hourly at :17|script:a.sh",
		"30\t4 * *  0   /usr/bin/run-parts /etc/cron.weekly": "Sun 04:30|cron:run-parts",
		`30 4 * * 7 x`:                                       "Sun 04:30|cron:x",
		`30 4 * * sat x`:                                     "30 4 * * sat|cron:x",
		`20 4 1 * * x`:                                       "day 1 of the month, 04:20|cron:x",
		`23 2,5,8 * * * x`:                                   "23 2,5,8 * * *|cron:x",
		`0 1 1 jan * x`:                                      "0 1 1 jan *|cron:x",
		`@daily /opt/a.sh`:                                   "daily 00:00|script:a.sh",
		`# 1 2 * * * x`:                                      "",
		`MAILTO=x`:                                           "",
		``:                                                   "",
		`61 2 * * * x`:                                       "",
		`1 2 * *`:                                            "",
		`1 2 * * *`:                                          "",
		`1-x 2 * * * x`:                                      "",
		`5-1 2 * * * x`:                                      "",
		`*/0 2 * * * x`:                                      "",
		`*/-3 2 * * * x`:                                     "",
		`-5 2 * * * x`:                                       "",
		`1 2 0 * * x`:                                        "",
		`99999999999999999999 2 * * * x`:                     "",
		`*/99999999999 2 1 1 1 x`:                            "*/99999999999 2 1 1 1|cron:x",
		`1 2 * * * x --password hunter2222`:                  "daily 02:01|cron:x",
	} {
		j, ok := parseCron(line)
		got := ""
		if ok {
			w, _ := j.words()
			got = w + "|" + j.key
		}
		if got != want {
			t.Errorf("%s: %q, want %q", line, got, want)
		}
		if strings.Contains(j.cmd, "hunter") {
			t.Error("password kept")
		}
	}
}

func FuzzParseCron(f *testing.F) {
	for _, s := range []string{"50 2 * * * /opt/a.sh", "59/9223372036854775807 23/99 1-31/2 jan-dec sun,7 x", "@daily x", "*/5 * * * 1-5 bash -c 'x'"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if j, ok := parseCron(s); ok {
			j.words()
			j.fires(time.Unix(int64(len(s))*86400*7, 0).UTC())
		}
	})
}

func TestCronFires(t *testing.T) {
	at := func(s string) time.Time {
		x, err := time.Parse("2006-01-02 15:04", s)
		must(t, err)
		return x
	}
	for _, c := range []struct {
		expr, when string
		want       bool
	}{
		{"50 2 * * *", "2026-12-20 02:50", true},
		{"50 2 * * *", "2026-12-20 02:51", false},
		{"0-30/10 2 * * *", "2026-12-20 02:20", true},
		{"0-30/10 2 * * *", "2026-12-20 02:40", false},
		{"5/20 2 * * *", "2026-12-20 02:45", true},
		{"0 0 * * 7", "2026-12-20 00:00", true}, // a Sunday
		{"0 0 * * 1-5", "2026-12-20 00:00", false},
		{"0 0 1 * *", "2026-12-20 00:00", false},
		{"0 0 1 * 0", "2026-12-20 00:00", true}, // either day
		{"0 0 * 1,12 *", "2026-12-20 00:00", true},
		{"0 0 * 1-11 *", "2026-12-20 00:00", false},
	} {
		j, ok := parseCron(c.expr + " x")
		if !ok || j.fires(at(c.when)) != c.want {
			t.Errorf("%s at %s: parsed %v, want %v", c.expr, c.when, ok, c.want)
		}
	}
	j, _ := parseCron("50 2 * * * x")
	for s, want := range map[string]bool{"2026-12-20 02:50": true, "2026-12-20 04:50": true, "2026-12-20 04:53": false, "2026-12-20 02:49": false} {
		if got := j.started(float64(at(s).Unix()), runLen, time.UTC); got != want {
			t.Errorf("%s: %v", s, got)
		}
	}
}

func TestCronMatchedWithWakes(t *testing.T) {
	e, _, _ := adviceEnv(t)
	dir := t.TempDir()
	long := "/opt/long.sh " + strings.Repeat("a", 400)
	twin := "/opt/twin.sh " + strings.Repeat("b", 200)
	must(t, os.WriteFile(filepath.Join(dir, "root"), []byte(`# Generated
50 2 * * * /usr/local/emhttp/plugins/user.scripts/startCustom.php "/boot/config/plugins/user.scripts/scripts/nightly copy/script" > /dev/null 2>&1
40 3 * * * /usr/local/emhttp/plugins/some.mover/mover start |& logger -t move
*/5 * * * * /usr/local/emhttp/plugins/some.mover/mover watchdog
30 4 * * 0 /usr/bin/run-parts /etc/cron.weekly 1> /dev/null
0 5 1 * * /opt/never.sh
* * * * * /usr/local/emhttp/plugins/busy/scripts/monitor
15 6 * * * /bin/bash /opt/named.sh --token abcdefgh12345678
10 7 * * * `+long+"\n0 13 * * * "+twin+"1\n0 14 * * * "+twin+"2\n"), 0o600))
	must(t, os.WriteFile(filepath.Join(dir, "other"), []byte{0xff, 0, '\n', '*'}, 0o600))
	files := []string{dir + "/*", dir + "/missing", "["}
	e.m.o.CronLines = func() []string { return ReadCron(files) }
	id := 0
	add := func(day, hour float64, disk, comm, container string, parents ...string) {
		id++
		e.m.wakes = append(e.m.wakes, wakeAt(id, day0+day*86400+hour*3600, disk, &Attribution{Trigger: &attrib.Access{Via: "direct", Proc: attrib.Proc{Comm: comm, Cmd: comm, Container: container, Parents: parents}}}))
	}
	mover := "/bin/bash /usr/local/emhttp/plugins/some.mover/mover start"
	// once is enough, by the command line of cron
	add(3, 3.7, "disk1", "rsync", "", mover, "/bin/sh -c /usr/local/emhttp/plugins/some.mover/mover start |& logger -t move", "/usr/sbin/crond")
	// the parents of this one end before cron, and the mover has two schedules: not decided
	add(4, 3.7, "disk1", "rsync", "", mover)
	add(5, 4.6, "disk2", "fstrim", "", "/bin/bash /etc/cron.weekly/trim.sh", "/bin/sh -c /usr/bin/run-parts /etc/cron.weekly 1> /dev/null", "/usr/sbin/crond")
	// by name and time; started by hand in the evening it is not the schedule's
	add(6, 6.3, "disk1", "cp", "", "/bin/bash /opt/named.sh --token ***")
	add(6, 6.3, "parity", "cp", "", "/bin/bash /opt/named.sh --token ***")
	add(6, 21, "disk1", "cp", "", "/bin/bash /opt/named.sh")
	add(7, 7.2, "disk1", "cp", "", ("/bin/sh -c " + long)[:attrib.ParentLen], "/usr/sbin/crond")
	add(7, 13, "disk1", "cp", "", ("/bin/sh -c " + twin)[:attrib.ParentLen], "/usr/sbin/crond") // could be either of two
	add(7, 16, "disk1", "cp", "", "/bin/sh -c /opt/long.sh aaa", "/usr/sbin/crond")             // short, so not cut: another command
	// another program of a plugin that has something running every minute: the time says nothing
	add(7, 18, "disk1", "x", "", "/bin/bash /usr/local/emhttp/plugins/busy/scripts/other")
	for d := 0.0; d < 4; d++ { // inside a container: seen, not known
		add(d, 9.5, "disk2", "scan", "media")
	}
	add(8, 2.85, "disk2", "cp", "", "/bin/bash /tmp/user.scripts/tmpScripts/nightly copy/script")
	var got []string
	for _, f := range e.m.advise().Fixed {
		got = append(got, strings.Join([]string{f.At, f.Schedule, f.Who}, "|"))
		if f.Who == "named.sh (script)" && (f.Woke["disk1"] != 1 || f.Woke["parity"] != 1 || f.Days != 1) {
			t.Errorf("%+v", f)
		}
	}
	want := []string{"02:50|daily 02:50|nightly copy (script)", "03:40|daily 03:40|some.mover (plugin)", "04:30|Sun 04:30|trim.sh (script)",
		"06:15|daily 06:15|named.sh (script)", "07:10|daily 07:10|long.sh (cron job)", "09:30||media (container)"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	_, _, body := e.m.Serve("GET", "/api/advice", nil)
	if strings.Contains(string(body), "abcdefgh") || strings.Contains(string(body), "/opt/") {
		t.Errorf("command lines shown: %s", body)
	}
	_, _, body = e.m.Serve("GET", "/api/advice", map[string][]string{"format": {"text"}})
	if !strings.Contains(string(body), "  daily 02:50 (cron)  nightly copy (script)  days: 1  woke: disk2=1") {
		t.Errorf("%s", body)
	}
}
