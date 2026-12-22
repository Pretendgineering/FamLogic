#!/usr/bin/env bash
# Prints the decisions in docs/Decisions.md followed by the one-row files in docs/decisions/ in date order.
set -euo pipefail
root="$(cd "$(dirname "$0")/../.." && pwd)"
grep '^| 20' "$root/docs/Decisions.md" || true
cat "$root"/docs/decisions/*.md 2>/dev/null | grep '^| 20' | sort || true
