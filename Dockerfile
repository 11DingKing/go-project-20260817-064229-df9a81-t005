# syntax=docker/dockerfile:1.7

# Build stage: compile a static binary for the target architecture. The builder
# always runs on the build platform and cross-compiles via GOOS/GOARCH so a
# single build can target both amd64 and arm64.
FROM --platform=$BUILDPLATFORM golang:1.26-bookworm AS builder
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
ARG TARGETOS=linux
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/capcheck ./cmd/capcheck

# Runtime stage: a minimal image containing only the compiled binary. No shell,
# no ports, no service - just the executable entry point.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /out/capcheck /usr/local/bin/capcheck
ENTRYPOINT ["/usr/local/bin/capcheck"]
