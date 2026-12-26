# Materialstamm und Etiketten: MM01, MM02, MM03, ZLABEL

**Stand:** 2026-12-26. Allgemeine Bedienung: [TRANSACTIONS.md](../TRANSACTIONS.md).

| Code | Zweck |
|---|---|
| MM01 | Material anlegen |
| MM02 | Material ändern, sperren, entsperren |
| MM03 | Material anzeigen |
| ZLABEL | Etiketten mit Barcode drucken |

## Material anlegen (MM01)

1. MM01 starten.
2. Materialnummer eingeben oder leer lassen. Leer vergibt das System die nächste freie Nummer ab 1000001.
3. Bezeichnung und weitere Felder ausfüllen.
4. Sichern (Strg+S). Die Meldung nennt die Nummer, danach steht eine leere Maske für das nächste Material bereit.

Die Eingabetaste prüft die Eingaben, speichert aber nichts.

Das Symbol neben „Barcode“ liest den Code mit der Kamera ein, siehe [SMARTPHONE.md](../SMARTPHONE.md).

Nach dem Sichern druckt „Etikett drucken“ das Etikett zum neuen Material.

Beim Scannen geht es noch kürzer: Ist ein Code unbekannt, öffnet [`ZSCAN`](logistik.md#produkt-nachschlagen-und-anlegen) die Maske zum Anlegen und trägt
den Barcode schon ein.

Viele Materialien auf einmal übernimmt [`ZIMPORT`](../IMPORT.md).

## Material ändern (MM02)

1. MM02 starten und Materialnummer eingeben (Wertehilfe F4), dann Eingabetaste.
   Alternativ einen Teil der Nummer oder Bezeichnung oder den ganzen Barcode unter „Suche“ eingeben, Eingabetaste drücken und die Zeile
   in der Trefferliste doppelklicken. „Suchen“ ohne Suchbegriff listet alle Materialien.
   Sind Nummer und Suche gefüllt, öffnet die Eingabetaste die Nummer.
2. Felder ändern. Die Materialnummer ist fest.
3. Sichern (Strg+S). Die Maske bleibt mit dem neuen Stand geöffnet.
4. Zurück (F3) führt zur Einstiegsmaske und gibt das Material für andere frei. Vor dem Verwerfen
   ungesicherter Eingaben fragt die Anwendung nach.

„Sperren“ und „Entsperren“ wirken sofort, ohne Sichern. Sie speichern nur das Sperrkennzeichen; andere offene
Eingaben bleiben in der Maske stehen und müssen gesichert werden.

## Material anzeigen (MM03)

Einstieg und Suche wie bei MM02. Alle Felder sind schreibgeschützt. Zusätzlich erscheint, wer das Material wann
angelegt und zuletzt geändert hat.

## Etiketten drucken (ZLABEL)

Aufkleber für die eigenen Produkte. Beim Scannen führen sie zurück zum Material.

![Etiketten erzeugen und drucken, darunter das fertige Etikett](../images/etiketten.png)

1. ZLABEL starten, oder „Etikett drucken“ in `MM01`, `MM03` oder beim Nachschlagen in `ZSCAN` wählen.
2. Materialien scannen oder Nummern eintippen, je Material die Anzahl eintragen. 0 entfernt eine Zeile.
3. Bei „Etikett“ die Größe der eingelegten Rolle wählen.
4. „Etiketten erzeugen“, dann „Drucken“. Auf dem Handy und in älteren Browsern die PDF-Datei herunterladen und von dort drucken.
5. Im Druckdialog den Etikettendrucker, **dieselbe Etikettengröße** und **100 %** („Tatsächliche Größe“) wählen. „An Seite anpassen“ verkleinert die
   Striche, dann liest sie nicht mehr jeder Scanner.

| DYMO-Nummer | Größe | Geeignet für |
|---|---|---|
| 11354 | 57 × 32 mm | Vorgabe, die meisten Artikel |
| 99012 | 89 × 36 mm | lange Bezeichnungen und Codes |
| 99010 | 89 × 28 mm | Regale |
| 11352 | 54 × 25 mm | kleine Artikel |
| 11355 | 51 × 19 mm | sehr kleine Artikel, kurze Codes |
| 99015 | 70 × 54 mm | Kisten |
| 99014 | 101 × 54 mm | Kartons |

- Auf dem Etikett stehen Bezeichnung, Strichcode, der Code als Text und die Materialnummer.
- Hat das Material einen Barcode, wird dieser gedruckt: 13 oder 8 Ziffern mit richtiger Prüfziffer als EAN, alles andere als Code 128. Ohne Barcode
  steht die Materialnummer als Code 128 darauf. Beides findet jeder Scan in TALVIX.
- Passt ein Code nicht lesbar auf die Größe, lehnt TALVIX sie ab und verlangt ein größeres Etikett.
- Jedes Etikett ist eine Seite der PDF-Datei. Andere Drucker gehen auch, wenn sie eine dieser Größen bedrucken. Ein Treiber oder Programm von
  DYMO spricht TALVIX nicht direkt an.
- Höchstens 500 Etiketten auf einmal. Zuerst eines zur Probe drucken und scannen.

## Felder

| Feld | Pflicht | Regeln |
|---|---|---|
| Materialnummer | nein | höchstens 18 Zeichen: A-Z, 0-9 und `- _ . /`; Kleinbuchstaben werden umgewandelt; eindeutig je Mandant |
| Bezeichnung | ja | höchstens 80 Zeichen |
| Materialart | ja | Rohstoff, Halbfabrikat, Fertigerzeugnis, Handelsware, Dienstleistung (Vorgabe: Rohstoff) |
| Warengruppe | nein | höchstens 20 Zeichen, freier Text |
| Barcode | nein | Code auf der Ware oder Verpackung, höchstens 80 Zeichen ohne Umlaute; eindeutig je Mandant und nicht die Nummer eines anderen Materials. Ein UPC-Code mit 12 Ziffern wird als EAN-13 mit führender 0 gespeichert |
| Basismengeneinheit | ja | Auswahlliste (Vorgabe: Stück) |
| Preis | nein | 0 oder größer, höchstens 2 Nachkommastellen; leer ergibt 0. Gilt, wenn keine Preisliste passt |
| Währung | ja | EUR, USD, CHF, GBP (Vorgabe: EUR) |
| Nettogewicht | nein | 0 oder größer, höchstens 3 Nachkommastellen; leer ergibt 0 |
| Gewichtseinheit | ja | Kilogramm oder Gramm (Vorgabe: Kilogramm) |
| Notiz | nein | mehrzeilig, höchstens 4000 Zeichen |
| Sperrkennzeichen | – | nur MM02 und MM03; in MM02 über „Sperren“/„Entsperren“ |
| Angelegt/Geändert am, von | – | nur MM03; Zeitzone des Servers |

Zahlen: `1234,5`, `1234.5` oder `1.234,50`. Ein einzelner Punkt ohne Komma gilt als Dezimalzeichen.

## Meldungen

| Meldung | Bedeutung |
|---|---|
| Material … wurde angelegt / geändert / gesperrt / entsperrt | gespeichert |
| Es wurden keine Änderungen vorgenommen | nichts geschrieben |
| Die übrigen Änderungen sind noch nicht gesichert | Sperrkennzeichen gespeichert, andere Eingaben noch offen |
| Material … ist bereits vorhanden | andere Nummer wählen oder Feld leer lassen |
| Barcode … gehört schon zu einem anderen Material | mit der Suche nach dem Barcode das andere Material finden |
| Barcode … von Material … ist zugleich die Nummer von Material … | anderen Barcode oder andere Nummer verwenden; beim Scannen wäre sonst unklar, welches gemeint ist |
| Material … ist nicht vorhanden | Nummer prüfen oder suchen |
| … wird gerade von einem anderen Benutzer bearbeitet | später erneut versuchen; MM03 ist weiterhin möglich |
| Material … wurde inzwischen geändert | nichts gespeichert; zurückgehen, neu öffnen und Änderung wiederholen |
| Material … wird in Stücklisten, offenen Fertigungsaufträgen oder Preislisten verwendet … | als Komponente oder in der Preisliste zuerst dort entfernen. Eine eigene Stückliste lässt sich nicht löschen: dann ein neues Material anlegen |
| Es gibt mehr als 100 Treffer | Suche eingrenzen |

## Rechte

Je Aktionscode ist das Recht `transaction` / `MM01`, `MM02`, `MM03` oder `ZLABEL` / `execute` nötig. „Etikett drucken“ erscheint nur mit dem
Recht auf `ZLABEL`. Es wird bei jedem
Dialogschritt geprüft. MM02 schließt Sperren und Entsperren ein.

Anlegen, Ändern, Sperren und Entsperren stehen im Audit-Log, ab der ersten Änderung mit altem und neuem Stand.

## Grenzen

- Materialien lassen sich nicht löschen, nur sperren. Gesperrte Materialien fehlen in der Wertehilfe der
  Belege und werden bei der gemeinsamen Materialprüfung abgelehnt. MM02 und MM03 zeigen sie weiterhin.
- Trefferliste und Wertehilfe zeigen höchstens 100 Einträge.
- Bestand steht in `MMBE` ([logistik.md](logistik.md)). Nach der ersten Warenbewegung sind Basismengeneinheit und der Wechsel
  zu oder von „Dienstleistung“ gesperrt, ebenso solange das Material in einer Stückliste, einem offenen Fertigungsauftrag oder einer
  Preisliste steht: Mengen und Preise dort gelten je Basismengeneinheit.
- Ein Barcode je Material. Karton und Einzelstück mit eigenen Codes: „Menge je Scan“ in [`ZSCAN`](logistik.md#ware-scannen-zscan) anpassen.
- Keine Umrechnung von Einheiten, keine Prüfung der Warengruppe gegen eine Liste.
- Die Änderungshistorie ist in MM03 nicht einsehbar, nur Anlage und letzte Änderung.
