<?php
/*
 * Spinup Tracer: relay between the webGui page and the daemon's unix socket.
 *
 * Request shape:  /plugins/spinuptracer/api.php?path=/api/wakes&limit=40
 *   path   one of the whitelisted daemon endpoints (see st_routes())
 *   others the endpoint's own parameters, each validated; unknown ones are rejected
 * POST endpoints (pause, resume, note) take their parameters in the same query string.
 * Unraid's local_prepend.php enforces csrf_token on every POST (the field; Unraid 7.1 and 7.2 do not read the X-CSRF-Token header).
 */

defined('ST_SOCKET') || define('ST_SOCKET', '/var/run/spinuptracer.sock');   // overridable only by tests

/* Parameter validators: return the canonical string, or null if invalid. */
function st_int(int $min, int $max): callable {
	return function ($v) use ($min, $max) {
		if (!is_string($v) || !preg_match('/^[0-9]{1,9}$/', $v)) return null;
		$n = (int)$v;
		return ($n >= $min && $n <= $max) ? (string)$n : null;
	};
}
function st_disk($v) { return (is_string($v) && preg_match('/^[a-z0-9~._-]{1,48}$/D', $v)) ? $v : null; }
/* unix seconds, or a duration back from now: 90m, 24h, 7d */
function st_since($v) { return (is_string($v) && preg_match('/^([0-9]{1,15}(\.[0-9]{1,9})?|[0-9]{1,9}[smhd])$/', $v)) ? $v : null; }
function st_format($v) { return ($v === 'json' || $v === 'text') ? $v : null; }
function st_bool($v) { return ($v === '0' || $v === '1') ? $v : null; }
function st_text($v) {
	if (!is_string($v)) return null;
	$ok = preg_match('/^[^\x00-\x1f\x7f]{1,200}$/u', $v);   // false (invalid UTF-8) or 0 -> reject
	return $ok === 1 ? $v : null;
}

/* Parameters every read endpoint takes: the output format and, for wake records, how much detail. */
function st_common(): array {
	return ['format' => ['st_format', false], 'verbose' => ['st_bool', false]];
}

/* method + path => [param => [validator, required]] */
function st_routes(): array {
	$c = st_common();
	return [
		'GET /api/state'  => $c,
		'GET /api/wakes'  => $c + ['disk' => ['st_disk', false], 'since' => ['st_since', false], 'limit' => [st_int(1, 500), false]],
		'GET /api/stats'  => $c + ['days' => [st_int(1, 90), false]],
		'GET /api/culprits' => $c + ['days' => [st_int(1, 90), false], 'disk' => ['st_disk', false], 'limit' => [st_int(1, 100), false], 'expected' => ['st_bool', false]],
		'GET /api/advice' => $c,
		'GET /api/timeline' => $c + ['hours' => [st_int(1, 720), false], 'disk' => ['st_disk', false]],
		'GET /api/holders' => ['hours' => [st_int(1, 720), false], 'disk' => ['st_disk', true]],
		'GET /api/notes'  => [],
		'GET /api/pool-io' => [],
		'POST /api/pause' => ['minutes' => [st_int(1, 720), true]],
		'POST /api/resume' => [],
		'POST /api/note'  => ['text' => ['st_text', true], 'minutes' => [st_int(1, 720), false]],
	];
}

/*
 * Validate a request. Returns ['ok' => true, 'target' => '/api/...?query']
 * or ['ok' => false, 'code' => int, 'error' => string].
 */
function st_validate(string $method, $path, array $query): array {
	$fail = fn(int $c, string $e) => ['ok' => false, 'code' => $c, 'error' => $e];
	if (!is_string($path)) return $fail(400, 'missing path');
	unset($query['path']);
	$routes = st_routes();

	if (preg_match('#^/api/wakes/([0-9]{1,12})$#', $path, $m)) {   // single wake
		if ($method !== 'GET') return $fail(405, 'method not allowed');
		$one = st_common();
		foreach ($query as $name => $_) if (!isset($one[$name])) return $fail(400, 'unexpected parameter');
		$parts = [];
		foreach ($one as $name => [$check, $_r]) {
			if (!array_key_exists($name, $query)) continue;
			$val = $check($query[$name]);
			if ($val === null) return $fail(400, "bad $name");
			$parts[] = $name . '=' . rawurlencode($val);
		}
		return ['ok' => true, 'target' => '/api/wakes/' . $m[1] . ($parts ? '?' . implode('&', $parts) : '')];
	}
	$known = false;
	foreach ($routes as $k => $_) if (substr($k, strpos($k, ' ') + 1) === $path) $known = true;
	if (!$known) return $fail(404, 'not found');
	$key = "$method $path";
	if (!isset($routes[$key])) return $fail(405, 'method not allowed');

	$spec = $routes[$key];
	foreach ($query as $name => $_) if (!isset($spec[$name])) return $fail(400, 'unexpected parameter');
	$parts = [];
	foreach ($spec as $name => [$check, $required]) {
		if (!array_key_exists($name, $query)) {
			if ($required) return $fail(400, "missing $name");
			continue;
		}
		$val = $check($query[$name]);
		if ($val === null) return $fail(400, "bad $name");
		$parts[] = $name . '=' . rawurlencode($val);
	}
	return ['ok' => true, 'target' => $path . ($parts ? '?' . implode('&', $parts) : '')];
}

