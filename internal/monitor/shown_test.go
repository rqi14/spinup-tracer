package monitor

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestSortDisks(t *testing.T) {
	l := []string{"parity2", "disk10", "disk2", "cache", "parity", "disk1"}
	if sortDisks(l); !slices.Equal(l, []string{"cache", "disk1", "disk2", "disk10", "parity", "parity2"}) {
		t.Error(l)
	}
}

// The files of a wake-up, the most telling first.
func TestFilesOf(t *testing.T) {
	for _, c := range []struct {
		name, disk, rec string
		want            []ShownFile
	}{
		{"path", "disk1", `{"files":[{"path":"/mnt/disk1/a/b.mkv","rw":"R"},{"path":"/mnt/disk1/a","rw":"R"}]}`, []ShownFile{{"/mnt/disk1/a/b.mkv", "R"}}},
		{"folder of a looked-up name is in the command", "disk1", `{"trigger":{"name":"b.mkv"},"clients":[{"cmd":"stat '/mnt/disk1/my films/b.mkv'"}]}`, []ShownFile{{"/mnt/disk1/my films/b.mkv", "looked up"}}},
		{"two folders", "disk1", `{"trigger":{"name":"b","write":true},"clients":[{"cmd":"cp /mnt/disk1/x/b /mnt/disk1/y/b"}]}`, []ShownFile{{"…/b", "W"}}},
		{"two words", "disk1", `{"trigger":{"name":"b"},"clients":[{"cmd":"ls /mnt/disk1/x y/b"}]}`, []ShownFile{{"…/b", "looked up"}}},
		{"command", "disk1", `{"clients":[{"cmd":"find /mnt/disk1/x /mnt/disk2/y \"/mnt/user/my z\""}]}`, []ShownFile{{"/mnt/disk1/x", "in the command"}, {"/mnt/user/my z", "in the command"}}},
		{"command of the shell", "disk1", `{"clients":[{"cmd":"find .","parents":["/bin/sh -c find /mnt/disk1/x"]}]}`, []ShownFile{{"/mnt/disk1/x", "in the command"}}},
		{"parity, old and only read", "parity", `{"clients":[{"cmd":"cat /mnt/disk2/y","ops":{"READ":3}}]}`, nil},
		{"parity", "parity", `{"clients":[{"ops":{"WRITE":1},"cmd":"cp a /mnt/disk2/y /mnt/cache/z"}]}`, []ShownFile{{"/mnt/disk2/y", "in the command"}}},
		{"the source on another disk", "disk1", `{"trigger":{"name":"b"},"clients":[{"cmd":"cp /mnt/disk2/b /mnt/disk1/"}]}`, []ShownFile{{"…/b", "looked up"}}},
		{"read and written", "disk1", `{"files":[{"path":"/mnt/disk1/i","rw":"R"},{"path":"/mnt/disk1/i","rw":"W"}]}`, []ShownFile{{"/mnt/disk1/i", "RW"}}},
		{"inode", "disk1", `{"files":[{"ino":"0x1f","rw":"R"}]}`, []ShownFile{{"inode 0x1f", "R"}}},
		{"nothing", "disk1", `{}`, nil},
	} {
		w := Wake{Disk: c.disk, Attribution: json.RawMessage(c.rec)}
		if got := shownFiles(c.disk, w.decoded()); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// The single record and the list say the same, and keep what they do not know.
func TestShownInAPI(t *testing.T) {
	e := newEnv(t, "")
	e.m.wakes = []Wake{{ID: 1, T: e.c.t, Disk: "disk1", Attribution: json.RawMessage(`{"trigger":{"via":"direct","path":"/mnt/disk1/f","who":{"proc":"cat","container":"image:vendor/media"}},"summary":"s"}`),
		extra: map[string]json.RawMessage{"mystery": json.RawMessage("1")}}, {ID: 2, T: e.c.t, Disk: "disk1", Legacy: true}}
	type rec struct {
		Mystery int
		Shown   Shown
	}
	var one rec
	var all struct{ Wakes []rec }
	must(t, json.Unmarshal(get(e.m, "/api/wakes/1").Body.Bytes(), &one))
	must(t, json.Unmarshal(get(e.m, "/api/wakes").Body.Bytes(), &all))
	for _, r := range []rec{one, all.Wakes[1]} {
		if r.Mystery != 1 || r.Shown.Who != "Unnamed container vendor/media" || !slices.Equal(r.Shown.Programs, []string{"cat"}) || r.Shown.Summary != "s" || !slices.Equal(r.Shown.Files, []ShownFile{{"/mnt/disk1/f", "R"}}) {
			t.Errorf("%+v", r)
		}
	}
	if s := all.Wakes[0].Shown; s.Who != "" || s.Summary != "imported from the old log, no attribution recorded" {
		t.Errorf("%+v", s)
	}
}

// Two programs that use the disk at the same moment: only what belongs to the cause is named for it.
func TestOwnOf(t *testing.T) {
	rec := `{"trigger":{"via":"direct","who":{"proc":"rsync","cmd":"rsync -a x y","parents":["/bin/bash /mnt/user/back.sh","crond"]}},
		"clients":[{"proc":"tar","cmd":"tar x","parents":["/bin/bash /mnt/user/other.sh","crond"]},{"proc":"rsync","cmd":"rsync -a x y","parents":["/bin/bash /mnt/user/back.sh","crond"]},
		{"proc":"ffmpeg","cmd":"ffmpeg","container":"media"}],"dirtiers":[{"proc":"cp","cmd":"cp a b","parents":["/bin/bash /mnt/user/back.sh","crond"]}]}`
	w := Wake{Disk: "disk1", Attribution: json.RawMessage(rec)}
	if key := w.groupLocked(); key != "script:back.sh" || !slices.Equal(w.own, []int{1, 3}) {
		t.Errorf("%s %v", key, w.own)
	}
}

func shownFiles(disk string, at *Attribution) []ShownFile {
	if at == nil {
		return nil
	}
	return filesOf(disk, at)
}
