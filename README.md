<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-white.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/logo-black.svg">
    <img src="docs/assets/logo-black.svg" alt="Talvix" height="64">
  </picture>
</h1>

<p align="center"><b>Deutsch</b> · <a href="README.en.md">English</a></p>

<p align="center">
  ERP für kleine und mittlere Unternehmen im DACH-Raum: Transaktionscodes und Belegkette<br>
  Go-Server im eigenen Haus, PostgreSQL mit Row-Level Security, Audit-Log mit Hashkette.
</p>

<p align="center">
  <a href="https://github.com/Seven64/talvix/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/Seven64/talvix/ci.yml?branch=main&amp;label=CI&amp;labelColor=0A0A0A&amp;color=5A5A57" alt="Stand der CI"></a>
  <a href="https://github.com/Seven64/talvix/releases/latest"><img src="https://img.shields.io/github/v/release/Seven64/talvix?label=Release&amp;labelColor=0A0A0A&amp;color=5A5A57" alt="Aktuelles Release"></a>
  <a href="LICENSING.md"><img src="https://img.shields.io/badge/Lizenz-privat%20frei-5A5A57?labelColor=0A0A0A" alt="Lizenz: privat frei, Unternehmen auf Anfrage"></a>
  <img src="https://img.shields.io/badge/Status-in%20Entwicklung-5A5A57?labelColor=0A0A0A" alt="Status: in Entwicklung">
</p>

<p align="center">
  <a href="#quickstart">Quickstart</a> ·
  <a href="#architektur">Architektur</a> ·
  <a href="#t-codes">T-Codes</a> ·
  <a href="#lizenz">Lizenz</a> ·
  <a href="#roadmap">Roadmap</a>
</p>

![Startseite von TALVIX](docs/images/startseite.png)

