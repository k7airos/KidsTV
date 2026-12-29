# KidsTV Architecture & Protocol Specification (v0.1)

This document describes the public architecture, sidecar storage layout, `manifest.json` v1 schema, REST API, and LAN WebSocket protocol of **KidsTV**.

## 1. Design Principles

1. **Zero-Intrusion Jellyfin Integration**: KidsTV never modifies Jellyfin internals or requires custom Jellyfin server plugins. Jellyfin continues to manage users, library isolation, hardware-accelerated streaming, posters, and watch progress (`Played` / `PlaybackPositionTicks`).
2. **Logical Video Cut-Point (Non-Destructive)**: Original video files remain untouched. Each enhanced episode provides a `.lesson/` sidecar containing a `manifest.json` with `media.video_cut_sec`. Clients play the original video up to `video_cut_sec`, smoothly fade out, and launch the interactive stage. Completing the lesson calls Jellyfin's playback-stopped API to mark the episode watched.
3. **32-Bit Smart TV & Legacy WebView Compatibility**: Many living-room Android TVs ship with 32-bit `armeabi-v7a` userland (`abilist64` empty), Leanback-only launchers, no built-in microphone, and older system WebViews (e.g. Chromium 83). Accordingly:
   - `clients/android-tv/` uses pure Java + standard Android APIs (no 64-bit native `.so` libraries) and declares `LEANBACK_LAUNCHER` + TV banner.
   - All `/tv` frontend assets are **100% LAN-offline self-contained** and strictly **ES2019 / Chromium 83 compatible** (no Flexbox `gap`, no `Array.prototype.at()`, `Object.hasOwn()`, `crypto.randomUUID()`, `structuredClone()`, or CSS `:has()`).
4. **Dual-Client Convergence**: `clients/android-tv/` covers 32-bit & 64-bit Android TVs immediately, while `clients/nsgo-app/` targets iOS, iPadOS, macOS, Android `arm64`, and Web using NSGo against the exact same `:8097` REST and WebSocket contract.
5. **Elder-Friendly Zero-Barrier Fallback**: If no phone/iPad companion is paired, the TV interactive stage remains 100% operable with standard D-Pad controls and gentle auto-advance pacing.

---

## 2. Sidecar Storage Layout

Each episode directory may contain an optional `.lesson/` folder with a `.ignore` sentinel file so Jellyfin skips all sidecar assets during library scans:

```text
<MEDIA_ROOT>/<CourseDir>/<WeekDir>/
├── 01.mp4                        # Original video (untouched, streamed by Jellyfin)
├── folder.jpg                    # Existing poster
└── .lesson/
    ├── .ignore                   # Empty file preventing Jellyfin indexing
    └── 01/                       # Matches video filename stem ("01")
        ├── manifest.json         # Strict v1 lesson script
        ├── cover.webp            # Optional clean mid-animation episode cover (preferred over Jellyfin thumb)
        ├── cards/                # Flashcard images (.webp / .svg / .png)
        ├── audio/                # Normal / slow / prompt / praise clips (.mp3, -16 LUFS)
        └── book/                 # Picture-book pages (.webp / .svg / .png)
```

Episodes without a `.lesson/<stem>/manifest.json` gracefully fall back to normal video playback from start to finish.

---

## 3. `manifest.json` v1 Schema

