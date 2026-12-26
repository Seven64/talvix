# Kassensystem anbinden

**Deutsch** · [English](en/POS.md)

TALVIX übernimmt die Umsätze eines vorhandenen Kassensystems, bucht sie und führt den Bestand nach. Dafür gibt es zwei Wege: eine
Schnittstelle, die das Kassensystem selbst aufruft, und eine Datei zum Einlesen in `ZKASSE`.

> **TALVIX ist keine Kasse.** Bon, Einzelaufzeichnung, Kassenbuch und die technische Sicherheitseinrichtung (TSE) bleiben beim
> Kassensystem, ebenso dessen Aufbewahrung. Der Ablauf ist nicht steuerlich geprüft: vor dem Einsatz mit der Steuerberatung abstimmen.

Ein fertiges Zusatzprogramm für bestimmte Kassen gibt es nicht. Wer ein Kassensystem mit Schnittstelle oder CSV-Export hat, kann es anbinden.

## Was TALVIX daraus bucht

Jeder Bon wird ganz gebucht oder gar nicht.

| Teil des Bons | Buchung |
|---|---|
| Barzahlung | an Konto 1010 „Kasse“ (Zweck `POS_CASH`) |
| Kartenzahlung | an Konto 1030 „Kartenzahlungen unterwegs“ (Zweck `POS_CARD`), bis das Geld auf der Bank ist |
| Erlös und Umsatzsteuer | je Steuersatz aus dem Bruttobetrag herausgerechnet, mit den Kennzeichen `A19`, `A07` und `A00` |
| Verkaufte Ware | Warenausgang zum gleitenden Durchschnitt |
| Zurückgegebene Ware (Menge negativ) | Wareneingang zum gleitenden Durchschnitt |

Zeilen ohne Code sind Umsatz ohne Ware, etwa Tragetaschen, Pfand oder ein Rabatt. Ein ganzer Tagesabschluss geht so als ein „Bon“ mit einer
Zeile je Steuersatz; der Bestand ändert sich dann nicht. Währung ist immer EUR.

## Einrichten

