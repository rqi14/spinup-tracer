package monitor

import (
	"io"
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
// to use: old, if its history could not be moved.
func MoveDataDir(old, dir string) string {
	if fi, err := os.Lstat(dir); err == nil && !fi.IsDir() {
		return dir // a link
	}
	src, dst := filepath.Join(old, "state.json"), filepath.Join(dir, "state.json")
	from, err := os.Lstat(src)
	if err == nil && from.Mode().IsRegular() {
		use := old
		if to, err := os.Lstat(dst); err == nil && to.ModTime().After(from.ModTime()) {
			dst += ".old"
			use = dir
		}
		if err := moveFile(src, dst); err != nil {
			log.Printf("spinuptracer: moving the history: %v", err)
			return use
		}
		log.Printf("spinuptracer: moved the history from %s to %s, where the appdata share is", old, dir)
	}
	if os.Remove(old) == nil { // fails unless empty
		_ = os.Remove(filepath.Dir(old))
	}
	return dir
}

// moveFile copies src to dst (another file system, so no rename) and removes src once the copy is on disk. A dst that is
// there becomes dst.old, but only when the copy is complete.
func moveFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	tmp := dst + ".tmp"
	if err := os.Remove(tmp); err != nil && !os.IsNotExist(err) { // never write through a link that is already there
		return err
	}
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if _, e := os.Lstat(dst); err == nil && e == nil {
		err = os.Rename(dst, dst+".old")
	}
	if err == nil {
		if err = os.Rename(tmp, dst); err != nil {
			_ = os.Rename(dst+".old", dst)
		}
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	in.Close()
	if err := os.Remove(src); err != nil { // the new one is complete: use it
		log.Printf("spinuptracer: removing the moved history: %v", err)
	}
	return nil
}
