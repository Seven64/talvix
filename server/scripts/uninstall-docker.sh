#!/usr/bin/env bash
# Entfernt die TALVIX-Container und das gebaute Server-Image. Die Daten bleiben erhalten.
#
#   server/scripts/uninstall-docker.sh                 Container entfernen, Datenbank behalten
#   server/scripts/uninstall-docker.sh --delete-data   zusätzlich Datenbank und Zertifikate löschen (mit Rückfrage)
set -euo pipefail
. "$(cd "$(dirname "$0")" && pwd)/install-common.sh"

DELETE=""
case "${1:-}" in
  '') ;;
  --delete-data) DELETE=1 ;;
  *) die "Unbekannter Schalter: $1 (erlaubt: --delete-data)" ;;
esac

cd "$ROOT"
require_docker
TLS=1 # mit Profil tls, sonst bliebe der Proxy stehen
prefer_env_file
VOLUME="$(data_volume)"
if [ -n "$DELETE" ]; then
  echo "ACHTUNG: Löscht die Datenbank (Volume $VOLUME) und die TLS-Zertifikate endgültig."
  echo "Auch Backups im Volume ${VOLUME%_pgdata}_backups gehen verloren, vorher herauskopieren (docs/BACKUP.md)."
  echo "Ein Backup erstellt server/scripts/backup.sh (vorher, bei laufenden Containern)."
  printf 'Zum Löschen den Namen des Volumes eingeben: '
  answer=""; read -r answer || true
  if [ "$answer" != "$VOLUME" ]; then echo "Abgebrochen, nichts geändert."; exit 1; fi
fi
compose down --rmi local ${DELETE:+--volumes} || die "'docker compose down' ist fehlgeschlagen (Meldung oben)."
if [ -n "$DELETE" ]; then
  echo "Container und Daten sind gelöscht. $ENV_FILE enthält noch die Secrets, bei Bedarf selbst löschen."
else
  echo "Container entfernt. Die Daten liegen weiter im Volume $VOLUME, die Secrets in $ENV_FILE."
  echo "Beides zusammen aufbewahren. Erneut installieren: server/scripts/docker-install.sh"
fi
