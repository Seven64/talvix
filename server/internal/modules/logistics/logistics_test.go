package logistics_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/config"
	"github.com/talvix/server/internal/modules"
	"github.com/talvix/server/internal/txn"
	"github.com/talvix/server/internal/txn/txntest"
)

type fields = map[string]string

func newEnv(t *testing.T) *txntest.Env {
	t.Helper()
	e := txntest.New(t, modules.Registry(config.Config{}))
	exec(e, `INSERT INTO partner (tenant_id, role, number, name, currency, created_by) VALUES
		($1,'SUPPLIER','L1','Lieferant Eins','EUR','t'), ($1,'SUPPLIER','L2','Lieferant Zwei','EUR','t'), ($1,'CUSTOMER','K1','Kunde Eins','EUR','t')`, e.Tenant)
	exec(e, `INSERT INTO material (tenant_id, number, description, type, base_unit, price, currency, created_by, changed_by) VALUES
		($1,'M1','Schraube','TRADE','ST',2.50,'EUR','t','t'), ($1,'M2','Mutter','TRADE','ST',1,'EUR','t','t'),
		($1,'SVC','Montage','SERVICE','H',80,'EUR','t','t')`, e.Tenant)
	e.Start("FB50").Do("ACCOUNTS_INIT", nil, nil).WantOK("Startkontenplan")
	return e
}

func exec(e *txntest.Env, sql string, args ...any) {
	e.T.Helper()
	e.Tx(func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, sql, args...)
		return err
	})
}

// pos ist eine Auftragsposition: Material, Menge, Preis; Einheit wahlweise.
type pos struct{ material, quantity, price, unit string }

func order(e *txntest.Env, code, partner, currency string, items ...pos) string {
	e.T.Helper()
	rows := [][]string{}
	for _, p := range items {
		description := ""
		if p.material == "" {
			description = "Freitext"
		}
		rows = append(rows, []string{"", p.material, description, p.quantity, p.unit, p.price, "", ""})
	}
	d := e.Start(code).Do("SAVE", fields{"partner": partner, "currency": currency}, map[string][][]string{"items": rows}).WantOK(code)
	return strings.Fields(d.Msg("S"))[1]
}

func po(e *txntest.Env, items ...pos) string {
	e.T.Helper()
	return order(e, "ME21N", "L1", "EUR", items...)
}
func so(e *txntest.Env, items ...pos) string {
	e.T.Helper()
	return order(e, "VA01", "K1", "EUR", items...)
}

func open(e *txntest.Env, code, number string) *txntest.Dialog {
	e.T.Helper()
	return e.Start(code).Do("ENTER", fields{"order_number": number}, nil)
}

// set ändert Zellen der Positionstabelle: set(d, 0, "quantity", "3").
func set(d *txntest.Dialog, args ...any) map[string][][]string {
	t := d.Table("items")
	rows := [][]string{}
	for _, r := range t.Rows {
		rows = append(rows, slices.Clone(r))
	}
	for i := 0; i < len(args); i += 3 {
		col := slices.IndexFunc(t.Columns, func(c txn.Column) bool { return c.Field == args[i+1] })
		rows[args[i].(int)][col] = args[i+2].(string)
	}
	return map[string][][]string{"items": rows}
}

// book bucht einen Vorgang und liefert die Belegnummer.
func book(e *txntest.Env, code, number string, f fields, cells ...any) string {
	e.T.Helper()
	d := open(e, code, number).WantOK(code + " öffnen")
	if code == "MIRO" && f["reference"] == "" {
		f = fields{"reference": "RE-" + uuid.NewString()}
	}
	d.Do("SAVE", f, set(d, cells...)).WantOK(code + " buchen")
	if d.S.ID != code+".DOC" {
		e.T.Fatalf("%s: Maske %s nach dem Buchen", code, d.S.ID)
	}
	return d.Field("document_number")
}

func cancel(e *txntest.Env, code, number string) *txntest.Dialog {
	e.T.Helper()
	d := e.Start(code).Do("ENTER", fields{"document_number": number}, nil).WantOK("Beleg öffnen").Do("STORNO", nil, nil)
	if d.Msg("E") != "" {
		return d
	}
	return d.Do("STORNO_OK", nil, nil)
}

