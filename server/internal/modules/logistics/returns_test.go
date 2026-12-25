package logistics_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/talvix/server/internal/txn/txntest"
)

// verkauft liefert und berechnet 10 M1 zu 3,33 (Einstand 2,00) und liefert die Faktura.
func verkauft(e *txntest.Env) string {
	e.T.Helper()
	book(e, "MIGO", po(e, pos{"M1", "20", "2", ""}), nil)
	order := so(e, pos{"M1", "10", "3,33", ""})
	book(e, "VL01N", order, nil)
	return book(e, "VF01", order, nil)
}

// ruecklauf öffnet VA01 mit Bezug zur Faktura.
func ruecklauf(e *txntest.Env, orderType, invoice string) *txntest.Dialog {
	e.T.Helper()
	return e.Start("VA01").Do("SAVE", fields{"order_type": orderType, "base_invoice": invoice}, nil)
}

func anlegen(d *txntest.Dialog, args ...any) string {
	d.WantOK("Bezug").Do("SAVE", nil, set(d, args...)).WantOK("Retoure anlegen")
	return strings.Fields(d.Msg("S"))[1]
}

func TestRetoure(t *testing.T) {
	e := newEnv(t)
	invoice := verkauft(e)
	exec(e, `UPDATE tax_code SET rate = 7 WHERE tenant_id = $1 AND code = 'A19'`, e.Tenant) // Satz der Faktura gilt weiter
	before := map[string]string{"1310": saldo(e, "1310"), "1110": saldo(e, "1110")}

	ruecklauf(e, "RETURN", "4711").WantError("nicht vorhanden", "unbekannte Faktura")
	d := ruecklauf(e, "RETURN", invoice).WantOK("Bezug")
	d.Do("SAVE", nil, set(d, 0, "quantity", "10,001")).WantError("nur noch 10,000", "zu viel")
	d.Do("SAVE", nil, set(d, 0, "quantity", "3", 0, "amount", "33,31")).WantError("nur noch ein Wert", "zu teuer")
	first := anlegen(ruecklauf(e, "RETURN", invoice), 0, "quantity", "3")
	want(e, "Wert folgt der Menge", e.Scalar(`SELECT total::text FROM sales_order WHERE number = $1`, first), "9.99")

	// Ohne Wareneingang gibt es keine Korrektur, und VL01N nimmt die Retoure nicht.
	open(e, "VF01", first).WantError("noch zu berechnen", "VF01 vor ZRET")
	open(e, "VL01N", first).WantError("ZRET", "VL01N")
	receipt := book(e, "ZRET", first, nil)
	want(e, "Bestand zum alten Wert", saldo(e, "1310"), "26.00")
	credit := book(e, "VF01", first, nil)
	want(e, "Korrektur", e.Scalar(`SELECT kind||' '||net||' '||tax||' '||gross||' '||credit_note FROM invoice WHERE number = $1`, credit), "CUSTOMER -9.99 -1.90 -11.89 true")
	want(e, "Menge negativ", e.Scalar(`SELECT sum(quantity)::text FROM invoice_item WHERE quantity < 0`), "-3.000")

	// Der Rest nimmt centgenau alles, was noch offen ist.
	second := anlegen(ruecklauf(e, "RETURN", invoice))
	book(e, "ZRET", second, nil)
	book(e, "VF01", second, nil)
	for _, col := range []string{"net", "tax", "gross"} {
		want(e, "Summe "+col, e.Scalar(`SELECT sum(`+col+`)::text FROM invoice WHERE kind = 'CUSTOMER'`), "0.00")
	}
	accounts(e, map[string]string{"1110": "0.00", "1310": "40.00"})
	if before["1310"] != "20.00" {
		t.Errorf("Ausgangslage: %v", before)
	}
	ruecklauf(e, "RETURN", invoice).WantError("bereits vollständig", "nichts mehr offen")
	ruecklauf(e, "CREDIT", invoice).WantError("bereits vollständig", "kein Wert mehr offen")
	balanced(e)

	cancel(e, "VF01", invoice).WantError("bezieht sich darauf", "Faktura mit Retoure")
	cancel(e, "ZRET", receipt).WantError("", "Wareneingang vor Korrektur")
	cancel(e, "VF01", credit).WantOK("Korrektur stornieren")
	cancel(e, "ZRET", receipt).WantOK("Wareneingang stornieren")
	v := e.Start("VA02").Do("ENTER", fields{"number": first}, nil).WantOK("VA02")
	want(e, "Status nach Storno", v.Field("status"), "Offen")
	balanced(e)

	// Belegfluss vom Auftrag bis zur Rechnungskorrektur.
	f := e.Start("VA03").Do("ENTER", fields{"number": second}, nil).WantOK("VA03").Do("FLOW", nil, nil).WantOK("Belegfluss")
	for _, kind := range []string{"Kundenauftrag", "Warenausgang", "Faktura", "Retoure", "Retoureneingang", "Rechnungskorrektur"} {
		flowRow(e, f, kind)
	}
	seen := map[string]bool{}
	for _, r := range f.Table("DOC_FLOW").Rows {
		if key := r[0] + r[1]; seen[key] {
			t.Errorf("doppelt im Belegfluss: %s", key)
		} else {
			seen[key] = true
		}
	}
	f.Pick("DOC_FLOW", flowRow(e, f, "Rechnungskorrektur")).WantOK("Rechnungskorrektur öffnen")
}

