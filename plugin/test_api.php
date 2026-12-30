<?php
// php plugin/test_api.php   (validation tests, then end-to-end against a fake unix-socket daemon)
define('ST_NO_MAIN', 1);
require __DIR__ . '/usr/local/emhttp/plugins/spinuptracer/api.php';

$fail = 0;
function t(string $name, bool $cond) { global $fail; if (!$cond) $fail++; echo ($cond ? "ok   " : "FAIL ") . $name . "\n"; }
function ok($m, $p, $q = []) { return st_validate($m, $p, $q + ['path' => $p]); }
function target($m, $p, $q = []) { $r = ok($m, $p, $q); return $r['ok'] ? $r['target'] : "ERR{$r['code']}"; }

t('state', target('GET', '/api/state') === '/api/state');
t('state w/ junk param', target('GET', '/api/state', ['x' => '1']) === 'ERR400');
t('wakes defaults', target('GET', '/api/wakes') === '/api/wakes');
t('wakes full', target('GET', '/api/wakes', ['disk' => 'disk1', 'since' => '1766000000.5', 'limit' => '500']) === '/api/wakes?disk=disk1&since=1766000000.5&limit=500');
t('wakes limit 0', target('GET', '/api/wakes', ['limit' => '0']) === 'ERR400');
t('wakes limit 501', target('GET', '/api/wakes', ['limit' => '501']) === 'ERR400');
t('wakes limit abc', target('GET', '/api/wakes', ['limit' => 'abc']) === 'ERR400');
t('wakes limit array', target('GET', '/api/wakes', ['limit' => ['1']]) === 'ERR400');
t('wakes disk upper', target('GET', '/api/wakes', ['disk' => 'Disk1']) === 'ERR400');
t('wakes disk slash', target('GET', '/api/wakes', ['disk' => '../x']) === 'ERR400');
t('wakes disk 49 chars', target('GET', '/api/wakes', ['disk' => str_repeat('a', 49)]) === 'ERR400');
t('wakes pool name', target('GET', '/api/wakes', ['disk' => 'media_pool-1']) === '/api/wakes?disk=media_pool-1');
t('wakes since negative', target('GET', '/api/wakes', ['since' => '-1']) === 'ERR400');
t('wakes since junk', target('GET', '/api/wakes', ['since' => '1e9']) === 'ERR400');
t('wake id', target('GET', '/api/wakes/123') === '/api/wakes/123');
t('wake id alpha', target('GET', '/api/wakes/12a') === 'ERR404');
t('wake id traversal', target('GET', '/api/wakes/../state') === 'ERR404');
t('wake id POST', target('POST', '/api/wakes/1') === 'ERR405');
t('stats', target('GET', '/api/stats', ['days' => '90']) === '/api/stats?days=90');
t('stats days 91', target('GET', '/api/stats', ['days' => '91']) === 'ERR400');
t('stats days 0', target('GET', '/api/stats', ['days' => '0']) === 'ERR400');
t('notes', target('GET', '/api/notes') === '/api/notes');
t('pool-io', target('GET', '/api/pool-io') === '/api/pool-io');
t('pool-io w/ junk param', target('GET', '/api/pool-io', ['x' => '1']) === 'ERR400');
t('pause', target('POST', '/api/pause', ['minutes' => '30']) === '/api/pause?minutes=30');
t('pause GET', target('GET', '/api/pause', ['minutes' => '30']) === 'ERR405');
t('pause no minutes', target('POST', '/api/pause') === 'ERR400');
t('pause 720', target('POST', '/api/pause', ['minutes' => '720']) === '/api/pause?minutes=720');
t('pause 721', target('POST', '/api/pause', ['minutes' => '721']) === 'ERR400');
t('pause 0', target('POST', '/api/pause', ['minutes' => '0']) === 'ERR400');
t('pause 030 canonicalised', target('POST', '/api/pause', ['minutes' => '030']) === '/api/pause?minutes=30');
t('resume', target('POST', '/api/resume') === '/api/resume');
t('resume GET', target('GET', '/api/resume') === 'ERR405');
t('note', target('POST', '/api/note', ['text' => 'backup & test', 'minutes' => '5']) === '/api/note?text=backup%20%26%20test&minutes=5');
t('note utf8', target('POST', '/api/note', ['text' => '备份']) === '/api/note?text=%E5%A4%87%E4%BB%BD');
t('note empty', target('POST', '/api/note', ['text' => '']) === 'ERR400');
t('note missing', target('POST', '/api/note') === 'ERR400');
t('note 200 chars', str_starts_with(target('POST', '/api/note', ['text' => str_repeat('x', 200)]), '/api/note?'));
t('note 201 chars', target('POST', '/api/note', ['text' => str_repeat('x', 201)]) === 'ERR400');
t('note newline', target('POST', '/api/note', ['text' => "a\nb"]) === 'ERR400');
t('note NUL', target('POST', '/api/note', ['text' => "a\0b"]) === 'ERR400');
t('note invalid utf8', target('POST', '/api/note', ['text' => "\xff\xfe"]) === 'ERR400');
t('unknown path', target('GET', '/api/shutdown') === 'ERR404');
t('path trailing slash', target('GET', '/api/state/') === 'ERR404');
t('no path', st_validate('GET', null, [])['code'] === 400);
t('path array', st_validate('GET', ['/api/state'], [])['code'] === 400);
t('DELETE', target('DELETE', '/api/state') === 'ERR405');

