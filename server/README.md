# server

The FamLogic server: one Go module, `github.com/pretendgineering/famlogic/server`, standard-library HTTP, no web framework. Layout follows [spec §12.2](../docs/FamLogic-Rebuild.md#repo-layout).

The server reads its configuration, prepares the data directory, opens the database, applies migrations and serves `/healthz`, `/readyz` and `/v1/ping` until stopped. `--check` stops after startup; `--version` prints the version. The packages under `internal/` arrive with the slices that own them. Each folder under `internal/` has a short README saying what it will hold.

```sh
cd server
go vet ./...
go test ./...
mkdir -p /tmp/famlogic-keys
FAMLOGIC_DATA_DIR=/tmp/famlogic-data FAMLOGIC_KEY_DIR=/tmp/famlogic-keys go run ./cmd/famlogic
```

Settings come from environment variables only: `FAMLOGIC_DATA_DIR` (required), `FAMLOGIC_KEY_DIR` (required: a separate folder or mount, outside the data folder, that holds the master key; the server refuses to start if it is missing or overlaps the data folder), `FAMLOGIC_SETUP_PASSWORD` (at least 12 characters; first-run setup asks for it once; unset turns setup off), `FAMLOGIC_PORT` (default 8090; 8080 is refused), `FAMLOGIC_PUBLIC_URL` (optional).
