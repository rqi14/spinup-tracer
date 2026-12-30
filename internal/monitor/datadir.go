package monitor

import (
	"log"
	"os"
	"path/filepath"
	"strings"
)

// DefaultDataDir returns where the history goes when the user set no directory: appdata/spinuptracer on the SSD
// pool that holds the appdata share, "" if there is no such place (then nothing is persisted). Creating an appdata
// folder on any other pool would spread the share over two pools and end its exclusive access.
//
// old is the directory versions up to 2026.12.26c used, when it differs: they took the first SSD pool.
// shareCfg is the share's settings file, /boot/config/shares/appdata.cfg.
func DefaultDataDir(disksIni, shareCfg string) (dir, old string) {
	b, err := os.ReadFile(disksIni)
	if err != nil {
		return "", ""
	}
	at := func(pool string) string { return "/mnt/" + pool + "/appdata/spinuptracer" }
	var pools []string
	for _, s := range parseINI(string(b)) {
		if s.kv["type"] == "Cache" && s.kv["rotational"] == "0" && s.kv["fsStatus"] == "Mounted" {
			pools = append(pools, s.name)
		}
	}
	if len(pools) == 0 {
		return "", ""
	}
	first := at(pools[0])
	pool := sharePool(shareCfg)
	if pool == "" || pool == pools[0] {
		return first, ""
	}
	for _, p := range pools {
		if p == pool {
			return at(p), first
		}
	}
	return "", first // on a hard disk pool, or one that is not mounted
}

// sharePool returns the primary pool of the share with this settings file; "" = no settings, or it lives on the array.
func sharePool(cfg string) string {
	b, err := os.ReadFile(cfg)
	if err != nil {
		return ""
	}
	kv := map[string]string{}
	for _, l := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok {
			kv[k] = strings.Trim(v, `"`)
		}
	}
	if u := kv["shareUseCache"]; u == "" || u == "no" {
		return ""
	}
	if p := kv["shareCachePool"]; p != "" {
		return p
	}
	return "cache" // settings from before multiple pools existed
}

// MoveDataDir moves the history from old to dir and removes old, and the appdata folder above it, if that leaves them
// empty. When both hold a history the newer one is used and the other kept as state.json.old. It returns the directory
// to use: old, if its history could not be moved. Both are only used through DirStore, which follows no links.
func MoveDataDir(old, dir string) string {
	if fi, err := os.Lstat(dir); err == nil {
		if from, err := os.Stat(old); !fi.IsDir() || err == nil && os.SameFile(fi, from) {
			return dir // a link, or one folder with two names
		}
	}
	r, err := DirStore(old).open()
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("spinuptracer: not looking for an older history: %v", err)
		}
		return dir
	}
	defer r.Close()
	if from, err := r.Lstat(stateName); err == nil && from.Mode().IsRegular() {
		use, name := old, stateName
		if to, err := os.Lstat(filepath.Join(dir, stateName)); err == nil && to.ModTime().After(from.ModTime()) {
			use, name = dir, stateName+".old"
		}
		b, err := DirStore(old).Load()
		if err == nil {
			err = DirStore(dir).write(name, b, true)
		}
		if err != nil {
			log.Printf("spinuptracer: moving the history: %v", err)
			return use
		}
		if err := r.Remove(stateName); err != nil { // the new one is complete: use it
			log.Printf("spinuptracer: removing the moved history: %v", err)
		}
		log.Printf("spinuptracer: moved the history from %s to %s, where the appdata share is", old, dir)
	}
	r.Close()                  // Windows removes no open folder
	if os.Remove(old) == nil { // fails unless empty
		_ = os.Remove(filepath.Dir(old))
	}
	return dir
}
