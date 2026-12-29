package monitor

import (
	"path"
	"regexp"
	"strings"
)

// interpreters run a script given as an argument; the value holds the flag letters after which none follows.
var interpreters = map[string]string{"sh": "cs", "bash": "cs", "dash": "cs", "ash": "cs", "zsh": "cs", "ksh": "cs",
	"python": "cm", "python2": "cm", "python3": "cm", "perl": "eE", "php": "r", "ruby": "e", "node": "ep"}

// The User Scripts plugin names every file "script"; the folder has the name the user gave it, spaces included.
var userScript = regexp.MustCompile(`/user\.scripts/(?:tmpScripts|scripts)/([^/]+)/script(?:\s|$)`)

// scriptIn returns the name of the script that a command line runs, or "".
func scriptIn(cmd string) string {
	if m := userScript.FindStringSubmatch(cmd); m != nil {
		return strings.ReplaceAll(m[1], `\ `, " ")
	}
	words := strings.Fields(cmd)
	if len(words) == 0 {
		return ""
	}
	switch path.Ext(words[0]) {
	case ".sh", ".py", ".pl", ".php", ".rb":
		return path.Base(words[0])
	}
	stop, ok := interpreters[path.Base(words[0])]
	if !ok {
		return ""
	}
	for _, w := range words[1:] {
		if !strings.HasPrefix(w, "-") {
			return path.Base(w)
		}
		if !strings.HasPrefix(w, "--") && strings.ContainsAny(w, stop) {
			return ""
		}
	}
	return ""
}

// origin says where a program on the host came from: "in nightly.sh", "(ssh)" for a remote login, else "(host)".
func origin(cmd string, parents []string) string {
	ssh := false
	for _, c := range append([]string{cmd}, parents...) {
		if s := scriptIn(c); s != "" {
			return "in " + clip(s, 60)
		}
		ssh = ssh || strings.HasPrefix(c, "sshd")
	}
	if ssh {
		return "(ssh)"
	}
	return "(host)"
}
