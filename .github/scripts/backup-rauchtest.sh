#!/usr/bin/env bash
# Backup, Prüfung und Restore gegen die laufende Compose-Installation (server/.env).
# Nur für die CI: benennt die Datenbank um und legt eine neue an.
set -euo pipefail
cd "$(dirname "$0")/../.."
compose() { docker compose --env-file server/.env -f server/docker-compose.yml "$@" </dev/null; }
sql() { compose exec -T postgres psql -v ON_ERROR_STOP=1 -U postgres -Atq "$@"; }
backup() { compose run --rm -T "$@"; }
in_volume() { docker run --rm --entrypoint sh -v talvix_backups:/b postgres:16-alpine -c "$1"; }
fail() { echo "::error::$*"; exit 1; }
counts='SELECT (SELECT count(*) FROM tenant), (SELECT count(*) FROM user_account), (SELECT count(*) FROM role_perm), (SELECT count(*) FROM audit_log)'

echo "== Backup mit der Vorgabe des Dienstes"
backup backup
file="$(in_volume 'cd /b && ls *.tvxbak')"
[ "$(in_volume "stat -c '%a %u' /b/$file")" = "600 65532" ] || fail "Rechte des Backups: $(in_volume "stat -c '%a %u' /b/$file")"
backup backup backup-verify "/backups/$file"

echo "== Backup mit der Rolle aus docs/BACKUP.md (kein Superuser)"
pw="$(openssl rand -hex 16)"; echo "::add-mask::$pw"
sql -d talvix -c "CREATE ROLE talvix_backup LOGIN NOSUPERUSER BYPASSRLS PASSWORD '$pw'" -c 'GRANT pg_read_all_data TO talvix_backup'
backup -e TALVIX_DB_ADMIN_DSN="postgres://talvix_backup:$pw@postgres:5432/talvix?sslmode=disable" backup backup --dir /backups/rolle
in_volume 'ls /b/rolle/*.tvxbak'

echo "== Die Server-Rolle darf kein leeres Backup erzeugen"
if backup -e TALVIX_DB_ADMIN_DSN= backup backup --dir /backups/leer; then fail "Backup ohne passende Rolle lief durch"; fi

echo "== Verändertes Archiv und belegte Datenbank werden abgelehnt"
in_volume "cp -p /b/$file /b/kaputt.tvxbak && printf XXXX | dd of=/b/kaputt.tvxbak bs=1 seek=2000 conv=notrunc 2>/dev/null"
if backup backup backup-verify /backups/kaputt.tvxbak; then fail "verändertes Archiv nicht erkannt"; fi
if backup backup restore "/backups/$file"; then fail "Restore in eine belegte Datenbank lief durch"; fi

echo "== Restore in eine neue Datenbank"
before="$(sql -d talvix -c "$counts")"
compose stop server
sql -d postgres -c 'ALTER DATABASE talvix RENAME TO talvix_alt' -c 'CREATE DATABASE talvix OWNER talvix'
backup backup restore "/backups/$file"
after="$(sql -d talvix -c "$counts")"
[ "$before" = "$after" ] || fail "vorher $before, nachher $after"
compose start server
for _ in $(seq 60); do curl -sf -o /dev/null http://127.0.0.1:18080/readyz && break; sleep 1; done
curl -sf -o /dev/null http://127.0.0.1:18080/readyz || fail "Server startet nach dem Restore nicht"
compose exec -T server /app/server audit-verify
echo "Backup und Restore: ok ($after)"