/* Talk HTTP/1.0 to the daemon. Returns [status, body, content type] or null if unreachable. */
function st_relay(string $method, string $target, string $sock = ST_SOCKET): ?array {
	$fp = @stream_socket_client('unix://' . $sock, $errno, $errstr, 3);
	if (!$fp) return null;
	stream_set_timeout($fp, 15);
	fwrite($fp, "$method $target HTTP/1.0\r\nHost: spinuptracer\r\nConnection: close\r\nContent-Length: 0\r\n\r\n");
	$raw = '';
	while (!feof($fp) && strlen($raw) < 8 * 1024 * 1024) {
		$chunk = fread($fp, 65536);
		if ($chunk === false || $chunk === '') {
			if (stream_get_meta_data($fp)['timed_out']) break;
			continue;
		}
		$raw .= $chunk;
	}
	fclose($fp);
	$sep = strpos($raw, "\r\n\r\n");
	if ($sep === false || !preg_match('#^HTTP/1\.[01] ([0-9]{3})#', $raw, $m)) return null;
	$type = preg_match('/^Content-Type:\s*([^\r\n;]+)/mi', substr($raw, 0, $sep), $t) ? strtolower(trim($t[1])) : 'application/json';
	$body = substr($raw, $sep + 4);
	// Cut short (too long, or the daemon stopped): half an answer is none.
	if (preg_match('/^Content-Length:\s*([0-9]+)/mi', substr($raw, 0, $sep), $l) && strlen($body) < (int)$l[1]) return null;
	return [(int)$m[1], $body, $type];
}

function st_reply(int $code, string $body, string $type = 'application/json') {
	http_response_code($code);
	// Only the two types the daemon produces are passed through; anything else is served as JSON.
	header('Content-Type: ' . ($type === 'text/plain' ? 'text/plain; charset=utf-8' : 'application/json'));
	header('Cache-Control: no-store');
	header('X-Content-Type-Options: nosniff');
	echo $body;
}

/*
 * What someone needs to find out, or to report, why the daemon does not answer. Works without the daemon.
 * reason: ok, disabled, array_stopped, not_running, no_answer
 */
function st_diag(string $root = '', string $sock = ST_SOCKET): array {
	$read = fn(string $f) => (string)@file_get_contents($root . $f);
	$val = fn(string $text, string $key) => preg_match('/^' . $key . '(?:="?|:\s*)([^"\r\n]*)/m', $text, $m) ? $m[1] : '';
	// The first 15 lines and the last 40: a crash message is followed by a long trace.
	$log = function (string $f) use ($read) {
		$l = explode("\n", rtrim($read($f)));
		if (count($l) > 55) $l = array_merge(array_slice($l, 0, 15), ['[...]'], array_slice($l, -40));
		$s = implode("\n", array_map(fn($x) => substr($x, 0, 300), $l));
		return $s === '' ? '(empty or missing)' : $s;
	};
	// the first match counts: a key missing in the settings file has its default
	$cfg = $read('/boot/config/plugins/spinuptracer/spinuptracer.cfg') . "\n" . $read('/usr/local/emhttp/plugins/spinuptracer/default.cfg');
	$service = $val($cfg, 'SERVICE');
	$array = $val($read('/var/local/emhttp/var.ini'), 'mdState');
	$pid = (int)$read('/var/run/spinuptracer.pid');
	$status = $pid > 0 ? $read("/proc/$pid/status") : '';
	$running = $val($status, 'Name') === 'spinuptracerd';
	$fp = @stream_socket_client('unix://' . $sock, $errno, $errstr, 3);
	if ($fp) fclose($fp);

	if ($service !== 'enable') $reason = 'disabled';
	elseif ($running) $reason = $fp ? 'ok' : 'no_answer';
	else $reason = $array === 'STARTED' ? 'not_running' : 'array_stopped';

	$ver = preg_match('/<!ENTITY\s+version\s+"([^"]+)"/', $read('/var/log/plugins/spinuptracer.plg'), $m) ? $m[1] : '?';
	$kernel = $root === '' ? trim((string)@shell_exec("dmesg -T 2>/dev/null | grep -E 'spinuptracer|Out of memory' | tail -n 5")) : '';
	$report = implode("\n", [
		'Spinup Tracer ' . $ver . ', Unraid ' . ($val($read('/etc/unraid-version'), 'version') ?: '?') . ', kernel ' . php_uname('r') . ', ' . trim((string)@shell_exec('date')),
		'status: ' . $reason . '; service ' . ($service ?: '?') . ', array ' . ($array ?: '?') . ', data directory ' . ($val($cfg, 'DATA_DIR') ?: '(default)'),
		'process: ' . ($running ? "pid $pid, state " . $val($status, 'State') . ', helper memory ' . $val($status, 'VmRSS') : 'none') . '; socket: ' . ($fp ? 'answers' : $errstr),
		'', '--- log of this run', $log('/var/log/spinuptracer.log'),
		'', '--- log of the previous run', $log('/var/log/spinuptracer.log.1'),
		'', '--- kernel messages', $kernel ?: '(none)',
	]);
	return ['reason' => $reason, 'report' => $report];
}

if (!defined('ST_NO_MAIN')) {
	$method = $_SERVER['REQUEST_METHOD'] ?? 'GET';
	if ($method === 'GET' && ($_GET['path'] ?? null) === '/diag') {   // answered here, not by the daemon
		st_reply(200, json_encode(st_diag(), JSON_INVALID_UTF8_SUBSTITUTE));
		return;
	}
	$v = st_validate($method, $_GET['path'] ?? null, $_GET);
	if (!$v['ok']) {
		st_reply($v['code'], json_encode(['error' => $v['error']]));
	} else {
		$r = st_relay($method, $v['target'], ST_SOCKET);
		if ($r === null) st_reply(502, '{"error":"spinuptracer unavailable"}');
		else st_reply($r[0], $r[1], $r[2]);
	}
}
