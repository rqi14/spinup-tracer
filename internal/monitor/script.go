package monitor

import (
	"unicode/utf8"

	"spinuptracer/internal/attrib"

	"path"
	"regexp"
	"strings"
)

// interpreters run a script given as an argument; the value holds the flag letters after which none follows.
var interpreters = map[string]string{"sh": "cs", "bash": "cs", "dash": "cs", "ash": "cs", "zsh": "cs", "ksh": "cs",
	"python": "cm", "python2": "cm", "python3": "cm", "perl": "eE", "php": "r", "ruby": "e", "node": "ep"}

// The User Scripts plugin names every file "script"; the folder has the name the user gave it, spaces included.
var userScript = regexp.MustCompile(`/user\.scripts/(?:tmpScripts|scripts)/([^/]+)/script(?:\s|$)`)

// Unraid plugins live in a folder of their own name; a program or script run from there is the plugin's work. VM Backup
// runs a copy of its script from /tmp.
var pluginFile = regexp.MustCompile(`^(?:/usr/local/emhttp|/boot/config)/plugins/([^/]+)/|^/usr/local/(unraid-api)/|^/tmp/(vmbackup)/`)

// pluginIn returns the name of the plugin whose file a command line runs, or "". The User Scripts plugin only starts
// what the user wrote.
func pluginIn(cmd string) string {
	words := strings.Fields(cmd)
	for i, w := range words {
		if m := pluginFile.FindStringSubmatch(w); m != nil && m[1] != "user.scripts" {
			return m[1] + m[2] + m[3]
		}
		if i > 0 && !strings.HasPrefix(w, "-") || i == 0 && interpreters[path.Base(w)] == "" && w != "mover" {
			break // only the program, or the script given to an interpreter; Mover Tuning calls its shell "mover"
		}
	}
	return ""
}

var appFile = regexp.MustCompile(`/appdata/([^/]+)/`)

// commonNames say what a file is within its folder, not what it is for.
var commonNames = setOf("main", "__main__", "run", "start", "index", "app", "script", "entrypoint", "init", "cron")

// scriptName is the file name, with the application in front for a script kept in an appdata folder, or the folder.
func scriptName(p string) string {
	if m := appFile.FindStringSubmatch(p); m != nil {
		return m[1] + "/" + path.Base(p)
	}
	b := path.Base(p)
	if dir := path.Base(path.Dir(p)); commonNames[strings.TrimSuffix(b, path.Ext(b))] && len(dir) > 1 {
		return dir + "/" + b
	}
	return b
}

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
		return scriptName(words[0])
	}
	stop, ok := interpreters[path.Base(words[0])]
	if !ok {
		return ""
	}
	for _, w := range words[1:] {
		if w == "/usr/sbin/rclone" {
			return "" // the rclone plugin has a shell script in place of the program: who called it matters
		}
		if !strings.HasPrefix(w, "-") {
			return scriptName(w)
		}
		if !strings.HasPrefix(w, "--") && strings.ContainsAny(w, stop) {
			return ""
		}
	}
	return ""
}

// starters are the services that start programs for somebody.
var starters = map[string]string{"sshd": "ssh", "sshd-session": "ssh", "sshd-auth": "ssh", "crond": "cron", "atd": "at",
	"php-fpm": "web", "emhttpd": "web", "nginx": "web", "ttyd": "terminal", "agetty": "terminal", "login": "terminal"}

func starter(cmd string) string {
	w, _, _ := strings.Cut(cmd, " ")
	return starters[strings.TrimSuffix(path.Base(w), ":")]
}

// origin says where a program on the host came from: "in nightly.sh", "in plugin some.plugin", "(ssh)" for a remote
// login and the like for the other starters, else "(host)".
func origin(cmd string, parents []string) string {
	by, docker := "", false
	for _, c := range append([]string{cmd}, parents...) {
		if s := pluginIn(c); s == "dynamix.docker.manager" {
			docker = true // its scripts also serve other plugins, which are further up then
			continue
		} else if s != "" {
			return "in plugin " + s
		}
		if s := scriptIn(c); s != "" && !strings.Contains(c, "/emhttp/plugins/user.scripts/") {
			return "in " + clip(s, 60)
		}
		if by == "" {
			by = starter(c)
		}
	}
	if docker {
		return "in plugin dynamix.docker.manager"
	}
	if by != "" {
		return "(" + by + ")"
	}
	return "(host)"
}

var (
	quoted    = regexp.MustCompile(`'[^']*'?|"[^"]*"?`)
	separator = regexp.MustCompile(`[;&|\n(){}]+`)
	plainWord = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)
	// words that say nothing about what a command line is for; these have arguments of their own
	builtins = setOf("cd", "set", "export", "echo", "printf", "sleep", "true", "test", "fi", "for", "done", "case", "esac", "wait", "exit")
	fillers  = setOf("sudo", "exec", "command", "if", "then", "else", "elif", "while", "until", "do", "sh", "bash") // the program comes after them
)

// jobName names what a remote login or cron ran: the programs in its command, at most three, without their arguments, so that a
// tool that does the same thing to other files each time stays one entry. "" for a login shell.
func jobName(cmd string, parents []string) string {
	line := cmd
	for i, p := range parents {
		if by := starter(p); by == "ssh" || by == "cron" {
			if i > 0 {
				line = parents[i-1]
			}
			break
		}
		if i == len(parents)-1 {
			return ""
		}
	}
	if len(parents) == 0 {
		return ""
	}
	if line != cmd && utf8.RuneCountInString(line) >= attrib.ParentLen { // cut off, perhaps in the middle of a name
		line = line[:max(0, strings.LastIndexAny(line, " \n"))]
	}
	if w := strings.Fields(line); len(w) > 2 && interpreters[path.Base(w[0])] == "cs" && strings.HasPrefix(w[1], "-") && strings.HasSuffix(w[1], "c") {
		_, line, _ = strings.Cut(line, w[1]+" ")
	}
	if w := strings.Fields(line); len(w) > 1 && interpreters[path.Base(w[0])] == "cs" && w[1] == "-s" {
		return "" // the commands came through the connection; what follows are only their arguments
	}
	var names []string
	for _, part := range separator.Split(quoted.ReplaceAllString(line, " "), -1) {
		for _, w := range strings.Fields(part) {
			b := strings.TrimPrefix(path.Base(w), "-")
			if strings.Contains(w, "=") || fillers[b] || wrappers[b] || starters[strings.TrimSuffix(b, ":")] == "ssh" || w[0] == '-' && w != "-bash" || allDigits(b) {
				continue
			}
			if plainWord.MatchString(w) && !builtins[b] && !contains(names, b) {
				names = append(names, b)
			}
			break
		}
		if len(names) == 3 {
			break
		}
	}
	return strings.Join(names, ", ")
}
