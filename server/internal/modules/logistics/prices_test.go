package logistics_test

import (
	"slices"
	"testing"

	"github.com/talvix/server/internal/txn/txntest"
)

// staffeln pflegt Preise: je Zeile gültig ab, gültig bis, ab Menge, Preis.
func staffeln(e *txntest.Env, code, material, partner string, rows ...[]string) *txntest.Dialog {
	e.T.Helper()
	d := e.Start(code).Do("ENTER", fields{"material": material, "partner": partner, "currency": "EUR"}, nil).WantOK(code)
	return d.Do("SAVE", nil, map[string][][]string{"conditions": rows})
}

func cell(d *txntest.Dialog, row int, field string) string {
	t := d.Table("items")
	for i, c := range t.Columns {
		if c.Field == field {
			return t.Rows[row][i]
		}
	}
	return "Spalte fehlt: " + field
}

func TestPreisfindung(t *testing.T) {
	e := newEnv(t)
	staffeln(e, "VK11", "M1", "", []string{"20200101", "", "", "2,40"}, []string{"20200101", "", "100", "2"}).WantOK("Liste")
	staffeln(e, "VK11", "M1", "K1", []string{"20200101", "", "10", "2,20"}).WantOK("Kunde")
	staffeln(e, "ME11", "M1", "L1", []string{"20200101", "20201231", "", "1"}).WantOK("abgelaufen")

	d := e.Start("VA01")
	line := func(quantity string) {
		d.Do("ENTER", fields{"partner": "K1", "currency": "EUR"}, map[string][][]string{"items": {{"", "M1", "", quantity, "", "", "", ""}}}).WantOK("ENTER")
	}
	for _, tc := range [][3]string{
		{"5", "2,40", "Preisliste"}, // Kundenstaffel ab 10 nicht erreicht
		{"10", "2,20", "Partnerpreis"},
		{"100", "2,20", "Partnerpreis"}, // Partnerpreis geht der besseren Listenstaffel vor
	} {
		line(tc[0])
		want(e, "Preis ab "+tc[0], cell(d, 0, "price")+cell(d, 0, "price_source"), tc[1]+tc[2])
	}
	// Eine neue Menge sucht automatische Preise neu, manuelle bleiben.
	d.Do("ENTER", nil, set(d, 0, "quantity", "5")).WantOK("Menge")
	want(e, "neu gefunden", cell(d, 0, "price"), "2,40")
	if d.Msg("W") == "" {
		t.Error("kein Hinweis auf den neuen Preis")
	}
	d.Do("ENTER", nil, set(d, 0, "price", "9")).WantOK("manuell")
	want(e, "Herkunft", cell(d, 0, "price_source"), "Manuell")
	// Die Herkunft kommt vom Server: Der Client kann sie nicht behaupten.
	d.Do("ENTER", nil, set(d, 0, "quantity", "10", 0, "price_source", "Partnerpreis")).WantOK("Menge manuell")
	want(e, "bleibt", cell(d, 0, "price")+cell(d, 0, "price_source"), "9,00Manuell")
	d.Do("ENTER", nil, set(d, 0, "price", "")).WantOK("leeren")
	want(e, "wieder automatisch", cell(d, 0, "price")+cell(d, 0, "price_source"), "2,20Partnerpreis")
	d.Do("SAVE", nil, nil).WantOK("sichern")
	want(e, "gespeichert", e.Scalar(`SELECT price::text||price_source FROM sales_order_item`), "2.20PARTNER")

	// Der abgelaufene Einkaufspreis zählt nicht.
	want(e, "Materialpreis", e.Scalar(`SELECT price::text||price_source FROM purchase_order_item WHERE order_id =
		(SELECT id FROM purchase_order WHERE number = $1)`, po(e, pos{"M1", "1", "", ""})), "2.50MATERIAL")

	staffeln(e, "VK11", "M2", "", []string{"20270101", "20270630", "", "1"}, []string{"20270601", "", "", "2"}).WantError("überschneiden", "Zeiträume")
	staffeln(e, "VK11", "M2", "", []string{"20270101", "", "5", "1"}, []string{"20270101", "", "5", "2"}).WantError("doppelt", "Staffel")
	staffeln(e, "VK11", "M2", "", []string{"20270601", "20270101", "", "1"}).WantError("Gültig bis", "Zeitraum")
	// VK13 zeigt nur an.
	if a := e.Start("VK13").Do("ENTER", fields{"material": "M1", "currency": "EUR"}, nil).WantOK("VK13"); a.Table("conditions").Editable || len(a.Table("conditions").Rows) != 2 {
		t.Errorf("VK13: %+v", a.Table("conditions"))
	}
	want(e, "Audit", e.Scalar(`SELECT count(*) FROM audit_log WHERE obj_type = 'price_condition'`), "3")
}

