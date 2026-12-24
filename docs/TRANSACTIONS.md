# Transaktionen

**Stand:** 2026-12-24. Aufbau und Bedienung der Fachtransaktionen. Protokoll: `PROTOCOL.md`.

## Transaktionen

| Code | Funktion | Anleitung |
|---|---|---|
| `ME21N`, `ME22N`, `ME23N` | Bestellung anlegen, ändern, anzeigen | [bestellung.md](transactions/bestellung.md) |
| `MM01`, `MM02`, `MM03` | Material anlegen, ändern, anzeigen | [material.md](transactions/material.md) |
| `VA01`, `VA02`, `VA03` | Kundenauftrag anlegen, ändern, anzeigen | [kundenauftrag.md](transactions/kundenauftrag.md) |
| `FB50` | Sachkontenbeleg buchen | [buchhaltung.md](transactions/buchhaltung.md) |
| `FBL3N` | Kontensalden, Einzelposten, Storno | [buchhaltung.md](transactions/buchhaltung.md) |
| `F-28`, `F-53` | Zahlungseingang, Zahlungsausgang | [buchhaltung.md](transactions/buchhaltung.md) |
| `OB52` | Buchungsperioden sperren und öffnen | [buchhaltung.md](transactions/buchhaltung.md) |
| `MIGO`, `MIRO` | Wareneingang, Eingangsrechnung zur Bestellung | [logistik.md](transactions/logistik.md) |
| `VL01N`, `VF01` | Warenausgang, Faktura zum Kundenauftrag | [logistik.md](transactions/logistik.md) |
| `MMBE`, `MB51` | Bestandsübersicht, Materialbewegungen | [logistik.md](transactions/logistik.md) |
| `SU01` | Benutzer pflegen | [benutzer.md](transactions/benutzer.md) |

Jeder Code braucht das Recht `transaction/<Code> execute`. Grenzen des Umfangs: [GAPS.md](GAPS.md) G-20.

## Aufbau

| Teil | Ort | Aufgabe |
|---|---|---|
| Laufzeit | `server/internal/txn` | Registry, Maskenfluss, Eingabeprüfung, Sperren, Nummernkreise, Wertehilfen |
| Module | `server/internal/modules/*` | je Fachgebiet ein Paket mit `Register` |
| Gemeinsame Stammdaten | `server/internal/modules/master` | Lieferanten, Kunden, Materialsuche |
| Belegfluss | `server/internal/modules/flow` | Graph, Rechteprüfung, Anzeige; Programme betten `flow.Pane` ein |
| Tabellen | `server/db/migrations/00006_business.sql`, `00007_logistics.sql`, `00008_payments.sql` | alle Fachtabellen mit Mandantentrennung |
| Testwerkzeug | `server/internal/txn/txntest` | Dialoge gegen eine echte Datenbank |
| Darstellung | `client/src/renderer` | allgemeiner Maskenrenderer, kein Fachwissen im Client |

## Regeln für Programme

- Ein Programm implementiert `txn.Program` (`Start`, `Input`) und liefert immer die nächste Maske.
- Jeder Dialogschritt ist genau eine Datenbanktransaktion (`c.Tx`). Fehler rollen alles zurück.
- Bedienfehler mit `txn.Errorf` oder `txn.FieldErrorf` melden: Die Laufzeit zeigt die letzte Maske samt
  Eingaben erneut. Jeder andere Fehler gilt als interner Fehler und wird nur im Server-Log genannt.
- Eigenen Zustand (Belegnummer, Version, Modus) erst ändern, wenn kein Fehler mehr folgen kann.
- Mandant steht in jeder Abfrage (`tenant_id = $n`) zusätzlich zu Row-Level Security.
- Beträge und Mengen sind `int64` in kleinster Einheit (Cent; Menge mit 3 Nachkommastellen), nie `float`.
  In SQL `$1::text::numeric` mit `txn.SQLDecimal`, Lesen mit `(spalte*100)::bigint`.
- Ändern: `c.Lock(art, nummer)`, dann `UPDATE … WHERE id = … AND version = …` und `version = version + 1`.
  Null betroffene Zeilen heißt: Der Beleg wurde inzwischen geändert. `c.ReleaseLocks()` beim Verlassen des Belegs.
- `in.Rows` enthält keine Leerzeilen. Meldungen nennen die sichtbare Zeile über `row[txn.RowNo]`.
- Buchungen aus anderen Modulen laufen über `finance.Post` und `finance.Reverse`, nie direkt in `gl_document`.
- Sperrreihenfolge beim Buchen: Auftragskopf, Material und Bestand (nach ID), Nummernkreis, Buchung, Audit.
- Jede Änderung schreibt `c.Audit` mit altem und neuem Stand, ohne Passwörter.
- Funktionen, die eine Maske nicht anbietet, lehnt die Laufzeit ab. Schreibgeschützte Felder kommen immer vom Server.

## Maskenaktionen

| Code | Auslöser | Wirkung |
|---|---|---|
| `ENTER` | Eingabetaste in einem Feld | prüfen, ergänzen, weiter |
| `SAVE` | Sichern, Strg+S | speichern |
| `PICK` | Doppelklick auf eine Zeile | Zeile öffnen (`pick: {table, row}`, Index in der gelieferten Reihenfolge) |
| `BACK` | Zurück, F3 | eine Maske zurück; auf der ersten Maske Transaktion beenden |
| `CANCEL`, `/N`, `/NEX` | Abbrechen, F12 | Transaktion beenden, nichts speichern |

Bevor `BACK`, `CANCEL` oder das Schließen eines Tabs ungesicherte Eingaben verwirft, fragt der Client nach. Abmelden und
Schließen des Fensters fragen nicht.

`Table.Editable` erlaubt Eingaben samt Hinzufügen und Entfernen von Zeilen, mit `FixedRows` nur Eingaben.
Editierbare Tabellen schickt der Client vollständig als `table_control_data: {name: Zeilen[][]}`, jede Zeile in
Spaltenreihenfolge. Wertehilfe (F4): Operation `valuehelp.query` mit `{txn_id, name, query}`, Antwort
`{values: [{value, text}]}`.

## Sprachen und Zahlenfelder

- Schlüssel ist der deutsche Text, das Englische steht in `server/internal/i18n/en/<modul>.json`. Bezeichnungen,
  Überschriften, Masken- und Funktionstexte sowie `Msg` und `Errorf` übersetzt die Laufzeit. Feldwerte, Zellen,
  Auswahltexte und zusammengesetzte Titel brauchen `txn.T("Beleg %s", nr)`, Bezeichnungen aus Variablen `txn.Label(x)`.
- Texte nie mit `Sprintf` oder `+` zusammensetzen: Format und Argumente übergeben. Eingaben und Stammdaten nie übersetzen.
- `txn.T` liefert eine Marke mit NUL-Zeichen. Sie gehört nur in Masken, nicht in Datenbank, Audit oder Vergleiche.
- `go test ./internal/i18n` und jeder `txntest`-Dialog schlagen fehl, wenn ein fester Text keine Übersetzung hat.
- Felder, die nur Zahlen enthalten, bekommen `txn.Dec` (mit `Decimals`) oder `txn.Numc`; die Laufzeit lehnt anderes ab.
