# Stage 1: Build embedded React frontend
FROM node:22-alpine AS web-builder
WORKDIR /src/web
RUN corepack enable && corepack prepare pnpm@12.6.0 --activate
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm build

# Stage 2: Build static Go binary with embedded web/dist
FROM golang:alpine AS go-builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY web/embed.go ./web/embed.go
COPY --from=web-builder /src/web/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/pinglantern ./cmd/pinglantern

# Stage 3: Minimal hardened runtime image
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata wget \
    && addgroup -S -g 10001 pinglantern \
    && adduser -S -u 10001 -G pinglantern pinglantern \
    && mkdir -p /data \
    && chown -R pinglantern:pinglantern /data

COPY --from=go-builder /out/pinglantern /usr/local/bin/pinglantern

USER 10001:10001
WORKDIR /data
VOLUME ["/data"]
EXPOSE 8080

ENV PINGLANTERN_ADDR=:8080 \
    PINGLANTERN_DB_PATH=/data/pinglantern.db

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/readyz || exit 1

ENTRYPOINT ["/usr/local/bin/pinglantern"]
CMD ["serve"]
