package attrib

import (
	"encoding/binary"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const sshTTL = 10 * time.Minute

type sshEnt struct {
	addr string
	exp  time.Time
}

// sshSessionUser returns the user of an sshd session process command line: "sshd-session: alice@pts/0",
// "sshd-session: alice@notty" or the older "sshd: alice@pts/0". The privileged/pre-auth variants
// ("sshd: alice [priv]", "[accepted]", "[postauth]", "[listener]") are not sessions.
func sshSessionUser(label string) (string, bool) {
	rest, ok := strings.CutPrefix(label, "sshd-session: ")
	if !ok {
		if rest, ok = strings.CutPrefix(label, "sshd: "); !ok {
			return "", false
		}
	}
	rest = strings.TrimSpace(rest)
	if strings.ContainsAny(rest, " []") {
		return "", false
	}
	user, tty, ok := strings.Cut(rest, "@")
	if !ok || user == "" || tty == "" {
		return "", false
	}
	return user, true
}

// sshRemote names the client of the live sshd session process pid, "ssh alice from 192.0.2.9".
func (r *ProcResolver) sshRemote(pid, ppid int, user string) string {
	addr := r.peer(pid, ppid)
	switch {
	case addr == "":
		return ""
	case user == "":
		return "ssh from " + addr
	}
	return "ssh " + user + " from " + addr
}

// peer finds the address of the client that the live process pid works for. No external command: the TCP socket the process holds (/proc/<pid>/fd -> socket:[inode], the process
// itself first, then its parent ppid, which for ssh is the privileged sshd) is looked up in /proc/net/tcp and tcp6. The result,
// including "not found", is cached per pid for 10 minutes. It never fails: unknown is "".
func (r *ProcResolver) peer(pid, ppid int) string {
	now := r.now()
	r.mu.Lock()
	if e, ok := r.ssh[pid]; ok && now.Before(e.exp) {
		r.mu.Unlock()
		return e.addr
	}
	if !r.sshScans.take(now, maxScansPerSec) { // any program can call itself "sshd: a@b"
		r.mu.Unlock()
		return ""
	}
	r.mu.Unlock()
	addr := r.ops.SSHAddr(pid, ppid)
	r.mu.Lock()
	capMap(r.ssh, 256, func(e sshEnt) bool { return !now.Before(e.exp) })
	r.ssh[pid] = sshEnt{addr, now.Add(sshTTL)}
	r.mu.Unlock()
	return addr
}

func (r *ProcResolver) sshClientAddr(pid, ppid int) string {
	var table map[string]string
	for _, p := range []int{pid, ppid} {
		if p <= 1 {
			continue
		}
		inodes := r.socketInodes(p)
		if len(inodes) == 0 {
			continue
		}
		if table == nil {
			table = r.tcpRemotes()
		}
		for _, ino := range inodes {
			if a, ok := table[ino]; ok {
				return a
			}
		}
	}
	return ""
}

// socketInodes lists the socket inodes held in the fd table of pid.
func (r *ProcResolver) socketInodes(pid int) []string {
	dir := filepath.Join(r.root, strconv.Itoa(pid), "fd")
	var out []string
	for _, n := range fdNames(dir, maxFDs) {
		t, err := r.readlink(filepath.Join(dir, n))
		if err != nil {
			continue
		}
		if ino, ok := strings.CutSuffix(strings.TrimPrefix(t, "socket:["), "]"); ok && strings.HasPrefix(t, "socket:[") {
			out = append(out, ino)
		}
	}
	return out
}

// tcpRemotes maps socket inode -> remote address for every ESTABLISHED connection.
func (r *ProcResolver) tcpRemotes() map[string]string {
	m := map[string]string{}
	for _, f := range []string{"net/tcp", "net/tcp6"} {
		if b, err := os.ReadFile(filepath.Join(r.root, f)); err == nil {
			parseNetTCP(string(b), m)
		}
	}
	return m
}

// parseNetTCP reads /proc/net/tcp or tcp6 text into m. Columns: sl local rem st tx:rx tr:when retrnsmt uid timeout inode.
// Addresses are hex words in host (little-endian) byte order; an IPv4-mapped IPv6 address is shown as IPv4.
func parseNetTCP(text string, m map[string]string) {
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) < 10 || f[3] != "01" { // header, short lines, anything but ESTABLISHED
			continue
		}
		if a, ok := parseHexAddr(f[2]); ok {
			m[f[9]] = a
		}
	}
}

func parseHexAddr(s string) (string, bool) {
	hexAddr, _, ok := strings.Cut(s, ":")
	if !ok || (len(hexAddr) != 8 && len(hexAddr) != 32) {
		return "", false
	}
	var b [16]byte
	for i := 0; i < len(hexAddr)/8; i++ {
		v, err := strconv.ParseUint(hexAddr[i*8:i*8+8], 16, 32)
		if err != nil {
			return "", false
		}
		binary.LittleEndian.PutUint32(b[i*4:], uint32(v))
	}
	if len(hexAddr) == 8 {
		return netip.AddrFrom4([4]byte(b[:4])).String(), true
	}
	return netip.AddrFrom16(b).Unmap().String(), true
}
