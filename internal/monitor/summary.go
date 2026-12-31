package monitor

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"spinuptracer/internal/attrib"
)

// summarize turns an Attribution into one sentence a user can act on: which program, in which container, did what to which
// file; started by which script. The full chain of parents is in the details. nil (tracing was paused) gives "".
// written = for a parity disk, the data disk whose change woke it.
func summarize(at *Attribution, written string) string {
	if at == nil {
		return ""
	}
	t := at.Trigger
	if t == nil {
		return summarizeNoIO(at)
	}
	var s, from string
	if at.delayed() {
		s, from = summarizeKernel(at)
	} else {
		var c *Client
		if len(at.Clients) > 0 {
			c = &at.Clients[0]
		}
		s, from = describe(t.Proc.Comm, t.Proc.Cmd, t.Proc.Container, t.Proc.Remote, t.Proc.Parents, t.Proc.PID)
		did, total := action(t, c)
		s += " " + did
		switch t.Via {
		case "fuse":
			s += " through the user share"
		case "direct":
			s += " directly on the disk"
		}
		s += total
		if n := others(at); n > 0 {
			s += fmt.Sprintf(" (%s%d other %s used the disk while it was starting up)", atLeast(at.Clients), n, plural(n, "program", "programs"))
		}
	}
	if written != "" {
		s += "; parity woke because " + written + " was written"
	}
	return s + from
}

// atLeast: the list was cut off, see groupClients.
func atLeast(l []Client) string {
	if len(l) >= maxClients {
		return "at least "
	}
	return ""
}

// others counts the programs besides the one that woke the disk that used it before the record was closed. The
// kernel's own threads do not count: they only write out what programs wrote, and say nothing about the cause.
func others(at *Attribution) int {
	p := &at.Trigger.Proc
	seen := map[string]bool{procKey(p.Comm, p.Container, p.Cmd, p.Parents): true} // what belongs to the same script is no other one
	for i, c := range at.Clients {
		if i > 0 && c.program() && c.Proc != "?" && (c.Cmd == "" || c.Cmd != p.Cmd || c.Container != p.Container) { // the first is the one that woke it
			seen[procKey(c.Proc, c.Container, c.Cmd, c.Parents)] = true
		}
	}
	return len(seen) - 1
}

// program: not one of the kernel's own threads. nfsd is one, but works for a client on the network; records up to
// 2026.12.28 have it marked as kernel.
func (c *Client) program() bool { return !c.Kernel || c.Proc == "nfsd" }

// delayed: the system woke the disk to save what a program had written before. That can begin with a read, when
// the file system first has to look up where there is room; then only if such a program was seen.
func (at *Attribution) delayed() bool {
	t := at.Trigger
	if t.Via != "kernel" && !t.Proc.Kernel || t.Proc.Comm == "nfsd" && !t.Write {
		return false
	}
	for i := range at.Dirtiers {
		if at.Dirtiers[i].program() {
			return true
		}
	}
	return t.Write
}

func summarizeKernel(at *Attribution) (s, from string) {
	var users []Client
	for _, d := range at.Dirtiers {
		if d.program() {
			users = append(users, d)
		}
	}
	if len(users) == 0 {
		window := ""
		if at.LookbackS > 0 {
			window = fmt.Sprintf(" in the last %d s", at.LookbackS)
		}
		if len(at.Dirtiers) > 0 {
			return "the system itself wrote to the disk; no program was seen writing" + window, ""
		}
		return "the system saved data to the disk; the program that wrote it was not seen", ""
	}
	d := users[0]
	ago := "moments"
	if secs := int(at.Trigger.T - d.T + 0.5); secs >= 1 {
		ago = fmt.Sprintf("%d s", secs)
	}
	did := "changed files on" // deleted, renamed, new attributes
	if d.WriteKB > 0 {
		did = "wrote to"
	}
	s, from = describe(d.Proc, d.Cmd, d.Container, d.Remote, d.Parents, 0)
	s += fmt.Sprintf(" %s the disk; %s later the system saved data to it, probably this", did, ago)
	// The others, without what belongs to the same script or session. Whose data it was that woke the disk is not known.
	own := procKey(d.Proc, d.Container, d.Cmd, d.Parents)
	var also []string
	for _, u := range users[1:] {
		if name := progName(u.Proc, u.Cmd, u.Container); u.Proc != "?" && procKey(u.Proc, u.Container, u.Cmd, u.Parents) != own && (u.Proc != d.Proc || u.Container != d.Container) {
			also = addNames(also, name)
		}
	}
	if n := len(also); n > 0 {
		more := ""
		if n > 3 || atLeast(at.Dirtiers) != "" {
			also, more = also[:min(n, 3)], " and others"
		}
		s += " (also changed by " + strings.Join(also, ", ") + more + ")"
	}
	return s, from
}

