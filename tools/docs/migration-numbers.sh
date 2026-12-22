#!/usr/bin/env bash
# Fails when two migrations share a number, counting what is on main now as well as this branch.
# Two pull requests that each add the next number merge without a git conflict and break the server
# (it refuses to start), so this checks against the current main, not only the branch.
set -euo pipefail
root="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$root"
dir=server/internal/migrate/sql
git fetch -q origin main 2>/dev/null || true
files="$({ ls "$dir"; git ls-tree --name-only origin/main "$dir/" 2>/dev/null | sed 's#.*/##'; } | sort -u)"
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
