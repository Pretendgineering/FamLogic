# The FamLogic server image: ghcr.io/pretendgineering/famlogic-v1 (never famlogic:latest).
ARG GO_VERSION=1.26
FROM golang:${GO_VERSION} AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/famlogic ./cmd/famlogic \
 && mkdir /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/famlogic /famlogic
# A new volume mounted here starts owned by the non-root user.
COPY --from=build --chown=65532:65532 /out/data /data
ENV FAMLOGIC_DATA_DIR=/data \
    FAMLOGIC_PORT=8090
VOLUME /data
EXPOSE 8090
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD ["/famlogic", "--healthcheck"]
ENTRYPOINT ["/famlogic"]
