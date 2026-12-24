# Tests

**Stand:** 2026-12-24. Alle Zahlen stammen aus Läufen unter Windows 11, Go 1.26, Node 24, PostgreSQL 17.

## Überblick

| Ebene | Befehl | Braucht | Stand |
|---|---|---|---|
| Go Unit | `cd server && go test ./...` | nichts | Integrationstests werden übersprungen |
| Go Integration | wie oben mit `TALVIX_TEST_DB_DSN` | PostgreSQL | 204 bestanden, 0 Skips; Abdeckung zuletzt vor den Fachtransaktionen gemessen: 54,7 % |
| Client Unit | `pnpm --filter talvix-client test` | nichts | 111 bestanden (Vitest, jsdom) |
| Typen, Lint | `pnpm --filter talvix-client typecheck`, `… lint` | nichts | 0 Fehler, Lint mit Warnungen |
| Smoke (WebSocket) | `server/scripts/ws-smoke.mjs`, `server/scripts/ws-verify.mjs` | laufender Server, Token | manuell |
| E2E Desktop | `client/scripts/e2e-electron.mjs` | laufender Server, gebaute App | 42 Prüfungen bestanden, manuell |
| Schwachstellen | `govulncheck ./...`, `pnpm audit` | Internet | Go 0 betroffene; Client 0 kritisch/hoch, 2 mittel (GAPS G-15) |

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

```sh
pnpm --filter talvix-client build:electron
TALVIX_E2E_URL=http://127.0.0.1:8080 TALVIX_E2E_TENANT=DEMO \
TALVIX_E2E_USER=admin TALVIX_E2E_PASSWORD=… node client/scripts/e2e-electron.mjs
```

Mit `TALVIX_E2E_WRITE=1` spielt der Lauf zusätzlich alle zwölf Menüeinträge durch (`client/scripts/e2e-menu.mjs`): anlegen,
ändern, anzeigen, stornieren, buchen. Das legt Daten an, also nur gegen eine Testdatenbank. `TALVIX_E2E_SHOTS=<Ordner>`
speichert dazu Bildschirmfotos.

Startet die gebaute App mit eigenem Profil, meldet sich an, öffnet und beendet Transaktionen und prüft den
Sperrbildschirm. Exit 0 heißt alle Prüfungen bestanden. Das Electron-Binary lädt der erste
Start oder `client/scripts/setup-electron.ps1`.

## CI

`.github/workflows/ci.yml` startet PostgreSQL als Service und verlangt mindestens 50 % Go-Abdeckung
(Ziel laut Masterplan: 80 %). Die geänderte Pipeline ist auf GitHub noch nicht gelaufen.

## Lücken

- `cmd/server` hat keine automatischen Tests; Start, Stopp und Neustart wurden mit einem Wegwerfskript geprüft.
- Kein `go test -race` (lokal kein C-Compiler, in CI nicht aktiviert).
- OIDC, LDAP, SFTP, SMTP, MSSQL, Oracle und weitere externe Systeme: nicht gegen echte Gegenstellen geprüft.
- `docker compose`, Dockerfile, Helm-Chart und Caddyfile: nicht ausgeführt, YAML nur syntaktisch geprüft.
- Verwaltungsansicht und Systemliste sind ohne Unit-Tests. Drucken ist nur bis zum Aufruf des Druckdialogs geprüft.
- MSI- und NSIS-Installer gebaut (Electron 45) und ihr Inhalt geprüft, die gepackte App besteht den E2E-Lauf;
  nicht geprüft: Installation, Update, Signatur sowie Pakete für macOS und Linux.
- Lastziel (500 Personen, p95 < 300 ms) ist nicht nachgewiesen.
