# Buchhaltung: FB50, FBL3N, F-28, F-53, OB52, FC10 und FAGLGVTR

**Stand:** 2026-12-24. Allgemeine Bedienung der Masken: `../TRANSACTIONS.md`.

| Code | Name | Zweck |
|---|---|---|
| `FB50` | Sachkontenbeleg erfassen | Belege buchen, Konten anlegen |
| `FBL3N` | Kontensalden | Salden, Einzelposten und Belege anzeigen, Belege und Zahlungen stornieren |
| `F-28` | Zahlungseingang buchen | offene Fakturen eines Kunden ausgleichen |
| `F-53` | Zahlungsausgang buchen | offene Eingangsrechnungen eines Lieferanten ausgleichen |
| `OB52` | Buchungsperioden pflegen | Monate für Buchungen sperren und öffnen |
| `FC10` | Bilanz und GuV | Vermögen, Schulden und Ergebnis je Währung anzeigen |
| `FAGLGVTR` | Jahresabschluss | Testlauf, Abschluss und Rücknahme eines Geschäftsjahres |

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

Die Funktion erscheint nur, solange der Mandant kein Konto hat. Sie legt 19 allgemeine Konten an, unter anderem Kasse,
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

## F-28 und F-53: Zahlung buchen

1. Kunde (`F-28`) oder Lieferant (`F-53`) und Währung angeben, dann „Offene Rechnungen“.
2. Buchungsdatum und Geldkonto prüfen. Vorgeschlagen wird Konto 1020, wenn es ein bebuchbares Aktivkonto ist.
3. In der Spalte „Zahlung“ je Rechnung den Betrag eintragen. „Alle ausgleichen“ übernimmt alle offenen Beträge.
4. ENTER prüft und summiert, „Buchen“ bucht einen Beleg für alle Rechnungen.

| Vorgang | Soll | Haben |
|---|---|---|
| Zahlungseingang | Geldkonto | Forderungen, je Rechnung eine Position |
| Zahlungsausgang | Verbindlichkeiten, je Rechnung eine Position | Geldkonto |

- Ein kleinerer Betrag ist eine Teilzahlung, die Rechnung bleibt mit dem Rest offen. Mehr als der offene Betrag wird abgelehnt.
- Der Ausgleich läuft über das Konto, auf dem die Rechnung gebucht ist, auch wenn die Kontenfindung inzwischen geändert wurde.
- `VF01` und `MIRO` zeigen an der Rechnung „Bezahlt“ und „Offen“; der Belegfluss zeigt die Zahlung.
- Eine Zahlung wird in `FBL3N` storniert wie jeder andere Beleg. Danach sind die Rechnungen wieder offen.
- Eine Rechnung mit wirksamer Zahlung lässt sich nicht stornieren. Zuerst die Zahlung stornieren.

## OB52: Buchungsperioden

Eine Periode ist ein Kalendermonat des Buchungsdatums. Ohne Eintrag ist sie offen.

1. Geschäftsjahr eingeben, ENTER lädt die zwölf Perioden mit Belegzahl und letzter Änderung.
2. Status auf „Gesperrt“ oder „Offen“ stellen und sichern.

Die Sperre gilt für jede Buchung: `FB50`, Zahlungen, Lieferungen, Rechnungen und alle Stornos. Ein Beleg aus einer gesperrten
Periode lässt sich mit einem Stornodatum in einer offenen Periode stornieren. Gesperrte Perioden lassen sich wieder öffnen;
jede Änderung steht im Audit-Protokoll. Das Recht für `OB52` sollten nur wenige Personen haben.

## FC10: Bilanz und GuV

Zeitraum, Stichtag und Währung wählen, „Ausführen“. Ohne Währung erscheinen alle, eine Umrechnung gibt es nicht.

| Tabelle | Inhalt |
|---|---|
| Summen je Währung | Ertrag, Aufwand und Ergebnis des Zeitraums; Aktiva, Verbindlichkeiten und Eigenkapital zum Stichtag |
| Gewinn- und Verlustrechnung | Erfolgskonten mit Bewegung von „Zeitraum von“ bis zum Stichtag, ohne Abschlussbelege |
| Bilanz | Bestandskonten mit Saldo zum Stichtag, mit allen früheren Buchungen |

Beträge stehen mit ihrem üblichen Vorzeichen, ein Verlust ist negativ. „Ergebnis ohne Abschluss“ ist der Saldo aller Erfolgskonten,
die noch kein Jahresabschluss auf null gestellt hat. Es gilt: Aktiva = Verbindlichkeiten + Eigenkapital + Ergebnis ohne Abschluss.

## FAGLGVTR: Jahresabschluss

1. In `OB52` alle zwölf Perioden des Jahres sperren.
2. `FAGLGVTR` starten, Geschäftsjahr eingeben, „Testlauf“. Er zeigt Bilanz und GuV und nennt alle Hindernisse. Gebucht wird nichts.
3. Zahlen prüfen, „Jahr abschließen“.

