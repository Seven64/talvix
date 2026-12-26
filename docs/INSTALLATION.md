# Installationshandbuch

**Stand:** 2026-12-26, Version 0.7.0. Für Administratoren, auch ohne Vorkenntnisse in Docker oder PostgreSQL.
Betrieb und Fehlersuche: [RUNBOOK.md](RUNBOOK.md) · [Bekannte Grenzen](#bekannte-grenzen)

TALVIX besteht aus zwei Teilen:

- **Server** mit PostgreSQL-Datenbank. Er wird einmal installiert, [mit Docker](#weg-a-server-mit-docker) oder
  [ohne Docker](#weg-b-server-ohne-docker).
- **Oberfläche**: entweder die **Desktop-App** für Windows, auf jedem Arbeitsplatz installiert, oder der
  [Browser](#im-browser-öffnen) ohne Installation.

> Vor dem produktiven Einsatz auf einem Testrechner ausprobieren. Welche Wege noch nicht erprobt sind, steht unter
> [Bekannte Grenzen](#bekannte-grenzen).

> **Lizenz:** Privat selbst betreiben ist kostenlos. Unternehmen und andere Organisationen nutzen TALVIX auf Anfrage gegen Bezahlung,
> auch für Tests: [LICENSING.md](../LICENSING.md).

## Voraussetzungen

| Für | Nötig |
|---|---|
| Weg A | Docker mit Compose V2. Windows und macOS: [Docker Desktop](https://docs.docker.com/desktop/). Linux: [Docker Engine](https://docs.docker.com/engine/install/) mit Compose-Plugin und `curl` oder `wget` |
| Weg B | [Go](https://go.dev/dl/) 1.26 oder neuer, PostgreSQL 15 oder neuer (die Docker-Installation nutzt Version 16) |
| Desktop-App | Windows 64 Bit |
| Alle | Projektordner auf dem Server, Internetzugang beim Bauen, für Weg A etwa 20 GB Speicherplatz (Empfehlung) |

Freie Ports auf dem Server:

| Port | Wofür | Ändern |
|---|---|---|
| 8080 | TALVIX-Server | Schalter `-Port` / `--port`; Adresse: [Zugriff im eigenen Netz](#zugriff-im-eigenen-netz) |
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
nicht an: Es steht in `server/.env`, siehe [Erste Anmeldung](#erste-anmeldung).

Das Skript lässt sich gefahrlos wiederholen. Vorhandene Passwörter und Daten bleiben erhalten.

| Windows | Linux/macOS | Wirkung |
|---|---|---|
| `-Port 9090` | `--port 9090` | anderer Port; wird in `server/.env` gemerkt |
| `-Domain erp.firma.de` | `--domain erp.firma.de` | HTTPS, siehe [TLS und Domain](#tls-und-domain), auch [mit IP-Adresse](#https-ohne-domain-direkt-per-ip); wird gemerkt |
| `-Lan` | `--lan` | Port 8080 im eigenen Netz öffnen, **unverschlüsselt**; gleich `--bind 0.0.0.0`, siehe [Zugriff im eigenen Netz](#zugriff-im-eigenen-netz) |
| `-Bind 192.168.1.50` | `--bind 192.168.1.50` | IPv4-Adresse, auf der Port 8080 lauscht (Standard `127.0.0.1`, nur dieser Rechner); wird als `TALVIX_BIND` gemerkt |
| `-Check` | `--check` | nur prüfen |
| `-NoStart` | `--no-start` | prüfen und `server/.env` anlegen, nicht starten |
| `-TimeoutSec 300` | `--timeout 300` | Wartezeit auf den Server in Sekunden (Standard 180) |

**Wichtig:** `server/.env` und die Datenbank gehören zusammen. Geht die Datei verloren, passt ein neu erzeugtes
Datenbankpasswort nicht zur vorhandenen Datenbank. Die Datei deshalb [getrennt sichern](#serverenv-sichern) und nie weitergeben.

Eigene Compose-Befehle immer mit der Konfiguration aufrufen, zum Beispiel
`docker compose -f server/docker-compose.yml logs -f server`.

Einstellungen in `server/.env` wirken nur, wenn `docker-compose.yml` sie an den Server weitergibt. Das gilt zum
Beispiel für `TALVIX_SESSION_TTL`, `TALVIX_PASSWORD_MIN_LENGTH`, `TALVIX_FAMILIAR_CODES` und `TALVIX_UI_SCRIPTING`, nicht aber für OIDC,
LDAP, `TALVIX_IMPORT_DIR`, `TALVIX_CONN_*`, `TALVIX_ELSTER_*`, `TALVIX_ERIC_*` und `TALVIX_GDPDU_DTD`. Nach einer Änderung das Installationsskript erneut ausführen.

### Zugriff im eigenen Netz

Ab Werk ist der Server nur auf dem Rechner erreichbar, auf dem er läuft (`127.0.0.1`). Im Beispiel hat er im Netz die Adresse
`192.168.1.50`.

| Weg | Wer kann zugreifen | Browser | Desktop-App | Verschlüsselt |
|---|---|---|---|---|
| Standard | nur dieser Rechner | ja | ja, auf diesem Rechner | nicht nötig |
| `--lan` / `-Lan` | alle im Netz, die Port 8080 erreichen | `http://192.168.1.50:8080` | **nein** | **nein** |
| [SSH-Tunnel](#ssh-tunnel) | wer ein SSH-Konto auf dem Server hat | `http://localhost:8080` | ja | ja, durch SSH |
| [HTTPS per IP](#https-ohne-domain-direkt-per-ip) | alle im Netz, die Port 443 erreichen | `https://192.168.1.50` | ja | ja, Stammzertifikat je Arbeitsplatz |
| [HTTPS mit Domain](#tls-und-domain) | alle, die den Namen erreichen, auch aus dem Internet | `https://erp.firma.de` | ja | ja |

Zum Ausprobieren im Heimnetz genügt `--lan`, für einzelne Personen mit App der SSH-Tunnel, für alles andere HTTPS.

**Mit `--lan` freigeben** (nur Weg A):

1. Auf dem Server ausführen:

   ```powershell
   server\scripts\docker-install.ps1 -Lan          # Windows
   ```
   ```sh
   bash server/scripts/docker-install.sh --lan     # Linux/macOS
   ```

2. Auf dem Server prüfen, worauf Port 8080 lauscht (Linux). `0.0.0.0:8080` heißt im Netz erreichbar, `127.0.0.1:8080` nur lokal:

   ```sh
   ss -ltn | grep ':8080'
   hostname -I
   ```

   Der zweite Befehl nennt die Adressen des Servers. Die eigene Netzadresse ist meist die erste, `172.…` gehört oft zu Docker.
3. Auf einem anderen Rechner `http://192.168.1.50:8080/readyz` im Browser öffnen. Es muss `{"status":"ready"}` erscheinen.
4. `http://192.168.1.50:8080` öffnen und anmelden.

Zurück auf „nur dieser Rechner“: dasselbe Skript mit `--bind 127.0.0.1` bzw. `-Bind 127.0.0.1` ausführen.

> **Sicherheit bei `--lan`:** Passwörter und alle Daten gehen im Klartext durchs Netz.
>
> - Nur in einem Netz verwenden, dessen Teilnehmern Sie vertrauen, nie im Gäste-WLAN.
> - Im Router keine Portweiterleitung auf 8080 einrichten. Auf einem Server mit öffentlicher IP `--lan` nicht verwenden.
> - Die Firewall `ufw` hält den Zugriff nicht auf: Docker öffnet seine Ports an ihr vorbei. Mit `--bind` und einer einzelnen Adresse
>   lauscht der Server nur in diesem Netz.

- Das Skript merkt sich die Adresse, bei einem Update ist der Schalter nicht nötig.
- PostgreSQL und Redis bleiben in jedem Fall nur lokal erreichbar.
- Bei einer nicht lokalen Adresse erzeugt das Skript `TALVIX_METRICS_TOKEN`, weil `/metrics` sonst für alle im Netz lesbar wäre.
- Mit `--bind 192.168.1.50` antwortet der Server **nur** dort, auf dem Server selbst also nicht mehr unter `localhost`.

### SSH-Tunnel

Verschlüsselt und ohne Änderung am Server, auch für die Desktop-App. Nötig ist ein SSH-Zugang zum Server. Auf dem Arbeitsplatz:

```sh
ssh -N -L 8080:127.0.0.1:8080 benutzer@192.168.1.50
```

Der Befehl zeigt nach der Anmeldung nichts an und muss offen bleiben. So lange ist TALVIX auf dem Arbeitsplatz unter
`http://localhost:8080` erreichbar, in der App und im Browser. `Strg+C` beendet den Tunnel.

Ist Port 8080 auf dem Arbeitsplatz belegt, links einen anderen nehmen und dann `http://localhost:18080` eintragen:

```sh
ssh -N -L 18080:127.0.0.1:8080 benutzer@192.168.1.50
```

Der rechte Teil ist die Sicht des Servers: Bei `--port 9090` dort `127.0.0.1:9090`, bei `--bind 192.168.1.50` dort
`192.168.1.50:8080` eintragen.

### UI-Scripting freigeben

Ab Werk können Benutzer keine Eingaben aufzeichnen und abspielen. `TALVIX_UI_SCRIPTING=true` in `server/.env` erlaubt es für
alle Mandanten des Servers; danach den Server neu starten. Zusätzlich muss jeder Benutzer die Funktion in seinen Optionen
einschalten. Ein Skript hat dieselben Rechte wie der Benutzer, die Benutzerpflege ist ausgenommen. Beginn und Ende jedes Laufs
stehen im Audit-Log (`script_start`, `script_end`) mit Name, Schrittzahl und Ergebnis. Lassen Sie den Schalter aus, wenn niemand
die Funktion braucht.

### ELSTER und Prüferexport einrichten

Beides ist freiwillig. Ohne Einrichtung prüft `FOTV` nur den Aufbau und sendet nichts, und dem Prüferexport fehlt die DTD.

| Variable | Zweck |
|---|---|
| `TALVIX_ELSTER_PROVIDER` | `mock` (Vorgabe, sendet nichts) oder `eric` |
| `TALVIX_ERIC_BRIDGE`, `TALVIX_ERIC_HOME` | eigenes Hilfsprogramm und Ordner von ERiC |
| `TALVIX_ELSTER_CERT`, `TALVIX_ELSTER_PIN` | Zertifikat und PIN; gelten für **alle** Mandanten des Servers |
| `TALVIX_ELSTER_HERSTELLER_ID` | Hersteller-ID, fünf Ziffern |
| `TALVIX_ELSTER_TEST` | nur der Wert `false` gibt echt ab |
| `TALVIX_GDPDU_DTD` | Pfad zu `gdpdu-01-09-2004.dtd`, höchstens 1 MB |

Mit Docker reicht `docker-compose.yml` diese Variablen **nicht** an den Server weiter, und das Image enthält weder ERiC noch ein
Hilfsprogramm. Wer sie braucht, nimmt Weg B oder ergänzt Compose-Datei, Laufwerke und Image selbst. TALVIX liefert ERiC nicht mit, und die
Anbindung ist nie mit dem echten ERiC gelaufen: [DACH-FINANZEN.md](DACH-FINANZEN.md#eric).

## Weg B: Server ohne Docker

1. PostgreSQL ab Version 15 installieren. Als Verwalter (`psql -U postgres`) Rolle und Datenbank anlegen, das Passwort selbst wählen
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
- Der Server lauscht auf allen Netzwerkadressen, unverschlüsselt. Nur lokal: `TALVIX_HTTP_ADDR=127.0.0.1:8080` in `server/.env`.
  `TALVIX_BIND` gilt nur mit Docker.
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
2. Solange keine Signatur eingerichtet ist, sind die Pakete unsigniert; der Release-Text sagt, was gilt. Zeigt Windows „Der Computer wurde
   durch Windows geschützt“ (SmartScreen), zuerst die Prüfsumme mit `SHA256SUMS` aus dem
   [Release](https://github.com/Seven64/talvix/releases) vergleichen: `Get-FileHash TALVIX-Setup-<Version>.exe`. Nur wenn sie
   übereinstimmt, auf „Weitere Informationen“ und „Trotzdem ausführen“ klicken. Mehr dazu: [CODE-SIGNING.md](CODE-SIGNING.md#prüfen).
3. Wählen, ob die App nur für den eigenen oder für alle Benutzer installiert wird. Für alle Benutzer verlangt Windows
   Administratorrechte.
4. Zielordner bestätigen oder ändern, dann installieren.

Danach gibt es „TALVIX ERP“ auf dem Desktop und im Startmenü. Läuft bereits eine TALVIX-App aus demselben Ordner,
beendet das Setup sie nach Rückfrage. Vorher offene Eingaben sichern.

### Stille Installation

```powershell
Start-Process .\TALVIX-Setup-0.7.0.exe -Wait -ArgumentList '/S /currentuser /D=D:\Apps\TALVIX ERP'
```

- `/S` installiert ohne Fenster, eine laufende App im Zielordner wird ohne Rückfrage beendet.
- `/currentuser` installiert für den eigenen, `/allusers` für alle Benutzer (als Administrator ausführen).
- `/D=` legt den Zielordner fest: letzter Schalter, ohne Anführungszeichen. Einen eigenen, leeren Ordner angeben, in dem
  der Benutzer schreiben darf, denn die Deinstallation löscht den ganzen Ordner. Ohne `/D=` gilt der Standardordner.
- MSI: `msiexec /i TALVIX-0.7.0.msi /qn` als Administrator.

Automatisch getestet sind die stille Installation der EXE für den eigenen Benutzer und die der MSI. Die EXE mit `/allusers` ist nicht
erprobt.

## Im Browser öffnen

Mit Docker liefert der Server die Oberfläche gleich mit: seine Adresse im Browser öffnen, zum Beispiel
`http://localhost:8080` oder mit [HTTPS](#tls-und-domain) `https://erp.firma.de`. Das System ist dort schon eingetragen.
Bei [HTTPS per IP](#https-ohne-domain-direkt-per-ip) muss der Arbeitsplatz zuerst dem Stammzertifikat vertrauen. Von anderen
Rechnern aus geht es erst nach der Freigabe: [Zugriff im eigenen Netz](#zugriff-im-eigenen-netz).

Ohne Docker (Weg B) die Oberfläche einmal bauen (Node.js und pnpm nötig), in `server/.env` den vollständigen Pfad
des Ordners `client/dist/web` als `TALVIX_WEB_DIR` eintragen und den Server neu starten:

```sh
pnpm install --frozen-lockfile
pnpm --filter talvix-client build:web
```

## Verbindung einrichten

1. App starten, im Anmeldefenster „Verbindungen“ öffnen.
2. Name, Server-URL und Standard-Mandant eintragen, „System hinzufügen“.

   | Server | Server-URL in der App |
   |---|---|
   | auf demselben Rechner | `http://localhost:8080` |
   | im Netz, über [SSH-Tunnel](#ssh-tunnel) | `http://localhost:8080` (oder der gewählte lokale Port) |
   | im Netz, mit [HTTPS](#tls-und-domain) | `https://erp.firma.de` oder `https://192.168.1.50`, ohne `:8080` |
   | im Netz, `http://192.168.1.50:8080` | **geht nicht**, nur im Browser |

3. „Ping“ prüft, ob der Server antwortet. „Anmelden“ wählt das System aus.

**Entfernte Server brauchen HTTPS oder einen Tunnel.** Die App erlaubt unverschlüsseltes `http` nur zu `localhost` und
`127.0.0.1`. Daran ändert auch `--lan` nichts.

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
- Port 8080 bleibt nur auf dem Server selbst erreichbar. Wurde vorher `--lan` verwendet, mit `--bind 127.0.0.1` wieder schließen.
- Ohne Domain im eigenen Netz: [HTTPS direkt per IP](#https-ohne-domain-direkt-per-ip).
- Rein interne Namen ohne öffentliches DNS bekommen so kein Zertifikat. Dann die IP nehmen oder einen eigenen Proxy mit eigenem
  Zertifikat vor `http://127.0.0.1:8080` setzen, ebenso bei Weg B. Er muss auch WebSocket (`/ws`) weiterleiten.

### Kamera für den Barcode-Scanner

Browser geben die Kamera nur über HTTPS frei, oder wenn die Adresse `localhost` heißt. Mit `--lan` (Adresse beginnt mit `http://`) bleibt
sie aus; dann gehen ein Foto des Codes, ein Hand-Scanner und das Eintippen. Für die Kamera HTTPS mit
[eigener Domain](#tls-und-domain) oder [per IP](#https-ohne-domain-direkt-per-ip) einrichten.

Bei HTTPS per IP muss jedes Smartphone einmal dem Server vertrauen. Am Handy `http://<Adresse des Servers>` öffnen, zum Beispiel
`http://192.168.1.50`: Die Seite gibt das Zertifikat aus, zeigt die Schritte für das erkannte Gerät und öffnet TALVIX, sobald alles stimmt.

- **iPhone, iPad:** in Safari öffnen. Nach dem Laden unter „Einstellungen → Allgemein → VPN & Geräteverwaltung“ installieren, danach unter
  „Allgemein → Info → Zertifikatsvertrauenseinstellungen“ einschalten.
- **Android:** in den Einstellungen nach „CA-Zertifikat“ suchen und die Datei dort installieren. Der Weg heißt je Hersteller anders.

Das Gerät vertraut danach allem, was dieser Server ausstellt: nur auf Geräten der eigenen Firma einrichten und vorher den
[Fingerabdruck vergleichen](#https-ohne-domain-direkt-per-ip).
Ein eigener Proxy darf die Kamera nicht mit einem Header `Permissions-Policy: camera=()` abschalten.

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

2. Am Arbeitsplatz `http://192.168.1.50` öffnen und das Zertifikat `talvix-root.crt` laden. Die Seite kommt ohne Verschlüsselung, deshalb
   den angezeigten Fingerabdruck einmal mit dem auf dem Server vergleichen (dort stehen zusätzlich Doppelpunkte):

   ```sh
   docker compose -f server/docker-compose.yml --profile tls cp proxy:/data/caddy/pki/authorities/local/root.crt talvix-root.crt
   openssl x509 -in talvix-root.crt -noout -fingerprint -sha256
   ```

   Auf einem Windows-Server statt `openssl`: `certutil -dump talvix-root.crt`, Zeile „Zertifikathash(sha256)“.

3. Unter Windows im Ordner der Datei eintragen und die Rückfrage mit „Ja“ bestätigen. Für Mac, iPhone, iPad und Android stehen die Schritte
   auf der Seite selbst.

   ```powershell
   certutil -user -addstore Root talvix-root.crt
   ```

4. Auf dem Arbeitsplatz prüfen. Es muss `{"status":"ready"}` erscheinen, ohne Zertifikatsfehler:

   ```powershell
   curl.exe --ssl-no-revoke https://192.168.1.50/readyz
   ```

5. Die App ganz schließen, neu starten und als Server-URL `https://192.168.1.50` eintragen, ohne `:8080`.

- Der Arbeitsplatz vertraut danach allen Zertifikaten, die dieser Server ausstellt. Nur bei eigenen Servern eintragen.
- Die Seite liegt unter `/zertifikat/` und gibt nur das Zertifikat aus, nie den privaten Schlüssel. Mit eigener Domain erscheint sie nicht.
- Port 80 muss vom Arbeitsplatz erreichbar sein.
- `uninstall-docker` mit `-DeleteData` / `--delete-data` löscht auch die Zertifizierungsstelle. Nach einer
  Neuinstallation die Schritte 2 bis 4 wiederholen.
- `--lan` (`TALVIX_BIND=0.0.0.0`) ist kein Ersatz für HTTPS: Es öffnet Port 8080 unverschlüsselt, und zwar nur für den Browser. Die
  App lehnt `http` zu entfernten Servern weiterhin ab.

## Erste Anmeldung

1. In der App das System wählen oder den Server im Browser öffnen. Mandant ist `DEMO`, Benutzer `admin`, solange `server/.env`
   nichts anderes sagt.
2. Das Passwort steht auf dem **Server** in `server/.env`, Eintrag `TALVIX_BOOTSTRAP_PASSWORD`. Dort im Projektordner anzeigen und
   den Teil hinter dem `=` kopieren:

   ```sh
   grep '^TALVIX_BOOTSTRAP_PASSWORD=' server/.env               # Linux/macOS
   ```
   ```powershell
   Select-String '^TALVIX_BOOTSTRAP_PASSWORD=' server\.env      # Windows
   ```

3. Nach der ersten Anmeldung das Passwort ändern.

Der Eintrag gilt nur, wenn der Benutzer neu angelegt wird. Ihn später zu ändern, ändert das Passwort nicht.

### Passwort wechseln

1. Als `admin` anmelden und „System → Passwort ändern“ wählen. Alle anderen Sitzungen des Benutzers enden dabei.
2. Empfohlen: in `SU01` einen persönlichen Verwalter mit der Rolle `FULL_ACCESS` anlegen und damit arbeiten.

Ein vergessenes Passwort setzt ein anderer Verwalter in `SU01` zurück.

Danach gilt der Wert in `server/.env` nicht mehr, auch nicht nach erneutem Ausführen der Installation. Einzelheiten zu `SU01`: [transactions/benutzer.md](transactions/benutzer.md).

## Update

Zuerst den Server, dann die Arbeitsplätze.

### Server

Kurzfassung für Linux mit Docker, wenn der Projektordner mit `git clone` angelegt wurde. Im Projektordner ausführen:

```sh
bash server/scripts/backup.sh
git pull --ff-only
bash server/scripts/docker-install.sh
```

Port, Adresse und Domain merkt sich das Skript in `server/.env`, die Schalter sind beim Update nicht nötig. Kontrolle: Die Adresse
des Servers zeigt im Browser die Anmeldeseite, `/readyz` meldet `{"status":"ready"}`.

Im Einzelnen:

1. Backup erstellen (nächster Abschnitt).
2. Die Dateien im Projektordner durch den neuen Stand ersetzen. `server/.env` behalten.
3. Weg A: Installationsskript erneut ausführen. Es baut neu, startet neu und passt die Datenbank an. Danach die
   [Rechte](#rechte-nach-dem-update) prüfen.
4. Weg B: den Prozess `talvix-server` beenden, dann `server\scripts\install.ps1 -NoDocker` bzw.
   `bash server/scripts/install.sh --no-docker` erneut ausführen. Wirkung wie bei Weg A.

### Von 0.6.0 auf 0.7.0

Beim ersten Start laufen die Migrationen 00020 und 00021 von selbst. Zurück geht es danach nur mit dem Backup von vor dem Update. Je Mandant:

1. [Rechte ergänzen](#rechte-nach-dem-update).
2. Wer eine Kasse anbindet: in `FB50` „Standardkonten ergänzen“, dann [KASSE.md](KASSE.md#einrichten).

Mit HTTPS per IP gibt es für neue Geräte jetzt die [Einrichtungsseite](#https-ohne-domain-direkt-per-ip); eingerichtete Geräte bleiben, wie sie sind.

### Von 0.5.0 auf 0.6.0

Nur die Oberfläche ändert sich: keine Migration, keine neuen Rechte, die Desktop-App 0.5.0 funktioniert weiter. Weg A baut die Weboberfläche
neu. Bei Weg B mit `TALVIX_WEB_DIR` die [Oberfläche neu bauen](#im-browser-öffnen).

### Von 0.4.1 auf 0.5.0

Beim ersten Start laufen die Migrationen 00012 bis 00019 von selbst. Zurück geht es danach nur mit dem Backup von vor dem Update:
[RUNBOOK, Abschnitt 5](RUNBOOK.md#5-rollback). Nötig ist PostgreSQL 15 oder neuer; die Docker-Installation erfüllt das. Danach je Mandant:

1. [Rechte ergänzen](#rechte-nach-dem-update).
2. In `FB50` „Standardkonten ergänzen“ wählen, falls der Knopf erscheint. Es fehlen dann die Konten 1320 (Fertigung) und 3090
   (Anfangsbestände).
3. In `OBY6` das Firmenprofil pflegen, in `BP` Anschrift und Steuerangaben der Partner. Sonst fehlen sie auf den Rechnungen.
4. Für DATEV: `FTXP` prüfen, in `ZDATEV` Einstellungen, Kontenzuordnung und „Personenkonten vergeben“. Vorhandene Partner haben noch keins.
5. Die Desktop-App auf 0.5.0 bringen. Ältere Versionen kennen die Felder für Dateien nicht.

### Rechte nach dem Update

Das Installationsskript ruft `bootstrap` auf, `update.*` nicht. `bootstrap` wirkt nur im Mandanten aus `TALVIX_BOOTSTRAP_TENANT`
(Vorgabe `DEMO`): Es gibt der Rolle `FULL_ACCESS` alle Rechte und legt fehlende Vorlagenrollen an, in 0.5.0 `PRODUCTION`. **Vorhandene Rollen
ändert es nie**, auch keine mitgelieferten. Von Hand unter „Verwaltung → Rollen“:

- **Im Bootstrap-Mandanten:** den vorhandenen Vorlagenrollen die neuen Transaktionen geben.
- **In jedem anderen Mandanten:** dasselbe, dazu der eigenen Verwalterrolle die neuen Transaktionen geben und bei Bedarf die Rolle
  `PRODUCTION` anlegen.

| Rolle | Neu in 0.5.0 |
|---|---|
| `PURCHASING` | `ME11`, `ME13` |
| `SALES` | `VK11`, `VK13` |
| `WAREHOUSE` | `ZRET` |
| `ACCOUNTING_LEAD` | `OBY6`, `FTXP`, `ZDATEV`, `ZGOBD`, `FOTV`, `ZIMPORT` |
| `DISPLAY` | `ME13`, `VK13`, `CS03`, `CO03` |
| `PRODUCTION` (neue Rolle) | `CS01`, `CS02`, `CS03`, `CO01`, `CO02`, `CO03`, `CO11N`, `MM03`, `MMBE`, `MB51` |

Neu in 0.7.0:

| Rolle | Neu |
|---|---|
| `WAREHOUSE` | `ZSCAN`, `ZLABEL` |
| `WAREHOUSE_LEAD` (neue Rolle) | alles aus `WAREHOUSE`, dazu `MB1C` und `MB1A` |
| `PURCHASING` | `ZLABEL` |
| `ACCOUNTING`, `ACCOUNTING_LEAD` | `ZKASSE` |

Wer beim Scannen Produkte anlegen soll, braucht zusätzlich `MM01`. Für Kassenumsätze fehlt in bestehenden Mandanten Konto 1030: in `FB50`
„Standardkonten ergänzen“.

Je Code: Rolle wählen, Objekttyp `transaction`, Objektname der Code, Aktivität `execute`, „Geben“. Danach die Rolle in `SU01` zuordnen.

### Desktop-App

Neue Setup-Datei über die alte installieren, Verbindungen und Einstellungen bleiben erhalten. Automatische Updates sind nicht
eingerichtet. Offene Eingaben vorher sichern: `/S` beendet eine laufende App ohne Rückfrage. In PowerShell, mit der Version
aus dem [aktuellen Release](https://github.com/Seven64/talvix/releases/latest):

```powershell
$v = '0.7.0'
$setup = "$env:TEMP\TALVIX-Setup-$v.exe"
Invoke-WebRequest "https://github.com/Seven64/talvix/releases/download/v$v/TALVIX-Setup-$v.exe" -OutFile $setup -UseBasicParsing
Start-Process $setup -Wait -ArgumentList '/S /currentuser'
```

Wurde die App für alle Benutzer oder in einen eigenen Ordner installiert, dieselben Schalter wie bei der
[ersten Installation](#stille-installation) verwenden. Der Browser braucht kein Update, er lädt die Oberfläche vom Server.

Änderungen je Version: [CHANGELOG.md](../CHANGELOG.md). Hinweise für ältere Stände und der Weg zurück: [RUNBOOK, Abschnitte 4 und 5](RUNBOOK.md#4-deployment).

## Backup und Wiederherstellung

| | Windows | Linux/macOS |
|---|---|---|
| Backup | `server\scripts\backup.ps1` | `bash server/scripts/backup.sh` |
| Wiederherstellen | `server\scripts\restore.ps1 server\backups\talvix-….dump` | `bash server/scripts/restore.sh server/backups/talvix-….dump` |

- Für regelmäßige Sicherungen gibt es den Serverbefehl `backup`, der ohne `pg_dump` auskommt, sich prüfen lässt und alte Dateien
  aufräumt: [BACKUP.md](BACKUP.md). Die Formate `.dump` und `.tvxbak` sind nicht austauschbar.
- Das Backup landet in `server/backups/`. Es ist unverschlüsselt und enthält Passwort-Hashes, also geschützt aufbewahren, am besten auf einem anderen
  Rechner. `server/.env` ist nicht enthalten: [getrennt sichern](#serverenv-sichern).
- Bei Docker müssen die Container laufen.
- Weg B: In `server/.env` zusätzlich `TALVIX_DB_ADMIN_DSN` mit einer Rolle setzen, die alle Mandanten lesen darf, zum
  Beispiel `postgres`.
- Die Wiederherstellung überschreibt die Datenbank nach Rückfrage. Bei Docker stoppt und startet das Skript den Server
  selbst, bei Weg B vorher selbst stoppen. Scheitert sie, bleibt die Datenbank unverändert.
- Ein Backup einer **älteren** Version lässt sich nicht über eine schon aktualisierte Datenbank einspielen, sondern nur in eine leere:
  [RUNBOOK, Abschnitt 5](RUNBOOK.md#5-rollback).
- Danach gelten Sitzungen und API-Schlüssel wieder, die erst nach dem Backup beendet oder widerrufen wurden: erneut widerrufen.

### server/.env sichern

Die Datei enthält alle Geheimnisse des Servers im Klartext. Nach der Installation und nach jeder Änderung daran sichern, unter Linux
im Projektordner:

```sh
install -m 600 server/.env "$HOME/talvix-env-$(date +%Y%m%d).sicherung"
```

`-m 600` heißt: Nur der eigene Benutzer darf die Kopie lesen. Danach vom eigenen Rechner aus abholen und verschlüsselt ablegen, etwa in
einem Passwortmanager. Den Dateinamen anpassen:

```sh
scp benutzer@192.168.1.50:talvix-env-20261225.sicherung .
```

Unter Windows die Datei in einen Ordner kopieren, den nur Sie lesen dürfen.

- Nicht neben dem Datenbank-Backup aufbewahren, nicht per E-Mail oder Chat senden, nie in Git einchecken.
- `POSTGRES_PASSWORD` gehört zur vorhandenen Datenbank: Sie behält das Passwort, mit dem sie angelegt wurde. Fehlt die Datei, kommt
  der Server nicht mehr an die Daten.
- `TALVIX_MFA_SECRET` sichert laufende Zwei-Faktor-Anmeldungen ab. Ein neuer Wert bricht nur Anmeldungen ab, die gerade laufen.
- Zurückspielen: `install -m 600 "$HOME/talvix-env-20261225.sicherung" server/.env`, dann das Installationsskript ausführen.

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
| `No space left on device` | [Speicherplatz voll](#speicherplatz-voll) |
| Auf dem Server erreichbar, von anderen Rechnern nicht | Der Server lauscht nur auf `127.0.0.1`. Mit `ss -ltn` prüfen und einen Weg wählen: [Zugriff im eigenen Netz](#zugriff-im-eigenen-netz). Steht dort schon `0.0.0.0:8080`, Adresse des Servers und Firewall dazwischen prüfen, bei einer VM auch die der Virtualisierung |
| `ssh`: `bind … Address already in use` oder `cannot listen to port: 8080` | Port 8080 ist auf dem Arbeitsplatz belegt: [anderen lokalen Port nehmen](#ssh-tunnel) |
| `ssh`: `channel … open failed: connect failed: Connection refused` | Der Tunnel steht, aber auf dem Server antwortet dort nichts. Auf dem Server `curl http://127.0.0.1:8080/readyz` prüfen und Port und Adresse im Befehl angleichen |
| `git pull`: `Your local changes … would be overwritten by merge` | [Update durch eigene Änderungen blockiert](#update-durch-eigene-änderungen-blockiert) |
| Docker läuft im Modus für Windows-Container | Rechtsklick auf das Docker-Symbol, „Switch to Linux containers“ |
| Port … ist belegt | Vorschlag in der Meldung befolgen. Verursacher unter Windows: `Get-NetTCPConnection -LocalPort 8080 -State Listen` |
| Volume enthält schon eine Datenbank, `POSTGRES_PASSWORD` fehlt | Früheres Passwort in `server/.env` eintragen |
| Rolle talvix ist Superuser | Alter Datenbestand: [RUNBOOK, Abschnitt 3](RUNBOOK.md#3-datenbankrolle) |
| Server nach … s nicht bereit | Ausgegebene Servermeldungen lesen, dann [RUNBOOK, Abschnitt 2](RUNBOOK.md#2-fehlerbilder) |
| App meldet „Server nicht erreichbar“, `http://<Server>:8080/readyz` antwortet aber | Die App erlaubt `http` nur zum eigenen Rechner. HTTPS einrichten: [mit Domain](#tls-und-domain) oder [per IP](#https-ohne-domain-direkt-per-ip) |
| App meldet „Server nicht erreichbar“ trotz `https` | `curl.exe --ssl-no-revoke https://<Server>/readyz` auf dem Arbeitsplatz ausführen. Bei `SEC_E_UNTRUSTED_ROOT` [Stammzertifikat eintragen](#https-ohne-domain-direkt-per-ip), sonst Firewall für Port 443 prüfen |
| „ungültige Zugangsdaten“ direkt nach der Installation | Prüfen, ob das gewählte System wirklich auf den neuen Server zeigt und das Passwort aus dessen `server/.env` stammt, ohne Leerzeichen kopiert. Bestand die Datenbank schon vorher, gilt das damalige Passwort: Der Eintrag wirkt [nur bei der ersten Anlage](#erste-anmeldung) |
| Anmeldung meldet `RATE_LIMITED` | Eine Minute warten; hinter einem Proxy `TALVIX_TRUSTED_PROXIES` prüfen |
| Weißes Fenster in der App | [RUNBOOK, Abschnitt 6](RUNBOOK.md#6-desktop-app) |

### Speicherplatz voll

1. Nachsehen, wo der Platz fehlt:

   ```sh
   df -h /
   docker system df
   ```

2. Belegt Docker viel unter „Build Cache“, löscht `docker builder prune` nur diesen Zwischenspeicher; der nächste Bau dauert länger.
   `docker system prune --volumes` **nicht** verwenden: Der Befehl kann Datenbanken löschen.
3. Ist die Platte einer VM zu klein, sie vergrößern. In Proxmox auf dem Proxmox-Host, mit der Nummer der VM (`scsi0` ist der Name
   der Platte unter „Hardware“):

   ```sh
   qm resize <VMID> scsi0 +20G
   ```

4. Die VM neu starten und `df -h /` erneut prüfen. Cloud-Images vergrößern die Partition dabei meist selbst.
5. Ist `/` noch so klein wie vorher, von Hand vergrößern. Das Gerät zuerst mit `lsblk` prüfen; das Beispiel gilt für
   Ubuntu-Cloud-Images mit ext4:

   ```sh
   sudo growpart /dev/sda 1
   sudo resize2fs /dev/sda1
   ```

Verkleinern lässt sich die Platte so nicht. Vorher ein [Backup](#backup-und-wiederherstellung) erstellen.

### Update durch eigene Änderungen blockiert

`git pull` bricht ab, wenn eine Datei von Hand geändert wurde, zum Beispiel `docker-compose.yml`, um den Server im Netz zu öffnen.
Dafür gibt es jetzt `--lan`.

1. Ansehen, was geändert wurde, und eigene Werte notieren:

   ```sh
   git status --short
   git diff
   ```

2. Die Datei auf den ausgelieferten Stand zurücksetzen. Die eigene Änderung ist danach weg:

   ```sh
   git checkout -- server/docker-compose.yml
   ```

3. Aktualisieren und den Zugriff über den Schalter einstellen:

   ```sh
   git pull --ff-only
   bash server/scripts/docker-install.sh --lan
   ```

`server/.env` ist nicht betroffen, Git verwaltet die Datei nicht.

## Bekannte Grenzen

| Bereich | Stand |
|---|---|
| Docker unter Linux | Installation, Anmeldung, Wiederholung und Deinstallation laufen bei jeder Änderung automatisch mit echtem Docker |
| Docker unter Windows | PowerShell-Skripte nur mit nachgestelltem Docker geprüft |
| Zugriff im Netz mit `--lan` / `--bind` | neu in 0.4.0; ein automatischer Test unter Linux ist angelegt, der Zugriff von einem zweiten Rechner noch nicht von Hand erprobt |
| SSH-Tunnel | nicht mit App und Server erprobt |
| Platte einer VM vergrößern | nicht erprobt, Namen von Platte und Partition können abweichen |
| HTTPS mit Caddy | Weiterleitung, Startseite im Browser, Anmeldung und WebSocket automatisch geprüft, mit internem Zertifikat; ein öffentliches Zertifikat (Let's Encrypt) nicht |
| HTTPS per IP | Installation unter Ubuntu 24.04 und Abruf von `/readyz` über die IP von Hand geprüft; Anmeldung und Buchungen mit der App über eine IP im eigenen Netz von Hand geprüft |
| Kubernetes (Helm) | Installation, Aktualisierung und Anmeldung mit zwei Instanzen automatisch in einem Testcluster geprüft; Ingress und Lastskalierung nicht |
| Windows-Dienst | startet voraussichtlich nicht, siehe [RUNBOOK, Abschnitt 7](RUNBOOK.md#7-windows-dienst) |
| Setup-EXE | stille Installation, Start und Deinstallation automatisch geprüft, nicht der Weg durch die Fenster |
| MSI (installiert für alle Benutzer) | stille Installation, Start und Deinstallation automatisch geprüft; die EXE mit `/allusers` nicht |
| Signatur | vorbereitet, aber ohne Zertifikat: Pakete sind unsigniert, SmartScreen warnt. Der Ablauf ist nicht gegen den echten Dienst gelaufen |
| Automatische Updates | nicht vorhanden |
| ELSTER über ERiC | nur mit einem Ersatzprogramm geprüft, nie mit dem echten ERiC |
| Desktop-App für macOS und Linux | nicht angeboten |

Grenzen im Betrieb, vor allem zu Rechten, Anmeldung und mehreren Instanzen: [RUNBOOK, Abschnitt 9](RUNBOOK.md#9-bekannte-grenzen).
