package appconf

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func put(t *testing.T, name, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRead(t *testing.T) {
	defer func(l *time.Location) { time.Local = l }(time.Local)
	time.Local = time.FixedZone("", 8*3600)
	pool := filepath.ToSlash(t.TempDir())
	const id = "7738148f-fcd0-7979-c7ce-b148e06b3aed.js"
	put(t, pool+"/appdata/jf/data/data/ScheduledTasks/"+id, `{"StartTimeUtc":"2026-12-30T19:15:00.01Z","EndTimeUtc":"2026-12-30T19:20:00Z","Key":"RefreshLibrary","Name":"<b>"}`)
	put(t, pool+"/appdata/jf/data/data/ScheduledTasks/old.js", `{"StartTimeUtc":"2022-12-30T19:15:00Z","EndTimeUtc":"2022-12-30T19:20:00Z","Key":"RefreshLibrary"}`)
	put(t, pool+"/appdata/jf/data/data/ScheduledTasks/bad.js", `{"Key":"<script>"}`)
	put(t, pool+"/appdata/jf/ScheduledTasks/"+id, `[{"Type":"DailyTrigger","TimeOfDayTicks":117000000000}]`)
	put(t, pool+"/appdata/plex/Library/Application Support/Plex Media Server/Preferences.xml",
		`<?xml version="1.0"?><Preferences PlexOnlineToken="SECRET" ButlerStartHour="3" ButlerEndHour="4" ScheduledLibraryUpdatesEnabled="1" ScheduledLibraryUpdateInterval="21600"/>`)
	put(t, pool+"/appdata/bazarr/config/config.yaml", "general:\n  use_sonarr: true\n  use_radarr: true\nauth:\n  apikey: SECRET\nsonarr:\n  apikey: SECRET\n  full_update: Daily\n  full_update_day: 6\n  full_update_hour: 3\nradarr:\n  full_update: Manually\n  full_update_hour: 4\n")
	put(t, pool+"/appdata/sonarr/sonarr.db", "x")
	put(t, pool+"/appdata/sonarr/sonarr.db-shm", "x")
	put(t, pool+"/appdata/stopped/sonarr.db", "x") // not open: sqlite3 would leave files beside it
	defer func(q func(string, string) [][]string) { query = q }(query)
	query = func(db, sql string) [][]string {
		if strings.Contains(sql, "from Commands") {
			return [][]string{{"RefreshSeries", "2026-12-31 07:38:24.2Z", "2026-12-31 07:38:33Z", "2"}, {"RescanSeries", "2026-12-31 08:00:00Z", "2026-12-31 08:00:09Z", "1"}, {"a b", "", "", ""}}
		}
		return [][]string{{"NzbDrone.Core.Tv.Commands.RefreshSeriesCommand", "720", "2026-12-31 07:38:24.2Z", "2026-12-31 07:38:33Z"}}
	}
	c := func(name, image, dir string) Container {
		return Container{Name: name, Image: image, Mounts: [][2]string{{"/mnt/user/media", "/data"}, {"/mnt/user/appdata/" + dir, "/config"}}, Zone: func() *time.Location { return time.Local }}
	}
	got := Read([]Container{c("jf", "lscr.io/linuxserver/jellyfin:latest", "jf"), c("p", "plexinc/pms-docker", "plex"), c("b", "linuxserver/bazarr@sha256:1", "bazarr"),
		c("s", "hotio/sonarr:release", "sonarr"), c("s2", "hotio/sonarr:release", "stopped"), c("db", "postgres:16", "jf"), c("gone", "jellyfin/jellyfin", "nothing")}, []string{pool})
	b, _ := json.Marshal(got)
	want := `{"b":[{"name":"DiskIndex.sonarr","at":"03:00","days":1},{"name":"DiskIndex.radarr"}],` +
		`"jf":[{"name":"RefreshLibrary","at":"03:15","days":1,"start":1798658100.01,"end":1798658400,"sched":true}],` +
		`"p":[{"name":"Butler","at":"03:00","to":"04:00","days":1},{"name":"LibraryScan","every":360}],` +
		`"s":[{"name":"RefreshSeries","every":720,"start":1798702704.2,"end":1798702713,"sched":true},{"name":"RescanSeries","start":1798704000,"end":1798704009}]}`
	if string(b) != want {
		t.Errorf("got  %s\nwant %s", b, want)
	}
	if strings.Contains(string(b), "SECRET") {
		t.Error("a key got out")
	}
}

// The app means its own clock, the page that of the server.
func TestOurTime(t *testing.T) {
	now := time.Date(2026, 7, 1, 12, 0, 0, 0, time.FixedZone("", 8*3600))
	run := float64(time.Date(2026, 6, 30, 19, 16, 0, 0, time.UTC).Unix())
	for _, c := range []struct {
		zone     *time.Location
		at, to   string
		want     string
		schedule bool
	}{
		{time.UTC, "19:15", "", "03:15", true}, {time.UTC, "22:00", "01:30", "06:00-09:30", false}, {now.Location(), "03:15", "", "03:15", true},
		{now.Location(), "14:00", "", "14:00", false}, {nil, "03:15", "", "", false},
	} {
		l := []Task{{Name: "x", At: c.at, To: c.to, Days: 1, Start: run}}
		ourTime(l, c.zone, now)
		if got := strings.TrimSuffix(l[0].At+"-"+l[0].To, "-"); got != c.want || l[0].Sched != c.schedule {
			t.Errorf("%v %s: %s %v", c.zone, c.at, got, l[0].Sched)
		}
	}
}

// Nothing outside the SSD pools is looked at, not even by way of a link.
func TestOnPool(t *testing.T) {
	pool := filepath.ToSlash(t.TempDir())
	other := filepath.ToSlash(t.TempDir())
	put(t, pool+"/appdata/a/x", "")
	put(t, other+"/appdata/b/x", "")
	for dir, want := range map[string]string{"/mnt/user/appdata/a": pool + "/appdata/a", pool + "/appdata/a": pool + "/appdata/a",
		"/mnt/user/appdata/b": "", other + "/appdata/b": "", "/mnt/user/../../etc": "", pool: "", "": ""} {
		if got := onPool(dir, []string{pool}); got != want {
			t.Errorf("%s: %s", dir, got)
		}
	}
	if os.Symlink(other+"/appdata/b", pool+"/appdata/link") == nil && onPool("/mnt/user/appdata/link", []string{pool}) != "" {
		t.Error("followed a link")
	}
}
