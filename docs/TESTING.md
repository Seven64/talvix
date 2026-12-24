# Tests

**Stand:** 2026-12-24. Alle Zahlen stammen aus Läufen unter Windows 11, Go 1.26, Node 24, PostgreSQL 17.

## Überblick

| Ebene | Befehl | Braucht | Stand |
|---|---|---|---|
| Go Unit | `cd server && go test ./...` | nichts | Integrationstests werden übersprungen |
| Go Integration | wie oben mit `TALVIX_TEST_DB_DSN` | PostgreSQL | alle Pakete bestanden; Abdeckung zuletzt 63,1 % (CI) |
| Client Unit | `pnpm --filter talvix-client test` | nichts | 441 bestanden (Vitest, jsdom) |
| Typen, Lint | `pnpm --filter talvix-client typecheck`, `… lint` | nichts | 0 Fehler, Lint mit Warnungen |
| Smoke (WebSocket) | `server/scripts/ws-smoke.mjs`, `server/scripts/ws-verify.mjs` | laufender Server, Token | manuell |
| E2E Desktop | `client/scripts/e2e-electron.mjs` | laufender Server, gebaute App | alle Gruppen bestanden, manuell |
| Schwachstellen | `govulncheck ./...`, OSV, Trivy | Internet | 0 Meldungen (CI) |

## Integrationstests

Die Testrolle darf **kein** Superuser sein. Sonst greift Row-Level Security nicht, und Mandantenfehler
bleiben unentdeckt.

```sql
CREATE ROLE talvix LOGIN NOSUPERUSER CREATEDB PASSWORD 'talvix';
CREATE DATABASE talvix_test OWNER talvix;
```

```sh
cd server
TALVIX_TEST_DB_DSN='postgres://talvix:talvix@localhost:5432/talvix_test?sslmode=disable' \
  go test -count=1 -coverprofile=coverage.out ./...
```

Die Tests migrieren selbst und legen je Test eigene Mandanten an; nie gegen eine echte Datenbank laufen
lassen. `regression_integration_test.go` hält die 2026-12 behobenen Fehler fest.

## Desktop-E2E

`TALVIX_E2E_ONLY=<Gruppen>` teilt den Lauf auf. Gleichzeitige Läufe brauchen je einen eigenen `TALVIX_E2E_PORT`, Server und eine eigene Datenbank.

```sh
pnpm --filter talvix-client build:electron
TALVIX_E2E_URL=http://127.0.0.1:8080 TALVIX_E2E_TENANT=DEMO \
TALVIX_E2E_USER=admin TALVIX_E2E_PASSWORD=… node client/scripts/e2e-electron.mjs
```

Mit `TALVIX_E2E_WRITE=1` spielt der Lauf zusätzlich alle Menüeinträge durch (`client/scripts/e2e-menu.mjs`): anlegen,
ändern, anzeigen, stornieren, buchen. Das legt Daten an, also nur gegen eine Testdatenbank. `TALVIX_E2E_SHOTS=<Ordner>`
speichert dazu Bildschirmfotos.

Startet die gebaute App mit eigenem Profil, meldet sich an, öffnet und beendet Transaktionen und prüft den
Sperrbildschirm. Exit 0 heißt alle Prüfungen bestanden. Das Electron-Binary lädt der erste
Start oder `client/scripts/setup-electron.ps1`.

## CI

`.github/workflows/ci.yml` startet PostgreSQL als Service und verlangt mindestens 50 % Go-Abdeckung
(Ziel laut Masterplan: 80 %). Die Servertests laufen dort mit `-race`. Der Job `docker-install` führt den Docker-Installer
gegen echtes Docker aus. CodeQL läuft nur, wenn das Repository öffentlich ist.

## Lücken

- `cmd/server` hat keine automatischen Tests; Start, Stopp und Neustart wurden mit einem Wegwerfskript geprüft.
- `go test -race` läuft nur in der CI (lokal kein C-Compiler).
- OIDC, LDAP, SFTP, SMTP, MSSQL, Oracle und weitere externe Systeme: nicht gegen echte Gegenstellen geprüft.
- Helm-Chart, Caddy-Proxy und der PowerShell-Docker-Installer liefen nie gegen echte Gegenstellen (GAPS G-02).
- Drucken ist nur bis zum Druckdialog und als PDF im Browser geprüft.
- Setup-EXE: stille Installation, Start und Deinstallation geprüft. Nicht geprüft: Klick durch die Oberfläche, MSI, Update,
  Signatur sowie Pakete für macOS und Linux.
- Lastziel (500 Personen, p95 < 300 ms) ist nicht nachgewiesen.
