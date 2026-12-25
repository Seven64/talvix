package production_test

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

func exec(e *txntest.Env, sql string, args ...any) {
	e.T.Helper()
	e.Tx(func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, sql, args...)
		return err
	})
}

func newEnv(t *testing.T) *txntest.Env {
	t.Helper()
	e := txntest.New(t, modules.Registry(config.Config{}))
	exec(e, `INSERT INTO partner (tenant_id, role, number, name, currency, created_by) VALUES ($1,'SUPPLIER','L1','Lieferant','EUR','t')`, e.Tenant)
	exec(e, `INSERT INTO material (tenant_id, number, description, type, base_unit, price, currency, created_by, changed_by) VALUES
		($1,'TISCH','Tisch','FINISHED','ST',0,'EUR','t','t'), ($1,'PLATTE','Platte','SEMI','ST',0,'EUR','t','t'),
		($1,'HOLZ','Holz','RAW','KG',1,'EUR','t','t'), ($1,'BEIN','Bein','RAW','ST',1,'EUR','t','t'), ($1,'SVC','Montage','SERVICE','H',1,'EUR','t','t')`, e.Tenant)
	e.Start("FB50").Do("ACCOUNTS_INIT", nil, nil).WantOK("Startkontenplan")
	return e
}

func want(e *txntest.Env, what, got, expected string) {
	e.T.Helper()
	if got != expected {
		e.T.Errorf("%s = %q, erwartet %q", what, got, expected)
	}
}

func saldo(e *txntest.Env, account string) string {
	return e.Scalar(`SELECT coalesce(sum(CASE i.side WHEN 'DEBIT' THEN i.amount ELSE -i.amount END), 0)::numeric(17,2)
		FROM gl_item i JOIN gl_account a ON a.tenant_id = i.tenant_id AND a.id = i.account_id WHERE a.number = $1`, account)
}

func stock(e *txntest.Env, material string) string {
	return e.Scalar(`SELECT coalesce((SELECT s.quantity||'/'||s.value FROM stock s JOIN material m ON m.id = s.material_id WHERE m.number = $1), '-')`, material)
}

// kaufe legt Bestand über Bestellung und Wareneingang an.
func kaufe(e *txntest.Env, material, quantity, price string) {
	e.T.Helper()
	d := e.Start("ME21N").Do("SAVE", fields{"partner": "L1", "currency": "EUR"},
		map[string][][]string{"items": {{"", material, "", quantity, "", price, "", ""}}}).WantOK("ME21N")
	d = e.Start("MIGO").Do("ENTER", fields{"order_number": strings.Fields(d.Msg("S"))[1]}, nil).WantOK("MIGO")
	d.Do("SAVE", nil, nil).WantOK("Wareneingang")
}

// zeile: Material, Menge, Ausschuss, gültig ab, gültig bis.
func zeile(v ...string) []string {
	v = append(v, make([]string, 5-len(v))...)
	return []string{v[0], "", v[1], "", v[2], v[3], v[4]}
}

func stueckliste(e *txntest.Env, code, material, base string, rows ...[]string) *txntest.Dialog {
	e.T.Helper()
	return e.Start(code).Do("ENTER", fields{"material": material}, nil).WantOK(code).
		Do("SAVE", fields{"base_quantity": base}, map[string][][]string{"items": rows})
}

func auftrag(e *txntest.Env, material, quantity string) string {
	e.T.Helper()
	d := e.Start("CO01").Do("SAVE", fields{"material": material, "quantity": quantity}, nil).WantOK("CO01")
	return strings.Fields(d.Msg("S"))[1]
}

func setze(d *txntest.Dialog, args ...any) map[string][][]string {
	t := d.Table("components")
	rows := [][]string{}
	for _, r := range t.Rows {
		rows = append(rows, slices.Clone(r))
	}
	col := slices.IndexFunc(t.Columns, func(c txn.Column) bool { return c.Field == "quantity" })
	for i := 0; i < len(args); i += 2 {
		rows[args[i].(int)][col] = args[i+1].(string)
	}
	return map[string][][]string{"components": rows}
}

func rueck(e *txntest.Env, number string) *txntest.Dialog {
	e.T.Helper()
	return e.Start("CO11N").Do("ENTER", fields{"order_number": number}, nil).WantOK("CO11N")
}

