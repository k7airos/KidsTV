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
