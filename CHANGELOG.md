# Changelog

Alle wichtigen Änderungen an TALVIX. Aufbau nach [Keep a Changelog](https://keepachangelog.com/de/1.1.0/). Setup-Dateien und
Prüfsummen stehen beim jeweiligen [Release](https://github.com/Seven64/talvix/releases).

## [0.4.1] - 2026-12-25

**Update:** Nur die Lizenz ändert sich. Funktionen und Datenbank sind gleich wie in 0.4.0.

### Geändert

- Lizenz: TALVIX steht jetzt unter der [GNU AGPL 3.0](LICENSE). Auch Unternehmen und andere Organisationen dürfen es kostenlos und
  ohne Anfrage nutzen, siehe [LICENSING.md](LICENSING.md). Für Version 0.4.0 gilt weiter die beiliegende Lizenz.

## [0.4.0] - 2026-12-25

**Update:** Schritte im [Installationshandbuch](docs/INSTALLATION.md#update). Gegenüber 0.3.0 gibt es keine neuen
Datenbankmigrationen; ein Backup vorher bleibt empfohlen. Wer `server/docker-compose.yml` von Hand geändert hat, um den Server im Netz
zu öffnen, setzt die Datei zurück und nimmt `--lan`:
[Anleitung](docs/INSTALLATION.md#update-durch-eigene-änderungen-blockiert).

### Hinzugefügt

- Der Server liefert die Weboberfläche mit aus. TALVIX lässt sich ohne Installation im Browser öffnen, zum Beispiel unter
  `http://localhost:8080`; ohne Docker über `TALVIX_WEB_DIR`.
- Installationsskripte: `--lan` und `--bind ADRESSE` (Windows: `-Lan`, `-Bind`) legen fest, auf welcher Adresse der Server lauscht. Die
  Wahl bleibt in `server/.env` als `TALVIX_BIND` gespeichert.
- Schalter „Stornierte Belege“ in `FBL3N`, `MIRO` und `VF01`.
- Lizenz: private Nutzung, Lernen und Homelab frei, Unternehmen und andere Organisationen nur nach Freigabe, siehe [LICENSING.md](LICENSING.md). Der Text ist
  ein juristisch ungeprüfter Entwurf.
- Handbuch: Zugriff im eigenen Netz, SSH-Tunnel, Sicherung von `server/.env`, Update-Befehle und weitere Fehlerhilfe.

### Geändert

- `FBL3N` sowie die Liste „Gebucht“ in `MIRO` und `VF01` blenden stornierte Belege und ihre Stornobelege ab Werk aus. „Anzeigen“
  stellt die bisherige Ansicht wieder her, Anfangs- und Endsalden ändern sich nicht.

### Behoben

- Verwaltung: „Kopieren“ für neue API-Keys funktioniert auch ohne HTTPS und in der Desktop-App.
- Windows-App und Docker-Image enthalten die Lizenztexte von TALVIX und der Drittkomponenten.
- `docker-install.ps1`: Eigene laufende Container galten ohne `server/.env` als fremde Portbelegung; die Bereitschaftsprüfung nutzt
  keinen Systemproxy mehr.
- Handbuch: Pfad der Backups (`server/backups/`) beim Wiederherstellen.

### Bekannte Grenzen

- `FBL3N` rechnet mit ausgeblendeten Stornos bei sehr vielen Belegen deutlich länger (gemessen mit 200.000 Belegen: 6,8 statt
  0,5 Sekunden). „Anzeigen“ ist so schnell wie bisher.

### Sicherheit

- Lauscht der Server auf einer nicht lokalen Adresse, warnt das Installationsskript und erzeugt `TALVIX_METRICS_TOKEN`. PostgreSQL und
  Redis bleiben nur lokal erreichbar.

## [0.3.0] - 2026-12-24

**Update:** Die neuen Funktionen brauchen den Server 0.3.0. Vorher ein Backup erstellen: Beim ersten Start passt der Server die
Datenbank an (Migrationen bis 00011).

### Hinzugefügt

- Zahlungseingang und -ausgang mit Skonto und Anzahlung (`F-28`, `F-53`), offene Posten mit Fälligkeit (`FBL5N`, `FBL1N`).
- Mahnlauf (`F150`) und Kontoauszug im Format CAMT.053 einlesen und zuordnen (`FF_5`).
- Buchungsperioden (`OB52`), Bilanz und GuV (`FC10`), Jahresabschluss mit Rücknahme (`FAGLGVTR`).
- Geschäftspartner mit Zahlungsbedingungen pflegen (`BP`).
- Fertige Rollen für Einkauf, Verkauf, Lager, Buchhaltung und Anzeige.

### Bekannte Grenzen

- Umsatzsteuer auf Anzahlungen wird nicht gebucht. Der Import ist mit echten Bankdateien noch nicht erprobt. Alle Grenzen:
  [Benutzerhandbuch](docs/BENUTZERHANDBUCH.md#10-grenzen).

## [0.2.1] - 2026-12-24

### Hinzugefügt

- Die Breite von Easy Access lässt sich am rechten Rand mit der Maus ziehen und bleibt gespeichert. Ein Doppelklick stellt die
  Standardbreite wieder her.
- Server: HTTPS direkt per IP-Adresse, ohne Domain.

## [0.2.0] - 2026-12-24

### Hinzugefügt

- Warenfluss bis zur Buchung und Belegfluss.
- Neue Oberfläche mit Menüs, Befehlsfeld und Tabs, Listen zum Filtern und Gruppieren, Deutsch und Englisch, Optionen.
- UI-Scripting (ab Werk aus) und Diagnosepaket.

[0.4.1]: https://github.com/Seven64/talvix/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/Seven64/talvix/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/Seven64/talvix/compare/v0.2.1...v0.3.0
[0.2.1]: https://github.com/Seven64/talvix/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/Seven64/talvix/releases/tag/v0.2.0