Der Abschluss bucht je Währung einen Beleg zum 31.12. Er stellt alle Ertrags- und Aufwandskonten auf null, die Differenz geht auf
das Konto Ergebnisvortrag (Vorgabe 3020). Das Folgejahr beginnt damit auf diesen Konten bei 0. Fehlt das Konto, in `FB50`
„Standardkonten ergänzen“ wählen. Voraussetzungen:

- Das Jahr ist beendet, und alle zwölf Perioden sind gesperrt.
- Jedes frühere Jahr mit Buchungen ist abgeschlossen.
- Seit dem Testlauf hat sich nichts geändert.

Danach hält `OB52` die Perioden des Jahres geschlossen, und der Abschlussbeleg ist in `FBL3N` nicht einzeln stornierbar.

**Abschluss zurücknehmen:** das Jahr im Testlauf öffnen, „Abschluss zurücknehmen“, dann „Rücknahme buchen“. Es entstehen Gegenbelege
zum 31.12.; die Perioden bleiben gesperrt, bis Sie sie in `OB52` öffnen. Sind mehrere Jahre abgeschlossen, zuerst das jüngste
zurücknehmen. Abschluss und Rücknahme stehen im Audit-Protokoll.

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
| Buchungsperiode … ist gesperrt | Buchungsdatum in einer offenen Periode wählen oder die Periode in `OB52` öffnen lassen |
| Zahlung … ist höher als der offene Betrag … | Betrag senken; Überzahlungen sind nicht vorgesehen |
| Konto … ist kein Geldkonto | Bank- oder Kassenkonto (Aktiva) wählen, nicht das Forderungskonto |
| Rechnung … wurde inzwischen bezahlt oder storniert | zurückgehen und die offenen Rechnungen neu laden |
| … kann nicht storniert werden: Zahlung mit Beleg … | zuerst diese Zahlung in `FBL3N` stornieren |
| Es sind erst … von 12 Buchungsperioden gesperrt | fehlende Perioden in `OB52` sperren |
| Geschäftsjahr … enthält Buchungen und ist noch nicht abgeschlossen | das genannte frühere Jahr zuerst abschließen |
| Geschäftsjahr … ist abgeschlossen (in `OB52`) | zuerst den Abschluss in `FAGLGVTR` zurücknehmen |
| Seit dem Testlauf wurde gebucht | mit ENTER neu rechnen und die Zahlen erneut prüfen |
| Der Beleg wurde bereits storniert / Beleg … wurde bereits durch Beleg … storniert | nichts zu tun, Beleg neu anzeigen |
| Keine Berechtigung (transaction, execute) | Recht für `FB50` bei der Administration anfragen |

## Rechte und Protokoll

| Tätigkeit | Berechtigung (`transaction`, `execute`) |
|---|---|
| Buchen, Konto anlegen, Startkontenplan | `FB50` |
| Salden, Einzelposten, Belege anzeigen | `FBL3N` |
| Stornieren, auch von Zahlungen | `FBL3N` und `FB50` |
| Zahlungseingang, Zahlungsausgang | `F-28`, `F-53` |
| Buchungsperioden sperren und öffnen | `OB52` |
| Bilanz und GuV anzeigen | `FC10` |
| Jahresabschluss und Rücknahme | `FAGLGVTR` |

Ohne Recht für `FB50` wird „Stornieren“ nicht angeboten. Buchungen, Stornos und jedes angelegte Konto stehen im Audit-Protokoll.

## Grenzen

- Zahlungen gleichen nur Rechnungen aus `VF01` und `MIRO` aus. Mit `FB50` gebuchte Zahlungen ändern den offenen Betrag nicht.
- Kein Skonto, keine Überzahlung oder Anzahlung, keine Fälligkeit, keine Mahnung, kein Bankimport und keine Zahlungsdatei.
- Perioden sperren nur ganze Monate für alle; keine Sonderperioden und keine Sperre je Kontenart.
- Der Jahresabschluss überträgt nur das Ergebnis. Abschreibungen, Rückstellungen und Bewertungen sind vorher in `FB50` zu buchen;
  Gliederung nach HGB, E-Bilanz und Ergebnisverwendung gibt es nicht.
- Keine Steuerautomatik in `FB50`: Vorsteuer und Umsatzsteuer sind als eigene Positionen zu erfassen.
- Keine Währungsumrechnung; Salden gelten je Währung.
- Belege aus Lieferung und Rechnung nennen ihren Ursprung („Erzeugt durch“) und sind nur dort stornierbar,
  siehe [logistik.md](logistik.md).
- Konten lassen sich hier weder ändern noch sperren.
- Keine Aussage zur GoBD-Konformität.