```json
{
  "schema_version": 1,
  "lesson_id": "demo-colors-01",
  "title": "Hello Colors",
  "cover": "cover.webp",
  "level": "Starter",
  "age_range": "2-4",
  "media": {
    "relative_path": "demo.mp4",
    "video_cut_sec": 6.0,
    "duration_sec": 10.0
  },
  "vocabulary": [
    { "word": "red", "phonetic": "/red/", "zh": "红色" },
    { "word": "blue", "phonetic": "/bluː/", "zh": "蓝色" },
    { "word": "yellow", "phonetic": "/ˈjeloʊ/", "zh": "黄色" }
  ],
  "activities": [
    {
      "id": "act_speak_red",
      "type": "speak_card",
      "word": "red",
      "phonetic": "/red/",
      "zh": "红色",
      "prompt_text": "Say: red!",
      "image": "cards/red.svg",
      "audio_normal": "audio/red_normal.mp3",
      "audio_slow": "audio/red_slow.mp3",
      "auto_advance_sec": 6
    },
    {
      "id": "act_pick_blue",
      "type": "listen_pick",
      "prompt_text": "Which one is blue?",
      "prompt_audio": "audio/find_blue.mp3",
      "options": [
        { "id": "opt_red", "label": "red", "image": "cards/red.svg" },
        { "id": "opt_blue", "label": "blue", "image": "cards/blue.svg" }
      ],
      "answer_id": "opt_blue"
    },
    {
      "id": "act_book_1",
      "type": "picture_book",
      "title": "Hello Colors",
      "pages": [
        {
          "page": 1,
          "image": "book/p01.svg",
          "text": "I see a red apple!",
          "audio": "audio/book_p01.mp3",
          "hotspots": [
            { "word": "red", "x": 0.25, "y": 0.2, "w": 0.5, "h": 0.5, "audio": "audio/red_normal.mp3" }
          ]
        }
      ]
    }
  ],
  "reward": {
    "stars": 3,
    "sticker_id": "demo_rainbow_01"
  }
}
```

### Supported Activity Types

- `speak_card`: Displays a large flashcard, plays `audio_normal` / `audio_slow`, listens for companion mic VAD (`activity.speak_detected`) or tap-to-speak button, and supports D-Pad OK / `auto_advance_sec` fallback.
- `listen_pick`: Plays `prompt_audio`, displays 2–4 option cards, evaluates `activity.answer` against `answer_id`, triggers positive/retry feedback across TV + Companion.
- `picture_book`: Displays multi-page illustrated book with per-page audio and optional normalized `[0..1]` tap hotspots (`x, y, w, h`), controlled via `book.turn_page` / `book.tap_hotspot` or TV D-Pad.

---

## 4. Companion Engine HTTP API (`:8097`)

| Endpoint | Method | Description |
| :--- | :--- | :--- |
| `/healthz` | `GET` | Server health, mode (`jellyfin` or `demo`), version |
| `/api/catalog` | `GET` | Lists age-ordered libraries (or demo course when Jellyfin is not configured) |
| `/api/catalog/folders?parent_id=...` | `GET` | Lists week/unit folders inside a library |
| `/api/catalog/episodes?parent_id=...` | `GET` | Lists episodes in a folder with `has_lesson`, `video_cut_sec`, `stream_url`, `manifest_url`, and local star progress |
| `/api/lessons/{lessonKey}/manifest` | `GET` | Returns validated `manifest.json` with resolved asset URLs |
| `/api/lessons/{lessonKey}/assets/{path...}` | `GET` | Serves sidecar cards, audio, book pages, or demo media |
| `/api/progress` | `GET` | Returns earned stars, stickers, and completed lesson records |
| `/api/progress/complete` | `POST` | Records lesson completion locally and optionally notifies Jellyfin (`POST /Sessions/Playing/Stopped` + `/Users/{id}/PlayedItems/{itemId}`) |
| `/api/rooms` | `POST` | Creates or reuses a 4-digit room code (supports fixed family room code via `KIDSTV_DEFAULT_ROOM` or request `code`) |
| `/api/rooms/{code}` | `GET` | Returns current room state snapshot & connected peer counts |
| `/api/rooms/{code}/qr.svg` | `GET` | Pure-Go offline SVG QR code pointing to `{public_url}/c/{code}` |
| `/ws/room/{code}?role=tv\|companion` | `WS` | Real-time bidirectional room sync channel |
| `/tv` | `GET` | Embedded ES2019 / Chromium-83 TV lobby + player + interactive stage |
| `/c/{code}` | `GET` | Embedded mobile/tablet companion web controller |

---

## 5. WebSocket Room Protocol (`/ws/room/{code}`)

All WebSocket frames are UTF-8 JSON objects:

```json
{
  "type": "state.sync",
  "sender": "tv",
  "ts": 1735480000000,
  "payload": {}
}
```

### Core Event Types

