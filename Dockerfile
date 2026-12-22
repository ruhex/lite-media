# Stage 1: build zero-dependency static Go binary
FROM golang:1.23-alpine AS builder
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
COPY web ./web
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/litemedia ./cmd/litemedia

# Stage 2: minimal Alpine runtime with ffmpeg/ffprobe
FROM alpine:3.21
RUN apk add --no-cache ffmpeg tzdata ca-certificates
WORKDIR /app
COPY --from=builder /out/litemedia /usr/local/bin/litemedia

ENV LITEMEDIA_LISTEN=0.0.0.0:8096 \
    LITEMEDIA_MEDIA_DIR=/data/media \
    LITEMEDIA_STATE_DIR=/data/state \
    LITEMEDIA_SCAN_INTERVAL=300 \
    LITEMEDIA_THUMB_WORKERS=2

EXPOSE 8096
VOLUME ["/data/media", "/data/state"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8096/api/health || exit 1

ENTRYPOINT ["/usr/local/bin/litemedia"]
