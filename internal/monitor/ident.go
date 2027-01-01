package monitor

import (
	"strings"
	"sync"
)

// Who used a disk is named here and nowhere else, so that the timeline, the cards, Top causes, the wake-ups and the
// command line all say the same. A cause has a key (see group), and some come from other machines.

const maxFrom = 5 // machines remembered per cause

// address is where a remote is, without the user: "ssh alice from 192.0.2.9" gives "192.0.2.9".
func address(remote string) string {
	if s, ok := strings.CutPrefix(remote, "ssh "); ok {
		return s[strings.LastIndex(s, " ")+1:]
	}
	return remote
}

// machine tells whether two remotes are the same one: the address in "alice@laptop (192.0.2.7)" if there is one.
func machine(remote string) string {
	a := address(remote)
	if i := strings.LastIndexByte(a, '('); i >= 0 {
		return strings.TrimSuffix(a[i+1:], ")")
	}
	return a[strings.LastIndexByte(a, '@')+1:]
}

// visit is when a program last worked for a machine.
type visit struct {
	From string `json:"from"`
	T    int64  `json:"t"`
}

// user is who works there, "" when only the machine is known.
func user(remote string) string {
	if s, ok := strings.CutPrefix(remote, "ssh "); ok {
		u, _, _ := strings.Cut(" "+s, " from ")
		return strings.TrimSpace(u)
	}
	u, _, ok := strings.Cut(remote, "@")
	if !ok {
		return ""
	}
	return u
}

// better: of two names of one machine, the one with a user says more, and of two users the newer one is right.
func better(name, old string, newer bool) bool {
	a, b := user(name), user(old)
	if a == b {
		return len(name) > len(old)
	}
	return b == "" || a != "" && newer
}

// addVisit notes one, the latest first and every machine once: "alice@laptop (192.0.2.7)" replaces "192.0.2.7".
// It changes l.
func addVisit(l []visit, from string, t int64) []visit {
	if from == "" {
		return l
	}
	i := 0
	for i < len(l) && l[i].From != from && machine(l[i].From) != machine(from) {
		i++
	}
	if i == len(l) {
		if len(l) == maxFrom {
			if i--; t < l[i].T {
				return l
			}
			l[i] = visit{from, t}
		} else {
			l = append(l, visit{from, t})
		}
	}
	if better(from, l[i].From, t >= l[i].T) {
		l[i].From = from
	}
	l[i].T = max(l[i].T, t)
	for ; i > 0 && l[i-1].T <= l[i].T; i-- {
		l[i-1], l[i] = l[i], l[i-1]
	}
	return l
}

// machines lists those seen since then, in words.
func machines(l []visit, since int64) (out []string) {
	for _, v := range l {
		if v.T >= since {
			out = append(out, v.From)
		}
	}
	return out
}

// visit notes a use of a disk for a machine. It runs for every access of a program that works for one.
func (b *about) visit(disk, from string, t int64) {
	if from == "" {
		return
	}
	if l := b.From[disk]; len(l) > 0 && (l[0].From == from || machine(l[0].From) == machine(from) && !better(from, l[0].From, true)) {
		l[0].T = max(l[0].T, t)
		return
	}
	if b.From == nil {
		b.From = map[string][]visit{}
	}
	from = b.fullName(from)[0]
	b.From[disk] = addVisit(b.From[disk], from, t)
	for d, l := range b.From { // the user name is learned at a wake-up, for one disk
		for i := range l {
			if d != disk && better(from, l[i].From, false) && machine(l[i].From) == machine(from) {
				l[i].From = from
			}
		}
	}
}

// fullName adds the user who was last seen on the machine, if only that is known. nil for none.
func (b *about) fullName(from string) []string {
	if from == "" {
		return nil
	}
	if b != nil && user(from) == "" {
		last := visit{From: from}
		for _, l := range b.From {
			for _, v := range l {
				if machine(v.From) == machine(from) && better(v.From, last.From, v.T > last.T) {
					last = v
				}
			}
		}
		from = last.From
	}
	return []string{from}
}

