# Preise, Teilmengen, Retouren und Fertigung

Ergänzt die Anleitungen in `docs/transactions/`. Neue Transaktionen:

| Code | Eigener Code | Aufgabe | Vorlagenrolle |
|---|---|---|---|
| VK11, VK13 | SD.PRS.010, .030 | Verkaufspreise pflegen, anzeigen | SALES (VK13 auch DISPLAY) |
| ME11, ME13 | MM.PRS.010, .030 | Einkaufspreise pflegen, anzeigen | PURCHASING (ME13 auch DISPLAY) |
| ZRET | SD.RET.010 | Retoureneingang | WAREHOUSE |
| CS01, CS02, CS03 | PP.STL.010, .020, .030 | Stückliste | PRODUCTION (CS03 auch DISPLAY) |
| CO01, CO02, CO03 | PP.AUF.010, .020, .030 | Fertigungsauftrag | PRODUCTION (CO03 auch DISPLAY) |
| CO11N | PP.RUE.010 | Rückmeldung | PRODUCTION |

Vorlagenrollen entstehen mit einem neuen Mandanten. In bestehenden Mandanten vergibt die
Verwaltung die Rechte.

## Preisfindung und Rabatte

Ein Preis gilt für ein Material, eine Währung, einen Zeitraum und ab einer Menge, allgemein
oder für einen Partner. Gesucht wird zum Belegdatum: Partnerpreis, dann allgemeine Liste,
dann Materialpreis, je Ebene die größte erreichte Staffel. Ist für den Partner keine Staffel
erreicht, zählt die nächste Ebene. Preise gelten je Basismengeneinheit; weicht die Einheit
der Position ab, muss der Preis von Hand eingetragen werden.

Die Spalte *Preisherkunft* zeigt, woher der Preis stammt. Ein geänderter Preis ist
*Manuell* und bleibt stehen. Automatische Preise werden neu gesucht, wenn sich Menge,
Material, Einheit, Partner, Währung oder Belegdatum ändern, mit Hinweis. Leeren des Preises
sucht ihn neu. Sobald eine Position geliefert oder berechnet ist, bleibt ihr Preis fest.

Rabatte gibt es je Position und im Kopf, als Prozentsatz und als Betrag (beides zusammen
möglich, erst Prozent, dann Betrag). Der Kopfrabatt wird centgenau auf die Positionen
verteilt; die Summe der Positionen ist immer der Gesamtwert. Mehr als 100 % oder ein
negativer Wert ist nicht möglich. Bewertung, Rechnungen und Belegfluss rechnen mit dem Wert
nach Rabatt. Die letzte Teilmenge nimmt den Rundungsrest: Alle Teillieferungen und
Teilrechnungen ergeben zusammen genau den Auftragswert.

## Teillieferungen und Teilrechnungen

- MIGO, VL01N, ZRET, MIRO und VF01 zeigen je Position bestellte, gelieferte, berechnete und
  offene Menge und den Status. Die Auswahl listet offene Aufträge mit der Zahl offener
  Positionen, bei Bewegungen auch mit nächstem Liefertermin und Rückstand in Tagen.
- *Endlieferung* schließt beim Buchen die Restmenge der Position. Ein Storno dieser
  Bewegung öffnet sie wieder.
- In ME22N und VA02 lässt sich eine Restmenge auch ohne Lieferung schließen und wieder
  öffnen (*Rest geschlossen*). Geschlossene Mengen zählen in MMBE nicht mehr.
- Mehr als bestellt lässt sich nicht liefern, mehr als geliefert nicht berechnen.

## Retouren und Gutschriften

VA01 kennt die Auftragsarten *Standard*, *Retoure* und *Gutschriftsanforderung*. Die beiden
letzten beziehen sich auf eine Faktura; vorgeschlagen wird, was noch offen ist.

| | Retoure | Gutschriftsanforderung |
|---|---|---|
| Ware | kommt über ZRET zurück, zum Durchschnittswert der ursprünglichen Lieferungen | keine Bewegung |
| VF01 | Rechnungskorrektur über die zurückgenommene Menge | Rechnungskorrektur sofort |

Grenzen je Position der Faktura: Mengen zählen je Auftragsart, der Wert gemeinsam. Nach
einer Gutschrift über einen Teil des Werts darf die Ware also zurückkommen, aber nur noch
zum restlichen Wert. Wer mehrere Preisnachlässe auf dieselbe Position gibt, muss die
Menge entsprechend aufteilen.

Die Rechnungskorrektur steht mit negativen Mengen und Beträgen in der Datenbank. Es gelten
Steuerkennzeichen und Steuersatz der ursprünglichen Faktura, auch wenn der Satz inzwischen
geändert wurde. Alle Korrekturen zusammen ergeben centgenau deren Steuer. Skonto gibt es
nicht. In FBL5N erscheint sie negativ. In F-28 wird sie mit offenen Rechnungen
verrechnet oder, allein ausgewählt, erstattet. Der Mahnlauf zieht offene Korrekturen ab und
mahnt nicht, wenn nichts mehr offen ist. *Alle ausgleichen* wählt Korrekturen nicht mit aus.

Eine Faktura mit wirksamer Retoure oder Gutschrift lässt sich nicht stornieren. Für
Lieferanten gibt es noch keine Retouren und Gutschriften.

## Stücklisten und Fertigung

Je Material gibt es eine Stückliste: Basismenge und Komponenten mit Menge, Ausschuss in
Prozent und Gültigkeit. Ein Material darf über keine Ebene in sich selbst enthalten sein;
geprüft wird ohne Rücksicht auf Gültigkeiten. Dienstleistungen sind nicht erlaubt.

CO01 kopiert die zum Starttermin gültigen Komponenten in den Auftrag. Spätere Änderungen
der Stückliste wirken nicht darauf. Bedarf = Menge · Auftragsmenge / Basismenge ·
(1 + Ausschuss), aufgerundet. Fehlmengen sind eine Warnung. In MMBE zählt der Auftrag als
*Bestellt*, sein offener Bedarf als *Reserviert*.

CO11N meldet eine Gutmenge zurück, auch in Teilen, und schlägt die Entnahmen anteilig vor;
sie sind änderbar. In einem Schritt werden gebucht:

| Bewegung | Soll | Haben |
|---|---|---|
| Komponentenentnahme, zum gleitenden Durchschnitt | Fertigung in Arbeit (`WIP`, 1320) | Warenbestand |
| Fertigungszugang, zum Wert dieser Entnahme | Warenbestand | Fertigung in Arbeit |

Löhne, Maschinenkosten und Zuschläge fließen nicht ein, ebenso keine Plankosten und
Abweichungen. Bestand kann nie negativ werden. Ein Doppelklick auf eine Rückmeldung
storniert sie; beide Bewegungen bekommen Gegenbelege. CO02 schließt ab, öffnet wieder und
storniert Aufträge ohne Rückmeldungen. Die Auftragsmenge ist nach dem Anlegen fest.
