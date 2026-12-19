<?php
/*
 * Spinup Tracer: relay between the webGui page and the daemon's unix socket.
 *
 * Request shape:  /plugins/spinuptracer/api.php?path=/api/wakes&limit=40
 *   path   one of the whitelisted daemon endpoints (see st_routes())
 *   others the endpoint's own parameters, each validated; unknown ones are rejected
 * POST endpoints (pause, resume, note) take their parameters in the same query string.
 * Unraid's local_prepend.php enforces csrf_token on every POST (field or X-CSRF-Token header).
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
function st_disk($v) { return (is_string($v) && preg_match('/^[a-z0-9]{1,32}$/', $v)) ? $v : null; }
function st_since($v) { return (is_string($v) && preg_match('/^[0-9]{1,15}(\.[0-9]{1,9})?$/', $v)) ? $v : null; }
function st_text($v) {
	if (!is_string($v)) return null;
	$ok = preg_match('/^[^\x00-\x1f\x7f]{1,200}$/u', $v);   // false (invalid UTF-8) or 0 -> reject
	return $ok === 1 ? $v : null;
}

/* method + path => [param => [validator, required]] */
function st_routes(): array {
	return [
		'GET /api/state'  => [],
		'GET /api/wakes'  => ['disk' => ['st_disk', false], 'since' => ['st_since', false], 'limit' => [st_int(1, 500), false]],
		'GET /api/stats'  => ['days' => [st_int(1, 90), false]],
		'GET /api/notes'  => [],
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
		if ($query) return $fail(400, 'unexpected parameter');
		return ['ok' => true, 'target' => '/api/wakes/' . $m[1]];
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

/* Talk HTTP/1.0 to the daemon. Returns [status, body] or null if unreachable. */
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
	return [(int)$m[1], substr($raw, $sep + 4)];
}

function st_reply(int $code, string $body) {
	http_response_code($code);
	header('Content-Type: application/json');
	header('Cache-Control: no-store');
	header('X-Content-Type-Options: nosniff');
	echo $body;
}

if (!defined('ST_NO_MAIN')) {
	$method = $_SERVER['REQUEST_METHOD'] ?? 'GET';
	$v = st_validate($method, $_GET['path'] ?? null, $_GET);
	if (!$v['ok']) {
		st_reply($v['code'], json_encode(['error' => $v['error']]));
	} else {
		$r = st_relay($method, $v['target'], ST_SOCKET);
		if ($r === null) st_reply(502, '{"error":"spinuptracer unavailable"}');
		else st_reply($r[0], $r[1]);
	}
}
