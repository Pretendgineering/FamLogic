# deploy

How to run the FamLogic 1.0 server in a container. It is kept apart from the prototype: image `ghcr.io/pretendgineering/famlogic-v1` (never `famlogic:latest`), its own volume `famlogic_v1_data`, and a host port other than 8080.

```sh
cd deploy
export FAMLOGIC_SETUP_PASSWORD="choose at least 12 characters"   # asked for once at first-run setup
docker compose up --build -d
curl http://localhost:8090/healthz
docker compose down          # data stays in the volume
```

The image is built from `server/Dockerfile`, with the repository root as the build context (`docker build -f server/Dockerfile .`), so the web app is built and served from the same container (static binary on a distroless base, runs as a non-root user). Its health check runs `famlogic --healthcheck`. Nothing is pushed anywhere from here; publishing images belongs to a later, owner-approved slice. TrueNAS notes come later.

For a step-by-step home install, with backup, restore and updating, see [`docs/Install.md`](../docs/Install.md).

## Optional: your own map servers

Map pictures and address search are off until a Group Admin with Server Admin Mode switches them on under This server. By default they use the public OpenStreetMap servers, which are for light use. A larger family should run its own and set, before starting the server:

- `FAMLOGIC_TILE_URL`, the tile address with `{z}`, `{x}` and `{y}` in it.
- `FAMLOGIC_TILE_ATTRIBUTION`, the credit line shown under the map.
- `FAMLOGIC_SEARCH_URL`, the address-search service (a Nominatim server).

## Apps carried by the server

The published image carries the signed Android apps of its own release in `/apps` (with an `apps.json`), and offers them to signed-in phones. A server built from source has none. `FAMLOGIC_APPS_DIR` points at another folder; a Server Admin can switch serving off under This server.
