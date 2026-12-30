#!/bin/bash
# spinuptracer wait against a made-up daemon: a curl that prints a file, or fails when there is none.
# bash plugin/test_wait.sh
cd "$(dirname "$0")" || exit 1
CLI=$PWD/usr/local/emhttp/plugins/spinuptracer/scripts/spinuptracer
W=$(mktemp -d); trap 'rm -rf "$W"' EXIT
mkdir "$W/bin" "$W/tmp"
printf '#!/bin/bash\necho x >>"%s/polls"\n[ -f "%s/state" ] || exit 7\ncat "%s/state"\n' "$W" "$W" "$W" >"$W/bin/curl"
chmod +x "$W/bin/curl"
export PATH="$W/bin:$PATH" TMPDIR=$W/tmp ST_WAIT_EVERY=0.2
fail=0
state() { # state disk1=awake disk2=asleep ...
	for x in "$@"; do echo "${x%=*}  ${x#*=}  since 2026-01-01 00:00:00"; done >"$W/new"
	echo "tracing  ok  lag 0.0s" >>"$W/new"; mv "$W/new" "$W/state"
}
t() { # t name expected-status max-seconds args...
	local name=$1 want=$2 max=$3 t0=$SECONDS; shift 3
	timeout 15 "$CLI" wait "$@" >"$W/out" 2>&1; local rc=$?
	if [ $rc = "$want" ] && [ $((SECONDS - t0)) -le "$max" ]; then echo "ok   $name"; else echo "FAIL $name: status $rc after $((SECONDS - t0))s: $(cat "$W/out")"; fail=1; fi
}
still() { # still name args...: it must not return while nothing changes
	local name=$1; shift
	timeout 2 "$CLI" wait "$@" >"$W/out" 2>&1
	if [ $? = 124 ]; then echo "ok   $name"; else echo "FAIL $name: returned: $(cat "$W/out")"; fail=1; fi
}
state disk1=awake disk2=asleep disk10=awake parity=asleep
t "awake disk: at once" 0 1 disk1
still "sleeping disk" disk2
still "several: all of them" disk1 disk2
t "--any" 0 1 disk1 disk2 --any
still "--any, none awake" --any disk2 parity
t "unknown disk" 0 1 disk3
grep -q "no such disk" "$W/out" || { echo "FAIL no warning"; fail=1; }
t "a name that is part of another is not that disk" 0 1 disk
grep -q "no such disk" "$W/out" || { echo "FAIL no warning"; fail=1; }
t "a pattern is no name" 0 1 'disk.*'
grep -q "no such disk" "$W/out" || { echo "FAIL no warning"; fail=1; }
t "no disk" 64 1
t "bad --max" 64 1 disk2 --max 5
t "--max without a value" 64 1 disk2 --max
t "unknown option" 64 1 disk2 --all
t "leading zeros" 0 1 disk1 --max 08h
t "--max over: goes on" 0 2 disk2 --max 0m
grep -q "waited 0m, going on" "$W/out" || { echo "FAIL says why it goes on"; fail=1; }
(sleep 1.5; state disk1=awake disk2=awake) &
t "wakes later" 0 4 disk1 disk2
wait
state disk1=asleep disk2=awake
(sleep 1; state disk1=awake disk2=asleep; sleep 1; state disk1=awake disk2=awake) &
t "awake in turn is not enough" 0 4 disk1 disk2
[ "$(awk 'END{print NR}' "$W/polls")" -gt 5 ] || { echo "FAIL polls"; fail=1; }
wait
state disk1=asleep
(sleep 0.7; rm "$W/state"; sleep 1.5; state disk1=awake) &
t0=$SECONDS; t "daemon away for a while: keeps waiting" 0 5 disk1
[ $((SECONDS - t0)) -ge 2 ] || { echo "FAIL returned while the daemon was away"; fail=1; }
wait
state disk2=asleep
mkdir "$W/mnt" "$W/mnt/tank"
(cd "$W/mnt/tank" && ST_MNT=$W/mnt timeout 5 bash -c '"$0" wait disk2; echo on' "$CLI") >"$W/out" 2>&1
grep -q "not waiting" "$W/out" && grep -q "^on$" "$W/out" && echo "ok   a script below /mnt does not wait" || { echo "FAIL below /mnt: $(cat "$W/out")"; fail=1; }
ST_MNT=$W/mnt timeout 5 "$CLI" wait disk2 >>"$W/mnt/tank/log" 2>"$W/out" && grep -q "not waiting" "$W/out" && echo "ok   its output below /mnt: does not wait" || { echo "FAIL output below /mnt: $(cat "$W/out")"; fail=1; }
rm -f "$W/state"
t "no daemon: at once" 0 1 disk1
[ -z "$(ls "$W/tmp")" ] || { echo "FAIL temporary files left: $(ls "$W/tmp" | head -3)"; fail=1; }
exit $fail
