#!/bin/bash
# The scripts in the .plg: an update that fails, a daemon that does not stop. Linux; everything in a temporary folder.
# bash plugin/test_plg.sh
cd "$(dirname "$0")" || exit 1
W=$(mktemp -d); trap 'rm -rf "$W"' EXIT
D=$W/usr/local/emhttp/plugins/spinuptracer K=$W/boot/config/plugins/spinuptracer
# Read as Unraid reads it, so that it has to be valid XML. The parts: 1 before, 2 install, 3 remove.
sed 's/@VERSION@/2/g' spinuptracer.plg.in >"$W/plg"
php -r '$x = simplexml_load_file($argv[1], null, LIBXML_NOENT) or exit(1); $n = 0;
	foreach ($x->FILE as $f) if (isset($f->INLINE)) file_put_contents("$argv[2]/part".++$n, str_replace(["/usr/local/", "/boot/config"], ["$argv[2]/usr/local/", "$argv[2]/boot/config"], (string)$f->INLINE));' "$W/plg" "$W" ||
	{ echo "FAIL not valid XML"; exit 1; }
mkdir -p "$W/bin"
printf '#!/bin/bash\n[ ! -e "%s/broken" ]\n' "$W" >"$W/bin/upgradepkg"
printf '#!/bin/bash\necho removepkg >>"%s/log"\n' "$W" >"$W/bin/removepkg"
chmod 755 "$W/bin"/*; PATH=$W/bin:$PATH
fail=0
check() { if eval "$2"; then echo "ok   $1"; else echo "FAIL $1: $(tr '\n' ' ' <"$W/log")"; fail=1; fi; }
new() {
	rm -rf "$W/usr" "$W/boot" "$W/broken" "$W/hangs"; mkdir -p "$D/scripts" "$D/event" "$W/usr/local/sbin" "$K"; : >"$W/log"
	touch "$D/spinuptracerd" "$D/scripts/spinuptracer" "$D/event/x" "$K/spinuptracer-1-x86_64-1.txz" "$K/spinuptracer-2-x86_64-1.txz"
	printf '#!/bin/bash\necho $1 >>"%s/log"; [ $1 != stop ] || [ ! -e "%s/hangs" ]\n' "$W" "$W" >"$D/scripts/rc.spinuptracer"; chmod 755 "$D/scripts/rc.spinuptracer"
}
part() { bash "$W/part$1" >/dev/null 2>&1; }
new; part 1 && part 2; r=$?
check "an update" '[ $r = 0 ] && [ "$(echo $(<"$W/log"))" = "stop restart" ] && [ ! -e "$K/spinuptracer-1-x86_64-1.txz" ] && [ -e "$K/spinuptracer-2-x86_64-1.txz" ]'
new; touch "$W/broken"; part 1 && part 2; r=$?
check "a package that cannot be installed" '[ $r = 1 ] && [ "$(echo $(<"$W/log"))" = "stop start" ] && [ -e "$K/spinuptracer-1-x86_64-1.txz" ]'
new; touch "$W/hangs"; part 1; r=$?
check "an update while the daemon does not stop" '[ $r = 1 ]'
part 3; r=$?
check "removing it while it does not stop" '[ $r = 1 ] && [ -e "$D/spinuptracerd" ] && ! grep -q removepkg "$W/log"'
new; part 3; r=$?
check "removing it" '[ $r = 0 ] && [ ! -e "$D" ] && ! ls "$K"/*.txz >/dev/null 2>&1 && grep -q removepkg "$W/log"'
exit $fail
