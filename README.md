<p align="center">
  <img src="client/branding/readme-header.png" alt="Talvix: ERP für Einkauf, Lager, Verkauf und Buchhaltung" width="100%">
</p>

<p align="center">
  <a href="https://github.com/Seven64/talvix/actions/workflows/ci.yml"><img src="https://github.com/Seven64/talvix/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="https://github.com/Seven64/talvix/releases/latest"><img src="https://img.shields.io/badge/Release-0.5.0-0E7569" alt="Release 0.5.0"></a>
  <img src="https://img.shields.io/badge/Status-in%20Entwicklung-FF6B4A" alt="Status: in Entwicklung">
  <img src="https://img.shields.io/badge/Oberfl%C3%A4che-Deutsch%20%7C%20English-555555" alt="Oberfläche: Deutsch und Englisch">
  <a href="LICENSING.md"><img src="https://img.shields.io/badge/Lizenz-AGPL--3.0-0E7569" alt="Lizenz: AGPL 3.0"></a>
</p>

<p align="center">
  <a href="#schnellstart">Schnellstart</a> ·
  <a href="docs/BENUTZERHANDBUCH.md">Benutzerhandbuch</a> ·
  <a href="docs/INSTALLATION.md">Installation</a> ·
  <a href="https://github.com/Seven64/talvix/releases/latest">Download</a>
</p>

TALVIX führt vom Einkauf bis zur bezahlten Rechnung durch eine zusammenhängende Belegkette. Bedient wird es über kurze
Transaktionscodes und Tastatur, als Windows-App oder im Browser. Der Server läuft im eigenen Haus.

![Startseite von TALVIX](docs/images/startseite.png)