1. **Rechte:** Die Rollen `ACCOUNTING` und `ACCOUNTING_LEAD` neuer Mandanten haben `ZKASSE`. In bestehenden Mandanten nach dem Update von Hand
   geben: [Rechte nach dem Update](INSTALLATION.md#rechte-nach-dem-update).
2. **Konten:** Fehlt Konto 1030, in `FB50` „Standardkonten ergänzen“.
3. **Material:** Der Code vom Bon muss als Barcode oder Materialnummer in TALVIX stehen.
4. Für die Schnittstelle einen Schlüssel anlegen:
   1. Unter „Verwaltung → Rollen“ zwei Rollen anlegen: `KASSE` mit `transaction` / `ZKASSE` / `execute` und `API_KEY` mit
      `apikey` / `*` / `create`.
   2. In `SU01` einen eigenen Benutzer je Kasse anlegen und ihm beide Rollen geben.
   3. Als dieser Benutzer anmelden, unter „Verwaltung → API-Keys“ einen Schlüssel mit dem Scope `pos` erstellen und im Kassensystem eintragen.
      Er wird nur einmal angezeigt.
   4. Dem Benutzer in `SU01` die Rolle `API_KEY` wieder nehmen. Der Schlüssel gilt weiter.

Der Schlüssel handelt im Namen dieses Benutzers, so steht es auch im Audit-Log. Mit dem Scope `pos` allein erreicht er nur die drei Aufrufe unten.
Geht er verloren: „Widerrufen“. Wird der Benutzer gesperrt, gilt auch sein Schlüssel nicht mehr. Zum Server nur über HTTPS verbinden.

## Schnittstelle

Alle Aufrufe mit `Authorization: Bearer <Schlüssel>`. Beträge und Mengen haben einen Punkt als Dezimalzeichen, als Zahl oder als Text.

### Umsatz senden

`POST /api/v1/pos/sales`

```json
{
  "register": "KASSE1",
  "receipt": "4711",
  "date": "2026-12-24",
  "lines": [
    { "code": "4006381333931", "description": "Textmarker", "quantity": 2, "gross": 5.00, "tax_rate": 19 },
    { "code": "", "description": "Tragetasche", "quantity": 1, "gross": 0.50, "tax_rate": 19 }
  ],
  "payments": [{ "method": "cash", "amount": 5.50 }]
}
```

| Feld | Regel |
|---|---|
| `register`, `receipt` | Pflicht, höchstens 20 und 40 Zeichen. Zusammen eindeutig: Beginnt die Kasse wieder bei 1, das Jahr in die Nummer nehmen |
| `date` | Verkaufstag, nicht in der Zukunft; er ist auch das Buchungsdatum |
| `currency` | darf fehlen, sonst `EUR` |
| `lines` | 1 bis 500. `code` und `description` dürfen fehlen |
| `quantity` | in der Basismengeneinheit, höchstens 3 Nachkommastellen, nicht 0; Rückgabe negativ |
| `gross` | Betrag der ganzen Zeile mit Steuer, nach Rabatt; Rückgabe negativ |
| `tax_rate` | Prozent; dazu muss es ein Umsatzsteuerkennzeichen geben |
| `payments` | `cash` oder `card`. Die Summe muss der Summe der Zeilen entsprechen: gezahlter Betrag ohne Rückgeld |

Antwort:

```json
{ "register": "KASSE1", "receipt": "4711", "status": "POSTED", "message": "", "gl_document": "6/2026" }
```

| HTTP | Bedeutung | Was das Kassensystem tun soll |
|---|---|---|
| 201 | neu gespeichert | fertig |
| 200 | war schon da; ein offener Umsatz wurde noch einmal versucht | fertig |
| 400 | kein gültiges JSON oder ein unbekanntes Feld | Programm berichtigen |
| 401, 403 | Schlüssel ungültig, Scope `pos` oder Recht auf `ZKASSE` fehlt | Schlüssel und Rolle prüfen |
| 409 | unter dieser Nummer liegt ein anderer Umsatz | Nummernkreis prüfen, nicht wiederholen |
| 422 | Umsatz ist in sich falsch, `message` nennt den Grund; nichts gespeichert | Umsatz berichtigen |
| 5xx, keine Antwort | unklar | denselben Umsatz unverändert noch einmal senden |

**Wiederholen ist immer sicher.** Derselbe Umsatz wird nur einmal gebucht. `status` ist `POSTED` (gebucht), `OPEN` (gespeichert, wartet auf
Klärung), `REVERSED` oder `DISCARDED`. Auch bei `OPEN` hat TALVIX den Umsatz sicher; um den Rest kümmert sich die Buchhaltung. Der Grund in
`message` ist dann immer auf Deutsch.

Ausprobieren in PowerShell:

```powershell
$umsatz = '{"register":"TEST","receipt":"1","date":"2026-12-24","lines":[{"description":"Probe","quantity":1,"gross":1.19,"tax_rate":19}],"payments":[{"method":"cash","amount":1.19}]}'
Invoke-RestMethod https://erp.example.com/api/v1/pos/sales -Method Post -ContentType application/json -Headers @{ Authorization = "Bearer $env:TALVIX_KEY" } -Body $umsatz
```

Das bucht wirklich. Danach in `ZKASSE` stornieren oder einen Testmandanten nehmen.

### Umsatz abfragen

`GET /api/v1/pos/sales?register=KASSE1&receipt=4711` liefert dieselbe Antwort, 404 heißt: nicht bekannt.

### Artikel holen

`GET /api/v1/pos/products?limit=500` liefert die nicht gesperrten Materialien für den Artikelstamm der Kasse:

```json
{ "products": [{ "number": "1000001", "barcode": "4006381333931", "description": "Textmarker", "unit": "ST", "net_price": "2.10", "stock": "48.000" }], "next": "1000001" }
```

Ist `next` nicht leer, mit `&after=<next>` weiterlesen. `net_price` ist der allgemeine Verkaufspreis **ohne Steuer** aus `VK11`, sonst der Preis aus
dem Materialstamm, und `null` ohne Preis in EUR. Den Ladenpreis mit Steuer legt die Kasse fest. `stock` ist bei Dienstleistungen `null`.

## Datei einlesen

Ohne Schnittstelle: Umsätze aus der Kasse exportieren und in `ZKASSE` über „Datei einlesen“ hochladen (CSV oder XLSX). „Vorlage“ erzeugt ein Muster.

```text
Kasse;Bon;Datum;Code;Bezeichnung;Menge;Brutto;Steuersatz;Zahlart
KASSE1;4711;24.12.2026;4006381333931;Textmarker;2;5,00;19;BAR
KASSE1;4711;24.12.2026;;Tragetasche;1;0,50;19;BAR
KASSE1;4712;24.12.2026;1000001;Rückgabe;-1;-9,98;19;KARTE
```

- Eine Zeile je Position. Gleiche Kasse und gleicher Bon gehören zusammen, auch wenn ein Teil bar und ein Teil mit Karte bezahlt ist.
- Höchstens 500 Bons je Datei. Steht in einer Zeile ein Fehler, wird **nichts** übernommen; die Meldung nennt die Zeile.
- Schon bekannte Bons werden übersprungen. Dieselbe Datei zweimal einzulesen schadet also nicht.

## Offene Umsätze klären (`ZKASSE`)

`ZKASSE` zeigt beim Öffnen, was noch nicht gebucht ist, mit dem Grund in „Hinweis“.

| Hinweis | Abhilfe |
|---|---|
| Material fehlt oder ist unbekannt | Barcode in `MM02` eintragen oder das Material anlegen |
| Bestand reicht nicht | Wareneingang buchen |
| Für … % gibt es kein Umsatzsteuerkennzeichen | Steuersatz im Kassensystem prüfen |
| Buchungsperiode ist gesperrt | in `OB52` öffnen |
| Konto … fehlt | in `FB50` „Standardkonten ergänzen“ |

Danach den Bon öffnen und „Buchen“, oder „Alle offenen buchen“.

- **Verwerfen** legt einen offenen Umsatz ab, der nicht gebucht werden soll. Der Grund ist Pflicht, zurücknehmen lässt es sich nicht.
- **Stornieren** erzeugt Gegenbelege zu Buchung und Warenbewegungen. Der Bon bleibt gespeichert und wird unter derselben Nummer nicht noch
  einmal gebucht.

Regelmäßig prüfen: Die Liste „Offen“ soll leer sein, und die Tagessumme muss zum Abschluss der Kasse passen.

## Geld von der Karte auf die Bank

Kommt die Auszahlung des Kartenanbieters, in `FB50` buchen: Bank im Soll, Konto 1030 im Haben, Gebühren auf ein Aufwandskonto im Soll. Auch
Einzahlungen aus der Kasse auf die Bank bucht `FB50`.

`ZDATEV` und `ZGOBD` enthalten die Kassenumsätze. Im Prüferexport stehen sie in `kassenumsaetze.csv`, `kassenpositionen.csv`,
`kassenzahlungen.csv` und `kassensteuern.csv`. Das ersetzt nicht den Export der Kasse selbst.

## Grenzen

- Nur EUR, nur bar und Karte. Gutscheine, Trinkgeld und Anzahlungen nicht über die Schnittstelle buchen, sondern mit der Steuerberatung klären.
- Bons ohne Kundenbezug: keine Rechnung, keine offenen Posten.
- Die Kasse ruft TALVIX auf, nicht umgekehrt. Preise und Artikel schickt TALVIX nicht von sich aus.
- Mit keinem echten Kassensystem erprobt, nur mit nachgestellten Aufrufen.