func TestGutschriftUndGrenzen(t *testing.T) {
	e := newEnv(t)
	invoice := verkauft(e) // 33,30 netto
	// Preisnachlass ohne Ware: volle Menge, nur ein Teil des Werts.
	credit := anlegen(ruecklauf(e, "CREDIT", invoice), 0, "amount", "5")
	open(e, "ZRET", credit).WantError("keine Warenbewegung", "Gutschrift ohne Ware")
	stockBefore := saldo(e, "1310")
	book(e, "VF01", credit, nil)
	want(e, "Bestand unverändert", saldo(e, "1310"), stockBefore)
	want(e, "Status", e.Start("VA03").Do("ENTER", fields{"number": credit}, nil).Field("status"), "Abgeschlossen")
	e.Start("VA02").Do("ENTER", fields{"number": credit}, nil).WantOK("VA02").Do("STORNO", nil, nil)

	// Die Ware darf trotzdem zurück, aber nur noch zum restlichen Wert.
	ret := anlegen(ruecklauf(e, "RETURN", invoice))
	want(e, "Restwert", e.Scalar(`SELECT total::text FROM sales_order WHERE number = $1`, ret), "28.30")
	book(e, "ZRET", ret, nil)
	book(e, "VF01", ret, nil)
	accounts(e, map[string]string{"1110": "0.00"})
	balanced(e)
}

func TestRetouren_Gleichzeitig(t *testing.T) {
	e := newEnv(t)
	invoice := verkauft(e)
	dialogs := []*txntest.Dialog{}
	for range 4 {
		d := ruecklauf(e, "RETURN", invoice).WantOK("Bezug")
		dialogs = append(dialogs, d)
	}
	var wg sync.WaitGroup
	for _, d := range dialogs {
		cells := set(d, 0, "quantity", "6", 0, "amount", "19,98")
		wg.Go(func() { d.Do("SAVE", nil, cells) })
	}
	wg.Wait()
	ok := 0
	for _, d := range dialogs {
		if d.Msg("S") != "" {
			ok++
		}
	}
	if ok != 1 {
		t.Errorf("%d Retouren angelegt statt 1", ok)
	}
	want(e, "Menge", e.Scalar(`SELECT sum(quantity)::text FROM sales_order_item WHERE base_invoice_item_id IS NOT NULL`), "6.000")
}