> [!IMPORTANT]
> Version 0.5, in Entwicklung. Die Buchhaltung ist weder geprüft noch zertifiziert und ersetzt keine Steuerberatung.
> Vor dem Einsatz lesen: [fachliche Grenzen](docs/BENUTZERHANDBUCH.md#10-grenzen) und
> [Grenzen im Betrieb](docs/RUNBOOK.md#9-bekannte-grenzen).

## Was es kann

| Bereich | Umfang |
|---|---|
| **Einkauf** | Bestellung `ME21N`–`ME23N`, Wareneingang `MIGO`, Eingangsrechnung `MIRO` mit Vorsteuer und Einlesen von E-Rechnungen, Einkaufspreise `ME11` |
| **Verkauf** | Kundenauftrag `VA01`–`VA03`, Warenausgang `VL01N`, Faktura `VF01` als PDF, XRechnung oder ZUGFeRD, Preise und Staffeln `VK11`, Rabatte, Retouren `ZRET` und Rechnungskorrekturen |
| **Material und Bestand** | Materialstamm `MM01`–`MM03`, Bestand `MMBE`, Bewegungen `MB51`, Bewertung zum gleitenden Durchschnitt |
| **Fertigung** | Stücklisten `CS01`–`CS03`, Fertigungsaufträge `CO01`–`CO03`, Rückmeldung `CO11N` |
| **Buchhaltung** | Belege `FB50`, Salden und Einzelposten `FBL3N`, Buchungsperioden `OB52`, Bilanz und GuV `FC10`, Jahresabschluss `FAGLGVTR` |
| **Zahlungen** | Zahlungseingang und -ausgang mit Skonto und Anzahlung `F-28`/`F-53`, offene Posten `FBL5N`/`FBL1N`, Mahnlauf `F150`, Kontoauszug CAMT.053 `FF_5` |
| **Steuer und Übergabe** | DATEV-Export `ZDATEV`, Prüferexport `ZGOBD`, Umsatzsteuer-Voranmeldung `FOTV` (ab Werk nur Testbetrieb), Belegablage mit Prüfsummen |
| **Verwaltung** | Datenübernahme aus CSV und Excel `ZIMPORT`, Geschäftspartner `BP`, Benutzer und fertige Rollen je Aufgabe, Mandanten, Audit-Log mit Hashkette, API-Keys, Webhooks, Connectoren |

DATEV-, Prüfer- und ELSTER-Funktionen sind nicht zertifiziert und nicht mit den amtlichen Programmen geprüft. Was läuft und was Externes
braucht: [Finanzfunktionen für Deutschland](docs/DACH-FINANZEN.md).

Alle Transaktionen mit Anleitung: [docs/TRANSACTIONS.md](docs/TRANSACTIONS.md).

## Belegfluss

Jeder Beleg kennt seine Vorgänger und Nachfolger. „Belegfluss“ zeigt die ganze Kette samt Stornos.

```mermaid
flowchart LR
  subgraph Einkauf
    PO["Bestellung<br/>ME21N"] --> GR["Wareneingang<br/>MIGO"] --> SI["Eingangsrechnung<br/>MIRO"] --> PAY["Zahlungsausgang<br/>F-53"]
  end
  subgraph Verkauf
    SO["Kundenauftrag<br/>VA01"] --> GI["Warenausgang<br/>VL01N"] --> CI["Faktura<br/>VF01"] --> REC["Zahlungseingang<br/>F-28"]
  end
  GR -.-> GL[("Buchhaltung<br/>FBL3N")]
  SI -.-> GL
  PAY -.-> GL
  GI -.-> GL
  CI -.-> GL
  REC -.-> GL
```

| | |
|---|---|
| ![Belegfluss einer Faktura](docs/images/belegfluss.png) | ![Eingangsrechnung erfassen](docs/images/eingangsrechnung.png) |
| Belegfluss einer Faktura | Eingangsrechnung mit Steuer und Kontrollsumme |
| ![Kontensalden](docs/images/kontensalden.png) | ![Listen gruppieren und filtern](docs/images/alv-grid.png) |
| Kontensalden mit Einzelposten | Listen filtern, gruppieren und exportieren |

## Schnellstart

**1. Server** mit [Docker](https://docs.docker.com/get-docker/) starten, im Projektordner:

```powershell
server\scripts\docker-install.ps1
```

```sh
bash server/scripts/docker-install.sh
```

Das Skript prüft Docker und die Ports, erzeugt zufällige Passwörter in `server/.env`, startet alles und legt den ersten
Administrator an. Nur prüfen, ohne etwas zu ändern: `-Check` bzw. `--check`.

**2. App** aus dem [aktuellen Release](https://github.com/Seven64/talvix/releases/latest) installieren:
`TALVIX-Setup-<Version>.exe`. Die Datei ist derzeit nicht signiert, Windows zeigt deshalb eine Warnung.
[Prüfsumme vergleichen](docs/CODE-SIGNING.md#prüfen).

**3. Verbinden:** unter „Verbindungen“ `http://localhost:8080` eintragen und mit den Angaben aus `server/.env` anmelden.
Ohne App geht es auch: `http://localhost:8080` im Browser öffnen.

**Im eigenen Netz:** Ab Werk ist der Server nur auf seinem eigenen Rechner erreichbar. `-Lan` bzw. `--lan` öffnet ihn unverschlüsselt
für den Browser anderer Rechner; die App braucht HTTPS oder einen SSH-Tunnel. Alle Wege im Vergleich:
[Zugriff im eigenen Netz](docs/INSTALLATION.md#zugriff-im-eigenen-netz).

Danach führt der [Schnellstart in 10 Minuten](docs/GUIDE.md) von der ersten Bestellung bis zur Rechnung. Installation ohne
Docker, HTTPS und Verteilung auf viele Arbeitsplätze: [Installationshandbuch](docs/INSTALLATION.md).

## Handbücher

| Für | Dokument |
|---|---|
| Einstieg | [Schnellstart](docs/GUIDE.md) |
| Anwender | [Benutzerhandbuch](docs/BENUTZERHANDBUCH.md), [alle Transaktionen](docs/TRANSACTIONS.md), [Preise, Retouren und Fertigung](docs/LOGISTIK-ERWEITERT.md), [Datenübernahme](docs/IMPORT.md) |
| Buchhaltung und Steuer | [Finanzfunktionen für Deutschland](docs/DACH-FINANZEN.md), [Vorlage der Verfahrensdokumentation](docs/GOBD-VERFAHRENSDOKUMENTATION.md) |
| Administration | [Installationshandbuch](docs/INSTALLATION.md), [Betrieb und Fehlersuche](docs/RUNBOOK.md), [Backup](docs/BACKUP.md), [Änderungen je Version](CHANGELOG.md) |
| Integration | [WebSocket- und REST-Protokoll](docs/PROTOCOL.md), [Connectoren und Webhooks](docs/CONNECTOR_API.md) |
| Entwicklung | [Entscheidungen und Prüfstand zu 0.5.0](docs/SESSION-ARCHIVE.md), [Signatur der Pakete](docs/CODE-SIGNING.md) |

## Technik

```mermaid
flowchart LR
  APP["Windows-App<br/>Electron"] -- "WebSocket, JSON" --> SRV
  WEB["Browser<br/>React"] -- "WebSocket, JSON" --> SRV
  EXT["Andere Programme"] -- "REST, API-Key" --> SRV
  SRV["Server (Go)<br/>Dialoge, Rechte, Buchungen"] -- "je Mandant getrennt" --> DB[("PostgreSQL<br/>Row-Level Security")]
  SRV -- "Webhooks, Connectoren" --> SYS["Fremde Systeme"]
```

- **Der Server entscheidet.** Rechte, Sperren und Eingaben prüft er bei jedem Schritt; die Oberfläche zeigt nur an.
- **Mandanten sind in der Datenbank getrennt**, nicht erst im Programm.
- **Gebuchte Belege sind unveränderlich.** Korrigiert wird durch Storno, Buchungen und Änderungen stehen im Audit-Log.

```
server/   Go-Server: Fachmodule, Migrationen, Protokollbeschreibung, Docker, Installation und Backup
client/   Electron, React und TypeScript: Oberfläche, Hauptprozess, Installer
docs/     Handbücher
```

<details>
<summary><b>Aus dem Quellcode bauen und testen</b></summary>

Voraussetzungen: Go 1.26, Node 24, pnpm 12, PostgreSQL 16 oder neuer.

```sh
pnpm install
cd server && go run ./cmd/server bootstrap   # einmalig, braucht TALVIX_DB_DSN und TALVIX_BOOTSTRAP_PASSWORD
cd server && go run ./cmd/server serve
pnpm --filter talvix-client dev              # http://localhost:5173
```

Server und Client zusammen mit automatischem Neuladen: `node client/scripts/dev-live.mjs`, braucht `TALVIX_LIVE_DB_DSN` mit
einer Wegwerf-Datenbank. Setup-Datei bauen: `pnpm --filter talvix-client dist`, Ergebnis in `client/dist/electron`.

```sh
cd server && go vet ./... && go test ./...   # Datenbanktests brauchen TALVIX_TEST_DB_DSN (Rolle ohne Superuser)
cd client && pnpm typecheck && pnpm lint && pnpm test
node client/scripts/e2e-electron.mjs         # Desktop-App gegen einen laufenden Testserver
```

Umgebungsvariablen des Servers: [Runbook, Abschnitt 8](docs/RUNBOOK.md#8-befehle-und-umgebungsvariablen). Client: `VITE_API_BASE`,
`VITE_WS_BASE` und `VITE_DEMO_MODE=true` für die Oberfläche ohne Server.

</details>

## Hilfe und Sicherheit

Fehler und Wünsche: [Issue anlegen](https://github.com/Seven64/talvix/issues/new/choose). Sicherheitslücken bitte nicht
öffentlich melden, sondern wie in [SECURITY.md](.github/SECURITY.md) beschrieben.

## Code signing policy

**Stand: Es ist kein Zertifikat eingerichtet, die Windows-Pakete sind nicht signiert.** Vorbereitet ist die Signatur über die SignPath
Foundation; ob sie TALVIX annimmt, ist offen. Sobald signiert wird, gilt:

Free code signing provided by [SignPath.io](https://signpath.io), certificate by [SignPath Foundation](https://signpath.org).

| Rolle | Wer |
|---|---|
| Autoren (Committers) und Prüfer (Reviewers) | [Seven64](https://github.com/Seven64) |
| Freigebende (Approvers) | [Seven64](https://github.com/Seven64) |

**Datenschutz:** TALVIX überträgt keine Daten an andere Systeme, außer eine Person, die es installiert oder betreibt, veranlasst das. Die App
spricht mit dem eingetragenen Server; der Server mit fremden Systemen nur, wenn dort zum Beispiel Webhooks, Connectoren oder eine Anmeldung
über OIDC oder LDAP eingerichtet sind.

Jede Version nennt im [Release](https://github.com/Seven64/talvix/releases), ob ihre Pakete signiert sind. Ablauf und Prüfung:
[CODE-SIGNING.md](docs/CODE-SIGNING.md).

## Lizenz

TALVIX ist freie Software unter der [GNU AGPL 3.0](LICENSE). Privatpersonen, Unternehmen und andere Organisationen dürfen es
kostenlos nutzen, ändern und weitergeben, auch kommerziell. Wer eine Fassung weitergibt oder eine geänderte Fassung über ein Netz
bereitstellt, muss deren Quelltext unter derselben Lizenz anbieten. Was das im Alltag heißt, steht in [LICENSING.md](LICENSING.md).
Die AGPL gilt ab Version 0.4.1, zu früheren Versionen siehe [Ältere Versionen](LICENSING.md#ältere-versionen).
Fremde Bestandteile: [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
