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
