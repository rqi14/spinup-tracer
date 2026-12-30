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

		{"ssh|root@nas|mysqldump -uroot -phunter2 db", "ssh root@nas mysqldump -uroot -p*** db"},
		{"timeout|9|ssh|h|PASSWORD='hunter2' tar c /b", "timeout 9 ssh h PASSWORD=*** tar c /b"},
		{`curl|-H|Authorization: MediaBrowser Token="hunter2"|http://h/`, `curl -H Authorization:*** http://h/`},
		{`bash|-c|curl -H 'Authorization: MediaBrowser Token="hunter2"' http://h/`, `bash -c curl -H 'Authorization: ***' http://h/`},
		{"wget|--header=X-Emby-Token: hunter2|http://h/a", "wget --header=X-Emby-Token: *** http://h/a"},
		{"lftp|-u|bob,hunter2|sftp://h", "lftp -u bob,*** sftp://h"},
		{"yt-dlp|-u|bob|-p|hunter2|-o|/mnt/a", "yt-dlp -u bob -p *** -o /mnt/a"},
		{"docker|login|-u|bob|-p|hunter2", "docker login -u bob -p ***"},
		{"transmission-remote|-n|bob:hunter2|-l", "transmission-remote -n bob:*** -l"},
		{"git|clone|https://ghp_hunter2hunter2@h/r.git|/mnt/b", "git clone https://***@h/r.git /mnt/b"},
		{"mktorrent|-a|https://t/hunter2hunter2hunter2/announce|/mnt/f", "mktorrent -a https://t/***/announce /mnt/f"},
		{"wget|https://t/d.php?id=1&passkey=hunter2", "wget https://t/d.php?id=1&passkey=***"},
		{"curl|http://k:3001/api/push/hunter2?status=up", "curl http://k:3001/api/push/***?status=up"},
		{"ffmpeg|-i|rtsp://admin:p@hunter2@cam/1", "ffmpeg -i rtsp://admin:***@cam/1"},
		{"rclone|sync|--b2-key|hunter2|/mnt/a|b2:x", "rclone sync --b2-key *** /mnt/a b2:x"},
		{"env|OPENAI_KEY=hunter2|x", "env OPENAI_KEY=*** x"},
		{`docker|run|-e|DB_PASSWORD=ab'hunter2|img`, "docker run -e DB_PASSWORD=*** img"},
		{"docker|run|-p|8080:80|img", "docker run -p 8080:80 img"},
		{"cp|/mnt/a/The Secret Key=1.mkv|/b", "cp /mnt/a/The Secret Key=1.mkv /b"},
		{"curl|-su|bob:hunter2|https://h/", "curl -su bob:*** https://h/"},
		{"curl|-sb|sid=hunter2|https://h/", "curl -sb *** https://h/"},
		{"curl|https://api.telegram.org/bot123456:hunter2-x_y/sendMessage", "curl https://api.telegram.org/bot123456:***/sendMessage"},
		{"curl|https://discord.com/api/webhooks/123/hunter2-_x", "curl https://discord.com/api/webhooks/123/***"},
		{"curl|https://hooks.slack.com/services/T0/B0/hunter2", "curl https://hooks.slack.com/services/***"},
		{`app|--password=ab"hunter2|-v`, "app --password=*** -v"},
		{"app|--password='hunter2|-v", "app --password=*** -v"},
		{`app|--password|ab"hunter2 x|-v`, "app --password *** -v"},
		{"app|--credentials=hunter2", "app --credentials=***"},
		{"unzip|-P|hunter2|/mnt/a.zip", "unzip -P *** /mnt/a.zip"},
		{"zip|-Phunter2|/mnt/a.zip", "zip -P*** /mnt/a.zip"},
		{"ipmitool|-H|h|-P|hunter2|power", "ipmitool -H h -P *** power"},
		{"mosquitto_pub|-t|x|-P|hunter2", "mosquitto_pub -t x -P ***"},
		{"mongodump|-u|a|-p|hunter2", "mongodump -u a -p ***"},
		{"openssl|enc|-aes256|-k|hunter2|-in|/mnt/a", "openssl enc -aes256 -k *** -in /mnt/a"},

		// left alone
		{"curl|-fsSL|https://h/a", ""},
		{"openssl|x509|-in|/a.pem|-key|/b.key", ""},
		{`sh|-c|grep "token=" /mnt/disk1/a.txt`, ""},
		{`awk|-F"password="|{print $2}|/mnt/disk1/f`, ""},
		{"docker|run|--name|mongo|-p|27017:27017", ""},
		{"rsync|-a|/mnt/disk1/zip|-P|/mnt/disk2/zip", ""},
		{"cp|/mnt/user/zip/P-1|/mnt/user/bot/a", ""},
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
	long = "sh\x00-c\x00" + strings.Repeat("a", 370) + ` --password "hunter2 ` + strings.Repeat("hunter2 ", 200) + `"`
	if got := cmdString([]byte(long)); strings.Contains(got, "hunter2") {
		t.Errorf("quoted secret at the cut: %q", got)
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
