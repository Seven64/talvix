#!/usr/bin/env bash
# Datenbank aus einem Backup wiederherstellen (überschreibt die DB!).
# Aufruf: server/scripts/restore.sh backups/talvix-....dump [--force]
# Alles oder nichts: läuft in einer Transaktion. Server vorher stoppen.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
FILE="${1:?Backup-Datei angeben}"
FORCE="${2:-}"
[ -f "$FILE" ] || { echo "Datei nicht gefunden: $FILE" >&2; exit 1; }
if [ "$FORCE" != "--force" ]; then
  read -r -p "DB WIRD ÜBERSCHRIEBEN mit $FILE — fortfahren? (j/N) " answer
  case "$answer" in j|J|y) ;; *) echo "Abgebrochen."; exit 0;; esac
fi
FILE="$(cd "$(dirname "$FILE")" && pwd)/$(basename "$FILE")"
PG_RESTORE="pg_restore --clean --if-exists --exit-on-error --single-transaction"
# Ältere Klartext-Backups (.sql) lassen sich nur in eine leere Datenbank einspielen.
PSQL="psql -v ON_ERROR_STOP=1 --single-transaction -q"

if command -v docker >/dev/null 2>&1; then
  cd "$ROOT"
  COMPOSE=(docker compose); [ -f .env ] && COMPOSE+=(--env-file .env)
  "${COMPOSE[@]}" stop server
  case "$FILE" in
    *.sql) "${COMPOSE[@]}" exec -T postgres sh -c "$PSQL -U \"\$POSTGRES_USER\" -d talvix" < "$FILE" ;;
    *)     "${COMPOSE[@]}" exec -T postgres sh -c "$PG_RESTORE -U \"\$POSTGRES_USER\" -d talvix" < "$FILE" ;;
  esac
  "${COMPOSE[@]}" start server
else
  DSN="${TALVIX_DB_ADMIN_DSN:-}"
  if [ -z "$DSN" ]; then
    set -a; [ -f "$ROOT/.env" ] && . "$ROOT/.env"; set +a
    DSN="${TALVIX_DB_ADMIN_DSN:-${TALVIX_DB_DSN:?TALVIX_DB_DSN nicht gesetzt (server/.env)}}"
  fi
  case "$FILE" in
    *.sql) $PSQL -d "$DSN" -f "$FILE" ;;
    *)     $PG_RESTORE -d "$DSN" "$FILE" ;;
  esac
fi
echo "Restore abgeschlossen. Server neu starten."
