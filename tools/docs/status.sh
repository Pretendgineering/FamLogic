#!/usr/bin/env bash
# Prints the build status table from docs/status/ (one file per slice, each one table row).
set -euo pipefail
dir="$(cd "$(dirname "$0")/../.." && pwd)/docs/status"
printf '| Slice | State | Pull requests |\n|---|---|---|\n'
cat "$dir"/*.md
