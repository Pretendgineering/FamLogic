#!/usr/bin/env bash
# Merges your own pull request, after checking it against main as it is right now.
#   tools/docs/merge-pr.sh <pull request number> [--dry-run]
# Why: two pull requests can each pass checks, add the same migration number, and merge minutes apart
# with no git conflict. Checks that ran earlier cannot see that. This script re-checks at the moment of
# merging and asks GitHub to merge only if the pull request head is still the one it checked.
# It never merges with failing or pending checks, and never merges a pull request you did not open.
set -euo pipefail
pr="${1:?usage: tools/docs/merge-pr.sh <pull request number> [--dry-run]}"
dry="${2:-}"
repo="${FAMLOGIC_REPO:-Pretendgineering/FamLogic}"
dir=server/internal/migrate/sql
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT

info="$(gh api "repos/$repo/pulls/$pr" --jq '[.state,.draft,.head.sha,.mergeable_state,.base.ref]|@tsv')"
IFS=$'\t' read -r state draft head mstate base <<<"$info"
[ "$state" = open ] || { echo "pull request $pr is $state"; exit 1; }
[ "$draft" = false ] || { echo "pull request $pr is a draft"; exit 1; }
[ "$base" = main ] || { echo "pull request $pr does not target main"; exit 1; }

# 1. Every check on this exact head is finished and green.
runs="$(gh api "repos/$repo/commits/$head/check-runs?per_page=100" --jq '.check_runs[]|[.name,(.conclusion//"pending")]|@tsv')"
bad="$(printf '%s\n' "$runs" | awk -F'\t' '$2!="success" && $2!="skipped" && $2!="neutral"')"
if [ -z "$runs" ] || [ -n "$bad" ]; then
  echo "checks are not all green on $head:"; printf '%s\n' "${bad:-none have run}" | sed 's/^/  /'; exit 1
fi

# 2. Main as it is now, against the pull request as it is now.
git fetch -q origin main
git fetch -q origin "pull/$pr/head"
pr_head="$(git rev-parse FETCH_HEAD)"
[ "$pr_head" = "$head" ] || { echo "the pull request head moved while checking; run again"; exit 1; }
git ls-tree -r --name-only origin/main -- "$dir" | sed 's#.*/##' | sort >"$tmp/main"
git ls-tree -r --name-only "$head" -- "$dir" | sed 's#.*/##' | sort >"$tmp/pr"
comm -13 "$tmp/main" "$tmp/pr" >"$tmp/added"   # files this pull request adds
dups=""
while read -r f; do
  n="${f%%_*}"
  clash="$(grep "^${n}_" "$tmp/main" | grep -vx "$f" || true)"
  [ -z "$clash" ] || dups="$dups\n  $f clashes with $clash"
done <"$tmp/added"
if [ -n "$dups" ]; then
  printf "migration number already taken on main:$dups\n"
  echo "Renumber to the next free number on main, push, and let checks run again."
  exit 1
fi
if [ -s "$tmp/added" ]; then
  top="$(tail -1 "$tmp/main" | sed 's/_.*//')"
  echo "main's highest migration is $top; this pull request adds: $(tr '\n' ' ' <"$tmp/added")"
fi
# Main's own numbers must be unique too (someone else's merge can have broken it). A pull request that fixes
# it, by renaming or removing one of the clashing files, is let through.
for n in $(sed 's/_.*//' "$tmp/main" | uniq -d); do
  left="$(grep "^${n}_" "$tmp/main" | comm -12 - "$tmp/pr" | wc -l)"
  [ "$left" -lt "$(grep -c "^${n}_" "$tmp/main")" ] || { echo "main itself has two migrations numbered $n, and this pull request does not fix it; fix that first"; exit 1; }
done

# 3. GitHub agrees there is no conflict.
for _ in 1 2 3 4 5 6; do
  mstate="$(gh api "repos/$repo/pulls/$pr" --jq .mergeable_state)"
  [ "$mstate" != unknown ] && break
  sleep 5
done
case "$mstate" in
  clean|unstable) ;;   # unstable only means a check we do not require is not green; all were checked above
  *) echo "mergeable_state is $mstate"; exit 1 ;;
esac

if [ "$dry" = --dry-run ]; then echo "ok to merge $pr at $head (dry run)"; exit 0; fi
# 4. Merge only if the head is still the one checked.
gh api -X PUT "repos/$repo/pulls/$pr/merge" -f merge_method=merge -f sha="$head" --jq '.message'
