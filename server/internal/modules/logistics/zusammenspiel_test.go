package logistics_test

import (
	"strings"
	"testing"
	"time"

	"github.com/talvix/server/internal/einvoice"
	"github.com/talvix/server/internal/txn/txntest"
)

// extended bucht, was business nicht kennt: Preisliste, Anfangsbestand, Fertigung, Retoure
// und die Verrechnung der Rechnungskorrektur. Es liefert deren Nummer.
func extended(e *txntest.Env) string {
	e.T.Helper()
	exec(e, `INSERT INTO material (tenant_id, number, description, type, base_unit, price, currency, created_by, changed_by) VALUES
		($1,'ROH','Rohling','RAW','ST',0,'EUR','t','t'), ($1,'FERTIG','Erzeugnis','FINISHED','ST',0,'EUR','t','t')`, e.Tenant)
	staffeln(e, "VK11", "FERTIG", "K1", []string{"20200101", "", "", "30"}).WantOK("Preis")
	e.Start("ZIMPORT").Do("EXECUTE", fields{"object": "STOCK", "existing": "ERROR", "file": e.Upload("ZIMPORT", "b.csv", []byte("Materialnummer;Menge;Wert\nROH;100;250,00\n"))}, nil).
		WantOK("Probelauf").Do("SAVE", nil, nil).WantOK("Anfangsbestand")
	e.Start("CS01").Do("ENTER", fields{"material": "FERTIG"}, nil).WantOK("CS01").
		Do("SAVE", fields{"base_quantity": "1"}, map[string][][]string{"items": {{"ROH", "", "3", "", "", "", ""}}}).WantOK("Stückliste")
	order := strings.Fields(e.Start("CO01").Do("SAVE", fields{"material": "FERTIG", "quantity": "10"}, nil).WantOK("CO01").Msg("S"))[1]
	e.Start("CO11N").Do("ENTER", fields{"order_number": order}, nil).WantOK("CO11N").Do("SAVE", nil, nil).WantOK("Rückmeldung")

	sale := so(e, pos{material: "FERTIG", quantity: "4"})
	book(e, "VL01N", sale, nil)
	invoice := book(e, "VF01", sale, nil)
	ret := anlegen(ruecklauf(e, "RETURN", invoice), 0, "quantity", "1")
	book(e, "ZRET", ret, nil)
	credit := book(e, "VF01", ret, nil)

	d := pay(e, "F-28", "K1")
	row := -1
	for i, r := range d.Table("items").Rows {
		if r[0] == invoice {
			row = i
		}
	}
	if row < 0 {
		e.T.Fatalf("Faktura %s fehlt in F-28: %q", invoice, d.Table("items").Rows)
	}
	cells := setIn(d, "items", row, "amount", "100")
	cells["credits"] = setIn(d, "credits", 0, "amount", "35,70")["credits"]
	d.Do("SAVE", nil, cells).WantOK("Verrechnung")
	balanced(e)
	return credit
}

// Die Rechnungskorrektur nennt Rechnung und Lieferdatum des Originals, nicht die Rücknahme.
func TestRechnungskorrekturAlsERechnung(t *testing.T) {
	e := newEnv(t)
	profile(e)
	terms(e, "K1", 30, 0, "0")
	book(e, "MIGO", po(e, pos{"M1", "20", "2", ""}), nil)
	order := so(e, pos{"M1", "10", "3,33", ""})
	book(e, "VL01N", order, fields{"posting_date": day(-3)})
	invoice := book(e, "VF01", order, nil)
	delivered := time.Now().AddDate(0, 0, -3).Format(time.DateOnly)

	ret := anlegen(ruecklauf(e, "RETURN", invoice), 0, "quantity", "3")
	book(e, "ZRET", ret, nil)
	d := open(e, "VF01", ret).Do("SAVE", fields{"invoice_format": "XRECHNUNG_UBL"}, nil).WantOK("Korrektur")
	if names(d) != "Rechnung_ XRechnung_UBL_" || d.Msg("W") != "" {
		t.Fatalf("Dateien %s, Warnung %q", names(d), d.Msg("W"))
	}
	credit := d.Field("document_number")
	v, _, err := einvoice.Parse(d.File(1).Content)
	if err != nil || len(einvoice.Validate(v)) != 0 {
		t.Fatalf("%v %+v", err, einvoice.Validate(v))
	}
	if v.Type != "381" || v.Preceding != invoice || v.PrecedingDate == nil || v.Gross != 1189 || v.Lines[0].Quantity != 3000 || v.IBAN != "" {
		t.Errorf("Korrektur: %+v", v)
	}
	if v.Delivered == nil || v.Delivered.Format(time.DateOnly) != delivered {
		t.Errorf("Lieferdatum %v, erwartet %s", v.Delivered, delivered)
	}

	// Das Storno der Korrektur ist keine neue Zahlungsaufforderung.
	cancel(e, "VF01", credit).WantOK("Storno der Korrektur")
	reversal := e.Scalar(`SELECT number FROM invoice WHERE reversal_of IS NOT NULL`)
	d = e.Start("VF01").Do("ENTER", fields{"document_number": reversal}, nil).WantOK("Stornobeleg")
	if names(d) != "Rechnung_ XRechnung_UBL_" {
		t.Fatalf("Storno: %s", names(d))
	}
	if v, _, err = einvoice.Parse(d.File(1).Content); err != nil || len(einvoice.Validate(v)) != 0 || v.Type != "380" || v.Preceding != credit || v.Due != nil ||
		!strings.Contains(v.Terms, invoice) {
		t.Errorf("Storno der Korrektur: %v %+v", err, v)
	}
	if res := verify(e); res.Checked != 5 || len(res.Problems) != 0 { // mit dem PDF der Faktura
		t.Errorf("Ablage: %+v", res)
	}
}

// Rechnungskorrekturen mindern die Bemessungsgrundlage der Voranmeldung.
func TestVoranmeldungMitKorrektur(t *testing.T) {
	e := newEnv(t)
	now := time.Now()
	if now.Year() != 2026 {
		t.Skip("hinterlegt ist der Vordruck 2026")
	}
	extended(e) // 4 × 30 berechnet, 1 × 30 zurück
	d := e.Start("FOTV").Do("EXECUTE", fields{"year": "2026", "period": now.Format("01")}, nil).WantOK("Werte")
	want(e, "Kz 81", box(d, "81"), "90")
	if w := d.Msg("W"); strings.Contains(w, "ohne Rechnung oder Skonto") || strings.Contains(w, "weicht um") {
		t.Errorf("Warnungen: %q", w)
	}
}