// saldo ist Soll minus Haben eines Kontos.
func saldo(e *txntest.Env, account string) string {
	e.T.Helper()
	return e.Scalar(`SELECT coalesce(sum(CASE i.side WHEN 'DEBIT' THEN i.amount ELSE -i.amount END), 0)::numeric(17,2)
		FROM gl_item i JOIN gl_account a ON a.tenant_id = i.tenant_id AND a.id = i.account_id WHERE a.number = $1`, account)
}

func want(e *txntest.Env, what, got, expected string) {
	e.T.Helper()
	if got != expected {
		e.T.Errorf("%s = %q, erwartet %q", what, got, expected)
	}
}

func accounts(e *txntest.Env, m map[string]string) {
	e.T.Helper()
	for a, v := range m {
		want(e, "Saldo "+a, saldo(e, a), v)
	}
}

func stock(e *txntest.Env, material, expected string) {
	e.T.Helper()
	want(e, "Bestand "+material, e.Scalar(`SELECT s.quantity || ' / ' || s.value FROM stock s JOIN material m ON m.tenant_id = s.tenant_id AND m.id = s.material_id
		WHERE m.number = $1`, material), expected)
}

// balanced prüft die Bilanzregeln: Summe aller Konten 0, Bestandskonto = Bestandswerte = Bewegungen.
func balanced(e *txntest.Env) {
	e.T.Helper()
	want(e, "Summe aller Konten", e.Scalar(`SELECT coalesce(sum(CASE side WHEN 'DEBIT' THEN amount ELSE -amount END), 0)::numeric(17,2) FROM gl_item`), "0.00")
	want(e, "Bestandskonto", saldo(e, "1310"), e.Scalar(`SELECT coalesce(sum(value), 0)::numeric(17,2) FROM stock`))
	want(e, "Bestände abweichend von Bewegungen", e.Scalar(`SELECT count(*) FROM stock s WHERE
		s.quantity <> (SELECT coalesce(sum(i.stock_quantity), 0) FROM goods_movement_item i WHERE i.material_id = s.material_id)
		OR s.value <> (SELECT coalesce(sum(i.stock_value), 0) FROM goods_movement_item i WHERE i.material_id = s.material_id)`), "0")
	want(e, "Belege ohne Audit", e.Scalar(`SELECT count(*) FROM (SELECT number FROM goods_movement UNION ALL SELECT number FROM invoice) x
		WHERE NOT EXISTS (SELECT 1 FROM audit_log a WHERE a.obj_id = x.number AND a.action = 'create')`), "0")
}

func TestEinkaufskette(t *testing.T) {
	e := newEnv(t)
	n := po(e, pos{material: "M1", quantity: "10", price: "2,50"}, pos{material: "SVC", quantity: "2", price: "80"})

	d := open(e, "MIRO", n).WantError("keine gelieferte Menge", "Rechnung vor Lieferung")
	d = open(e, "MIGO", n).WantOK("MIGO")
	d.Do("SAVE", nil, set(d, 0, "quantity", "10,001")).WantError("Überlieferung", "Überlieferung")
	book(e, "MIGO", n, nil, 0, "quantity", "4", 1, "quantity", "")
	stock(e, "M1", "4.000 / 10.00")
	accounts(e, map[string]string{"1310": "10.00", "2110": "-10.00"})

	r := e.Start("MMBE").Do("ENTER", fields{"search": "M1"}, nil).Table("stock").Rows[0]
	want(e, "MMBE", strings.Join(r[3:], "|"), "4,000|6,000|0,000|4,000|2,50|10,00|EUR")

	book(e, "MIRO", n, fields{"reference": "RE-1"}, 0, "quantity", "3")
	accounts(e, map[string]string{"2110": "-2.50", "1150": "1.43", "2010": "-8.93"})
	open(e, "MIRO", n).Do("SAVE", nil, nil).WantError("Rechnungsnummer", "Pflichtfeld")
	d = open(e, "MIRO", n)
	d.Do("SAVE", fields{"reference": "re-1"}, nil).WantError("bereits als Eingangsrechnung", "doppelte Rechnung")

	book(e, "MIGO", n, nil)
	open(e, "MIGO", n).WantError("vollständig geliefert", "nichts offen")
	accounts(e, map[string]string{"1310": "25.00", "5910": "160.00", "2110": "-177.50"})
	d = open(e, "MIRO", n)
	d.Do("SAVE", fields{"reference": "RE-2", "gross_check": "1"}, nil).WantError("stimmt nicht", "Kontrollbetrag")
	d.Do("SAVE", fields{"reference": "RE-2", "gross_check": "211,23"}, nil).WantOK("Schlussrechnung")
	accounts(e, map[string]string{"2110": "0.00", "5020": "0.00"})
	balanced(e)

	// Dieselbe Nummer ist bei einem anderen Lieferanten erlaubt.
	other := order(e, "ME21N", "L2", "EUR", pos{material: "M2", quantity: "1", price: "1"})
	book(e, "MIGO", other, nil)
	book(e, "MIRO", other, fields{"reference": "RE-1"})
	balanced(e)
}

