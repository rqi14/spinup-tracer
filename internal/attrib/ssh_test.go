package attrib

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

const tcpHeader = "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n"

func tcpLine(sl int, remote, st string, inode int) string {
	return "   " + strconv.Itoa(sl) + ": 0100007F:0016 " + remote + " " + st + " 00000000:00000000 02:000A7214 00000000     0        0 " + strconv.Itoa(inode) + " 2 0000000000000000 20 4 30 10 -1\n"
}

func TestParseNetTCP(t *testing.T) {
	m := map[string]string{}
	parseNetTCP(tcpHeader+tcpLine(0, "090200C0:C350", "01", 101)+tcpLine(1, "090200C0:C351", "0A", 102)+"garbage\n", m)
	parseNetTCP(tcpHeader+
		tcpLine(0, "0000000000000000FFFF00000A0200C0:C350", "01", 201)+ // IPv4-mapped 192.0.2.10
		tcpLine(1, "B80D0120000000000000000001000000:C350", "01", 202)+ // 2001:db8::1
		tcpLine(2, "00000000000000000000000001000000:C350", "01", 203)+ // ::1
		tcpLine(3, "XYZ:1", "01", 204), m)
	want := map[string]string{"101": "192.0.2.9", "201": "192.0.2.10", "202": "2001:db8::1", "203": "::1"}
	if len(m) != len(want) {
		t.Fatalf("%v", m)
	}
	for k, v := range want {
		if m[k] != v {
			t.Errorf("inode %s = %q, want %q", k, m[k], v)
		}
	}
}

func TestSSHSessionUser(t *testing.T) {
	for in, want := range map[string]string{
		"sshd-session: alice@pts/0": "alice", "sshd-session: alice@notty": "alice", "sshd: alice@pts/3": "alice", "sshd: bob@notty ": "bob",
	} {
		if u, ok := sshSessionUser(in); !ok || u != want {
			t.Errorf("%q -> %q %v", in, u, ok)
		}
	}
	for _, in := range []string{"sshd: alice [priv]", "sshd-session: alice [priv]", "sshd-session: alice [accepted]", "sshd: alice [postauth]",
		"sshd: /usr/sbin/sshd -D [listener] 0 of 10-100 startups", "sshd-session: alice", "sshd: @pts/0", "bash", "sshd-session: alice@pts/0 extra"} {
		if u, ok := sshSessionUser(in); ok {
			t.Errorf("%q must not be a session (got %q)", in, u)
		}
	}
}

// sshTree: sshd listener 250 <- [priv] 299 <- session 300 <- bash 310 <- find 320. fds is pid -> socket inode.
func sshTree(t *testing.T, fds map[int]int, tcp, tcp6 string) (*ProcResolver, string) {
	t.Helper()
	root := t.TempDir()
	fakeProc(t, root, 250, 1, "sshd: /usr/sbin/sshd -D [listener]\x00", "sshd", "0::/\n", 0)
	fakeProc(t, root, 299, 250, "sshd-session: alice [priv]\x00", "sshd-session", "0::/\n", 0)
	fakeProc(t, root, 300, 299, "sshd-session: alice@pts/0\x00", "sshd-session", "0::/\n", 0)
	fakeProc(t, root, 310, 300, "-bash\x00", "bash", "0::/\n", 0)
	fakeProc(t, root, 320, 310, "find\x00/mnt/disk1\x00", "find", "0::/\n", 0)
	links := map[string]string{}
	for pid, ino := range fds {
		fd := filepath.Join(root, strconv.Itoa(pid), "fd")
		writeFile(t, filepath.Join(fd, "3"), "")
		writeFile(t, filepath.Join(fd, "4"), "")
		links[filepath.Join(fd, "3")] = "socket:[" + strconv.Itoa(ino) + "]"
		links[filepath.Join(fd, "4")] = "/dev/null"
	}
	writeFile(t, filepath.Join(root, "net", "tcp"), tcp)
	writeFile(t, filepath.Join(root, "net", "tcp6"), tcp6)
	r := NewProcResolver(root, "")
	r.readlink = func(p string) (string, error) {
		if v, ok := links[p]; ok {
			return v, nil
		}
		return "", errNoLink
	}
	return r, root
}

func TestSSHRemoteFromSessionSocket(t *testing.T) {
	tcp := tcpHeader + tcpLine(0, "090200C0:C350", "01", 777)
	r, _ := sshTree(t, map[int]int{300: 777}, tcp, tcpHeader)
	p := r.Lookup(320, "find")
	if p.Remote != "ssh alice from 192.0.2.9" {
		t.Fatalf("remote = %q (parents %v)", p.Remote, p.Parents)
	}
	if len(p.Parents) < 3 || p.Parents[1] != "sshd-session: alice@pts/0" {
		t.Errorf("parents = %v", p.Parents)
	}
}

