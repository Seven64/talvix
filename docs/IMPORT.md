# Datenübernahme (ZIMPORT)

`ZIMPORT` (eigener Code `SY.IMP.010`) übernimmt Materialien, Kunden, Lieferanten und
Anfangsbestände aus CSV oder XLSX. Die Vorlagenrolle `ACCOUNTING_LEAD` enthält das Recht;
bestehende Mandanten vergeben es selbst.

## Ablauf

1. Datenart wählen und mit **Vorlage herunterladen** die passende CSV-Datei holen. Die
   zweite Zeile ist ein Beispiel und muss ersetzt werden.
2. Datei auswählen und festlegen, was mit schon vorhandenen Schlüsseln geschieht: als
   Fehler melden oder überspringen. Überschrieben wird nie.
3. **Prüfen (Probelauf)** speichert keine Stammdaten und bucht nichts. Das Protokoll nennt
   je Zeile Fehler, Warnung, Neu oder Vorhanden, auf dem Bildschirm (höchstens 500 Zeilen,
   Fehler zuerst) und vollständig als CSV.
4. **Übernehmen** erscheint nur nach einem Probelauf ohne Fehler. Die Datei wird anhand
   ihrer SHA-256-Prüfsumme wiedererkannt und noch einmal geprüft. Weicht das Ergebnis vom
   Probelauf ab, etwa weil jemand inzwischen dieselbe Nummer angelegt hat, wird nichts
   übernommen. Es gilt alles oder nichts.

Es gelten dieselben Prüfungen wie in MM01 und BP. Jeder angelegte Datensatz steht einzeln
im Audit-Log, dazu ein Eintrag für die Übernahme mit Dateiname und Prüfsumme.

## Dateiformat

| | |
|---|---|
| CSV | UTF-8 mit oder ohne BOM oder Windows-1252; Trennzeichen `;` `,` Tabulator oder `\|`, aus der ersten Zeile erkannt |
| XLSX | erstes Tabellenblatt; bei Formeln der gespeicherte Wert. XLS wird nicht gelesen |
| Kopfzeile | Pflicht. Deutsche Bezeichnung aus der Vorlage oder technischer Name, Reihenfolge frei, unbekannte Spalten sind ein Fehler |
| Zahlen | `1234,5`, `1234.5` oder `1.234,50`. `1.234` in einer CSV-Datei gilt als Dezimalzahl und erzeugt eine Warnung |
| Auswahlfelder | Schlüssel (`RAW`) oder deutscher Text (`Rohstoff`) |

Grenzen: 20 MB je Datei, 10 000 Datenzeilen, 60 Spalten, 5 000 Zeichen je Feld; bei XLSX
zusätzlich 64 MB entpackt je Teil, 32 MB Text und 1 000 Einträge im Archiv. DTDs und
Fehlerwerte wie `#REF!` werden abgelehnt.

Tabellenkalkulationen entfernen führende Nullen aus Zahlen. Nummern wie `000123` in XLSX
als Text formatieren.

## Datenarten

**Materialien:** Materialnummer, Bezeichnung und Materialart sind Pflicht. Ohne Angabe
gelten die Einheit `ST`, die Währung `EUR` und die Gewichtseinheit `KG`. Die Spalte
`Barcode` ist freiwillig; ein Code darf nur einmal vorkommen. In Excel als Text formatieren,
sonst fehlen führende Nullen, und lange Codes werden gerundet.

**Kunden und Lieferanten:** Nummer und Name sind Pflicht. Die Nummer kommt aus der Datei;
der Nummernkreis wird über die höchste übernommene Nummer angehoben (bis neun Stellen).
Ein leeres Personenkonto vergibt der Import selbst; ein angegebenes muss frei sein und zum
Bereich passen (Kunden 10000–69999, Lieferanten 70000–99999).

**Anfangsbestände:** Materialnummer, Menge in der Basismengeneinheit und der Gesamtwert
(nicht der Preis je Einheit). Gebucht wird am angegebenen Buchungsdatum je Währung eine
Bewegung: Warenbestand an *Eröffnungskonto* (Kontenfindung `OPENING`, Vorgabe 3090).
Erlaubt ist das nur für Materialien ohne jede Warenbewegung. Ein Storno des
Anfangsbestands gibt es in der Oberfläche nicht; korrigiert wird mit normalen Bewegungen.

Offene Posten, Sachkontensalden, Stücklisten und Preislisten lassen sich nicht importieren.
