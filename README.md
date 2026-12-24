# TALVIX

ERP für Einkauf, Lager, Verkauf und Buchhaltung mit vertrauter Bedienung über Transaktionscodes.
Server in Go mit PostgreSQL, Client als Windows-App und im Browser, Oberfläche auf Deutsch und Englisch.

![Startseite](docs/images/startseite.png)

> **Stand:** Version 0.2, in Entwicklung. Die Buchhaltung ist nicht geprüft oder zertifiziert, es fehlen unter anderem
> Zahlungsausgleich, Periodensperre und Jahresabschluss. Offene Punkte: [docs/GAPS.md](docs/GAPS.md).
> TALVIX ist ein Arbeitsname ohne abgeschlossene Markenprüfung und steht in keiner Verbindung zu SAP.

## Was es kann

| Bereich | Transaktionen |
|---|---|
| Material und Bestand | `MM01`–`MM03`, `MIGO` Wareneingang, `MMBE` Bestand, `MB51` Bewegungen |
| Einkauf | `ME21N`–`ME23N` Bestellung, `MIRO` Eingangsrechnung mit Vorsteuer |
| Verkauf | `VA01`–`VA03` Auftrag, `VL01N` Warenausgang, `VF01` Faktura mit Umsatzsteuer |
| Buchhaltung | `FB50` Beleg erfassen, `FBL3N` Kontensalden und Einzelposten |
| Verwaltung | `SU01` Benutzer, Rollen, Audit-Log mit Hashkette, API-Keys, Webhooks, Connectoren |

Belege sind verknüpft: Der Belegfluss zeigt den Weg von der Bestellung bis zur Buchung. Mandanten sind in der
Datenbank per Row-Level Security getrennt.

## Handbücher

| Für wen | Dokument |
|---|---|
| Einstieg in 10 Minuten | [Schnellstart](docs/GUIDE.md) |
| Anwender | [Benutzerhandbuch](docs/BENUTZERHANDBUCH.md), [alle Transaktionen](docs/TRANSACTIONS.md) |
| Installation | [Installationshandbuch](docs/INSTALLATION.md) |
| Betrieb, Backup, Update | [Runbook](docs/RUNBOOK.md) |

## Installation

**Server mit Docker** (Windows / Linux und macOS):

```powershell
server\scripts\docker-install.ps1
```

```sh
bash server/scripts/docker-install.sh
```

Das Skript prüft Docker und die Ports, erzeugt zufällige Passwörter in `server/.env`, startet Server, PostgreSQL und
Redis und legt den ersten Administrator an. Nur prüfen: `-Check` bzw. `--check`. Bisher nur gegen eine Docker-Attrappe
getestet, nicht mit echten Containern.

**Desktop-App (Windows):** `TALVIX-Setup-<Version>.exe` ausführen und beim ersten Start die Serveradresse eintragen.
Die Datei ist nicht signiert, Windows zeigt deshalb eine Warnung. Selbst bauen: `pnpm --filter talvix-client dist`,
Ergebnis in `client/dist/electron`.

Installation ohne Docker, stille Installation, TLS und Fehlerhilfe: [Installationshandbuch](docs/INSTALLATION.md).

## Aufbau

```
server/            Go-Server
  cmd, internal    Programm und Fachmodule
  db               Migrationen und Startdaten
  proto            Protokollbeschreibung (WebSocket, REST)
  infra            Helm, Caddy, PostgreSQL, Überwachung
  scripts          Installation, Backup, Update, Demo-Daten
client/            Electron, React, TypeScript
  src              Oberfläche und Hauptprozess
  branding, build  Logo, Icons, Installer-Bausteine
  scripts          E2E-Tests und Live-Entwicklung
  DESIGN.md        Gestaltungsregeln
docs/              Handbücher, Architektur, Entscheidungen
```

Pakete verwaltet pnpm als Workspace, die Lockfile liegt im Hauptverzeichnis.

## Entwicklung

Voraussetzungen: Go 1.26, Node 24, pnpm 12, PostgreSQL 16 oder neuer.

```sh
pnpm install
cd server && go run ./cmd/server bootstrap   # einmalig, braucht TALVIX_DB_DSN und TALVIX_BOOTSTRAP_PASSWORD
cd server && go run ./cmd/server serve
pnpm --filter talvix-client dev              # http://localhost:5173
```

Server und Client zusammen mit automatischem Neuladen: `node client/scripts/dev-live.mjs` (braucht `TALVIX_LIVE_DB_DSN`
mit einer Wegwerf-Datenbank). Client ohne Server ansehen: `VITE_DEMO_MODE=true pnpm --filter talvix-client dev`.

Tests:

```sh
cd server && go vet ./... && go test ./...   # Datenbanktests brauchen TALVIX_TEST_DB_DSN
cd client && pnpm typecheck && pnpm lint && pnpm test
node client/scripts/e2e-electron.mjs         # Desktop-App gegen laufenden Server, siehe docs/TESTING.md
```

