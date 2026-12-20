#!/usr/bin/env bash
# Regenerates the fixtures, fails if the committed copy differs, then runs the guard.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "$here/../.." && pwd)"
cd "$here"
go vet ./... && go test ./...
go run ./cmd/fixtures -seed 1 -out "$root/contracts/fixtures/groups.json"
(cd "$root" && git diff --exit-code -- contracts/fixtures/groups.json) || {
  echo "contracts/fixtures/groups.json differs from the generator output; regenerate and commit it." >&2; exit 1; }
go run ./cmd/guard -root "$root" -vocab vocabulary.json