| Direction | `type` | Payload Summary |
| :--- | :--- | :--- |
| Server → All | `room.peers` | `{ "code": "1001", "tv_count": 1, "companion_count": 1 }` |
| TV → All | `state.sync` | `{ "phase": "browsing\|playing_video\|activity\|celebration", "lesson_key": "...", "lesson_title": "...", "manifest_url": "...", "activity_index": 0, "book_page": 0, "stars_earned": 0, "video_pos": 0, "video_cut_sec": 264.5 }` |
| Companion → TV | `player.control` | `{ "action": "play\|pause\|replay\|skip_to_activity\|exit" }` |
| Companion → All | `activity.answer` | `{ "activity_id": "act_2", "option_id": "opt_2" }` |
| Companion → All | `activity.speak_detected` | `{ "activity_id": "act_1", "level": 0.85, "source": "mic_vad\|tap_button" }` |
| Companion → All | `activity.next` | `{ "activity_id": "act_1" }` |
| Companion → All | `book.turn_page` | `{ "page_index": 1, "word": "moon" }` |
| Companion → All | `book.tap_hotspot` | `{ "page_index": 0, "word": "moon", "audio": "..." }` |
| Engine / TV → All | `stage.feedback` | `{ "kind": "correct\|wrong\|praise\|celebration", "message": "Great job!", "stars": 3, "option_id": "opt_2" }` |

---

## 6. Android TV Native ↔ WebView Bridge (`window.KidsTVNative`)

When `/tv` runs inside `clients/android-tv/`, the host `MainActivity` injects `window.KidsTVNative`:

- `KidsTVNative.playVideo(streamUrl, cutSec, lessonKey, title)` — Switches to native hardware `VideoView`, polls playback position every 200ms, and invokes `window.onNativeVideoCutReached(lessonKey)` as soon as `currentPosition >= cutSec * 1000` (or `onNativeVideoEnded(lessonKey)` for episodes without a cut point).
- `KidsTVNative.pauseVideo()` / `KidsTVNative.resumeVideo()` / `KidsTVNative.seekVideo(sec)` / `KidsTVNative.stopVideo()` — Remote control hooks triggered by WebSocket `player.control` events.
- `KidsTVNative.getConfig()` — Returns JSON with configured companion server URL and fixed room code.
- **Native D-Pad Forwarding**: `MainActivity.dispatchKeyEvent` intercepts `DPAD_UP`, `DPAD_DOWN`, `DPAD_LEFT`, `DPAD_RIGHT`, `DPAD_CENTER`/`ENTER`, `BACK`, and `MEDIA_PLAY_PAUSE` and forwards them cleanly to `window.onNativeDpad(keyName)`, preventing Chromium WebView focus traps.

---

## 7. AI-Takeover Headless Stage Architecture (Phase 2)

KidsTV separates **offline zero-token lesson execution (L1)** from **optional AI tutoring & orchestration (L2)**, converging all runtime clients onto one unified control plane inside `KidsTV Companion Engine (:8097)`.

```mermaid
flowchart TB
  subgraph L2["L2 · External AI Director (Optional · Milestone-Driven)"]
    Agent["External AI Tutor / Agent\n(Cindy · Claude · Codex · Custom)"]
    MCP["kidstv-server mcp\n(Stdio JSON-RPC 2.0 · 8 Coarse Tools)"]
    Agent <-->|MCP stdio| MCP
  end

  subgraph Engine["KidsTV Companion Engine (:8097) — Unified Control Plane"]
    Auth["Fail-Closed Bearer Auth\nKIDSTV_AGENT_TOKEN (constant-time)"]
    AgentAPI["/api/v1/agent/*\nState · Events · SSE · Commands · Clips · Summary"]
    RoomHub["Room Hub\nstate_version · autonomous/ai_guided · 15s Lease"]
    Events["InteractionEvent Store\nevents.jsonl · clips/ (7d TTL cleaner)"]
    Auth --> AgentAPI
    AgentAPI <--> RoomHub
    AgentAPI <--> Events
  end

  subgraph L1["L1 · Autonomous Local Stage (Zero Token · Offline · Zero Latency)"]
    TV["Living Room TV\n(Android TV 32/64-bit · WebView Chromium 83)"]
    Comp["Phone / iPad Companion\n(H5 /c/{code} or NSGo App)"]
    DevQA["Dev/QA Only:\nNSGo native automation + nsgo mcp"]
  end

  MCP <-->|HTTP + Bearer Token| Auth
  TV <-->|LAN WS /ws/room/{code}| RoomHub
  Comp <-->|LAN WS /ws/room/{code}| RoomHub
  RoomHub -->|Structured events| Events
  Comp -.->|Local short audio POST /api/rooms/{code}/speech| Events
```

