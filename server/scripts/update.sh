#!/usr/bin/env bash
# Talvix-Update: Backup, neu bauen, Server neu starten (Migrationen laufen beim Start).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
[ "${SKIP_BACKUP:-0}" = "1" ] || "$ROOT/scripts/backup.sh"

if command -v docker >/dev/null 2>&1; then
  cd "$ROOT"
  # Ohne --env-file startet der Server mit dem Standardpasswort und ohne MFA-Secret.
  COMPOSE=(docker compose); [ -f .env ] && COMPOSE+=(--env-file .env)
  "${COMPOSE[@]}" build server
  "${COMPOSE[@]}" up -d server
  echo "Docker-Update abgeschlossen."
elif command -v go >/dev/null 2>&1; then
  cd "$ROOT"
  # Erst bauen: schlägt der Build fehl, läuft der alte Server weiter.
  go build -o talvix-server.new ./cmd/server
  PID_FILE="${TMPDIR:-/tmp}/sapops-server.pid"
  if [ -f "$PID_FILE" ]; then
    PID="$(cat "$PID_FILE")"
    if ps -p "$PID" -o comm= 2>/dev/null | grep -q talvix-server; then
      kill "$PID"
      for _ in $(seq 40); do kill -0 "$PID" 2>/dev/null || break; sleep 0.5; done
    fi
  fi
  mv talvix-server.new talvix-server
  set -a; [ -f .env ] && . .env; set +a
  nohup ./talvix-server serve >server-dev.log 2>server-dev.err.log &
  echo "$!" > "$PID_FILE"
  echo "Server neu gestartet (PID $!)."
else
  echo "Weder Docker noch Go gefunden." >&2; exit 1
fi