func summarizeNoIO(at *Attribution) string {
	if len(at.Execs) == 0 {
		return "nothing identified: no disk I/O and no new programs were seen around the wake (a command that reads no data, or tracing missed it)"
	}
	var parts []string
	for i, e := range at.Execs {
		if i == 3 {
			break
		}
		p := ran(e.Exe, e.Container, "")
		if len(e.Parents) > 0 {
			p += " [started by " + chain(e.Parents) + "]"
		}
		parts = append(parts, p)
	}
	lead := "no I/O seen; programs started at about that time: "
	if at.Execs[0].Background {
		lead = "no I/O seen; only programs that also run regularly were started at about that time: "
	}
	return lead + strings.Join(parts, ", ")
}

// threads name themselves; the program is in the command.
var threadName = regexp.MustCompile(`^(\.NET |libuv-worker|ThreadPool|tokio-|[a-z]+\d+:)`)

// progName names the program of a process, whose own name can be that of a thread.
func progName(comm, cmd, container string) string {
	if vm, ok := strings.CutPrefix(container, "vm:"); ok {
		return `VM "` + vm + `"`
	}
	if prog, _, _ := strings.Cut(cmd, " "); prog != "" && threadName.MatchString(comm) {
		return path.Base(prog)
	}
	name, _, _ := strings.Cut(comm, "[")
	return name
}

// describe names a process and what started it: `cat in container "backup"`, `; started by /bin/bash /x.sh`.
func describe(comm, cmd, container, remote string, parents []string, pid int) (who, from string) {
	if vm, ok := strings.CutPrefix(container, "vm:"); ok { // the program is always the same, and says nothing
		return `VM "` + vm + `"`, ""
	}
	if comm == "?" && container == "" { // the request was seen, not who made it
		return "a program that was not seen", ""
	}
	name := comm
	if prog, _, _ := strings.Cut(cmd, " "); prog != "" && threadName.MatchString(comm) {
		name = fmt.Sprintf("%s (thread %q)", path.Base(prog), comm)
	}
	if strings.HasPrefix(name, "smbd[") { // Samba renames a session process to smbd[<client address>], cut at 15 chars
		name = "smbd"
	}
	if name == "" {
		name, _, _ = strings.Cut(cmd, " ")
	}
	if name == "" {
		name = "an unidentified process"
		if pid > 0 {
			name += fmt.Sprintf(" (pid %d)", pid)
		}
		return name, ""
	}
	login, ssh := strings.CutPrefix(remote, "ssh ")
	switch {
	case container != "":
		name += " " + where(container)
	case comm == "nfsd" && remote == "":
		name += " (NFS server) for an unknown client"
	case remote == "":
		name += " (host)"
	}
	var steps []string // of the same command, besides this program
	if ssh {
		for _, s := range strings.Split(jobName(cmd, parents), ", ") {
			if s != "" && s != comm {
				steps = append(steps, s)
			}
		}
		parents = beforeLogin(parents)
	} else {
		name += by(remote)
	}
	if p := nearest(parents); p != "" {
		from = "; started by " + p
	}
	if ssh {
		if !strings.HasPrefix(login, "from ") {
			login = "by " + login
		}
		from += "; run over ssh " + login
		if len(steps) > 0 {
			from += " in one command with " + strings.Join(steps, " and ")
		}
	}
	return name, from
}

// beforeLogin leaves out the ssh server itself, and the shell it started when that only ran the command of the login.
func beforeLogin(parents []string) []string {
	for i, p := range parents {
		if starter(p) != "ssh" {
			continue
		}
		if i > 0 && scriptIn(parents[i-1]) == "" {
			if w := strings.Fields(parents[i-1]); len(w) > 0 && interpreters[strings.TrimPrefix(path.Base(w[0]), "-")] == "cs" {
				i--
			}
		}
		return parents[:i]
	}
	return parents
}

// by says for whom a process worked: a client on the network, or the ssh session that started it.
func by(remote string) string {
	if s, ok := strings.CutPrefix(remote, "ssh "); ok {
		return " (ssh session: " + s + ")"
	}
	return ifs(remote, " for ")
}