func TestPreisabweichung(t *testing.T) {
	e := newEnv(t)
	n := po(e, pos{material: "M1", quantity: "10", price: "2"})
	book(e, "MIGO", n, nil)
	d := open(e, "MIRO", n)
	d.Do("ENTER", fields{"reference": "A"}, set(d, 0, "quantity", "5")).WantOK("prüfen")
	want(e, "Vorschlag folgt der Menge", d.Table("items").Rows[0][9], "10,00")
	d.Do("ENTER", fields{"reference": "A"}, set(d, 0, "amount", "11,50")).WantOK("prüfen")
	if !strings.Contains(d.Msg("W"), "1,50") {
		t.Errorf("Hinweis auf Preisdifferenz fehlt: %q", d.Msg("W"))
	}
	d.Do("SAVE", fields{"reference": "A"}, nil).WantOK("buchen")
	book(e, "MIRO", n, nil, 0, "amount", "9,00", 0, "tax_code", "V07")
	accounts(e, map[string]string{"2110": "0.00", "5020": "0.50", "1310": "20.00", "1150": "2.82", "2010": "-23.32"})
	balanced(e)
}

func TestVerkaufskette(t *testing.T) {
	e := newEnv(t)
	n := so(e, pos{material: "M1", quantity: "4", price: "9,99"}, pos{material: "SVC", quantity: "1", price: "50"})
	open(e, "VF01", n).WantError("keine gelieferte Menge", "Faktura vor Lieferung")
	open(e, "VL01N", n).Do("SAVE", nil, nil).WantError("Bestand reicht nicht", "ohne Bestand")

	// 3 Stück zu 1,00 und 3 zu 1,01: Durchschnitt 6,03 / 6.
	book(e, "MIGO", po(e, pos{material: "M1", quantity: "3", price: "1"}), nil)
	book(e, "MIGO", po(e, pos{material: "M1", quantity: "3", price: "1,01"}), nil)
	r := e.Start("MMBE").Do("ENTER", fields{"search": "M1"}, nil).Table("stock").Rows[0]
	want(e, "MMBE", strings.Join(r[3:7], "|"), "6,000|0,000|4,000|2,000")

	book(e, "VL01N", n, nil, 0, "quantity", "1", 1, "quantity", "")
	stock(e, "M1", "5.000 / 5.02")
	d := open(e, "VF01", n)
	d.Do("SAVE", nil, set(d, 0, "quantity", "2")).WantError("nur gelieferte", "zu viel berechnet")
	book(e, "VF01", n, nil)
	accounts(e, map[string]string{"5010": "1.01", "1110": "11.89", "4010": "-9.99", "2050": "-1.90"})

	book(e, "VL01N", n, nil)
	stock(e, "M1", "2.000 / 2.01")
	book(e, "VF01", n, nil, 1, "tax_code", "A07")
	want(e, "Steuer je Satz", e.Scalar(`SELECT string_agg(t.tax_code || ' ' || t.base || ' ' || t.tax, ', ' ORDER BY t.tax_code) FROM invoice_tax t
		JOIN invoice i ON i.id = t.invoice_id WHERE i.seq = (SELECT max(seq) FROM invoice)`), "A07 50.00 3.50, A19 29.97 5.69")
	open(e, "VF01", n).WantError("keine gelieferte Menge", "alles berechnet")

	// Der letzte Abgang nimmt den Rundungsrest mit.
	book(e, "VL01N", so(e, pos{material: "M1", quantity: "2", price: "5"}), nil)
	stock(e, "M1", "0.000 / 0.00")
	balanced(e)
}

