# Bestand, Lieferung und Rechnung (MIGO, MIRO, VL01N, VF01, MMBE, MB51)

**Stand:** 2026-12-24

| Code | Funktion | Buchung (Soll an Haben) |
|---|---|---|
| `MIGO` | Wareneingang zur Bestellung | Warenbestand an WE/RE-Verrechnung |
| `MIRO` | Eingangsrechnung zur Bestellung | WE/RE-Verrechnung, Vorsteuer an Verbindlichkeiten |
| `VL01N` | Warenausgang zum Kundenauftrag | Wareneinsatz an Warenbestand |
| `VF01` | Faktura zum Kundenauftrag | Forderungen an Erlöse, Umsatzsteuer |
| `MMBE` | Bestandsübersicht | – |
| `MB51` | Materialbewegungen | – |

Voraussetzung sind die Standardkonten: in `FB50` „Startkontenplan anlegen“ oder, wenn schon Konten bestehen,
„Standardkonten ergänzen“.

## Buchen (`MIGO`, `MIRO`, `VL01N`, `VF01`)

1. Auftragsnummer eintragen oder in „Offen“ doppelt anklicken. Es erscheinen nur Positionen mit offener Menge.
2. Mengen prüfen. Vorgabe ist die offene Menge; leer oder 0 heißt: Position nicht buchen. Teilmengen sind erlaubt.
3. `ENTER` prüft und rechnet, „Buchen“ (Strg+S) bucht und zeigt den Beleg.

| Vorgang | Erlaubte Menge |
|---|---|
| Wareneingang | bestellt − geliefert, keine Überlieferung |
| Warenausgang | beauftragt − geliefert, höchstens der freie Bestand |
| Rechnung, Faktura | geliefert − berechnet |

`MIRO` verlangt die Rechnungsnummer des Lieferanten. Sie darf je Lieferant nur einmal wirksam sein (Groß- und
Kleinschreibung egal), nach einem Storno wieder. Ist „Rechnungsbetrag brutto (Kontrolle)“ gefüllt, muss er genau zur Summe
passen. Der Nettobetrag je Position ist änderbar; ein nur vorgeschlagener Betrag folgt der Menge, auch direkt beim Buchen.

## Stornieren

Beleg öffnen (Nummer oder „Gebucht“), „Stornieren“, Datum prüfen, „Storno buchen“. Es entsteht ein Gegenbeleg; gelöscht wird
nie. Eine Warenbewegung mit nachfolgender, nicht stornierter Rechnung zur selben Position ist gesperrt. Zuerst die Rechnung stornieren.
Buchungsbelege dieser Vorgänge lassen sich in `FBL3N` nicht einzeln stornieren.

In `MIRO` und `VF01` fehlen stornierte Rechnungen und ihre Stornobelege in der Liste „Gebucht“. „Stornierte Belege“ auf
„Anzeigen“ blendet sie ein.

## Belegfluss

„Belegfluss“ (`FLOW`) gibt es in `ME23N`, `VA03`, allen vier Vorgängen, `MB51` und `FBL3N`. Doppelklick zeigt einen Beleg lesend,
„Zurück“ führt zurück. Belege ohne Anzeigerecht fehlen; die Maske weist darauf hin.

| Belegart | Eines dieser Rechte genügt |
|---|---|
| Bestellung / Kundenauftrag | `ME23N`, `ME22N` / `VA03`, `VA02` |
| Wareneingang / Warenausgang | `MIGO`, `MB51` / `VL01N`, `MB51` |
| Eingangsrechnung / Faktura | `MIRO` / `VF01` |
| Buchungsbeleg | `FBL3N` |

## Bestand

| Spalte in `MMBE` | Bedeutung |
|---|---|
| Frei | gebuchter Bestand |
| Bestellt, Reserviert | offene Mengen aus Bestellungen und Kundenaufträgen, bei jeder Anzeige berechnet |
| Verfügbar | Frei − Reserviert; kann negativ sein |

Reservierungen halten keine Ware fest: Ein Warenausgang darf Bestand nehmen, der für einen anderen Auftrag reserviert ist.
Dienstleistungen und Positionen ohne Material haben keinen Bestand. Ihr Eingang bucht Aufwand an WE/RE-Verrechnung, ihr Ausgang
bucht nichts, zählt aber als geliefert.

## Bewertung und Rundung

- Zugang: Menge × Bestellpreis, kaufmännisch auf Cent gerundet. Abgang: gleitender Durchschnitt (Bestandswert ÷ Menge).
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

## Meldungen

| Meldung | Abhilfe |
|---|---|
| Konto … fehlt | in `FB50` „Standardkonten ergänzen“ oder das Konto anlegen |
| Bestand reicht nicht | Menge senken oder erst Wareneingang buchen |
| Einheit … weicht von der Basismengeneinheit … ab | Auftragsposition in der Basismengeneinheit erfassen |
| Material … wird in … bewertet | Bestellung in der Bewertungswährung erfassen; wechseln kann sie nur bei leerem Bestand |
| … wurde inzwischen geändert | zurückgehen und neu öffnen |

## Rechte

Je Code `transaction` / Code / `execute`. Wer einen Vorgang buchen darf, darf ihn auch stornieren. Bestehende Mandanten erhalten die
neuen Rechte über die Rollenpflege. Alle Buchungen und Stornos stehen im Audit-Protokoll.

## Grenzen

- Zahlungen bucht die Buchhaltung mit `F-28` und `F-53`, siehe [buchhaltung.md](buchhaltung.md). Keine Mahnung.
- Eine bezahlte Rechnung ist erst nach Storno der Zahlung stornierbar.
- Kein Lagerort, keine Charge, keine Inventur, keine Umbuchung, kein Warenausgang ohne Auftrag.
- Keine Umrechnung von Einheiten oder Währungen.
- Steuerkennzeichen und Kontenfindung sind nur per SQL änderbar. Keine Skonti, Bezugsnebenkosten oder Steuer nach Land.
- Weicht die Steuer des Lieferanten um einen Cent ab, lässt sie sich nicht übersteuern.
- Kein Rechnungsformular und kein Versand.
