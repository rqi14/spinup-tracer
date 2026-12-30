package attrib

import (
	"regexp"
	"slices"
	"strings"
)

// Passwords on a command line would otherwise end up in the history, on the page and in pasted text.
// ponytail: best effort by well-known option, variable and header names; a bare positional password is not recognizable.

const (
	secretWord = `(?:\w*passw(?:or)?d|\w*passphrase|pass(?:in|out)?|\w+pwd|pwd|secret|\w*token|\w*api[_-]?key|(?:access|private|secret|encryption|auth|account|application|b2)[_-]?key|passkey|signature|credentials?)`
	secretName = `(?:[\w.-]*[_.-])?` + secretWord
	// --no-password, --ask-vault-pass: a switch, what follows is not its value
	switches = `--?(?:(?:no|skip|prompt|without|disable|show)-|ask-(?:\w+-)?)`
	quotedOr = `(?:"[^"]*"|'[^']*'|`
)

type maskRule struct {
	re   *regexp.Regexp
	with string
}

var maskRules = []maskRule{
	// \x02 keeps the rule for "--password x" away from switches; the last rule takes it out again
	{regexp.MustCompile(`(?i)((?:^|[\s"'])` + switches + `)(` + secretWord + `(?:[\s"'=]|$))`), "${1}\x02${2}"},
	// scheme://user:password@host
	{regexp.MustCompile(`(://[^/\s:@"']*:)[^/\s"']+@`), "${1}***@"},
	// a token instead of the user name; the key in the address of a torrent tracker
	{regexp.MustCompile(`(://)[^/\s:@"']{16,}@`), "${1}***@"},
	{regexp.MustCompile(`(/)[0-9A-Za-z]{16,}(/announce)`), "${1}***${2}"},
	// "Authorization: Bearer x", "Cookie: a=b; c=d"; quoted, then bare
	{regexp.MustCompile(`(?i)("(?:[\w-]*-)?(?:authorization|cookie)\s*:\s*)(?:\\.|[^"\\])+`), "${1}***"},
	{regexp.MustCompile(`(?i)('(?:[\w-]*-)?(?:authorization|cookie)\s*:\s*)[^']+`), "${1}***"},
	{regexp.MustCompile(`(?i)(\b(?:authorization|cookie)\s*[:=]\s*)(?:(?:basic|bearer|digest|token)\s+)?[^\s"']+`), "${1}***"},
	{regexp.MustCompile(`(?i)(\bbearer[\s\x01]+)[^\s"']{8,}`), "${1}***"},
	// X-Api-Key: x, {"password": "x"}; a colon also occurs in file names, so the name must start a word, and a path is not a value
	{regexp.MustCompile(`(?i)((?:^|[\s"'{,=])` + secretName + `["']?\s*:[\s\x01]*)` + quotedOr + `[^\s\x01/"'][^\s"']*)`), "${1}***"},
	// --password=x, DB_PASSWORD=x, ?token=x
	{regexp.MustCompile(`(?i)((?:^|[^\w])` + secretName + `["']?=)` + quotedOr + `[^\s"']+)`), "${1}***"},
	// password = x in a connection string
	{regexp.MustCompile(`(?i)((?:^|[^\w])` + secretName + `["']?[\s\x01]+=[\s\x01]*)` + quotedOr + `[^\s\x01"']+)`), "${1}***"},
	{regexp.MustCompile(`((?:^|[\s"'])[A-Z][A-Z0-9_]*_KEY=)` + quotedOr + `[^\s"']+)`), "${1}***"},
	// --password x; two characters like -h are the next option
	{regexp.MustCompile(`(?i)((?:^|[\s"'])--?` + secretName + `\s+)` + quotedOr + `[^\s"'-][^\s"']*|-[^\s"'-][^\s"']+)`), "${1}***"},
	// Short options of common programs
	{regexp.MustCompile(`(\bcurl\s(?:.*?\s)?(?:-\w*[uU]|--user|--proxy-user)[\s=]*"[^\s:"']*:)[^"]+`), "${1}***"},
	{regexp.MustCompile(`(\bcurl\s(?:.*?\s)?(?:-\w*[uU]|--user|--proxy-user)[\s=]*["']?[^\s:"']+:)[^\s"']+`), "${1}***"},
	{regexp.MustCompile(`(\bcurl\s(?:.*?\s)?(?:-\w*b\s*|--cookie[\s=]+))` + quotedOr + `[^\s"']+)`), "${1}***"},
	{regexp.MustCompile(`(\bsshpass\s+-p\s*)` + quotedOr + `[^\s"']+)`), "${1}***"},
	{regexp.MustCompile(`((?:^|[\s/;&|"'])(?:mysql\w*|mariadb[\w-]*|7z\w*|unrar|rar)\s(?:.*?\s)?-h?p)` + quotedOr + `[^\s"']+)`), "${1}***"},
	{regexp.MustCompile(`((?:^|[\s/;&|"'])mongo(?:dump|restore|export|import|stat|top|sh)\s(?:.*?\s)?-p[\s=]*)` + quotedOr + `[^\s"']+)`), "${1}***"},
	{regexp.MustCompile(`((?:^|[\s/;&|"'])(?:zip|unzip|ipmitool|mosquitto_\w+)\s(?:.*?\s)?-P\s*)` + quotedOr + `[^\s"'/][^\s"']*)`), "${1}***"},
	{regexp.MustCompile(`(\blftp\s(?:.*?\s)?-u\s*["']?[^\s,"']+,)[^\s"']+`), "${1}***"},
	{regexp.MustCompile(`(\b(?:yt-dlp|youtube-dl|veracrypt|docker\s+login)\s(?:.*?\s)?-p\s+)` + quotedOr + `[^\s"']+)`), "${1}***"},
	{regexp.MustCompile(`(\btransmission-remote\s(?:.*?\s)?(?:-n|--auth)[\s=]*["']?[^\s:"']+:)[^\s"']+`), "${1}***"},
	{regexp.MustCompile(`(\bopenssl\s(?:.*?\s)?-[kK]\s+)` + quotedOr + `[^\s"']+)`), "${1}***"},
	// Addresses that are a password themselves: Telegram bots, Discord and Slack webhooks
	{regexp.MustCompile(`(/bot\d+:)[\w-]+`), "${1}***"},
	{regexp.MustCompile(`(/webhooks/\d+/|/api/push/|hooks\.slack\.com/services/)[\w/-]+`), "${1}***"},
	{regexp.MustCompile(`(\bredis-cli\s(?:.*?\s)?-a\s+)` + quotedOr + `[^\s"']+)`), "${1}***"},
	{regexp.MustCompile(`((?:^|\s)(?:-U|--user)[\s=]*["']?[^\s%"']+%)[^\s"']+`), "${1}***"},
	{regexp.MustCompile(`\x02`), ""},
}

