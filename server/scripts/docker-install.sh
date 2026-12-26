#!/usr/bin/env bash
# Installiert den TALVIX-Server mit Docker Compose (Linux/macOS).
# Wiederholbar: vorhandene Secrets und Daten bleiben erhalten. Installiert Docker nicht selbst.
set -euo pipefail
. "$(cd "$(dirname "$0")" && pwd)/install-common.sh"

usage() {
  cat <<'EOF'
Aufruf: server/scripts/docker-install.sh [Schalter]
  --port N        Port des Servers auf diesem Rechner (Standard 8080)
  --lan           im ganzen Netz erreichbar, unverschlüsselt (Kurzform für --bind 0.0.0.0)
  --bind ADRESSE  IPv4-Adresse, auf der der Server lauscht (Standard 127.0.0.1, nur dieser
                  Rechner). Wird in server/.env gemerkt, zurück mit --bind 127.0.0.1
  --domain NAME   zusätzlich HTTPS über Caddy, z. B. erp.firma.de (Ports 80 und 443)
  --check         nur prüfen, nichts ändern
  --no-start      prüfen und server/.env anlegen, nicht starten
  --timeout N     Wartezeit auf den Server in Sekunden (Standard 180)
EOF
}

PORT="" BIND="" LAN="" DOMAIN="" CHECK="" NO_START="" TIMEOUT=180
while [ $# -gt 0 ]; do
  case "$1" in
    --port|--bind|--domain|--timeout)
      [ -n "${2:-}" ] || die "$1 braucht einen Wert."
      case "$1" in --port) PORT="$2" ;; --bind) BIND="$2" ;; --domain) DOMAIN="$2" ;; --timeout) TIMEOUT="$2" ;; esac
      shift ;;
    --lan) LAN=1 ;;
    --check) CHECK=1 ;;
    --no-start) NO_START=1 ;;
    -h|--help) usage; exit 0 ;;
    *) usage >&2; die "Unbekannter Schalter: $1" ;;
  esac
  shift
done
case "$TIMEOUT" in ''|0|*[!0-9]*) die "--timeout: Zahl größer 0 erwartet, war '$TIMEOUT'." ;; esac
if [ -n "$LAN" ]; then
  [ "${BIND:-0.0.0.0}" = 0.0.0.0 ] || die "--lan bedeutet --bind 0.0.0.0 und passt nicht zu --bind $BIND. Nur einen der Schalter angeben."
  BIND=0.0.0.0
fi

OLD_VOLUME_HINT="Das vorhandene Datenbank-Volume stammt von einem alten Stand: Die Rolle talvix ist dort
  Superuser und umgeht die Mandantentrennung. Der Server startet damit nicht.
  Die Daten sind unverändert. Umstellung: docs/RUNBOOK.md, Abschnitt 3 (Datenbankrolle)."

# Gibt ok, superuser oder unbekannt aus (Datenbank antwortet nicht).
role_state() {
  local r
  r="$(compose exec -T postgres psql -U talvix -d talvix -tAc \
    "SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname='talvix'" 2>/dev/null </dev/null | tr -d '\r ')" || r=""
  case "$r" in t) echo superuser ;; f) echo ok ;; *) echo unbekannt ;; esac
}

cd "$ROOT"
echo "== TALVIX: Installation mit Docker =="
require_docker
command -v curl >/dev/null 2>&1 || command -v wget >/dev/null 2>&1 || die "curl oder wget wird gebraucht, bitte eines installieren."
echo "Docker und Docker Compose: bereit"

[ -n "$PORT" ] || PORT="$(env_get TALVIX_PORT)"
[ -n "$PORT" ] || PORT=8080
if [ -z "$DOMAIN" ]; then
  DOMAIN="$(env_get TALVIX_DOMAIN)"
  [ "$DOMAIN" != localhost ] || DOMAIN=""
fi
DB_PORT="$(env_get TALVIX_DB_PORT)"; DB_PORT="${DB_PORT:-5432}"
REDIS_PORT="$(env_get TALVIX_REDIS_PORT)"; REDIS_PORT="${REDIS_PORT:-6379}"
for p in "$PORT" "$DB_PORT" "$REDIS_PORT"; do is_port "$p" || die "Ungültiger Port: '$p' (erlaubt: 1 bis 65535)."; done
if [ -n "$DOMAIN" ] && ! printf '%s' "$DOMAIN" | grep -qE '^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$'; then
  die "Ungültige Domain '$DOMAIN'. Nur den Namen angeben, zum Beispiel erp.firma.de (ohne https://)."