func TestStueckliste(t *testing.T) {
	e := newEnv(t)
	stueckliste(e, "CS01", "PLATTE", "1", zeile("HOLZ", "5")).WantOK("Platte")
	stueckliste(e, "CS01", "TISCH", "1", zeile("PLATTE", "1"), zeile("BEIN", "4")).WantOK("Tisch")
	e.Start("CS01").Do("ENTER", fields{"material": "TISCH"}, nil).WantError("schon eine Stückliste", "doppelt")
	e.Start("CS01").Do("ENTER", fields{"material": "SVC"}, nil).WantError("Dienstleistung", "Dienstleistung als Kopf")

	stueckliste(e, "CS01", "HOLZ", "1", zeile("HOLZ", "1")).WantError("eigene Komponente", "direkt")
	stueckliste(e, "CS01", "HOLZ", "1", zeile("TISCH", "1")).WantError("Kreis", "über zwei Ebenen")
	// Auch eine erst künftig gültige Komponente schließt den Kreis.
	stueckliste(e, "CS01", "HOLZ", "1", zeile("TISCH", "1", "", "20900101")).WantError("Kreis", "künftig")
	want(e, "Stückliste von HOLZ", e.Scalar(`SELECT count(*) FROM bom b JOIN material m ON m.id = b.material_id WHERE m.number = 'HOLZ'`), "0")

	for _, tc := range []struct {
		part string
		base string
		row  []string
	}{
		{"größer als 0", "1", zeile("HOLZ", "")}, {"größer als 0", "0", zeile("HOLZ", "1")}, {"100 %", "1", zeile("HOLZ", "1", "100,01")},
		{"nicht vorhanden", "1", zeile("X", "1")}, {"keinen Bestand", "1", zeile("SVC", "1")}, {"Gültig bis", "1", zeile("HOLZ", "1", "", "20270201", "20270101")},
	} {
		stueckliste(e, "CS01", "BEIN", tc.base, tc.row).WantError(tc.part, tc.part)
	}
	stueckliste(e, "CS02", "TISCH", "1", zeile("PLATTE", "2")).WantOK("CS02")
	want(e, "Audit", e.Scalar(`SELECT string_agg(action, ',' ORDER BY id) FROM audit_log WHERE obj_type = 'bom'`), "create,create,update")
	d := e.Start("CS03").Do("ENTER", fields{"material": "TISCH"}, nil).WantOK("CS03")
	if d.Table("items").Editable || len(d.Table("items").Rows) != 1 {
		t.Errorf("CS03: %+v", d.Table("items"))
	}
}

func TestZyklusGleichzeitig(t *testing.T) {
	e := newEnv(t)
	a := e.Start("CS01").Do("ENTER", fields{"material": "TISCH"}, nil).WantOK("A")
	b := e.Start("CS01").Do("ENTER", fields{"material": "PLATTE"}, nil).WantOK("B")
	var wg sync.WaitGroup
	wg.Go(func() { a.Do("SAVE", nil, map[string][][]string{"items": {zeile("PLATTE", "1")}}) })
	wg.Go(func() { b.Do("SAVE", nil, map[string][][]string{"items": {zeile("TISCH", "1")}}) })
	wg.Wait()
	want(e, "Stücklisten", e.Scalar(`SELECT count(*) FROM bom`), "1")
}

