#!/bin/bash
# rc.spinuptracer apply: restarts only for a setting the daemon uses. Linux; a copy of sleep stands for the daemon.
# bash plugin/test_rc.sh
cd "$(dirname "$0")" || exit 1
W=$(mktemp -d)
P=usr/local/emhttp/plugins/spinuptracer
sed -e "s|^BIN=.*|BIN=$W/spinuptracerd|; s|^PIDFILE=.*|PIDFILE=$W/pid|; s|^SOCK=.*|SOCK=$W/sock|; s|^LOG=.*|LOG=$W/log|; s|^CFG=.*|CFG=$W/cfg|" \
	-e "s|^DEFAULTS=.*|DEFAULTS=$PWD/$P/default.cfg|; s|/var/run/\$PLUGIN.lock|$W/lock|; s|/var/local/emhttp/var.ini|$W/var.ini|" \
	-e 's|setsid "$BIN"|setsid "$BIN" 60|; s|-xf "$BIN"|-xf "$BIN 60"|; s|logger |: |' "$P/scripts/rc.spinuptracer" >"$W/rc"
cp "$(command -v sleep)" "$W/spinuptracerd"
trap 'bash "$W/rc" stop >/dev/null; rm -rf "$W"' EXIT
echo 'mdState="STARTED"' >"$W/var.ini"
fail=0
apply() { # apply name same|new|none settings...
	local name=$1 want=$2 was now got; shift 2
	printf '%s\n' "$@" >"$W/cfg"
	was=$(cat "$W/pid" 2>/dev/null); bash "$W/rc" apply >"$W/out" 2>&1; now=$(cat "$W/pid" 2>/dev/null)
	if [ -z "$now" ]; then got=none; elif [ "$now" = "$was" ]; then got=same; else got=new; fi
	if [ $got = "$want" ]; then echo "ok   $name"; else echo "FAIL $name: $got: $(cat "$W/out")"; fail=1; fi
}
apply "not running: starts" new 'SERVICE="enable"'
apply "a dashboard setting" same 'SERVICE="enable"' 'DASHBOARD_HOURS="168"'
apply "another directory" new 'SERVICE="enable"' 'DATA_DIR="/mnt/ssd/a b"'
apply "the same directory" same 'SERVICE="enable"' 'DATA_DIR="/mnt/ssd/a b"' 'DASHBOARD="disable"'
apply "default directory" new 'SERVICE="enable"' 'DATA_DIR=""'
apply "a key for an API that is off" same 'SERVICE="enable"' 'DATA_DIR=""' 'API="disable"' 'API_KEY="0123456789abcdef"'
apply "the API on" new 'SERVICE="enable"' 'API="enable"' 'API_KEY="0123456789abcdef"'
apply "the API as it was" same 'SERVICE="enable"' 'API="enable"' 'API_KEY="0123456789abcdef"' 'DASHBOARD="disable"'
apply "another key" new 'SERVICE="enable"' 'API="enable"' 'API_KEY="0123456789abcdeF"'
apply "another port" new 'SERVICE="enable"' 'API="enable"' 'API_KEY="0123456789abcdeF"' 'API_PORT="9000"'
apply "reading the apps on" new 'SERVICE="enable"' 'READ_APPS="enable"'
apply "reading the apps as it was" same 'SERVICE="enable"' 'READ_APPS="enable"' 'DASHBOARD="disable"'
apply "reading the apps off" new 'SERVICE="enable"'
apply "switched off" none 'SERVICE="disable"'
apply "stays off" none 'SERVICE="disable"' 'DASHBOARD="enable"'

# Without its pid file a running daemon is still found: not cleaned up behind its back, not started twice.
printf 'SERVICE="enable"\n' >"$W/cfg"; bash "$W/rc" start >/dev/null; pid=$(cat "$W/pid"); rm "$W/pid"
out=$(bash "$W/rc" start); st=$(bash "$W/rc" status); bash "$W/rc" stop >/dev/null
if [[ $out == *already* && $st == *"pid $pid)" ]] && ! kill -0 "$pid" 2>/dev/null; then echo "ok   no pid file"; else echo "FAIL no pid file: $out, $st"; fail=1; fi

# One with the same path in a container is not ours. Needs root.
printf 'SERVICE="enable"\n' >"$W/cfg"
if [ "$(id -u)" = 0 ]; then
	unshare -m "$W/spinuptracerd" 60 & other=$!; sleep 0.3
	st=$(bash "$W/rc" status)
	if [[ $st == *"not running" ]] && kill -0 $other; then echo "ok   one in a container"; else echo "FAIL one in a container: $st"; fail=1; fi
	kill $other
fi

# A daemon that crashed left the kernel's tracing on: stop has it cleaned up.
printf '#!/bin/bash\necho "$1" >"%s/called"\n' "$W" >"$W/stub"; rm -f "$W/spinuptracerd"; mv "$W/stub" "$W/spinuptracerd"; chmod 755 "$W/spinuptracerd"
bash "$W/rc" stop >/dev/null
if [ "$(cat "$W/called" 2>/dev/null)" = cleanup ]; then echo "ok   tracing is cleaned up"; else echo "FAIL no cleanup"; fail=1; fi
exit $fail
