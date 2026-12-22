# LiteMedia Android TV Client

Native Android Smart TV client built with **Kotlin**, **Jetpack Compose**, **Media3 ExoPlayer**, **OkHttp**, and **Coil** (`minSdk 26`, `targetSdk 35`).

## Features

- **Quick Connect pairing** — displays a 6-digit code approved from the LiteMedia Web UI without typing a password on the TV remote.
- **YouTube TV minimalist UI** — `#0F0F0F` dark canvas, frameless 16:9 poster cards, D-pad focus highlights, and preserved scroll/folder state.
- **Custom SeekBar & Trickplay previews** — instant keyframe storyboard previews on scrub that hide immediately after seeking.
- **Live Russian CC subtitles** — consumes 30-second chunked ASR cues from the server without restarting playback.
- **Safe Long-Press `OK` context menu** — native modal `Dialog` with input-arming guard and 2-step delete confirmation defaulting focus to **Cancel**.
- **Localized UI** — English (`res/values/strings.xml`) and Russian (`res/values-ru/strings.xml`).

## Pre-built APK

Download the latest APK from [GitHub Releases](https://github.com/ruhex/lite-media/releases) and install via ADB:

```bash
adb connect <TV_IP>:5555
adb install -r litemedia-tv.apk
```

## Build from Source

Using the included Docker builder image:

```bash
docker build -f Dockerfile.build -t litemedia-tv-builder .
docker run --rm -v "$(pwd):/project" -v gradle-cache:/root/.gradle -w /project \
  litemedia-tv-builder gradle assembleDebug --no-daemon
```

The APK will be written to `app/build/outputs/apk/debug/app-debug.apk`.
