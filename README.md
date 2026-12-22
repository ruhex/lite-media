# LiteMedia

[![Go](https://img.shields.io/badge/Go-1.23-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Android TV](https://img.shields.io/badge/Android%20TV-Compose%20%2B%20Media3-3DDC84?logo=android&logoColor=white)](android-tv/)
[![Docker](https://img.shields.io/badge/Docker-ready-2496ED?logo=docker&logoColor=white)](Dockerfile)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

A lightweight, fast personal video server written in **pure Go stdlib** (zero external Go dependencies, single binary with embedded Web UI), paired with a native **Android Smart TV** client and an optional CPU-only offline **Russian subtitle ASR microservice**.

![LiteMedia Web UI Demo](docs/litemedia-web-demo.png)
![LiteMedia Android TV Demo](docs/litemedia-tv-demo.png)

## Key Features

- **Direct folder browsing** — no TMDB scrapers, external metadata databases, or heavy indexing. Point it at a directory and start watching immediately.
- **Zero external Go dependencies** — pure `net/http` backend with `embed.FS` static Web UI, `ffprobe` metadata cache (`catalog_cache.json`), and lazy `ffmpeg` thumbnails.
- **Direct Play → Remux → HLS cascade** — `HTTP 206 Partial Content` streaming with `ETag` (0% CPU), instant container remux, and on-demand HLS transcoding with idle cleanup.
- **Trickplay storyboard previews** — generates 10×10 160×90 JPEG sprites using `ffmpeg -skip_frame nokey` (~15s and ~118 KB for a 2.4 GB 1080p MP4).
- **Offline real-time Russian subtitles on CPU (`asr-service/`)** — optional Docker microservice using `faster-whisper` (`small`, `int8`, Silero VAD) + zero-PyTorch `CTranslate2` (`opus-mt-en-ru-ct2`). Processes 30-second audio chunks with seek prioritization (~3–4s per chunk on an i7-6700T CPU).
- **Native Android Smart TV app (`android-tv/`)** — Kotlin + Jetpack Compose + Media3 ExoPlayer with Quick Connect pairing, YouTube TV dark UI, Trickplay SeekBar, live CC subtitles, bulletproof Long-Press `OK` context menu, and preserved scroll position.
- **Smart deletion with [LT-Seed](https://github.com/ruhex/lt-seed)** — optional API-key integration (`LITEMEDIA_LTSEED_URL`, `LITEMEDIA_LTSEED_API_KEY`):
  - Single-file torrent (or last remaining file on disk) → deletes the entire torrent via `DELETE /api/torrents/:id?delete_files=true`.
  - Multi-file torrent → pauses the torrent via `POST /api/torrents/:id/pause` and removes only the selected video file.
  - Standalone file → deletes the file from disk.
  - If LT-Seed is unreachable → returns `502` and refuses to delete the file.
- **Hardened auth & Quick Connect** — PBKDF2-HMAC-SHA256 passwords, rotating `HttpOnly` cookies for Web UI, Bearer tokens for Android TV, IP rate limiting, CSRF `Origin` checks, and 6-digit TV pairing codes.

## Quick Start

### Docker Compose

```bash
git clone https://github.com/ruhex/lite-media.git
cd lite-media
docker compose up -d --build
```

Open `http://localhost:8096`. On first boot without `LITEMEDIA_PASSWORD` / `LITEMEDIA_PASSWORD_HASH`, a random password for `admin` is generated and printed to container logs, and its PBKDF2 hash is persisted in `state/auth.json` (`0600`).

### Run Locally (Go + ffmpeg)

```bash
go build -o litemedia ./cmd/litemedia
./litemedia --media-dir /path/to/videos --state-dir ./state --listen 0.0.0.0:8096
```

Generate a password hash for Docker / env files:

```bash
./litemedia --hash-password "your-strong-password"
```

### Android TV App

Download the latest pre-built APK from [GitHub Releases](https://github.com/ruhex/lite-media/releases) or build from source — see [`android-tv/README.md`](android-tv/README.md).

## Optional Environment Variables

| Variable | Default | Description |
|---|---|---|
| `LITEMEDIA_LISTEN` | `0.0.0.0:8096` | HTTP listen address |
| `LITEMEDIA_MEDIA_DIR` | `/data/media` | Root media directory |
| `LITEMEDIA_STATE_DIR` | `/data/state` | State, progress, thumbnails, trickplay & subtitle cache |
| `LITEMEDIA_SCAN_INTERVAL` | `300` | Background library rescan interval in seconds (`0` = off) |
| `LITEMEDIA_THUMB_WORKERS` | `2` | Concurrent `ffmpeg` thumbnail workers |
| `LITEMEDIA_ASR_URL` | — | Optional `litemedia-asr` URL (e.g. `http://litemedia-asr:8097`) |
| `LITEMEDIA_LTSEED_URL` | — | Optional LT-Seed URL (e.g. `http://lt-seed:9091`) |
| `LITEMEDIA_LTSEED_API_KEY` | — | Optional LT-Seed API key (`full` scope) |
| `LITEMEDIA_LTSEED_DOWNLOADS_DIR` | `/downloads` | LT-Seed downloads path mapped to `LITEMEDIA_MEDIA_DIR` |
| `LITEMEDIA_NO_AUTH` | `0` | Set to `1` to disable authentication |

## REST API (`/api/v1`)

| Method | Path | Auth | Description |
|---|---|---|---|
| `GET` | `/api/health` | no | Health check |
| `GET` | `/api/v1/server/info` | no | Discovery: version, `api_version`, `capabilities` |
| `POST` | `/api/v1/auth/login` | no | `{"username","password"}` → Bearer token + cookie |
| `GET` | `/api/v1/auth/me` | optional | Validate current session |
| `POST` | `/api/v1/auth/refresh` | yes | Rotate Bearer token / session |
| `POST` | `/api/v1/auth/logout` | yes | Revoke current session |
| `POST` | `/api/v1/auth/pair/start` | no | Start Quick Connect TV pairing (returns 6-digit code) |
| `GET` | `/api/v1/auth/pair/status` | no | Poll TV pairing status |
| `POST` | `/api/v1/auth/pair/approve` | yes | Approve 6-digit TV code from Web UI |
| `GET` | `/api/v1/library` | yes | Browse/search (`?folder=&q=&filter=&sort=&flat=&offset=&limit=`) |
| `GET` | `/api/v1/continue` | yes | Continue Watching shelf |
| `POST` | `/api/v1/library/rescan` | yes | Trigger background library rescan |
| `GET` | `/api/v1/media/{id}` | yes | Media details, neighbors & playback URLs |
| `DELETE` | `/api/v1/media/{id}` | yes | Smart delete (coordinates with LT-Seed if configured) |
| `POST` | `/api/v1/media/{id}/progress` | yes | Save playback position |
| `POST` | `/api/v1/media/{id}/favorite` | yes | Toggle favorite flag |
| `POST` | `/api/v1/media/{id}/watched` | yes | Toggle watched flag |
| `GET/HEAD` | `/api/v1/stream/{id}` | yes / `?token=` | Direct Play (`HTTP 206 Range`, `ETag`) |
| `GET` | `/api/v1/thumb/{id}` | yes / `?token=` | Cached 16:9 JPEG thumbnail |
| `GET` | `/api/v1/trickplay/{id}` | yes | Trickplay sprite metadata |
| `GET` | `/api/v1/trickplay/{id}/sprite.jpg` | yes / `?token=` | Trickplay storyboard JPEG |
| `POST` | `/api/v1/subtitles/{id}/ru/start` | yes | Start or prioritize chunked RU subtitles |
| `GET` | `/api/v1/subtitles/{id}/ru` | yes | Poll ready subtitle cues |
| `GET` | `/api/v1/subtitles/{id}/ru.vtt` | yes / `?token=` | Export cached WebVTT track |
| `GET` | `/api/v1/hls/{id}/index.m3u8` | yes / `?token=` | HLS playlist (`?mode=remux\|hls`) |
| `GET` | `/api/v1/hls/{id}/{seg}` | yes / `?token=` | HLS `.ts` segment |

## Project Structure

```text
├── cmd/litemedia/        # Server entry point
├── internal/
│   ├── auth/             # PBKDF2 auth, rotating sessions & Quick Connect pairing
│   ├── config/           # CLI flags & env configuration
│   ├── domain/           # Core models & repository/service interfaces
│   ├── httpapi/          # REST API v1 handlers & embedded Web UI server
│   ├── ltseed/           # Optional LT-Seed API client for smart deletion
│   ├── media/            # ffprobe, thumbnails, trickplay, HLS & subtitle manager
│   ├── scanner/          # In-memory library index & pagination
│   └── store/            # Atomic JSON progress & catalog cache stores
├── web/                  # Modular ES Web UI (RU/EN locales, CSS layers)
├── asr-service/          # Optional CPU-only Whisper + CTranslate2 EN→RU service
├── android-tv/           # Native Kotlin + Jetpack Compose + Media3 TV app
├── docs/                 # Demo UI screenshots
├── Dockerfile            # Multi-stage static Go build + ffmpeg runtime
└── docker-compose.yml    # Ready-to-run configuration
```

## Third-Party Dependencies

- **Go server:** Go standard library only (BSD-3-Clause). `ffmpeg`/`ffprobe` are executed as external system binaries inside the container.
- **Android TV client:** Jetpack Compose, AndroidX, Media3 ExoPlayer, OkHttp, Coil, Kotlinx Serialization — Apache-2.0.
- **ASR service (`asr-service/`):** `faster-whisper` (MIT), `CTranslate2` (MIT), `sentencepiece` (Apache-2.0).

## License

[MIT](LICENSE) © Mikhail Movchan
