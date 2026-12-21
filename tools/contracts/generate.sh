#!/usr/bin/env bash
# Lints the contracts, then regenerates Go types and the TypeScript client.
set -euo pipefail
root="$(cd "$(dirname "$0")/../.." && pwd)"

(cd "$root/tools/contracts" && pnpm install --frozen-lockfile >/dev/null && pnpm run lint)

(cd "$root/server" && go tool oapi-codegen \
  -generate types -package api \
  -o internal/api/api.gen.go ../contracts/openapi.yaml)

(cd "$root/web" && pnpm install --frozen-lockfile >/dev/null && pnpm exec openapi-typescript ../contracts/openapi.yaml -o src/api/schema.gen.ts)

# The server embeds the capability catalog as JSON (generated, never edited).
(cd "$root/tools/contracts" && node catalog.mjs ../../contracts/capabilities.yaml ../../server/internal/policy/catalog.gen.json)
(cd "$root/tools/contracts" && node catalog.mjs ../../contracts/settings.yaml ../../server/internal/settings/catalog.gen.json)
