package attrib

import (
	"strings"
	"testing"
)

// What follows a switch such as --no-password is not a password, but one further on still is.
func TestMaskSwitches(t *testing.T) {
	for in, want := range map[string]string{
		"smbclient //nas/x --no-pass -U bob":            "",
		"mysqldump --skip-password -h db shop":          "",
		"ansible-playbook --ask-vault-pass site.yml":    "",
		"psql --no-password shop":                       "",
		"pg_dump --password -h db":                      "",
		"x --no-password --password hunter2":            "x --no-password --password ***",
		"x --ask-pass -password hunter2":                "x --ask-pass -password ***",
		"x --no-pass=hunter2 y":                         "x --no-pass=*** y",
		"x --password -hunter2 y":                       "x --password *** y",
		"x --password hunter2 -h db":                    "x --password *** -h db",
		"x --no-reply-password hunter2 --token hunter2": "x --no-reply-password *** --token ***",
	} {
		if want == "" {
			want = in
		}
		if got := MaskSecrets(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
		if got := maskArgs(strings.ReplaceAll(in, " ", "\x00")); got != want {
			t.Errorf("args %q: %q", in, got)
		}
	}
}

// A connection string in one argument, whatever stands before it.
func TestMaskConnectionString(t *testing.T) {
	for _, raw := range []string{"psql\x00--no-password\x00dbname=library password = hunter2", "psql\x00dbname=library password=hunter2 user=x", "sh\x00-c\x00psql --no-password 'dbname=library password = hunter2'"} {
		if got := maskArgs(raw); strings.Contains(got, "hunter2") || !strings.Contains(got, "library") {
			t.Error(got)
		}
	}
}
