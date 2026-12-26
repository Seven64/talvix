# Bestand, Lieferung und Rechnung (MIGO, MIRO, VL01N, VF01, ZSCAN, MB1C, MB1A, MMBE, MB51)

**Stand:** 2026-12-26

| Code | Funktion | Buchung (Soll an Haben) |
|---|---|---|
| `MIGO` | Wareneingang zur Bestellung | Warenbestand an WE/RE-Verrechnung |
| `MIRO` | Eingangsrechnung zur Bestellung | WE/RE-Verrechnung, Vorsteuer an Verbindlichkeiten |
| `VL01N` | Warenausgang zum Kundenauftrag | Wareneinsatz an Warenbestand |
| `VF01` | Faktura zum Kundenauftrag | Forderungen an Erlöse, Umsatzsteuer |
| `ZSCAN` | Ware scannen, mit oder ohne Bestellung und Auftrag | wie der gewählte Vorgang |
| `MB1C` | Wareneingang ohne Bestellung | Warenbestand an Ertrag |
| `MB1A` | Warenausgang ohne Auftrag | Aufwand an Warenbestand |
| `MMBE` | Bestandsübersicht | – |
| `MB51` | Materialbewegungen | – |

Retoureneingang (`ZRET`), Fertigung (`CO11N`), Preise und Rabatte: [LOGISTIK-ERWEITERT.md](../LOGISTIK-ERWEITERT.md).
PDF, XRechnung und ZUGFeRD in `VF01` und `MIRO`: [DACH-FINANZEN.md](../DACH-FINANZEN.md#ausgangsrechnung-vf01).

Voraussetzung sind die Standardkonten: in `FB50` „Startkontenplan anlegen“ oder, wenn schon Konten bestehen,
„Standardkonten ergänzen“.

## Buchen (`MIGO`, `MIRO`, `VL01N`, `VF01`)

1. Auftragsnummer eintragen oder in „Offen“ doppelt anklicken. Es erscheinen nur Positionen mit offener Menge.
2. Mengen prüfen. Vorgabe ist die offene Menge; leer oder 0 heißt: Position nicht buchen. Teilmengen sind erlaubt.
3. `ENTER` prüft und rechnet, „Buchen“ (Strg+S) bucht und zeigt den Beleg.

„Endlieferung“ auf „Ja“ schließt beim Buchen einer Warenbewegung die Restmenge der Position. Das Storno dieser Bewegung öffnet sie wieder.

| Vorgang | Erlaubte Menge |
|---|---|
| Wareneingang | bestellt − geliefert, keine Überlieferung |
| Warenausgang | beauftragt − geliefert, höchstens der freie Bestand |
| Rechnung, Faktura | geliefert − berechnet |

`MIRO` verlangt die Rechnungsnummer des Lieferanten. Sie darf je Lieferant nur einmal wirksam sein (Groß- und
Kleinschreibung egal), nach einem Storno wieder. Ist „Rechnungsbetrag brutto (Kontrolle)“ gefüllt, muss er genau zur Summe
passen. Der Nettobetrag je Position ist änderbar; ein nur vorgeschlagener Betrag folgt der Menge, auch direkt beim Buchen.

`VF01` bucht zu Retouren und Gutschriftsanforderungen aus `VA01` eine Rechnungskorrektur statt einer Faktura.

## Ware scannen (`ZSCAN`)

Bedienung mit dem Handy Schritt für Schritt: [SMARTPHONE.md](../SMARTPHONE.md).

1. Vorgang wählen. Angeboten wird nur, wofür Sie das Recht haben.
2. Bestellung oder Kundenauftrag öffnen: Nummer scannen, eintippen oder in der Liste wählen. Ohne Bestellung und Auftrag entfällt der Schritt.
3. Codes scannen. Jeder Scan zählt „Menge je Scan“ dazu; der Wert gilt, bis Sie ihn ändern. „Gezählt“ lässt sich auch von Hand berichtigen.
4. „Buchen“. Erst jetzt entsteht ein Beleg, vorher ist nichts gespeichert.

- Gesucht wird zuerst im Feld „Barcode“ des Materialstamms, dann nach der Materialnummer. Zwölfstellige UPC-Codes gelten als EAN-13 mit führender Null.
- Anders als in `MIGO` und `VL01N` ist nichts vorbelegt: Gebucht wird nur, was gezählt ist.
- Steht ein Material mehrfach in der Bestellung, füllt der Scan die Positionen der Reihe nach. Mehr als offen ist, lässt sich nicht zählen.
- Ein eingetippter, aber noch nicht gezählter Code hält das Buchen auf.
- „Endlieferung“ gibt es nur in `MIGO` und `VL01N`.

Gebucht, bewertet und storniert wird wie in `MIGO`, `VL01N`, `MB1C` und `MB1A`. Die Belege sind dieselben.

| Eingabe | Voraussetzung |
|---|---|
| Kamera | Browser und HTTPS (oder `localhost`), siehe [Kamera](../INSTALLATION.md#kamera-für-den-barcode-scanner) |
| Foto des Codes | Browser, auch ohne HTTPS |
| Hand-Scanner per USB oder Bluetooth | muss wie eine Tastatur tippen und mit `Enter` abschließen, siehe [Hand-Scanner](#hand-scanner). Auch in der Windows-App |
| Eintippen | immer |

Gelesen werden EAN-13, EAN-8, UPC, Code 128, Code 39, Code 93, ITF-14, DataBar, QR-Code, Data Matrix und PDF417. Die Erkennung läuft im
Browser, Bilder verlassen das Gerät nicht. Inhalte von GS1-Codes (Charge, Gewicht, Haltbarkeit) wertet TALVIX nicht aus.

### Produkt nachschlagen und anlegen

- **Nachschlagen** (Recht auf `MM03`): Code scannen, TALVIX zeigt Stammdaten, Preis und mit Recht auf `MMBE` den Bestand. Das geht direkt im Menü
  von `ZSCAN`, ohne einen Vorgang zu wählen. Von dort führen „Etikett drucken“ und „Material anlegen“ weiter.
- **Anlegen** (Recht auf `MM01`): Ist der Code unbekannt, öffnet sich die Anlagemaske mit dem gescannten Barcode. Bezeichnung ergänzen, „Sichern“.
  „Zurück“ bricht ab. Das gilt auch beim Zählen in `MB1C`: Danach geht es dort weiter, das neue Produkt ist schon gezählt.
- Ohne Recht auf `MM01`, beim Zählen zu Bestellung oder Auftrag und in `MB1A` bleibt es bei der Meldung „Zu … gibt es kein Material“.

### Hand-Scanner

USB-, Funk- und Bluetooth-Scanner aller Hersteller funktionieren ohne Treiber, wenn sie wie eine Tastatur tippen (Werkseinstellung der meisten
Geräte) und zum Schluss `Enter` senden.

- Der Cursor muss nicht im Feld stehen: TALVIX erkennt den Scanner am Tempo und lenkt den Code in das Scanfeld der offenen Transaktion.
- Ist keine Transaktion offen, öffnet ein Scan `ZSCAN` und zeigt das Produkt.
- Steht der Cursor in einem Feld für Codes, etwa „Barcode“ in `MM01`, bleibt der Code dort. In Passwortfelder und offene Dialoge greift TALVIX nicht ein.
- Kommen vertauschte Zeichen an, etwa `y` statt `z` oder `ß` statt `-`: am Scanner die Tastatur auf Deutsch stellen, wie am Computer. Der Code
  dafür steht in der Anleitung des Scanners.
- Stockt die Übertragung mitten im Code, etwa bei schwachem Funk, übernimmt TALVIX keinen halben Code: Ohne Ton noch einmal scannen.
- Erkannt werden Codes ab 4 Zeichen. Kürzere und sehr langsam gesendete Codes mit dem Cursor im Scanfeld lesen.

## Ohne Bestellung oder Auftrag (`MB1C`, `MB1A`)

Für Muster, Funde, Bruch oder Eigenverbrauch. Material scannen oder eintippen, Menge prüfen, „Grund“ ausfüllen, „Buchen“.
Menge 0 entfernt eine Zeile. „Belege“ zeigt gebuchte Belege; dort lassen sie sich stornieren.

| | `MB1C` Eingang | `MB1A` Ausgang |
|---|---|---|
| Wert | „Preis je Einheit“; leer: gleitender Durchschnitt, ohne Bestand der Preis aus dem Materialstamm. 0 heißt: ohne Wert, mit Warnung und ohne Buchungsbeleg | gleitender Durchschnitt |
| Gegenkonto | `FREE_RECEIPT`, Vorgabe 4510 | `FREE_ISSUE`, Vorgabe 5910 |
| Menge | beliebig | höchstens der freie Bestand |
| Gesperrtes Material | nein | ja, damit Restbestände abgehen können |

Der Grund ist Pflicht und steht im Beleg, im Prüferexport und im Audit-Protokoll. Umsatzsteuer bucht TALVIX hier nicht. Bei Entnahmen für
private Zwecke, Geschenken und Mustern kann sie anfallen: vorher mit der Steuerberatung klären.

## Stornieren

Beleg öffnen (Nummer oder „Gebucht“), „Stornieren“, Datum prüfen, „Storno buchen“. Es entsteht ein Gegenbeleg; gelöscht wird
nie. Eine Warenbewegung mit nachfolgender, nicht stornierter Rechnung zur selben Position ist gesperrt. Zuerst die Rechnung stornieren.
Buchungsbelege dieser Vorgänge lassen sich in `FBL3N` nicht einzeln stornieren.

In `MIRO` und `VF01` fehlen stornierte Rechnungen und ihre Stornobelege in der Liste „Gebucht“. „Stornierte Belege“ auf
„Anzeigen“ blendet sie ein.

## Belegfluss

„Belegfluss“ (`FLOW`) gibt es unter anderem in `ME23N`, `VA03`, allen vier Vorgängen, `MB51` und `FBL3N`. Doppelklick zeigt einen Beleg lesend,
„Zurück“ führt zurück. Belege ohne Anzeigerecht fehlen; die Maske weist darauf hin.

| Belegart | Eines dieser Rechte genügt |
|---|---|
| Bestellung / Kundenauftrag, Retoure, Gutschriftsanforderung | `ME23N`, `ME22N` / `VA03`, `VA02` |
| Wareneingang / Warenausgang | `MIGO`, `MB51` / `VL01N`, `MB51` |
| Wareneingang ohne Bestellung / Warenausgang ohne Auftrag | `MB1C`, `MB51` / `MB1A`, `MB51` |
| Retoureneingang | `ZRET`, `MB51` |
| Eingangsrechnung / Faktura, Rechnungskorrektur | `MIRO` / `VF01` |
| Fertigungsauftrag | `CO03`, `CO02` |
| Komponentenentnahme, Fertigungszugang | `CO11N`, `MB51` |
| Anfangsbestand | `MB51`, `ZIMPORT` |
| Buchungsbeleg | `FBL3N` |

## Bestand

| Spalte in `MMBE` | Bedeutung |
|---|---|
| Frei | gebuchter Bestand |
| Bestellt, Reserviert | offene Mengen aus Bestellungen, Kundenaufträgen und Fertigungsaufträgen, bei jeder Anzeige berechnet; geschlossene Reste zählen nicht |
| Verfügbar | Frei − Reserviert; kann negativ sein |

Reservierungen halten keine Ware fest: Ein Warenausgang darf Bestand nehmen, der für einen anderen Auftrag reserviert ist.
Dienstleistungen und Positionen ohne Material haben keinen Bestand. Ihr Eingang bucht Aufwand an WE/RE-Verrechnung, ihr Ausgang
bucht nichts, zählt aber als geliefert.

## Bewertung und Rundung

- Zugang: Anteil der Menge am Bestellwert nach Rabatt, auf Cent gerundet; die letzte Lieferung nimmt den Rest. Abgang: gleitender Durchschnitt (Bestandswert ÷ Menge).
- Der letzte Abgang nimmt den ganzen Restwert mit. Ohne Menge bleibt nie ein Wert stehen.
- Bewertet wird in der Reihenfolge des Buchens, nicht nach Buchungsdatum.
- Preisabweichung der Rechnung: Die Differenz zum Wareneingangswert geht auf „Preisdifferenzen“, der Bestandswert bleibt.
  `ENTER` warnt vorher. Auch Cent-Differenzen aus Teillieferungen landen dort.
- WE/RE-Verrechnung: Eine Teilrechnung gleicht den Anteil der Menge aus, die letzte den Rest.
- Storno eines Wareneingangs: zum ursprünglichen Wert. Reicht der Bestandswert dafür nicht oder geht die ganze Menge ab, zum
  gleitenden Durchschnitt; der Unterschied geht auf „Preisdifferenzen“.
- Steuer: je Kennzeichen auf die Nettosumme der Rechnung, kaufmännisch gerundet, nicht je Position.

## Steuerkennzeichen und Konten

`V19`, `V07`, `V00` (Vorsteuer, Konto 1150) und `A19`, `A07`, `A00` (Umsatzsteuer, Konto 2050) stehen in `tax_code`, die Konten in
`account_determination`, je Mandant. Die Vorgaben entstehen beim ersten Start eines der vier Vorgänge.

| Vorgang | Konto | Vorgang | Konto |
|---|---|---|---|
| `STOCK` Warenbestand | 1310 | `REVENUE` Erlöse | 4010 |
| `GR_IR` WE/RE-Verrechnung | 2110 | `COGS` Wareneinsatz | 5010 |
| `PAYABLE` Verbindlichkeiten | 2010 | `EXPENSE` Aufwand ohne Lager | 5910 |
| `RECEIVABLE` Forderungen | 1110 | `PRICE_DIFF` Preisdifferenzen | 5020 |
| `WIP` Fertigung in Arbeit | 1320 | `OPENING` Eröffnungskonto | 3090 |
| `FREE_RECEIPT` Eingang ohne Bestellung | 4510 | `FREE_ISSUE` Ausgang ohne Auftrag | 5910 |
| `POS_CASH` [Kasse](../KASSE.md), bar | 1010 | `POS_CARD` Kasse, Karte | 1030 |

`FTXP` ordnet den Kennzeichen BU-Schlüssel, Kennzahl und Kategorie der E-Rechnung zu, siehe
[DACH-FINANZEN.md](../DACH-FINANZEN.md#einrichten). Sätze und neue Kennzeichen lassen sich dort nicht pflegen.

## Meldungen

| Meldung | Abhilfe |
|---|---|
| Konto … fehlt | in `FB50` „Standardkonten ergänzen“ oder das Konto anlegen |
| Bestand reicht nicht | Menge senken oder erst Wareneingang buchen |
| Einheit … weicht von der Basismengeneinheit … ab | Auftragsposition in der Basismengeneinheit erfassen |
| Material … wird in … bewertet | Bestellung in der Bewertungswährung erfassen; wechseln kann sie nur bei leerem Bestand |
| … wurde inzwischen geändert | zurückgehen und neu öffnen |
| Zu „…“ gibt es kein Material | Barcode in `MM02` eintragen, das Material anlegen oder die Materialnummer eintippen |
| Material … ist in … nicht offen | gehört nicht zu diesem Auftrag oder ist schon ganz geliefert |
| Offen sind nur …, mehr lässt sich nicht erfassen | Zählung und „Menge je Scan“ prüfen |
| „…“ ist noch nicht gezählt | `Enter` drücken oder das Feld leeren |
| Die Materialien werden in verschiedenen Währungen bewertet | je Währung getrennt buchen |

## Rechte

Je Code `transaction` / Code / `execute`. Wer einen Vorgang buchen darf, darf ihn auch stornieren. Bestehende Mandanten erhalten die
neuen Rechte über die Rollenpflege. `ZSCAN` allein bucht nichts: Es braucht dazu das Recht auf den Vorgang, also `MIGO`, `VL01N`, `MB1C`,
`MB1A`, `MM03` oder `MM01`. Buchen ohne Bestellung und Auftrag darf ab Werk nur `WAREHOUSE_LEAD`. Alle Buchungen und Stornos stehen im Audit-Protokoll.

## Grenzen

- Zahlungen bucht die Buchhaltung mit `F-28` und `F-53`, gemahnt wird mit `F150`, siehe
  [buchhaltung.md](buchhaltung.md).
- Eine bezahlte Rechnung ist erst nach Storno der Zahlung stornierbar.
- Kein Lagerort, keine Charge, keine Inventur, keine Umbuchung.
- Keine Retouren und Gutschriften für Lieferanten. `MIRO` nimmt keine Gutschriften an.
- Keine Umrechnung von Einheiten oder Währungen.
- Steuersätze und Kontenfindung sind nur per SQL änderbar. Keine Bezugsnebenkosten, keine Steuer nach Land.
- Weicht die Steuer des Lieferanten um einen Cent ab, lässt sie sich nicht übersteuern.
- Kein Versand der Rechnungen. Lieferschein und Bestellformular gibt es nicht.
