# Bestellung (ME21N, ME22N, ME23N)

**Stand:** 2026-12-25, Version 0.5.0

## Zweck

| Code | Funktion |
|---|---|
| `ME21N` | Bestellung anlegen |
| `ME22N` | Bestellung ändern oder stornieren |
| `ME23N` | Bestellung anzeigen |

Eine Bestellung hält fest, was zu welchem Preis und Termin bei einem Lieferanten bestellt wird.

## Anlegen (`ME21N`)

1. Lieferant eintragen oder mit F4 suchen. Fehlt der Lieferant noch, öffnet „Lieferant anlegen“ die Anlagemaske. Nach dem
   Sichern steht die neue Nummer im Beleg. Kopf und Positionen bleiben erhalten, auch bei „Zurück“.
2. Positionen erfassen: mit Material oder als Freitext (Bezeichnung, Menge und Einheit sind dann Pflicht).
3. `ENTER` prüft, ergänzt Bezeichnung und Einheit aus dem Material, sucht den Preis und rechnet Werte und
   Gesamtwert. Gespeichert wird dabei nichts.
4. „Sichern“ (Strg+S) prüft alle Pflichtangaben, speichert und meldet die Belegnummer. Danach erscheint eine
   leere Maske für den nächsten Beleg.

Belegnummern beginnen bei 4500000001 und werden fortlaufend vergeben.

## Ändern (`ME22N`)

1. Belegnummer eintragen und `ENTER` drücken, oder nach Nummer, Lieferantennummer oder Name suchen und eine Zeile
   doppelt anklicken. Ist die Belegnummer gefüllt, hat sie Vorrang vor der Suche. Die Liste zeigt höchstens
   100 Belege, die neuesten zuerst.
2. Kopf und Positionen ändern. Der Lieferant ist fest. Zeilen lassen sich hinzufügen und entfernen; eine Zeile, in
   der alle Eingabefelder leer sind, gilt als entfernt.
3. „Sichern“ speichert; der Beleg bleibt geöffnet. „Zurück“ führt ohne Speichern zum Einstieg und gibt den
   Beleg für andere frei.

**Stornieren:** „Stornieren“ öffnet eine Rückfrage. Erst „Storno bestätigen“ storniert den Beleg. Ungesicherte
Änderungen verfallen dabei. Ein Storno lässt sich nicht zurücknehmen; der Beleg ist danach nur noch anzeigbar.

Solange ein Beleg zum Ändern offen ist, können andere Benutzer ihn nur anzeigen.

## Anzeigen (`ME23N`)

Einstieg und Suche wie beim Ändern. Alle Felder sind schreibgeschützt.

## Felder

| Feld | Pflicht | Hinweis |
|---|---|---|
| Lieferant | ja | Wertehilfe F4; gesperrte sind beim Anlegen nicht erlaubt |
| Name | – | Anzeige |
| Belegdatum | ja | Vorgabe heute; `JJJJMMTT` oder `TT.MM.JJJJ` |
| Währung | ja | EUR, USD, CHF, GBP; beim Anlegen Vorgabe vom Lieferant, solange nicht selbst gewählt |
| Notiz | nein | höchstens 1000 Zeichen |
| Gesamtwert | – | Summe der Positionen, höchstens 999.999.999.999,99 |
| Status | – | nur Ändern und Anzeigen, wie im Belegfluss: Offen, Teilweise geliefert, Geliefert (Rechnung offen), Abgeschlossen oder Storniert |
| Pos | – | 10, 20, 30 …; bleibt beim Ändern je Zeile gleich, neue Zeilen erhalten sie beim Sichern |
| Material | nein | Wertehilfe F4 |
| Bezeichnung | ja | aus dem Material oder frei, höchstens 200 Zeichen |
| Menge | ja | größer als 0, höchstens 3 Nachkommastellen |
| Einheit | ja | aus dem Material oder Auswahl |
| Preis | siehe Hinweis | je Einheit, höchstens 2 Nachkommastellen; leer bei Freitext bedeutet 0,00 |
| Rabatt %, Rabatt (Betrag) | nein | je Position, zusammen möglich; erst Prozent, dann Betrag |
| Kopfrabatt %, Kopfrabatt (Betrag) | nein | wird centgenau auf die Positionen verteilt |
| Preisherkunft | – | Partnerpreis oder Preisliste (`ME11`), Materialpreis oder Manuell |
| Wert | – | Menge × Preis nach Rabatt der Position, kaufmännisch gerundet |
| Rest geschlossen | nein | nur beim Ändern: schließt die Restmenge oder öffnet sie wieder |
| Lieferdatum | nein | leer wird zum Belegdatum; darf nicht davor liegen |

Bezeichnung und Einheit werden nur ergänzt, wenn sie leer sind; nach einem Materialwechsel vorher leeren. Ein gefundener Preis wird neu
gesucht, wenn sich Material, Menge, Einheit, Partner, Währung oder Belegdatum ändern. Ein von Hand geänderter Preis bleibt stehen, bis das
Feld geleert wird. Regeln: [Preisfindung und Rabatte](../LOGISTIK-ERWEITERT.md#preisfindung-und-rabatte).

## Meldungen

| Meldung | Bedeutung und Abhilfe |
|---|---|
| Bestellung … angelegt / gesichert / storniert | Vorgang ist gespeichert |
| Bitte mindestens eine Position erfassen | Beleg ohne ausgefüllte Zeile |
| Zeile n (…): … | Fehler in dieser Zeile der Maske; in Klammern steht das Material oder die Bezeichnung |
| Materialpreis ist in …, der Beleg in … | Preis wird nicht übernommen. `ENTER` warnt nur, zum Sichern den Preis eintragen |
| Währung wurde laut Partnerstammdaten auf … umgestellt | Lieferant gewechselt, Preise nicht umgerechnet. „Sichern“ speichert erst beim zweiten Mal |
| Währung wurde von … auf … geändert | beim Ändern: Preise wurden nicht umgerechnet |
| Material … ist gesperrt | nicht für neue Positionen verwendbar; bestehende Positionen bleiben änderbar |
| … wird gerade von einem anderen Benutzer bearbeitet | später erneut öffnen |
| Bestellung wurde inzwischen geändert | zurückgehen und neu öffnen |
| Bestellung … ist storniert und kann nur angezeigt werden | keine Änderung mehr möglich |

## Rechte

Je Code ist die Berechtigung `transaction` / Code / `execute` nötig. „Lieferant anlegen“ und „Stornieren“ haben
keine eigene Berechtigung: Wer `ME21N` ausführen darf, darf auch Lieferanten anlegen; wer `ME22N` ausführen darf, darf
auch stornieren. Anlegen, Ändern und Stornieren stehen mit altem und neuem Stand im Audit-Protokoll.

## Grenzen

- Wareneingang und Rechnung: [logistik.md](logistik.md). Nach einer Warenbewegung sind Währung sowie Material und Einheit
  der Position fest, die Position bleibt, und die Menge darf nicht unter die gelieferte sinken. Storno geht erst wieder, wenn
  alle Bewegungen storniert sind. Preisänderungen gelten für spätere Wareneingänge.
- Keine Währungsumrechnung, kein Druck oder Versand des Belegs.
- Höchstens 500 Zeilen je Beleg.
