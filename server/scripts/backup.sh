#!/usr/bin/env bash
# Datenbank-Backup (pg_dump, Custom-Format) nach backups/talvix-YYYYMMDD-HHMMSS.dump
# Braucht eine Rolle, die RLS umgehen darf (Docker: postgres; sonst TALVIX_DB_ADMIN_DSN).
set -euo pipefail
umask 077 # Dump enthält Passwort-Hashes und TOTP-Secrets
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="${1:-$ROOT/backups}"
mkdir -p "$OUT"
FILE="$OUT/talvix-$(date +%Y%m%d-%H%M%S).dump"
TMP="$FILE.part"
trap 'rm -f "$TMP"' EXIT

if command -v docker >/dev/null 2>&1; then
  cd "$ROOT"
  docker compose exec -T postgres sh -c 'pg_dump -U "$POSTGRES_USER" -Fc talvix' > "$TMP"
else
  DSN="${TALVIX_DB_ADMIN_DSN:-}"
  if [ -z "$DSN" ]; then
    set -a; [ -f "$ROOT/.env" ] && . "$ROOT/.env"; set +a
    DSN="${TALVIX_DB_ADMIN_DSN:-${TALVIX_DB_DSN:?TALVIX_DB_DSN nicht gesetzt (server/.env)}}"
  fi
  pg_dump -Fc -f "$TMP" "$DSN" || {
    echo "Backup fehlgeschlagen. Bei 'row-level security': TALVIX_DB_ADMIN_DSN setzen (s. docs/RUNBOOK.md)." >&2; exit 1; }
fi
mv "$TMP" "$FILE" # erst nach Erfolg unter dem endgültigen Namen sichtbar
echo "Backup erstellt: $FILE"
echo "Hinweis: server/.env separat sichern (Secrets sind nicht im Backup enthalten)."