func TestKorrekturInOffenenPosten(t *testing.T) {
	e := newEnv(t)
	invoice := verkauft(e) // 33,30 + 6,33 = 39,63
	ret := anlegen(ruecklauf(e, "RETURN", invoice), 0, "quantity", "3")
	book(e, "ZRET", ret, nil)
	credit := book(e, "VF01", ret, nil) // -11,89
	list := func() *txntest.Dialog {
		return e.Start("FBL5N").Do("EXECUTE", fields{"partner": "K1", "scope": "OPEN"}, nil).WantOK("FBL5N")
	}
	want(e, "Summe offen", list().Field("sum_open"), "27,74")
	want(e, "Forderungskonto", saldo(e, "1110"), "27.74")

	d := pay(e, "F-28", "K1")
	d.Do("SAVE", nil, setIn(d, "credits", 0, "amount", "11,90")).WantError("höher als der offene Betrag", "zu viel verrechnet")
	cells := setIn(d, "items", 0, "amount", "39,63")
	cells["credits"] = setIn(d, "credits", 0, "amount", "11,89")["credits"]
	d.Do("ENTER", nil, cells).WantOK("prüfen")
	want(e, "Zahlbetrag", d.Field("total"), "27,74")
	d.Do("SAVE", nil, cells).WantOK("verrechnen")
	want(e, "nichts offen", list().Field("sum_open"), "0,00")
	accounts(e, map[string]string{"1110": "0.00", "1020": "27.74"})
	cancel(e, "VF01", credit).WantError("Zahlung", "verrechnete Korrektur")
	reconcile(e, "FBL5N", day(0), "1110")

	// Guthaben ohne offene Rechnung wird erstattet.
	ret = anlegen(ruecklauf(e, "RETURN", invoice), 0, "quantity", "1")
	book(e, "ZRET", ret, nil)
	book(e, "VF01", ret, nil)
	open := list().Field("sum_open")
	if !strings.HasPrefix(open, "-") {
		t.Fatalf("Guthaben: %s", open)
	}
	d = pay(e, "F-28", "K1")
	amount := strings.TrimPrefix(open, "-")
	d.Do("SAVE", nil, setIn(d, "credits", 0, "amount", amount)).WantOK("erstatten")
	accounts(e, map[string]string{"1110": "0.00"})
	want(e, "Belegkopf", e.Scalar(`SELECT count(*) FROM gl_document WHERE header_text = 'Erstattung an Kunde K1'`), "1")
	balanced(e)
}

func TestMahnungMitGutschrift(t *testing.T) {
	e := newEnv(t)
	order := so(e, pos{"SVC", "1", "33,30", ""})
	book(e, "VL01N", order, fields{"posting_date": day(-40)})
	invoice := book(e, "VF01", order, fields{"document_date": day(-40), "posting_date": day(-40)})
	credit := anlegen(ruecklauf(e, "CREDIT", invoice), 0, "quantity", "0,3", 0, "amount", "10")
	book(e, "VF01", credit, nil) // -11,90
	d := e.Start("F150").Do("EXECUTE", nil, nil).WantOK("Vorschlag")
	row := d.Table("proposal").Rows[0]
	want(e, "Mahnbetrag", row[4]+" "+row[6], "27,73 11,90")
	d.Do("SAVE", nil, nil).WantOK("mahnen")
	want(e, "Brief", e.Scalar(`SELECT (letter LIKE '%Abzüglich offener Gutschriften: 11,90 EUR%' AND total = 27.73)::text FROM dunning`), "true")

	// Deckt das Guthaben die Schuld, wird nicht gemahnt.
	credit = anlegen(ruecklauf(e, "CREDIT", invoice))
	book(e, "VF01", credit, nil)
	e.Start("F150").Do("EXECUTE", fields{"interval": "1"}, nil).WantOK("ohne Schuld")
	accounts(e, map[string]string{"1110": "0.00"})
}