// ran names a process in the details: its program, where it ran and for whom.
func ran(name, container, remote string) string {
	if strings.HasPrefix(container, "vm:") {
		name = "qemu"
	}
	if container != "" {
		name += " " + where(container)
	}
	return name + by(remote)
}

// where renders a container field: a docker name, or "vm:<name>" for a libvirt guest.
func where(container string) string {
	if vm, ok := strings.CutPrefix(container, "vm:"); ok {
		return `in VM "` + vm + `"`
	}
	if image, ok := strings.CutPrefix(container, attrib.Unnamed); ok {
		return "in an unnamed container of " + image
	}
	return `in container "` + container + `"`
}

// chain renders the nearest ancestors for the one-sentence summary: at most 4, each clipped, then "(+N more)".
// The full chain (up to 8, unclipped) is in the record's who.parents and in `spinuptracer wake <id> -v`.
func chain(parents []string) string {
	n := min(len(parents), 4)
	out := make([]string, n)
	for i := 0; i < n; i++ {
		out[i] = clip(parents[i], 100)
	}
	s := strings.Join(out, " ← ")
	if more := len(parents) - n; more > 0 {
		s += fmt.Sprintf(" (+%d more)", more)
	}
	return s
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// Requests through the user shares that change something, by fuse opcode.
var changes = map[int]string{4: "changed the attributes of", 6: "created", 8: "created", 9: "created the folder", 10: "deleted", 11: "deleted the folder", 12: "renamed",
	13: "linked", 21: "changed the attributes of", 24: "changed the attributes of", 35: "created", 45: "renamed"}

// action says what the trigger access did, e.g. `read /mnt/disk2/a.jpg (1.4 MB)`, `looked up "x"`, and what the program
// used in total, if that was more.
func action(a *attrib.Access, c *Client) (did, total string) {
	dirOp := a.Via == "fuse" && (a.Op == 27 || a.Op == 28 || a.Op == 44)
	if did := changes[a.Op]; a.Via == "fuse" && did != "" {
		switch {
		case a.Name != "":
			return fmt.Sprintf("%s %q", did, a.Name), ""
		case a.Path != "" && !a.Meta: // else it is only a folder that the program has open
			return did + " " + a.Path, ""
		}
		if !strings.HasSuffix(did, "folder") {
			return did + " a file or folder", ""
		}
		return strings.Replace(did, "the folder", "a folder", 1), ""
	}
	if dirOp && a.Op != 27 && a.Name == "" && a.Path != "" { // 27 opens a folder: the path is that of another one
		return "listed " + a.Path, ""
	}
	name := ""
	if a.Name != "" {
		name = fmt.Sprintf(` (looked up %q)`, a.Name)
	}
	if a.Via == "fuse" {
		switch a.Op {
		case 27, 28, 44:
			return "listed a folder" + name, ""
		case 1, 3:
			if a.Name != "" {
				return fmt.Sprintf("looked up %q", a.Name), ""
			}
			return "looked up a file or folder", ""
		}
	}
	if a.Meta && a.Write {
		return "changed something (file not known)", ""
	}
	if a.Meta && a.Via == "direct" && a.Name == "" && a.Path != "" { // only the open folder is known
		return "accessed something in " + a.Path, ""
	}
	if a.Meta {
		if a.Name != "" {
			return fmt.Sprintf("looked up %q", a.Name), ""
		}
		return "accessed file-system metadata", ""
	}
	verb, kb := "read", int64(0)
	if a.Write {
		verb = "wrote"
	}
	if c != nil {
		kb = c.ReadKB
		if a.Write {
			kb = c.WriteKB
		}
	}
	target := ""
	switch {
	case a.Path != "":
		target = " " + a.Path
	case a.Name != "":
		target = fmt.Sprintf(" %q", a.Name)
	case a.Ino != 0:
		target = fmt.Sprintf(" inode 0x%x", a.Ino)
	}
	if a.Then != "" {
		target += ", then " + a.Then
	}
	if kb > (a.Bytes+1023)/1024 {
		total = ", " + sizeKB(kb) + " in total" // what the program did besides
	} else if kb > 0 {
		target += " (" + sizeKB(kb) + ")"
	}
	return verb + target, total
}

func sizeKB(kb int64) string {
	switch {
	case kb >= 1<<20:
		return fmt.Sprintf("%.1f GB", float64(kb)/(1<<20))
	case kb >= 1<<10:
		return fmt.Sprintf("%.1f MB", float64(kb)/(1<<10))
	}
	return fmt.Sprintf("%d KB", kb)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