func TestSteuerRundung(t *testing.T) {
	e := newEnv(t)
	// 19 % auf die Summe 0,39 sind 0,0741 → 0,07; je Position gerundet wären es nur 3 × 0,02 = 0,06.
	n := so(e, pos{quantity: "1", price: "0,13", unit: "ST"}, pos{quantity: "1", price: "0,13", unit: "ST"}, pos{quantity: "1", price: "0,13", unit: "ST"})
	book(e, "VL01N", n, nil)
	book(e, "VF01", n, nil)
	accounts(e, map[string]string{"2050": "-0.07", "1110": "0.46"})
	// Genau die Hälfte wird aufgerundet: 7 % auf 0,50 = 0,035 → 0,04.
	n = so(e, pos{quantity: "1", price: "0,50", unit: "ST"})
	book(e, "VL01N", n, nil)
	book(e, "VF01", n, nil, 0, "tax_code", "A07")
	accounts(e, map[string]string{"2050": "-0.11"})
	// Ohne Wert entsteht kein Buchungsbeleg.
	n = so(e, pos{quantity: "1", price: "0", unit: "ST"})
	book(e, "VL01N", n, nil)
	d := open(e, "VF01", n).Do("SAVE", nil, nil).WantOK("Wert 0")
	want(e, "Buchungsbeleg", d.Field("gl_document"), "")
	cancel(e, "VF01", d.Field("document_number")).WantOK("Storno ohne Wert")
	balanced(e)
}

func TestStorno(t *testing.T) {
	e := newEnv(t)
	n := po(e, pos{material: "M1", quantity: "10", price: "2"}, pos{material: "SVC", quantity: "1", price: "80"})
	gr := book(e, "MIGO", n, nil, 0, "quantity", "6")
	ir := book(e, "MIRO", n, fields{"reference": "X1"})
	cancel(e, "MIGO", gr).WantError("Rechnung "+ir, "Wareneingang mit Rechnung")
	cancel(e, "MIRO", ir).WantOK("Rechnung stornieren")
	accounts(e, map[string]string{"1150": "0.00", "2010": "0.00", "2110": "-92.00"})
	e.Start("MIRO").Do("ENTER", fields{"document_number": ir}, nil).Do("STORNO", nil, nil).WantError("nicht verfügbar", "zweites Storno")
	// Nach dem Storno ist die Rechnungsnummer wieder frei.
	cancel(e, "MIRO", book(e, "MIRO", n, fields{"reference": "X1"})).WantOK("erneut stornieren")

	// Buchungsbelege aus der Logistik lassen sich in FBL3N nicht einzeln stornieren.
	f := e.Start("FBL3N").Do("EXECUTE", fields{"account": "1310"}, nil).Pick("balances", 0).Pick("postings", 0).WantOK("Beleg")
	want(e, "Herkunft", f.Field("origin"), "Wareneingang "+gr)
	f.Do("REVERSE", nil, nil).WantError("nicht verfügbar", "Storno in FBL3N")

	cancel(e, "MIGO", gr).WantOK("Wareneingang stornieren")
	stock(e, "M1", "0.000 / 0.00")
	accounts(e, map[string]string{"1310": "0.00", "2110": "0.00", "5910": "0.00"})
	want(e, "Zahl der Bewegungen", e.Scalar(`SELECT count(*) FROM goods_movement`), "2")

	// Verkauf: Storno bringt Menge und Wert zurück.
	book(e, "MIGO", n, nil)
	s := so(e, pos{material: "M1", quantity: "4", price: "9"})
	gi := book(e, "VL01N", s, nil)
	inv := book(e, "VF01", s, nil)
	cancel(e, "VL01N", gi).WantError("Rechnung "+inv, "Warenausgang mit Faktura")
	cancel(e, "VF01", inv).WantOK("Faktura stornieren")
	cancel(e, "VL01N", gi).WantOK("Warenausgang stornieren")
	stock(e, "M1", "10.000 / 20.00")
	accounts(e, map[string]string{"1110": "0.00", "4010": "0.00", "2050": "0.00", "5010": "0.00"})
	balanced(e)
}

// Ist der Bestand teils verbraucht, bleibt nach dem Storno kein falscher Wert stehen.
func TestStornoNachVerbrauch(t *testing.T) {
	e := newEnv(t)
	book(e, "MIGO", po(e, pos{material: "M1", quantity: "10", price: "1"}), nil)
	gr := book(e, "MIGO", po(e, pos{material: "M1", quantity: "10", price: "3"}), nil)
	book(e, "VL01N", so(e, pos{material: "M1", quantity: "10", price: "5"}), nil)
	stock(e, "M1", "10.000 / 20.00")
	cancel(e, "MIGO", gr).WantOK("Storno")
	stock(e, "M1", "0.000 / 0.00")
	accounts(e, map[string]string{"2110": "-10.00", "5020": "-10.00"})
	balanced(e)

	gr = book(e, "MIGO", po(e, pos{material: "M2", quantity: "5", price: "1"}), nil)
	book(e, "VL01N", so(e, pos{material: "M2", quantity: "1", price: "5"}), nil)
	cancel(e, "MIGO", gr).WantError("Bestand reicht nicht", "Storno ohne Bestand")
	balanced(e)
}

