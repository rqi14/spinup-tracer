#!/bin/bash
# Build dist/spinuptracer-<version>-x86_64-1.txz and dist/spinuptracer.plg.
#   VERSION=2026.12.19   default: today (YYYY.MM.DD)
#   PLUGIN_URL=...       base URL of both files (default: the txz from the GitHub release of this version, updates of the
#                        plg from the latest one)
#   UPDATE_URL=...       where the installed plugin looks for updates. Test versions: the branch "test", see docs/development.md
#   SKIP_GO=1            package without the daemon binary (packaging tests only)
# Works in Git Bash on Windows and on Linux; needs go (unless SKIP_GO), GNU tar, xz, md5sum.
set -euo pipefail
cd "$(dirname "$0")"

VERSION=${VERSION:-$(date +%Y.%m.%d)}
UPDATE_URL=${UPDATE_URL:-${PLUGIN_URL:-https://github.com/rqi14/spinup-tracer/releases/latest/download}}
PLUGIN_URL=${PLUGIN_URL:-https://github.com/rqi14/spinup-tracer/releases/download/$VERSION}
NAME=spinuptracer
PKG=$NAME-$VERSION-x86_64-1.txz
PLUGIN_DIR=usr/local/emhttp/plugins/$NAME
STAGE=dist/stage

rm -rf dist; mkdir -p "$STAGE"
# Only what is committed: no stray local file can end up in a package.
[ -z "$(git status --porcelain)" ] || { echo "ERROR: uncommitted changes" >&2; exit 1; }
git archive HEAD plugin/usr | tar -x -C "$STAGE" --strip-components=1

if [ "${SKIP_GO:-}" = 1 ]; then
	echo "SKIP_GO=1: packaging without the daemon binary" >&2
else
	if [ ! -d cmd/spinuptracerd ]; then
		echo "ERROR: cmd/spinuptracerd does not exist yet; cannot build the daemon (use SKIP_GO=1 to package without it)." >&2
		exit 1
	fi
	# The standard library is part of the binary: build with the newest Go, and stop if a known vulnerability is left.
	go get toolchain@latest
	GOBIN="$PWD/dist/tools" go install golang.org/x/vuln/cmd/govulncheck@latest
	GOOS=linux GOARCH=amd64 dist/tools/govulncheck ./...
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o "$STAGE/$PLUGIN_DIR/spinuptracerd" ./cmd/spinuptracerd
fi

bash check-private.sh "$STAGE"

# Archive: relative paths, root:root, only the plugin directory (no parent dir entries, so
# installpkg cannot change the modes of /usr or /usr/local). Modes are set here, not taken from
# the checkout: files 644, dirs 755, then daemon/rc/event scripts and the command-line wrapper 755 (appended in a 2nd pass).
EXEC=("$PLUGIN_DIR/spinuptracerd" "$PLUGIN_DIR/scripts/rc.$NAME" "$PLUGIN_DIR/scripts/$NAME" "$PLUGIN_DIR/event/disks_mounted" "$PLUGIN_DIR/event/unmounting_disks")
TAR=(tar --owner=0 --group=0 --numeric-owner --sort=name --mtime=@"$(date +%s)" -C "$STAGE")
EXCL=(); for f in "${EXEC[@]}"; do EXCL+=(--exclude="$f"); done
"${TAR[@]}" --mode='u=rwX,go=rX,go-w' "${EXCL[@]}" -cf dist/pkg.tar "$PLUGIN_DIR"
for f in "${EXEC[@]}"; do
	[ -f "$STAGE/$f" ] && "${TAR[@]}" --mode=755 -rf dist/pkg.tar "$f"
done
xz -9e -c dist/pkg.tar > "dist/$PKG"
rm -rf dist/pkg.tar "$STAGE"

MD5=$(md5sum "dist/$PKG" | cut -d' ' -f1)
sed -e "s|@VERSION@|$VERSION|g" -e "s|@MD5@|$MD5|g" -e "s|@PLUGIN_URL@|${PLUGIN_URL%/}|g" -e "s|@UPDATE_URL@|${UPDATE_URL%/}|g" plugin/spinuptracer.plg.in > dist/spinuptracer.plg
echo "built dist/$PKG (md5 $MD5) and dist/spinuptracer.plg"
