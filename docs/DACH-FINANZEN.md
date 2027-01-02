# Finanzfunktionen für Deutschland

E-Rechnung, Belegablage, DATEV-Export, Prüferexport und Umsatzsteuer-Voranmeldung. Österreich und die Schweiz haben eigene
Vorschriften und Formate. Dafür gibt es hier nichts Eigenes.

**Keine dieser Funktionen ist zertifiziert oder von DATEV, der Finanzverwaltung oder einem Prüfer abgenommen.** Zuordnungen und
Ergebnisse vor dem ersten Einsatz mit dem Steuerberater abstimmen.

## Läuft nativ, braucht Externes

| Funktion | Läuft nativ | Braucht Externes | Prüfstand |
|---|---|---|---|
| Rechnung als PDF/A-3 | ja | – | eigene Tests; veraPDF prüft die CI |
| XRechnung (UBL, CII), ZUGFeRD | erzeugen, lesen, Kernregeln prüfen | Versandweg (E-Mail, Portal, Peppol) | eigene Tests; den KoSIT-Validator startet die CI |
| Belegablage | ja | Backup | eigene Tests, `audit-verify` |
| DATEV-Export | Dateien erzeugen | Berater- und Mandantennummer, Import beim Steuerberater | Summenprobe gegen das Hauptbuch; **kein** Import in DATEV geprüft |
| Prüferexport Z3 | ZIP mit CSV und `index.xml` | bei Bedarf die DTD der Finanzverwaltung | `index.xml` gegen CSV; **nicht** mit Prüfsoftware eingelesen |
| Voranmeldung: Werte | ja, Vordrucke 2026 und 2027 | – | eigene Tests |
| Voranmeldung: Übermittlung | nur Testbetrieb | ERiC, Hilfsprogramm, Zertifikat, Hersteller-ID | Vertragstest mit Ersatzprogramm; **nie** mit ERiC geprüft |

## Einrichten

1. **`OBY6` Firmenprofil:** Firma, Anschrift, USt-IdNr., Steuernummer, Bankverbindung, Ansprechpartner. Für die Voranmeldung zusätzlich
   die 13-stellige Steuernummer.
2. **`BP` Partner:** Anschrift, USt-IdNr., Leitweg-ID oder Käuferreferenz, elektronische Adresse (sonst gilt die E-Mail) und
   Personenkonto. Leer gelassen kommt es aus dem Nummernkreis: Kunden 10000–69999, Lieferanten 70000–99999.
3. **`FTXP` Steuerkennzeichen:** je Kennzeichen BU-Schlüssel, Kennzahl der Voranmeldung, Kategorie der E-Rechnung und Befreiungsgrund.
   `A19`, `A07`, `V19`, `V07` und `V00` sind vorbelegt. **`A00` „Ohne Umsatzsteuer“ ist es bewusst nicht**, weil steuerfrei, nicht steuerbar
   und Steuerschuld des Empfängers in verschiedene Kennzahlen gehören.
4. **`ZDATEV`:** Einstellungen, Konten zuordnen, Personenkonten vergeben.

Alle Transaktionen gehören zur Rolle `ACCOUNTING_LEAD`.

## Ausgangsrechnung (`VF01`)

Beim Buchen entsteht ein PDF/A-3 und kommt in die Belegablage. Das Feld **Rechnungsformat** ergänzt eine XRechnung (XML neben dem PDF)
oder macht das PDF zu ZUGFeRD (Profil EN 16931, XML im PDF).

- Fehlen Angaben, wird trotzdem gebucht. Die Meldung nennt, was fehlt. Nach der Pflege im Beleg **Rechnung erstellen** wählen.
- Je Rechnung gibt es jedes Format einmal. Abgelegte Dateien lassen sich nicht ersetzen.
- Storno und Rechnungskorrektur haben die Art 381 mit positiven Beträgen. Eine Stornorechnung folgt dem Format des Originals.
- Geprüft werden Pflichtfelder und Rechenregeln, nicht alle Codelisten. TALVIX verschickt die Dateien nicht.
- Fremdwährung: Der in Deutschland nötige Steuerbetrag in Euro fehlt auf der Rechnung, weil TALVIX keine Kurse führt.

## Eingangsrechnung (`MIRO`)

**E-Rechnung einlesen** nimmt XRechnung (UBL, CII) und ZUGFeRD-PDF. Danach:

1. Prüfergebnis, Beträge und Positionen ansehen, Bestellnummer bestätigen.
2. **Mit Bestellung abgleichen** füllt die Buchungsmaske und nennt Abweichungen bei Aussteller, Menge, Einheit, Preis, Steuer und Summe.
3. Prüfen und buchen. Von selbst wird nichts gebucht. Das Original kommt unverändert in die Belegablage.

Zugeordnet wird nach Bestellposition, eigener Artikelnummer, dann gleicher Bezeichnung. Gutschriften (381) nimmt `MIRO` nicht an.
Rechnet der Lieferant die Steuer je Position statt auf die Summe, kann der Betrag um Cent abweichen. Dann schlägt die Kontrollsumme an.
Grenzen: 20 MB je Datei, 10 MB XML, 2000 Positionen, keine Dokumenttypen (DOCTYPE).

## Belegablage

Anlagen hängen an Rechnung und Buchungsbeleg (`VF01`, `MIRO`, `FBL3N`). **Anlage hinzufügen** geht auch bei gebuchten Belegen, in `FBL3N`
nur mit dem Recht für `FB50`. Fremde Dateien bleiben unverändert und werden nicht als PDF/A bezeichnet.

Die Datenbank weist Ändern und Löschen ab. Der SHA-256 jeder Datei steht im Audit-Log. `server audit-verify` rechnet die Audit-Kette nach,
vergleicht jede Datei mit ihrem protokollierten Hash und endet bei einer Abweichung mit Exit-Code 1.

## DATEV-Export (`ZDATEV`)

Erzeugt Buchungsstapel (Kategorie 21), Debitoren/Kreditoren (16) und Kontenbeschriftungen (20) im Format EXTF 700.

- **Fehlt eine Zuordnung, gibt es keine Datei**, sondern eine Liste.
- Die Vorschläge für SKR03 und SKR04 meiden Automatikkonten. Bekannte Automatikkonten lehnt die Zuordnung ab, die Liste ist nicht vollständig.
- Steuer steht als Bruttobuchung mit BU-Schlüssel, wenn DATEV sie daraus centgenau errechnet. Sonst bucht der Export direkt auf das
  Steuerkonto und meldet die Anzahl.
- Belegdatum ist das Buchungsdatum. Ein abweichendes Belegdatum und die TALVIX-Nummer stehen in den Beleginfos.
- Belegfeld 1 ist die eigene Rechnungsnummer oder die des Lieferanten, unerlaubte Zeichen werden zu „-“.
- Abschlussbuchungen fehlen, außer sie werden gewählt. Fremdwährungsbelege fehlen immer, beides wird gemeldet.
- Verrechnet F-28 eine Rechnung mit einer Rechnungskorrektur, liegt beides auf demselben Personenkonto. Die Salden stimmen, aber die
  Verrechnung selbst fehlt im Stapel und wird gemeldet; die offenen Posten sind in DATEV von Hand auszugleichen.
- Ein Stapel liegt in einem Wirtschaftsjahr und hat höchstens 99.999 Zeilen.
- Die vierte Spalte der Kontenbeschriftungen („lang“) ist nicht an einer amtlichen Quelle geprüft.

Eine mehrfache Ausgabe verhindert TALVIX nicht. Jeder Export steht mit Zeitraum und Prüfsummen im Audit-Log.

## Prüferexport (`ZGOBD`)

Ein ZIP mit 18 CSV-Dateien, `index.xml`, `LIESMICH.txt` und `SHA256SUMS.txt`. Bewegungen folgen dem Buchungsdatum, Stammdaten sind der heutige
Stand, das Audit-Log reicht vom Beginn des Zeitraums bis jetzt. Grenze: 200 MB.

- `gdpdu-01-09-2004.dtd` liegt nicht bei, weil ihre Weitergabe nicht geklärt ist. Wer sie hat, trägt den Pfad in `TALVIX_GDPDU_DTD` ein.
- Texte mit `=`, `+`, `-` oder `@` am Anfang bekommen ein Hochkomma, sonst führt sie ein Tabellenprogramm als Formel aus. Die Anzahl steht in
  `LIESMICH.txt`.
- Die archivierten Dateien selbst sind nicht enthalten, nur ihre Liste mit Prüfsummen.