fi
TLS="${DOMAIN:+1}"
prefer_env_file
# Reihenfolge: Schalter, server/.env, Variable der Shell, Standard
SAVE_BIND="${BIND:+1}"
[ -n "$BIND" ] || BIND="$(env_get TALVIX_BIND)"
[ -n "$BIND" ] || BIND="${TALVIX_BIND:-127.0.0.1}"
is_ipv4 "$BIND" || die "Ungültige Adresse '$BIND' (--bind oder TALVIX_BIND). Erwartet wird eine IPv4-Adresse,
  zum Beispiel 0.0.0.0, 192.168.1.50 oder 127.0.0.1 (nicht localhost)."
URL="http://$BIND:$PORT" READY_HOST="$BIND" NET_URL=""
case "$BIND" in
  127.0.0.1) URL="http://localhost:$PORT" ;;
  127.*) ;;
  0.0.0.0) URL="http://localhost:$PORT" READY_HOST=127.0.0.1 NET_URL="http://<IP dieses Rechners>:$PORT" ;;
  *) NET_URL="$URL" ;;
esac
VOLUME="$(data_volume)"
VOLUME_EXISTS=""; ! volume_exists "$VOLUME" || VOLUME_EXISTS=1

PROBLEMS=0
problem() { printf 'FEHLER: %s\n' "$1" >&2; PROBLEMS=$((PROBLEMS + 1)); }

# Ein vorhandenes Volume behält das Passwort, mit dem es angelegt wurde.
if env_missing POSTGRES_PASSWORD; then
  [ -z "$VOLUME_EXISTS" ] || problem "Das Volume $VOLUME enthält schon eine Datenbank, aber in server/.env fehlt POSTGRES_PASSWORD.
  Das bisherige Passwort dort eintragen (ohne server/.env gestartet war es: talvix)."
else
  case "$(env_get POSTGRES_PASSWORD)" in
    *[!A-Za-z0-9._~-]*) problem "POSTGRES_PASSWORD darf nur Buchstaben, Ziffern und . _ ~ - enthalten (es ist Teil einer Verbindungsadresse)." ;;
  esac
fi

# Belegt ist in Ordnung, wenn der eigene Container dort schon lauscht.
check_port() { # dienst containerport hostport hinweis
  port_used "$3" || return 0
  case "$(compose port "$1" "$2" 2>/dev/null | tr -d '\r')" in *":$3") return 0 ;; esac
  problem "Port $3 ($1) ist belegt: $4"
}
check_port server 8080 "$PORT" "anderen Port wählen: --port 9090"
check_port postgres 5432 "$DB_PORT" "anderen Port in server/.env eintragen: TALVIX_DB_PORT=15432"
check_port redis 6379 "$REDIS_PORT" "anderen Port in server/.env eintragen: TALVIX_REDIS_PORT=16379"
if [ -n "$DOMAIN" ]; then
  for p in 80 443; do check_port proxy "$p" "$p" "für HTTPS muss Port $p frei sein, das andere Programm beenden"; done
fi

# Läuft die Datenbank schon, lässt sich die Rolle ohne Eingriff prüfen.
ROLE=ok
[ -z "$VOLUME_EXISTS" ] || ROLE="$(role_state)"
[ "$ROLE" != superuser ] || problem "$OLD_VOLUME_HINT"
[ "$PROBLEMS" = 0 ] || exit 1

echo "Ports: frei oder von TALVIX selbst belegt (Server: $BIND:$PORT)"
if [ -n "$VOLUME_EXISTS" ]; then echo "Datenbank-Volume: $VOLUME vorhanden, Daten bleiben erhalten"
else echo "Datenbank-Volume: $VOLUME wird neu angelegt"; fi
if [ -n "$NET_URL" ]; then
  cat <<EOF
ACHTUNG: Der Server ist damit im Netz erreichbar ($BIND:$PORT), und zwar unverschlüsselt (HTTP).
  - Passwörter und Daten sind im Netz im Klartext lesbar: nur im eigenen, vertrauenswürdigen Netz nutzen.
  - Nie ins Internet: keine Portweiterleitung, kein Rechner mit öffentlicher IP.
    Von Docker veröffentlichte Ports umgehen die Firewall ufw.
  - Die Desktop-App erlaubt http nur zu localhost. Von anderen Rechnern aus den Browser nutzen.
  - Verschlüsselt: --bind 127.0.0.1 --domain <IP dieses Rechners>, oder ein SSH-Tunnel.
  - Zurück auf nur diesen Rechner: --bind 127.0.0.1
