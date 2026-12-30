# syntax=docker/dockerfile:1
# Build context: project root (parent of backend/), so backend/scripts/build-binary.sh
# can use template/admin to bake plugin Vue pages into backend/public/admin.

FROM node:20-bookworm-slim AS builder

# Go 1.27 toolchain from the official bookworm image (same glibc as node:20-bookworm-slim)
COPY --from=golang:1.27-bookworm /usr/local/go /usr/local/go
ENV GOROOT=/usr/local/go \
    PATH=/usr/local/go/bin:$PATH \
    CGO_ENABLED=0 \
    GOWORK=off \
    CI=true \
    COREPACK_NPM_REGISTRY=https://registry.npmmirror.com

RUN apt-get update \
    && apt-get install -y --no-install-recommends bash ca-certificates git \
    && rm -rf /var/lib/apt/lists/* \
    && corepack enable \
    && corepack prepare pnpm@10.33.4 --activate

WORKDIR /workspace
COPY . .

# Official release build: installs template/admin deps, re-generates plugin
# imports, bakes plugin Vue pages, builds the SPA and the Go binary.
RUN pnpm --dir ./template/admin install --frozen-lockfile \
    && bash ./backend/scripts/build-binary.sh \
    && mkdir -p /out \
    && mv ./backend/madong.exe /out/madong

# Runtime stage: no Go module tree under /opt/madong/backend so framework
# config.Root() resolves to the binary directory, while plugin Paths.Project
# resolves to /opt/madong and finds the sibling template/* projects.
FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata git bash

WORKDIR /opt/madong/backend

COPY --from=builder /out/madong ./madong
COPY --from=builder /workspace/backend/public/ ./public/
COPY --from=builder /workspace/backend/config/ ./config/
COPY --from=builder /workspace/backend/plugin/ ./plugin/
COPY --from=builder /workspace/backend/lang/ ./lang/

RUN mkdir -p storage/app/public \
    storage/plugin/backup \
    storage/plugin/trash \
    storage/plugin/temp \
    storage/logs \
    /opt/madong/template/admin/src/plugin \
    /opt/madong/template/web/app/plugin \
    /opt/madong/template/ai-client

ENV APP_ENV=production \
    APP_DEBUG=false \
    LOG_CHANNEL=stderr \
    MADONG_PLUGIN_MODE=binary \
    SERVER_HOST=0.0.0.0 \
    SERVER_PORT=8500 \
    SERVER_SHUTDOWN_TIMEOUT=20 \
    TZ=Asia/Shanghai

EXPOSE 8500

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
    CMD wget -q -O /dev/null http://127.0.0.1:8500/up || exit 1

# Ensure writable subdirectories exist when storage is backed by a fresh volume.
ENTRYPOINT ["/bin/sh", "-c", "mkdir -p /opt/madong/backend/storage/app/public /opt/madong/backend/storage/plugin/backup /opt/madong/backend/storage/plugin/trash /opt/madong/backend/storage/plugin/temp /opt/madong/backend/storage/logs && exec /opt/madong/backend/madong \"$@\"", "madong"]
CMD ["serve"]
