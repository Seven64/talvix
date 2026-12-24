# Installationshandbuch

**Stand:** 2026-12-25. Für Administratoren, auch ohne Vorkenntnisse in Docker oder PostgreSQL.
Betrieb und Fehlersuche: [RUNBOOK.md](RUNBOOK.md) · [Bekannte Grenzen](#bekannte-grenzen)

TALVIX besteht aus zwei Teilen:

- **Server** mit PostgreSQL-Datenbank. Er wird einmal installiert, [mit Docker](#weg-a-server-mit-docker) oder
  [ohne Docker](#weg-b-server-ohne-docker).
- **Oberfläche**: entweder die **Desktop-App** für Windows, auf jedem Arbeitsplatz installiert, oder der
  [Browser](#im-browser-öffnen) ohne Installation.

> Vor dem produktiven Einsatz auf einem Testrechner ausprobieren. Welche Wege noch nicht erprobt sind, steht unter
> [Bekannte Grenzen](#bekannte-grenzen).

## Voraussetzungen

| Für | Nötig |
|---|---|
| Weg A | Docker mit Compose V2. Windows und macOS: [Docker Desktop](https://docs.docker.com/desktop/). Linux: [Docker Engine](https://docs.docker.com/engine/install/) mit Compose-Plugin und `curl` oder `wget` |
| Weg B | [Go](https://go.dev/dl/) 1.26 oder neuer, PostgreSQL (die Docker-Installation nutzt Version 16) |
| Desktop-App | Windows 64 Bit |
| Alle | Projektordner auf dem Server, Internetzugang beim Bauen, für Weg A etwa 20 GB Speicherplatz (Empfehlung) |

Freie Ports auf dem Server:

| Port | Wofür | Ändern |
|---|---|---|
| 8080 | TALVIX-Server | Schalter `-Port` / `--port` |
| 5432 | PostgreSQL (nur Docker) | `TALVIX_DB_PORT` in `server/.env` |
| 6379 | Redis (nur Docker) | `TALVIX_REDIS_PORT` in `server/.env` |
| 80, 443 | HTTPS, nur mit `-Domain` / `--domain` | nicht änderbar |

Alle Befehle unten im Projektordner ausführen. Unter Windows eine PowerShell öffnen und die Skripte so starten,
falls Windows die Ausführung sonst ablehnt:

```powershell
powershell -ExecutionPolicy Bypass -File server\scripts\docker-install.ps1
```

## Weg A: Server mit Docker

1. Docker starten. `docker info` muss ohne Fehler antworten. Linux: Meldet es `permission denied`, einmal
   `sudo usermod -aG docker $USER` ausführen, ganz abmelden und neu anmelden.
2. Nur prüfen, ohne etwas zu ändern:

   ```powershell
   server\scripts\docker-install.ps1 -Check          # Windows
   ```
   ```sh
   bash server/scripts/docker-install.sh --check     # Linux/macOS
   ```

3. Installieren: denselben Befehl ohne `-Check` / `--check` ausführen. Der erste Lauf dauert mehrere Minuten.

Das Skript legt `server/.env` mit zufälligen Passwörtern an, baut und startet die Container, wartet auf den Server
und legt Mandant und ersten Benutzer an. Am Ende stehen dort Adresse, Mandant und Benutzer. Das Passwort zeigt es
nicht an: Es steht in `server/.env` im Eintrag `TALVIX_BOOTSTRAP_PASSWORD`.

Das Skript lässt sich gefahrlos wiederholen. Vorhandene Passwörter und Daten bleiben erhalten.

| Windows | Linux/macOS | Wirkung |
|---|---|---|
| `-Port 9090` | `--port 9090` | anderer Port; wird in `server/.env` gemerkt |
| `-Domain erp.firma.de` | `--domain erp.firma.de` | HTTPS, siehe [TLS und Domain](#tls-und-domain), auch [mit IP-Adresse](#https-ohne-domain-direkt-per-ip); wird gemerkt |
| `-Check` | `--check` | nur prüfen |
| `-NoStart` | `--no-start` | prüfen und `server/.env` anlegen, nicht starten |
| `-TimeoutSec 300` | `--timeout 300` | Wartezeit auf den Server in Sekunden (Standard 180) |

**Wichtig:** `server/.env` und die Datenbank gehören zusammen. Geht die Datei verloren, passt ein neu erzeugtes
Datenbankpasswort nicht zur vorhandenen Datenbank. Die Datei deshalb sicher aufbewahren und nie weitergeben.

Eigene Compose-Befehle immer mit der Konfiguration aufrufen, zum Beispiel
`docker compose -f server/docker-compose.yml logs -f server`.

Einstellungen in `server/.env` wirken nur, wenn `docker-compose.yml` sie an den Server weitergibt. Das gilt zum
Beispiel für `TALVIX_SESSION_TTL`, `TALVIX_PASSWORD_MIN_LENGTH`, `TALVIX_FAMILIAR_CODES` und `TALVIX_UI_SCRIPTING`, nicht aber für OIDC,
LDAP, `TALVIX_IMPORT_DIR` und `TALVIX_CONN_*`. Nach einer Änderung das Installationsskript erneut ausführen.

### UI-Scripting freigeben

Ab Werk können Benutzer keine Eingaben aufzeichnen und abspielen. `TALVIX_UI_SCRIPTING=true` in `server/.env` erlaubt es für
alle Mandanten des Servers; danach den Server neu starten. Zusätzlich muss jeder Benutzer die Funktion in seinen Optionen
einschalten. Ein Skript hat dieselben Rechte wie der Benutzer, die Benutzerpflege ist ausgenommen. Beginn und Ende jedes Laufs
stehen im Audit-Log (`script_start`, `script_end`) mit Name, Schrittzahl und Ergebnis. Lassen Sie den Schalter aus, wenn niemand
die Funktion braucht.

## Weg B: Server ohne Docker

1. PostgreSQL installieren. Als Verwalter (`psql -U postgres`) Rolle und Datenbank anlegen, das Passwort selbst wählen
   und nur Buchstaben und Ziffern verwenden:

   ```sql
   CREATE ROLE talvix LOGIN NOSUPERUSER NOBYPASSRLS PASSWORD 'HIER_EIGENES_PASSWORT';
   CREATE DATABASE talvix OWNER talvix;
   ```

   Die Rolle darf kein Superuser sein, sonst ist die Trennung der Mandanten wirkungslos.

2. Datei `server/.env` mit diesen Zeilen anlegen:

   ```ini
   TALVIX_DB_DSN=postgres://talvix:HIER_EIGENES_PASSWORT@127.0.0.1:5432/talvix?sslmode=disable
   TALVIX_REQUIRE_RLS=true
   ```

3. Prüfen und installieren:

   ```powershell
   server\scripts\install.ps1 -NoDocker -Check             # Windows
   server\scripts\install.ps1 -NoDocker
   ```
   ```sh
   bash server/scripts/install.sh --no-docker --check      # Linux/macOS
   bash server/scripts/install.sh --no-docker
   ```

Das Skript ergänzt die fehlenden Werte in `server/.env`, baut den Server, legt Tabellen und ersten Benutzer an und
startet den Server im Hintergrund. `-Port` und `-NoStart` gelten auch hier, `--no-docker` muss der erste Schalter sein.

- Der Server startet nach einem Neustart des Rechners **nicht** von selbst. Der mitgelieferte Windows-Dienst
  funktioniert voraussichtlich nicht ([RUNBOOK, Abschnitt 7](RUNBOOK.md#7-windows-dienst)). Für Dauerbetrieb Weg A nehmen.
- Der Server lauscht auf allen Netzwerkadressen. Nur lokal: `TALVIX_HTTP_ADDR=127.0.0.1:8080` in `server/.env`.
- Ist auf dem Rechner auch Docker installiert, wählen `backup`, `restore` und `update` immer den Docker-Weg.

## Desktop-App installieren

### Setup-Datei bauen

Die Setup-Datei entsteht auf einem Windows-Rechner mit Node.js und pnpm:

```powershell
pnpm install --frozen-lockfile
pnpm --filter talvix-client dist
```

Ergebnis in `client\dist\electron`: `TALVIX-Setup-<Version>.exe` (für einzelne Arbeitsplätze) und
`TALVIX-<Version>.msi` (für die Softwareverteilung, installiert für alle Benutzer und braucht Administratorrechte).

### Installieren

1. `TALVIX-Setup-<Version>.exe` doppelt anklicken.
2. Die Datei ist nicht signiert. Zeigt Windows „Der Computer wurde durch Windows geschützt“ (SmartScreen), auf
   „Weitere Informationen“ und dann „Trotzdem ausführen“ klicken. Nur tun, wenn die Datei aus dem eigenen Build stammt.
   Die Prüfsumme lässt sich vergleichen: `Get-FileHash TALVIX-Setup-<Version>.exe`.
3. Wählen, ob die App nur für den eigenen oder für alle Benutzer installiert wird. Für alle Benutzer verlangt Windows
   Administratorrechte.
4. Zielordner bestätigen oder ändern, dann installieren.

Danach gibt es „TALVIX ERP“ auf dem Desktop und im Startmenü. Läuft bereits eine TALVIX-App aus demselben Ordner,
beendet das Setup sie nach Rückfrage. Vorher offene Eingaben sichern.

### Stille Installation

```powershell
Start-Process .\TALVIX-Setup-0.3.0.exe -Wait -ArgumentList '/S /currentuser /D=D:\Apps\TALVIX ERP'
```

- `/S` installiert ohne Fenster, eine laufende App im Zielordner wird ohne Rückfrage beendet.
- `/currentuser` installiert für den eigenen, `/allusers` für alle Benutzer (als Administrator ausführen).
- `/D=` legt den Zielordner fest: letzter Schalter, ohne Anführungszeichen. Einen eigenen, leeren Ordner angeben, in dem
  der Benutzer schreiben darf, denn die Deinstallation löscht den ganzen Ordner. Ohne `/D=` gilt der Standardordner.
- MSI: `msiexec /i TALVIX-0.3.0.msi /qn` als Administrator.

Getestet ist die stille Installation der EXE mit `/currentuser`. `/allusers` und die MSI sind gebaut, aber nicht erprobt.

## Im Browser öffnen

Mit Docker liefert der Server die Oberfläche gleich mit: seine Adresse im Browser öffnen, zum Beispiel
`http://localhost:8080` oder mit [HTTPS](#tls-und-domain) `https://erp.firma.de`. Das System ist dort schon eingetragen.
Bei [HTTPS per IP](#https-ohne-domain-direkt-per-ip) muss der Arbeitsplatz zuerst dem Stammzertifikat vertrauen.

Ohne Docker (Weg B) die Oberfläche einmal bauen (Node.js und pnpm nötig), in `server/.env` den vollständigen Pfad
des Ordners `client/dist/web` als `TALVIX_WEB_DIR` eintragen und den Server neu starten:

```sh
pnpm install --frozen-lockfile
pnpm --filter talvix-client build:web
```

## Verbindung einrichten

1. App starten, im Anmeldefenster „Verbindungen“ öffnen.
2. Name, Server-URL und Standard-Mandant eintragen, „System hinzufügen“.
   - Server auf demselben Rechner: `http://localhost:8080`
   - Server im Netz: `https://erp.firma.de`
3. „Ping“ prüft, ob der Server antwortet. „Anmelden“ wählt das System aus.

**Entfernte Server brauchen HTTPS.** Die App erlaubt unverschlüsseltes `http` nur zu `localhost` und `127.0.0.1`.

Für viele Arbeitsplätze: Liste einmal anlegen, mit „Export JSON“ speichern und auf den anderen mit „Importieren …“ laden.
Passwörter enthält die Liste nicht.

## TLS und Domain

Nur mit Docker (Weg A). Voraussetzungen: Der Name, zum Beispiel `erp.firma.de`, zeigt im DNS auf den Server, und die
Ports 80 und 443 sind aus dem Internet erreichbar.

```powershell
server\scripts\docker-install.ps1 -Domain erp.firma.de
```
```sh
bash server/scripts/docker-install.sh --domain erp.firma.de
```

Das startet zusätzlich den Proxy Caddy, der das Zertifikat selbst holt und erneuert. Das Skript erzeugt außerdem
`TALVIX_METRICS_TOKEN`, weil `/metrics` sonst öffentlich lesbar wäre, und setzt `TALVIX_TRUSTED_PROXIES`.

- Kontrolle: `https://erp.firma.de/readyz` zeigt `{"status":"ready"}`.
- Kommt kein Zertifikat: `docker compose -f server/docker-compose.yml --profile tls logs proxy`.
- Port 8080 bleibt nur auf dem Server selbst erreichbar.
- Ohne Domain im eigenen Netz: [HTTPS direkt per IP](#https-ohne-domain-direkt-per-ip).
- Rein interne Namen ohne öffentliches DNS bekommen so kein Zertifikat. Dann die IP nehmen oder einen eigenen Proxy mit eigenem
  Zertifikat vor `http://127.0.0.1:8080` setzen, ebenso bei Weg B. Er muss auch WebSocket (`/ws`) weiterleiten.

### HTTPS ohne Domain, direkt per IP

Für ein internes Netz ohne eigene Domain, nur mit Weg A. Caddy stellt das Zertifikat dann selbst aus, und jeder
Arbeitsplatz muss ihm einmal vertrauen. Im Beispiel hat der Server die Adresse `192.168.1.50`. Sie muss fest vergeben
sein, denn das Zertifikat gilt nur für diese Adresse.

1. Auf dem Server installieren oder die Installation wiederholen:

   ```powershell
   server\scripts\docker-install.ps1 -Domain 192.168.1.50      # Windows
   ```
   ```sh
   bash server/scripts/docker-install.sh --domain 192.168.1.50 # Linux/macOS
   ```

2. Auf dem Server das Stammzertifikat aus dem Proxy kopieren:

   ```sh
   docker compose -f server/docker-compose.yml --profile tls cp proxy:/data/caddy/pki/authorities/local/root.crt talvix-root.crt
   ```

3. `talvix-root.crt` auf den Arbeitsplatz übertragen, dort im selben Ordner eintragen und die Rückfrage von Windows
   mit „Ja“ bestätigen:

   ```powershell
   certutil -user -addstore Root talvix-root.crt
   ```

4. Auf dem Arbeitsplatz prüfen. Es muss `{"status":"ready"}` erscheinen, ohne Zertifikatsfehler:

   ```powershell
   curl.exe --ssl-no-revoke https://192.168.1.50/readyz
   ```

5. Die App ganz schließen, neu starten und als Server-URL `https://192.168.1.50` eintragen, ohne `:8080`.

- Der Arbeitsplatz vertraut danach allen Zertifikaten, die dieser Server ausstellt. Nur bei eigenen Servern eintragen.
- `uninstall-docker` mit `-DeleteData` / `--delete-data` löscht auch die Zertifizierungsstelle. Nach einer
  Neuinstallation die Schritte 2 bis 4 wiederholen.
- `TALVIX_BIND=0.0.0.0` ist kein Ersatz: Es öffnet Port 8080 unverschlüsselt im Netz, und die App lehnt `http` zu
  entfernten Servern trotzdem ab.

## Erste Anmeldung

1. In der App das System wählen. Mandant ist `DEMO`, Benutzer `admin`, solange `server/.env` nichts anderes sagt.
2. Passwort aus `server/.env` kopieren, Eintrag `TALVIX_BOOTSTRAP_PASSWORD`.

### Passwort wechseln

1. Als `admin` anmelden und „System → Passwort ändern“ wählen. Alle anderen Sitzungen des Benutzers enden dabei.
2. Empfohlen: in `SU01` einen persönlichen Verwalter mit der Rolle `FULL_ACCESS` anlegen und damit arbeiten.

Ein vergessenes Passwort setzt ein anderer Verwalter in `SU01` zurück.

Danach gilt der Wert in `server/.env` nicht mehr. Erneutes Ausführen der Installation ändert ein vorhandenes Passwort
nicht. Einzelheiten zu `SU01`: [transactions/benutzer.md](transactions/benutzer.md).

## Update

Zuerst den Server, dann die Arbeitsplätze.

### Server

Kurzfassung für Linux mit Docker, wenn der Projektordner mit `git clone` angelegt wurde. Im Projektordner ausführen:

```sh
bash server/scripts/backup.sh
git pull --ff-only
bash server/scripts/docker-install.sh
```

Port und Domain merkt sich das Skript in `server/.env`, die Schalter sind beim Update nicht nötig. Kontrolle: Die Adresse
des Servers zeigt im Browser die Anmeldeseite, `/readyz` meldet `{"status":"ready"}`.

Im Einzelnen:

1. Backup erstellen (nächster Abschnitt).
2. Die Dateien im Projektordner durch den neuen Stand ersetzen. `server/.env` behalten.
3. Weg A: Installationsskript erneut ausführen. Es baut neu, startet neu, passt die Datenbank an und ergänzt Rechte
   für neue Transaktionen.
4. Weg B: den Prozess `talvix-server` beenden, dann `server\scripts\install.ps1 -NoDocker` bzw.
   `bash server/scripts/install.sh --no-docker` erneut ausführen. Wirkung wie bei Weg A.

### Desktop-App

Neue Setup-Datei über die alte installieren, Verbindungen und Einstellungen bleiben erhalten. Automatische Updates sind nicht
eingerichtet. Offene Eingaben vorher sichern: `/S` beendet eine laufende App ohne Rückfrage. In PowerShell, mit der Version
aus dem [aktuellen Release](https://github.com/Seven64/talvix/releases/latest):

```powershell
$v = '0.3.0'
$setup = "$env:TEMP\TALVIX-Setup-$v.exe"
Invoke-WebRequest "https://github.com/Seven64/talvix/releases/download/v$v/TALVIX-Setup-$v.exe" -OutFile $setup -UseBasicParsing
Start-Process $setup -Wait -ArgumentList '/S /currentuser'
```

Wurde die App für alle Benutzer oder in einen eigenen Ordner installiert, dieselben Schalter wie bei der
[ersten Installation](#stille-installation) verwenden. Der Browser braucht kein Update, er lädt die Oberfläche vom Server.

Hinweise für ältere Stände und der Weg zurück: [RUNBOOK, Abschnitte 4 und 5](RUNBOOK.md#4-deployment).

## Backup und Wiederherstellung

| | Windows | Linux/macOS |
|---|---|---|
| Backup | `server\scripts\backup.ps1` | `bash server/scripts/backup.sh` |
| Wiederherstellen | `server\scripts\restore.ps1 backups\talvix-….dump` | `bash server/scripts/restore.sh backups/talvix-….dump` |

- Das Backup landet in `backups/`. Es enthält Passwort-Hashes, also geschützt aufbewahren, am besten auf einem anderen
  Rechner. `server/.env` ist nicht enthalten und muss getrennt gesichert werden.
- Bei Docker müssen die Container laufen.
- Weg B: In `server/.env` zusätzlich `TALVIX_DB_ADMIN_DSN` mit einer Rolle setzen, die alle Mandanten lesen darf, zum
  Beispiel `postgres`.
- Die Wiederherstellung überschreibt die Datenbank nach Rückfrage. Bei Docker stoppt und startet das Skript den Server
  selbst, bei Weg B vorher selbst stoppen. Scheitert sie, bleibt die Datenbank unverändert.

## Deinstallation

**Server (Docker):**

| Windows | Linux/macOS | Wirkung |
|---|---|---|
| `server\scripts\uninstall-docker.ps1` | `bash server/scripts/uninstall-docker.sh` | entfernt Container und Server-Image, **Daten bleiben** |
| `… -DeleteData` | `… --delete-data` | löscht zusätzlich Datenbank und Zertifikate **endgültig**, nach Eingabe des Volume-Namens |

`server/.env` bleibt in beiden Fällen liegen.

**Server (ohne Docker):** Prozess `talvix-server` beenden, dann als PostgreSQL-Verwalter `DROP DATABASE talvix;` und
`DROP ROLE talvix;` (löscht alle Daten).

**Desktop-App:** Windows-Einstellungen, „Apps“, „TALVIX ERP“, „Deinstallieren“. Still:
`& "<Zielordner>\Uninstall TALVIX ERP.exe" /S /currentuser`. Verbindungsliste und gespeicherte Passwörter bleiben in
`%APPDATA%\talvix-client`. Diesen Ordner bei Bedarf selbst löschen.

## Fehlerhilfe

| Meldung oder Symptom | Vorgehen |
|---|---|
| Docker-Dienst antwortet nicht | Docker Desktop starten; Linux: `sudo systemctl start docker` |
| `permission denied` bei `docker` unter Linux | Benutzer in die Gruppe `docker` aufnehmen (`sudo usermod -aG docker $USER`), ganz abmelden und neu anmelden |
| `No space left on device` | `df -h /` prüfen. In einer VM die Festplatte vergrößern und neu starten. Wächst die Partition nicht mit, in Ubuntu-Cloud-Images `sudo growpart /dev/sda 1` und `sudo resize2fs /dev/sda1` (Gerät mit `lsblk` prüfen) |
| Docker läuft im Modus für Windows-Container | Rechtsklick auf das Docker-Symbol, „Switch to Linux containers“ |
| Port … ist belegt | Vorschlag in der Meldung befolgen. Verursacher unter Windows: `Get-NetTCPConnection -LocalPort 8080 -State Listen` |
| Volume enthält schon eine Datenbank, `POSTGRES_PASSWORD` fehlt | Früheres Passwort in `server/.env` eintragen |
| Rolle talvix ist Superuser | Alter Datenbestand: [RUNBOOK, Abschnitt 3](RUNBOOK.md#3-datenbankrolle) |
| Server nach … s nicht bereit | Ausgegebene Servermeldungen lesen, dann [RUNBOOK, Abschnitt 2](RUNBOOK.md#2-fehlerbilder) |
| App meldet „Server nicht erreichbar“, `http://<Server>:8080/readyz` antwortet aber | Die App erlaubt `http` nur zum eigenen Rechner. HTTPS einrichten: [mit Domain](#tls-und-domain) oder [per IP](#https-ohne-domain-direkt-per-ip) |
| App meldet „Server nicht erreichbar“ trotz `https` | `curl.exe --ssl-no-revoke https://<Server>/readyz` auf dem Arbeitsplatz ausführen. Bei `SEC_E_UNTRUSTED_ROOT` [Stammzertifikat eintragen](#https-ohne-domain-direkt-per-ip), sonst Firewall für Port 443 prüfen |
| „ungültige Zugangsdaten“ direkt nach der Installation | Prüfen, ob das gewählte System wirklich auf den neuen Server zeigt und das Passwort aus dessen `server/.env` stammt |
| Anmeldung meldet `RATE_LIMITED` | Eine Minute warten; hinter einem Proxy `TALVIX_TRUSTED_PROXIES` prüfen |
| Weißes Fenster in der App | [RUNBOOK, Abschnitt 6](RUNBOOK.md#6-desktop-app) |

## Bekannte Grenzen

| Bereich | Stand |
|---|---|
| Docker unter Linux | Installation, Anmeldung, Wiederholung und Deinstallation laufen bei jeder Änderung automatisch mit echtem Docker |
| Docker unter Windows | PowerShell-Skripte nur mit nachgestelltem Docker geprüft |
| HTTPS mit Caddy | Weiterleitung, Startseite im Browser, Anmeldung und WebSocket automatisch geprüft, mit internem Zertifikat; ein öffentliches Zertifikat (Let's Encrypt) nicht |
| HTTPS per IP | Installation unter Ubuntu 24.04 und Abruf von `/readyz` über die IP von Hand geprüft; Anmeldung und Buchungen mit der App über eine IP im eigenen Netz von Hand geprüft |
| Kubernetes (Helm) | Installation, Aktualisierung und Anmeldung mit zwei Instanzen automatisch in einem Testcluster geprüft; Ingress und Lastskalierung nicht |
| Windows-Dienst | startet voraussichtlich nicht, siehe [RUNBOOK, Abschnitt 7](RUNBOOK.md#7-windows-dienst) |
| Setup-EXE | stille Installation, Start und Deinstallation automatisch geprüft, nicht der Weg durch die Fenster |
| MSI, Installation für alle Benutzer | stille Installation, Start und Deinstallation automatisch geprüft |
| Signatur, automatische Updates | nicht vorhanden; Windows SmartScreen warnt vor der Setup-Datei |
| Desktop-App für macOS und Linux | nicht angeboten |

Grenzen im Betrieb, vor allem zu Rechten, Anmeldung und mehreren Instanzen: [RUNBOOK, Abschnitt 9](RUNBOOK.md#9-bekannte-grenzen).
