#!/bin/bash
# Run by the "Record download counts" workflow in a clone of this branch. Adds changed counts to downloads.csv, writes
# README.md and commits both. Test versions (pre-releases) are left out. Nothing is committed when no count has changed.
set -euo pipefail
api="repos/$GITHUB_REPOSITORY/releases?per_page=100"
gh api --paginate "$api" \
  --jq '.[] | select(.prerelease | not) | .tag_name as $t | .assets[] | [$t, (.name | split(".") | last), .download_count] | join(",")' > ../now.csv
gh api --paginate "$api" --jq '.[] | select(.prerelease | not) | [.tag_name, .published_at] | join(",")' > ../releases.csv
awk -F, -v now="$(date -u +%Y-%m-%dT%H:%MZ)" '
  NR == FNR { last[$2 "," $3] = $4; next }
  last[$1 "," $2] != $3 { print now "," $0 }' downloads.csv ../now.csv > ../new.csv
cat ../new.csv
cat ../new.csv >> downloads.csv
python3 report.py downloads.csv ../releases.csv > README.md
git add -A
if git diff --cached --quiet; then exit 0; fi
git -c user.name='github-actions[bot]' -c user.email='41898282+github-actions[bot]@users.noreply.github.com' \
  commit -qm "Download counts"
git push -q origin HEAD:stats
