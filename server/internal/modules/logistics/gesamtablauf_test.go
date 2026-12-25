package logistics_test

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"io"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/talvix/server/internal/config"
	"github.com/talvix/server/internal/einvoice"
	"github.com/talvix/server/internal/modules"
	"github.com/talvix/server/internal/txn/txntest"
)

// uebernehmen lädt eine Datei mit ZIMPORT: Probelauf, dann Übernahme.
func uebernehmen(e *txntest.Env, object, content string) {
	e.T.Helper()
	e.Start("ZIMPORT").Do("EXECUTE", fields{"object": object, "existing": "ERROR", "file": e.Upload("ZIMPORT", object+".csv", []byte(content))}, nil).
		WantOK("Probelauf "+object).Do("SAVE", nil, nil).WantOK("Übernahme " + object)
}

// exportiert liest eine Tabelle des Prüferexports als Zeilen Spalte → Wert.
func exportiert(e *txntest.Env, archive []byte, name string) (out []map[string]string) {
	e.T.Helper()
	z, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		e.T.Fatal(err)
	}
	f, err := z.Open(name)
	if err != nil {
		e.T.Fatal(err)
	}
	defer f.Close()
	content, err := io.ReadAll(f)
	if err != nil {
		e.T.Fatal(err)
	}
	r := csv.NewReader(bytes.NewReader(content))
	r.Comma = ';'
	rows, err := r.ReadAll()
	if err != nil {
		e.T.Fatal(err)
	}
	for _, row := range rows[1:] {
		m := map[string]string{}
		for i, h := range rows[0] {
			m[h] = row[i]
		}
		out = append(out, m)
	}
	return out
}

func cent(e *txntest.Env, s string) int64 {
	e.T.Helper()
	n, err := strconv.ParseInt(strings.NewReplacer(",", "", ".", "").Replace(s), 10, 64)
	if err != nil {
		e.T.Fatalf("Betrag %q", s)
	}
	return n
}