func TestAuftragNachTeillieferung(t *testing.T) {
	e := newEnv(t)
	for _, c := range []struct{ change, move, number string }{
		{"ME22N", "MIGO", po(e, pos{material: "M1", quantity: "10", price: "1"}, pos{material: "M2", quantity: "1", price: "1"})},
		{"VA02", "VL01N", so(e, pos{material: "M1", quantity: "10", price: "1"}, pos{material: "M2", quantity: "1", price: "1"})},
	} {
		m := book(e, c.move, c.number, nil, 0, "quantity", "4", 1, "quantity", "")
		edit := func() *txntest.Dialog {
			return e.Start(c.change).Do("ENTER", fields{"number": c.number}, nil).WantOK(c.change)
		}
		d := edit()
		d.Do("SAVE", nil, set(d, 0, "quantity", "3,999")).WantError("gelieferte Menge", "unter Liefermenge")
		d.Do("SAVE", nil, set(d, 0, "material", "M2")).WantError("Material und Einheit", "Material")
		d.Do("SAVE", nil, map[string][][]string{"items": set(d)["items"][1:]}).WantError("nicht entfernt", "Position entfernen")
		d.Do("SAVE", fields{"currency": "USD"}, nil).WantError("Währung", "Währung")
		d.Do("STORNO", nil, nil).Do("STORNO_OK", nil, nil).WantError("Warenbewegungen", "Storno")
		d.Do("BACK", nil, nil)
		d.End()
		d = edit()
		d.Do("SAVE", nil, set(d, 0, "quantity", "4")).WantOK("auf Liefermenge senken")
		d.End()
		if c.move == "VL01N" {
			cancel(e, c.move, m).WantOK("Bewegung stornieren")
			edit().Do("STORNO", nil, nil).Do("STORNO_OK", nil, nil).WantOK("Storno ohne Lieferung")
			open(e, c.move, c.number).WantError("storniert", "stornierter Auftrag")
		}
	}
	mm := e.Start("MM02").Do("ENTER", fields{"number": "M1"}, nil)
	mm.Do("SAVE", fields{"base_unit": "KG"}, nil).WantError("Warenbewegungen", "Einheit bei Bestand")
	balanced(e)
}

func TestNurZahlen(t *testing.T) {
	e := newEnv(t)
	for _, code := range []string{"MIGO", "MIRO", "VL01N", "VF01"} {
		e.Start(code).Do("ENTER", fields{"order_number": "A1"}, nil).WantError("nur Ziffern erlaubt", code+" Auftrag")
		e.Start(code).Do("ENTER", fields{"document_number": "A1"}, nil).WantError("nur Ziffern erlaubt", code+" Beleg")
	}
	n := po(e, pos{material: "M1", quantity: "2", price: "1"})
	d := open(e, "MIGO", n)
	d.Do("SAVE", nil, set(d, 0, "quantity", "zwei")).WantError("Zeile 1, Menge: „zwei“ ist keine gültige Zahl", "Menge")
	book(e, "MIGO", n, nil)
	d = open(e, "MIRO", n)
	d.Do("ENTER", fields{"reference": "R"}, set(d, 0, "amount", "1x")).WantError("keine gültige Zahl", "Netto")
	d = open(e, "MIRO", n)
	d.Do("ENTER", fields{"reference": "R", "gross_check": "1x"}, nil).WantError("keine gültige Zahl", "Kontrollbetrag")
}

