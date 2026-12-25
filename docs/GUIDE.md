# Schnellstart: vom Anmelden bis zur gebuchten Rechnung

**Stand:** 2026-12-25, Version 0.5.0. Dauer: etwa 10 Minuten. Alles Weitere steht im [Benutzerhandbuch](BENUTZERHANDBUCH.md).

Sie kaufen 100 Schrauben für 2,50 EUR ein, verkaufen 40 davon für 4,00 EUR und sehen am Ende die Buchungen.
Bitte in einem Testmandanten üben: Gebuchte Belege lassen sich nicht löschen, nur stornieren.

**Das brauchen Sie:** Adresse, Mandant, Benutzername und Passwort von Ihrer Administration sowie Rechte für alle hier
genannten Transaktionen.

**Drei Regeln für alle Masken**

- **Starten:** Code ins Feld „Befehl“ oben links tippen, `Enter`. Jede Transaktion öffnet einen eigenen Tab, höchstens sechs
  zugleich. `F12` beendet die aktuelle.
- **Prüfen:** `Enter` in einem Feld prüft und ergänzt, speichert aber nichts.
- **Speichern:** „Sichern“ oder „Buchen“ unten in der Maske, oder `Strg+S`. Erst die Meldung mit „S“ bestätigt den Vorgang.

Belegnummern vergibt das System. Ihre Nummern weichen von den Beispielen ab.

## 1. Anmelden

Desktop-App starten oder die Adresse des Servers im Browser öffnen. System wählen, Mandant, Benutzer und Passwort eintragen,
„Anmelden“. Ist für Sie die Zwei-Faktor-Anmeldung aktiv, folgt die Abfrage des 6-stelligen Codes.

## 2. Konten vorbereiten (`FB50`, einmal je Mandant)

`FB50` starten und unten nachsehen, welcher Knopf erscheint:

| Knopf | Was zu tun ist |
|---|---|
| Startkontenplan anlegen | anklicken; Meldung „Startkontenplan mit … Konten angelegt“ |
| Standardkonten ergänzen | anklicken; Meldung „… Standardkonten ergänzt“ |
| keiner von beiden | nichts, die Konten sind vollständig |

## 3. Material anlegen (`MM01`)

| Feld | Eingabe |
|---|---|
| Materialnummer | `SCHRAUBE-M8` (leer lassen: Nummer wird vergeben) |
| Bezeichnung | `Sechskantschraube M8` |
| Materialart | Handelsware |
| Preis | `2,50` |

„Sichern“. Meldung: „Material SCHRAUBE-M8 wurde angelegt“.

## 4. Einkaufen

**Bestellen (`ME21N`)**

1. „Lieferant anlegen“ wählen, Name eintragen, „Sichern“. Die neue Nummer steht danach in der Bestellung.
2. In der ersten Zeile Material `SCHRAUBE-M8` (oder `F4` zum Suchen) und Menge `100` eintragen, `Enter`. Bezeichnung, Einheit
   und Preis werden ergänzt, der Gesamtwert ist 250,00.
3. „Sichern“. Meldung: „Bestellung 4500000013 angelegt, Gesamtwert 250,00 EUR“.

**Wareneingang (`MIGO`)**

1. Unter „Offen“ die Bestellung doppelt anklicken. Die offene Menge ist schon eingetragen.
2. „Buchen“. Meldung: „Wareneingang 5000000020 gebucht, Buchungsbeleg 50/2026“.

**Eingangsrechnung (`MIRO`)**

1. Unter „Offen“ die Bestellung doppelt anklicken.
2. Rechnungsnummer des Lieferanten eintragen, etwa `RE-0013`. Zur Kontrolle den Bruttobetrag `297,50` eingeben, `Enter`.
   Netto 250,00, Steuer 47,50 und Brutto 297,50 erscheinen.
3. „Buchen“. Meldung: „Eingangsrechnung 5100000007 gebucht, Buchungsbeleg 51/2026“.

## 5. Verkaufen

**Auftrag (`VA01`)**

1. „Kunde anlegen“ wählen, Name eintragen, „Sichern“.
2. Material `SCHRAUBE-M8`, Menge `40`, Preis `4,00`, `Enter`. Der Gesamtwert ist 160,00.
3. „Sichern“. Meldung: „Kundenauftrag 10 angelegt, Gesamtwert 160,00 EUR“.

**Warenausgang (`VL01N`)**

Auftrag unter „Offen“ doppelt anklicken, „Buchen“. Meldung: „Warenausgang 4900000006 gebucht, Buchungsbeleg 52/2026“.

**Faktura (`VF01`)**

Auftrag unter „Offen“ doppelt anklicken, `Enter` zeigt Netto 160,00, Steuer 30,40 und Brutto 190,40. „Buchen“. Meldung:
„Faktura 9000000006 gebucht, Buchungsbeleg 53/2026“.

## 6. Ergebnis ansehen

**Belegfluss:** In der gebuchten Faktura „Belegfluss“ wählen. Sie sehen Auftrag, Warenausgang, Faktura und die
Buchungsbelege. Ein Klick öffnet einen Beleg, „Zurück“ (`F3`) führt zurück.

![Belegfluss zur Faktura](images/belegfluss.png)

**Kontensalden (`FBL3N`):** „Ausführen“ zeigt alle bewegten Konten. In einem leeren Mandanten stehen dort nach diesen Schritten:

| Konto | Endsaldo | Bedeutung |
|---|---:|---|
| 1110 Forderungen an Kunden | 190,40 | schuldet Ihnen der Kunde |
| 1150 Vorsteuer | 47,50 | Steuer aus dem Einkauf |
| 1310 Warenbestand | 150,00 | 60 Schrauben zu 2,50 |
| 2010 Verbindlichkeiten an Lieferanten | -297,50 | schulden Sie dem Lieferanten |
| 2050 Umsatzsteuer | -30,40 | Steuer aus dem Verkauf |
| 2110 WE/RE-Verrechnung | 0,00 | Wareneingang und Rechnung gleichen sich aus |
| 4010 Umsatzerlöse | -160,00 | Verkaufserlös |
| 5010 Materialaufwand | 100,00 | 40 verkaufte Schrauben zu 2,50 |

Habensalden sind negativ. Doppelklick auf ein Konto zeigt die Einzelposten, ein weiterer den Beleg. Haben Sie beim Üben etwas
storniert, blendet „Stornierte Belege: Anzeigen“ diese Belege ein; die Endsalden bleiben gleich.

## Wenn es hakt

| Meldung | Abhilfe |
|---|---|
| Konto … fehlt | Schritt 2 nachholen |
| … ist Pflicht | Das genannte Feld ausfüllen; Pflichtfelder tragen einen Stern |
| Rechnungsbetrag … stimmt nicht mit der Summe … überein | Kontrollbetrag oder Positionen prüfen |
| Bestand reicht nicht | Erst den Wareneingang buchen oder die Menge senken |
| unbekannter Aktionscode | Schreibweise des Codes prüfen |
| keine Berechtigung für Transaktion | das Recht bei der Administration anfragen |
| Der Server kennt diese Transaktion nicht mehr | „Mit Eingaben neu öffnen“ wählen; nach einer Buchung zuerst unter „Gebucht“ nachsehen |

Zahlungen, Mahnungen und Jahresabschluss beschreibt das [Benutzerhandbuch](BENUTZERHANDBUCH.md). Das System ist keine geprüfte
Buchhaltung ([Grenzen](BENUTZERHANDBUCH.md#10-grenzen)).
