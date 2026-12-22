#!/usr/bin/env bash
# Prints every review record: the older ones in the spec's §3 list, then the one-line files in docs/reviews/.
# Fails when a file's name and its change ID differ or it holds more than one line.
set -euo pipefail
root="$(cd "$(dirname "$0")/../.." && pwd)"
status=0
for f in "$root"/docs/reviews/*.md; do
  [ "$(basename "$f")" = README.md ] && continue
  id="$(basename "$f" .md)"
  if [ "$(grep -c . "$f")" -ne 1 ] || ! head -1 "$f" | grep -q "^- \`$id\` · "; then
    echo "docs/reviews/$id.md must be one line starting with: - \`$id\` · " >&2
    status=1
  fi
done
[ "$status" -eq 0 ] || exit 1
grep '^- `[A-Za-z0-9]*-[A-Za-z0-9-]*` · ' "$root/docs/FamLogic-Rebuild.md" || true
cat "$root"/docs/reviews/[!R]*.md 2>/dev/null || true
