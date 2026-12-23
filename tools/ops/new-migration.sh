#!/usr/bin/env bash
# Makes the file for a new database migration, named for the UTC second it was made:
#   tools/ops/new-migration.sh day_profiles   ->  server/internal/migrate/sql/20261223060000_day_profiles.sql
# The older numbered migrations (0001 to 0083) stay as they are. A stamp cannot clash with another
# person's, so nobody has to check what number is free.
set -euo pipefail
name="${1:?usage: tools/ops/new-migration.sh <short_name_in_lower_case>}"
case "$name" in *[!a-z0-9_]*|"") echo "use lower case letters, digits and underscores"; exit 1 ;; esac
root="$(cd "$(dirname "$0")/../.." && pwd)"
file="$root/server/internal/migrate/sql/$(date -u +%Y%m%d%H%M%S)_${name}.sql"
[ ! -e "$file" ] || { echo "$file exists"; exit 1; }
printf -- '-- %s\n' "Say what this adds and why it is safe for a database that already holds data." >"$file"
echo "$file"