func TestAblehnungen(t *testing.T) {
	e := newEnv(t)
	open(e, "MIGO", po(e, pos{material: "M1", quantity: "1", price: "1", unit: "KG"})).Do("SAVE", nil, nil).WantError("Basismengeneinheit", "Einheit")
	book(e, "MIGO", po(e, pos{material: "M1", quantity: "1", price: "1"}), nil)
	open(e, "MIGO", order(e, "ME21N", "L1", "USD", pos{material: "M1", quantity: "1", price: "1"})).Do("SAVE", nil, nil).WantError("Währungsumrechnung", "Währung")
	d := open(e, "MIGO", po(e, pos{material: "M1", quantity: "1", price: "1"}))
	d.Do("SAVE", nil, set(d, 0, "quantity", "0")).WantError("mindestens eine Menge", "leer")

	one := set(d, 0, "quantity", "1")
	exec(e, `UPDATE gl_account SET blocked = true WHERE number = '2110'`)
	d.Do("SAVE", nil, one).WantError("gesperrt", "gesperrtes Konto")
	exec(e, `UPDATE gl_account SET blocked = false WHERE number = '2110'`)
	exec(e, `UPDATE account_determination SET account_number = '1311' WHERE purpose = 'STOCK'`)
	d.Do("SAVE", nil, one).WantError("Konto 1311 für „Warenbestand“ fehlt", "fehlendes Konto")
	exec(e, `UPDATE account_determination SET account_number = '4010' WHERE purpose = 'STOCK'`)
	d.Do("SAVE", nil, one).WantError("passt nicht", "falsche Kontenart")
	want(e, "Bewegungen", e.Scalar(`SELECT count(*) FROM goods_movement`), "1")

	for _, sql := range []string{`UPDATE goods_movement SET note = 'x'`, `DELETE FROM goods_movement_item`} {
		err := e.Pool.WithTenant(context.Background(), e.Tenant, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), sql)
			return err
		})
		if err == nil {
			t.Errorf("%s: gebuchter Beleg ist veränderbar", sql)
		}
	}
}

// Alte Mandanten haben Konten, aber nicht die neuen Standardkonten.
func TestStandardkontenErgaenzen(t *testing.T) {
	e := txntest.New(t, modules.Registry(config.Config{}))
	exec(e, `INSERT INTO gl_account (tenant_id, number, name, kind, created_by) VALUES ($1,'2010','Kreditoren','LIABILITY','t')`, e.Tenant)
	d := e.Start("FB50").Do("ACCOUNTS_ADD", nil, nil).WantOK("ergänzen")
	want(e, "Meldung", d.Msg("S"), "10 Standardkonten ergänzt")
	want(e, "Name bleibt", e.Scalar(`SELECT name FROM gl_account WHERE number = '2010'`), "Kreditoren")
	d.Do("ACCOUNTS_ADD", nil, nil).WantError("nicht verfügbar", "alles vorhanden")
}

func TestGleichzeitigeWarenausgaenge(t *testing.T) {
	e := newEnv(t)
	book(e, "MIGO", po(e, pos{material: "M1", quantity: "10", price: "1"}, pos{material: "M2", quantity: "10", price: "1"}), nil)
	const n = 6
	dialogs := make([]*txntest.Dialog, n)
	for i := range dialogs {
		a, b := "M1", "M2"
		if i%2 == 1 { // umgekehrte Reihenfolge der Materialien
			a, b = b, a
		}
		dialogs[i] = open(e, "VL01N", so(e, pos{material: a, quantity: "4", price: "2"}, pos{material: b, quantity: "4", price: "2"})).WantOK("öffnen")
	}
	var wg sync.WaitGroup
	for _, d := range dialogs {
		wg.Go(func() { d.Do("SAVE", nil, nil) })
	}
	wg.Wait()
	booked := 0
	for _, d := range dialogs {
		if d.Msg("E") == "" {
			booked++
		} else {
			d.WantError("Bestand reicht nicht", "Überziehung")
		}
	}
	if booked != 2 {
		t.Errorf("%d Warenausgänge gebucht, erwartet 2", booked)
	}
	stock(e, "M1", "2.000 / 2.00")
	balanced(e)
}

// Zwei Tabs desselben Benutzers teilen die Objektsperre; die offene Menge schützt die Zeilensperre.
func TestGleicherAuftragInZweiTabs(t *testing.T) {
	e := newEnv(t)
	n := po(e, pos{material: "M1", quantity: "10", price: "1"})
	a, b := open(e, "MIGO", n).WantOK("Tab 1"), open(e, "MIGO", n).WantOK("Tab 2")
	var wg sync.WaitGroup
	wg.Go(func() { a.Do("SAVE", nil, nil) })
	wg.Go(func() { b.Do("SAVE", nil, nil) })
	wg.Wait()
	if (a.Msg("E") == "") == (b.Msg("E") == "") {
		t.Errorf("genau ein Tab darf buchen: %q / %q", a.Msg("E"), b.Msg("E"))
	}
	stock(e, "M1", "10.000 / 10.00")

	user := e.AddUser("zweiter")
	e.Grant(user, "transaction", "MIGO", "execute")
	n = po(e, pos{material: "M1", quantity: "1", price: "1"})
	open(e, "MIGO", n).WantOK("erster Benutzer")
	e.StartAs(user, "MIGO").Do("ENTER", fields{"order_number": n}, nil).WantError("anderen Benutzer", "Objektsperre")
}

