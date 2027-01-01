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
		{"python3 /opt/photos/main.py", nil, "in photos/main.py"},
		{"/opt/backup/run.sh", nil, "in backup/run.sh"},
		{"cp -al a b", []string{"/bin/bash /tmp/user.scripts/tmpScripts/nightly copy/script", `sh -c -- /tmp/user.scripts/tmpScripts/nightly\ copy/script  >> /tmp/x`, "/usr/sbin/crond"}, "in nightly copy"},
		{"mkdir x", []string{"/bin/sh -c mkdir x", "bash /boot/config/plugins/user.scripts/scripts/runner/script --loop"}, "in runner"},
		{"find /mnt", []string{"/bin/timeout 30 find /mnt", "/bin/bash /opt/demo/scripts/cache_dirs -l off"}, "in cache_dirs"},
		{"python3 -u /opt/scan.py --all", nil, "in scan.py"},
		{"cat", []string{"bash -c mkdir -p /mnt/disk1/x && cat", "sshd-session: root@notty"}, "(ssh)"},
		{"mv a b", []string{"bash -s -- /mnt/user/x.sh", "sshd-session: root@notty"}, "(ssh)"},
		{"ls", []string{"-bash", "sshd-session: root@pts/0"}, "(ssh)"},
		{"cat", []string{"bash", "/usr/sbin/crond"}, "(cron)"},
		{"rm x", []string{"/bin/sh", "/usr/sbin/atd -b 15 -l 1"}, "(at)"},
		{"ls", []string{"bash --login", "/usr/bin/ttyd -d0 -W"}, "(terminal)"},
		{"rm x", []string{"sh -c rm x", "php-fpm: pool www", "php-fpm: master process (/etc/php-fpm.conf)"}, "(web)"},
		{"dd", []string{"bash /tmp/copy.sh", "/bin/sh", "/usr/sbin/atd -b 15 -l 1"}, "in copy.sh"},
	} {
		if got := origin(c.cmd, c.parents); got != c.want {
			t.Errorf("%q %q: got %q, want %q", c.cmd, c.parents, got, c.want)
		}
	}
}

func TestSSHJob(t *testing.T) {
	sshd := []string{"sshd-session: root@notty", "sshd: /usr/sbin/sshd"}
	for line, want := range map[string]string{
		"bash -c mkdir -p '/mnt/disk1/a;b'; chown nobody:users '/mnt/disk1/a;b'; cat > '/mnt/di": "mkdir, chown, cat",
		"bash -c cd /tmp && A=1 timeout 5 df -h /mnt/disk1 | grep -c x":                          "df, grep",
		"rsync --server -vlogDtpre.iLsfxCIvu . /mnt/disk1/x":                                     "rsync",
		"-bash": "",
	} {
		if got := jobName("cat", append([]string{line}, sshd...)); got != want {
			t.Errorf("%q = %q, want %q", line, got, want)
		}
	}
	if got := jobName("/usr/bin/find /mnt/disk1", sshd); got != "find" { // the login ran it directly
		t.Error(got)
	}
	if got := jobName("cat x", []string{"crond"}); got != "cat" {
		t.Error(got)
	}
	if got := jobName("mv a b", []string{"bash -s -- /mnt/disk1/a.mkv", "sshd-session: root@notty"}); got != "" {
		t.Error(got)
	}
}

func TestPluginOrigin(t *testing.T) {
	mover := "/usr/bin/php /usr/local/emhttp/plugins/ca.mover.tuning/mover.php crond start"
	for _, c := range []struct {
		want    string
		parents []string
	}{
		{"in plugin ca.mover.tuning", []string{"/usr/bin/rsync", mover}},
		{"in plugin dynamix.cache.dirs", []string{"/bin/bash /usr/local/emhttp/plugins/dynamix.cache.dirs/scripts/cache_dirs -i data"}},
		{"in plugin ca.mover.tuning", []string{"/usr/bin/xargs -0 mv", "mover /usr/local/emhttp/plugins/ca.mover.tuning/age_mover start"}},
		{"(host)", []string{"mover start"}},
		{"in plugin vmbackup", []string{"/bin/bash /tmp/vmbackup/scripts/default/user-script.sh"}},
		{"in nightly.sh", []string{"/bin/bash /usr/sbin/rclone sync /mnt/user/a b:", "bash /boot/nightly.sh"}},
		{"(cron)", []string{"/bin/bash /usr/sbin/rclone sync /mnt/user/a b:", "/usr/sbin/crond -l notice"}},
		{"in plugin x", []string{"/usr/local/emhttp/plugins/x/daemon --now"}},
		{"in nightly.sh", []string{"/bin/sh /boot/nightly.sh", mover}},
		{"in my job", []string{"/bin/bash /tmp/user.scripts/tmpScripts/my job/script", "/usr/bin/php /usr/local/emhttp/plugins/user.scripts/startBackground.php /tmp/user.scripts/tmpScripts/my job/script"}},
		{"in app/versions.sh", []string{"/mnt/user/appdata/app/versions.sh"}},
		{"in app/versions.sh", []string{"/bin/bash /mnt/user/appdata/app/bin/versions.sh"}},
		{"(host)", []string{"cat /usr/local/emhttp/plugins/x/README.md"}}, // only reads the plugin's file
	} {
		if got := origin("/usr/bin/find", c.parents); got != c.want {
			t.Errorf("%v = %q, want %q", c.parents, got, c.want)
		}
	}
}
