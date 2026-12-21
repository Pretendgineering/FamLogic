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

# Design tokens become CSS variables for the web and constants for Android.
(cd "$root/tools/contracts" && node tokens.mjs ../../contracts/design/tokens.yaml ../../web/src/styles/tokens.gen.css ../../android/core/src/main/kotlin/org/famlogic/core/design/Tokens.kt ../../web/src/ui/themes.gen.ts && pnpm test >/dev/null)

# The tile catalog is embedded by the server and imported by the web and Android clients.
(cd "$root/tools/contracts" && node catalog.mjs ../../contracts/tiles.yaml ../../server/internal/tiles/catalog.gen.json && node catalog.mjs ../../contracts/tiles.yaml ../../web/src/home/catalog.gen.json && node tiles-kt.mjs ../../contracts/tiles.yaml ../../android/core/src/main/kotlin/org/famlogic/core/home/TileCatalog.kt)

# Home starter templates are embedded by the server, which filters them to the tiles that exist.
(cd "$root/tools/contracts" && node catalog.mjs ../../contracts/home-templates.yaml ../../server/internal/homelayout/templates.gen.json)
