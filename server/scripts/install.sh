#!/usr/bin/env bash
# TALVIX-Installation (Linux/macOS). Mit Docker übernimmt docker-install.sh (alle Schalter
# dort, siehe --help), sonst wird der Server mit Go gebaut und lokal gestartet
# (PostgreSQL muss laufen). Wiederholbar: vorhandene Werte in server/.env bleiben erhalten.
#
#   --no-docker als erster Schalter: Weg ohne Docker, auch wenn Docker installiert ist.
#   Ohne Docker gelten --port, --check, --no-start und --timeout.
set -euo pipefail
DIR="$(cd "$(dirname "$0")" && pwd)"
if [ "${1:-}" = --no-docker ]; then shift
elif command -v docker >/dev/null 2>&1; then exec bash "$DIR/docker-install.sh" "$@"
fi
. "$DIR/install-common.sh"

PORT="" CHECK="" NO_START="" TIMEOUT=180
while [ $# -gt 0 ]; do
  case "$1" in
    --port) PORT="${2:-}"; is_port "$PORT" || die "--port: Zahl von 1 bis 65535 erwartet."; shift ;;
    --timeout) TIMEOUT="${2:-}"; case "$TIMEOUT" in ''|0|*[!0-9]*) die "--timeout: Zahl größer 0 erwartet." ;; esac; shift ;;
    --check) CHECK=1 ;;
    --no-start) NO_START=1 ;;
    --lan|--bind) die "$1 gibt es nur mit Docker. Ohne Docker legt TALVIX_HTTP_ADDR in server/.env die Adresse fest." ;;
    --domain) die "--domain gibt es nur mit Docker. Ohne Docker einen eigenen TLS-Proxy vorschalten." ;;
    *) die "Unbekannter Schalter: $1" ;;
  esac
  shift
done

echo "== TALVIX: Installation ohne Docker =="
command -v go >/dev/null 2>&1 || die "Weder Docker noch Go gefunden. Eines davon installieren: docs/INSTALLATION.md, Voraussetzungen."
ADDR="$(env_get TALVIX_HTTP_ADDR)"
[ -z "$PORT" ] || ADDR=":$PORT"
ADDR="${ADDR:-:8080}"
PORT="${ADDR##*:}"
DSN_HINT="In server/.env fehlt TALVIX_DB_DSN mit der Adresse der PostgreSQL-Datenbank.
  Anleitung: docs/INSTALLATION.md, Weg B."
DSN_MISSING=""
case "$(env_get TALVIX_DB_DSN)" in ''|*CHANGE_ME*|*@postgres:*) DSN_MISSING=1 ;; esac
if [ -z "$NO_START" ]; then
  [ -z "$DSN_MISSING" ] || die "$DSN_HINT"
  ! port_used "$PORT" || die "Port $PORT ist belegt. Laufenden Server beenden oder --port angeben."
fi
if [ -n "$CHECK" ]; then echo "Prüfung bestanden, nichts geändert."; exit 0; fi

env_secret TALVIX_MFA_SECRET
env_secret TALVIX_BOOTSTRAP_PASSWORD
env_set TALVIX_HTTP_ADDR "$ADDR"
env_default TALVIX_LOG_LEVEL info
env_default TALVIX_BOOTSTRAP_TENANT DEMO
env_default TALVIX_BOOTSTRAP_USERNAME admin
env_default TALVIX_SESSION_TTL 8h
env_default TALVIX_BCRYPT_COST 12
env_default TALVIX_PASSWORD_MIN_LENGTH 8
# /app/... stammt aus einer früheren Docker-Installation
case "$(env_get TALVIX_MIGRATIONS_DIR)" in ''|/app/*) env_set TALVIX_MIGRATIONS_DIR db/migrations ;; esac
echo "Konfiguration: $ENV_FILE"
if [ -n "$NO_START" ]; then
  [ -z "$DSN_MISSING" ] || echo "Hinweis: $DSN_HINT"
  echo "Vorbereitet, nicht gestartet (--no-start)."
  exit 0
fi

for key in $(env_keys); do export "$key=$(env_get "$key")"; done
cd "$ROOT"
echo "Baue den Server ..."
go build -o talvix-server ./cmd/server
echo "Lege Tabellen, Mandant und ersten Benutzer an ..."
./talvix-server bootstrap
nohup ./talvix-server serve >server-dev.log 2>server-dev.err.log &
PID=$!
echo "$PID" > "${TMPDIR:-/tmp}/sapops-server.pid" # von update.sh gelesen
echo "Server läuft im Hintergrund, Prozess $PID (Stopp: kill $PID)"
wait_ready "http://127.0.0.1:$PORT/readyz" "$TIMEOUT" ||
  die "Der Server war nach $TIMEOUT s nicht bereit. Protokoll: server/server-dev.err.log"
summary "http://localhost:$PORT"
