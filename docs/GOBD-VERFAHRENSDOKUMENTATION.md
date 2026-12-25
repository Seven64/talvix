# Verfahrensdokumentation (Vorlage)

Vorlage nach den GoBD, Abschnitt 10.1. **Sie macht den Betrieb nicht von selbst ordnungsmäßig.** Jedes Unternehmen ergänzt seine eigenen
Abläufe, prüft den Text mit dem Steuerberater und hält ihn aktuell. Stellen in `[…]` ausfüllen. Die Angaben zum System beschreiben, was
TALVIX tut, und gelten für die Version, mit der diese Datei ausgeliefert wurde.

| | |
|---|---|
| Unternehmen | […] |
| Verantwortlich | […] |
| TALVIX-Version | […] |
| Gültig ab | […] |
| Stand dieser Dokumentation | […] |

## 1. Allgemeine Beschreibung

- Geschäftstätigkeit und Standorte: […]
- Prozesse in TALVIX: […] (z. B. Einkauf, Verkauf, Lager, Hauptbuch, Zahlungen)
- Vor- und Nebensysteme (Kasse, Lohn, Onlineshop, Bank): […]
- Steuerberater und Datenaustausch: […]

## 2. Anwenderdokumentation

### 2.1 Vom Geschäftsvorfall zum Beleg

| Vorgang | Transaktion | Ergebnis | Zuständig |
|---|---|---|---|
| Bestellung | `ME21N` | noch keine Buchung | […] |
| Wareneingang | `MIGO` | Bestand an WE/RE-Verrechnung | […] |
| Eingangsrechnung | `MIRO` | Verrechnung und Vorsteuer an Verbindlichkeiten | […] |
| Kundenauftrag | `VA01` | noch keine Buchung | […] |
| Warenausgang | `VL01N` | Wareneinsatz an Bestand | […] |
| Ausgangsrechnung | `VF01` | Forderung an Erlös und Umsatzsteuer, Rechnungsdatei | […] |
| Zahlung | `F-28`, `F-53` | Ausgleich offener Rechnungen, Skonto mit Steuerkorrektur | […] |
| Sonstige Buchung | `FB50` | Beleg im Hauptbuch | […] |
| Voranmeldung | `FOTV` | Kennzahlen, Übermittlung nur mit eigener Einrichtung | […] |

`FLOW` und die Funktion „Belegfluss“ zeigen, wie die Belege zusammenhängen, in beide Richtungen.

### 2.2 Eingang und Ablage von Belegen

- Papierbelege: Eingang […], Prüfung […], Digitalisierung mit […], Vernichtung nach […]
- Elektronische Rechnungen: Eingang über […]. Aufzubewahren ist die Datei, wie sie ankam.
- Wer legt sie wann in TALVIX ab: […]

Systemverhalten: In `MIRO` eingelesene E-Rechnungen kommen beim Buchen unverändert in die Ablage. Andere Dateien fügt der Benutzer am Beleg
hinzu. **TALVIX erzwingt keine Anlage** und prüft nicht, ob ein Scan lesbar oder vollständig ist.

### 2.3 Fristen

Erfassung von Belegen binnen […] Tagen, Abschluss der Periode bis […], Sperre in `OB52` durch […].

## 3. Technische Systemdokumentation

- Server (Go), Datenbank PostgreSQL, Clients für Windows, macOS und Linux sowie Browser
- Betrieb: […] (eigener Server, Rechenzentrum, Betreiber)
- Verschlüsselung der Übertragung: […]
- Mandanten: Jede Tabelle trägt den Mandanten. Die Datenbank trennt sie zusätzlich mit Row-Level Security, sofern der Server mit einer Rolle
  ohne Sonderrechte läuft (`TALVIX_REQUIRE_RLS`).

### 3.1 Unveränderbarkeit

- Buchungsbelege, Rechnungen, Warenbewegungen, Zahlungen und Anlagen lassen sich über die Anwendung nicht ändern oder löschen. Trigger in
  der Datenbank weisen es ab. Ausnahmen sind Statusangaben wie „storniert“.
- Das Audit-Log hat keinen solchen Trigger. Die Anwendung schreibt es nur fort, Änderungen macht die Hash-Kette erkennbar (3.3).
- Korrigiert wird durch einen Gegenbeleg. Original und Storno bleiben sichtbar und verweisen aufeinander.
- Stammdaten sind änderbar. Jede Änderung steht mit altem und neuem Stand im Audit-Log.
- **Grenze:** Wer die Datenbank als Superuser verwaltet, kann Trigger umgehen. Das verhindert TALVIX nicht, es macht Änderungen an Audit-Log
  und Anlagen aber weitgehend erkennbar (3.3). Änderungen direkt an Buchungszeilen erkennt die Prüfung nicht. Zugriff auf die Datenbank haben: […]

