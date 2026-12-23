#!/usr/bin/env bash
# Server tests open their database with testdb.Open (internal/testdb), which copies one migrated template. A test that opens a store and
# migrates it itself pays about 2.7 seconds per test under the race detector, which is how internal/api reached 290 seconds.
# Fails when a test file outside the places that test migrations or restores calls both store.Open and migrate.Up.
set -euo pipefail
root="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$root/server"
# Allowed: the migration and store tests themselves, the template builder, and tests that restore a database into a path on purpose.
allowed='^(internal/migrate/|internal/store/|internal/testdb/|internal/backup/|internal/crypto/keyring_test.go)'
status=0
while IFS= read -r f; do
  if [[ "$f" =~ $allowed ]]; then continue; fi
  if grep -q 'store\.Open(' "$f"; then
    echo "server/$f opens a store and migrates it itself: use testdb.Open(path) from internal/testdb instead (see docs/agents/Workflow.md)" >&2
    status=1
  fi
done < <(grep -rl --include='*_test.go' 'migrate\.Up(' . | sed 's|^\./||' | sort)
exit $status
