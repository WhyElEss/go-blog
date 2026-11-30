# Static Go binary on a small Alpine base. CI builds it for linux/arm64 (the
# Raspberry Pi and nas-pi) and linux/amd64 and publishes it to ghcr.io.
# Every RUN is in the Go stage, which runs on the build machine and
# cross-compiles; the target stage only copies files, so no step runs
# under emulation (docs.docker.com, "Multi-platform builds").

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY templates ./templates
COPY static ./static
ARG VERSION=docker
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -ldflags "-s -w -X main.version=${VERSION}" -trimpath -o /out/blog . && \
    mkdir /out/data

# Alpine for busybox: the healthcheck's wget, stty for `blog hashpw`, and
# tar/sha256sum for the backup and standby scripts, which run in this
# image. Time zones are built into the binary (time/tzdata), so TZ= works
# without the tzdata package.
FROM alpine:3.24
LABEL org.opencontainers.image.source=https://github.com/WhyElEss/go-blog
COPY --from=build /out/blog /usr/local/bin/blog
# Owned by 1000:1000 so a fresh named volume inherits a writable /data.
COPY --from=build --chown=1000:1000 /out/data /data
USER 1000:1000
ENV DATA_DIR=/data LISTEN_ADDR=:8096
VOLUME ["/data"]
EXPOSE 8096

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8096/healthz >/dev/null || exit 1

ENTRYPOINT ["/usr/local/bin/blog"]