EOF
fi
if [ -n "$CHECK" ]; then
  [ "$ROLE" != unbekannt ] || echo "Hinweis: Die Datenbank läuft nicht. Ihre Rolle wird erst bei der Installation geprüft."
  echo "Prüfung bestanden, nichts geändert."
  exit 0
fi

for key in POSTGRES_PASSWORD TALVIX_MFA_SECRET TALVIX_BOOTSTRAP_PASSWORD; do env_secret "$key"; done
env_default TALVIX_BOOTSTRAP_TENANT DEMO
env_default TALVIX_BOOTSTRAP_USERNAME admin
[ "$(env_get TALVIX_PORT)" = "$PORT" ] || env_set TALVIX_PORT "$PORT"
[ -z "$SAVE_BIND" ] || [ "$(env_get TALVIX_BIND)" = "$BIND" ] || env_set TALVIX_BIND "$BIND"
[ -z "$DOMAIN$NET_URL" ] || env_secret TALVIX_METRICS_TOKEN # /metrics wäre sonst im Netz offen
if [ -n "$DOMAIN" ]; then
  [ "$(env_get TALVIX_DOMAIN)" = "$DOMAIN" ] || env_set TALVIX_DOMAIN "$DOMAIN"
  # Netz der Compose-Container, sonst zählt das Rate-Limit alle Clients als eine Adresse
  env_default TALVIX_TRUSTED_PROXIES 172.16.0.0/12
fi
prefer_env_file
echo "Konfiguration: $ENV_FILE"
if [ -n "$NO_START" ]; then echo "Vorbereitet, nicht gestartet (--no-start)."; exit 0; fi

if [ "$ROLE" = unbekannt ]; then
  echo "Prüfe die Datenbankrolle im vorhandenen Volume ..."
  compose up -d postgres || die "Der Datenbank-Container startet nicht (Meldung oben)."
  end=$((SECONDS + TIMEOUT))
  while ROLE="$(role_state)"; [ "$ROLE" = unbekannt ] && [ "$SECONDS" -lt "$end" ]; do sleep 1; done
  if [ "$ROLE" != ok ]; then
    compose stop postgres >/dev/null 2>&1 || true
    [ "$ROLE" != superuser ] || die "$OLD_VOLUME_HINT"
    die "Die Datenbank im Volume $VOLUME antwortet nicht. Protokoll: docker compose -f server/docker-compose.yml logs postgres"
  fi
fi

echo "Baue und starte die Container (beim ersten Mal mehrere Minuten) ..."
compose up --build -d || die "'docker compose up' ist fehlgeschlagen (Meldung oben)."

if ! wait_ready "http://$READY_HOST:$PORT/readyz" "$TIMEOUT"; then
  echo "--- Letzte Meldungen des Servers ---"
  compose logs --tail 30 server || true
  die "Der Server war nach $TIMEOUT s nicht bereit. Die Container laufen weiter.
  Ursache suchen: docs/RUNBOOK.md, Abschnitt 2. Danach dieses Skript erneut ausführen."
fi

echo "Lege Mandant und ersten Benutzer an ..."
# Nur den Namen der Variablen übergeben: Das Passwort steht so in keiner Befehlszeile.
TALVIX_BOOTSTRAP_TENANT="$(env_get TALVIX_BOOTSTRAP_TENANT)"
TALVIX_BOOTSTRAP_USERNAME="$(env_get TALVIX_BOOTSTRAP_USERNAME)"
TALVIX_BOOTSTRAP_PASSWORD="$(env_get TALVIX_BOOTSTRAP_PASSWORD)"
export TALVIX_BOOTSTRAP_TENANT TALVIX_BOOTSTRAP_USERNAME TALVIX_BOOTSTRAP_PASSWORD
compose exec -T -e TALVIX_BOOTSTRAP_TENANT -e TALVIX_BOOTSTRAP_USERNAME -e TALVIX_BOOTSTRAP_PASSWORD \
  server /app/server bootstrap </dev/null || die "Anlegen des ersten Benutzers fehlgeschlagen (Meldung oben)."

if [ -n "$DOMAIN" ]; then URL="https://$DOMAIN"; fi
summary "$URL" "$NET_URL"
if [ -n "$DOMAIN" ]; then
  echo "Geräte:     http://$DOMAIN/zertifikat/ (nur nötig ohne öffentliche Domain: Zertifikat einmal installieren)"
fi
