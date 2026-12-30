package attrib

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// memProc is an in-memory /proc that counts every file read, so a regression back to "re-read every
// ancestor for every new thread" shows up as a number, not as CPU on somebody's server.
type memProc struct {
	files map[string][]byte
	reads int
}

func (m *memProc) add(pid, ppid int, cmdline, comm, cgroup string) {
	d := "/proc/" + strconv.Itoa(pid) + "/"
	m.files[d+"cmdline"] = []byte(cmdline)
	m.files[d+"comm"] = []byte(comm + "\n")
	m.files[d+"cgroup"] = []byte(cgroup)
	m.files[d+"stat"] = []byte(strconv.Itoa(pid) + " (" + comm + ") S " + strconv.Itoa(ppid) + " 1 1 0 -1 0 0 0\n")
}

func (m *memProc) read(path string) ([]byte, error) {
	m.reads++
	if b, ok := m.files[filepath.ToSlash(path)]; ok {
		return b, nil
	}
	return nil, os.ErrNotExist
}

// threadFarm: 5 processes with 100 threads each, all below the same 8-deep chain of ancestors
// (what ffmpeg/Jellyfin look like). Returns the first tid of each batch via tids(batch).
func threadFarm(m *memProc) {
	for i := 0; i < 8; i++ { // 107 is the nearest ancestor, 100 the farthest; 100's parent is init
		ppid := 99 + i
		if i == 0 {
			ppid = 1
		}
		m.add(100+i, ppid, "anc"+strconv.Itoa(100+i)+"\x00--x\x00", "anc", "0::/\n")
	}
	for p := 0; p < 5; p++ {
		for th := 0; th < 100; th++ {
			m.add(2000+p*100+th, 107, "/usr/lib/jellyfin-ffmpeg/ffmpeg\x00-i\x00"+strconv.Itoa(p)+"\x00", "ffmpeg", "0::/docker/"+dockerID+"\n")
		}
	}
}

func newMemResolver() (*ProcResolver, *memProc, *time.Time) {
	m := &memProc{files: map[string][]byte{}}
	threadFarm(m)
	r := NewProcResolver("/proc", "")
	r.names[dockerID] = "jellyfin"
	r.readFile = m.read
	now := time.Unix(1_000_000, 0)
	r.now = func() time.Time { return now }
	return r, m, &now
}

func TestLookupThreadsSharesAncestorChain(t *testing.T) {
	r, m, now := newMemResolver()
	var want []string
	for tid := 2000; tid < 2500; tid++ {
		p := r.Lookup(tid, "")
		if len(p.Parents) != maxParents || p.Parents[0] != "anc107 --x" || p.Parents[7] != "anc100 --x" || p.Container != "jellyfin" {
			t.Fatalf("tid %d: %+v", tid, p)
		}
		if want == nil {
			want = p.Parents
		} else if strings.Join(p.Parents, "|") != strings.Join(want, "|") {
			t.Fatalf("tid %d parents differ: %v", tid, p.Parents)
		}
	}
	t.Logf("500 lookups: %d file reads (%.1f per lookup)", m.reads, float64(m.reads)/500)
	// per thread: cmdline, stat, cgroup; the chain once: 2 files per ancestor (+1 cgroup)
	if limit := 500*3 + 8*3; m.reads > limit {
		t.Fatalf("%d reads, want <= %d", m.reads, limit)
	}

	// a changed ancestor is picked up after the cache expires, and the chain is re-read once, not per thread
	*now = now.Add(11 * time.Second)
	m.files["/proc/104/cmdline"] = []byte("changed\x00")
	m.add(3000, 107, "/usr/lib/jellyfin-ffmpeg/ffmpeg\x00-i\x00z\x00", "ffmpeg", "0::/docker/"+dockerID+"\n")
	before := m.reads
	if p := r.Lookup(3000, ""); p.Parents[3] != "changed" {
		t.Fatalf("stale ancestor: %v", p.Parents)
	}
	for i := 1; i < 500; i++ {
		tid := 3000 + i
		m.add(tid, 107, "/usr/lib/jellyfin-ffmpeg/ffmpeg\x00-i\x00z\x00", "ffmpeg", "0::/docker/"+dockerID+"\n")
		if p := r.Lookup(tid, ""); p.Parents[3] != "changed" {
			t.Fatalf("tid %d: %v", tid, p.Parents)
		}
	}
	m.reads -= 500 * 0 // (m.add does not count)
	if got, limit := m.reads-before, 500*3+8*3; got > limit {
		t.Fatalf("after expiry %d reads, want <= %d", got, limit)
	}
}

