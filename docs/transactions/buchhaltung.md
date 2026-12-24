# Buchhaltung: FB50 und FBL3N

**Stand:** 2026-12-23. Allgemeine Bedienung der Masken: `../TRANSACTIONS.md`.

| Code | Name | Zweck |
|---|---|---|
| `FB50` | Sachkontenbeleg erfassen | Belege buchen, Konten anlegen |
| `FBL3N` | Kontensalden | Salden, Einzelposten und Belege anzeigen, Belege stornieren |

## FB50: Sachkontenbeleg erfassen

### Beleg buchen

1. `FB50` starten. Beleg- und Buchungsdatum sind mit dem heutigen Tag vorbelegt.
2. Kopf ausfüllen, danach je Position Konto (Wertehilfe F4) und einen Betrag in Soll **oder** Haben.
3. ENTER prüft die Eingaben, ergänzt die Kontobezeichnungen und berechnet Summen und Differenz. Gebucht wird dabei nicht.
4. „Buchen“ (Strg+S) bucht. Die Meldung nennt Belegnummer und Jahr, danach ist die Maske leer.

Die Belegnummern beginnen je Geschäftsjahr bei 1 und sind lückenlos. Das Geschäftsjahr ist das Kalenderjahr des Buchungsdatums.
Gebuchte Belege lassen sich nicht ändern oder löschen, nur stornieren (siehe FBL3N).

| Feld | Pflicht | Inhalt |
|---|---|---|
| Belegdatum | ja | JJJJMMTT oder TT.MM.JJJJ |
| Buchungsdatum | ja | bestimmt Geschäftsjahr und Zeitraum in den Salden |
| Referenz | nein | höchstens 30 Zeichen |
| Kopftext | nein | höchstens 80 Zeichen |
| Währung | ja | EUR, USD, CHF oder GBP; gilt für den ganzen Beleg |
| Summe Soll, Summe Haben, Differenz | Anzeige | Stand der letzten Prüfung mit ENTER |

| Spalte | Pflicht | Inhalt |
|---|---|---|
| Pos. | Anzeige | Zeilennummer |
| Konto | ja | vorhandenes, nicht gesperrtes Konto |
| Kontobezeichnung | Anzeige | wird mit ENTER ergänzt |
| Soll, Haben | genau eines | Betrag größer 0, höchstens 2 Nachkommastellen, z. B. `1234,50` oder `1.234,50` |
| Text | nein | höchstens 80 Zeichen |

Leere Zeilen werden übergangen. Ein Beleg hat 2 bis 500 Positionen.

### Konto anlegen

„Konto anlegen“ öffnet eine eigene Maske. Nach „Sichern“ oder „Zurück“ erscheint der Beleg mit den bisherigen Eingaben.

| Feld | Pflicht | Inhalt |
|---|---|---|
| Kontonummer | ja | 4 bis 10 Ziffern, je Mandant eindeutig |
| Bezeichnung | ja | höchstens 80 Zeichen |
| Kontenart | ja | Aktiva, Passiva, Eigenkapital, Ertrag oder Aufwand |

### Startkontenplan anlegen

Die Funktion erscheint nur, solange der Mandant kein Konto hat. Sie legt 18 allgemeine Konten an, unter anderem Kasse,
Bank, Forderungen, Verbindlichkeiten, Vorsteuer, Umsatzsteuer, Eigenkapital, Umsatzerlöse und Aufwandskonten.
Nummern und Texte sind selbst vergeben und entsprechen keinem veröffentlichten Kontenrahmen.

## FBL3N: Kontensalden

1. Auswahl ausfüllen und ENTER oder „Ausführen“ wählen.
2. Doppelklick auf ein Konto zeigt die Einzelposten mit laufendem Saldo.
3. Doppelklick auf einen Posten zeigt den Beleg mit allen Positionen.
4. „Zurück“ (F3) führt jeweils eine Ebene höher.

| Feld | Pflicht | Inhalt |
|---|---|---|
| Stichtag von, Stichtag bis | ja | Zeitraum nach Buchungsdatum, Vorgabe laufendes Kalenderjahr |
| Währung | ja | es zählen nur Belege dieser Währung |
| Kontonummer | nein | ein einzelnes Konto; die Wertehilfe enthält auch gesperrte Konten |

