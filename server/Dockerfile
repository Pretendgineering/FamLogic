# The FamLogic server image: ghcr.io/pretendgineering/famlogic-v1 (never famlogic:latest).
# Build from the repository root: docker build -f server/Dockerfile .
ARG GO_VERSION=1.26
FROM --platform=$BUILDPLATFORM node:22 AS web
# The same pnpm major the web CI job uses.
RUN corepack enable && corepack prepare pnpm@10 --activate
WORKDIR /web
COPY web/package.json web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm build

# The compiler runs on the build machine and cross-compiles, so an ARM64 image does not need emulation.
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION} AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ .
COPY --from=web /web/dist/ internal/webui/dist/
# The release workflow passes the release version, so `famlogic --version`, /v1/ping and the Server page match the image tag.
# Without it the version in the source is used.
ARG VERSION=
RUN LDFLAGS="-s -w"; \
    if [ -n "$VERSION" ]; then LDFLAGS="$LDFLAGS -X github.com/pretendgineering/famlogic/server/internal/version.Version=$VERSION"; fi; \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags "$LDFLAGS" -o /out/famlogic ./cmd/famlogic \
 && mkdir /out/data /out/keys

# The release workflow passes the signed Android apps and their apps.json as the build context named "apps"
# (--build-context apps=<folder>). A build from source has none, so this stays empty and the server offers no apps.
FROM scratch AS apps

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/famlogic /famlogic
COPY --from=apps / /apps/
# A new volume mounted here starts owned by the non-root user.
COPY --from=build --chown=65532:65532 /out/data /data
# The key mount is a second volume (or a Docker secret folder), never inside /data.
COPY --from=build --chown=65532:65532 /out/keys /keys
ENV FAMLOGIC_DATA_DIR=/data \
    FAMLOGIC_KEY_DIR=/keys \
    FAMLOGIC_PORT=8090
VOLUME /data
VOLUME /keys
EXPOSE 8090
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD ["/famlogic", "--healthcheck"]
ENTRYPOINT ["/famlogic"]