// Ein Mandant vom Import bis zur Übergabe an Steuerberater und Prüfer, ausschließlich über
// Transaktionen: Jeder Schritt arbeitet mit dem, was der vorige hinterlassen hat.
func TestGesamtablauf(t *testing.T) {
	e := txntest.New(t, modules.Registry(config.Config{}))
	e.Start("FB50").Do("ACCOUNTS_INIT", nil, nil).WantOK("Startkontenplan")
	company(e)

	// Stammdaten und Anfangsbestand: 10 ROH zu 2,00.
	uebernehmen(e, "MATERIAL", "number;description;type;base_unit;price\nROH;Rohling;RAW;ST;2,50\nTEIL;Schraube;RAW;ST;0,10\nFERTIG;Erzeugnis;FINISHED;ST;50\n")
	partner := "number;name;street;postal_code;city;email;buyer_reference;net_days;discount_days;discount_rate\n"
	uebernehmen(e, "CUSTOMER", partner+"K1;Kunde Eins;Weg 1;10115;Berlin;k1@example.com;04011000-12345-03;30;10;2\n")
	uebernehmen(e, "SUPPLIER", partner+"L1;Lieferant Eins;Weg 2;80331;München;l1@example.com;;14;7;3\n")
	uebernehmen(e, "STOCK", "material;quantity;value\nROH;10;20,00\n")

	// Einkauf zum Preis der Liste mit Kopfrabatt, zwei Lieferungen, zwei Rechnungen.
	staffeln(e, "ME11", "ROH", "L1", []string{"20200101", "", "", "2,40"}, []string{"20200101", "", "50", "2,20"}).WantOK("ME11")
	d := e.Start("ME21N").Do("SAVE", fields{"partner": "L1", "currency": "EUR", "discount_percent": "5"}, map[string][][]string{"items": {
		{"", "ROH", "", "60", "", "", "", ""}, {"", "TEIL", "", "100", "", "", "", ""}}}).WantOK("ME21N")
	purchase := strings.Fields(d.Msg("S"))[1]
	want(e, "Bestellwert", e.Scalar(`SELECT total FROM purchase_order`), "134.90") // 132 + 10 − 5 %
	book(e, "MIGO", purchase, nil, 0, "quantity", "25", 1, "quantity", "33")
	book(e, "MIRO", purchase, nil)
	book(e, "MIGO", purchase, nil)
	book(e, "MIRO", purchase, nil)
	accounts(e, map[string]string{"2110": "0.00", "5020": "0.00", "1310": "154.90"})

	// Fertigung in zwei Rückmeldungen; eine davon wird storniert und neu gebucht.
	e.Start("CS01").Do("ENTER", fields{"material": "FERTIG"}, nil).WantOK("CS01").
		Do("SAVE", fields{"base_quantity": "1"}, map[string][][]string{"items": {{"ROH", "", "2", "", "5", "", ""}, {"TEIL", "", "4", "", "", "", ""}}}).WantOK("Stückliste")
	order := strings.Fields(e.Start("CO01").Do("SAVE", fields{"material": "FERTIG", "quantity": "20"}, nil).WantOK("CO01").Msg("S"))[1]
	c := e.Start("CO11N").Do("ENTER", fields{"order_number": order}, nil).WantOK("CO11N")
	c.Do("SAVE", fields{"yield": "8"}, nil).WantOK("erste Rückmeldung")
	c.Do("SAVE", nil, nil).WantOK("zweite Rückmeldung")
	c.Pick("confirmations", 1).Do("SAVE", nil, nil).WantOK("Storno der Rückmeldung")
	c.Do("SAVE", fields{"final": "J"}, nil).WantOK("erneut rückmelden")
	want(e, "Entnommen", e.Scalar(`SELECT string_agg(sum::text, ' ') FROM (SELECT -sum(i.stock_quantity) AS sum FROM goods_movement_item i JOIN goods_movement m ON m.id = i.movement_id
		JOIN material a ON a.id = i.material_id WHERE m.kind = 'CONSUME' GROUP BY a.number ORDER BY a.number) x`), "42.000 80.000")
	accounts(e, map[string]string{"1320": "0.00", "1310": "154.90"}) // die Fertigung schichtet nur um
	balanced(e)

	// Verkauf mit Positions- und Kopfrabatt, drei Teillieferungen, je eine Faktura.
	staffeln(e, "VK11", "FERTIG", "", []string{"20200101", "", "", "49,99"}).WantOK("VK11")
	d = e.Start("VA01").Do("SAVE", fields{"partner": "K1", "currency": "EUR", "discount_percent": "3", "discount_amount": "1"}, map[string][][]string{"items": {
		{"", "FERTIG", "", "15", "", "", "", "", "10", ""}}}).WantOK("VA01")
	sale := strings.Fields(d.Msg("S"))[1]
	total := e.Scalar(`SELECT total FROM sales_order WHERE number = $1`, sale)
	want(e, "Auftragswert", total, "653.61") // 749,85 − 74,99 = 674,86; − 20,25 − 1,00
	var invoices []string
	for _, q := range []string{"4", "7", ""} {
		cells := []any{}
		if q != "" {
			cells = []any{0, "quantity", q}
		}
		book(e, "VL01N", sale, nil, cells...)
		d = open(e, "VF01", sale).Do("SAVE", fields{"invoice_format": "ZUGFERD"}, nil).WantOK("VF01")
		if w := d.Msg("W"); w != "" || names(d) != "ZUGFeRD_" {
			t.Fatalf("Faktura: %s, Warnung %q", names(d), w)
		}
		invoices = append(invoices, d.Field("document_number"))
	}
	want(e, "Fakturen ergeben den Auftrag", e.Scalar(`SELECT sum(net) FROM invoice WHERE kind = 'CUSTOMER'`), total)

	// Die letzte Faktura war falsch: Storno und neue Faktura.
	cancel(e, "VF01", invoices[2]).WantOK("Storno")
	invoices[2] = book(e, "VF01", sale, nil)
	want(e, "nach Storno und Neubuchung", e.Scalar(`SELECT sum(net) FROM invoice WHERE kind = 'CUSTOMER'`), total)

	// Retoure aus der zweiten Faktura, Preisnachlass auf die erste.
	before := e.Scalar(`SELECT quantity FROM stock s JOIN material m ON m.id = s.material_id WHERE m.number = 'FERTIG'`)
	want(e, "Bestand vor Retoure", before, "5.000")
	ret := anlegen(ruecklauf(e, "RETURN", invoices[1]), 0, "quantity", "2")
	book(e, "ZRET", ret, nil)
	r := open(e, "VF01", ret).Do("SAVE", fields{"invoice_format": "XRECHNUNG_CII"}, nil).WantOK("Rechnungskorrektur")
	v, _, err := einvoice.Parse(r.File(1).Content)
	if err != nil || v.Preceding != invoices[1] || len(einvoice.Validate(v)) != 0 || r.Msg("W") != "" {
		t.Fatalf("E-Rechnung der Korrektur: %v %+v %q", err, v, r.Msg("W"))
	}
	book(e, "VF01", anlegen(ruecklauf(e, "CREDIT", invoices[0]), 0, "amount", "10"), nil)
	want(e, "Bestand nach Retoure", e.Scalar(`SELECT quantity FROM stock s JOIN material m ON m.id = s.material_id WHERE m.number = 'FERTIG'`), "7.000")
	balanced(e)
	reconcile(e, "FBL5N", day(0), "1110")

	// Zahlung: Alles mit Skonto, die Korrekturen werden verrechnet.
	p := pay(e, "F-28", "K1").Do("ALL", nil, nil).WantOK("alle Rechnungen")
	cells := setIn(p, "items")
	for i, row := range p.Table("credits").Rows {
		row = slices.Clone(row)
		cells["credits"] = append(cells["credits"], row)
		cells["credits"][i][6] = row[5] // Verrechnung = offener Betrag
	}
	p.Do("SAVE", nil, cells).WantOK("Zahlungseingang")
	pay(e, "F-53", "L1").Do("ALL", nil, nil).Do("SAVE", nil, nil).WantOK("Zahlungsausgang")
	accounts(e, map[string]string{"1110": "0.00", "2010": "0.00", "2110": "0.00", "1320": "0.00"})
	reconcile(e, "FBL5N", day(0), "1110")
	reconcile(e, "FBL1N", day(0), "2010")
	balanced(e)

	// Steuerberater: Der Stapel ergibt dieselben Salden wie das Hauptbuch.
	x := e.Start("ZDATEV").Do("CONFIG", nil, nil).Do("SAVE", fields{"consultant": "1001", "client": "77", "chart": "SKR03", "year_month": "1", "account_length": "4"}, nil).WantOK("Einstellungen")
	a := e.Start("ZDATEV").Do("ACCOUNTS", nil, nil).WantOK("Konten")
	a.Do("SUGGEST", nil, nil).WantOK("Vorschläge").Do("SAVE", nil, nil).WantOK("sichern")
	x.Do("EXECUTE", month(), nil).WantOK("DATEV-Export") // Personenkonten kamen mit dem Import
	datevProbe(e, x.File(0).Content, 6)

	// Prüfer: Belege und Rechnungen des Exports ergeben dieselben Summen wie die Datenbank.
	g := e.Start("ZGOBD").Do("EXECUTE", month(), nil).WantOK("Prüferexport").File(0).Content
	balances, invoiced := map[string]int64{}, int64(0)
	for _, row := range exportiert(e, g, "positionen.csv") {
		n := cent(e, row["Betrag"])
		if row["Soll_Haben"] == "H" {
			n = -n
		}
		balances[row["Konto"]] += n
	}
	for account, n := range balances {
		if have := cent(e, saldo(e, account)); have != n {
			t.Errorf("Prüferexport Konto %s: %d, Hauptbuch %d", account, n, have)
		}
	}
	for _, row := range exportiert(e, g, "rechnungen.csv") {
		if row["Art"] == "CUSTOMER" {
			invoiced += cent(e, row["Netto"])
		}
	}
	if invoiced != -balances["4010"] {
		t.Errorf("Rechnungen netto %d, Erlöse %d", invoiced, -balances["4010"])
	}
	if n := len(exportiert(e, g, "anlagen.csv")); strconv.Itoa(n) != e.Scalar(`SELECT count(*) FROM document_attachment`) || n < 6 {
		t.Errorf("%d Anlagen im Export", n)
	}

	// Voranmeldung: Entgelt nach Korrektur und Skonto, Vorsteuer nach Skonto.
	if now := time.Now(); now.Year() == 2026 {
		f := e.Start("FOTV").Do("EXECUTE", fields{"year": "2026", "period": now.Format("01")}, nil).WantOK("Voranmeldung")
		want(e, "Kz 81", box(f, "81"), strconv.FormatInt((-balances["4010"]-balances["4020"])/100, 10))
		want(e, "Kz 66", box(f, "66"), strings.Replace(saldo(e, "1150"), ".", ",", 1))
		if w := f.Msg("W"); strings.Contains(w, "ohne Rechnung oder Skonto") || strings.Contains(w, "weicht um") {
			t.Errorf("Warnungen: %q", w)
		}
	}

	if res := verify(e); res.Checked < 6 || len(res.Problems) != 0 {
		t.Errorf("Belegablage: %+v", res)
	}
}