func TestFertigung(t *testing.T) {
	e := newEnv(t)
	kaufe(e, "HOLZ", "100", "2")
	kaufe(e, "BEIN", "50", "1,50")
	stueckliste(e, "CS01", "TISCH", "10", zeile("HOLZ", "50", "10"), zeile("BEIN", "40"), zeile("PLATTE", "1", "", "20200101", "20201231")).WantOK("CS01")

	d := e.Start("CO01").Do("ENTER", fields{"material": "TISCH", "quantity": "20"}, nil).WantOK("prüfen")
	// 50·20/10·1,1 = 110; abgelaufene Komponenten fehlen
	if r := d.Table("components").Rows; len(r) != 2 || r[0][3] != "110,000" || r[0][8] != "10,000" || r[1][3] != "80,000" || d.Msg("W") == "" {
		t.Errorf("Bedarf: %q", r)
	}
	number := auftrag(e, "TISCH", "10") // HOLZ 55, BEIN 40
	stueckliste(e, "CS02", "TISCH", "1", zeile("HOLZ", "99")).WantOK("spätere Änderung")
	want(e, "Kopie der Stückliste", e.Scalar(`SELECT string_agg(quantity::text, ' ' ORDER BY pos) FROM production_component`), "55.000 40.000")
	row := e.Start("MMBE").Do("ENTER", fields{"search": "HOLZ"}, nil).Table("stock").Rows[0]
	if !slices.Contains(row, "55,000") {
		t.Errorf("MMBE ohne Reservierung: %q", row)
	}

	// Teilrückmeldung: Der Vorschlag folgt der Gutmenge.
	d = rueck(e, number)
	d.Do("ENTER", fields{"yield": "4"}, nil).WantOK("vier")
	if r := d.Table("components").Rows; r[0][5] != "22,000" || r[1][5] != "16,000" {
		t.Errorf("Vorschlag: %q", r)
	}
	d.Do("SAVE", nil, nil).WantOK("buchen")
	want(e, "HOLZ", stock(e, "HOLZ"), "78.000/156.00")
	want(e, "TISCH", stock(e, "TISCH"), "4.000/68.00") // 44 + 24
	want(e, "Fertigung in Arbeit", saldo(e, "1320"), "0.00")

	d.Do("SAVE", fields{"yield": "6,001"}, nil).WantError("höher als die offene Menge", "Überlieferung")
	d.Do("SAVE", fields{"yield": "6"}, setze(d, 1, "35")).WantError("Bestand reicht nicht", "Fehlbestand")
	want(e, "nichts gebucht", stock(e, "HOLZ"), "78.000/156.00")
	d.Do("SAVE", fields{"yield": "6"}, setze(d, 1, "25")).WantOK("Rest mit Mehrverbrauch")
	want(e, "TISCH fertig", stock(e, "TISCH"), "10.000/171.50") // + 66 + 37,50

	c := e.Start("CO02").Do("ENTER", fields{"order_number": number}, nil).WantOK("CO02")
	c.Do("REVOKE", nil, nil).WantError("Rückmeldungen", "Storno mit Rückmeldungen")

	// Storno der zweiten Rückmeldung.
	d = rueck(e, number)
	d.Pick("confirmations", 1).WantOK("wählen").Do("SAVE", nil, nil).WantOK("Storno")
	want(e, "HOLZ zurück", stock(e, "HOLZ"), "78.000/156.00")
	want(e, "TISCH zurück", stock(e, "TISCH"), "4.000/68.00")
	d.Pick("confirmations", 1).WantError("bereits durch", "zweimal stornieren")
	want(e, "offen", d.Field("open"), "6,000")

	c = e.Start("CO02").Do("ENTER", fields{"order_number": number}, nil).Do("CLOSE", nil, nil).WantOK("abschließen")
	want(e, "Status", c.Field("status"), "Abgeschlossen")
	d = rueck(e, number)
	d.Pick("confirmations", 0).Do("SAVE", nil, nil).WantError("CO02", "Storno bei abgeschlossenem Auftrag")
	c.Do("REOPEN", nil, nil).WantOK("öffnen")
	d.Do("SAVE", nil, nil).WantOK("Storno nach dem Öffnen")
	want(e, "TISCH leer", stock(e, "TISCH"), "0.000/0.00")
	c.Do("BACK", nil, nil).Do("ENTER", fields{"order_number": number}, nil).Do("REVOKE", nil, nil).WantOK("Auftrag stornieren")

	want(e, "Summe aller Konten", e.Scalar(`SELECT sum(CASE side WHEN 'DEBIT' THEN amount ELSE -amount END)::numeric(17,2) FROM gl_item`), "0.00")
	want(e, "Bestandskonto", saldo(e, "1310"), e.Scalar(`SELECT sum(value)::numeric(17,2) FROM stock`))
	want(e, "Fertigung in Arbeit", saldo(e, "1320"), "0.00")

	list := e.Start("MB51").Do("EXECUTE", nil, nil).WantOK("MB51")
	kinds := map[string]int{}
	for _, tab := range list.S.Tables {
		for _, r := range tab.Rows {
			for _, v := range r {
				kinds[v]++
			}
		}
	}
	if kinds["Komponentenentnahme"] != 8 || kinds["Fertigungszugang"] != 4 {
		t.Errorf("MB51: %v", kinds)
	}
	f := e.Start("CO03").Do("ENTER", fields{"order_number": number}, nil).WantOK("CO03").Do("FLOW", nil, nil).WantOK("Belegfluss")
	if n := len(f.Table(txn.FlowTable).Rows); n != 17 { // Auftrag, 8 Bewegungen, 8 Buchungen
		t.Errorf("Belegfluss: %d Belege", n)
	}
	f.Pick(txn.FlowTable, 1).WantOK("Bewegung öffnen")
}

