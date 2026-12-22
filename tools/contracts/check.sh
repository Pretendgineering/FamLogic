#!/usr/bin/env bash
# Regenerates everything and fails if the committed generated output differs.
set -euo pipefail
root="$(cd "$(dirname "$0")/../.." && pwd)"
generated=(server/internal/api/api.gen.go web/src/api/schema.gen.ts server/internal/policy/catalog.gen.json server/internal/settings/catalog.gen.json web/src/styles/tokens.gen.css server/internal/tiles/catalog.gen.json server/internal/homelayout/templates.gen.json web/src/home/catalog.gen.json web/src/ui/themes.gen.ts android/core/src/main/kotlin/org/famlogic/core/design/Tokens.kt android/core/src/main/kotlin/org/famlogic/core/home/TileCatalog.kt)

"$root/tools/contracts/generate.sh"
cd "$root"
if ! git diff --exit-code -- "${generated[@]}"; then
  echo "Generated code differs from the committed copy. Never hand-edit it: run tools/contracts/generate.sh and commit the result." >&2
  exit 1
fi
if [ -n "$(git ls-files --others --exclude-standard -- "${generated[@]}")" ]; then
  echo "Generated files are not committed." >&2
  exit 1
fi
echo "generated code is up to date"

# A field added to an existing schema must be optional, or generated Android models
# break the test helpers of every open change (see new-required.mjs). Compared with
# main when main is known here; CI fetches it.
if base="$(git rev-parse --verify --quiet refs/remotes/origin/main)"; then
  git show "$base:contracts/openapi.yaml" > "${TMPDIR:-/tmp}/openapi.base.yaml"
  node tools/contracts/new-required.mjs "${TMPDIR:-/tmp}/openapi.base.yaml" contracts/openapi.yaml
fi
