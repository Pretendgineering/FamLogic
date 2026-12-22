# contracts

The single source for API shapes, record schemas, the capability list, settings and tiles ([spec §12.2](../docs/FamLogic-Rebuild.md#repo-layout)). Go types and the TypeScript client are generated from it; Kotlin joins with S00 task 4. **Never edit generated code by hand**: change the contract and regenerate.

| File | Holds |
|---|---|
| `openapi.yaml` | The HTTP API. Only `GET /v1/ping` so far, to prove the pipeline. |
| `capabilities/` | The capability catalog from §12.4: `actions.yaml`, `presets.yaml`, and one file per area under `areas/` that also holds what each preset gets there. A new area is a new file. |
| `settings.yaml`, `tiles.yaml` | Typed catalogs, empty for now. |
| `schemas/` | JSON Schema that the catalogs are checked against. |
| `records/`, `events/` | One example schema each. |
| `fixtures/` | Synthetic Cedar and Lake data (S00 task 3). |

Generated output: `server/internal/api/api.gen.go` and `web/src/api/schema.gen.ts`.

```sh
tools/contracts/generate.sh   # lint, then regenerate everything
tools/contracts/check.sh      # lint, regenerate, fail if committed output differs
```