## Umsatzsteuer-Voranmeldung (`FOTV`)

Ermittelt die Kennzahlen je Monat oder Quartal aus gebuchten Rechnungen, nach Buchungsdatum (vereinbarte Entgelte). Storno,
Rechnungskorrektur und Skonto mindern die Entgelte. Entgelte werden auf volle Euro gekürzt.

**Nicht enthalten**, bei Bedarf im ELSTER-Portal ergänzen:

- Istversteuerung, Umsatzsteuer auf Anzahlungen, Dauerfristverlängerung (Kz 39)
- innergemeinschaftlicher Erwerb und Leistungen nach § 13b als Empfänger (Kz 89, 46, 47, 61, 67, 84, 85)
- Belege in Fremdwährung und Handbuchungen auf Steuerkonten; `FOTV` warnt davor
- andere Jahre als 2026 und 2027: Werte ja, XML und Übermittlung nein

### Testbetrieb

Ohne Einrichtung ist der Übermittler `MOCK`: Er prüft den Aufbau und sendet nichts. Einträge heißen „TEST, nicht abgegeben“ in Liste, Datenbank
und Audit-Log und zählen nie als Abgabe. **XML erzeugen** liefert die Datei. Ihr Aufbau ist
an Beispielen mit den amtlichen Schemas 2026 und 2027 geprüft (ERiC-Dokumentation 45.2.6.0), aber nicht mit ERiC selbst. Firma, Straße und Ort
werden auf die Länge des Schemas gekürzt (45, 30 und 30 Zeichen), eine zu lange Telefonnummer oder E-Mail-Adresse entfällt.

Der Vordruck 2027 hat dieselben Kennzahlen wie 2026
([BMF-Schreiben vom Dezember 2026](https://www.bundesfinanzministerium.de/Content/DE/Downloads/BMF_Schreiben/Steuerarten/Umsatzsteuer/2026-12-22-vordruckmuster-USt-voranmeldung-2027.html),
III C 3 - S 7344/00039/008/033). Die geänderte Ausfüllregel zu Kz 76/80 betrifft Land- und Forstwirte, TALVIX führt diese Kennzahlen nicht.

### ERiC

TALVIX liefert ERiC nicht mit. ERiC und eine Hersteller-ID gibt es nur nach Registrierung bei ELSTER.

| Variable | Bedeutung |
|---|---|
| `TALVIX_ELSTER_PROVIDER` | `mock` (Vorgabe) oder `eric` |
| `TALVIX_ERIC_BRIDGE` | eigenes Hilfsprogramm, das ERiC lädt |
| `TALVIX_ERIC_HOME` | Ordner von ERiC, zugleich Arbeitsverzeichnis des Hilfsprogramms |
| `TALVIX_ELSTER_CERT` | Zertifikatsdatei |
| `TALVIX_ELSTER_PIN` | PIN des Zertifikats |
| `TALVIX_ELSTER_HERSTELLER_ID` | fünf Ziffern |
| `TALVIX_ELSTER_TEST` | nur `false` gibt echt ab |

Fehlt etwas, verweigert `FOTV` die Übermittlung und nennt die Variablen. Zertifikat und PIN gelten für den ganzen Server, also für **alle**
Mandanten.

Für 2027 muss das eingesetzte ERiC die Datenart `UStVA_2027` kennen. Sie ist in der Dokumentation zu ERiC 45.2.6.0 enthalten.

Das Hilfsprogramm startet ohne Argumente und liest einen JSON-Auftrag von der Standardeingabe:

```json
{"action": "validate|submit", "data_type": "UStVA_2027", "test": true, "payload": "<base64>", "eric_home": "…",
 "certificate": "…", "pin": "…", "manufacturer_id": "12345"}
```

Es antwortet mit `{"ok": true, "ticket": "…", "message": "…"}`. `"rejected": true` heißt sicher nicht angenommen. Alles andere gilt als offener
Ausgang, ebenso Abbruch, 45 Sekunden Zeitüberschreitung oder ein fehlendes Transferticket. Die PIN steht nur in diesem Auftrag, nicht in
Argumenten, Umgebung, Datenbank oder Protokoll.

**Offener Ausgang:** TALVIX sendet dann nicht erneut. Im ELSTER-Portal nachsehen, den Eintrag in `FOTV` anklicken und das Ergebnis festhalten.
