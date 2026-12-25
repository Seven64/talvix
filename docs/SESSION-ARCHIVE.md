# Archiv der Entwicklungssitzung zu 0.5.0

**Stand:** 2026-12-25. Für alle, die an TALVIX weiterarbeiten: was entschieden wurde, warum, was geprüft ist und was offen bleibt. Bedienung und
Betrieb stehen in den Handbüchern, die Änderungen im [CHANGELOG](../CHANGELOG.md).

## Umfang

| Teil | Inhalt | Fachdokument |
|---|---|---|
| Finanzen | Firmenprofil, Belegablage, PDF und E-Rechnung, DATEV-Export, Prüferexport, Voranmeldung | [DACH-FINANZEN.md](DACH-FINANZEN.md) |
| Logistik | Preisfindung, Rabatte, Restmengen, Retouren, Gutschriften | [LOGISTIK-ERWEITERT.md](LOGISTIK-ERWEITERT.md) |
| Fertigung | Stücklisten, Fertigungsaufträge, Rückmeldung | [LOGISTIK-ERWEITERT.md](LOGISTIK-ERWEITERT.md#stücklisten-und-fertigung) |
| Einführung | Datenübernahme aus CSV und XLSX | [IMPORT.md](IMPORT.md) |
| Betrieb | Backup, Prüfung und Restore, Release mit vorbereiteter Signatur | [BACKUP.md](BACKUP.md), [CODE-SIGNING.md](CODE-SIGNING.md) |

## Entscheidungen

| Entscheidung | Grund |
|---|---|
| Rechnung wird gebucht, auch wenn Angaben für das PDF oder die E-Rechnung fehlen | Buchen darf nicht an Stammdaten hängen. Die Meldung nennt, was fehlt; die Datei entsteht danach |
| Abgelegte Dateien sind nicht ersetzbar, ihr SHA-256 steht im Audit-Log | Nur so kann `audit-verify` eine Änderung an der Datenbank vorbei erkennen |
| `MIRO` füllt aus der E-Rechnung nur die Maske | Fremde Daten buchen nie von selbst |
| DATEV-Export ohne vollständige Zuordnung liefert keine Datei | Eine lückenhafte Datei fällt beim Import womöglich nicht auf |
| BU-Schlüssel nur, wenn DATEV daraus dieselbe Steuer errechnet, sonst direkt auf das Steuerkonto | Die Salden müssen auf den Cent mit dem Hauptbuch übereinstimmen |
| `A00` ist in `FTXP` nicht vorbelegt | Steuerfrei, nicht steuerbar und Steuerschuld des Empfängers gehören in verschiedene Kennzahlen |
| ELSTER ab Werk als `MOCK`, echte Abgabe nur mit `TALVIX_ELSTER_TEST=false` | Niemand soll versehentlich abgeben. ERiC wird nicht mitgeliefert |
| ERiC über ein eigenes Hilfsprogramm statt im Serverprozess | Fremder nativer Code bleibt getrennt, die PIN steht nur im Auftrag auf der Standardeingabe |
| Unklarer Ausgang einer Übermittlung wird nicht wiederholt | Eine doppelte Abgabe wiegt schwerer als eine Rückfrage |
| Rechnungskorrektur als eigene Rechnung mit negativen Beträgen und den Steuersätzen der Faktura | Offene Posten, Steuer und Belegfluss rechnen ohne Sonderweg |
| Kopfrabatt wird auf die Positionen verteilt, die letzte Teilmenge nimmt den Rest | Teillieferungen und Teilrechnungen ergeben genau den Auftragswert |
| Fertigung nur mit Materialwert | Ohne Zeiterfassung wären Löhne und Zuschläge erfunden |
| Import: Probelauf Pflicht, alles oder nichts, nie überschreiben | Ein halber Import ist schwerer zu bereinigen als ein abgelehnter |
| Backup als eigener Serverbefehl in eigenem Format | Das Docker-Image enthält kein `pg_dump`; so sind Prüfsummen und Audit-Ketten Teil des Backups |
| Backups unverschlüsselt | Schlüsselverwaltung gehört zum Betreiber; dokumentiert ist die Verschlüsselung mit einem eigenen Werkzeug |
| Vorhandene Rollen bleiben beim Update unverändert | Sie gehören dem Mandanten. Folge: neue Rechte sind [von Hand](INSTALLATION.md#rechte-nach-dem-update) zu vergeben |
| Signatur ist optional: ohne Secret unsigniert mit Hinweis, mit Secret Abbruch bei jedem Fehler | Releases bleiben ohne Zertifikat möglich, eine gescheiterte Signatur fällt trotzdem auf |

## Architektur

- Dateien liegen in PostgreSQL (`stored_file`), nicht im Dateisystem: Mandantentrennung, Transaktion und Backup gelten ohne Zusatz. Hoch- und
  Herunterladen läuft über REST, weil WebSocket-Nachrichten auf 1 MiB begrenzt sind.
- PDF/A, E-Rechnung und DATEV-Format sind eigene Pakete ohne Datenbankzugriff (`server/internal/pdfa`, `einvoice`, `datev`).
- Alle neuen Tabellen haben Row-Level Security und Fremdschlüssel über den Mandanten. Geld rechnet in Cent, Mengen in Tausendsteln, beides
  ganzzahlig.
- Die Migrationen 00012 bis 00019 brauchen PostgreSQL 15 (`UNIQUE NULLS NOT DISTINCT` in 00017).

## Prüfstand

| Bereich | Geprüft | Nicht geprüft |
|---|---|---|
| Gesamtablauf | Import, Einkauf, Fertigung, Verkauf, Retoure, Zahlung, DATEV, Prüferexport, Voranmeldung und Belegablage in einem Test | Bedienung dieser Kette in der Oberfläche |
| E-Rechnung | eigene Regeln und Tests; Beispielrechnungen in der CI mit veraPDF und KoSIT | Annahme durch echte Empfängerportale |
| DATEV | Salden aus dem Buchungsstapel gleichen dem Hauptbuch, SKR03 und SKR04 | Import in DATEV |
| Prüferexport | `index.xml` gegen CSV, Summen gegen Hauptbuch | Prüfsoftware |
| Voranmeldung | Kennzahlen, Aufbau der Datei | amtliches Schema 2026 |
| ELSTER | `MOCK` und ein Ersatzprogramm für ERiC | echtes ERiC, echte Übermittlung |
| Backup | Befehle gegen eine echte Datenbank | Docker-Rauchtest und CronJob nur in der CI vorgesehen |
| Rückweg auf 0.4.1 | altes Backup in eine leere Datenbank | der ganze Ablauf mit Docker |
| Signatur | Skript und Ablauf ohne Secret nur gelesen | SignPath, Release-Lauf auf GitHub |

Beim Abschluss gefundene und behobene Fehler: `MIRO` verglich E-Rechnungen mit dem Listenpreis statt mit dem rabattierten Bestellwert. `MM02`
ließ den Wechsel der Einheit zu, obwohl Stücklisten oder Preise sie benutzten. Das Runbook beschrieb einen Rückweg, der nach Migrationen scheitert.

## Offen

- Zugang zu SignPath, Zertifikat und ein Probelauf des Release-Workflows.
- ERiC, Hersteller-ID, Hilfsprogramm und Abgleich mit dem Schema 2026. Vordrucke für andere Jahre.
- Abnahme von Kontenzuordnung und Exporten durch eine Steuerberatung.
- `docker-compose.yml` reicht `TALVIX_ELSTER_*`, `TALVIX_ERIC_*` und `TALVIX_GDPDU_DTD` nicht weiter.
- Es gibt keinen Befehl, der neue Rechte in bestehende Vorlagenrollen übernimmt.
- `restore.*` sollte eine neuere Zieldatenbank vor dem Stoppen des Servers erkennen und den Weg über die leere Datenbank nennen.
- Istversteuerung, Steuer auf Anzahlungen, § 13b, Retouren an Lieferanten, Fremdwährung in den Exporten.
- `server/proto/openapi.yaml` ist von Hand gepflegt und unvollständig, kein Test hält sie gegen die Routen.
