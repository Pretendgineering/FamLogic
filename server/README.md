# server

The FamLogic server: one Go module, `github.com/pretendgineering/famlogic/server`, standard-library HTTP, no web framework. Layout follows [spec §12.2](../docs/FamLogic-Rebuild.md#repo-layout).

The server reads its configuration, prepares the data directory, opens the database, applies migrations and serves `/healthz`, `/readyz` and `/v1/ping` until stopped. `--check` stops after startup; `--version` prints the version. The packages under `internal/` arrive with the slices that own them. Each folder under `internal/` has a short README saying what it will hold.

```sh
cd server
go vet ./...
go test ./...
FAMLOGIC_DATA_DIR=/tmp/famlogic-data go run ./cmd/famlogic
```

Settings come from environment variables only: `FAMLOGIC_DATA_DIR` (required), `FAMLOGIC_PORT` (default 8090; 8080 is refused), `FAMLOGIC_PUBLIC_URL` (optional).
