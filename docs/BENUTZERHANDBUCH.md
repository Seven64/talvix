# Benutzerhandbuch TALVIX ERP

**Stand:** 2026-12-24. Für Anwenderinnen und Anwender ohne Vorkenntnisse. Zum Ausprobieren: [Schnellstart](GUIDE.md).

**Wichtig:** TALVIX ist keine geprüfte Buchhaltung. Was fehlt, steht unter [Grenzen](#10-grenzen).

## Inhalt

1. [Grundbegriffe](#1-grundbegriffe)
2. [Anmelden](#2-anmelden)
3. [Oberfläche](#3-oberfläche)
4. [Arbeiten mit Masken](#4-arbeiten-mit-masken)
5. [Meldungen](#5-meldungen)
6. [Bildschirmsperre und Abmelden](#6-bildschirmsperre-und-abmelden)
7. [Transaktionen](#7-transaktionen)
8. [Verwaltung](#8-verwaltung)
9. [Einstellungen](#9-einstellungen)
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

## 2. Anmelden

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
| Anmelden | wählt das System aus; die eigentliche Anmeldung folgt in der Anmeldemaske |
| Ping | prüft, ob der Server antwortet |
| Stern | hält ein System oben in der Liste |
| Bearbeiten, Löschen | „Löschen“ wirkt sofort und ohne Rückfrage |
| Export, Importieren … | Liste als JSON, XML oder CSV sichern oder einlesen |

Die Liste liegt nur auf Ihrem Rechner. Wechseln Sie das System während einer Sitzung, gilt das ab der nächsten Anmeldung.
Schließen Sie das Fenster mit dem Kreuz oben rechts.

## 3. Oberfläche

![Startseite nach der Anmeldung](images/startseite.png)

| Bereich | Zweck |
|---|---|
| Titelzeile | aktuelle Transaktion, System, Mandant und Benutzer |
| Menüs | Menü, Bearbeiten, Springen, System, Hilfe |
| Symbolleiste | Zurück, Beenden, Abbrechen, Sichern, Drucken, Hilfe, Verwaltung |
| Befehl | Transaktion über ihren Code starten |
| Tabs | offene Transaktionen, erscheinen ab der ersten |
| Easy Access | Baum aller Transaktionen; ein- und ausblenden über den Knopf rechts oben |
| Arbeitsbereich | Maske mit Feldern, Tabellen und Meldungen |
| Fußleiste der Maske | Funktionen der Maske, etwa „Buchen“ |
| Statuszeile | letzte Meldung |

„Drucken“ druckt die aktuelle Ansicht über den Browser oder die App. Ein eigenes Belegformular gibt es nicht. Die Favoriten sind
fest vorgegeben.

### Transaktion starten

Es gibt drei Wege: Eintrag im Easy-Access-Baum anklicken, Code ins Befehlsfeld tippen oder mit `Strg+K` nach Name oder Code
suchen. Die Suche findet auch Funktionen wie „Verbindungen“ und das Wechseln des Designs.

### Befehlsfeld

Groß- und Kleinschreibung ist egal. `F4` zeigt die zuletzt verwendeten Eingaben.

| Eingabe | Wirkung |
|---|---|
| `ME21N` | startet die Transaktion in einem neuen Tab |
| `/NME21N` | schließt den aktuellen Tab und startet die Transaktion |
| `/N`, `/NEX` | schließt den aktuellen Tab; andere Tabs bleiben offen |
| `SAVE`, `BACK`, `FLOW` … | führt die Funktion der offenen Maske aus, sofern sie dort angeboten wird |

`/O`, `/I` und `/H` kennt das Feld, führt sie aber nicht aus, sondern zeigt nur einen Hinweis.

Jede Transaktion hat zusätzlich einen eigenen Code, zum Beispiel `MM.MAT.010` für `MM01`. Ihre Administration kann einstellen,
dass nur diese eigenen Codes gelten.

### Tabs

Sie können mehrere Transaktionen gleichzeitig offen halten, auch dieselbe mehrfach. Ein Klick wechselt den Tab, das Kreuz schließt
ihn. Je Verbindung sind höchstens 50 Transaktionen offen, danach erscheint „zu viele offene Transaktionen“.

**Achtung:** Neu laden des Browsers, Abmelden und Schließen des Fensters verwerfen alle offenen Tabs samt Eingaben ohne Rückfrage.

### Tastatur

| Taste | Wirkung |
|---|---|
| `Enter` im Feld | prüfen und ergänzen, ohne zu speichern |
| `Strg+S` | Sichern oder Buchen |
| `F1` | Tastenübersicht |
| `F3` | eine Maske zurück |
| `F4` | Wertehilfe im Feld, im Befehlsfeld der Verlauf |
| `F12` | Transaktion beenden |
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

![Wertehilfe für das Material](images/wertehilfe.png)

**Listen:** Ein Doppelklick öffnet eine Zeile. Die Zeile unter der Überschrift filtert. Bei sortierbaren Spalten sortiert ein
Klick auf die Überschrift, der Spaltenrand lässt sich ziehen. Breite Tabellen lassen sich waagerecht verschieben.

**Eingabetabellen:** „Zeile hinzufügen“ ergänzt eine Zeile, das Kreuz am Zeilenende entfernt sie. Leere Zeilen werden übergangen.

**Ungesicherte Eingaben:** Beim Zurückgehen aus einer Erfassungsmaske und beim Schließen eines Tabs fragt TALVIX: „Ihre Eingaben
sind noch nicht gesichert und gehen verloren. Trotzdem fortfahren?“ „Weiter bearbeiten“ behält sie, „Verwerfen“ löscht sie.

**Gleichzeitiges Arbeiten:** Wer einen Beleg zum Ändern oder Buchen öffnet, sperrt ihn für andere. Sie sehen dann „… wird gerade
von einem anderen Benutzer bearbeitet“. Zurück oder Beenden gibt ihn frei.

## 5. Meldungen

Meldungen stehen in der Maske und in der Statuszeile. Bei Feldfehlern springt der Cursor in das Feld.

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
| keine Berechtigung für Transaktion | Erscheint auch bei einem Tippfehler im Code. Stimmt er, das Recht bei der Administration anfragen |
| Für … ist noch keine Funktion hinterlegt | Der Code ist nur ein Platzhalter |
| … wurde inzwischen geändert | zurückgehen und den Beleg neu öffnen; Ihre Änderung wurde nicht gespeichert |
| keine aktive Transaktion | Die Verbindung zum Server war unterbrochen. Eingaben notieren, Tab schließen, Transaktion neu starten |
| WebSocket not connected | keine Verbindung zum Server; kurz warten und wiederholen |

War die Verbindung während des Buchens unterbrochen, prüfen Sie vor einem zweiten Versuch in der Liste „Gebucht“, ob der Beleg
schon vorhanden ist.

## 6. Bildschirmsperre und Abmelden

Die automatische Sperre ist anfangs aus. „System → Auto-Lock“ schaltet bei jedem Klick weiter: aus, 1, 5 und 15 Minuten ohne
Eingabe. Danach erscheint „Sitzung gesperrt“. Mit Ihrem Passwort und „Entsperren“ arbeiten Sie an derselben Stelle weiter. Neu
laden hebt die Sperre nicht auf. Von Hand auslösen lässt sie sich nicht; sperren Sie beim Verlassen des Platzes Windows oder
melden Sie sich ab.

„Abmelden“ oben rechts beendet die Sitzung und schließt alle Tabs ohne Rückfrage.

## 7. Transaktionen

Für jede Transaktion brauchen Sie ein eigenes Recht. Alle Felder, Regeln und Meldungen stehen in den verlinkten Anleitungen.

### Material: `MM01`, `MM02`, `MM03`

**Zweck:** Artikel und Dienstleistungen anlegen, ändern und anzeigen. Details: [material.md](transactions/material.md).

- **Anlegen (`MM01`):** Bezeichnung, Materialart, Einheit und Preis eintragen, „Sichern“. Ohne Materialnummer vergibt das System eine.
- **Ändern (`MM02`):** Nummer eintragen und `Enter`, oder über „Suche“ und „Suchen“ finden. „Sperren“ und „Entsperren“ wirken sofort.
- **Anzeigen (`MM03`):** wie Ändern, aber schreibgeschützt.

| Wichtiges Feld | Hinweis |
|---|---|
| Materialart | „Dienstleistung“ hat keinen Bestand |
| Basismengeneinheit | nach der ersten Warenbewegung fest |
| Preis | Vorschlag für Bestellungen **und** Kundenaufträge; einen eigenen Verkaufspreis gibt es nicht |

| Meldung | Abhilfe |
|---|---|
| Material … ist bereits vorhanden | andere Nummer wählen |
| Material … ist nicht vorhanden | Nummer prüfen oder suchen |
| Material … hat Warenbewegungen: Basismengeneinheit … nicht mehr änderbar | neues Material anlegen |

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
| Preis | wird aus dem Material ergänzt, solange das Feld leer ist |
| Lieferdatum | leer bedeutet Belegdatum |

| Meldung | Abhilfe |
|---|---|
| Zeile …: Menge ist Pflicht | Menge eintragen |
| Menge darf nicht unter die gelieferte Menge … sinken | höhere Menge wählen |
| Bestellung … kann nicht storniert werden: … Warenbewegungen | zuerst Rechnung und Wareneingang stornieren |

### Kundenauftrag: `VA01`, `VA02`, `VA03`

**Zweck:** festhalten, was ein Kunde bestellt hat. Details: [kundenauftrag.md](transactions/kundenauftrag.md).

Bedienung, Felder und Meldungen entsprechen der Bestellung, mit Kunde statt Lieferant. Zusätzlich gibt es die Kundenreferenz.
Prüfen Sie den Preis: Vorgeschlagen wird der Preis aus dem Materialstamm.

### Wareneingang: `MIGO`

**Zweck:** gelieferte Ware zur Bestellung annehmen. Details: [logistik.md](transactions/logistik.md).

1. Bestellung unter „Offen“ doppelt anklicken oder die Nummer eintragen und `Enter`.
2. Menge prüfen. Teilmengen sind erlaubt; leer oder 0 lässt die Position aus.
3. „Buchen“. Der Beleg nennt auch den Buchungsbeleg.

| Meldung | Abhilfe |
|---|---|
| Überlieferung ist nicht erlaubt, offen sind … | Menge senken oder zuerst die Bestellmenge in `ME22N` erhöhen |
| Bestellung … ist vollständig geliefert | nichts zu tun |
| Konto … fehlt | in `FB50` „Standardkonten ergänzen“ wählen |

### Eingangsrechnung: `MIRO`

**Zweck:** Rechnung des Lieferanten zur gelieferten Ware buchen. Details: [logistik.md](transactions/logistik.md).

1. Bestellung unter „Offen“ öffnen. Berechnen lässt sich nur, was geliefert ist.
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

Auftrag unter „Offen“ öffnen, Menge und Steuer prüfen, `Enter` rechnet, „Buchen“. Die Faktura ist eine Buchung; ein
Rechnungsformular für den Kunden erzeugt TALVIX nicht.

„Es gibt keine gelieferte Menge, die noch zu berechnen ist“ heißt: zuerst den Warenausgang buchen, oder alles ist schon berechnet.

### Stornieren von `MIGO`, `MIRO`, `VL01N` und `VF01`

Beleg über seine Nummer oder die Liste „Gebucht“ öffnen, „Stornieren“, Stornodatum prüfen, „Storno buchen“. Es entsteht ein
Gegenbeleg, das Original bleibt erhalten. Reihenfolge: erst die Rechnung, dann die Warenbewegung. Sonst erscheint „… kann nicht
storniert werden: Rechnung … ist nachgefolgt“.

### Belegfluss (`FLOW`)

**Zweck:** zusammengehörige Belege auf einen Blick. „Belegfluss“ gibt es in angezeigten Bestellungen und Aufträgen, in
gebuchten Belegen und in Buchungsbelegen aus `FBL3N`. `FLOW` im Befehlsfeld wirkt nur, wenn die Maske diesen Knopf hat.

![Belegfluss einer Faktura](images/belegfluss.png)

Doppelklick öffnet einen Beleg zum Lesen. Fehlen Ihnen Rechte, werden Belege ausgelassen und die Maske weist darauf hin. Der
Belegfluss zeigt vollständig gelieferte und berechnete Aufträge als „Abgeschlossen“; in der Bestellung selbst steht weiter „Offen“.

### Bestandsübersicht: `MMBE`

**Zweck:** Was ist da, was ist bestellt, was ist versprochen? Details: [logistik.md](transactions/logistik.md#bestand).

Ohne Eingabe erscheinen alle Materialien außer Dienstleistungen. Zum Eingrenzen Nummer oder Bezeichnung eintragen und „Ausführen“.

![Bestandsübersicht](images/bestandsuebersicht.png)

„Verfügbar“ ist „Frei“ minus „Reserviert“ und kann negativ sein. Reservierungen halten keine Ware zurück.

### Materialbewegungen: `MB51`

**Zweck:** alle Zu- und Abgänge nachvollziehen. Zeitraum und bei Bedarf Material eintragen, „Ausführen“. Abgänge sind negativ.
Doppelklick öffnet den Beleg zum Lesen. „Keine Bewegungen in dieser Auswahl“: Zeitraum oder Material ändern.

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

Das eigene Passwort können Sie derzeit nicht selbst ändern.

## 8. Verwaltung

„Verwaltung“ in der Symbolleiste öffnet die Bereiche für die Administration, ein weiterer Klick schließt sie. Ohne Recht bleibt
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

1. Unter „Neue Rolle“ einen Namen eintragen, „Rolle anlegen“.
2. Rolle wählen, Objekttyp `transaction`, Objektname zum Beispiel `MM03`, Aktivität `execute`, dann „Geben“. Je Transaktion einmal.
3. Rolle und Benutzername wählen, „Rolle zuweisen“.

Die Liste zeigt nur die Anzahl der Rechte, nicht welche. Ein Recht zurücknehmen oder eine Rolle löschen geht hier nicht; die
Zuordnung zu einem Benutzer nehmen Sie in `SU01` zurück. Vergeben Sie `*`, Rechte auf `role` und die Rolle `FULL_ACCESS` nur an
die Administration: Sie erlauben praktisch alles.

### API-Keys

Name, Scopes und Gültigkeit in Tagen eintragen (0 = unbegrenzt), „Erstellen“. Der Schlüssel wird nur einmal angezeigt: sofort
kopieren und sicher ablegen. `admin` öffnet die Verwaltungs-Schnittstelle, `scim` die Benutzersynchronisation. Ein Schlüssel handelt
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

Die Ansicht zeigt die neuesten 100 Einträge zur Auswahl. Filter müssen genau passen; „Akteur“ erwartet die interne Kennung, die
in der Spalte steht, nicht den Benutzernamen. „Export JSON“ und „Export CSV“ liefern höchstens 1000 Einträge ohne Hinweis auf eine Kürzung.
Anmeldungen, Fehlversuche und das Starten von Transaktionen werden nicht aufgezeichnet.

## 9. Einstellungen

Alle Einstellungen stehen im Menü „System“ und gelten für diesen Browser oder diese App. Jeder Klick schaltet einen Wert weiter.

| Einstellung | Werte |
|---|---|
| Design | System, Hell, Dunkel |
| Akzent | Teal, Blau, Orange, Graphit |
| Sprache | Deutsch, English. Übersetzt sind Anmeldung, Menüs und Symbolleiste; Baum, Masken und Meldungen bleiben deutsch |
| Auto-Lock | aus, 1, 5, 15 Minuten |

„Benutzerinformationen“ zeigt Benutzer, Mandant und System.

## 10. Grenzen

TALVIX bildet die Kette vom Auftrag bis zur gebuchten Rechnung ab und ersetzt **keine geprüfte Buchhaltung**. Eine Aussage zur
GoBD-Konformität gibt es nicht. Klären Sie den Einsatz mit Ihrer Steuerberatung. Es fehlen:

- Zahlungen, Ausgleich offener Posten und Mahnungen
- Periodensperre und Jahresabschluss; jedes Buchungsdatum ist möglich
- Freigaben, Inventur, Lagerorte und Chargen
- Umrechnung von Einheiten und Währungen
- Rechnungsformular und Versand von Belegen
- Ändern oder Sperren von Konten, Lieferanten und Kunden nach dem Anlegen
- Pflege von Steuerkennzeichen und Kontenfindung in der Oberfläche

Die vollständige Liste steht in [GAPS.md](GAPS.md), der fachliche Umfang unter G-20.

## 11. Glossar

| Begriff | Bedeutung |
|---|---|
| Audit-Log | Protokoll, wer was geändert hat |
| Beleg | gespeicherter Vorgang mit Nummer |
| Belegfluss | Kette zusammengehöriger Belege |
| Buchungsbeleg | Eintrag in der Buchhaltung, Nummer mit Jahr, etwa 14/2026 |
| Connector | Verbindung zum Einlesen fremder Daten |
| Faktura | Rechnung an den Kunden |
| Gleitender Durchschnitt | Bestandswert geteilt durch Menge; damit werden Abgänge bewertet |
| Kontenfindung | Zuordnung, welcher Vorgang auf welches Konto bucht |
| Mandant | abgeschlossener Datenbereich, meist ein Unternehmen |
| Maske | Bildschirmseite einer Transaktion |
| Rolle | Bündel von Rechten, das Benutzern zugeordnet wird |
| Soll und Haben | die zwei Seiten einer Buchung; ihre Summen müssen gleich sein |
| Storno | Gegenbeleg, der eine Buchung aufhebt |
| Transaktion | Arbeitsschritt mit eigenem Code |
| Vorsteuer, Umsatzsteuer | Steuer auf Einkäufe, Steuer auf Verkäufe |
| WE/RE-Verrechnung | Zwischenkonto zwischen Wareneingang und Rechnung; ausgeglichen, wenn beide gebucht sind |
| Webhook | automatische Nachricht an ein anderes System |
| Wertehilfe | Suche nach gültigen Werten mit `F4` |