`bootstrap` gibt der Rolle `FULL_ACCESS` alle Rechte. Nach einem Update mit neuen Transaktionen erneut ausführen: Es
ergänzt fehlende Rechte und lässt ein vorhandenes Passwort unverändert.

## Umgebungsvariablen (Server)

| Variable | Default | Bedeutung |
|---|---|---|
| `TALVIX_DB_DSN` | — (Pflicht) | PostgreSQL-DSN; Rolle ohne SUPERUSER/BYPASSRLS |
| `TALVIX_REQUIRE_RLS` | `false` (Compose/Helm: `true`) | Start verweigern, wenn die Rolle die Mandantentrennung umgeht |
| `TALVIX_HTTP_ADDR` | `:8080` | HTTP-Adresse |
| `TALVIX_MIGRATIONS_DIR` | `db/migrations` | goose-Migrationen |
| `TALVIX_SESSION_TTL` | `8h` | Session-Laufzeit (Go-Dauer) |
| `TALVIX_BCRYPT_COST` | `12` (10–14) | bcrypt-Kosten neuer Passwörter |
| `TALVIX_PASSWORD_MIN_LENGTH` | `8` (4–64) | Mindestlänge neuer Passwörter (höchstens 72 Byte) |
| `TALVIX_MFA_SECRET` | Zufall je Prozess | Signiert MFA-Challenges; bei mehreren Instanzen Pflicht |
| `TALVIX_RATE_LIMIT_PER_MINUTE` | `120` | Anfragen je Client-Adresse und Minute |
| `TALVIX_TRUSTED_PROXIES` | — | CIDR-Liste; nur von dort gilt `X-Forwarded-For` |
| `TALVIX_METRICS_TOKEN` | — | Bearer-Token für `/metrics`; leer = offen |
| `TALVIX_ALLOWED_ORIGINS` | Dev-Defaults | Kommagetrennte Browser-Origins für REST und `/ws` |
| `TALVIX_BOOTSTRAP_TENANT`, `_USERNAME`, `_PASSWORD` | — | Erster Admin für `bootstrap` |
| `TALVIX_IMPORT_DIR` | — | Pflicht für Datei-Connectoren |
| `TALVIX_CONN_*` | — | Secrets für Connectoren und Webhooks (`docs/CONNECTOR_API.md`) |
| `TALVIX_OIDC_ISSUER`, `_CLIENT_ID`, `_CLIENT_SECRET_ENV`, `_REDIRECT_URI`, `_CLIENT_ORIGIN`, `_JIT_PROVISIONING` | — | SSO per OIDC; `_REDIRECT_URI` ist dann Pflicht |
| `TALVIX_LDAP_URL`, `_BASE_DN`, `_BIND_DN`, `_BIND_PASSWORD_ENV`, `_JIT_PROVISIONING` | — | LDAP-Anmeldung |
| `TALVIX_REDIS_ADDR` | — | Redis-Adresse (derzeit nur Konfiguration) |
| `TALVIX_FAMILIAR_CODES` | `true` | `false`: nur eigene Aktionscodes, ohne Kürzel wie `ME21N` |
| `TALVIX_UI_SCRIPTING` | `false` | `true`: Benutzer dürfen Eingaben aufzeichnen und abspielen, wenn sie es auch im Client einschalten |
| `TALVIX_LOG_LEVEL` | `info` | Log-Level |

Client: `VITE_API_BASE`, `VITE_WS_BASE`, `VITE_DEMO_MODE=true` (nur explizit).

Nur für Skripte: `TALVIX_DB_ADMIN_DSN` (Backup, Restore, Seed ohne Docker). Nur für Compose: `TALVIX_BIND`, `TALVIX_PORT`,
`TALVIX_DB_PORT`, `TALVIX_REDIS_PORT`, `TALVIX_DOMAIN`, `POSTGRES_PASSWORD`. Vorlage: [server/.env.example](server/.env.example).

## Befehle des Servers

`serve` (Default) · `migrate` · `bootstrap` · `healthcheck` · `audit-verify` (rechnet die Audit-Ketten nach, Exit 1 bei
Manipulation)

## Technische Dokumentation

| Thema | Datei |
|---|---|
| Architektur, Module, Datenflüsse | [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) |
| WebSocket- und REST-Protokoll | [docs/PROTOCOL.md](docs/PROTOCOL.md) |
| Datenmodell | [docs/DATA_DICTIONARY.md](docs/DATA_DICTIONARY.md) |
| Tests und Testlücken | [docs/TESTING.md](docs/TESTING.md) |
| Connectoren und Webhooks | [docs/CONNECTOR_API.md](docs/CONNECTOR_API.md) |
| Entscheidungen | [docs/DECISIONS.md](docs/DECISIONS.md), [docs/adr/](docs/adr/) |

## Lizenz

Alle Rechte vorbehalten. Es ist noch keine Lizenz festgelegt.
