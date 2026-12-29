# KidsTV

**Open-source TV + Companion interactive kids English learning system.**  
**开源大屏护眼看动画 + 手机/iPad 扫码联动点读互动英语学习系统。**

[![License: AGPL v3](https://img.shields.io/badge/License-AGPL_v3-blue.svg)](LICENSE)
[![Commercial License](https://img.shields.io/badge/License-Commercial-orange.svg)](TRADEMARK.md)
[![Build in Public](https://img.shields.io/badge/Status-MVP_v0.1_Build_in_Public-brightgreen.svg)](#)

---

## Why KidsTV? / 为什么做 KidsTV？

Many home media libraries contain children's English courses recorded from tablet apps: the first half is full-screen eye-friendly animated storytelling, while the second half turns into an unplayable video recording of interactive tap/speak screens.

**KidsTV** keeps your existing **Jellyfin** library 100% untouched and pairs it with a lightweight sidecar **Companion Engine**:
1. **Eye-Friendly Big Screen (TV)**: Plays the animated first half via native hardware decoding up to `video_cut_sec`, then seamlessly transitions to a full-screen interactive stage (flashcard speaking, listen-and-pick, interactive picture book, and star celebration).
2. **1-Second QR Companion (Phone / iPad)**: Scan the corner QR code with any phone or tablet browser (no app install required, or use the native NSGo app) to turn it into a touch flashcard board + near-field microphone controller synced over LAN WebSockets.
3. **Zero-Barrier Elder-Friendly Fallback**: Even when no phone/tablet is paired, TV D-Pad controls and gentle auto-pacing let grandparents and kids finish every lesson smoothly without ever getting stuck.
4. **Zero-Intrusion Jellyfin Integration**: Original videos stay untouched. Each episode reads an optional `.lesson/` sidecar directory (containing `.ignore` so Jellyfin never indexes sidecar assets) and reports completion back to Jellyfin.

> **中文简介**：KidsTV 在不改动 Jellyfin、不切割原视频的前提下，通过逻辑切点（`video_cut_sec`）把前半段横屏动画与后半段重构的互动关卡无缝衔接：电视大屏护眼看主舞台，手机/iPad 扫一下角落二维码即可 1 秒变成触屏词卡与近场收音副屏；老人带娃未配对手机时，电视端也能用遥控器或自动节拍顺畅学完并回写 Jellyfin 进度。

---

## Architecture / 系统架构

```mermaid
flowchart LR
  subgraph TV["Living Room TV (Android TV Leanback / Web)"]
    TVUI["Course Lobby\n(D-Pad Navigation)"]
    TVPlayer["Hardware Video Player\nPlays until video_cut_sec"]
    TVStage["Interactive Stage (ES2019 / Chromium 83+)\nCards · Quiz · Book · QR Code"]
  end

  subgraph Companion["Phone / iPad Companion (Scan-to-Open Web or NSGo App)"]
    PadUI["Touch Flashcards & Picture Book"]
    PadMic["Near-Field Mic VAD + Tap-to-Speak Fallback"]
  end

  subgraph Server["Home Server / NAS"]
    JF["Jellyfin (:8096)\nUsers · Media Streaming · Watch Progress"]
    Engine["KidsTV Companion Engine (:8097)\nSingle Go Binary · Sidecar Assets · WS Room Hub"]
  end

  subgraph Pipeline["Offline Lesson Builder (pipeline/)"]
    AI["Cut-Point Detector · PDF Splitter · TTS (-16 LUFS) · QA"]
  end

  TVUI -->|REST API| JF
  TVPlayer -->|Direct Play| JF
  TVStage <-->|LAN WebSocket| Engine
  Companion <-->|LAN WebSocket| Engine
  TVStage -->|manifest & media| Engine
  Companion -->|manifest & media| Engine
  AI -->|writes .lesson/ + .ignore| Server
```

See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for the complete protocol specification (`manifest.json` v1, REST API, WebSocket room contract, and 32-bit Android TV / Chromium 83 engineering guidelines).

---

## Repository Layout / 仓库结构

| Path | Description |
| :--- | :--- |
| [`server/`](server/) | **KidsTV Companion Engine** (single static Go binary, zero CGO): Jellyfin REST adapter, `.lesson/` sidecar loader, LAN WebSocket Room Hub, pure-Go QR SVG generator, local progress/stars store, embedded ES2019 `/tv` and `/c/{code}` frontends, and `Dockerfile`. |
| [`clients/android-tv/`](clients/android-tv/) | **Android TV Leanback Client** (`store.akang.kidstv`): pure Java/Android SDK (no 64-bit `.so` requirement — supports both 32-bit `armeabi-v7a` and 64-bit `arm64-v8a` TVs), native hardware `VideoView` playback to `video_cut_sec`, full-screen WebView stage, and native D-Pad key interception bridge. |
| [`clients/nsgo-app/`](clients/nsgo-app/) | **NSGo Cross-Platform Client**: Go-based native app skeleton targeting iOS, iPadOS, macOS, Android `arm64`, and Web against the same `:8097` REST/WebSocket protocol. |
| [`pipeline/`](pipeline/) | **Lesson Remastering CLI**: reusable Python + FFmpeg CLI for cut-point detection, PDF picture-book splitting, flashcard matching, TTS generation with `-16 LUFS` loudness normalization, `manifest.json` assembly, and QA checks. |
| [`examples/demo-lesson/`](examples/demo-lesson/) | **100% Original Open-Source Demo Lesson** (`"Hello Colors"`): ready-to-run sample with original CC0 SVG flashcards, picture-book pages, synthesized audio, and sample video. |
| [`deploy/synology/`](deploy/synology/) | **Synology DSM Deployment Templates**: zero-internet-pull `FROM scratch` Container Manager compose stack and idempotent DSM Boot-up `start.sh` template. |
| [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) | Full architecture, `manifest.json` v1 schema, and WebSocket room specification. |

---

## Quick Start / 快速开始

### 1. Run Immediately with the Built-in Demo Lesson (No Jellyfin Required)

```bash
cd server
go run ./cmd/kidstv \
  -addr :8097 \
  -demo-dir ../examples/demo-lesson \
  -data-dir ./data
```

- Open TV stage in a browser: `http://localhost:8097/tv`
- Scan the corner QR code (or open `http://localhost:8097/c/1001`) from a phone or second tab to test real-time TV ↔ Companion sync!

### 2. Connect to Your Home Jellyfin Server

```bash
export KIDSTV_ADDR=":8097"
export KIDSTV_PUBLIC_URL="http://<your-lan-host>:8097"
export KIDSTV_JELLYFIN_URL="http://<your-jellyfin-host>:8096"
export KIDSTV_JELLYFIN_USER="<kid-username>"
export KIDSTV_JELLYFIN_PASSWORD=""
export KIDSTV_MEDIA_ROOT="/path/to/kids-media"
export KIDSTV_JELLYFIN_MEDIA_PREFIX="/media/kids-media"
export KIDSTV_DATA_DIR="./data"

cd server && go run ./cmd/kidstv
```

Or run with Docker:

```bash
docker build -t kidstv-server ./server
docker run -d --name kidstv-server -p 8097:8097 \
  -e KIDSTV_PUBLIC_URL="http://<your-lan-host>:8097" \
  -e KIDSTV_JELLYFIN_URL="http://<your-jellyfin-host>:8096" \
  -e KIDSTV_JELLYFIN_USER="<kid-username>" \
  -e KIDSTV_MEDIA_ROOT="/media/kids" \
  -e KIDSTV_JELLYFIN_MEDIA_PREFIX="/media/kids" \
  -v /path/to/kids-media:/media/kids:ro \
  -v /path/to/kidstv-data:/data \
  kidstv-server
```

### 3. Build Sidecar Lessons from Local Media (`pipeline/`)

```bash
python3 pipeline/kidstv_pipeline.py --help
```

> **Note**: KidsTV does **not** distribute third-party course media. Use `pipeline/` strictly on content you legitimately own locally, and never commit third-party media to a public repository.

### 4. Connect an External AI Tutor via Built-in MCP (`kidstv-server mcp`)

KidsTV runs **100% offline with zero LLM tokens** in L1 autonomous mode. To optionally attach an AI tutor (Cindy / Claude / Codex) over LAN with fail-closed Bearer auth, set `KIDSTV_AGENT_TOKEN` on the server and add this MCP entry:

```json
{
  "mcpServers": {
    "kidstv": {
      "command": "/path/to/kidstv-server",
      "args": ["mcp", "--endpoint", "http://<your-lan-host>:8097"],
      "env": { "KIDSTV_AGENT_TOKEN": "<your-32-byte-hex-token>" }
    }
  }
}
```

See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md#7-ai-takeover-headless-stage-architecture-phase-2) for the 8 MCP tools, `/api/v1/agent/*` control plane, `InteractionEvent` schema, and 15-second AI lease safety contract.

---

## Licensing & Trademarks / 开源协议与商业授权

KidsTV is **dual-licensed**:

1. **Open Source**: Licensed under the **GNU Affero General Public License v3.0 (AGPL-3.0)** — see [`LICENSE`](LICENSE). You may freely self-host, study, modify, and share KidsTV under AGPL-3.0 terms (including network-interaction source availability under Section 13).
2. **Commercial License**: For proprietary use, closed-source distribution, white-labeling, or commercial SaaS deployment without AGPL-3.0 copyleft obligations, please contact **ancient1@agent.qq.com**.
3. **Trademarks**: Pursuant to AGPL-3.0 Section 7(e), the `KidsTV` name, icons, banners, and `store.akang.kidstv` identifier are reserved — see [`TRADEMARK.md`](TRADEMARK.md).
4. **Contributions**: All external pull requests require accepting the CLA in [`CONTRIBUTING.md`](CONTRIBUTING.md).
