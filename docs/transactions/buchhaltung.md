# Buchhaltung: Belege, offene Posten, Zahlungen, Perioden und Jahresabschluss

**Stand:** 2026-12-25, Version 0.5.0. Allgemeine Bedienung der Masken: [TRANSACTIONS.md](../TRANSACTIONS.md).

| Code | Name | Zweck |
|---|---|---|
| `FB50` | Sachkontenbeleg erfassen | Belege buchen, Konten anlegen |
| `FBL3N` | Kontensalden | Salden, Einzelposten und Belege anzeigen, Belege und Zahlungen stornieren |
| `F-28` | Zahlungseingang buchen | offene Fakturen eines Kunden ausgleichen, Skonto, Anzahlungen |
| `F-53` | Zahlungsausgang buchen | offene Eingangsrechnungen eines Lieferanten ausgleichen, Skonto, Anzahlungen |
| `FBL5N` | Offene Posten Kunden | offene Fakturen und Anzahlungen zum Stichtag, mit Fälligkeit |
| `FBL1N` | Offene Posten Lieferanten | dasselbe für Eingangsrechnungen |
| `F150` | Mahnlauf | überfällige Fakturen mahnen, Mahnungen anzeigen und drucken |
| `FF_5` | Kontoauszug einlesen | CAMT.053 einlesen, Umsätze Rechnungen zuordnen und buchen |
| `BP` | Geschäftspartner pflegen | Kunden und Lieferanten ändern, sperren, Zahlungsbedingungen |
| `OB52` | Buchungsperioden pflegen | Monate für Buchungen sperren und öffnen |
| `FC10` | Bilanz und GuV | Vermögen, Schulden und Ergebnis je Währung anzeigen |
| `FAGLGVTR` | Jahresabschluss | Testlauf, Abschluss und Rücknahme eines Geschäftsjahres |

Firmenprofil `OBY6`, Steuerkennzeichen `FTXP`, DATEV-Export `ZDATEV`, Prüferexport `ZGOBD`, Umsatzsteuer-Voranmeldung `FOTV` und die
Belegablage: [DACH-FINANZEN.md](../DACH-FINANZEN.md).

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

Die Funktion erscheint nur, solange der Mandant kein Konto hat. Sie legt 25 allgemeine Konten an, unter anderem Kasse,
Bank, Forderungen, Verbindlichkeiten, Vorsteuer, Umsatzsteuer, Eigenkapital, Umsatzerlöse und Aufwandskonten.
Nummern und Texte sind selbst vergeben und entsprechen keinem veröffentlichten Kontenrahmen.

Bestehen schon Konten, fehlen aber Vorgabekonten, erscheint stattdessen „Standardkonten ergänzen“. Seit 0.5.0 gehören dazu 1320 „Fertigung in
Arbeit“ und 3090 „Eröffnungskonto“. Ohne sie lehnen `CO11N` und der Import von Anfangsbeständen die Buchung ab.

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
| Stornierte Belege | nein | Vorgabe „Ausblenden“: Beleg und Stornobeleg fehlen in Soll, Haben und Einzelposten |

| Spalte | Bedeutung |
|---|---|
| Anfangssaldo | Soll minus Haben aller Buchungen vor „Stichtag von“ |
| Soll, Haben | Buchungen im Zeitraum |
| Endsaldo | Anfangssaldo + Soll − Haben; Habensalden sind negativ |

Ohne Kontonummer erscheinen nur Konten mit Bewegung im Zeitraum oder einem Anfangssaldo ungleich 0. Die Summen stehen als
Felder über der Tabelle. Die Einzelpostenliste zeigt höchstens die ersten 500 Posten und weist auf eine Kürzung hin;
Summen und Endsaldo im Kopf enthalten trotzdem alle Posten. Hat eine Position keinen Text, erscheint der Kopftext.

Ausgeblendet wird ein Storno-Paar nur, wenn beide Belege im Zeitraum liegen und sich auf jedem Konto genau aufheben. Anfangs-
und Endsalden sind deshalb mit „Ausblenden“ und „Anzeigen“ gleich. Gelöscht wird nichts.

### Beleg stornieren

1. Beleg anzeigen und „Stornieren“ wählen.
2. Stornodatum prüfen. Vorgabe ist heute, bei späterem Buchungsdatum dieses. Es darf nicht vor dem Buchungsdatum liegen.
3. „Storno buchen“ bestätigt. Es entsteht ein Gegenbeleg mit vertauschten Seiten im Geschäftsjahr des Stornodatums.