> [!IMPORTANT]
> In Entwicklung. Die Buchhaltung ist weder geprüft noch zertifiziert und ersetzt keine Steuerberatung.
> Vor dem Einsatz lesen: [fachliche Grenzen](docs/BENUTZERHANDBUCH.md#10-grenzen) und
> [Grenzen im Betrieb](docs/RUNBOOK.md#9-bekannte-grenzen).

## Übersicht

| Bereich | Was TALVIX kann |
|---|---|
| **Einkauf und Verkauf** | Bestellung bis Zahlungsausgang, Auftrag bis Zahlungseingang, Preise und Staffeln, Rabatte, Retouren |
| **Material und Fertigung** | Bestand zum gleitenden Durchschnitt, Stücklisten, Fertigungsaufträge mit Rückmeldung |
| **Buchhaltung** | Automatische Buchungen, offene Posten, Skonto, Mahnlauf, Kontoauszug CAMT.053, Bilanz und GuV, Jahresabschluss |
| **E-Rechnung** | XRechnung und ZUGFeRD erzeugen und einlesen, Rechnung als PDF/A-3 |
| **DATEV und GoBD** | DATEV-Export im Format EXTF 700, Prüferexport mit `index.xml`, unveränderliche Belegablage, [Vorlage der Verfahrensdokumentation](docs/GOBD-VERFAHRENSDOKUMENTATION.md) |
| **Umsatzsteuer** | Werte der Voranmeldung ermitteln; Übermittlung ab Werk nur im Testbetrieb |
| **Backup auf der Kommandozeile** | `backup`, `backup-verify` und `restore` mit Prüfsummen, `audit-verify` prüft die Hashkette |
| **Eigene Etiketten** | Aufkleber mit Barcode in DYMO-Größen drucken, beim Scannen zurück zum Produkt: [`ZLABEL`](docs/transactions/material.md#etiketten-drucken-zlabel) |
| **Kasse** | Umsätze eines Kassensystems über eine Schnittstelle oder als Datei buchen, mit Steuer und Bestand: [so geht es](docs/KASSE.md) |
| **Lager mit dem Handy** | Barcodes mit der Kamera oder einem Hand-Scanner lesen, Ware ein- und ausbuchen, neue Produkte anlegen, mit oder ohne Bestellung: [so geht es](docs/SMARTPHONE.md) |
| **Oberfläche** | Windows-App oder Browser, auch auf dem Smartphone, Bedienung per Tastatur oder Finger, Deutsch und Englisch |
| **Anbindung** | REST mit API-Keys, Webhooks, Connectoren, Datenübernahme aus CSV und Excel |

Die Finanzfunktionen folgen deutschen Vorschriften. Für Österreich und die Schweiz gibt es noch nichts Eigenes. DATEV-, Prüfer- und
ELSTER-Funktionen sind nicht zertifiziert und nicht mit den amtlichen Programmen geprüft:
[was läuft und was Externes braucht](docs/DACH-FINANZEN.md).

## Quickstart

Voraussetzungen: Git und [Docker](https://docs.docker.com/get-docker/).

**1. Server starten**

```sh
git clone https://github.com/Seven64/talvix.git
cd talvix
bash server/scripts/docker-install.sh
```

Unter Windows statt der letzten Zeile `server\scripts\docker-install.ps1` in PowerShell ausführen. Das Skript erzeugt zufällige Passwörter,
startet alles und legt den ersten Administrator an.

**2. Anmelden**

`http://localhost:8080` im Browser öffnen. Mandant ist `DEMO`, Benutzer `admin`, das Passwort steht in
`server/.env` unter `TALVIX_BOOTSTRAP_PASSWORD`. Für die Windows-App
`TALVIX-Setup-<Version>.exe` aus dem [aktuellen Release](https://github.com/Seven64/talvix/releases/latest) installieren und dieselbe Adresse
unter „Verbindungen“ eintragen. Die Datei ist nicht signiert, Windows warnt deshalb: [Prüfsumme vergleichen](docs/CODE-SIGNING.md#prüfen).

**3. `server/.env` sichern**

Die Datei enthält alle Passwörter des Servers. Ohne sie kommt er nicht mehr an seine Daten, und kein Backup enthält sie.
[Getrennt und verschlüsselt aufbewahren](docs/INSTALLATION.md#serverenv-sichern).

Weiter geht es mit dem [Rundgang in 10 Minuten](docs/GUIDE.md), von der ersten Bestellung bis zur Rechnung.

### Zugriff im LAN

Ab Werk ist Port `8080` nur auf dem Server selbst erreichbar. Zwei Wege für andere Rechner:

| Weg | Befehl | Geeignet für |
|---|---|---|
| **SSH-Tunnel**, verschlüsselt | auf dem Arbeitsplatz: `ssh -N -L 8080:127.0.0.1:8080 benutzer@server`, dann `http://localhost:8080` | Browser und Windows-App |
| **Port öffnen**, unverschlüsselt | auf dem Server: `bash server/scripts/docker-install.sh --lan`, dann `http://<Server-IP>:8080` | nur Browser, nur im vertrauenswürdigen Netz |

`--lan` (Windows: `-Lan`) trägt `TALVIX_BIND=0.0.0.0` in `server/.env` ein. Passwörter und Daten gehen damit im Klartext durchs Netz, auf einem
Server mit öffentlicher IP deshalb nicht verwenden. Für den dauerhaften Betrieb HTTPS einrichten, auch ohne Domain:
[alle Wege im Vergleich](docs/INSTALLATION.md#zugriff-im-eigenen-netz).

## Architektur

<p>
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/architektur-dark.svg">
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/architektur-light.svg">
  <img src="docs/assets/architektur-light.svg" alt="Windows-App und Browser, auch am Smartphone, sprechen über WebSocket mit dem Go-Server, Kassen und andere Programme über REST. Der Server speichert in PostgreSQL mit Row-Level Security und Audit-Log und meldet Ereignisse per Webhook an fremde Systeme." width="100%">
</picture>
</p>

- **Der Server entscheidet.** Rechte, Sperren und Eingaben prüft er bei jedem Schritt; die Oberfläche zeigt nur an.
- **Mandanten sind in der Datenbank getrennt**, nicht erst im Programm.
- **Gebuchte Belege sind unveränderlich.** Korrigiert wird durch Storno, Buchungen und Änderungen stehen im Audit-Log.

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

## T-Codes

Jede Aufgabe hat einen kurzen Code für das Befehlsfeld. Jeder Beleg kennt seine Vorgänger und Nachfolger, „Belegfluss“ zeigt die ganze Kette
samt Stornos.

<p>
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/belegfluss-dark.svg">
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/belegfluss-light.svg">
  <img src="docs/assets/belegfluss-light.svg" alt="Einkauf: Bestellung ME21N, Wareneingang MIGO, Eingangsrechnung MIRO, Zahlungsausgang F-53. Verkauf: Kundenauftrag VA01, Warenausgang VL01N, Faktura VF01, Zahlungseingang F-28. Kasse: Bon aus dem Kassensystem, Kassenumsatz ZKASSE. Alle Schritte außer Bestellung, Kundenauftrag und Bon buchen automatisch in die Buchhaltung." width="100%">
</picture>
</p>

| Bereich | Codes |
|---|---|
| **Einkauf** | `ME21N`–`ME23N` Bestellung, `MIGO` Wareneingang, `MIRO` Eingangsrechnung, `ME11` Preise |
| **Verkauf** | `VA01`–`VA03` Kundenauftrag, `VL01N` Warenausgang, `VF01` Faktura, `VK11` Preise, `ZRET` Retouren |
| **Material** | `MM01`–`MM03` Stamm, `ZSCAN` Ware scannen, `MB1C` und `MB1A` Ein- und Ausgang ohne Auftrag, `MMBE` Bestand, `MB51` Bewegungen |
| **Fertigung** | `CS01`–`CS03` Stückliste, `CO01`–`CO03` Auftrag, `CO11N` Rückmeldung |
| **Buchhaltung** | `FB50` Beleg, `FBL3N` Salden, `OB52` Perioden, `FC10` Bilanz und GuV, `FAGLGVTR` Jahresabschluss |
| **Zahlungen** | `F-28` und `F-53` Ein- und Ausgang, `FBL5N` und `FBL1N` offene Posten, `F150` Mahnlauf, `FF_5` Kontoauszug |
| **Steuer und Übergabe** | `ZDATEV` DATEV, `ZGOBD` Prüferexport, `FOTV` Voranmeldung |
| **Verwaltung** | `BP` Geschäftspartner, `SU01` Benutzer, `ZIMPORT` Datenübernahme |

[Alle Transaktionen mit Anleitung](docs/TRANSACTIONS.md)

<details>
<summary><b>Weitere Bilder der Oberfläche</b></summary>

| | |
|---|---|
| ![Belegfluss einer Faktura](docs/images/belegfluss.png) | ![Eingangsrechnung erfassen](docs/images/eingangsrechnung.png) |
| Belegfluss einer Faktura | Eingangsrechnung mit Steuer und Kontrollsumme |
| ![Kontensalden](docs/images/kontensalden.png) | ![Listen gruppieren und filtern](docs/images/alv-grid.png) |
| Kontensalden mit Einzelposten | Listen filtern, gruppieren und exportieren |

</details>

## Roadmap

Offene Punkte ohne festen Termin. Was schon fertig ist, steht im [Changelog](CHANGELOG.md) und bei den
[Releases](https://github.com/Seven64/talvix/releases).

- **Signierte Windows-Pakete** mit eigenem Zertifikat
- **Voranmeldung wirklich übermitteln:** ERiC anbinden und gegen das amtliche Schema prüfen
- **Abnahme durch eine Steuerberatung**, dazu ein echter Import in DATEV
- **Mehr Steuerfälle:** Istversteuerung, Steuer auf Anzahlungen, § 13b
- **Retouren an Lieferanten** und Fremdwährung in den Exporten

Einzelheiten: [offene Punkte zu 0.5.0](docs/SESSION-ARCHIVE.md#offen).

## Dokumentation

| Für | Dokument |
|---|---|
| Einstieg | [Schnellstart](docs/GUIDE.md) |
| Anwender | [Benutzerhandbuch](docs/BENUTZERHANDBUCH.md), [TALVIX auf dem Smartphone](docs/SMARTPHONE.md), [alle Transaktionen](docs/TRANSACTIONS.md), [Preise, Retouren und Fertigung](docs/LOGISTIK-ERWEITERT.md), [Datenübernahme](docs/IMPORT.md) |
| Buchhaltung und Steuer | [Finanzfunktionen für Deutschland](docs/DACH-FINANZEN.md), [Vorlage der Verfahrensdokumentation](docs/GOBD-VERFAHRENSDOKUMENTATION.md) |
| Administration | [Installationshandbuch](docs/INSTALLATION.md), [Betrieb und Fehlersuche](docs/RUNBOOK.md), [Backup](docs/BACKUP.md), [Änderungen je Version](CHANGELOG.md) |
| Integration | [WebSocket- und REST-Protokoll](docs/PROTOCOL.md), [Connectoren und Webhooks](docs/CONNECTOR_API.md), [Kassensystem anbinden](docs/KASSE.md) |
| Entwicklung | [Entscheidungen und Prüfstand zu 0.5.0](docs/SESSION-ARCHIVE.md), [Signatur der Pakete](docs/CODE-SIGNING.md) |

## Hilfe und Sicherheit

Fehler und Wünsche: [Issue anlegen](https://github.com/Seven64/talvix/issues/new/choose). Sicherheitslücken bitte nicht
öffentlich melden, sondern wie in [SECURITY.md](.github/SECURITY.md) beschrieben.

## Code signing policy

**Stand: Es ist kein Zertifikat eingerichtet, die Windows-Pakete sind nicht signiert.** Der Ablauf dafür ist
vorbereitet. Sobald signiert wird, gilt:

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

- **Privat selbst betreiben, lernen, Homelab:** kostenlos, ohne Anfrage.
- **Unternehmen und andere Organisationen:** auf [Anfrage](LICENSING.md#lizenz-anfragen) gegen Bezahlung, auch für Tests.

Es gilt die [LICENSE](LICENSE). Beispiele stehen in [LICENSING.md](LICENSING.md), fremde Bestandteile in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

SAP ist eine Marke der SAP SE. TALVIX ist ein eigenständiges Projekt ohne Verbindung zu SAP.