func TestPreiseZweiTabs(t *testing.T) {
	e := newEnv(t)
	a := e.Start("VK11").Do("ENTER", fields{"material": "M1", "currency": "EUR"}, nil).WantOK("Tab 1")
	b := e.Start("VK11").Do("ENTER", fields{"material": "M1", "currency": "EUR"}, nil).WantOK("Tab 2")
	rows := func(price string) map[string][][]string {
		return map[string][][]string{"conditions": {{"20200101", "", "", price}}}
	}
	a.Do("SAVE", nil, rows("1")).WantOK("erster")
	b.Do("SAVE", nil, rows("2")).WantError("inzwischen geändert", "zweiter")
}

// Positions- und Kopfrabatt: Die Summe der Positionen ist centgenau der Gesamtwert, und
// alle Teilbuchungen zusammen ergeben genau den Auftragswert.
func TestRabatteUndTeilmengen(t *testing.T) {
	e := newEnv(t)
	item := func(material, quantity, price, percent, amount string) []string {
		return []string{"", material, "", quantity, "", price, "", "", percent, amount}
	}
	discounted := func(code, partner string) string {
		d := e.Start(code).Do("SAVE", fields{"partner": partner, "currency": "EUR", "discount_percent": "3", "discount_amount": "0,01"},
			map[string][][]string{"items": {item("M1", "7", "3,33", "10", ""), item("M2", "3", "1,11", "", "0,50"), item("M2", "1", "0,01", "", "")}}).WantOK(code)
		return e.Scalar(`SELECT split_part($1, ' ', 2)`, d.Msg("S"))
	}
	purchase, sales := discounted("ME21N", "L1"), discounted("VA01", "K1")
	// 23,31-2,33 + 3,33-0,50 + 0,01 = 23,82; Kopf 0,71+0,01
	for _, table := range []string{"purchase_order", "sales_order"} {
		want(e, table, e.Scalar(`SELECT total::text||' '||(SELECT sum(amount) FROM `+table+`_item) FROM `+table), "23.10 23.10")
	}
	for _, q := range [][3]string{{"1", "1", ""}, {"2", "", "1"}} {
		book(e, "MIGO", purchase, nil, 0, "quantity", q[0], 1, "quantity", q[1], 2, "quantity", q[2])
		book(e, "MIRO", purchase, nil)
	}
	book(e, "MIGO", purchase, nil)
	book(e, "MIRO", purchase, nil)
	want(e, "Wareneingang", e.Scalar(`SELECT sum(value)::text FROM goods_movement_item`), "23.10")
	want(e, "Eingangsrechnung", e.Scalar(`SELECT sum(net)::text FROM invoice WHERE kind = 'SUPPLIER'`), "23.10")
	accounts(e, map[string]string{"3010": "0.00"})

	for _, q := range []string{"3", "1"} {
		book(e, "VL01N", sales, nil, 0, "quantity", q, 1, "quantity", "1", 2, "quantity", "")
		book(e, "VF01", sales, nil)
	}
	book(e, "VL01N", sales, nil)
	book(e, "VF01", sales, nil, 0, "quantity", "1", 0, "amount", "")
	book(e, "VF01", sales, nil)
	want(e, "Faktura", e.Scalar(`SELECT sum(net)::text FROM invoice WHERE kind = 'CUSTOMER'`), "23.10")
	balanced(e)

	d := e.Start("VA01")
	bad := func(what, part string, f fields, row []string) {
		f["partner"], f["currency"] = "K1", "EUR"
		d.Do("SAVE", f, map[string][][]string{"items": {row}}).WantError(part, what)
	}
	bad("Positionsrabatt über 100 %", "100 %", fields{}, item("M1", "1", "1", "100,01", ""))
	bad("Betrag über Wert", "höher als der Wert", fields{}, item("M1", "1", "1", "50", "0,51"))
	bad("Kopfrabatt über Wert", "höher als der Wert", fields{"discount_amount": "1,01"}, item("M1", "1", "1", "", ""))
}

