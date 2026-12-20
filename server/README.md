# server

The FamLogic server: one Go module, `github.com/pretendgineering/famlogic/server`, standard-library HTTP, no web framework. Layout follows [spec §12.2](../docs/FamLogic-Rebuild.md#repo-layout).

Right now it holds only a stub `cmd/famlogic` that prints its version. The HTTP server, storage and the packages under `internal/` arrive with the slices that own them (S01 onward). Each folder under `internal/` has a short README saying what it will hold.

```sh
cd server
go vet ./...
go test ./...
go run ./cmd/famlogic
```