func flowRow(e *txntest.Env, d *txntest.Dialog, kind string) int {
	e.T.Helper()
	for i, r := range d.Table(txn.FlowTable).Rows {
		if r[0] == kind {
			return i
		}
	}
	e.T.Fatalf("Belegart %s fehlt im Belegfluss", kind)
	return -1
}

func TestBelegfluss(t *testing.T) {
	e := newEnv(t)
	n := po(e, pos{material: "M1", quantity: "10", price: "2"})
	gr1 := book(e, "MIGO", n, nil, 0, "quantity", "4")
	cancel(e, "MIGO", gr1).WantOK("Storno")
	book(e, "MIGO", n, nil)
	ir := book(e, "MIRO", n, fields{"reference": "X"})

	d := e.Start("ME23N").Do("ENTER", fields{"number": n}, nil).Do("FLOW", nil, nil).WantOK("Belegfluss")
	rows, f := d.Table(txn.FlowTable).Rows, d.S.Flow
	// Bestellung, 3 Bewegungen, Rechnung, 4 Buchungsbelege.
	if len(rows) != 9 || len(f.Tones) != 9 || f.Current != 0 {
		t.Fatalf("Belegfluss: %d Zeilen, %d Töne, aktuell %d", len(rows), len(f.Tones), f.Current)
	}
	want(e, "Status der Bestellung", rows[0][4]+f.Tones[0], "AbgeschlossenS")
	want(e, "stornierter Wareneingang", rows[1][4]+f.Tones[1], "StorniertE")
	for _, edge := range [][2]int{{0, 1}, {1, 2}, {0, 3}, {3, 4}, {4, 8}, {5, 6}} {
		if !slices.Contains(f.Edges, edge) {
			t.Errorf("Kante %v fehlt in %v", edge, f.Edges)
		}
	}
	if slices.Contains(f.Edges, [2]int{1, 4}) {
		t.Error("Rechnung folgt einem stornierten Wareneingang")
	}
	d.Pick(txn.FlowTable, 4).WantOK("Rechnung zeigen")
	want(e, "Beleg", d.Field("document_number"), ir)
	d.Do("STORNO", nil, nil).WantError("nicht verfügbar", "nur lesend")
	d.Do("BACK", nil, nil).Pick(txn.FlowTable, 8).WantOK("Buchungsbeleg zeigen")
	d.Do("BACK", nil, nil).Do("BACK", nil, nil)
	want(e, "zurück zur Bestellung", d.S.ID, "PO.DOC")

	// Vom Buchungsbeleg aus erscheint dieselbe Kette.
	g := e.Start("FBL3N").Do("EXECUTE", fields{"account": "2010"}, nil).Pick("balances", 0).Pick("postings", 0).Do("FLOW", nil, nil).WantOK("FBL3N")
	want(e, "Buchungsbeleg aktuell", g.Table(txn.FlowTable).Rows[g.S.Flow.Current][0], "Buchungsbeleg")
	flowRow(e, g, "Bestellung")
	g.Do("BACK", nil, nil)
	want(e, "zurück zum Beleg", g.S.ID, "FBL3N.3")

	// Verkauf und MB51.
	s := so(e, pos{material: "M1", quantity: "1", price: "9"})
	book(e, "VL01N", s, nil)
	book(e, "VF01", s, nil)
	v := e.Start("VA03").Do("ENTER", fields{"number": s}, nil).Do("FLOW", nil, nil).WantOK("VA03")
	v.Pick(txn.FlowTable, flowRow(e, v, "Faktura")).WantOK("Faktura zeigen")
	m := e.Start("MB51").Do("ENTER", fields{"material": "m1"}, nil).WantOK("MB51")
	if len(m.Table("movements").Rows) != 4 {
		t.Errorf("MB51: %d Bewegungen", len(m.Table("movements").Rows))
	}
	m.Pick("movements", 0).WantOK("Beleg").Do("FLOW", nil, nil).WantOK("Belegfluss").Do("BACK", nil, nil).Do("BACK", nil, nil)
	want(e, "zurück zur Liste", m.S.ID, "MB51.1")
}

