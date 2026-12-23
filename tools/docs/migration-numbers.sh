#!/usr/bin/env bash
# Fails when two migrations share a number, counting what is on main now as well as this branch.
# Two pull requests that each add the next number merge without a git conflict and break the server
# (it refuses to start), so this checks against the current main, not only the branch.
set -euo pipefail
root="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$root"
dir=server/internal/migrate/sql
if [ "$(git rev-parse --is-shallow-repository)" = true ]; then
  git fetch -q --unshallow origin 2>/dev/null || git fetch -q --deepen=200 origin 2>/dev/null || true # the common ancestor needs history
fi
git fetch -q origin main 2>/dev/null || true
# A file this branch removed or renamed (it was in the common ancestor and is gone here) no longer
# counts from main, so a pull request that renumbers a migration can pass.
base="$(git merge-base HEAD origin/main 2>/dev/null || true)"
removed=""
if [ -n "$base" ]; then
  removed="$(comm -23 <(git ls-tree --name-only "$base" "$dir/" | sed 's#.*/##' | sort -u) <(ls "$dir" | sort -u))"
fi
main_files="$(git ls-tree --name-only origin/main "$dir/" 2>/dev/null | sed 's#.*/##' | sort -u)"
if [ -n "$removed" ]; then
  main_files="$(comm -23 <(printf '%s\n' "$main_files") <(printf '%s\n' "$removed"))"
fi
files="$({ ls "$dir"; printf '%s\n' "$main_files"; } | sort -u)"
dups="$(printf '%s\n' "$files" | awk -F_ '{print $1}' | sort | uniq -d)"
if [ -n "$dups" ]; then
  for n in $dups; do
    echo "migration number $n is used by more than one file:"
    printf '%s\n' "$files" | grep "^${n}_" | sed 's/^/  /'
  done
  echo "Renumber yours above the highest number on main, then merge main again."
  exit 1
fi
echo "migration numbers are unique"
