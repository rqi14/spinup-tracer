package monitor

import (
	"fmt"
	"path"
	"strings"

	"spinuptracer/internal/attrib"
)

// summarize turns an Attribution into one sentence a user can act on: which program, in which container,
// started by which script, did what to which file. nil (tracing was paused) gives "".
func summarize(at *Attribution, parity bool) string {
	if at == nil {
		return ""
	}
	t := at.Trigger
	if t == nil {
		return summarizeNoIO(at)
	}
	var s string
	if at.delayed() {
		s = summarizeKernel(at)
	} else {
		var c *Client
		if len(at.Clients) > 0 {
			c = &at.Clients[0]
		}
		s = describe(t.Proc.Comm, t.Proc.Cmd, t.Proc.Container, t.Proc.Remote, t.Proc.Parents, t.Proc.PID) + ", " + action(t, c)
		switch t.Via {
		case "fuse":
			s += " through the user share"
		case "direct":
			s += " directly on the disk"
		}
		if n := others(at); n > 0 {
			s += fmt.Sprintf(" (%d other %s used the disk while it was starting up)", n, plural(n, "program", "programs"))
		}
	}
	if parity {
		s += "; parity wakes whenever a data disk is written"
	}
	return s
}

// others counts the programs besides the one that woke the disk that used it before the record was closed. The
// kernel's own threads do not count: they only write out what programs wrote, and say nothing about the cause.
func others(at *Attribution) int {
	id := func(comm, container string) [2]string {
		if strings.HasPrefix(container, "vm:") { // the threads of a VM have names of their own
			comm = ""
		}
		return [2]string{normName(comm), container}
	}
	seen := map[[2]string]bool{id(at.Trigger.Proc.Comm, at.Trigger.Proc.Container): true}
	for i, c := range at.Clients {
		if i > 0 && !c.Kernel { // the first is the one that woke it
			seen[id(c.Proc, c.Container)] = true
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

func summarizeKernel(at *Attribution) string {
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
			return "the system itself wrote to the disk; no program was seen writing" + window
		}
		return "the system saved data to the disk; the program that wrote it was not seen"
	}
	d := users[0]
	ago := "moments"
	if secs := int(at.Trigger.T - d.T + 0.5); secs >= 1 {
		ago = fmt.Sprintf("%d s", secs)
	}
	s := fmt.Sprintf("%s, wrote data that the system saved to the disk %s later", describe(d.Proc, d.Cmd, d.Container, d.Remote, d.Parents, 0), ago)
	if n := len(users) - 1; n > 0 {
		s += fmt.Sprintf(" (%d other %s also wrote)", n, plural(n, "process", "processes"))
	}
	return s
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
	lead := "no I/O seen; programs started just before: "
	if at.Execs[0].Background {
		lead = "no I/O seen; only programs that also run regularly were started just before: "
	}
	return lead + strings.Join(parts, ", ")
}

// describe names a process: `cat in container "backup", started by /bin/bash /x.sh ← crond`.
func describe(comm, cmd, container, remote string, parents []string, pid int) string {
	if vm, ok := strings.CutPrefix(container, "vm:"); ok { // the program is always the same, and says nothing
		return `VM "` + vm + `"`
	}
	name := comm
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
		return name
	}
	login, ssh := strings.CutPrefix(remote, "ssh ")
	switch {
	case container != "":
		name += " " + where(container)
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
	if len(parents) > 0 {
		name += ", started by " + chain(parents)
	}
	if ssh {
		if !strings.HasPrefix(login, "from ") {
			login = "by " + login
		}
		name += ", run over ssh " + login
		if len(steps) > 0 {
			name += " in one command with " + strings.Join(steps, " and ")
		}
	}
	return name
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

// action says what the trigger access did, e.g. `read /mnt/disk2/a.jpg (1.4 MB)` or `listed a directory (looked up "x")`.
func action(a *attrib.Access, c *Client) string {
	dirOp := a.Via == "fuse" && (a.Op == 27 || a.Op == 28 || a.Op == 44)
	if (dirOp || (a.Via == "direct" && a.Meta)) && a.Name == "" && a.Path != "" {
		return "listed " + a.Path
	}
	name := ""
	if a.Name != "" {
		name = fmt.Sprintf(` (looked up %q)`, a.Name)
	}
	if a.Via == "fuse" {
		switch a.Op {
		case 27, 28, 44:
			return "listed a directory" + name
		case 1, 3:
			return "looked up a file or directory" + name
		}
	}
	if a.Meta {
		return "accessed file-system metadata" + name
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
		target += " (" + sizeKB(kb) + " in all)" // what the program did besides
	} else if kb > 0 {
		target += " (" + sizeKB(kb) + ")"
	}
	return verb + target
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