func BenchmarkLookupThreads(b *testing.B) {
	r0, m, _ := newMemResolver()
	_ = r0
	b.ReportAllocs()
	b.ResetTimer()
	reads := 0
	for i := 0; i < b.N; i++ {
		r := NewProcResolver("/proc", "")
		r.names[dockerID] = "jellyfin"
		r.readFile = m.read
		m.reads = 0
		for tid := 2000; tid < 2500; tid++ {
			r.Lookup(tid, "")
		}
		reads = m.reads
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/500, "ns/lookup")
	b.ReportMetric(float64(reads)/500, "reads/lookup")
}

func TestChainCacheBoundedAndTableAnswersExpireFast(t *testing.T) {
	r, m, now := newMemResolver()
	for i := 0; i < chainCap*2; i++ { // distinct starting ancestors
		pid := 10000 + i
		m.add(pid, 1, "p"+strconv.Itoa(i)+"\x00", "p", "0::/\n")
		m.add(50000+i, pid, "c"+strconv.Itoa(i)+"\x00", "c", "0::/\n")
		r.Lookup(50000+i, "")
	}
	if len(r.chains) > chainCap {
		t.Fatalf("chain cache grew to %d", len(r.chains))
	}

	// an ancestor that is gone is answered from the fork/exec table, which can still learn: 2 s, not 10 s
	r.NoteFork(1, 900, "sh") // 900 has no /proc entry
	m.add(901, 900, "child\x00", "child", "0::/\n")
	if p := r.Lookup(901, ""); len(p.Parents) != 0 {
		t.Fatalf("%v", p.Parents)
	}
	r.NoteExec(900, "/bin/late-exec")
	*now = now.Add(3 * time.Second)
	m.add(902, 900, "child\x00", "child", "0::/\n")
	if p := r.Lookup(902, ""); len(p.Parents) != 1 || p.Parents[0] != "/bin/late-exec" {
		t.Fatalf("%v", p.Parents)
	}
}

// Two scripts under the same shell share everything above it; an exec makes the remembered ancestor stale at once.
func TestAncestorsReadOnce(t *testing.T) {
	r, m, _ := newMemResolver()
	for _, pid := range []int{3000, 3001} {
		m.add(pid, 107, "sh\x00", "sh", "0::/\n")
		m.add(pid+100, pid, "ls\x00", "ls", "0::/\n")
	}
	r.Lookup(3100, "")
	before := m.reads
	if p := r.Lookup(3101, ""); len(p.Parents) != maxParents || p.Parents[1] != "anc107 --x" {
		t.Fatalf("%v", p.Parents)
	}
	if got := m.reads - before; got != 6 { // 3 files each: the task and its own shell
		t.Errorf("%d reads, want 6", got)
	}
	r.NoteExec(107, "/bin/new")
	m.files["/proc/107/cmdline"] = []byte("new\x00")
	m.add(3002, 107, "sh\x00", "sh", "0::/\n")
	m.add(3102, 3002, "ls\x00", "ls", "0::/\n")
	if p := r.Lookup(3102, ""); p.Parents[1] != "new" {
		t.Errorf("stale after exec: %v", p.Parents)
	}
}
