# shellcheck shell=bash
# Gemeinsame Funktionen für install.sh, docker-install.sh und uninstall-docker.sh.
# Wird mit "." geladen, nicht direkt starten. Läuft auch mit Bash 3.2 (macOS).
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ENV_FILE="$ROOT/.env"

die() { printf 'FEHLER: %s\n' "$*" >&2; exit 1; }

secret() { head -c 24 /dev/urandom | od -An -tx1 | tr -d ' \n'; }

# Liest einen Wert wie Docker Compose: letzter Eintrag zählt, Anführungszeichen
# und Kommentare hinter dem Wert gehören nicht zum Wert.
env_get() {
  [ -f "$ENV_FILE" ] || return 0
  sed -n "s/^[[:space:]]*$1=//p" "$ENV_FILE" | tail -n 1 | tr -d '\r' | sed -E \
    -e "s/^[[:space:]]+//" -e 's/^"(.*)".*$/\1/;t' -e "s/^'(.*)'.*\$/\\1/;t" \
    -e 's/(^|[[:space:]]+)#.*$//' -e 's/[[:space:]]+$//'
}

# Setzt einen Wert; alle anderen Zeilen (auch Kommentare) bleiben unverändert.
env_set() {
  local tmp
  [ -f "$ENV_FILE" ] || (umask 077; : > "$ENV_FILE")
  chmod 600 "$ENV_FILE"
  tmp="$(K="$1" V="$2" awk '
    BEGIN { k = ENVIRON["K"] "="; v = ENVIRON["V"] }
    { line = $0; sub(/^[ \t]+/, "", line) }
    index(line, k) == 1 { print k v; found = 1; next }
    { print }
    END { if (!found) print k v }' "$ENV_FILE")"
  printf '%s\n' "$tmp" > "$ENV_FILE"
}

# Fehlt der Wert oder steht dort noch der Platzhalter aus .env.example?
env_missing() { case "$(env_get "$1")" in ''|CHANGE_ME*) return 0 ;; *) return 1 ;; esac; }

env_default() { [ -n "$(env_get "$1")" ] || env_set "$1" "$2"; }

env_secret() { if env_missing "$1"; then env_set "$1" "$(secret)"; echo "Secret erzeugt: $1"; fi; }

env_keys() { [ ! -f "$ENV_FILE" ] || sed -nE 's/^[[:space:]]*([A-Za-z_][A-Za-z0-9_]*)=.*/\1/p' "$ENV_FILE" | sort -u; }

is_port() { case "$1" in ''|*[!0-9]*) return 1 ;; esac; [ "$1" -ge 1 ] && [ "$1" -le 65535 ]; }

# IPv4-Adresse ohne führende Nullen (die lehnt Docker ab).
is_ipv4() {
  local o='(25[0-5]|2[0-4][0-9]|1[0-9][0-9]|[1-9]?[0-9])'
  local re="^$o(\.$o){3}$"
  [[ "$1" =~ $re ]]
}

port_used() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }

http_ok() {
  if command -v curl >/dev/null 2>&1; then curl -fs --noproxy '*' -m 3 "$1" >/dev/null 2>&1
  else http_proxy="" wget -q -T 3 -t 1 -O - "$1" >/dev/null 2>&1; fi
}

# Wartet, bis der Server samt Datenbank bereit ist (/readyz liefert 200).
wait_ready() { # url sekunden
  local end=$((SECONDS + $2))
  echo "Warte auf $1 (höchstens $2 s) ..."
  while [ "$SECONDS" -lt "$end" ]; do
    http_ok "$1" && return 0
    sleep 1
  done
  return 1
}

summary() { # url [adresse im netz]
  echo ""
  echo "== Fertig =="
  echo "Adresse:    $1"
  [ -z "${2:-}" ] || [ "$2" = "$1" ] || echo "Im Netz:    $2 (unverschlüsselt, siehe ACHTUNG oben)"
  echo "Mandant:    $(env_get TALVIX_BOOTSTRAP_TENANT)"
  echo "Benutzer:   $(env_get TALVIX_BOOTSTRAP_USERNAME)"
  echo "Passwort:   steht in $ENV_FILE, Eintrag TALVIX_BOOTSTRAP_PASSWORD"
  echo "            (gilt für die erste Anlage; ein später geändertes Passwort bleibt gültig)"
  echo "Weiter mit: docs/INSTALLATION.md, Abschnitt Erste Anmeldung"
}

# ---------- Docker ----------

require_docker() {
  local os
  command -v docker >/dev/null 2>&1 || die "Docker ist nicht installiert.
  Linux: https://docs.docker.com/engine/install/ (mit Compose-Plugin)
  macOS: https://docs.docker.com/desktop/setup/install/mac-install/
  Danach dieses Skript erneut ausführen."
  os="$(docker info --format '{{.OSType}}' 2>/dev/null | tr -d '\r')" || os=""
  [ -n "$os" ] || die "Docker ist installiert, aber der Docker-Dienst antwortet nicht.
  Linux: sudo systemctl start docker. Fehlt nur die Berechtigung, den Benutzer in die
         Gruppe docker aufnehmen (sudo usermod -aG docker \$USER) und neu anmelden.
  macOS: Docker Desktop starten und warten, bis es 'Engine running' meldet.
  Prüfen mit: docker info"
  [ "$os" = linux ] || die "Docker läuft nicht mit Linux-Containern, TALVIX braucht sie."
  docker compose version >/dev/null 2>&1 || die "Docker Compose V2 fehlt ('docker compose version' schlägt fehl).
  Linux: Paket docker-compose-plugin installieren. macOS: Docker Desktop aktualisieren."
}

# docker compose mit server/.env und bei gesetztem TLS=1 mit dem Proxy.
compose() {
  local env_arg=""
  [ ! -f "$ENV_FILE" ] || env_arg=".env"
  docker compose ${env_arg:+--env-file "$env_arg"} ${TLS:+--profile tls} "$@"
}

# server/.env hat Vorrang vor gleichnamigen Variablen der Shell, die Compose sonst bevorzugt.
prefer_env_file() { local k; for k in $(env_keys); do unset "$k"; done; }

data_volume() {
  local name
  name="$(compose config 2>/dev/null | tr -d '\r' | sed -nE 's/^name:[[:space:]]*["'\'']?([^"'\'' ]+).*/\1/p' | head -n 1)" || name=""
  [ -n "$name" ] || die "docker-compose.yml lässt sich nicht auswerten. Prüfen mit: docker compose config --quiet"
  echo "${name}_pgdata"
}

volume_exists() { docker volume inspect "$1" >/dev/null 2>&1; }
