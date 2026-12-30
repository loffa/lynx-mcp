# syntax=docker/dockerfile:1

ARG GO_VERSION=1.27

FROM --platform=$BUILDPLATFORM golang:${GO_VERSION} AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .

# Cross-compile on the build platform, so multi-platform builds do not need emulation.
ARG TARGETOS
ARG TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/lynx-mcp .

# Static image with CA certificates (for HTTPS and MQTT over TLS) and no shell.
FROM gcr.io/distroless/static-debian13:nonroot

COPY --from=build /out/lynx-mcp /usr/local/bin/lynx-mcp

# The config file must set http.listen to ":8080" (all interfaces in the container).
EXPOSE 8080

USER nonroot:nonroot

ENTRYPOINT ["/usr/local/bin/lynx-mcp"]
CMD ["-config", "/etc/iot-open/lynx-mcp.yaml"]
