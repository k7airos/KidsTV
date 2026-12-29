# KidsTV NSGo Cross-Platform Client (`clients/nsgo-app/`)

Cross-platform native client built with [NSGo](https://github.com/nsgo-dev/nsgo) (Apache-2.0), targeting **macOS (`arm64`)**, **iOS / iPadOS**, **Android (`arm64-v8a`)**, and **Web** against the exact same `:8097` KidsTV Companion Engine REST & WebSocket protocol.

> **Why two clients?** Upstream `nsgo` currently restricts Android packaging to 64-bit `arm64-v8a` / `x86_64` (skipping 32-bit `armeabi-v7a`). Living-room smart TVs running 32-bit Android TV userland use [`clients/android-tv/`](../android-tv/), while phones, iPads, Macs, Web, and 64-bit Android devices share this NSGo codebase.

## Requirements

- **Go 1.27.5+** (or `GOTOOLCHAIN=auto` with Go 1.22+)
- Optional `nsgo` CLI (`brew install nsgo-dev/tap/nsgo`) for multi-platform bundling

## Development & Verification

```bash
cd clients/nsgo-app
GOTOOLCHAIN=auto go mod tidy
GOTOOLCHAIN=auto go test ./...
GOTOOLCHAIN=auto go build ./...

# Run against a local or LAN KidsTV Companion Engine
KIDSTV_SERVER_URL="http://<your-lan-host>:8097" KIDSTV_ROOM="1001" nsgo dev
```
