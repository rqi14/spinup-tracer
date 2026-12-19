<?php
// End-to-end: runs api.php's real main path (as the web server would) against a fake daemon on a unix socket.
// php plugin/test_e2e.php
$sock = '/tmp/dw-test.sock'; @unlink($sock);
$api = __DIR__ . '/usr/local/emhttp/plugins/spinuptracer/api.php';
function run(string $api, string $sock, string $method, array $q): string {
	$code = '$_SERVER["REQUEST_METHOD"]=' . var_export($method, true) . ';$_GET=' . var_export($q, true) . ';define("ST_SOCKET",' . var_export($sock, true) . ');require ' . var_export($api, true) . ';echo "|".http_response_code();';
	return shell_exec('php -d output_buffering=0 -r ' . escapeshellarg($code));
}
$fail = 0;
function t($n, $c) { global $fail; if (!$c) $fail++; echo ($c ? "ok   " : "FAIL ") . "$n\n"; }

// 1. daemon down (no socket file)
$out = run($api, $sock, 'GET', ['path' => '/api/state']);
t('daemon down -> 502 json', $out === '{"error":"spinuptracer unavailable"}|502');

// 2. fake daemon (separate process)
@unlink("/tmp/dw-req.log");
$proc = proc_open([PHP_BINARY, __DIR__ . "/fake_daemon.php", $sock, "/tmp/dw-req.log"], [], $pipes);
for ($i = 0; $i < 50 && !file_exists($sock); $i++) usleep(100000);
$out = run($api, $sock, 'GET', ['path' => '/api/wakes', 'limit' => '40', 'disk' => 'disk1']);
t('GET relayed', $out === '{"ok":true,"echo":"GET /api/wakes?disk=disk1&limit=40 HTTP/1.0"}|200');
$out = run($api, $sock, 'POST', ['path' => '/api/pause', 'minutes' => '30']);
t('POST relayed', str_contains($out, 'POST /api/pause?minutes=30 HTTP/1.0') && str_ends_with($out, '|200'));
$out = run($api, $sock, 'GET', ['path' => '/api/wakes/999']);
t('upstream 404 passed through', $out === '{"error":"no such wake"}|404');
$before = file_get_contents('/tmp/dw-req.log');
$out = run($api, $sock, 'GET', ['path' => '/api/wakes', 'limit' => '9999']);
t('invalid -> 400, never reaches daemon', $out === '{"error":"bad limit"}|400' && file_get_contents('/tmp/dw-req.log') === $before);
$code = 'define("ST_NO_MAIN",1);define("ST_SOCKET",' . var_export($sock, true) . ');require ' . var_export($api, true) . ';$r=st_relay("GET","/api/culprits?format=text");echo $r[2]."|".$r[1];$r=st_relay("GET","/api/state");echo $r[2];';
$out = shell_exec('php -r ' . escapeshellarg($code));
t('text/plain passed through', $out === "text/plain|#1  plain text\napplication/json");
echo "daemon saw:\n" . file_get_contents('/tmp/dw-req.log');
proc_terminate($proc); @unlink($sock);
exit($fail ? 1 : 0);