// visits takes over the names that were looked up for the record of a wake-up.
func (u *useBook) visits(disk string, at *Attribution) {
	for _, l := range [][]Client{at.Clients, at.Dirtiers} {
		for _, c := range l {
			if b := u.about[procKey(c.Proc, c.Container, c.Cmd, c.Parents)]; b != nil {
				b.visit(disk, c.Remote, int64(c.T))
			}
		}
	}
}

// Every cause has a title of the same form: first what it is, then which one: "Container media", "SSH commands from
// 192.0.2.9", "SMB access from alice@laptop". The programs behind it are told apart from it, see programsOf.
func groupLabel(key string) string {
	typ, name, _ := strings.Cut(key, ":")
	switch typ {
	case "unknown":
		return "Cause unknown"
	case "system":
		return "The system itself"
	case arrayType:
		return name
	case "container":
		return "Container " + name
	case "image": // docker gave the container a random name, another one each time
		return "Unnamed container " + name
	case "vm":
		return "VM " + vmTitle(name)
	case "plugin":
		if name == "unraid-api" {
			return "Unraid API"
		}
		return "Plugin " + name
	case "script":
		return "Script " + name
	case "ssh":
		return "SSH commands"
	case "terminal":
		return "Terminal commands"
	case "web":
		return "Unraid web interface"
	case "cron", "at":
		if name == basicName {
			return "Scheduled job"
		}
		return "Scheduled job " + name
	}
	switch name {
	case "smbd":
		return "SMB access" // as Unraid calls them in its settings
	case "nfsd":
		return "NFS access"
	case "shfs":
		return "Unraid user shares"
	case "(exited)":
		return "Program that has ended"
	case basicName:
		return "Commands of an unknown script"
	}
	return "Program " + name
}

// whoLabel is the title with the computer it came from, where that is what tells one from the other.
func whoLabel(key string, from []string) string {
	s := groupLabel(key)
	if len(from) == 0 || !strings.HasPrefix(key, "ssh:") && key != "program:smbd" && key != "program:nfsd" {
		return s // a container or script says enough; where it was started from is in the details
	}
	s += " from " + address(from[0])
	if len(from) == 2 {
		s += " and 1 other"
	} else if len(from) > 2 {
		s += " and others"
	}
	return s
}

// addNames adds those that are not in the list yet, up to 8.
func addNames(l []string, names ...string) []string {
	for _, n := range names {
		if n != "" && len(l) < 8 && !contains(l, n) {
			l = append(l, n)
		}
	}
	return l
}

// The name of a VM comes from the command line of qemu, or from its cgroup, where libvirt leaves out spaces and more. Its
// other processes, and records of earlier versions, only have the latter. So the key is without spaces and punctuation.
var vmTitles sync.Map

func vmKey(name string) string {
	key := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= 0x80 {
			return r
		}
		return -1
	}, name)
	if key == "" {
		return name
	}
	if key != name {
		if old, ok := vmTitles.Load(key); !ok || len(name) >= len(old.(string)) {
			vmTitles.Store(key, name)
		}
	}
	return key
}

func vmTitle(key string) string {
	if t, ok := vmTitles.Load(key); ok {
		return t.(string)
	}
	return key
}

// programsOf lists the programs that are part of the key but not of the title.
func programsOf(key string) []string {
	typ, name, _ := strings.Cut(key, ":")
	switch typ {
	case "ssh", "terminal", "web":
		if name != "" && name != basicName {
			return strings.Split(name, ", ")
		}
	case "program":
		if name == "shfs" {
			return []string{name}
		}
	}
	return nil
}

// jobLabel is the title for a suggestion, where two jobs from one computer have to be told apart.
func jobLabel(key string) string {
	s := groupLabel(key)
	if p := programsOf(key); p != nil && !strings.HasPrefix(key, "program:") {
		s += " (" + strings.Join(p, ", ") + ")"
	}
	return s
}
