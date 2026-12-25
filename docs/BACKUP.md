# Backup und Wiederherstellung

Für Administratoren. Der Server sichert, prüft und stellt die Datenbank selbst wieder her, ohne `pg_dump`. Damit geht es auch im
Docker-Image, das keine weiteren Werkzeuge enthält.

| Befehl | Zweck |
|---|---|
| `backup [--dir ORDNER] [--keep ANZAHL]` | sichert alle Mandanten nach `ORDNER/talvix-<UTC-Zeit>.tvxbak` (Vorgabe `backups`) |
| `backup-verify DATEI` | prüft eine Datei vollständig, ohne Datenbank |
| `restore DATEI` | stellt in einer **leeren** Datenbank wieder her |

Exit-Code 0 heißt Erfolg, sonst 1 mit einer Meldung im Log.

**Was fehlt im Backup:** `server/.env` mit den Secrets, die Rollen und Passwörter von PostgreSQL, TLS-Zertifikate und der Ordner
`TALVIX_IMPORT_DIR`. [`server/.env` getrennt sichern](INSTALLATION.md#serverenv-sichern).

## Welcher Weg wofür

| | Serverbefehle (`.tvxbak`) | Skripte `backup.*`, `restore.*` (`.dump`) |
|---|---|---|
| Braucht | nur den Server | `pg_dump` und `pg_restore` (in Docker im Container `postgres`) |
| Prüfsummen, Dateien und Audit-Ketten geprüft | ja, beim Sichern und beim Wiederherstellen | nein |
| Ziel beim Wiederherstellen | nur eine leere Datenbank | **überschreibt** die vorhandene |
| Alte Backups löschen | `--keep` | nein |
| Gedacht für | regelmäßige Sicherung, Umzug, Kubernetes | Sicherung vor einem Update (`update.*` ruft es auf), schneller Rückweg |

Die Formate sind nicht austauschbar. Beide enthalten dieselben Daten.

## Rollen

Das Backup liest alle Mandanten und braucht deshalb in `TALVIX_DB_ADMIN_DSN` eine Rolle, die Row-Level Security umgehen darf. Mit
einer anderen Rolle bricht es ab, statt eine leere Datei zu schreiben. In Docker ist das von selbst `postgres`. Sonst genügt eine Rolle,
die nur lesen darf:

```sql
CREATE ROLE talvix_backup LOGIN NOSUPERUSER BYPASSRLS PASSWORD '…';
GRANT pg_read_all_data TO talvix_backup;
```

Der Restore nimmt umgekehrt die normale Server-Rolle aus `TALVIX_DB_DSN` (ohne SUPERUSER und BYPASSRLS). Ihr muss die leere Datenbank
gehören. Sie legt alle Tabellen selbst an, der Server arbeitet danach ohne weitere Rechte. Eigene zusätzliche Rechte (`GRANT` für
Auswertungen) danach neu vergeben.

## Docker

```bash
docker compose --env-file server/.env -f server/docker-compose.yml run --rm backup
```

Das Backup landet im Volume `talvix_backups`, die letzten 14 bleiben erhalten (`TALVIX_BACKUP_KEEP`). Der laufende Betrieb wird nicht
gestört. Vorher muss das Image auf dem aktuellen Stand sein, das ist es nach jeder Installation und jedem Update.

**Ein Volume auf derselben Platte ist noch keine Sicherung.** Entweder in `server/.env` einen Ordner auf einem anderen Gerät eintragen.
Unter Linux muss er der UID des Containers gehören:

```bash
sudo install -d -m 700 -o 65532 -g 65532 /mnt/nas/talvix
# server/.env
TALVIX_BACKUP_TARGET=/mnt/nas/talvix
```

Oder die Dateien aus dem Volume kopieren:

```bash
docker run --rm -v talvix_backups:/von:ro -v "$PWD:/nach" postgres:16-alpine sh -c 'cp /von/*.tvxbak /nach/'
```

`uninstall-docker --delete-data` kann auch das Volume `talvix_backups` löschen, vorher herauskopieren.

### Wiederherstellen

Die alte Datenbank wird umbenannt und bleibt als Rückweg erhalten. In den Befehlen steht `dc` für
`docker compose --env-file server/.env -f server/docker-compose.yml`.

```bash
dc run --rm backup backup-verify /backups/talvix-20260115T021500Z.tvxbak
dc stop server
dc exec postgres psql -U postgres -c 'ALTER DATABASE talvix RENAME TO talvix_alt' -c 'CREATE DATABASE talvix OWNER talvix'
dc run --rm backup restore /backups/talvix-20260115T021500Z.tvxbak
dc start server
```

Prüfen: anmelden, dann `dc exec server /app/server audit-verify`. Erst danach die alte Datenbank löschen:
`dc exec postgres psql -U postgres -c 'DROP DATABASE talvix_alt'`.

## Ohne Docker

Windows, in PowerShell im Ordner `server`:

```powershell
$env:TALVIX_DB_ADMIN_DSN = 'postgres://talvix_backup:…@127.0.0.1:5432/talvix?sslmode=disable'
.\talvix-server.exe backup --dir D:\Backups\talvix --keep 14
```

Linux: `TALVIX_DB_ADMIN_DSN=… ./talvix-server backup --dir /srv/backups/talvix --keep 14`

Zum Wiederherstellen den Server stoppen, die Datenbank wie oben umbenennen und neu anlegen, dann mit `TALVIX_DB_DSN` und
`TALVIX_MIGRATIONS_DIR` (Vorgabe `db/migrations`) `talvix-server restore DATEI` aufrufen.

Unter Linux darf nur der Besitzer die Datei lesen (`0600`). Unter Windows gelten die Rechte des Zielordners: Ihn auf Administratoren und
das ausführende Konto beschränken.

## Zeitplan

TALVIX enthält keinen eigenen Zeitplaner, der Rechner ruft das Backup auf.

**Linux mit Docker**, `crontab -e`. Eine Ausgabe gibt es bei jedem Lauf, für den Alarm zählt der Exit-Code:

```cron
15 2 * * * cd /opt/talvix && docker compose --env-file server/.env -f server/docker-compose.yml run --rm -T backup >> /var/log/talvix-backup.log 2>&1 || logger -p user.err "TALVIX-Backup fehlgeschlagen"
```

**Windows**, einmal als Administrator einrichten. Mit Docker Desktop muss das Konto angemeldet sein, weil Docker sonst nicht läuft:

```powershell
$aufruf = 'compose --env-file server\.env -f server\docker-compose.yml run --rm -T backup'
$aktion = New-ScheduledTaskAction -Execute 'docker.exe' -Argument $aufruf -WorkingDirectory 'C:\talvix'
$zeit = New-ScheduledTaskTrigger -Daily -At 02:15
$regeln = New-ScheduledTaskSettingsSet -StartWhenAvailable
Register-ScheduledTask -TaskName 'TALVIX Backup' -Action $aktion -Trigger $zeit -Settings $regeln
```

Ohne Docker ist `-Execute` der Pfad zu `talvix-server.exe` und `-Argument` `'backup --dir D:\Backups\talvix --keep 14'`. Die Variable
`TALVIX_DB_ADMIN_DSN` dafür als Umgebungsvariable des ausführenden Kontos anlegen, nicht in den Aufruf schreiben. In der
Aufgabenplanung zeigt „Letztes Ergebnis“ den Exit-Code.

**Kubernetes:** Das Helm-Chart enthält einen CronJob, ab Werk aus.

```bash
kubectl create secret generic talvix-backup --from-literal=TALVIX_DB_ADMIN_DSN='postgres://talvix_backup:…@postgres:5432/talvix'
helm upgrade erp server/infra/helm/talvix --reuse-values --set backup.enabled=true
```

Zeitplan, Aufbewahrung und Speicher stehen unter `backup` in `values.yaml`. Bindet die Speicherklasse Volumes erst bei der ersten
Benutzung, `helm` ohne `--wait` aufrufen. Das PVC bleibt nach `helm uninstall` erhalten. Zum Wiederherstellen einen Pod mit demselben
Image, dem PVC, `TALVIX_DB_DSN` und `args: ["restore", "/backups/…"]` starten, während das Deployment auf 0 steht.

**Ausprobieren gehört dazu:** Mindestens einmal im Quartal eine Datei in eine Testdatenbank einspielen.

## Was geprüft wird

- **Sichern:** Alle Tabellen kommen aus einem einzigen Schnappschuss. Neue Tabellen sind automatisch dabei. Danach liest der Befehl
  die ganze Datei gegen, erst dann bekommt sie ihren Namen. Bis dahin heißt sie `….part`. Vorhandene Dateien werden nie überschrieben.
- **Aufbewahrung:** `--keep` löscht nur Dateien, die nach Name und Inhalt von diesem Befehl stammen, und erst nach einem
  erfolgreichen Backup. Mehrere Installationen brauchen eigene Ordner, sonst zählen ihre Dateien gemeinsam.
- **Datei prüfen:** Gesamtprüfsumme, je Tabelle Zeilenzahl und SHA-256, jede gespeicherte Belegdatei gegen ihren eigenen Hash.
- **Wiederherstellen:** erst die ganze Datei, dann das Schema auf dem gesicherten Stand, dann die Daten in einer Transaktion.
  Zeilen, Prüfsummen, Fremdschlüssel, Nummernkreise und Audit-Ketten müssen stimmen, sonst wird nichts übernommen. Zuletzt
  laufen die Migrationen bis zum aktuellen Stand. Nach einem Fehler die Datenbank löschen und neu anlegen.
- **Schon vorher gebrochene Audit-Kette:** Das Backup warnt und hält sie fest, der Restore übernimmt sie unverändert.

## Grenzen

- Die Prüfsummen erkennen Übertragungsfehler, abgeschnittene und unbedacht geänderte Dateien. Wer eine Datei gezielt fälscht, kann sie
  neu berechnen. Schutz davor bietet nur ein Speicherort, an dem Dateien nicht mehr änderbar sind. Die Prüfsumme im Log getrennt
  aufzuheben hilft beim Nachweis.
- **Die Datei ist nicht verschlüsselt.** Sie enthält Passwort-Hashes, TOTP-Geheimnisse und alle Geschäftsdaten. Außer Haus nur auf
  einem verschlüsselten Datenträger oder zum Beispiel mit [age](https://age-encryption.org): `age -r age1… -o x.tvxbak.age x.tvxbak`. Den
  Schlüssel getrennt aufbewahren. Eine eigene Verschlüsselung gibt es bewusst nicht.
- Sitzungen und API-Schlüssel sind enthalten. Was nach dem Backup abgemeldet oder widerrufen wurde, gilt nach dem Restore wieder. Bei
  einem Sicherheitsvorfall danach alle Sitzungen beenden und Schlüssel neu ausstellen.
- Tabellen außerhalb des Schemas `public`, materialisierte Sichten und Large Objects sind nicht enthalten. Tabellen und Sichten
  meldet das Log als Warnung, Large Objects nicht. TALVIX benutzt nichts davon.
- Ein Backup lässt sich nur mit demselben oder einem neueren Stand von TALVIX einspielen. Ältere Datenbanken als Migration 5 zuerst
  mit `migrate` aktualisieren.
- Während des Backups wartet eine Migration, die Tabellen ändert. Updates deshalb nicht in das Zeitfenster legen.
- Ein hart abgebrochener Lauf (Stromausfall) kann eine `….part`-Datei hinterlassen. Sie ist unbrauchbar und darf weg.
- Zwischen zwei Backups gehen bei einem Ausfall die neuen Belege verloren. Wer das nicht hinnehmen kann, richtet in PostgreSQL
  zusätzlich WAL-Archivierung ein.