Das Original zeigt danach „Storniert durch Beleg“, der Gegenbeleg „Storno zu Beleg“. Jeder Beleg ist nur einmal
stornierbar, ein Stornobeleg gar nicht. Ein Storno ist auch möglich, wenn ein Konto inzwischen gesperrt ist.

## BP: Geschäftspartner pflegen

1. Rolle (Kunde oder Lieferant) und bei Bedarf einen Suchbegriff angeben, „Ausführen“, dann Doppelklick auf den Partner.
2. Angaben ändern und sichern. Hat inzwischen jemand anderes gesichert, wird abgelehnt: zurückgehen und neu öffnen.

| Feld | Inhalt |
|---|---|
| Zahlungsziel (Tage) | 0 bis 365, ab Rechnungsdatum; 0 heißt sofort fällig |
| Skontofrist (Tage), Skonto % | Frist ab Rechnungsdatum, höchstens das Zahlungsziel; Satz mit zwei Nachkommastellen |
| Anschrift, USt-IdNr., Käuferreferenz, elektronische Adresse, Personenkonto | für E-Rechnung und DATEV, siehe [DACH-FINANZEN.md](../DACH-FINANZEN.md#einrichten) |
| Gesperrt | keine neuen Bestellungen und Aufträge; Zahlungen und Auswertungen bleiben möglich |

`VF01` und `MIRO` schreiben Fälligkeit und Skonto beim Buchen auf der Rechnung fest. Spätere Änderungen am Partner wirken nur
auf neue Rechnungen. Rechnungen aus der Zeit vor den Zahlungsbedingungen gelten als am Rechnungsdatum fällig, ohne Skonto.

## FBL5N und FBL1N: Offene Posten

Ohne Partner erscheinen alle Kunden (`FBL5N`) oder Lieferanten (`FBL1N`). Der Stichtag zählt nach Buchungsdatum: Rechnungen,
Zahlungen und Stornos nach dem Stichtag bleiben außer Betracht. „Auch ausgeglichene“ zeigt zusätzlich die erledigten Posten.

- „Tage überfällig“ rechnet vom Fälligkeitsdatum bis zum Stichtag. „Skonto bis“ ist der letzte Tag mit Skonto.
- Offene Anzahlungen stehen mit negativem Betrag in der Liste und mindern „Summe offen“. „Davon überfällig“ zählt nur Rechnungen.
- Rechnungskorrekturen erscheinen in `FBL5N` mit negativem Betrag.
- Die Art „Zahlung“ erscheint, wenn eine Zahlung vor der Rechnung gebucht ist, die sie ausgleicht.
- Doppelklick öffnet den Belegfluss. Gezeigt werden höchstens 500 Posten, die Summen enthalten alle.

## F-28 und F-53: Zahlung buchen

1. Kunde (`F-28`) oder Lieferant (`F-53`) und Währung angeben, dann „Offene Rechnungen“.
2. Buchungsdatum und Geldkonto prüfen. Vorgeschlagen wird Konto 1020, wenn es ein bebuchbares Aktivkonto ist.
3. In der Spalte „Zahlung“ je Rechnung den Betrag eintragen. „Alle ausgleichen“ übernimmt alle offenen Beträge
   und schlägt innerhalb der Frist das vereinbarte Skonto vor.
4. ENTER prüft und summiert, „Buchen“ bucht einen Beleg für alle Rechnungen.

| Vorgang | Soll | Haben |
|---|---|---|
| Zahlungseingang | Geldkonto | Forderungen, je Rechnung eine Position |
| Zahlungsausgang | Verbindlichkeiten, je Rechnung eine Position | Geldkonto |
| Skonto beim Eingang | Gewährte Skonti (netto) und Umsatzsteuer | Forderungen |
| Skonto beim Ausgang | Verbindlichkeiten | Erhaltene Skonti (netto) und Vorsteuer |
| Anzahlung eines Kunden | Geldkonto | Erhaltene Anzahlungen |
| Anzahlung an einen Lieferanten | Geleistete Anzahlungen | Geldkonto |

- Ein kleinerer Betrag ist eine Teilzahlung, die Rechnung bleibt mit dem Rest offen. Mehr als der offene Betrag wird abgelehnt.
- **Skonto** ist ein Bruttobetrag in eigener Spalte; Zahlung und Skonto zusammen gleichen die Rechnung aus. Die Steuer wird je
  Steuerkennzeichen der Rechnung anteilig berichtigt, Rundungsreste gehen in den Nettoanteil. Der Vorschlag gilt nur für noch
  nicht angezahlte Rechnungen und bis „Skonto bis“. Abweichende Beträge sind möglich, ENTER warnt davor.
- **Anzahlung und Überzahlung:** Den Betrag ohne Rechnung in „Anzahlung (ohne Rechnung)“ eintragen, allein oder zusätzlich zu
  Rechnungen. Er steht danach unter „Offene Anzahlungen“ und lässt sich dort mit Rechnungen verrechnen, auch in Teilen.
  Deckt die Verrechnung alles, bewegt der Beleg kein Geld und braucht kein Geldkonto.
- Eine verrechnete Anzahlung lässt sich erst stornieren, wenn der verrechnende Beleg storniert ist.
- **Rechnungskorrekturen** verrechnet `F-28` mit offenen Rechnungen; allein ausgewählt werden sie erstattet. „Alle ausgleichen“ wählt sie
  nicht mit aus.
- Der Ausgleich läuft über das Konto, auf dem die Rechnung gebucht ist, auch wenn die Kontenfindung inzwischen geändert wurde.
- `VF01` und `MIRO` zeigen an der Rechnung „Bezahlt“ und „Offen“; der Belegfluss zeigt die Zahlung.
- Eine Zahlung wird in `FBL3N` storniert wie jeder andere Beleg. Danach sind die Rechnungen wieder offen.
- Eine Rechnung mit wirksamer Zahlung lässt sich nicht stornieren. Zuerst die Zahlung stornieren.

## F150: Mahnlauf

1. Mahndatum und Mindestabstand prüfen (Vorgabe heute, 14 Tage), bei Bedarf einen Kunden angeben, „Vorschlag erstellen“.
2. Je Kunde und Währung entsteht ein Vorschlag, darunter stehen die überfälligen Rechnungen. „Mahnen“ auf „Nein“ lässt einen Kunden aus.
3. „Mahnungen erstellen“ speichert die Briefe. Doppelklick öffnet einen Brief, „Drucken“ in der Symbolleiste druckt ihn.

- Jede Rechnung steigt je Mahnung eine Stufe: Zahlungserinnerung, 2. Mahnung, letzte Mahnung. Der Brief trägt die höchste Stufe
  seiner Rechnungen. Danach wird die Rechnung nicht erneut gemahnt.
- Vor Ablauf des Mindestabstands erscheint eine gemahnte Rechnung nicht im Vorschlag.
- Hat sich seit dem Vorschlag etwas geändert, etwa durch eine Zahlung, wird der Lauf abgelehnt.
- Mahnungen sind unveränderlich. „Mahnungen anzeigen“ listet frühere. Der Brief ist immer deutsch und setzt eine Frist von 10 Tagen.
- Offene Rechnungskorrekturen werden abgezogen. Offene Anzahlungen nicht: vorher in `F-28` verrechnen.

## FF_5: Kontoauszug einlesen

1. Die CAMT.053-Datei (XML) der Bank mit einem Texteditor öffnen, alles kopieren und in das Feld einfügen.
2. Geldkonto wählen, „Einlesen“. Die IBAN wird diesem Konto fest zugeordnet; berichtigen lässt sich das, bis darüber gebucht ist.
3. Umsatz per Doppelklick öffnen, Partner prüfen, „Zuordnen“. Die Zahlungsmaske von `F-28` oder `F-53` erscheint vorbelegt.
4. Verteilung prüfen, „Buchen“. Erst jetzt entsteht ein Beleg. Zahlbetrag und Kontoumsatz müssen übereinstimmen.

- Vorgeschlagen werden offene Rechnungen, deren Nummer im Verwendungszweck steht, bei Lieferanten auch deren Rechnungsnummer
  ab 4 Zeichen. Passt der Betrag mit Skonto genau, wird es angesetzt; ein Mehrbetrag wird Anzahlung.
- Erneutes Einlesen legt vorhandene Umsätze nicht noch einmal an. Vorgemerkte Umsätze werden übersprungen.
- Gebühren und Umbuchungen: mit `FB50` buchen und den Umsatz „Ohne Zahlung erledigen“.
- Wird die Zahlung in `FBL3N` storniert, ist der Umsatz wieder offen.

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
| Zahlung … ist höher als der offene Betrag … | Betrag senken; den Mehrbetrag als Anzahlung eintragen |
| Konto … ist kein Geldkonto | Bank- oder Kassenkonto (Aktiva) wählen, nicht das Forderungskonto |
| Der Text ist kein gültiger CAMT.053-Kontoauszug | Datei vollständig kopieren; über 400.000 Zeichen einen kürzeren Zeitraum abrufen |
| Zahlbetrag … und Kontoumsatz … sind verschieden | Beträge anpassen oder den Rest als Anzahlung eintragen |
| Die offenen Rechnungen von Kunde … haben sich geändert | zurückgehen, Mahnvorschlag neu erstellen |
| Skonto … ist höher als das vereinbarte Skonto … | nur ein Hinweis: Betrag prüfen, Buchen bleibt möglich |
| Die Anzahlung ist mit Beleg … verrechnet | zuerst den genannten Beleg in `FBL3N` stornieren |
| … wurde inzwischen geändert | Partner in `BP` neu öffnen und Änderung wiederholen |
| Rechnung … wurde inzwischen bezahlt oder storniert | zurückgehen und die offenen Rechnungen neu laden |
| … kann nicht storniert werden: Zahlung mit Beleg … | zuerst diese Zahlung in `FBL3N` stornieren |
| Es sind erst … von 12 Buchungsperioden gesperrt | fehlende Perioden in `OB52` sperren |
| Geschäftsjahr … enthält Buchungen und ist noch nicht abgeschlossen | das genannte frühere Jahr zuerst abschließen |
| Geschäftsjahr … ist abgeschlossen (in `OB52`) | zuerst den Abschluss in `FAGLGVTR` zurücknehmen |
| Geschäftsjahr … ist abgeschlossen (beim Buchen) | Buchungsdatum nach dem abgeschlossenen Jahr wählen; auch frühere Jahre sind damit zu |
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
| Offene Posten Kunden, Lieferanten | `FBL5N`, `FBL1N` |
| Mahnen, Mahnungen anzeigen | `F150` |
| Kontoauszug einlesen, Umsätze sehen und erledigen | `FF_5` |
| Umsätze zuordnen und buchen | `FF_5` und `F-28` bzw. `F-53` |
| Partner ändern und sperren | `BP` |
| Buchungsperioden sperren und öffnen | `OB52` |
| Bilanz und GuV anzeigen | `FC10` |
| Firmenprofil, Steuerkennzeichen | `OBY6`, `FTXP` |
| DATEV-Export, Prüferexport, Voranmeldung | `ZDATEV`, `ZGOBD`, `FOTV` |
| Jahresabschluss und Rücknahme | `FAGLGVTR` |

Ohne Recht für `FB50` wird „Stornieren“ nicht angeboten. Buchungen, Stornos und jedes angelegte Konto stehen im Audit-Protokoll.

## Grenzen

- Zahlungen gleichen nur Rechnungen aus `VF01` und `MIRO` aus. Mit `FB50` gebuchte Zahlungen ändern den offenen Betrag nicht.
- **Umsatzsteuer auf Anzahlungen wird nicht gebucht.** Bei der Istversteuerung von Anzahlungen (§ 13 UStG) sind Steuer und
  Anzahlungsrechnung von Hand zu erfassen, etwa mit `FB50`, und bei der Schlussrechnung zurückzunehmen.
- Ein Partner hat genau eine Skontostufe. Eine Anzahlung lässt sich nicht an eine bestimmte Rechnung oder einen Auftrag binden.
- Rückzahlung einer Anzahlung: als Storno in `FBL3N`; eine Teilrückzahlung ist nicht vorgesehen.
- Mahnungen: keine Gebühren und Verzugszinsen, kein Versand, keine Mahnsperre, keine Rücknahme, fester deutscher Text.
- Kontoauszug: nur CAMT.053, höchstens 400.000 Zeichen und ein Konto je Einlesen, keine Anbindung an die Bank. Je Umsatz ein Partner.
  Nennt die Bank keine eigene Referenz, gelten zwei völlig gleiche Umsätze eines Tages aus **verschiedenen** Dateien als einer.
- Keine Zahlungsdatei.
- Perioden sperren nur ganze Monate für alle; keine Sonderperioden und keine Sperre je Kontenart.
- Der Jahresabschluss überträgt nur das Ergebnis. Abschreibungen, Rückstellungen und Bewertungen sind vorher in `FB50` zu buchen;
  Gliederung nach HGB, E-Bilanz und Ergebnisverwendung gibt es nicht.
- Keine Steuerautomatik in `FB50`: Vorsteuer und Umsatzsteuer sind als eigene Positionen zu erfassen.
- Keine Währungsumrechnung; Salden gelten je Währung.
- Belege aus Lieferung und Rechnung nennen ihren Ursprung („Erzeugt durch“) und sind nur dort stornierbar,
  siehe [logistik.md](logistik.md).
- Konten lassen sich hier weder ändern noch sperren.
- Keine Aussage zur GoBD-Konformität. Was technisch vorhanden ist und was der Betrieb selbst regeln muss:
  [Verfahrensdokumentation](../GOBD-VERFAHRENSDOKUMENTATION.md).
