# Benutzerhandbuch TALVIX ERP

**Stand:** 2026-12-26, Version 0.7.0. Für Anwenderinnen und Anwender ohne Vorkenntnisse. Zum Ausprobieren: [Schnellstart](GUIDE.md).

**Wichtig:** TALVIX ist keine geprüfte Buchhaltung. Was fehlt, steht unter [Grenzen](#10-grenzen).

## Inhalt

1. [Grundbegriffe](#1-grundbegriffe)
2. [Anmelden](#2-anmelden)
3. [Oberfläche](#3-oberfläche)
4. [Arbeiten mit Masken](#4-arbeiten-mit-masken)
5. [Meldungen](#5-meldungen)
6. [Passwort, Bildschirmsperre und Abmelden](#6-passwort-bildschirmsperre-und-abmelden)
7. [Transaktionen](#7-transaktionen)
8. [Verwaltung](#8-verwaltung)
9. [Optionen, Scripting und Diagnose](#9-optionen-scripting-und-diagnose)
10. [Grenzen](#10-grenzen)
11. [Glossar](#11-glossar)

## 1. Grundbegriffe

Jede Aufgabe ist eine **Transaktion** mit einem kurzen Code, etwa `ME21N` für „Bestellung anlegen“. Eine Transaktion zeigt eine
oder mehrere **Masken** mit Feldern und Tabellen. Was Sie speichern oder buchen, wird ein **Beleg** mit eigener Nummer.
Alle Daten gehören zu Ihrem **Mandanten**; andere Mandanten sehen sie nicht.

So hängen die Vorgänge zusammen:

| Einkauf | Verkauf | Wirkung |
|---|---|---|
| `ME21N` Bestellung | `VA01` Kundenauftrag | Absicht, noch keine Buchung |
| `MIGO` Wareneingang | `VL01N` Warenausgang | Bestand und Buchhaltung ändern sich |
| `MIRO` Eingangsrechnung | `VF01` Faktura | Forderung oder Verbindlichkeit samt Steuer entsteht |
| `F-53` Zahlungsausgang | `F-28` Zahlungseingang | Rechnung wird ausgeglichen, das Bankkonto ändert sich |

## 2. Anmelden

Starten Sie die Desktop-App oder öffnen Sie die Adresse des Servers im Browser, zum Beispiel `https://erp.firma.de`. Beides
zeigt dieselbe Oberfläche. Im Browser ist das System schon eingetragen.

![Anmeldemaske](images/anmeldung.png)

1. **System** wählen, also den Server, mit dem Sie arbeiten.
2. **Mandant**, **Benutzer** und **Passwort** eintragen. Die Angaben erhalten Sie von Ihrer Administration.
3. Bei Bedarf die **Sprache** wählen, dann „Anmelden“.

„Abbrechen“ setzt die Eingaben zurück. „Passwort speichern“ gibt es nur in der Desktop-App; das Passwort wird dort mit dem
Windows-Datenschutz verschlüsselt abgelegt.

### Zwei-Faktor-Anmeldung (2FA)

Ist 2FA für Ihr Konto aktiv, fragt die Anmeldung nach dem Passwort den 6-stelligen Code aus Ihrer Authenticator-App ab.
„Prüfen“ schließt die Anmeldung ab. Ein- und ausschalten lässt sich 2FA derzeit nicht in der Oberfläche, sondern nur über die
REST-Schnittstelle. Wenden Sie sich dafür an Ihre Administration.

### Meldungen bei der Anmeldung

| Meldung | Abhilfe |
|---|---|
| ungültige Zugangsdaten | Mandant, Benutzer und Passwort prüfen; möglicherweise ist das Konto gesperrt |
| ungültiger oder abgelaufener Code | nächsten Code der Authenticator-App abwarten |
| MFA-Challenge ungültig oder abgelaufen / zu viele Versuche | „Abbrechen“ und neu anmelden |
| zu viele Anfragen | kurz warten |
| Sitzung abgelaufen — bitte neu anmelden | neu anmelden; ohne andere Servereinstellung endet eine Sitzung nach 8 Stunden |

### Verbindungen

![Verbindungsverwaltung](images/verbindungen.png)

„Verbindungen“ in der Anmeldung oder „Springen → Verbindungen“ öffnet die Liste Ihrer Systeme.

| Funktion | Wirkung |
|---|---|
| System hinzufügen | Name und Server-URL sind Pflicht; Mandant, Umgebung (DEV, QA, PROD) und Ordner helfen beim Sortieren |
| Farbkennung | Stein, Schiefer, Lagune oder Ton; „nach Umgebung“ wählt die Farbe selbst |
| Anmelden | wählt das System aus; die eigentliche Anmeldung folgt in der Anmeldemaske |
| Ping | prüft, ob der Server antwortet |
| Stern | hält ein System oben in der Liste |
| Bearbeiten, Löschen | „Löschen“ wirkt sofort und ohne Rückfrage |
| Export, Importieren … | Liste als JSON, XML oder CSV sichern oder einlesen |

Die Liste liegt nur auf Ihrem Rechner. Wechseln Sie das System während einer Sitzung, gilt das ab der nächsten Anmeldung.
`Esc` oder das Kreuz oben rechts schließt das Fenster.

## 3. Oberfläche

![Startseite nach der Anmeldung](images/startseite.png)

| Bereich | Zweck |
|---|---|
| Streifen ganz oben | Farbe des Systems, damit Sie Test und Echtbetrieb nicht verwechseln |
| Titelzeile | aktuelle Transaktion, System und Umgebung; ein Echtsystem heißt dort „Produktivsystem“ |
| Menüs | Menü, Bearbeiten, Springen, System, Hilfe |
| Symbolleiste | Zurück, Beenden, Abbrechen, Sichern, Drucken, Hilfe, Verwaltung |
| Befehl | Transaktionen und Befehle eintippen |
| Tabs | offene Transaktionen, erscheinen ab der ersten |
| Easy Access | Favoriten und alle Transaktionen, für die Sie ein Recht haben; ein- und ausblenden über den Knopf rechts oben; Breite am rechten Rand ziehen, Doppelklick stellt sie zurück |
| Arbeitsbereich | Maske mit Feldern, Tabellen und Meldungen |
| Fußleiste der Maske | Funktionen der Maske, etwa „Buchen“ |
| Statuszeile | links die letzte Meldung, rechts Mandant, Benutzer, System und Maske |

„Drucken“ in der Symbolleiste druckt die ganze Maske. Ein Rechnungsformular als PDF erzeugt nur `VF01`.

**Favoriten:** Fahren Sie im Baum über eine Transaktion und klicken Sie auf den Stern, um sie aufzunehmen oder zu entfernen. Mit der
Tastatur erreicht `Pfeil rechts` den Stern. Die Favoriten gelten je Benutzer und Mandant und liegen nur auf diesem Rechner.

### Transaktion starten

Es gibt drei Wege: Eintrag im Easy-Access-Baum anklicken, Code ins Befehlsfeld tippen oder mit `Strg+K` nach Name oder Code
suchen. Die Suche findet auch Funktionen wie „Verbindungen“ und das Wechseln des Designs.

### Befehlsfeld

Groß- und Kleinschreibung ist egal. `Pfeil hoch` holt frühere Befehle zurück, `F4` zeigt sie als Liste. Gemerkt wird je Benutzer auf
diesem Rechner und nur, was auch ausgeführt wurde.

| Eingabe | Wirkung |
|---|---|
| `ME21N`, `/oME21N` | startet die Transaktion in einem neuen Modus |
| `/nME21N` | schließt den aktuellen Modus und startet die Transaktion |
| `/n` | beendet die aktuelle Transaktion; andere Modi bleiben offen |
| `/o` | zeigt die Liste der offenen Modi: wechseln oder schließen |
| `/i` | löscht den aktuellen Modus |
| `/nend` | meldet ab und fragt vorher, wenn Eingaben nicht gesichert sind |
| `/nex` | meldet sofort ab, **ohne** Rückfrage |
| `SAVE`, `BACK`, `FLOW` … | führt die Funktion der offenen Maske aus, sofern sie dort angeboten wird |

Einen Debugger (`/h`) gibt es nicht.

Jede Transaktion hat zusätzlich einen eigenen Code, zum Beispiel `MM.MAT.010` für `MM01`. Ihre Administration kann einstellen,
dass nur diese eigenen Codes gelten.

### Tabs und Modi

Jede offene Transaktion ist ein **Modus** und hat einen Tab mit Nummer. Höchstens sechs sind gleichzeitig offen, auch dieselbe
Transaktion mehrfach. Ein Klick oder `Alt` und die Nummer wechselt, das Kreuz schließt. Ein Stift im Tab heißt: Hier sind Eingaben noch
nicht gesichert. Neu laden und Abmelden schließen alle Modi.

### Auf dem Smartphone

Öffnen Sie die Adresse des Servers im Browser des Smartphones. Die Oberfläche erkennt die Größe des Fensters und stellt sich um, auch
beim Drehen; Eingaben bleiben erhalten. Aufgeklappte Foldables und Tablets ab 700 px Breite zeigen den gewohnten Aufbau.

| Sie möchten | So geht es |
|---|---|
| eine Transaktion starten | Knopf oben links öffnet Easy Access, die Lupe sucht nach Name oder Code |
| ein Menü öffnen | die drei Punkte oben rechts, dort stehen alle Menüs untereinander, auch „Drucken“ und „Abmelden“ |
| eine Maske zurück | Pfeil links neben dem Befehlsfeld |
| Hilfe zu einem Feld | Feld antippen, dann das Fragezeichen neben dem Befehlsfeld |
| eine Zeile öffnen | einmal antippen |
| alle Spalten sehen | Tabelle seitlich wischen, unnötige Spalten über das Spaltensymbol ausblenden |
| den Modus wechseln | Tabs erscheinen, sobald mehr als ein Modus offen ist |

Mandant und Benutzer zeigt „Benutzerinformationen“ im Menü.

Tabellen, in denen Sie nur Mengen oder Preise eintragen, etwa in `MIGO`, `VL01N`, `MIRO` und `CO11N`, stehen als Karten untereinander:
eine Karte je Position, ohne seitliches Wischen. Im Querformat unter 480 px Höhe gilt dasselbe.

**Barcodes:** Das Strichcode-Symbol neben einem Feld öffnet die Kamera. Waren ein- und ausbuchen: [`ZSCAN`](#ware-scannen-zscan).
Alles zum Arbeiten mit dem Handy, kurz und für den kleinen Schirm: **[TALVIX auf dem Smartphone](SMARTPHONE.md)**.

### Tastatur

| Taste | Wirkung |
|---|---|
| `Enter` im Feld | prüfen und ergänzen, ohne zu speichern |
| `Strg+S` | Sichern oder Buchen |
| `F1` | im Feld: Beschreibung, technischer Name, Typ, Länge und Pflicht; sonst Tasten und Befehle |
| `F3` | eine Maske zurück; in der Verwaltung: Verwaltung schließen |
| `Shift+F3` | Transaktion beenden, wie der Knopf „Beenden“ |
| `F4` | Wertehilfe in Feldern und Tabellen, bei Datumsfeldern der Kalender, im Befehlsfeld der Verlauf |
| `F8` | „Ausführen“, in Suchmasken „Suchen“ |
| `F12` | Transaktion abbrechen |
| `Alt+1` bis `Alt+6` | Modus nach seiner Nummer |
| `Strg+Tab`, `Strg+Shift+Tab` | nächster oder voriger Modus, nur in der Desktop-App |
| `Strg+Y` | Block in einer Tabelle markieren, siehe [Listen und Tabellen](#listen-und-tabellen) |
| `Strg+K` | Suche nach Transaktionen und Funktionen |
| Pfeiltasten, `Enter` | Zeile in einer Liste wählen und öffnen |

## 4. Arbeiten mit Masken

**Felder:** Ein Stern kennzeichnet Pflichtfelder, graue Felder sind nur Anzeige. Beträge schreiben Sie als `1234,50` oder
`1.234,50`.

**Prüfen und speichern:** `Enter` prüft die Eingaben und ergänzt zum Beispiel Bezeichnung und Preis. Gespeichert wird erst mit
„Sichern“ oder „Buchen“. Wartet die Maske auf den Server, steht oben „Einen Moment …“.

**Wertehilfe:** Felder mit einem kleinen Pfeil bieten eine Suche. `F4` oder ein Klick auf den Pfeil öffnet sie. Teil der Nummer
oder Bezeichnung tippen, mit den Pfeiltasten wählen, `Enter` übernimmt. Bitte die markierte Zeile vor dem Übernehmen prüfen: Oben
steht nicht immer der gesuchte Eintrag. Die Hilfe zeigt höchstens 100 Treffer.

**Frühere Eingaben:** Beim Tippen schlägt ein Feld vor, was Sie dort schon erfolgreich verwendet haben. `Pfeil runter` wählt, `Enter`
übernimmt, `Esc` blendet aus. Gemerkt wird je Mandant und Benutzer nur auf diesem Rechner, nie bei Passwörtern und nicht in Tabellen.
Abschalten und löschen: siehe [Optionen](#9-optionen-scripting-und-diagnose).

![Wertehilfe für das Material](images/wertehilfe.png)

**Gleichzeitiges Arbeiten:** Wer einen Beleg zum Ändern oder Buchen öffnet, sperrt ihn für andere. Sie sehen dann „… wird gerade
von einem anderen Benutzer bearbeitet“. Zurück oder Beenden gibt ihn frei.

### Listen und Tabellen

Ein Doppelklick oder `Enter`, mit dem Finger ein einfaches Tippen, öffnet eine Zeile, wenn es dazu einen Beleg gibt. Über jeder Tabelle stehen ihre Werkzeuge, dieselben
Funktionen bietet ein Rechtsklick. Zeigen Sie auf ein Symbol, erscheint sein Name.

![Materialbewegungen, gruppiert nach Vorgang mit Zwischensummen](images/alv-grid.png)

| Aufgabe | So geht es |
|---|---|
| Sortieren | Überschrift anklicken, erneut für die Gegenrichtung. Mit `Umschalt` kommt eine weitere Stufe dazu |
| Filtern | Feld unter der Überschrift. Text wirkt beim Tippen, bei Zahlen und Daten geben Sie „Von“ und „Bis“ an. „Filter zurücksetzen“ zeigt wieder alles |
| Gruppieren | „Sortieren und gruppieren“, dann unter „Gruppieren nach“ eine Spalte wählen. Ein Klick auf die Gruppe klappt sie zu |
| Summen | „Summen ein-/ausblenden“. Mit Gruppierung kommen Zwischensummen dazu |
| Spalten | „Spalten“ blendet aus, fixiert, ändert Breite und Platz. Mit der Maus: Überschrift verschieben, Rand ziehen |
| Exportieren | „Als CSV exportieren“ oder „Als Excel-Datei exportieren“, mit den gefilterten Zeilen und sichtbaren Spalten, ohne Summen |
| Drucken | „Liste drucken“ druckt nur diese Tabelle, mit Gruppen und Summen |
| Kopieren | „Kopieren“ nimmt die aktuelle Zeile oder den markierten Block |

**Summen:** Addiert wird getrennt nach Währung oder Einheit, damit sich EUR und USD nicht mischen. Preise und laufende Salden
bekommen keine Summe.

**Block markieren (`Strg+Y`):** Bereich mit der Maus oder `Umschalt` und Pfeiltasten wählen, `Strg+C` kopiert ihn, zum Beispiel für
Excel. `Esc` beendet die Auswahl.

**Layouts:** Ihre Einstellungen gelten nur, solange die Maske offen ist. „Layouts“ speichert Spalten, Sortierung, Gruppierung,
Filter und Summen unter einem Namen. Mit „Standard“ gilt ein Layout beim nächsten Öffnen von selbst, „Ausgangslayout“ stellt die
Vorgabe wieder her. Layouts gelten je Benutzer, Mandant und Tabelle und liegen nur auf diesem Rechner.

**Tabellen mit Eingabefeldern** bieten nur Spalten, Blockauswahl und Kopieren. „Zeile hinzufügen“ ergänzt eine Zeile, das Kreuz am
Zeilenende entfernt sie. Leere Zeilen werden übergangen.

### Ungesicherte Eingaben

Gehen Eingaben verloren, fragt TALVIX vorher nach: beim Zurückgehen aus einer Erfassungsmaske, beim Schließen eines Modus, beim
Abmelden, Neuladen und Schließen des Fensters. „Weiter bearbeiten“ behält die Eingaben, „Verwerfen“ löscht sie. Nur `/nex` fragt nie.

## 5. Meldungen

Meldungen stehen in der Maske und in der Statuszeile. Bei Feldfehlern springt der Cursor in das Feld. Ein Klick auf die Statuszeile
zeigt den ganzen Text, den Fehlercode, einen Rat und die letzten Meldungen seit der Anmeldung.

| Zeichen | Bedeutung |
|---|---|
| S | erledigt, zum Beispiel gespeichert oder gebucht |
| I | Hinweis |
| W | Warnung; bitte lesen, bevor Sie fortfahren |
| E | Fehler; der Schritt wurde nicht ausgeführt |

Diese Meldungen können überall vorkommen:

| Meldung | Abhilfe |
|---|---|
| … ist Pflicht | Feld ausfüllen |
| Es sind schon 6 Modi offen | einen Modus schließen, `/o` zeigt die Liste |
| unbekannter Aktionscode | Den Code gibt es nicht; Schreibweise prüfen |
| keine Berechtigung für Transaktion | das Recht bei der Administration anfragen |
| Für … ist noch keine Funktion hinterlegt | Der Code ist nur ein Platzhalter |
| … wurde inzwischen geändert | zurückgehen und den Beleg neu öffnen; Ihre Änderung wurde nicht gespeichert |
| Keine Verbindung zum Server | kurz warten und wiederholen; Ihre Eingaben bleiben stehen |
| Der Server kennt diese Transaktion nicht mehr | „Mit Eingaben neu öffnen“ wählen, siehe unten |

**Verbindung unterbrochen:** TALVIX verbindet sich von selbst wieder. Bis zu zwei Minuten lang geht es an derselben Stelle weiter,
auch die Sperre des Belegs bleibt. War gerade eine Aktion unterwegs, zeigt die Maske danach, ob sie ausgeführt wurde. TALVIX
wiederholt nie eine Aktion von selbst.

Nach längerer Unterbrechung oder einem Neustart des Servers bleiben Ihre Eingaben sichtbar. „Mit Eingaben neu öffnen“ startet die
Transaktion neu und übernimmt sie, ohne zu sichern. Hat inzwischen jemand den Beleg geändert, bleibt der alte Tab zum Abgleich
offen. Passwörter müssen Sie neu eintragen. Heißt es, das Ergebnis der letzten Aktion sei unbekannt, prüfen Sie zuerst in der
Liste „Gebucht“, ob der Beleg schon vorhanden ist.

## 6. Passwort, Bildschirmsperre und Abmelden

„System → Passwort ändern“ verlangt das aktuelle und zweimal das neue Passwort. Ihre anderen Sitzungen enden dabei. Nach fünf
Fehlversuchen ist der Wechsel für 15 Minuten gesperrt. Melden Sie sich über den Anmeldedienst Ihres Unternehmens an, ändern Sie
das Passwort dort.

Die automatische Sperre ist anfangs aus. Unter „System → Optionen“ wählen Sie 1, 5 oder 15 Minuten ohne
Eingabe. Danach erscheint „Sitzung gesperrt“. Mit Ihrem Passwort und „Entsperren“ arbeiten Sie an derselben Stelle weiter. Neu
laden hebt die Sperre nicht auf. Von Hand auslösen lässt sie sich nicht; sperren Sie beim Verlassen des Platzes Windows oder
melden Sie sich ab.

„Abmelden“ oben rechts beendet die Sitzung und schließt alle Modi. Vorher nennt TALVIX die Modi mit ungesicherten Eingaben.

## 7. Transaktionen

Für jede Transaktion brauchen Sie ein eigenes Recht. Alle Felder, Regeln und Meldungen stehen in den verlinkten Anleitungen.
Alle Codes auf einen Blick: [TRANSACTIONS.md](TRANSACTIONS.md).

### Material: `MM01`, `MM02`, `MM03`

**Zweck:** Artikel und Dienstleistungen anlegen, ändern und anzeigen. Details: [material.md](transactions/material.md).

- **Anlegen (`MM01`):** Bezeichnung, Materialart, Einheit und Preis eintragen, „Sichern“. Ohne Materialnummer vergibt das System eine.
- **Ändern (`MM02`):** Nummer eintragen und `Enter`, oder über „Suche“ und „Suchen“ finden. „Sperren“ und „Entsperren“ wirken sofort.
- **Anzeigen (`MM03`):** wie Ändern, aber schreibgeschützt.

| Wichtiges Feld | Hinweis |
|---|---|
| Materialart | „Dienstleistung“ hat keinen Bestand |
| Barcode | freiwillig, nötig zum Scannen; das Symbol daneben liest ihn mit der Kamera |
| Basismengeneinheit | nach der ersten Warenbewegung fest, ebenso solange Stückliste, Fertigungsauftrag oder Preisliste sie benutzen |
| Preis | Vorschlag für Bestellungen **und** Kundenaufträge, solange keine [Preisliste](#preise-und-rabatte-me11-vk11) passt |

| Meldung | Abhilfe |
|---|---|
| Material … ist bereits vorhanden | andere Nummer wählen |
| Material … ist nicht vorhanden | Nummer prüfen oder suchen |
| Material … hat Warenbewegungen: Basismengeneinheit … nicht mehr änderbar | neues Material anlegen |

### Etiketten drucken: `ZLABEL`

**Zweck:** eigene Aufkleber mit Barcode für die angelegten Produkte, in den Größen gängiger DYMO-Rollen.
Größen und Einzelheiten: [material.md](transactions/material.md#etiketten-drucken-zlabel).

1. „Etikett drucken“ in `MM01`, `MM03` oder `ZSCAN`, oder `ZLABEL` starten und Materialien scannen.
2. Größe der eingelegten Rolle wählen, Anzahl eintragen, „Etiketten erzeugen“.
3. „Drucken“. Im Druckdialog dieselbe Größe und **100 %** wählen.

Beim Scannen führt das Etikett wieder zum Produkt. Ohne eigenen Barcode druckt TALVIX die Materialnummer als Strichcode.

### Preise und Rabatte: `ME11`, `VK11`

**Zweck:** Preise je Material hinterlegen, allgemein oder für einen Partner, mit Zeitraum und Mengenstaffel. `ME11` gilt für den Einkauf,
`VK11` für den Verkauf, `ME13` und `VK13` zeigen an. Details:
[LOGISTIK-ERWEITERT.md](LOGISTIK-ERWEITERT.md#preisfindung-und-rabatte).

Belege suchen zuerst den Partnerpreis, dann die allgemeine Liste, dann den Materialpreis. „Preisherkunft“ zeigt, was gilt. Rabatte tragen Sie je
Position oder im Kopf ein, in Prozent und als Betrag.

### Bestellung: `ME21N`, `ME22N`, `ME23N`

**Zweck:** festhalten, was Sie bei einem Lieferanten bestellen. Details: [bestellung.md](transactions/bestellung.md).

1. In `ME21N` den Lieferanten eintragen, mit `F4` suchen oder über „Lieferant anlegen“ neu erfassen.
2. Material und Menge eintragen, `Enter` ergänzt den Rest. Freie Texte ohne Material sind möglich.
3. „Sichern“ und die Nummer notieren.

![Bestellung anlegen](images/bestellung-anlegen.png)

`ME22N` ändert oder storniert, `ME23N` zeigt an und bietet den Belegfluss.

| Wichtiges Feld | Hinweis |
|---|---|
| Währung | kommt vom Lieferanten; Preise werden nicht umgerechnet |
| Preis | kommt aus Preisliste oder Material; ein selbst eingetragener Preis bleibt stehen |
| Lieferdatum | leer bedeutet Belegdatum |

| Meldung | Abhilfe |
|---|---|
| Zeile …: Menge ist Pflicht | Menge eintragen |
| Menge darf nicht unter die gelieferte Menge … sinken | höhere Menge wählen |
| Bestellung … kann nicht storniert werden: … Warenbewegungen | zuerst Rechnung und Wareneingang stornieren |

### Kundenauftrag: `VA01`, `VA02`, `VA03`

**Zweck:** festhalten, was ein Kunde bestellt hat. Details: [kundenauftrag.md](transactions/kundenauftrag.md).

Bedienung, Felder und Meldungen entsprechen der Bestellung, mit Kunde statt Lieferant. Zusätzlich gibt es die Kundenreferenz.
Auch hier kommt der Preis aus Preisliste oder Material.

### Retoure und Gutschrift

**Zweck:** Ware zurücknehmen oder einen Preisnachlass geben. Details:
[LOGISTIK-ERWEITERT.md](LOGISTIK-ERWEITERT.md#retouren-und-gutschriften).

1. In `VA01` die Auftragsart „Retoure“ oder „Gutschriftsanforderung“ wählen und die Faktura angeben.
2. Bei einer Retoure den Eingang der Ware in `ZRET` buchen. Eine Gutschrift bewegt keine Ware.
3. In `VF01` die Rechnungskorrektur buchen. `F-28` verrechnet oder erstattet sie.

Für Lieferanten gibt es das noch nicht.

### Wareneingang: `MIGO`

**Zweck:** gelieferte Ware zur Bestellung annehmen. Details: [logistik.md](transactions/logistik.md).

1. Bestellung unter „Offen“ doppelt anklicken oder die Nummer eintragen und `Enter`.
2. Menge prüfen. Teilmengen sind erlaubt; leer oder 0 lässt die Position aus. „Endlieferung“ schließt den Rest der Position.
3. „Buchen“. Der Beleg nennt auch den Buchungsbeleg.

| Meldung | Abhilfe |
|---|---|
| Überlieferung ist nicht erlaubt, offen sind … | Menge senken oder zuerst die Bestellmenge in `ME22N` erhöhen |
| Bestellung … ist vollständig geliefert | nichts zu tun |
| Konto … fehlt | in `FB50` „Standardkonten ergänzen“ wählen |

### Ware scannen: `ZSCAN`

**Zweck:** eingehende und ausgehende Ware mit Barcode zählen und buchen, am Handy oder mit Hand-Scanner.
Details: [logistik.md](transactions/logistik.md#ware-scannen-zscan). Mit dem Handy: [SMARTPHONE.md](SMARTPHONE.md).

![Vorgang wählen, zählen, gebuchter Beleg](images/scannen.png)

1. Vorgang wählen: Eingang oder Ausgang, mit oder ohne Bestellung und Auftrag.
2. Bestellung oder Auftrag öffnen. Das Symbol neben der Nummer liest sie vom Lieferschein.
3. „Scannen“ antippen und die Codes nacheinander in den Rahmen halten. Jeder Code zählt einmal; für dasselbe Teil noch einmal kurz wegnehmen
   und wieder hinhalten. Ein hoher Ton heißt gezählt, ein tiefer Ton abgelehnt.
4. „Buchen“. Bis dahin ist nichts gespeichert.

**Nachschlagen:** Ein Code, der schon im Menü von `ZSCAN` gescannt wird, zeigt das Produkt mit Preis und Bestand.
**Neu anlegen:** Ist der Code unbekannt, öffnet sich die Maske zum Anlegen mit dem Barcode. Das braucht das Recht auf `MM01`.

**Hand-Scanner (USB, Funk, Bluetooth):** anstecken und scannen, der Cursor muss nicht im Feld stehen. Ist keine Transaktion offen, zeigt ein Scan das
Produkt. Voraussetzungen und Hilfe: [Hand-Scanner](transactions/logistik.md#hand-scanner).

Der Barcode muss im Materialstamm stehen (`MM01`, `MM02` oder [Datenübernahme](#datenübernahme-zimport)). Bei Kartons „Menge je Scan“ anpassen;
der Wert bleibt stehen, bis Sie ihn ändern.

| Meldung | Abhilfe |
|---|---|
| Die Kamera läuft nur über HTTPS | „Foto aufnehmen“ oder eintippen; dauerhaft hilft die [Administration](INSTALLATION.md#kamera-für-den-barcode-scanner) |
| Der Browser hat keinen Zugriff auf die Kamera | in den Einstellungen des Browsers für diese Seite erlauben |
| Zu „…“ gibt es kein Material | Barcode in `MM02` eintragen oder das Material anlegen |
| Offen sind nur … | „Menge je Scan“ und die gezählte Menge prüfen |

### Ware ohne Bestellung oder Auftrag: `MB1C`, `MB1A`

**Zweck:** Ware einbuchen (`MB1C`), etwa Muster oder Funde, oder ausbuchen (`MB1A`), etwa Bruch oder Eigenverbrauch. Beide stehen auch in `ZSCAN`.
Details: [logistik.md](transactions/logistik.md#ohne-bestellung-oder-auftrag-mb1c-mb1a).

Material scannen oder eintippen, Menge und bei Eingängen den Preis prüfen, **Grund** eintragen, „Buchen“. Der Grund ist Pflicht. Stornieren:
„Belege“, Beleg öffnen, „Stornieren“. Ab Werk darf das nur die Rolle `WAREHOUSE_LEAD`.

### Eingangsrechnung: `MIRO`

**Zweck:** Rechnung des Lieferanten zur gelieferten Ware buchen. Details: [logistik.md](transactions/logistik.md).

1. Bestellung unter „Offen“ öffnen. Berechnen lässt sich nur, was geliefert ist.
   Liegt eine XRechnung oder ein ZUGFeRD-PDF vor, stattdessen „E-Rechnung einlesen“ wählen: TALVIX füllt die Maske und nennt Abweichungen.
2. Rechnungsnummer des Lieferanten eintragen, Netto und Steuer je Position prüfen, `Enter` rechnet.
3. „Buchen“.

![Eingangsrechnung nach der Prüfung](images/eingangsrechnung.png)

| Wichtiges Feld | Hinweis |
|---|---|
| Rechnungsbetrag brutto (Kontrolle) | freiwillig; muss, wenn gefüllt, genau zur Summe passen |
| Netto je Position | änderbar; Abweichungen zum Wareneingang werden als Preisdifferenz gebucht |

| Meldung | Abhilfe |
|---|---|
| Rechnungsbetrag … stimmt nicht mit der Summe … überein | Beträge und Steuerkennzeichen mit der Rechnung vergleichen |
| Rechnungsnummer … ist bereits als Eingangsrechnung … erfasst | Rechnung ist schon gebucht |

### Warenausgang: `VL01N`

**Zweck:** Ware zum Kundenauftrag ausliefern. Details: [logistik.md](transactions/logistik.md).

Auftrag unter „Offen“ öffnen, Menge und „Freier Bestand“ vergleichen, „Buchen“.

| Meldung | Abhilfe |
|---|---|
| Bestand reicht nicht, frei sind …, benötigt werden … | Teilmenge liefern oder erst Wareneingang buchen |
| Kundenauftrag … ist vollständig geliefert | nichts zu tun |

### Faktura: `VF01`

**Zweck:** gelieferte Ware dem Kunden berechnen. Details: [logistik.md](transactions/logistik.md).

Auftrag unter „Offen“ öffnen, Menge und Steuer prüfen, `Enter` rechnet, „Buchen“. Dabei entsteht die Rechnung als PDF. Das Feld
„Rechnungsformat“ ergänzt eine XRechnung oder macht das PDF zu ZUGFeRD. Fehlen Angaben zu Firma oder Kunde, wird trotzdem gebucht und die
Meldung nennt sie; danach im Beleg „Rechnung erstellen“ wählen. Verschicken müssen Sie die Datei selbst.
Details: [DACH-FINANZEN.md](DACH-FINANZEN.md#ausgangsrechnung-vf01).

„Es gibt keine gelieferte Menge, die noch zu berechnen ist“ heißt: zuerst den Warenausgang buchen, oder alles ist schon berechnet.

### Stornieren von `MIGO`, `MIRO`, `VL01N` und `VF01`

Beleg über seine Nummer oder die Liste „Gebucht“ öffnen, „Stornieren“, Stornodatum prüfen, „Storno buchen“. Es entsteht ein
Gegenbeleg, das Original bleibt erhalten. Reihenfolge: erst die Rechnung, dann die Warenbewegung. Sonst erscheint „… kann nicht
storniert werden: Rechnung … ist nachgefolgt“.

In `MIRO` und `VF01` fehlen stornierte Rechnungen und ihre Stornobelege in der Liste „Gebucht“. „Stornierte Belege“ auf „Anzeigen“
stellen und `Enter` drücken blendet sie ein. `MIGO` und `VL01N` zeigen Stornos immer.

### Belegfluss (`FLOW`)

**Zweck:** zusammengehörige Belege auf einen Blick. „Belegfluss“ gibt es in angezeigten Bestellungen und Aufträgen, in
gebuchten Belegen und in Buchungsbelegen aus `FBL3N`. `FLOW` im Befehlsfeld wirkt nur, wenn die Maske diesen Knopf hat.

![Belegfluss einer Faktura](images/belegfluss.png)

Oben steht der Betrag des Belegs, von dem Sie kommen; er ist auch in der Liste hervorgehoben. Folgebelege stehen eingerückt unter
ihrem Vorgänger. Bei Stornos ist der alte Betrag durchgestrichen, und der Stornobeleg nennt, was er aufhebt. Klick oder `Enter`
öffnet einen Beleg zum Lesen, „Als Tabelle“ zeigt dieselben Belege als Liste. Fehlen Ihnen Rechte, werden Belege ausgelassen und die Maske weist
darauf hin. Vollständig gelieferte und berechnete Aufträge stehen auf „Abgeschlossen“.

### Bestandsübersicht: `MMBE`

**Zweck:** Was ist da, was ist bestellt, was ist versprochen? Details: [logistik.md](transactions/logistik.md#bestand).

Ohne Eingabe erscheinen alle Materialien außer Dienstleistungen. Zum Eingrenzen Nummer oder Bezeichnung eintragen und „Ausführen“.

![Bestandsübersicht](images/bestandsuebersicht.png)

„Verfügbar“ ist „Frei“ minus „Reserviert“ und kann negativ sein. Reservierungen halten keine Ware zurück.

### Materialbewegungen: `MB51`

**Zweck:** alle Zu- und Abgänge nachvollziehen. Zeitraum und bei Bedarf Material eintragen, „Ausführen“. Abgänge sind negativ.
Doppelklick öffnet den Beleg zum Lesen. Wie Sie nach Material oder Vorgang gruppieren, steht unter
[Listen und Tabellen](#listen-und-tabellen). „Keine Bewegungen in dieser Auswahl“: Zeitraum oder Material ändern.

### Stückliste und Fertigung: `CS01`, `CO01`, `CO11N`

**Zweck:** eigene Erzeugnisse aus Komponenten herstellen. Details:
[LOGISTIK-ERWEITERT.md](LOGISTIK-ERWEITERT.md#stücklisten-und-fertigung).

1. In `CS01` je Erzeugnis die Komponenten mit Menge und Ausschuss erfassen.
2. In `CO01` einen Fertigungsauftrag mit Menge anlegen. Fehlende Komponenten sind eine Warnung.
3. In `CO11N` die fertige Menge rückmelden, auch in Teilen. Das bucht Komponenten ab und das Erzeugnis zu.

`CS02` und `CO02` ändern, `CS03` und `CO03` zeigen an. Löhne und Maschinenkosten rechnet TALVIX nicht ein. „Konto 1320 … fehlt“: in `FB50`
„Standardkonten ergänzen“ wählen.

### Kassenumsätze: `ZKASSE`

**Zweck:** Umsätze eines angebundenen Kassensystems prüfen und buchen oder aus einer Datei einlesen. TALVIX selbst ist keine Kasse.
Einrichtung, Schnittstelle und Datei: [KASSE.md](KASSE.md).

Beim Öffnen steht dort, was noch nicht gebucht ist, mit dem Grund. Grund beheben, dann „Alle offenen buchen“. „Datei einlesen“ übernimmt einen
Export der Kasse, „Vorlage herunterladen“ zeigt den Aufbau.

### Sachkontenbeleg: `FB50`

**Zweck:** Buchungen ohne Bestellung oder Auftrag, etwa eine Barabhebung. Details: [buchhaltung.md](transactions/buchhaltung.md).

1. Je Zeile ein Konto und einen Betrag in Soll **oder** Haben eintragen, mindestens zwei Zeilen.
2. `Enter` prüft. „Beleg ist ausgeglichen, aber noch nicht gebucht“ heißt: Die Beträge stimmen.
3. „Buchen“.

„Konto anlegen“ erfasst ein neues Konto. „Startkontenplan anlegen“ oder „Standardkonten ergänzen“ erscheinen nur, solange
Konten fehlen.

| Meldung | Abhilfe |
|---|---|
| Position …: Konto … ist nicht vorhanden | Konto mit `F4` wählen oder anlegen |
| Ein Beleg braucht mindestens zwei Positionen | Gegenkonto ergänzen |
| Soll und Haben sind nicht ausgeglichen: Differenz … | Beträge berichtigen |

### Kontensalden: `FBL3N`

**Zweck:** Salden, Einzelposten und Buchungsbelege ansehen. Details: [buchhaltung.md](transactions/buchhaltung.md#fbl3n-kontensalden).

Zeitraum und Währung wählen, „Ausführen“. Doppelklick auf ein Konto zeigt die Einzelposten, ein weiterer den Beleg.

![Kontensalden](images/kontensalden.png)

Habensalden sind negativ. Belege aus `FB50` lassen sich hier mit „Stornieren“ zurücknehmen, wenn Sie auch das Recht für `FB50`
haben. Belege aus Lieferung und Rechnung nennen unter „Erzeugt durch“ ihren Ursprung und sind nur dort stornierbar.

Stornierte Belege sind ab Werk ausgeblendet, wenn Beleg und Stornobeleg im Zeitraum liegen und sich genau aufheben. „Stornierte
Belege“ auf „Anzeigen“ zeigt sie. Anfangs- und Endsalden sind in beiden Fällen gleich.

### Geschäftspartner pflegen: `BP`

**Zweck:** Kunden und Lieferanten ändern oder sperren, Anschrift, Steuerangaben und Zahlungsbedingungen hinterlegen. Rolle wählen, „Ausführen“,
Doppelklick, ändern, „Sichern“. Zahlungsziel und Skonto gelten für neue Rechnungen, gebuchte bleiben unverändert.

„… wurde inzwischen geändert“: zurückgehen, den Partner neu öffnen und die Änderung wiederholen.

### Offene Posten: `FBL5N` und `FBL1N`

**Zweck:** sehen, wer was bis wann zahlen muss. `FBL5N` zeigt Kunden, `FBL1N` Lieferanten. Details:
[buchhaltung.md](transactions/buchhaltung.md#fbl5n-und-fbl1n-offene-posten).

Partner freilassen für alle, Stichtag wählen, „Ausführen“. Anzahlungen stehen mit Minus. Doppelklick öffnet den Belegfluss.

### Zahlung buchen: `F-28` und `F-53`

**Zweck:** offene Rechnungen ausgleichen. `F-28` ist der Zahlungseingang vom Kunden, `F-53` der Zahlungsausgang an den
Lieferanten. Details: [buchhaltung.md](transactions/buchhaltung.md#f-28-und-f-53-zahlung-buchen).

1. Kunde oder Lieferant wählen (`F4`), dann „Offene Rechnungen“.
2. In der Spalte „Zahlung“ die Beträge eintragen oder „Alle ausgleichen“ wählen. Ein kleinerer Betrag ist eine Teilzahlung.
3. Skonto prüfen: Innerhalb der Frist schlägt „Alle ausgleichen“ es vor, die Steuer wird mit berichtigt.
4. Buchungsdatum und Geldkonto prüfen, „Buchen“.

Geld ohne Rechnung oder mehr als offen? Den Mehrbetrag in „Anzahlung (ohne Rechnung)“ eintragen. Später steht er unter „Offene
Anzahlungen“ und wird in der Spalte „Verrechnung“ mit Rechnungen verrechnet. Umsatzsteuer auf Anzahlungen bucht TALVIX nicht.

An der Rechnung stehen danach „Bezahlt“ und „Offen“. Falsch gebucht? Die Zahlung in `FBL3N` stornieren, dann ist die Rechnung
wieder offen. Bezahlte Rechnungen lassen sich erst danach stornieren.

| Meldung | Abhilfe |
|---|---|
| … hat keine offenen Rechnungen in … | Partner und Währung prüfen |
| Zahlung … ist höher als der offene Betrag … | Betrag senken, Rest als Anzahlung eintragen |
| Die Anzahlung ist mit Beleg … verrechnet | zuerst den genannten Beleg stornieren |
| Rechnung … wurde inzwischen bezahlt oder storniert | zurückgehen und neu öffnen |

### Mahnlauf: `F150`

**Zweck:** Kunden an überfällige Rechnungen erinnern. „Vorschlag erstellen“, Kunden bei Bedarf auf „Nein“ stellen, „Mahnungen
erstellen“. Doppelklick öffnet den Brief, „Drucken“ druckt ihn. Details: [buchhaltung.md](transactions/buchhaltung.md#f150-mahnlauf).

TALVIX bucht keine Mahngebühren oder Zinsen und versendet nichts.

### Kontoauszug einlesen: `FF_5`

**Zweck:** Zahlungen aus dem Kontoauszug der Bank buchen. Details: [buchhaltung.md](transactions/buchhaltung.md#ff_5-kontoauszug-einlesen).

1. CAMT.053-Datei (XML) im Texteditor öffnen, alles kopieren, einfügen, „Einlesen“.
2. Umsatz per Doppelklick öffnen, Partner prüfen, „Zuordnen“.
3. Vorschlag prüfen, „Buchen“. Ohne diese Bestätigung wird nichts gebucht.

Umsätze ohne Rechnung, etwa Gebühren, mit `FB50` buchen und „Ohne Zahlung erledigen“ wählen.

### Buchungsperioden: `OB52`

**Zweck:** abgeschlossene Monate vor weiteren Buchungen schützen. Geschäftsjahr eingeben, `Enter`, Status je Monat auf
„Gesperrt“ oder „Offen“ stellen, „Sichern“. Die Sperre gilt für alle Buchungen und Stornos des Mandanten.

„Buchungsperiode … ist gesperrt“: ein Buchungsdatum in einem offenen Monat wählen oder den Monat öffnen lassen.

### Bilanz und GuV: `FC10`

**Zweck:** Ergebnis eines Zeitraums und Vermögen zum Stichtag je Währung. Zeitraum, Stichtag und Währung wählen, „Ausführen“.
Details: [buchhaltung.md](transactions/buchhaltung.md#fc10-bilanz-und-guv).

### Jahresabschluss: `FAGLGVTR`

**Zweck:** ein beendetes Geschäftsjahr abschließen und das Ergebnis vortragen. Details:
[buchhaltung.md](transactions/buchhaltung.md#faglgvtr-jahresabschluss).

1. In `OB52` alle zwölf Monate sperren.
2. Geschäftsjahr eingeben, „Testlauf“. Hindernisse stehen unter „Meldungen“.
3. Zahlen prüfen, „Jahr abschließen“.

Ein abgeschlossenes Jahr lässt sich nur mit „Abschluss zurücknehmen“ wieder öffnen, das jüngste zuerst.

### Firma, Steuer und Übergabe: `OBY6`, `FTXP`, `ZDATEV`, `ZGOBD`, `FOTV`

**Zweck:** Angaben für Rechnungen pflegen und Daten an Steuerberatung, Prüfer und Finanzamt übergeben. Einrichtung, Ablauf und Grenzen:
[DACH-FINANZEN.md](DACH-FINANZEN.md).

| Code | Was Sie tun |
|---|---|
| `OBY6` | Firma, Anschrift, Steuernummern und Bankverbindung eintragen. Ohne sie ist keine Rechnung vollständig |
| `FTXP` | Steuerkennzeichen für DATEV, E-Rechnung und Voranmeldung zuordnen |
| `ZDATEV` | einmal einrichten und Konten zuordnen, dann je Zeitraum die Dateien für DATEV erzeugen |
| `ZGOBD` | ZIP mit den Daten eines Zeitraums für eine Prüfung erzeugen |
| `FOTV` | Umsatzsteuer-Voranmeldung ermitteln. **Ab Werk wird nichts an das Finanzamt gesendet**, der Testbetrieb prüft nur den Aufbau |

**Anlagen:** In `VF01`, `MIRO` und `FBL3N` hängt „Anlage hinzufügen“ Dateien an gebuchte Belege. Entfernen lassen sie sich nicht.

### Datenübernahme: `ZIMPORT`

**Zweck:** Material, Kunden, Lieferanten und Anfangsbestände aus CSV oder Excel (XLSX) übernehmen. Vorlage herunterladen, ausfüllen, Datei
wählen, „Prüfen (Probelauf)“, dann „Übernehmen“. Enthält die Datei einen Fehler, wird nichts übernommen. Details: [IMPORT.md](IMPORT.md).

### Benutzer pflegen: `SU01`

**Zweck:** Benutzer anlegen, Rollen zuordnen, sperren, Passwort zurücksetzen. Nur für die Administration.
Details: [benutzer.md](transactions/benutzer.md).

- **Anlegen:** „Anlegen“, Name und zweimal das Passwort eintragen, Rollen auf „Ja“ stellen, „Sichern“.
- **Rollen ändern:** Benutzer doppelt anklicken, „Rollen ändern“, „Ja“ oder „Nein“ wählen, „Sichern“.
- **Sperren und Entsperren:** wirken sofort. Sperren beendet alle Sitzungen des Benutzers.
- **Passwort zurücksetzen:** neues Passwort zweimal eintragen, „Sichern“. Alle Sitzungen des Benutzers enden.

Nach einer Fehlermeldung sind die Passwortfelder leer und neu auszufüllen.

| Meldung | Abhilfe |
|---|---|
| Passwort: mindestens … Zeichen | längeres Passwort wählen; Vorgabe sind 8 Zeichen |
| Die Passwörter stimmen nicht überein | beide Felder neu ausfüllen |
| Eigener Benutzer: Sperren, Rollenentzug und Passwort zurücksetzen sind hier nicht möglich | eine andere Person mit Verwaltungsrechten bitten |

Das eigene Passwort ändern Sie unter „System → Passwort ändern“.

## 8. Verwaltung

„Verwaltung“ in der Symbolleiste öffnet die Bereiche für die Administration, ein weiterer Klick oder `F3` schließt sie. Ohne Recht bleibt
der Bereich leer und „keine Berechtigung“ erscheint. Rückfragen gibt es hier nicht: „Sperren“, „Beenden“, „Widerrufen“ und
„Löschen“ wirken sofort.

![Rollen und Berechtigungen](images/verwaltung-rollen.png)

| Bereich | Zweck |
|---|---|
| Benutzer | anlegen, sperren, entsperren; mehr Funktionen bietet `SU01` |
| Rollen | Rollen anlegen, Rechte geben, Rollen zuweisen |
| Mandanten | Mandanten anlegen und anzeigen |
| Sitzungen | aktive Anmeldungen sehen und beenden |
| Audit-Log | Änderungen nachvollziehen |
| Systemmeldungen | Hinweise, die Benutzer nach der Anmeldung kurz eingeblendet bekommen |
| API-Keys | Zugang für andere Programme |
| Webhooks | Benachrichtigung anderer Systeme bei Ereignissen |
| Connectoren | Daten aus anderen Quellen einlesen |

### Rollen

Für die üblichen Aufgaben gibt es fertige [Vorlagenrollen](transactions/benutzer.md#vorlagenrollen). Eine eigene Rolle anlegen:

1. Unter „Neue Rolle“ einen Namen eintragen, „Rolle anlegen“.
2. Rolle wählen, Objekttyp `transaction`, Objektname zum Beispiel `MM03`, Aktivität `execute`, dann „Geben“. Je Transaktion einmal.
3. Rolle und Benutzername wählen, „Rolle zuweisen“.

Die Liste zeigt nur die Anzahl der Rechte, nicht welche. Ein Recht zurücknehmen oder eine Rolle löschen geht hier nicht; die
Zuordnung zu einem Benutzer nehmen Sie in `SU01` zurück. Vergeben Sie `*`, Rechte auf `role` und die Rolle `FULL_ACCESS` nur an
die Administration: Sie erlauben praktisch alles.

### API-Keys

Name, Scopes und Gültigkeit in Tagen eintragen (0 = unbegrenzt), „Erstellen“. Der Schlüssel wird nur einmal angezeigt: sofort
kopieren und sicher ablegen. `admin` öffnet die Verwaltungs-Schnittstelle, `scim` die Benutzersynchronisation,
`pos` nur die [Kassenschnittstelle](KASSE.md). Ein Schlüssel handelt
im Namen der Person, die ihn erstellt hat. Er bleibt gültig, wenn deren Passwort zurückgesetzt wird. „Widerrufen“ macht ihn ungültig.

### Webhooks

Name und URL eintragen, Ereignisse mit Komma trennen (leer = alle), „Anlegen“. „Test“ sendet eine Probe. Ereignisse sind
`user.created`, `user.locked`, `user.unlocked` und `tenant.created`. Aktionen in `SU01` lösen keine Webhooks aus, und
fehlgeschlagene Sendungen werden nicht wiederholt. „Secret-Env“ ist der Name einer Umgebungsvariablen auf dem Server mit dem
Präfix `TALVIX_CONN_`, nicht das Geheimnis selbst.

### Connectoren

1. Typ wählen. Die Beispielkonfiguration wird übernommen.
2. Name, Konfiguration und bei Bedarf Mapping und Intervall in Minuten (0 = aus) anpassen, „Connector anlegen“.
3. „Test“ prüft die Verbindung, „Dry-Run“ liest ohne zu schreiben, „Ausführen“ liest wirklich ein. „Läufe“ zeigt das Protokoll.

Eingelesene Zeilen landen in einer Zwischenablage, nicht direkt in Material oder Belegen; ansehen lassen sie sich nur über die
REST-Schnittstelle. Einige Typen der Liste sind nicht unterstützt, unter anderem Oracle, ODBC, SQLite und IMAP.
Details: [CONNECTOR_API.md](CONNECTOR_API.md).

### Audit-Log

Die Ansicht zeigt die neuesten 100 Einträge zur Auswahl. Filter müssen genau passen; „Akteur“ ist
der Benutzername, Groß- und Kleinschreibung ist egal. „Export JSON“ und „Export CSV“ liefern alle Einträge zum Filter. Bricht
ein Export ab, erscheint eine Meldung und es wird keine Datei gespeichert.
Anmeldungen, Fehlversuche und das Starten von Transaktionen werden nicht aufgezeichnet.

## 9. Optionen, Scripting und Diagnose

„System → Optionen“ öffnet alle Einstellungen. Jede Änderung wirkt sofort und gilt nur für diesen Browser oder diese App.

![Optionen](images/optionen.png)

| Option | Werte |
|---|---|
| Design | System, Hell, Dunkel |
| Akzent | Teal, Blau, Orange, Graphit |
| Schriftgröße | Klein, Normal, Groß, Sehr groß |
| Sprache | Deutsch, English; auch offene Masken wechseln sofort, Ihre Daten bleiben unverändert |
| Ansicht nach der Anmeldung | Startseite, Startseite ohne Easy Access, Verwaltung |
| Automatisch sperren | aus, 1, 5, 15 Minuten |
| Eingaben merken und vorschlagen | an oder aus; „Historie löschen“ entfernt gemerkte Eingaben und den Befehlsverlauf |
| Skripte aufzeichnen und abspielen | nur sichtbar, wenn Ihre Administration es erlaubt |

„Zurücksetzen“ stellt den Standard wieder her. Sprache und Historie bleiben. „System → Benutzerinformationen“ zeigt Benutzer,
Mandant und System.

### Scripting

Ein Skript wiederholt Eingaben, die Sie sonst von Hand machen. Es ist ab Werk aus und braucht zwei Schalter: Die Administration
erlaubt es am Server, Sie schalten es in den Optionen ein. Danach gibt es „System → Skripte“.

1. „Aufzeichnen“ wählen und auf der Startseite beginnen. Unten steht, wie viele Schritte aufgezeichnet sind.
2. Transaktion starten, Felder ausfüllen, Funktion auslösen. Danach „Aufzeichnung beenden“.
3. Das Skript erscheint als Text. „Als Datei speichern“ hebt es auf, sonst ist es nach dem Abmelden weg.
4. „Prüfen und abspielen“ zeigt eine Zusammenfassung. Erst „Abspielen“ startet den Lauf.

Während des Laufs ist nur „Stopp“ bedienbar, auch mit `Esc`. Ein bereits gesendeter Schritt wird noch ausgeführt.

**Achtung:** Ein Skript arbeitet mit Ihren Rechten und bucht echte Belege. Öffnen Sie nur Dateien, deren Herkunft Sie kennen.
Skriptdateien enthalten die eingegebenen Werte.

Ein Lauf bricht ab, wenn eine andere Maske erscheint, der Server einen Fehler meldet oder die Verbindung abreißt. Er wiederholt nie
eine Buchung. Prüfen Sie nach einem Abbruch, was schon gebucht ist. Nicht möglich sind geheime Felder wie Passwörter, die
Benutzerpflege, die Verwaltung und das Öffnen von Listenzeilen. Name, Schrittzahl und Ergebnis jedes Laufs stehen im Audit-Log.

Das Format ist JSON. Unbekannte Angaben werden abgelehnt; erlaubt sind höchstens 200 Schritte und 64 KB.

```json
{
  "talvix_script": 1,
  "name": "Material anlegen",
  "steps": [
    { "do": "start", "code": "MM01" },
    { "do": "expect", "screen": "MM01.1" },
    { "do": "set", "field": "description", "value": "Schraube" },
    { "do": "press", "code": "SAVE" },
    { "do": "expect", "message": "S" }
  ]
}
```

| Schritt | Angaben | Wirkung |
|---|---|---|
| `start` | `code` | Transaktion starten |
| `set` | `field`, `value` | Feld setzen |
| `cell` | `table`, `row` (ab 1), `column`, `value` | Tabellenzelle setzen; die Zeile nach der letzten wird angelegt |
| `press` | `code` | Funktion auslösen, etwa `ENTER`, `SAVE` oder `CANCEL` |
| `expect` | `screen` und/oder `message` (`S`, `I`, `W`, `E`) | Maske oder Meldungsart prüfen; nach jedem Maskenwechsel nötig |
| `read` | `field` | Wert am Ende im Ergebnis anzeigen |
| `pause` | `ms` (höchstens 10000) | warten |

### Diagnosepaket

„Hilfe → Diagnosepaket“ hilft bei der Fehlersuche. Sie sehen zuerst den vollständigen Inhalt, „Datei speichern“ legt ihn als
`talvix-diagnose.json` ab. TALVIX versendet nichts; Sie entscheiden, wem Sie die Datei geben.

Enthalten sind Versionen von App und Betriebssystem, Serveradresse, Verbindungsstatus, Antwortzeit des Servers, Ihre Optionen und
die letzten Fehlercodes mit Uhrzeit. Nicht enthalten sind Passwörter, Benutzernamen, Mandant, Feldwerte und Belege.

## 10. Grenzen

TALVIX bildet die Kette vom Auftrag bis zur bezahlten Rechnung ab und ersetzt **keine geprüfte Buchhaltung**. Eine Aussage zur
GoBD-Konformität gibt es nicht, nur eine [Vorlage zur Verfahrensdokumentation](GOBD-VERFAHRENSDOKUMENTATION.md). Klären Sie den Einsatz mit Ihrer Steuerberatung. Es fehlen:

- Umsatzsteuer auf Anzahlungen, Istversteuerung, innergemeinschaftlicher Erwerb und § 13b, mehrere Skontostufen, Mahngebühren, Verzugszinsen und Zahlungsdateien
- Übermittlung der Voranmeldung ohne eigenes ERiC und Zertifikat; Vordrucke gibt es für 2026 und 2027
- Retouren und Gutschriften von Lieferanten
- Löhne, Maschinenkosten und Plankosten in der Fertigung
- Import von offenen Posten, Salden, Stücklisten und Preisen
- Direkte Anbindung an die Bank; Kontoauszüge werden als CAMT.053 eingefügt
- Abschreibungen, Rückstellungen und eine Bilanzgliederung nach HGB
- Freigaben, Inventur, Lagerorte und Chargen
- Umrechnung von Einheiten und Währungen
- Versand von Rechnungen und Belegen, Formulare für Bestellung und Lieferschein
- Ändern oder Sperren von Konten nach dem Anlegen
- Pflege von Steuersätzen und Kontenfindung in der Oberfläche; `FTXP` ordnet nur vorhandene Kennzeichen zu

Grenzen je Vorgang stehen in den Anleitungen unter [Transaktionen](TRANSACTIONS.md), Grenzen im Betrieb im
[Runbook](RUNBOOK.md#9-bekannte-grenzen).

## 11. Glossar

| Begriff | Bedeutung |
|---|---|
| Audit-Log | Protokoll, wer was geändert hat |
| Beleg | gespeicherter Vorgang mit Nummer |
| Belegfluss | Kette zusammengehöriger Belege |
| Buchungsbeleg | Eintrag in der Buchhaltung, Nummer mit Jahr, etwa 14/2026 |
| Connector | Verbindung zum Einlesen fremder Daten |
| E-Rechnung | Rechnung als strukturierte Datei: XRechnung (XML) oder ZUGFeRD (PDF mit XML) |
| Faktura | Rechnung an den Kunden |
| Gleitender Durchschnitt | Bestandswert geteilt durch Menge; damit werden Abgänge bewertet |
| Kontenfindung | Zuordnung, welcher Vorgang auf welches Konto bucht |
| Layout | gespeicherte Darstellung einer Tabelle |
| Mandant | abgeschlossener Datenbereich, meist ein Unternehmen |
| Maske | Bildschirmseite einer Transaktion |
| Modus | eine offene Transaktion mit eigenem Tab |
| Rechnungskorrektur | Beleg, der eine Faktura ganz oder teilweise mindert |
| Rolle | Bündel von Rechten, das Benutzern zugeordnet wird |
| Soll und Haben | die zwei Seiten einer Buchung; ihre Summen müssen gleich sein |
| Storno | Gegenbeleg, der eine Buchung aufhebt |
| Stückliste | Komponenten, aus denen ein Erzeugnis besteht |
| Transaktion | Arbeitsschritt mit eigenem Code |
| Vorsteuer, Umsatzsteuer | Steuer auf Einkäufe, Steuer auf Verkäufe |
| WE/RE-Verrechnung | Zwischenkonto zwischen Wareneingang und Rechnung; ausgeglichen, wenn beide gebucht sind |
| Webhook | automatische Nachricht an ein anderes System |
| Wertehilfe | Suche nach gültigen Werten mit `F4` |