func TestEndlieferungUndRueckstand(t *testing.T) {
	e := newEnv(t)
	order := po(e, pos{"M1", "10", "2", ""})
	exec(e, `UPDATE purchase_order SET order_date = current_date - 9 WHERE tenant_id = $1`, e.Tenant)
	exec(e, `UPDATE purchase_order_item SET delivery_date = current_date - 5 WHERE tenant_id = $1`, e.Tenant)
	row := e.Start("MIGO").Table("orders").Rows[0]
	if !slices.Equal(row[6:7], []string{"1"}) || row[8] != "5" {
		t.Errorf("Rückstand: %q", row)
	}
	receipt := book(e, "MIGO", order, nil, 0, "quantity", "4", 0, "final", "J")
	want(e, "geschlossen", e.Scalar(`SELECT closed::text FROM purchase_order_item`), "true")
	open(e, "MIGO", order).WantError("vollständig geliefert", "Rest geschlossen")
	want(e, "Bestellt in MMBE", e.Start("MMBE").Do("ENTER", fields{"search": "M1"}, nil).Table("stock").Rows[0][4], "0,000")
	cancel(e, "MIGO", receipt).WantOK("Storno")
	want(e, "wieder offen", e.Scalar(`SELECT closed::text FROM purchase_order_item`), "false")

	book(e, "MIGO", order, nil, 0, "quantity", "4", 0, "final", "J")
	book(e, "MIRO", order, nil)
	d := e.Start("ME22N").Do("ENTER", fields{"number": order}, nil).WantOK("ME22N")
	want(e, "Status", d.Field("status"), "Abgeschlossen")
	d.Do("SAVE", nil, set(d, 0, "closed", "")).WantOK("wieder öffnen")
	want(e, "Status offen", d.Field("status"), "Teilweise geliefert, teilweise berechnet")
	book(e, "MIGO", order, nil)
	book(e, "MIRO", order, nil)
	accounts(e, map[string]string{"3010": "0.00"})
	open(e, "MIGO", order).WantError("vollständig geliefert", "Überlieferung")
	balanced(e)
}

// Nach einer Teilrechnung behält die berechnete Position ihren Anteil am Kopfrabatt; der
// Rest des Rabatts wandert auf die übrigen.
func TestKopfrabattNachTeilrechnung(t *testing.T) {
	e := newEnv(t)
	d := e.Start("VA01").Do("SAVE", fields{"partner": "K1", "currency": "EUR", "discount_percent": "10"}, map[string][][]string{"items": {
		{"", "SVC", "", "1", "", "100", "", ""}, {"", "SVC", "", "2", "", "50", "", ""}}}).WantOK("VA01")
	order := e.Scalar(`SELECT split_part($1, ' ', 2)`, d.Msg("S"))
	book(e, "VL01N", order, nil, 1, "quantity", "")
	book(e, "VF01", order, nil)
	amounts := `SELECT string_agg(amount||'/'||header_discount, ' ' ORDER BY pos)||' = '||(SELECT total FROM sales_order) FROM sales_order_item`
	want(e, "vorher", e.Scalar(amounts), "90.00/10.00 90.00/10.00 = 180.00")

	v := e.Start("VA02").Do("ENTER", fields{"number": order}, nil).WantOK("VA02")
	v.Do("SAVE", nil, set(v, 0, "price", "120")).WantError("vollständig berechnet", "berechnete Position ändern")
	v.Do("SAVE", nil, set(v, 0, "price", "100", 1, "quantity", "4")).WantOK("andere Position ändern")
	want(e, "nachher", e.Scalar(amounts), "90.00/10.00 180.00/20.00 = 270.00")
	v.Do("SAVE", fields{"discount_percent": "20"}, nil).WantOK("Kopfrabatt ändern") // 60 gesamt, 10 fest
	want(e, "neuer Rabatt", e.Scalar(amounts), "90.00/10.00 150.00/50.00 = 240.00")
	v.Do("SAVE", fields{"discount_percent": "2"}, nil).WantError("lässt sich nicht mehr verteilen", "Rabatt unter dem festen Anteil")
	book(e, "VL01N", order, nil)
	book(e, "VF01", order, nil)
	want(e, "Faktura", e.Scalar(`SELECT sum(net)::text FROM invoice`), "240.00")
	balanced(e)
}
