package attrib

import (
	"strings"
	"testing"
)

func TestMaskSecrets(t *testing.T) {
	for _, c := range []struct{ in, want string }{ // | separates arguments
		{"app|--password=hunter2|/mnt/x", "app --password=*** /mnt/x"},
		{"app|--password|my long secret|/mnt/x", "app --password *** /mnt/x"},
		{"app|--db-pass=a b c|-v", "app --db-pass=*** -v"},
		{"env|PGPASSWORD=hunter2|psql", "env PGPASSWORD=*** psql"},
		{"docker|run|-e|MYSQL_ROOT_PASSWORD=hunter2|-e|AWS_SECRET_ACCESS_KEY=hunter2|img", "docker run -e MYSQL_ROOT_PASSWORD=*** -e AWS_SECRET_ACCESS_KEY=*** img"},
		{"mount|-o|username=a,password=hunter2,vers=3|//h/s", "mount -o username=a,password=*** //h/s"},
		{"curl|-u|bob:hunter2|https://h/", "curl -u bob:*** https://h/"},
		{"curl|-s|--user=bob:hunter2|https://h/", "curl -s --user=bob:*** https://h/"},
		{"curl|-H|Authorization: Bearer hunter2hunter2|https://h/", "curl -H Authorization:*** https://h/"},
		{"curl|-H|X-Emby-Token: hunter2|https://h/a", "curl -H X-Emby-Token: *** https://h/a"},
		{`curl|-d|{"user":"a","password":"hunter2"}|https://h/`, `curl -d {"user":"a","password":***} https://h/`},
		{"curl|https://h/p?a=1&api_key=hunter2", "curl https://h/p?a=1&api_key=***"},
		{"git|clone|https://bob:hunter2@h/r.git", "git clone https://bob:***@h/r.git"},
		{"sshpass|-p|hunter2|ssh|h", "sshpass -p *** ssh h"},
		{"sshpass|-phunter2|ssh|h", "sshpass -p*** ssh h"},
		{"mysqldump|-uroot|-phunter2|db", "mysqldump -uroot -p*** db"},
		{"/usr/bin/mysql|-phunter2", "/usr/bin/mysql -p***"},
		{"7z|x|-phunter2|/mnt/a.7z", "7z x -p*** /mnt/a.7z"},
		{"redis-cli|-a|hunter2|ping", "redis-cli -a *** ping"},
		{"smbclient|//h/s|-U|bob%hunter2", "smbclient //h/s -U bob%***"},
		{"bash|-c|PASSWORD='hunter2 x' tar cf /mnt/a.tar /b", "bash -c PASSWORD=*** tar cf /mnt/a.tar /b"},
		{`bash|-lc|curl -H "Authorization: Bearer hunter2 x" https://h/ > /mnt/a`, `bash -lc curl -H "Authorization: ***" https://h/ > /mnt/a`},
		{"bash|-c|mysql -u root --password hunter2 < /mnt/a", "bash -c mysql -u root --password *** < /mnt/a"},

		// left alone
		{"restic|--password-file|/root/pw|backup|/mnt/x", ""},
		{"restic|--password-file=/root/pw|backup", ""},
		{"docker|run|--user|99:100|-v|/etc/passwd:/etc/passwd|-p|8080:80|img", ""},
		{"docker|login|--password-stdin|h", ""},
		{"env|PWD=/home/a|OLDPWD=/|ls", "env PWD=*** OLDPWD=*** ls"}, // harmless, and pwd= is a password elsewhere
		{"cat|/mnt/user/Movies/The Secret: Part 1.mkv", ""},
		{"find|/mnt/disk1/library|-path|*/token/*|-name|key", ""},
		{"curl|http://localhost:8080/a@b", ""},
		{"ssh-keygen|-f|/root/.ssh/id_ed25519", ""},
		{"/usr/bin/php|/usr/local/emhttp/plugins/a/b.php", ""},
		{"sshd-session: root@pts/0", ""},
		{"nginx: worker process", ""},
	} {
		if c.want == "" {
			c.want = strings.ReplaceAll(c.in, "|", " ")
		}
		got := cmdString([]byte(strings.ReplaceAll(c.in, "|", "\x00") + "\x00"))
		if got != c.want {
			t.Errorf("%s\n got %q\nwant %q", c.in, got, c.want)
		}
	}
	// A secret at the point where the command line is cut must not lose what identifies it.
	long := "git\x00" + strings.Repeat("a", 370) + "\x00https://bob:hunter2hunter2hunter2@h/r\x00"
	if got := cmdString([]byte(long)); strings.Contains(got, "hunter2") {
		t.Errorf("secret at the cut: %q", got)
	}
}

func BenchmarkCmdString(b *testing.B) {
	plain := []byte("/usr/lib/app/server\x00--library\x00/mnt/user/Media\x00--port\x008080\x00")
	secret := []byte("curl\x00-u\x00bob:hunter2\x00https://example.com/a?token=hunter2\x00")
	b.Run("plain", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			cmdString(plain)
		}
	})
	b.Run("secret", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			cmdString(secret)
		}
	})
}
