# Third-Party Notices

KidsTV incorporates, depends on, or interoperates with the following third-party open-source libraries and tools. All third-party components remain subject to their respective licenses.

## Companion Engine (`server/`)

| Package | License | Source | Purpose |
| :--- | :--- | :--- | :--- |
| Go Standard Library | BSD-3-Clause | https://go.dev/ | HTTP server, JSON, embedded assets, filesystem & concurrency |
| `github.com/gorilla/websocket` | BSD-2-Clause | https://github.com/gorilla/websocket | RFC 6455 WebSocket room hub for TV ↔ Companion sync |
| `rsc.io/qr` | BSD-3-Clause | https://github.com/rsc/qr | Pure-Go QR code matrix encoding for offline LAN SVG pairing codes |

## Cross-Platform Client (`clients/nsgo-app/`)

| Package | License | Source | Purpose |
| :--- | :--- | :--- | :--- |
| `github.com/nsgo-dev/nsgo` | Apache-2.0 | https://github.com/nsgo-dev/nsgo | Cross-platform native UI framework in Go (iOS, iPadOS, macOS, Android `arm64`, Web) |

## Android TV Client (`clients/android-tv/`)

| Component | License | Source | Purpose |
| :--- | :--- | :--- | :--- |
| Android Platform SDK (API 30) | Apache-2.0 | https://developer.android.com/ | Native `Activity`, `VideoView`/`MediaPlayer`, `WebView`, and Leanback D-Pad input |

## Curriculum Pipeline (`pipeline/`)

The pipeline CLI invokes or optionally uses standard external tools installed by the user (not bundled in the KidsTV repository):

| Tool / Library | License | Source | Purpose |
| :--- | :--- | :--- | :--- |
| FFmpeg / FFprobe | LGPL-2.1+ / GPL-2+ | https://ffmpeg.org/ | Video frame sampling, cut-point analysis, `-16 LUFS` loudness normalization, WebP/MP3 transcoding |
| PyMuPDF (`fitz`) / Pillow (optional) | AGPL-3.0 / HPND | https://pymupdf.io/ / https://python-pillow.org/ | Local PDF picture-book page rasterization and card image processing |
| `mlx-whisper` (optional) | MIT | https://github.com/ml-explore/mlx-examples | Optional local Apple Silicon ASR transcript extraction |

## Interoperability

- **Jellyfin**: KidsTV communicates with a user-operated Jellyfin server solely via its public HTTP REST API and does not bundle, link, or modify Jellyfin source code. Jellyfin is licensed under GPL-2.0 (https://jellyfin.org/).
- **Demo Assets (`examples/demo-lesson/`)**: All SVG illustrations, text, and synthesized audio in `examples/demo-lesson/` are 100% original works authored for KidsTV and released under CC0-1.0 / AGPL-3.0 alongside this repository.
