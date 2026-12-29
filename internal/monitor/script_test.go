package monitor

import "testing"

func TestOrigin(t *testing.T) {
	for _, c := range []struct {
		cmd     string
		parents []string
		want    string
	}{
		{"cat /a", nil, "(host)"},
		{"rm x", []string{"/bin/bash ./run.sh"}, "in run.sh"},
		{"mv a b", []string{"/opt/tools/versions.sh"}, "in versions.sh"},
		{"cp -al a b", []string{"/bin/bash /tmp/user.scripts/tmpScripts/nightly copy/script", `sh -c -- /tmp/user.scripts/tmpScripts/nightly\ copy/script  >> /tmp/x`, "/usr/sbin/crond"}, "in nightly copy"},
		{"mkdir x", []string{"/bin/sh -c mkdir x", "bash /boot/config/plugins/user.scripts/scripts/runner/script --loop"}, "in runner"},
		{"find /mnt", []string{"/bin/timeout 30 find /mnt", "/bin/bash /usr/local/emhttp/plugins/demo/scripts/cache_dirs -l off"}, "in cache_dirs"},
		{"python3 -u /opt/scan.py --all", nil, "in scan.py"},
		{"cat", []string{"bash -c mkdir -p /mnt/disk1/x && cat", "sshd-session: root@notty"}, "(ssh)"},
		{"mv a b", []string{"bash -s -- /mnt/user/x.sh", "sshd-session: root@notty"}, "(ssh)"},
		{"ls", []string{"-bash", "sshd-session: root@pts/0"}, "(ssh)"},
		{"cat", []string{"bash", "/usr/sbin/crond"}, "(host)"},
	} {
		if got := origin(c.cmd, c.parents); got != c.want {
			t.Errorf("%q %q: got %q, want %q", c.cmd, c.parents, got, c.want)
		}
	}
}
