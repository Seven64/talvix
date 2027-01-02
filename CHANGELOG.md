# Changelog

Alle wichtigen Änderungen an TALVIX. Aufbau nach [Keep a Changelog](https://keepachangelog.com/de/1.1.0/). Setup-Dateien und
Prüfsummen stehen beim jeweiligen [Release](https://github.com/Seven64/talvix/releases).

## [Unveröffentlicht]

### Hinzugefügt

- `FOTV` erzeugt und übermittelt die Voranmeldung auch für 2027. 2026 bleibt möglich, etwa für Dezember und das 4. Quartal.

### Behoben

- `FOTV`: Das XML war für das amtliche Schema ungültig, auch für 2026. Das Erstellungsdatum stand an der falschen Stelle und Beträge hatten ein Komma
  statt eines Punkts. Kz 35 und 36 stehen jetzt immer gemeinsam. Geprüft an Beispielen mit den Schemas 2026 und 2027, nicht mit ERiC selbst.
- `ZIMPORT`: Das heutige Buchungsdatum gilt jetzt auch kurz nach Mitternacht. Bisher meldete der Server in Deutschland in den ersten ein bis zwei
  Stunden des Tages, es liege in der Zukunft.
- HTTPS-Proxy: Die Weiterleitung von HTTP auf HTTPS antwortet wieder mit Status 308 statt 301. So bleibt eine POST-Anfrage eine POST-Anfrage.

### Geändert

- Alle Bilder der Dokumentation zeigen Version 0.7.0. Die Schaubilder der README enthalten Kasse und Smartphone.

## [0.7.0] - 2026-12-26

**Update:** Vorher ein Backup erstellen. Beim ersten Start passt der Server die Datenbank an (Migrationen 00020 und 00021), zurück geht es dann nur mit
dem Backup. Bestehende Rollen erhalten die neuen Rechte **nicht** von selbst:
[Rechte nach dem Update](docs/INSTALLATION.md#rechte-nach-dem-update).

**Lizenz ab dieser Version:** Privat selbst betreiben, lernen und Homelab bleiben kostenlos. Unternehmen und andere Organisationen nutzen
TALVIX auf Anfrage gegen Bezahlung, auch für Tests: [LICENSING.md](LICENSING.md).

### Hinzugefügt

**Barcode-Scanner**

- `ZSCAN` zählt Ware per Barcode und bucht sie: Eingang zur Bestellung, Ausgang zum Kundenauftrag, beides auch ohne.
- **Produkt nachschlagen:** Ein Scan im Menü von `ZSCAN` zeigt Stammdaten, Preis und Bestand.
- **Neue Produkte per Scan anlegen:** Ist ein Code unbekannt, öffnet sich die Maske zum Anlegen mit dem Barcode, auch mitten im Wareneingang.
- Gelesen wird mit der Kamera im Browser, von einem Foto, mit einem Hand-Scanner oder von Hand. Die Erkennung läuft auf dem Gerät.
  Die Kamera braucht HTTPS.
- **USB-, Funk- und Bluetooth-Scanner** funktionieren ohne Treiber und ohne ins Feld zu klicken. Ohne offene Transaktion zeigt ein Scan das Produkt.
- Materialstamm und Datenübernahme haben ein Feld `Barcode`. Die Suche in `MM02`, `MM03` und `MMBE` findet es auch.

**Etiketten**

- `ZLABEL` druckt Aufkleber mit Barcode in sieben DYMO-Größen als PDF, auch direkt aus `MM01`, `MM03` und `ZSCAN`. Beim Scannen führen sie
  zurück zum Produkt. Ohne eigenen Barcode steht die Materialnummer darauf.
- PDF-Dateien lassen sich am Computer mit „Drucken“ direkt drucken.

**Kassensystem**

- Schnittstelle `/api/v1/pos` für Umsätze und Artikel, mit eigenem Scope `pos` für API-Keys: [KASSE.md](docs/KASSE.md). TALVIX ist selbst keine Kasse.
- `ZKASSE` zeigt, bucht und storniert Kassenumsätze und liest sie aus CSV oder XLSX ein. Gebucht werden Geld, Erlös, Umsatzsteuer und Bestand.
- DATEV-Export und Prüferexport enthalten die Kassenumsätze. Neues Standardkonto 1030 „Kartenzahlungen unterwegs“.

**Buchungen ohne Bestellung oder Auftrag**

- `MB1C` bucht Eingänge, `MB1A` Ausgänge, mit Pflichtangabe eines Grundes, Bewertung, Gegenkonto und Storno.
- Neue Vorlagenrolle `WAREHOUSE_LEAD`. Die Rolle `WAREHOUSE` darf weiter nur zu Bestellung und Auftrag buchen.

**Smartphone und HTTPS**

- Mit HTTPS per IP zeigt der Server unter `http://<Adresse>` eine Seite, die das Zertifikat ausgibt und je Gerät erklärt, wie es eingerichtet wird.
- Tabellen zum Ausfüllen, etwa in `MIGO`, `VL01N`, `MIRO` und `CO11N`, stehen als Karten untereinander.
- Eigene Anleitung für das Handy: [TALVIX auf dem Smartphone](docs/SMARTPHONE.md).

### Geändert

- Der Prüferexport (`ZGOBD`) enthält in `warenbewegungen.csv` zusätzlich die Spalte „Notiz“.
- Die Sicherheitsrichtlinie der Weboberfläche erlaubt WebAssembly (`wasm-unsafe-eval`), das die Erkennung braucht, und eigene Dateien im
  Druckrahmen (`frame-src blob:`).

### Geprüft

Automatische Tests und Bedienung im Browser (Chromium), auch über HTTPS mit selbst ausgestelltem Zertifikat. Kamera und Hand-Scanner sind dabei
simuliert, die Etiketten aller sieben Größen als Bild mit einem Barcode-Leser gelesen, die Kasse mit nachgestellten Aufrufen geprüft. **Noch nicht erprobt:** echte
Smartphones, Safari, echte Hand-Scanner, ein DYMO-Drucker und ein echtes Kassensystem.

## [0.6.0] - 2026-12-26

**Update:** Server neu bauen, dann bringt er die neue Weboberfläche mit. Keine Migration, keine neuen Rechte.

### Hinzugefügt

**TALVIX auf dem Smartphone**

- Die Weboberfläche erkennt die Fenstergröße von selbst und passt sich laufend an, auch beim Drehen und beim Aufklappen eines
  Foldables. Offene Eingaben bleiben dabei erhalten.
- Unter 700 px Breite, und im Querformat unter 480 px Höhe, gibt es eine eigene Kopfzeile mit Easy Access, Suche und einem Menü für alles.
  Masken stehen einspaltig, Easy Access füllt den Schirm, Dialoge scrollen.
- Mit dem Finger sind Knöpfe, Felder und Listenzeilen größer. **Einmal tippen** öffnet eine Zeile, mit der Maus bleibt es beim Doppelklick.
- Belegfluss und Verwaltung sind auf schmalen Schirmen lesbar.

### Geändert

- Bis 900 px Breite zeigt die Symbolleiste nur Symbole, die Beschriftung steht im Tooltip.
- Die Desktop-App sieht aus wie bisher.

### Geprüft

Im Browser simuliert (Chromium mit Touch und passender Pixeldichte): 320, 360, 384, 390, 402, 412, 414, 430 und 440 px Breite, 700 und
768 px als Foldable und Tablet, dazu 780 × 360 und 844 × 390 im Querformat. Auf echten Geräten und in Safari ist es noch nicht erprobt.

Bedienung: [Auf dem Smartphone](docs/BENUTZERHANDBUCH.md#auf-dem-smartphone).

## [0.5.0] - 2026-12-25

**Update:** Vorher ein Backup erstellen. Beim ersten Start passt der Server die Datenbank an (Migrationen 00012 bis 00019), zurück geht es
danach nur mit diesem Backup. Bestehende Rollen erhalten neue Rechte **nicht** von selbst, siehe Update-Hinweise.

### Hinzugefügt

**Rechnungen und Belege**

- `VF01` erzeugt die Rechnung als PDF/A-3, auf Wunsch mit XRechnung (UBL oder CII) oder als ZUGFeRD.
- `MIRO` liest XRechnung und ZUGFeRD ein, vergleicht sie mit der Bestellung und nennt Abweichungen. Gebucht wird erst nach Prüfung.
- Belegablage: Anlagen an Rechnungen und Buchungsbelegen, unveränderlich und mit Prüfsumme im Audit-Log.
- Firmenprofil (`OBY6`); Anschrift, Steuerangaben und Personenkonto in `BP`.

**Steuerberatung, Prüfung und Finanzamt**

- DATEV-Export mit Buchungsstapel, Debitoren/Kreditoren und Kontenbeschriftungen (`ZDATEV`), Zuordnung der Steuerkennzeichen (`FTXP`).
- Prüferexport als ZIP mit CSV und `index.xml` (`ZGOBD`), dazu eine
  [Vorlage der Verfahrensdokumentation](docs/GOBD-VERFAHRENSDOKUMENTATION.md).
- Umsatzsteuer-Voranmeldung ermitteln (`FOTV`). Ab Werk wird nichts übermittelt. Alles dazu:
  [Finanzfunktionen für Deutschland](docs/DACH-FINANZEN.md).

**Einkauf, Verkauf und Fertigung**

- Preislisten mit Zeitraum, Staffel und Partnerpreis (`ME11`, `ME13`, `VK11`, `VK13`), Rabatte je Position und im Kopf.
- Restmengen schließen: „Endlieferung“ beim Buchen, „Rest geschlossen“ in `ME22N` und `VA02`.
- Retouren und Gutschriften von Kunden (`VA01`, `ZRET`) mit Rechnungskorrektur in `VF01` und Verrechnung in `F-28`.
- Stücklisten (`CS01` bis `CS03`), Fertigungsaufträge (`CO01` bis `CO03`) und Rückmeldung (`CO11N`), Rolle `PRODUCTION`. Alles dazu:
  [Preise, Teilmengen, Retouren und Fertigung](docs/LOGISTIK-ERWEITERT.md).

**Einführung und Betrieb**

- Datenübernahme aus CSV und XLSX für Material, Kunden, Lieferanten und Anfangsbestände, mit Probelauf ([`ZIMPORT`](docs/IMPORT.md)).
- Serverbefehle `backup`, `backup-verify` und `restore` mit Prüfsummen und Aufbewahrung, auch im Docker-Image und als CronJob im
  Helm-Chart ([BACKUP.md](docs/BACKUP.md)).
- Dateien über REST hoch- und herunterladen ([PROTOCOL.md](docs/PROTOCOL.md#dateien)).
- Release-Ablauf in GitHub Actions, vorbereitet für signierte Windows-Pakete ([CODE-SIGNING.md](docs/CODE-SIGNING.md)).

### Geändert

- Bestellung und Kundenauftrag suchen automatische Preise neu, wenn sich Menge, Material, Partner, Währung oder Datum ändern. Von Hand
  eingetragene Preise bleiben.
- `audit-verify` prüft zusätzlich jede Datei der Belegablage.
- `MM02` sperrt den Wechsel der Basismengeneinheit auch, solange das Material in Stücklisten, offenen Fertigungsaufträgen oder Preislisten
  verwendet wird.

### Behoben

- Handbuch: Ein Backup einer älteren Version lässt sich nicht über eine schon aktualisierte Datenbank einspielen. Der
  [Rückweg](docs/RUNBOOK.md#5-rollback) führt jetzt über eine leere Datenbank.

### Update-Hinweise

- **PostgreSQL 15 oder neuer** ist nötig. Die Docker-Installation nutzt 16.
- **Rechte:** Das Installationsskript ergänzt nur `FULL_ACCESS` und die Rolle `PRODUCTION`, und nur im Mandanten aus
  `TALVIX_BOOTSTRAP_TENANT`. Alles andere von Hand: [Rechte nach dem Update](docs/INSTALLATION.md#rechte-nach-dem-update).
- **Konten:** Für Fertigung und Anfangsbestände in `FB50` „Standardkonten ergänzen“ wählen (1320 und 3090).
- **Stammdaten:** Firmenprofil in `OBY6` pflegen, Personenkonten in `ZDATEV` vergeben.
- **App:** Dateifelder brauchen die Desktop-App 0.5.0. Der Browser braucht kein Update.

Schritt für Schritt: [Von 0.4.1 auf 0.5.0](docs/INSTALLATION.md#von-041-auf-050).

### Bekannte Grenzen

- **Nichts davon ist zertifiziert.** DATEV-Import und Prüfsoftware sind nicht erprobt, das XML der Voranmeldung nicht am amtlichen Schema
  2026 geprüft.
- **ELSTER:** Ohne eigenes ERiC läuft nur ein Testbetrieb, der nichts sendet. Die Anbindung an ERiC wurde nie mit dem echten ERiC geprüft. Mit
  Docker ist sie nicht vorgesehen.
- Voranmeldung nur mit dem Vordruck 2026 und nach vereinbarten Entgelten: keine Istversteuerung, keine Umsatzsteuer auf Anzahlungen, keine
  Dauerfristverlängerung, kein innergemeinschaftlicher Erwerb und kein § 13b.
- Belege in Fremdwährung fehlen in DATEV-Export und Voranmeldung.
- Keine Retouren und Gutschriften von Lieferanten. Die Fertigung bewertet ohne Löhne, Maschinenkosten und Zuschläge.
- `ZIMPORT` übernimmt keine offenen Posten, Salden, Stücklisten und Preise.
- Setup-EXE und MSI sind ohne eingerichtetes Zertifikat nicht signiert, Windows warnt beim Start.

### Sicherheit

- Backups sind nicht verschlüsselt. Nach einer Wiederherstellung gelten Sitzungen und API-Schlüssel wieder, die erst nach dem Backup
  widerrufen wurden: danach erneut widerrufen.

## [0.4.1] - 2026-12-25

Funktionen und Datenbank sind gleich wie in 0.4.0.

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

[0.6.0]: https://github.com/Seven64/talvix/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/Seven64/talvix/compare/v0.4.1...v0.5.0
[0.4.1]: https://github.com/Seven64/talvix/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/Seven64/talvix/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/Seven64/talvix/compare/v0.2.1...v0.3.0
[0.2.1]: https://github.com/Seven64/talvix/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/Seven64/talvix/releases/tag/v0.2.0
