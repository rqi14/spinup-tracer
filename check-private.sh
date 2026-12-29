#!/bin/bash
# Stop before something private is published. The words to look for (one regular expression per line, # for comments)
# are in .git/private-words, which git never commits: the list would give them away itself.
#   check-private.sh PATH...   files or folders, and what is committed
#   check-private.sh --push    as .git/hooks/pre-push: every commit that is about to be pushed, with its message
set -euo pipefail
LIST=${PRIVATE_WORDS:-$(git rev-parse --git-common-dir)/private-words}
[ -f "$LIST" ] || { echo "no list of private words ($LIST): not checked" >&2; exit 0; }
WORDS=$(tr -d '\r' < "$LIST" | grep -vE '^[[:space:]]*(#|$)') || { echo "ERROR: $LIST is empty" >&2; exit 1; }

found=0
text=$(mktemp); trap 'rm -f "$text"' EXIT # a file, so that a git command that fails stops the check
look() { # name; text on stdin. grep: 0 = found, 1 = nothing, more = it did not work
	local out rc=0
	out=$(LC_ALL=C grep -aoiE ".{0,40}($(paste -sd'|' <<< "$WORDS")).{0,40}" | tr -d "\0") || rc=$?
	[ $rc -le 1 ] || { echo "ERROR: the search failed" >&2; exit 1; }
	[ -z "$out" ] || { found=1; echo "PRIVATE in $1:"; head -n 5 <<< "$out" | tr -cd '[:print:]\n' | sed 's/^/  /'; } >&2
}

if [ "${1:-}" = --push ]; then
	while read -r _ new _ old; do
		[[ $new =~ ^0+$ ]] && continue # deletes a branch
		range=("$new" --not --remotes); [[ $old =~ ^0+$ ]] || range+=("$old")
		git log -p --format='%h %an %ae%n%B' "${range[@]}" > "$text"
		look "commits to push" < "$text"
	done
else
	{ git archive HEAD | tar -xO; git ls-tree -r --name-only HEAD; } > "$text"
	look "the last commit" < "$text"
	while read -r -d '' f; do look "$f" < "$f"; done < <(find "$@" -type f -print0)
fi
[ $found = 0 ] || { echo "ERROR: stopped, nothing was published" >&2; exit 1; }