// Der Abgleich einer E-Rechnung rechnet mit dem Wert der Bestellung nach Rabatt.
func TestERechnungZurBestellungMitRabatt(t *testing.T) {
	e := newEnv(t)
	profile(e)
	d := e.Start("ME21N").Do("SAVE", fields{"partner": "L1", "currency": "EUR", "discount_percent": "10"}, map[string][][]string{"items": {
		{"", "M1", "", "10", "", "2,50", "", ""}, {"", "SVC", "", "2", "", "80", "", ""}}}).WantOK("ME21N")
	order := strings.Fields(d.Msg("S"))[1]
	book(e, "MIGO", order, nil)
	match := func(first, second int64) string {
		v := incomingInvoice(order)
		v.Lines[0].Net, v.Lines[1].Net = first, second
		v.Taxes[0].Base, v.Taxes[0].Tax, v.Taxes[1].Base, v.Taxes[1].Tax = first, (first*19+50)/100, second, (second*7+50)/100
		v.Total()
		return e.Start("MIRO").Do("EINVOICE_READ", nil, nil).Do("SAVE", fields{"einvoice": e.Upload("MIRO", "r.xml", einvoice.UBL(v))}, nil).WantOK("lesen").
			Do("SAVE", nil, nil).WantOK("abgleichen").Msg("W")
	}
	want(e, "Rabatt berücksichtigt", match(2250, 14400), "")
	if w := match(2500, 16000); !strings.Contains(w, "25,00 statt 22,50") || !strings.Contains(w, "160,00 statt 144,00") {
		t.Errorf("fehlender Rabatt nicht gemeldet: %q", w)
	}
}