func TestSSHRemoteFallsBackToPrivilegedParentAndTCP6(t *testing.T) {
	tcp6 := tcpHeader + tcpLine(0, "0000000000000000FFFF00000A0200C0:C350", "01", 888)
	r, _ := sshTree(t, map[int]int{299: 888}, tcpHeader, tcp6) // only the [priv] parent holds the socket
	if p := r.Lookup(320, "find"); p.Remote != "ssh alice from 192.0.2.10" {
		t.Errorf("v4-mapped via parent: %q", p.Remote)
	}
	r2, _ := sshTree(t, map[int]int{300: 889}, tcpHeader, tcpHeader+tcpLine(0, "B80D0120000000000000000001000000:C350", "01", 889))
	if p := r2.Lookup(320, "find"); p.Remote != "ssh alice from 2001:db8::1" {
		t.Errorf("v6: %q", p.Remote)
	}
}

func TestSSHRemoteUnknownIsEmptyNeverAnError(t *testing.T) {
	tcp := tcpHeader + tcpLine(0, "090200C0:C350", "01", 777)
	// No socket match.
	r, _ := sshTree(t, map[int]int{300: 5}, tcp, tcpHeader)
	if p := r.Lookup(320, "find"); p.Remote != "" || len(p.Parents) == 0 {
		t.Errorf("no match: %q %v", p.Remote, p.Parents)
	}
	// Connection not ESTABLISHED.
	r, _ = sshTree(t, map[int]int{300: 777}, tcpHeader+tcpLine(0, "090200C0:C350", "06", 777), tcpHeader)
	if p := r.Lookup(320, "find"); p.Remote != "" {
		t.Errorf("not established: %q", p.Remote)
	}
	// No fd directory, no /proc/net files at all.
	r, root := sshTree(t, nil, "", "")
	removeAll(t, filepath.Join(root, "net"))
	if p := r.Lookup(320, "find"); p.Remote != "" {
		t.Errorf("nothing readable: %q", p.Remote)
	}
	// The session is already gone: ancestors come from the fork/exec table, nothing can be read.
	r = NewProcResolver(t.TempDir(), "")
	r.NoteFork(1, 300, "sshd-session")
	r.NoteExec(300, "sshd-session: alice@pts/0")
	r.NoteFork(300, 310, "bash")
	r.NoteFork(310, 320, "find")
	if p := r.Lookup(320, "find"); p.Remote != "" {
		t.Errorf("gone session: %q", p.Remote)
	}
}

func TestSSHRemoteCachedPerPidForTenMinutes(t *testing.T) {
	tcp := tcpHeader + tcpLine(0, "090200C0:C350", "01", 777)
	r, root := sshTree(t, map[int]int{300: 777}, tcp, tcpHeader)
	now := time.Unix(1_000_000, 0)
	r.now = func() time.Time { return now }
	if got := r.sshRemote(300, 299, "alice"); got != "ssh alice from 192.0.2.9" {
		t.Fatal(got)
	}
	removeAll(t, filepath.Join(root, "net")) // the table disappears: a cached answer must still be served
	now = now.Add(9 * time.Minute)
	if got := r.sshRemote(300, 299, "alice"); got != "ssh alice from 192.0.2.9" {
		t.Errorf("cache miss inside 10 minutes: %q", got)
	}
	now = now.Add(2 * time.Minute)
	if got := r.sshRemote(300, 299, "alice"); got != "" {
		t.Errorf("after expiry the table is read again: %q", got)
	}
}

var errNoLink = errString("not a symlink")

type errString string

func (e errString) Error() string { return string(e) }

func writeFile(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func removeAll(t *testing.T, p string) {
	t.Helper()
	if err := os.RemoveAll(p); err != nil {
		t.Fatal(err)
	}
}

// A Samba session works for the machine at the other end of its socket. Its name has only 15 characters for the address.
func TestSmbdSessionAddress(t *testing.T) {
	r, root := sshTree(t, map[int]int{330: 777}, tcpHeader+tcpLine(0, "0A0200C0:01BD", "01", 777), tcpHeader)
	fakeProc(t, root, 330, 1, "/usr/sbin/smbd\x00", "smbd[192.0.2.1", "0::/\n", 0)
	if p := r.Lookup(330, "smbd[192.0.2.1"); p.Remote != "192.0.2.10" {
		t.Errorf("%+v", p)
	}
}
