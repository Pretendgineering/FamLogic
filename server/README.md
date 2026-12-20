# server

The FamLogic server: one Go module, `github.com/pretendgineering/famlogic/server`, standard-library HTTP, no web framework. Layout follows [spec §12.2](../docs/FamLogic-Rebuild.md#repo-layout).

Right now `cmd/famlogic` reads its configuration, prepares the data directory and exits; the HTTP server arrives with S01 task 4. The HTTP server, storage and the packages under `internal/` arrive with the slices that own them (S01 onward). Each folder under `internal/` has a short README saying what it will hold.

```sh
cd server
go vet ./...
go test ./...
FAMLOGIC_DATA_DIR=/tmp/famlogic-data go run ./cmd/famlogic
```

Settings come from environment variables only: `FAMLOGIC_DATA_DIR` (required), `FAMLOGIC_PORT` (default 8090; 8080 is refused), `FAMLOGIC_PUBLIC_URL` (optional).