// Auftrag und Belegfluss zeigen denselben Status, in jeder Stufe.
func TestStatusWieImBelegfluss(t *testing.T) {
	e := newEnv(t)
	check := func(codes []string, n, status string) {
		t.Helper()
		for _, code := range codes {
			d := e.Start(code)
			want(e, code+" Treffer", d.Do("ENTER", fields{"search": n}, nil).Table("hits").Rows[0][6], status)
			want(e, code+" Beleg", d.Do("ENTER", fields{"number": n}, nil).Field("status"), status)
		}
		f := e.Start(codes[1]).Do("ENTER", fields{"number": n}, nil).Do("FLOW", nil, nil)
		want(e, "Belegfluss", f.Table(txn.FlowTable).Rows[0][4], status)
	}
	for _, c := range []struct {
		n             string
		codes         []string
		move, invoice string
	}{
		{po(e, pos{material: "M1", quantity: "10", price: "2"}), []string{"ME22N", "ME23N"}, "MIGO", "MIRO"},
		{so(e, pos{material: "M1", quantity: "10", price: "2"}), []string{"VA02", "VA03"}, "VL01N", "VF01"},
	} {
		check(c.codes, c.n, "Offen")
		book(e, c.move, c.n, nil, 0, "quantity", "4")
		check(c.codes, c.n, "Teilweise geliefert")
		book(e, c.move, c.n, nil)
		check(c.codes, c.n, "Geliefert, Rechnung offen")
		var head fields
		if c.invoice == "MIRO" {
			head = fields{"reference": "X"}
		}
		book(e, c.invoice, c.n, head)
		check(c.codes, c.n, "Abgeschlossen")
	}
}

func TestBelegflussRechte(t *testing.T) {
	e := newEnv(t)
	n := po(e, pos{material: "M1", quantity: "1", price: "2"})
	book(e, "MIGO", n, nil)
	book(e, "MIRO", n, nil)
	user := e.AddUser("einkauf")
	e.Grant(user, "transaction", "ME23N", "execute")
	e.Grant(user, "transaction", "MIRO", "execute")
	d := e.StartAs(user, "ME23N").Do("ENTER", fields{"number": n}, nil).Do("FLOW", nil, nil).WantOK("Belegfluss")
	rows := d.Table(txn.FlowTable).Rows
	if len(rows) != 2 || rows[1][0] != "Eingangsrechnung" || !slices.Contains(d.S.Flow.Edges, [2]int{0, 1}) {
		t.Errorf("sichtbar %v, Kanten %v", rows, d.S.Flow.Edges)
	}
	if !strings.Contains(d.Msg("I"), "Berechtigung") {
		t.Error("Hinweis auf ausgeblendete Belege fehlt")
	}
	for _, code := range []string{"MIGO", "VL01N", "VF01", "MMBE", "MB51"} {
		if _, err := e.Reg.Start(context.Background(), e.Pool, nil, e.Tenant, user, code); err == nil {
			t.Errorf("%s ohne Recht gestartet", code)
		}
	}
}

func TestFremderMandant(t *testing.T) {
	a, b := newEnv(t), newEnv(t)
	n := po(a, pos{material: "M1", quantity: "1", price: "1"})
	exec(a, `UPDATE purchase_order SET number = '4711' WHERE number = $1`, n)
	gr := book(a, "MIGO", "4711", nil)
	open(b, "MIGO", "4711").WantError("nicht vorhanden", "fremde Bestellung")
	b.Start("MIGO").Do("ENTER", fields{"document_number": gr}, nil).WantError("nicht vorhanden", "fremder Wareneingang")
	for _, table := range []string{"stock", "goods_movement", "goods_movement_item", "tax_code"} {
		if table != "tax_code" {
			want(b, "fremde Zeilen in "+table, b.Scalar(`SELECT count(*) FROM `+table), "0")
		}
		var count int
		if err := a.Pool.QueryRow(context.Background(), `SELECT count(*) FROM `+table).Scan(&count); err != nil || count != 0 {
			t.Errorf("%s ohne Mandant: %d Zeilen, %v", table, count, err)
		}
	}
}
