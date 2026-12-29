# Synology DSM Deployment Guide (Zero-Pull Container Manager & Boot-up Script)

KidsTV runs as a single static Go binary (`CGO_ENABLED=0`) alongside Jellyfin on Synology DSM (e.g. DS218+ / x86_64 or arm64). Choose **one** of the two auto-start methods below (do not run both on the same `:8097` port at once).

---

## Option A: Container Manager (Recommended — Zero Internet Pull)

Because `kidstv-server` is a statically linked Go binary, `Dockerfile.scratch` builds from Docker's built-in empty `scratch` layer with **zero external registry pulls**.

### 1. Build the Static Binary on Your Dev Machine

```bash
cd server
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o kidstv-server ./cmd/kidstv
```

### 2. Stage Files on Synology (`/volume1/docker/kidstv/`)

Copy the following files into `/volume1/docker/kidstv/`:
- `kidstv-server` (executable, `chmod +x`)
- `demo-lesson/` (optional copy of `examples/demo-lesson/`)
- `Dockerfile.scratch` (or rename to `Dockerfile`)
- `docker-compose.yml` (copied from `docker-compose.example.yml` with your LAN IP and Jellyfin username filled in)
- Empty writable directory `/volume1/docker/kidstv/data` owned by `1026:100` (matching your `user:` UID:GID)

### 3. Enable in DSM Container Manager (3 Steps)

1. Open **DSM → Container Manager → Project → Create** (`项目 → 新增`).
2. Name it `kidstv`, set Path to `/volume1/docker/kidstv`, and choose **Use existing `docker-compose.yml`**.
3. Click **Next → Build & Start** (`下一步 → 完成`). Container Manager builds `kidstv-server:local` offline from `FROM scratch` and starts it with `restart: unless-stopped`.

> **Tip**: If you previously started `start.sh` manually on `:8097`, run `/path/to/start.sh --stop` first so the container can bind `:8097`.

---

## Option B: DSM Task Scheduler Boot-up (No Docker Required)

If you prefer running the bare binary directly without Container Manager:

1. Copy `kidstv-server`, `demo-lesson/`, and `start.example.sh` (renamed to `start.sh`, `chmod +x`, with your LAN IP / Jellyfin user configured) to e.g. `/volume1/homes/<user>/kidstv/`.
2. Open **DSM → Control Panel → Task Scheduler → Create → Triggered Task → User-defined script** (`控制面板 → 任务计划 → 新增 → 触发的任务 → 用户定义的脚本`).
3. Set Event to **Boot-up** (`开机`), User to your NAS user (e.g. `<user>`), and under **Task Settings → Run command** paste:
   ```sh
   /volume1/homes/<user>/kidstv/start.sh
   ```
   Save and optionally click **Run** to verify immediately.

`start.sh` is idempotent (prevents duplicate instances and skips if `:8097` is already healthy), auto-creates `data/`, and rotates `kidstv.log` at 5 MiB.