| Spalte | Bedeutung |
|---|---|
| Anfangssaldo | Soll minus Haben aller Buchungen vor „Stichtag von“ |
| Soll, Haben | Buchungen im Zeitraum |
| Endsaldo | Anfangssaldo + Soll − Haben; Habensalden sind negativ |

Ohne Kontonummer erscheinen nur Konten mit Bewegung im Zeitraum oder einem Anfangssaldo ungleich 0. Die Summen stehen als
Felder über der Tabelle. Die Einzelpostenliste zeigt höchstens die ersten 500 Posten und weist auf eine Kürzung hin;
Summen und Endsaldo im Kopf enthalten trotzdem alle Posten. Hat eine Position keinen Text, erscheint der Kopftext.

### Beleg stornieren

1. Beleg anzeigen und „Stornieren“ wählen.
2. Stornodatum prüfen. Vorgabe ist heute, bei späterem Buchungsdatum dieses. Es darf nicht vor dem Buchungsdatum liegen.
3. „Storno buchen“ bestätigt. Es entsteht ein Gegenbeleg mit vertauschten Seiten im Geschäftsjahr des Stornodatums.

Das Original zeigt danach „Storniert durch Beleg“, der Gegenbeleg „Storno zu Beleg“. Jeder Beleg ist nur einmal
stornierbar, ein Stornobeleg gar nicht. Ein Storno ist auch möglich, wenn ein Konto inzwischen gesperrt ist.

## Meldungen

| Meldung | Abhilfe |
|---|---|
| Position n: Konto fehlt / ist nicht vorhanden / ist gesperrt | Konto über F4 wählen oder anlegen |
| Position n: bitte entweder Soll oder Haben … füllen | genau eine Seite mit einem Betrag größer 0 füllen |
| Ein Beleg braucht mindestens zwei Positionen | Gegenposition ergänzen |
| Soll und Haben sind nicht ausgeglichen: Differenz … | Beträge berichtigen, bis die Differenz 0 ist |
| Kontonummer: bitte 4 bis 10 Ziffern angeben | Nummer berichtigen |
| Konto … ist bereits vorhanden | andere Nummer wählen |
| Es sind bereits Konten vorhanden, es wurde nichts angelegt | jemand anderes hat inzwischen Konten angelegt |
| Liste gekürzt … | Zeitraum verkleinern |
| Stornodatum darf nicht vor dem Buchungsdatum des Belegs liegen | späteres Datum angeben |
| Der Beleg wurde bereits storniert / Beleg … wurde bereits durch Beleg … storniert | nichts zu tun, Beleg neu anzeigen |
| Keine Berechtigung (transaction, execute) | Recht für `FB50` bei der Administration anfragen |

## Rechte und Protokoll

| Tätigkeit | Berechtigung (`transaction`, `execute`) |
|---|---|
| Buchen, Konto anlegen, Startkontenplan | `FB50` |
| Salden, Einzelposten, Belege anzeigen | `FBL3N` |
| Stornieren | `FBL3N` und `FB50` |

Ohne Recht für `FB50` wird „Stornieren“ nicht angeboten. Buchungen, Stornos und jedes angelegte Konto stehen im Audit-Protokoll.

## Grenzen

- Keine Periodensperre: Jedes Buchungsdatum von 1900 bis 2199 ist zulässig, auch in vergangenen Jahren.
- Kein Jahresabschluss: Auch Ertrags- und Aufwandskonten tragen ihren Saldo in das Folgejahr weiter.
- Keine Steuerautomatik in `FB50`: Vorsteuer und Umsatzsteuer sind als eigene Positionen zu erfassen.
- Keine Währungsumrechnung; Salden gelten je Währung.
- Belege aus Lieferung und Rechnung nennen ihren Ursprung („Erzeugt durch“) und sind nur dort stornierbar,
  siehe [logistik.md](logistik.md).
- Konten lassen sich hier weder ändern noch sperren.
- Keine Aussage zur GoBD-Konformität.
