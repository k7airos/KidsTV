#!/bin/sh
# Idempotent KidsTV startup script for Synology DSM Task Scheduler (Boot-up).
# Usage:
#   ./start.sh            # Start if not already running (safe for boot-up / watchdog)
#   ./start.sh --restart  # Stop existing process managed by this script and start fresh
#   ./start.sh --stop     # Stop managed process
#   ./start.sh --status   # Print current status

set -eu

DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
BIN="$DIR/kidstv-server"
PID_FILE="$DIR/kidstv.pid"
LOG_FILE="$DIR/kidstv.log"
ENV_FILE="$DIR/.env"
MAX_LOG_BYTES=5242880 # 5 MiB rotation cap (keeps 1 backup -> <= 10 MiB total)

# Load optional protected secrets (e.g. KIDSTV_AGENT_TOKEN) from chmod 600 .env
if [ -f "$ENV_FILE" ]; then
  set -a
  # shellcheck disable=SC1090
  . "$ENV_FILE"
  set +a
fi

# Customize these values for your Synology NAS
export KIDSTV_ADDR="${KIDSTV_ADDR:-:8097}"
export KIDSTV_PUBLIC_URL="${KIDSTV_PUBLIC_URL:-http://<YOUR_NAS_LAN_IP>:8097}"
export KIDSTV_JELLYFIN_URL="${KIDSTV_JELLYFIN_URL:-http://<YOUR_NAS_LAN_IP>:8096}"
export KIDSTV_JELLYFIN_USER="${KIDSTV_JELLYFIN_USER:-<YOUR_KID_JELLYFIN_USER>}"
export KIDSTV_JELLYFIN_PASSWORD="${KIDSTV_JELLYFIN_PASSWORD:-}"
export KIDSTV_MEDIA_ROOT="${KIDSTV_MEDIA_ROOT:-/volume1/kids-english}"
export KIDSTV_JELLYFIN_MEDIA_PREFIX="${KIDSTV_JELLYFIN_MEDIA_PREFIX:-/media/kids-english}"
export KIDSTV_DEMO_DIR="${KIDSTV_DEMO_DIR:-$DIR/demo-lesson}"
export KIDSTV_DATA_DIR="${KIDSTV_DATA_DIR:-$DIR/data}"
export KIDSTV_DEFAULT_ROOM="${KIDSTV_DEFAULT_ROOM:-1001}"

MODE="${1:-start}"

is_pid_kidstv() {
  pid="$1"
  [ -n "$pid" ] || return 1
  kill -0 "$pid" 2>/dev/null || return 1
  cmd="$(ps -p "$pid" -o args= 2>/dev/null || true)"
  case "$cmd" in
    *kidstv-server*) return 0 ;;
    *) return 1 ;;
  esac
}

find_running_pid() {
  if [ -f "$PID_FILE" ]; then
    p="$(cat "$PID_FILE" 2>/dev/null || true)"
    if is_pid_kidstv "$p"; then
      echo "$p"
      return 0
    fi
  fi
  # Fallback scan for this binary path
  ps -ef 2>/dev/null | awk -v bin="$BIN" '$0 ~ bin && $0 !~ /awk/ {print $2; exit}'
}

port_healthy() {
  port="${KIDSTV_ADDR##*:}"
  [ -n "$port" ] || port="8097"
  if command -v curl >/dev/null 2>&1; then
    curl -fsS --max-time 2 "http://127.0.0.1:${port}/healthz" >/dev/null 2>&1
    return $?
  fi
  return 1
}

rotate_log_if_needed() {
  if [ -f "$LOG_FILE" ]; then
    size="$(wc -c < "$LOG_FILE" 2>/dev/null || echo 0)"
    size="$(echo "$size" | tr -d ' ')"
    if [ "${size:-0}" -ge "$MAX_LOG_BYTES" ]; then
      mv -f "$LOG_FILE" "${LOG_FILE}.1" 2>/dev/null || : > "$LOG_FILE"
    fi
  fi
}

stop_managed() {
  pid="$(find_running_pid || true)"
  if [ -n "$pid" ] && is_pid_kidstv "$pid"; then
    kill "$pid" 2>/dev/null || true
    i=0
    while [ "$i" -lt 10 ] && kill -0 "$pid" 2>/dev/null; do
      sleep 1
      i=$((i + 1))
    done
    if kill -0 "$pid" 2>/dev/null; then
      kill -9 "$pid" 2>/dev/null || true
    fi
  fi
  rm -f "$PID_FILE"
}

case "$MODE" in
  --stop|stop)
    stop_managed
    echo "kidstv-server stopped."
    exit 0
    ;;
  --status|status)
    pid="$(find_running_pid || true)"
    if [ -n "$pid" ]; then
      echo "kidstv-server running (pid=$pid)"
      exit 0
    elif port_healthy; then
      echo "kidstv-server responding on ${KIDSTV_ADDR} (externally managed, e.g. Docker)"
      exit 0
    else
      echo "kidstv-server not running"
      exit 1
    fi
    ;;
  --restart|restart)
    stop_managed
    ;;
  start|--start)
    pid="$(find_running_pid || true)"
    if [ -n "$pid" ]; then
      echo "kidstv-server already running (pid=$pid); skipping duplicate start."
      exit 0
    fi
    if port_healthy; then
      echo "KidsTV already healthy on ${KIDSTV_ADDR} (likely Container Manager); skipping duplicate start."
      exit 0
    fi
    ;;
  *)
    echo "Usage: $0 [start|--restart|--stop|--status]" >&2
    exit 2
    ;;
esac

if [ ! -x "$BIN" ]; then
  echo "ERROR: executable binary not found: $BIN" >&2
  exit 1
fi

mkdir -p "$KIDSTV_DATA_DIR"
rotate_log_if_needed

nohup "$BIN" </dev/null >>"$LOG_FILE" 2>&1 &
NEW_PID=$!
echo "$NEW_PID" > "$PID_FILE"
sleep 1

if ! is_pid_kidstv "$NEW_PID"; then
  echo "ERROR: kidstv-server failed to stay running; check $LOG_FILE" >&2
  tail -n 20 "$LOG_FILE" >&2 || true
  exit 1
fi

echo "kidstv-server started (pid=$NEW_PID, addr=$KIDSTV_ADDR)"