### 7.1 Dual-Phase Control Split

| Phase | Control Mechanism | Scope |
| :--- | :--- | :--- |
| **Development / UI Self-Test** | NSGo native `automation` + `nsgo mcp` | Local UI inspection and automated QA inside `clients/nsgo-app/`. |
| **Runtime (All Devices)** | **Unified AI Control Plane on `KidsTV Companion Engine (:8097)`** | Single source of truth across 32/64-bit Android TVs, NSGo apps, and mobile H5 companions. External AI never talks directly to individual clients. |

### 7.2 L1 / L2 Boundary & Milestone Triggering

- **L1 (Autonomous Local Loop)**: 100% offline, zero LLM tokens, zero external network dependency. Course browsing, video cut-point transition, flashcards, listen-and-pick, picture books, praise chimes, star persistence, and Jellyfin sync always complete smoothly even when no AI agent is connected or an agent disconnects mid-lesson.
- **L2 (External AI Director)**: Observes structured events and intervenes selectively at **milestone boundaries** (`lesson.started`, `video.cut_reached`, `lesson.completed`, `control.mode_changed`) or when a child hesitates/repeats mistakes. Subscribing to `GET /api/v1/agent/rooms/{code}/events/stream?milestones_only=1` lets external agents sleep between milestones and avoid continuous token burn.

### 7.3 Structured Interaction Event Stream (`InteractionEvent`) & Audio Clip TTL

All significant interactions are appended to `KIDSTV_DATA_DIR/events.jsonl` with a monotonic sequence number (`seq`) for reliable cursor polling and SSE replay:

```json
{
  "seq": 42,
  "ts": "2026-12-30T01:30:00.123Z",
  "room_code": "1001",
  "lesson_id": "jf_50e1c949945c113ef2858ab9a7c4a1f7",
  "activity_id": "act_4",
  "source_device": "companion",
  "type": "card.tapped",
  "milestone": false,
  "payload": {
    "chosen_id": "opt_1",
    "expected_id": "opt_1",
    "correct": true,
    "latency_ms": 1420
  }
}
```

Supported event types:

| `type` | Milestone | Key `payload` Fields |
| :--- | :---: | :--- |
| `lesson.started` | Yes | `title`, `has_lesson`, `video_cut_sec` |
| `video.cut_reached` | Yes | `video_cut_sec` |
| `card.tapped` | No | `chosen_id`, `expected_id`, `correct`, `latency_ms`, `injected` |
| `speech.recorded` | No | `duration_ms`, `rms_peak`, `audio_clip_url`, `clip_id`, `transcript`, `source` |
| `book.hotspot_tapped` | No | `word`, `page_index`, `latency_ms` |
| `lesson.completed` | Yes | `title`, `stars`, `sticker_id` |
| `control.mode_changed` | Yes | `control_mode`, `reason` (`agent_command` / `release_control` / `lease_expired`) |

**Local Speech Clip Storage & 7-Day TTL**:
- Clients may upload short utterances to `POST /api/rooms/{code}/speech` (multipart or JSON base64). Audio files are stored locally under `KIDSTV_DATA_DIR/clips/<clip_id>.<ext>` and referenced in `speech.recorded` as `audio_clip_url: "/api/v1/agent/clips/<clip_id>"`.
- A built-in background cleaner runs on startup and hourly to remove clips older than **7 days** (configurable via `KIDSTV_CLIP_TTL_HOURS`, default `168`).
- Clip download (`GET /api/v1/agent/clips/{clipId}`) enforces Bearer token auth and strict path-traversal protection.

### 7.4 Three-Way Concurrency Control & Dynamic Stage Primitives

To prevent conflicts between TV D-Pad, Phone Companion, and External AI:

- **`state_version` (Optimistic Lock)**: Every room maintains a monotonically increasing `int64` `state_version`. Agent commands may specify `expected_version`; if the room moved ahead (`expected_version != current_version`), the engine rejects with `409 Conflict` and returns the latest snapshot.
- **`control_mode` & 15-Second Heartbeat Lease**: Rooms run in `autonomous` (L1) by default. Issuing an AI command transitions the room to `ai_guided` with `ai_lease_until = now + 15s` (configurable via `KIDSTV_AGENT_LEASE_SEC`). If the AI does not renew via `heartbeat` or another command before `ai_lease_until`, the engine's watchdog automatically reverts the room to `autonomous`, clears any temporary injected overlay, increments `state_version`, and broadcasts `room.control` so children are never stranded.
- **Dynamic Primitives**:
  - `inject_card`: Renders a clean, eye-friendly temporary interactive card across both TV and Companion (`title`, `prompt`, `word`, `zh`, `options`, `answer_id`, optional local `audio_url`, `allow_dismiss`). Answering or dismissing records `card.tapped`, clears the overlay, and returns seamlessly to the lesson.
  - `speak_hint`: Shows a calm non-blocking hint banner across TV and Companion (`text`, `tone`: `encourage` | `guide` | `praise`, `duration_ms`, optional local `audio_url`).

### 7.5 Agent Control Plane API & Auth Boundary

- **Zero-Barrier Family Routes** (`/tv`, `/c/{code}`, `/static/*`, `/api/catalog*`, `/api/lessons/*`, `/api/rooms*`, `/ws/room/*`, `/api/progress*`, `/healthz`): No token required on LAN so kids and grandparents never face login prompts.
- **Fail-Closed Agent Routes** (`/api/v1/agent/*`): Require `Authorization: Bearer <KIDSTV_AGENT_TOKEN>` verified with `crypto/subtle.ConstantTimeCompare`. When `KIDSTV_AGENT_TOKEN` is unset, all `/api/v1/agent/*` endpoints refuse requests (`503 Service Unavailable`) and never fail open.

| Endpoint | Method | Description |
| :--- | :--- | :--- |
| `/api/v1/agent/rooms/{code}/state` | `GET` | Current room snapshot including `state_version`, `control_mode`, `ai_lease_until`, `injected_card`, and TV `state` |
| `/api/v1/agent/rooms/{code}/events?since=<seq>&limit=<n>&milestones_only=0\|1` | `GET` | Cursor-based `InteractionEvent` query |
| `/api/v1/agent/rooms/{code}/events/stream?since=<seq>&milestones_only=0\|1` | `GET` | Server-Sent Events (SSE) live stream (`milestones_only=1` for token-saving milestone wakeups) |
| `/api/v1/agent/rooms/{code}/commands` | `POST` | Execute `start_lesson`, `set_stage`, `inject_card`, `speak_hint`, `heartbeat`, or `release_control` (supports `expected_version` optimistic lock -> `409` on conflict) |
| `/api/v1/agent/progress/summary` | `GET` | Aggregated learning summary (stars, stickers, completed lessons, card accuracy, avg response latency, speech count) |
| `/api/v1/agent/clips/{clipId}` | `GET` | Authenticated download of locally recorded child speech clips (path-traversal protected) |

### 7.6 Built-In Zero-Dependency MCP Server (`kidstv-server mcp`)

The `kidstv-server` binary includes a pure-Go standard-library MCP server (`JSON-RPC 2.0` over stdio):

| MCP Tool | Purpose |
| :--- | :--- |
| `get_room_state` | Inspect current room phase, lesson, peers, `state_version`, `control_mode`, and lease |
| `list_events` | Fetch structured `InteractionEvent` history by `since_seq` / `limit` / `milestones_only` |
| `start_lesson` | Start a lesson by `lesson_key` or `episode_index` (optional `skip_video`, `expected_version`) |
| `set_stage` | Move TV stage to `browsing`, `activity` (`activity_index`, `book_page`), or `celebration` |
| `inject_card` | Inject a temporary child-friendly interactive card across TV + Companion |
| `speak_hint` | Display a gentle encouragement/guidance banner (+ optional local audio) |
| `release_control` | Immediately hand control back to L1 `autonomous` mode and clear any injected card |
| `get_learning_summary` | Read overall stars, stickers, completed lessons, and recent interaction accuracy/latency |

Example MCP client config (Cindy / Claude Desktop / Codex):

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
