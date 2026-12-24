#!/usr/bin/env bash
# Demo-Seed (NUR Dev, idempotent): Rollen per SQL, Demo-Benutzer per REST.
# Voraussetzungen: Server läuft, Bootstrap ausgeführt (server/.env).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
set -a; . "$ROOT/.env"; set +a

# Seeds schreiben mandantenübergreifend: Rolle mit SUPERUSER/BYPASSRLS nötig
DSN="${TALVIX_DB_ADMIN_DSN:-$TALVIX_DB_DSN}"
PSQL="${PSQL:-psql}"
if command -v docker >/dev/null 2>&1; then
  PSQL() { (cd "$ROOT" && docker compose exec -T postgres psql -U postgres -d talvix "$@"); }
else
  PSQL() { "$PSQL" -d "$DSN" "$@"; }
fi

echo "[seed] Berechtigungen FULL_ACCESS ..."
PSQL -v ON_ERROR_STOP=1 -q < "$ROOT/db/seeds/00001_permissions.sql"
echo "[seed] Demo-Rollen/Dictionary ..."
PSQL -v ON_ERROR_STOP=1 -q < "$ROOT/scripts/seed-demo.sql"

echo "[seed] Login als Bootstrap-Admin …"
LOGIN=$(curl -s -X POST http://localhost:8080/api/v1/auth/login -H 'Content-Type: application/json' \
  -d "{\"tenant\":\"$TALVIX_BOOTSTRAP_TENANT\",\"username\":\"$TALVIX_BOOTSTRAP_USERNAME\",\"password\":\"$TALVIX_BOOTSTRAP_PASSWORD\"}")
TOKEN=$(echo "$LOGIN" | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')
[ -n "$TOKEN" ] || { echo "Login fehlgeschlagen: $LOGIN" >&2; exit 1; }

create_user() { # username password roles-csv
  local resp
  resp=$(curl -s -X POST http://localhost:8080/api/v1/admin/users -H "Authorization: Bearer $TOKEN" \
    -H 'Content-Type: application/json' \
    -d "{\"username\":\"$1\",\"password\":\"$2\",\"roles\":[\"$(echo "$3" | sed 's/,/","/g')\"]}")
  if echo "$resp" | grep -q '"id"'; then
    echo "[seed] Benutzer erstellt: $1 ($3)"
  else
    # Idempotenz: Login-Check
    if curl -s -X POST http://localhost:8080/api/v1/auth/login -H 'Content-Type: application/json' \
        -d "{\"tenant\":\"$TALVIX_BOOTSTRAP_TENANT\",\"username\":\"$1\",\"password\":\"$2\"}" | grep -q '"token"'; then
      echo "[seed] Benutzer existiert bereits (Login ok): $1"
    else
      echo "[seed] WARNUNG: Benutzer $1 weder angelegt noch Login möglich" >&2
    fi
  fi
}

create_user demo "${TALVIX_DEMO_CLERK_PASSWORD:-demo-clerk-2026}" "CASE_WORKER"
create_user viewer "${TALVIX_DEMO_VIEWER_PASSWORD:-viewer-demo-2026}" "VIEWER"
create_user manager "${TALVIX_DEMO_MANAGER_PASSWORD:-manager-demo-2026}" "FULL_ACCESS"

# Demo-Connector (CSV inline, Dry-Run wird im Admin-Handbuch beschrieben)
curl -s -X POST http://localhost:8080/api/v1/admin/connectors -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"connector_id":"file_csv","name":"demo-csv","config":{"content":"id;name\n1;Alpha\n2;Beta","delimiter":";"},"mapping":{},"schedule_interval_minutes":0,"enabled":true}' >/dev/null || true
echo "[seed] Demo-Connector 'demo-csv' angelegt (falls nicht vorhanden)."
echo "[seed] fertig. Beispiel-Systemliste: server/scripts/demo-systems.json (Import im Verbindungsdialog)."
