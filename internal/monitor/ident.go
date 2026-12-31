package monitor

import "strings"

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

// whoLabel names a cause in words, with the machine it came from: "ssh command from 192.0.2.9 (rsync)", "smbd for alice@laptop".
func whoLabel(key string, from []string) string {
	s := groupLabel(key)
	if len(from) == 0 {
		return s
	}
	f := address(from[0])
	if len(from) == 2 {
		f += " and 1 other"
	} else if len(from) > 2 {
		f += " and others"
	}
	if t, ok := strings.CutPrefix(s, "ssh command"); ok && strings.HasPrefix(key, "ssh:") {
		return "ssh command from " + f + t
	}
	if !strings.HasPrefix(key, "program:") { // a container or script says enough; where it was started from is in the details
		return s
	}
	return s + " for " + f
}
