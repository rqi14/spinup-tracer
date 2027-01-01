package monitor

import (
	"cmp"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Shown is a wake-up in words. The page and the command line both print this, neither works anything out itself.
type Shown struct {
	Who      string      `json:"who,omitempty"` // see words
	Programs []string    `json:"programs,omitempty"`
	Summary  string      `json:"summary"`
	Files    []ShownFile `json:"files,omitempty"` // the most telling first
	Own      []int       `json:"own"`             // which of the clients and dirtiers, counted on, belong to the cause: others can have used the disk at that moment too
}

type ShownFile struct {
	Text string `json:"text"`
	Tag  string `json:"tag,omitempty"` // R, W, RW or where it was found
}

// words returns who woke the disk, "" when that is not known, the programs, and the sentence about it.
func (w *Wake) words() (who string, programs []string, summary string) {
	if w.said != "" {
		return w.who, w.progs, w.said
	}
	at := w.decoded()
	if c := causeFrom(at); !strings.HasPrefix(groupKey(c.group()), "unknown:") {
		who, programs = c.short()
	}
	return who, programs, summaryOf(w, at)
}

// decoded returns the attribution, nil when there is none.
func (w *Wake) decoded() *Attribution {
	var at Attribution
	if w.Paused || len(w.Attribution) == 0 || json.Unmarshal(w.Attribution, &at) != nil {
		return nil
	}
	if at.Trigger == nil && at.Summary == "" && len(at.Clients) > 0 && strings.HasPrefix(w.Disk, "parity") { // older records name who only read the array too
		at.lead = slices.IndexFunc(at.Clients, wrote)
		if at.lead < 0 {
			return nil
		}
	}
	return &at
}

// wrote: reading does not use parity, a change does.
func wrote(c Client) bool {
	for op, name := range fuseOps {
		if c.Ops[name] > 0 && (name == "WRITE" || changes[op] != "") {
			return true
		}
	}
	return false
}

// ownOf lists the processes of a record that belong to the cause key.
func ownOf(at *Attribution, key string) []int {
	own := []int{}
	if at == nil {
		return own
	}
	for i, c := range slices.Concat(at.Clients, at.Dirtiers) {
		if c.program() && procKey(c.Proc, c.Container, c.Cmd, c.Parents) == key {
			own = append(own, i)
		}
	}
	return own
}

// wakeShown is a record together with its words, as "shown".
type wakeShown struct{ w Wake }

func (x wakeShown) MarshalJSON() ([]byte, error) {
	b, err := json.Marshal(x.w)
	if err != nil {
		return nil, err
	}
	var s Shown
	s.Who, s.Programs, s.Summary = x.w.words()
	x.w.groupLocked() // of a copy
	s.Own = x.w.own
	if s.Own == nil {
		s.Own = []int{}
	}
	if at := x.w.decoded(); at != nil {
		s.Files = filesOf(x.w.Disk, at)
	}
	words, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	return slices.Concat(b[:len(b)-1], []byte(`,"shown":`), words, []byte("}")), nil
}

var (
	mntPath   = regexp.MustCompile(`"(/mnt/[^"']+)"|'(/mnt/[^"']+)'|(?:^|[\s=])(/mnt/[^\s"';]+)`)
	arrayPath = regexp.MustCompile(`^/mnt/(?:disk\d+|user0?)/.`)
	userPath  = regexp.MustCompile(`^/mnt/user0?/.`)
	dataDisk  = regexp.MustCompile(`^/mnt/(disk\d+)/`)
	shellCmd  = regexp.MustCompile(`^\S*sh -c `)
)

// cmdPaths returns the paths on a disk, or on a user share, in the recorded commands, else in the "sh -c" lines that ran them.
func cmdPaths(disk string, cs []Client) (out []string) {
	scan := func(s string) {
		for _, m := range mntPath.FindAllStringSubmatchIndex(s, -1) {
			p := ""
			for i := 2; i < len(m); i += 2 {
				if m[i] >= 0 {
					p = s[m[i]:m[i+1]]
				}
			}
			if m[6] >= 0 && m[1] == len(s) && utf8.RuneCountInString(s) >= 150 { // cut off
				continue
			}
			ok := userPath.MatchString(p) || strings.HasPrefix(p, "/mnt/"+disk+"/")
			if strings.HasPrefix(disk, "parity") {
				ok = arrayPath.MatchString(p)
			}
			if ok && !contains(out, p) {
				out = append(out, p)
			}
		}
	}
	for _, c := range cs {
		scan(c.Cmd)
	}
	if out == nil {
		for _, c := range cs {
			for _, p := range c.Parents {
				if shellCmd.MatchString(p) {
					scan(p)
				}
			}
		}
	}
	return out
}

// fullPath finds a name that was looked up, which is recorded without its folder, in the recorded paths and commands.
// "" unless there is exactly one answer. A path on another disk of the array is none.
func fullPath(disk, name string, texts []string) string {
	hit := ""
	for _, s := range texts {
		for at := 0; ; {
			i := strings.Index(s[at:], "/"+name)
			if i < 0 {
				break
			}
			i += at
			at = i + 1
			end, from := i+1+len(name), strings.LastIndex(s[:i+1], "/mnt/")
			if from < 0 || end < len(s) && !strings.ContainsRune(" \t\n'\"/;", rune(s[end])) {
				continue
			}
			dir := s[from:i]
			if strings.ContainsAny(dir, `'"`) || strings.ContainsAny(dir, " \t\n") && (from == 0 || !strings.ContainsRune(`'"`, rune(s[from-1]))) {
				continue // two words, not one path with a space
			}
			p := s[from:end]
			if d := dataDisk.FindStringSubmatch(p); d != nil && d[1] != disk && !strings.HasPrefix(disk, "parity") {
				continue
			}
			if hit == "" {
				hit = p
			} else if hit != p {
				return ""
			}
		}
	}
	return hit
}

const lookedUp = "looked up"

// filesOf says what was touched.
func filesOf(disk string, at *Attribution) (out []ShownFile) {
	cs := slices.Concat(at.Clients, at.Dirtiers)
	var texts []string
	for _, f := range at.Files {
		texts = append(texts, f.Path)
	}
	if at.Trigger != nil {
		texts = append(texts, at.Trigger.Path)
	}
	for _, c := range cs {
		texts = append(append(texts, c.Cmd), c.Parents...)
	}
	add := func(path, name, tag string) {
		if path == "" && name != "" {
			path = cmp.Or(fullPath(disk, name, texts), "…/"+name)
		}
		if path == "" {
			return
		}
		if i := slices.IndexFunc(out, func(f ShownFile) bool { return f.Text == path }); i < 0 {
			out = append(out, ShownFile{path, tag})
		} else if out[i].Tag+tag == "RW" || out[i].Tag+tag == "WR" {
			out[i].Tag = "RW"
		} else if out[i].Tag == lookedUp {
			out[i].Tag = tag
		}
	}
	if t := at.Trigger; t != nil {
		rw := "R"
		if t.Write {
			rw = "W"
		}
		if t.Write {
			add("", t.Name, rw)
		} else {
			add("", t.Name, lookedUp) // the name alone does not say that its contents were read
		}
		add(t.Path, "", rw)
	}
	for _, f := range at.Files {
		add(f.Path, f.Name, f.RW)
	}
	all := slices.Clone(out)
	out = slices.DeleteFunc(out, func(f ShownFile) bool { // a folder on the way to a file
		return slices.ContainsFunc(all, func(x ShownFile) bool { return strings.HasPrefix(x.Text, f.Text+"/") })
	})
	if len(out) == 0 {
		for _, p := range cmdPaths(disk, cs) {
			add(p, "", "in the command")
		}
	}
	if len(out) == 0 {
		for _, f := range at.Files {
			if f.Ino != "" {
				add("inode "+f.Ino, "", f.RW)
			}
		}
	}
	return out
}

// sortDisks: disk2 before disk10.
func sortDisks(names []string) {
	split := func(s string) (string, int) {
		i, n := len(s), 0
		for i > 0 && s[i-1] >= '0' && s[i-1] <= '9' {
			i--
		}
		for _, c := range s[i:] {
			n = min(n*10+int(c-'0'), 1<<30)
		}
		return s[:i], n
	}
	slices.SortFunc(names, func(a, b string) int {
		as, an := split(a)
		bs, bn := split(b)
		return cmp.Or(cmp.Compare(as, bs), cmp.Compare(an, bn), cmp.Compare(a, b))
	})
}
