# Transaktionen

**Stand:** 2026-12-24. Alle Transaktionen mit ihren Anleitungen. Grundlagen der Bedienung: [Benutzerhandbuch](BENUTZERHANDBUCH.md).

## Übersicht

| Code | Funktion | Anleitung |
|---|---|---|
| `ME21N`, `ME22N`, `ME23N` | Bestellung anlegen, ändern, anzeigen | [bestellung.md](transactions/bestellung.md) |
| `MM01`, `MM02`, `MM03` | Material anlegen, ändern, anzeigen | [material.md](transactions/material.md) |
| `VA01`, `VA02`, `VA03` | Kundenauftrag anlegen, ändern, anzeigen | [kundenauftrag.md](transactions/kundenauftrag.md) |
| `FB50` | Sachkontenbeleg buchen | [buchhaltung.md](transactions/buchhaltung.md) |
| `FBL3N` | Kontensalden, Einzelposten, Storno | [buchhaltung.md](transactions/buchhaltung.md) |
| `F-28`, `F-53` | Zahlungseingang, Zahlungsausgang, mit Skonto und Anzahlung | [buchhaltung.md](transactions/buchhaltung.md) |
| `FBL5N`, `FBL1N` | Offene Posten Kunden, Lieferanten | [buchhaltung.md](transactions/buchhaltung.md) |
| `F150` | Mahnlauf | [buchhaltung.md](transactions/buchhaltung.md) |
| `FF_5` | Kontoauszug einlesen und zuordnen | [buchhaltung.md](transactions/buchhaltung.md) |
| `BP` | Geschäftspartner und Zahlungsbedingungen pflegen | [buchhaltung.md](transactions/buchhaltung.md) |
| `OB52` | Buchungsperioden sperren und öffnen | [buchhaltung.md](transactions/buchhaltung.md) |
| `FC10` | Bilanz und Gewinn- und Verlustrechnung | [buchhaltung.md](transactions/buchhaltung.md) |
| `FAGLGVTR` | Jahresabschluss | [buchhaltung.md](transactions/buchhaltung.md) |
| `MIGO`, `MIRO` | Wareneingang, Eingangsrechnung zur Bestellung | [logistik.md](transactions/logistik.md) |
| `VL01N`, `VF01` | Warenausgang, Faktura zum Kundenauftrag | [logistik.md](transactions/logistik.md) |
| `MMBE`, `MB51` | Bestandsübersicht, Materialbewegungen | [logistik.md](transactions/logistik.md) |
| `SU01` | Benutzer pflegen | [benutzer.md](transactions/benutzer.md) |

Jeder Code braucht das Recht `transaction/<Code> execute`. Rechte vergibt die Administration unter „Verwaltung → Rollen“.
Was TALVIX fachlich nicht abdeckt, steht im [Benutzerhandbuch](BENUTZERHANDBUCH.md#10-grenzen).

## Tasten in allen Masken

| Taste | Wirkung |
|---|---|
| Eingabetaste in einem Feld | prüfen und ergänzen, speichert nichts |
| `Strg+S` | sichern oder buchen |
| Doppelklick auf eine Zeile | Zeile öffnen |
| `F4` | Wertehilfe |
| `F3` | eine Maske zurück; auf der ersten Maske Transaktion beenden |
| `F12` | Transaktion beenden, nichts speichern |

Bevor ungesicherte Eingaben verloren gehen, fragt die App nach. Zahlenfelder nehmen `1234,5`, `1234.5` oder `1.234,50` an.