// Mengen in Stücklisten und Preise gelten in der Basismengeneinheit: Ein Wechsel würde aus
// 5 KG stillschweigend 5 ST machen.
func TestEinheitMitStuecklisteOderPreis(t *testing.T) {
	e := newEnv(t)
	stueckliste(e, "CS01", "PLATTE", "1", zeile("HOLZ", "5")).WantOK("CS01")
	e.Start("ME11").Do("ENTER", fields{"material": "BEIN", "currency": "EUR"}, nil).WantOK("ME11").
		Do("SAVE", nil, map[string][][]string{"conditions": {{"20200101", "", "", "1"}}}).WantOK("Preis")
	change := func(material, field, value string) *txntest.Dialog {
		return e.Start("MM02").Do("ENTER", fields{"number": material}, nil).WantOK("MM02").Do("SAVE", fields{field: value}, nil)
	}
	for _, material := range []string{"HOLZ", "PLATTE", "BEIN"} {
		change(material, "base_unit", "M").WantError("Stücklisten", material)
		change(material, "type", "SERVICE").WantError("Stücklisten", material)
		change(material, "description", "neu").WantOK(material)
	}
	change("TISCH", "base_unit", "M").WantOK("ohne Verwendung")
	auftrag(e, "PLATTE", "1")
	stueckliste(e, "CS02", "PLATTE", "1", zeile("TISCH", "1")).WantOK("HOLZ aus der Stückliste nehmen")
	change("HOLZ", "base_unit", "M").WantError("Fertigungsaufträgen", "Komponente eines offenen Auftrags")
}

// Zwei Rückmeldungen auf denselben Stand: Nur eine gilt.
func TestRueckmeldungGleichzeitig(t *testing.T) {
	e := newEnv(t)
	kaufe(e, "HOLZ", "10", "1")
	stueckliste(e, "CS01", "TISCH", "1", zeile("HOLZ", "1")).WantOK("CS01")
	number := auftrag(e, "TISCH", "8")
	dialogs := []*txntest.Dialog{rueck(e, number), rueck(e, number), rueck(e, number)}
	var wg sync.WaitGroup
	for _, d := range dialogs {
		wg.Go(func() { d.Do("SAVE", fields{"yield": "8"}, nil) })
	}
	wg.Wait()
	want(e, "Rückmeldungen", e.Scalar(`SELECT count(*) FROM production_confirmation`), "1")
	want(e, "Bestand", stock(e, "HOLZ")+" "+stock(e, "TISCH"), "2.000/2.00 8.000/8.00")
}

func TestRechteUndMandant(t *testing.T) {
	e := newEnv(t)
	stueckliste(e, "CS01", "TISCH", "1", zeile("HOLZ", "1")).WantOK("CS01")
	number := auftrag(e, "TISCH", "1")
	user := e.AddUser("lager")
	for _, code := range []string{"CS01", "CS02", "CS03", "CO01", "CO02", "CO03", "CO11N", "VK11", "ME11", "ZRET", "ZIMPORT"} {
		if _, err := e.Reg.Start(context.Background(), e.Pool, nil, e.Tenant, user, code); err == nil {
			t.Errorf("%s ohne Recht gestartet", code)
		}
	}
	// Andere Mandanten sehen nichts davon.
	if err := e.Pool.WithTenant(context.Background(), uuid.New(), func(tx pgx.Tx) error {
		for _, table := range []string{"bom", "bom_item", "production_order", "production_component", "production_confirmation", "price_condition"} {
			var n int
			if err := tx.QueryRow(context.Background(), `SELECT count(*) FROM `+table).Scan(&n); err != nil {
				return err
			}
			if n != 0 {
				t.Errorf("%s: %d Zeilen im fremden Mandanten sichtbar", table, n)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	e.Start("CO03").Do("ENTER", fields{"order_number": number}, nil).WantOK("eigener Mandant")
}