// Every rule needs one of these; checking first keeps the usual command line away from the regexps.
var maskHints = []string{"://", "pass", "pwd", "secret", "token", "key", "auth", "cookie", "bearer", "curl", "mysql", "mariadb", "7z", "rar ", "rar\x00", "redis-cli", "%",
	"credential", "mongo", "zip", "ipmitool", "mosquitto", "openssl", "/bot", "webhook", "hooks.slack",
	"signature", "/announce", "lftp", "yt-dlp", "youtube-dl", "veracrypt", "login", "transmission-remote"}

func needsMask(s string) bool {
	low := strings.ToLower(s)
	return slices.ContainsFunc(maskHints, func(h string) bool { return strings.Contains(low, h) })
}

// In a list of arguments the end of a value is known, whatever quotes are in it.
var (
	argValue  = regexp.MustCompile(`(?i)^((?:--?)?` + secretName + `=|(?:--header=|-H)?` + secretName + `\s*:|(?:--header=|-H)?(?:[\w-]*-)?(?:authorization|cookie):).`)
	argOther  = regexp.MustCompile(`(?i)^(?:$|--|-[a-z]$)`) // not a value: empty, or the next option
	argSwitch = regexp.MustCompile(`(?i)^` + switches + secretWord + `$`)
	argName   = regexp.MustCompile(`(?i)^--?` + secretName + `$`)
	curlUser  = regexp.MustCompile(`^(?:-\w*[uU]|--(?:proxy-)?user)$`)
	curlAuth  = regexp.MustCompile(`^((?:-\w*[uU]|--(?:proxy-)?user=)[^:]+:).`)
)

// MaskSecrets replaces what looks like a password, token or key in a command line with ***.
func MaskSecrets(s string) string {
	if needsMask(s) {
		for _, r := range maskRules {
			s = r.re.ReplaceAllString(s, r.with)
		}
	}
	return s
}

// remotes take a whole command line as one argument.
var remotes = map[string]bool{"ssh": true, "autossh": true, "tmux": true, "screen": true}

// MaskVersion goes up whenever the rules change: a history written with fewer rules is masked again.
const MaskVersion = 5

// maskArgs joins NUL-separated arguments with spaces, masked. Spaces inside an argument are hidden from the rules
// (as \x01), so a password with spaces is masked whole; a script after -c is masked like a command line of its own.
func maskArgs(raw string) string {
	if strings.IndexByte(raw, 0) < 0 {
		return MaskSecrets(raw) // one argument, or a title set by the program
	}
	if !needsMask(raw) {
		return strings.ReplaceAll(raw, "\x00", " ")
	}
	args := strings.Split(raw, "\x00")
	runs := slices.ContainsFunc(args[:min(4, len(args))], func(a string) bool { return remotes[a[strings.LastIndexByte(a, '/')+1:]] })
	curl := slices.ContainsFunc(args[:min(4, len(args))], func(a string) bool { return a[strings.LastIndexByte(a, '/')+1:] == "curl" })
	for i, a := range args {
		if curl { // -u name:password
			if name, pw, ok := strings.Cut(a, ":"); ok && pw != "" && i > 0 && curlUser.MatchString(args[i-1]) {
				args[i] = strings.ReplaceAll(name, " ", "\x01") + ":***"
				continue
			}
			if m := curlAuth.FindStringSubmatch(a); m != nil {
				args[i] = m[1] + "***"
				continue
			}
		}
		if i > 0 && !argOther.MatchString(a) && argName.MatchString(args[i-1]) && !argSwitch.MatchString(args[i-1]) {
			args[i] = "***"
			continue
		}
		if i > 0 && shellFlag(args[i-1]) {
			continue
		}
		if runs && i > 0 && strings.IndexByte(a, ' ') > 0 { // a command line in one argument, for another shell
			args[i] = MaskSecrets(a)
			continue
		}
		if strings.ContainsAny(a, `"'`) {
			if m := argValue.FindStringSubmatch(a); m != nil {
				args[i] = m[1] + "***"
				continue
			}
		}
		args[i] = strings.Map(func(c rune) rune {
			if c == ' ' || c == '\t' || c == '\n' {
				return '\x01'
			}
			return c
		}, a)
	}
	return strings.ReplaceAll(MaskSecrets(strings.Join(args, " ")), "\x01", " ")
}

// shellFlag: -c, or combined as in bash -lc.
func shellFlag(a string) bool {
	return len(a) >= 2 && len(a) <= 5 && a[0] == '-' && a[1] != '-' && a[len(a)-1] == 'c'
}