t('culprits', target('GET', '/api/culprits', ['days' => '30', 'disk' => 'disk1', 'limit' => '100', 'expected' => '1', 'format' => 'text']) === '/api/culprits?format=text&days=30&disk=disk1&limit=100&expected=1');
t('advice', target('GET', '/api/advice', ['format' => 'text']) === '/api/advice?format=text');
t('culprits limit 101', target('GET', '/api/culprits', ['limit' => '101']) === 'ERR400');
t('culprits days 91', target('GET', '/api/culprits', ['days' => '91']) === 'ERR400');
t('culprits expected 2', target('GET', '/api/culprits', ['expected' => '2']) === 'ERR400');
t('culprits POST', target('POST', '/api/culprits') === 'ERR405');
t('timeline', target('GET', '/api/timeline', ['hours' => '720', 'disk' => 'disk2']) === '/api/timeline?hours=720&disk=disk2');
t('holders', target('GET', '/api/holders', ['hours' => '24', 'disk' => 'disk2']) === '/api/holders?hours=24&disk=disk2');
t('holders needs a disk', target('GET', '/api/holders', ['hours' => '24']) === 'ERR400');
t('timeline hours 721', target('GET', '/api/timeline', ['hours' => '721']) === 'ERR400');
t('timeline hours 0', target('GET', '/api/timeline', ['hours' => '0']) === 'ERR400');
t('format text', target('GET', '/api/state', ['format' => 'text']) === '/api/state?format=text');
t('format xml', target('GET', '/api/state', ['format' => 'xml']) === 'ERR400');
t('verbose 1', target('GET', '/api/wakes', ['verbose' => '1']) === '/api/wakes?verbose=1');
t('verbose yes', target('GET', '/api/wakes', ['verbose' => 'yes']) === 'ERR400');
t('format on pause rejected', target('POST', '/api/pause', ['minutes' => '5', 'format' => 'text']) === 'ERR400');
t('wake id with format+verbose', target('GET', '/api/wakes/7', ['format' => 'text', 'verbose' => '1']) === '/api/wakes/7?format=text&verbose=1');
t('wake id with junk', target('GET', '/api/wakes/7', ['limit' => '1']) === 'ERR400');
t('since 24h', target('GET', '/api/wakes', ['since' => '24h']) === '/api/wakes?since=24h');
t('since 7d', target('GET', '/api/wakes', ['since' => '7d']) === '/api/wakes?since=7d');
t('since 90m', target('GET', '/api/wakes', ['since' => '90m']) === '/api/wakes?since=90m');
t('since 5x', target('GET', '/api/wakes', ['since' => '5x']) === 'ERR400');
t('since h', target('GET', '/api/wakes', ['since' => 'h']) === 'ERR400');
t('since 24h with junk', target('GET', '/api/wakes', ['since' => '24h;rm']) === 'ERR400');

if ($fail) { echo "$fail FAILED\n"; exit(1); }
echo "validation: all passed\n";
