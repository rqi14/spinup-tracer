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
		a = strings.TrimSuffix(a[i+1:], ")")
	}
	return a
}

// addFrom puts a remote in front of the list, once: "alice@laptop (192.0.2.7)" replaces "192.0.2.7".
func addFrom(list []string, r string) []string {
	if r == "" || len(list) > 0 && list[0] == r {
		return list
	}
	out := []string{r}
	for _, x := range list {
		if machine(x) != machine(r) {
			if len(out) < maxFrom {
				out = append(out, x)
			}
		} else if len(x) > len(r) {
			out[0] = x
		}
	}
	return out
}

// whoLabel names a cause in words, with the machine it came from: "rsync (over ssh from 192.0.2.9)", "smbd for alice@laptop".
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
	if t, ok := strings.CutSuffix(s, "over ssh)"); ok {
		return t + "over ssh from " + f + ")"
	}
	if !strings.HasPrefix(key, "program:") { // a container or script says enough; where it was started from is in the details
		return s
	}
	return s + " for " + f
}
