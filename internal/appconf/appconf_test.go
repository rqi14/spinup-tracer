package appconf

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	pool := filepath.ToSlash(t.TempDir())
	const id = "7738148f-fcd0-7979-c7ce-b148e06b3aed.js"
	put(t, pool+"/appdata/jf/data/data/ScheduledTasks/"+id, `{"StartTimeUtc":"2026-12-30T19:15:00.01Z","EndTimeUtc":"2026-12-30T19:20:00Z","Key":"RefreshLibrary","Name":"<b>"}`)
	put(t, pool+"/appdata/jf/data/data/ScheduledTasks/old.js", `{"StartTimeUtc":"2022-12-30T19:15:00Z","EndTimeUtc":"2022-12-30T19:20:00Z","Key":"RefreshLibrary"}`)
	put(t, pool+"/appdata/jf/data/data/ScheduledTasks/bad.js", `{"Key":"<script>"}`)
	put(t, pool+"/appdata/jf/ScheduledTasks/"+id, `[{"Type":"DailyTrigger","TimeOfDayTicks":117000000000}]`)
	put(t, pool+"/appdata/plex/Library/Application Support/Plex Media Server/Preferences.xml",
		`<?xml version="1.0"?><Preferences PlexOnlineToken="SECRET" ButlerStartHour="3" ButlerEndHour="4" ScheduledLibraryUpdatesEnabled="1" ScheduledLibraryUpdateInterval="21600"/>`)
	put(t, pool+"/appdata/bazarr/config/config.yaml", "auth:\n  apikey: SECRET\nsonarr:\n  apikey: SECRET\n  full_update: Daily\n  full_update_day: 6\n  full_update_hour: 3\nradarr:\n  full_update: Manually\n  full_update_hour: 4\n")
	put(t, pool+"/appdata/sonarr/sonarr.db", "x")
	defer func(q func(string, string) [][]string) { query = q }(query)
	query = func(db, sql string) [][]string {
		if strings.Contains(sql, "from Commands") {
			return [][]string{{"RefreshSeries", "2026-12-31 07:38:24.2Z", "2026-12-31 07:38:33Z", "2"}, {"RescanSeries", "2026-12-31 08:00:00Z", "2026-12-31 08:00:09Z", "1"}, {"a b", "", "", ""}}
		}
		return [][]string{{"NzbDrone.Core.Tv.Commands.RefreshSeriesCommand", "720", "2026-12-31 07:38:24.2Z", "2026-12-31 07:38:33Z"}}
	}
	c := func(name, image, dir string) Container {
		return Container{Name: name, Image: image, Mounts: [][2]string{{"/mnt/user/media", "/data"}, {"/mnt/user/appdata/" + dir, "/config"}}}
	}
	got := Read([]Container{c("jf", "lscr.io/linuxserver/jellyfin:latest", "jf"), c("p", "plexinc/pms-docker", "plex"), c("b", "linuxserver/bazarr@sha256:1", "bazarr"),
		c("s", "hotio/sonarr:release", "sonarr"), c("db", "postgres:16", "jf"), c("gone", "jellyfin/jellyfin", "nothing")}, []string{pool})
	b, _ := json.Marshal(got)
	want := `{"b":[{"name":"DiskIndex.sonarr","at":"03:00","days":1},{"name":"DiskIndex.radarr"}],` +
		`"jf":[{"name":"RefreshLibrary","at":"03:15","days":1,"start":1798658100.01,"end":1798658400}],` +
		`"p":[{"name":"Butler","at":"03:00","to":"04:00","days":1},{"name":"LibraryScan","every":360}],` +
		`"s":[{"name":"RefreshSeries","every":720,"start":1798702704.2,"end":1798702713,"sched":true},{"name":"RescanSeries","start":1798704000,"end":1798704009}]}`
	if string(b) != want {
		t.Errorf("got  %s\nwant %s", b, want)
	}
	if strings.Contains(string(b), "SECRET") {
		t.Error("a key got out")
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