### 3.2 Belegnummern und Zeitbezug

- Buchungsbelege sind je Geschäftsjahr fortlaufend nummeriert. Die Nummer entsteht in derselben Datenbanktransaktion wie der Beleg.
- Jeder Beleg trägt Belegdatum, Buchungsdatum, Erfassungszeitpunkt und Benutzer.
- Gesperrte Perioden (`OB52`) weisen Buchungen und Stornos ab.
- Soll und Haben müssen gleich sein, sonst wird nicht gebucht.

### 3.3 Protokoll und Prüfung

Das Audit-Log hält Zeitpunkt (UTC), Benutzer, Aktion, Objekt sowie alten und neuen Stand fest. Jeder Eintrag enthält den Hash des vorigen. Der
SHA-256 jeder abgelegten Datei steht im Eintrag ihres Belegs.

`server audit-verify` rechnet Kette und Dateien nach. Intervall: […], zuständig: […], Nachweis: […]

Wer alle Einträge ab einer Stelle neu berechnet oder die letzten entfernt, fällt so nicht auf. Dagegen hilft, den letzten Hash regelmäßig
außerhalb des Systems aufzubewahren: […]

### 3.4 Schnittstellen

| Ausgabe | Transaktion | Nachweis |
|---|---|---|
| DATEV-Dateien | `ZDATEV` | Audit-Log mit Zeitraum, Anzahl, SHA-256 |
| Prüferexport | `ZGOBD` | Audit-Log und `SHA256SUMS.txt` im ZIP |
| Voranmeldung | `FOTV` | Datensatz, Status und Transferticket in der Datenbank |

Weitere Connectoren und Importe: […]

## 4. Betriebsdokumentation

### 4.1 Zugriff

- Anmeldung mit Benutzername und Passwort, wahlweise über Verzeichnisdienst oder Single Sign-On: […]
- Rechte hängen an Rollen und gelten je Transaktion. Anlage und Entzug durch: […]
- Funktionstrennung: […] TALVIX erzwingt kein Vier-Augen-Prinzip bei Buchungen.

### 4.2 Datensicherung

Verfahren siehe [BACKUP.md](BACKUP.md). Intervall: […], Ziel: […], Aufbewahrung: […], letzte Probe der Wiederherstellung: […]

### 4.3 Aufbewahrung

- Fristen legt das Unternehmen fest: […] (Bücher und Abschlüsse, Buchungsbelege, Handelsbriefe)
- TALVIX löscht gebuchte Belege und Anlagen nicht, auch nicht nach Fristablauf. Exporte und nicht verwendete Uploads verfallen nach 7 Tagen.
- Bei Systemwechsel oder Abschaltung: […]

### 4.4 Änderungen am System

Updates spielt […] ein, nach Test auf […]. Versionen und Datum: […]. Nach jedem Update: `server audit-verify`.

## 5. Datenzugriff der Finanzverwaltung

| Zugriff | Umsetzung |
|---|---|
| Z1 unmittelbar | eigener Benutzer mit einer Rolle, die nur Anzeigetransaktionen enthält: […] |
| Z2 mittelbar | Auswertung durch […] nach Vorgabe des Prüfers |
| Z3 Überlassung | `ZGOBD`, Inhalt siehe [DACH-FINANZEN.md](DACH-FINANZEN.md#prüferexport-zgobd) |

Der Export enthält personenbezogene Daten und das Audit-Log. Übergabe an […] auf […], verschlüsselt mit […].

## 6. Internes Kontrollsystem

| Kontrolle | Häufigkeit | Zuständig | Nachweis |
|---|---|---|---|
| Offene Posten abstimmen (`FBL5N`, `FBL1N`) | […] | […] | […] |
| Verrechnungskonto WE/RE prüfen | […] | […] | […] |
| Bank mit Kontoauszug abstimmen | […] | […] | […] |
| Steuerkonten mit Voranmeldung abstimmen | […] | […] | […] |
| Rechte der Benutzer prüfen | […] | […] | […] |
| `audit-verify` und Backup-Protokoll | […] | […] | […] |

## 7. Änderungshistorie

| Datum | Version | Änderung | Freigabe |
|---|---|---|---|
| […] | […] | […] | […] |
