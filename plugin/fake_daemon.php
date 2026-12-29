<?php
// Fake spinuptracerd for test_e2e.php: answers HTTP/1.0 on a unix socket, logs request lines.
$sock = $argv[1]; $log = $argv[2];
$srv = stream_socket_server("unix://$sock", $en, $es);
while ($c = @stream_socket_accept($srv, 60)) {
	$req = ''; while (!str_contains($req, "\r\n\r\n")) $req .= fread($c, 1024);
	$line = strtok($req, "\r\n");
	file_put_contents($log, "$line\n", FILE_APPEND);
	if (str_contains($line, 'format=text')) fwrite($c, "HTTP/1.0 200 OK\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n#1  plain text\n");
	elseif (str_contains($line, '/api/wakes/999')) fwrite($c, "HTTP/1.0 404 Not Found\r\nContent-Type: application/json\r\n\r\n{\"error\":\"no such wake\"}");
	elseif (str_contains($line, '/api/notes')) fwrite($c, "HTTP/1.0 200 OK\r\nContent-Type: application/json\r\nContent-Length: 500\r\n\r\n{\"notes\":[");
	else fwrite($c, "HTTP/1.0 200 OK\r\nContent-Type: application/json\r\n\r\n{\"ok\":true,\"echo\":\"$line\"}");
	fclose($c);
}
