package material_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/modules/material"
	"github.com/talvix/server/internal/txn"
	"github.com/talvix/server/internal/txn/txntest"
)

func newEnv(t *testing.T) *txntest.Env {
	r := txn.NewRegistry()
	master.Register(r)
	material.Register(r)
	return txntest.New(t, r)
}

type fields = map[string]string

func anlegen(e *txntest.Env, f fields) *txntest.Dialog {
	e.T.Helper()
	return e.Start("MM01").Do("SAVE", f, nil).WantOK("anlegen")
}

func exec(e *txntest.Env, sql string, args ...any) {
	e.T.Helper()
	e.Tx(func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, sql, args...)
		return err
	})
}

func want(t *testing.T, what, got, expected string) {
	t.Helper()
	if got != expected {
		t.Errorf("%s: %q, erwartet %q", what, got, expected)
	}
}

func TestAnlegen(t *testing.T) {
	e := newEnv(t)
	d := e.Start("MM01")
	d.Do("SAVE", fields{"number": "ab-1_x./", "description": " Schraube ", "type": "TRADE", "material_group": "NORM", "base_unit": "KG",
		"price": "1.234,50", "currency": "CHF", "net_weight": "0,125", "weight_unit": "G", "note": "Zeile 1\nZeile 2"}, nil).WantOK("sichern")
	want(t, "Meldung", d.Msg("S"), "Material AB-1_X./ wurde angelegt")
	want(t, "leere Maske", d.Field("number")+d.Field("description")+d.Field("note"), "")
	want(t, "Datenbank", e.Scalar(`SELECT concat_ws('|', description, type, material_group, base_unit, price, currency, net_weight, weight_unit, note, blocked, version, created_by)
		FROM material WHERE number = 'AB-1_X./'`), "Schraube|TRADE|NORM|KG|1234.50|CHF|0.125|G|Zeile 1\nZeile 2|f|1|"+e.User.String())
	want(t, "Audit", e.Scalar(`SELECT concat_ws('|', action, obj_id, actor, new_value->>'price', jsonb_typeof(old_value)) FROM audit_log WHERE obj_type = 'material'`),
		"create|AB-1_X./|"+e.User.String()+"|1234.50|null")

	d.Do("SAVE", fields{"number": "AB-1_x./", "description": "Doppelt"}, nil).WantError("bereits vorhanden", "Dublette")
	want(t, "Fehlerfeld", d.S.Messages[0].Field, "number")
	want(t, "Eingabe bleibt", d.Field("description"), "Doppelt")
}

func TestAnlegenPrueftEingaben(t *testing.T) {
	e := newEnv(t)
	d := e.Start("MM01")
	for _, tc := range []struct{ field, value, msg string }{
		{"description", " ", "Pflicht"},
		{"description", strings.Repeat("x", 81), "höchstens 80"},
		{"number", "A B", "Materialnummer"},
		{"number", "ÄB", "Materialnummer"},
		{"number", strings.Repeat("9", 19), "höchstens 18"},
		{"type", "ROH", "aus der Liste"},
		{"material_group", strings.Repeat("g", 21), "höchstens 20"},
		{"base_unit", "", "aus der Liste"},
		{"price", "-1", "gültige Zahl"},
		{"price", "abc", "Preis: „abc“ ist keine gültige Zahl"},
		{"price", "1,234", "Nachkommastellen"},
		{"net_weight", "2 kg", "Nettogewicht: „2 kg“ ist keine gültige Zahl"},
		{"currency", "XXX", "aus der Liste"},
		{"net_weight", "1,2345", "Nachkommastellen"},
		{"weight_unit", "L", "aus der Liste"},
	} {
		f := fields{"number": "", "description": "Test", "type": "RAW", "material_group": "", "base_unit": "ST", "price": "1",
			"currency": "EUR", "net_weight": "", "weight_unit": "KG"}
		f[tc.field] = tc.value
		d.Do("SAVE", f, nil).WantError(tc.msg, tc.field)
		want(t, "Fehlerfeld", d.S.Messages[0].Field, tc.field)
	}
	want(t, "nichts gespeichert", e.Scalar(`SELECT count(*) FROM material`), "0")
}

func TestNummernkreisUeberspringtVergebene(t *testing.T) {
	e := newEnv(t)
	anlegen(e, fields{"number": "1000001", "description": "manuell"})
	anlegen(e, fields{"number": "1000002", "description": "manuell"})
	want(t, "automatisch", anlegen(e, fields{"description": "auto"}).Msg("S"), "Material 1000003 wurde angelegt")
	want(t, "danach", anlegen(e, fields{"description": "auto"}).Msg("S"), "Material 1000004 wurde angelegt")
}

func TestAendern(t *testing.T) {
	e := newEnv(t)
	anlegen(e, fields{"number": "M1", "description": "Alt", "price": "10"})
	d := e.Start("MM02")
	d.Do("ENTER", nil, nil).WantError("Materialnummer oder", "leerer Einstieg")
	d.Do("ENTER", fields{"number": "FEHLT"}, nil).WantError("nicht vorhanden", "unbekannt")
	d.Do("ENTER", fields{"number": "m1"}, nil).WantOK("öffnen")
	want(t, "Preis", d.Field("price"), "10,00")

	d.Do("SAVE", fields{"price": "10.0"}, nil).WantOK("unverändert")
	if !strings.Contains(d.Msg("I"), "keine Änderungen") {
		t.Errorf("Meldung: %q", d.Msg("I"))
	}
	want(t, "unverändert", e.Scalar(`SELECT version FROM material`)+e.Scalar(`SELECT count(*) FROM audit_log WHERE obj_type = 'material'`), "11")

	d.Do("SAVE", fields{"description": ""}, nil).WantError("Pflicht", "leere Bezeichnung")
	d.Do("SAVE", fields{"number": "M2", "description": "Neu", "price": "12,5"}, nil).WantOK("ändern")
	want(t, "Meldung", d.Msg("S"), "Material M1 wurde geändert")
	want(t, "Datenbank", e.Scalar(`SELECT concat_ws('|', number, description, price, version, changed_by) FROM material`), "M1|Neu|12.50|2|"+e.User.String())
	want(t, "Audit", e.Scalar(`SELECT concat_ws('|', old_value->>'description', new_value->>'description', old_value->>'price', new_value->>'price')
		FROM audit_log WHERE action = 'update' AND obj_type = 'material'`), "Alt|Neu|10.00|12.50")
	d.Do("SAVE", fields{"description": "Neuer"}, nil).WantOK("erneut ändern")
	want(t, "Version", e.Scalar(`SELECT version FROM material`), "3")
}

func TestSperrkennzeichen(t *testing.T) {
	e := newEnv(t)
	anlegen(e, fields{"number": "M1", "description": "Alt"})
	d := e.Start("MM02").Do("ENTER", fields{"number": "M1"}, nil)
	d.Do("UNBLOCK", nil, nil).WantError("nicht verfügbar", "entsperren ohne Sperre")
	d.Do("BLOCK", fields{"description": "Ungesichert"}, nil).WantOK("sperren")
	want(t, "Eingabe bleibt", d.Field("description"), "Ungesichert")
	if d.Msg("W") == "" {
		t.Error("Hinweis auf ungesicherte Änderungen fehlt")
	}
	want(t, "Datenbank", e.Scalar(`SELECT concat_ws('|', description, blocked, version) FROM material`), "Alt|t|2")
	want(t, "Audit", e.Scalar(`SELECT concat_ws('|', old_value->>'blocked', new_value->>'blocked') FROM audit_log WHERE action = 'block'`), "false|true")

	v, err := e.Start("MM03").Help("material_all", "m1")
	if err != nil || len(v) != 1 || v[0].Text != "Alt (gesperrt)" {
		t.Errorf("Wertehilfe: %v %v", v, err)
	}
	d.Do("SAVE", nil, nil).WantOK("sichern")
	d.Do("UNBLOCK", nil, nil).WantOK("entsperren")
	want(t, "kein Hinweis", d.Msg("W"), "")
	want(t, "Datenbank", e.Scalar(`SELECT concat_ws('|', description, blocked, version) FROM material`), "Ungesichert|f|4")
}

func TestKonflikte(t *testing.T) {
	e := newEnv(t)
	anlegen(e, fields{"number": "M1", "description": "Alt"})
	other := e.AddUser("zwei")
	e.Grant(other, "transaction", "MM02", "execute")
	e.Grant(other, "transaction", "MM03", "execute")

	a := e.Start("MM02").Do("ENTER", fields{"number": "M1"}, nil).WantOK("öffnen")
	b := e.StartAs(other, "MM02").Do("ENTER", fields{"number": "M1"}, nil).WantError("anderen Benutzer", "Objektsperre")
	e.StartAs(other, "MM03").Do("ENTER", fields{"number": "M1"}, nil).WantOK("Anzeige trotz Sperre")

	exec(e, `UPDATE material SET description = 'Fremd', version = version + 1`)
	a.Do("SAVE", fields{"description": "Meins"}, nil).WantError("inzwischen geändert", "Version")
	a.Do("BLOCK", nil, nil).WantError("inzwischen geändert", "Version beim Sperren")
	want(t, "fremder Stand bleibt", e.Scalar(`SELECT concat_ws('|', description, blocked) FROM material`), "Fremd|f")

	a.Do("BACK", nil, nil).WantOK("zurück")
	if a.Closed || a.S.ID != "MM02.1" {
		t.Errorf("Zurück führt nicht zum Einstieg: %s", a.S.ID)
	}
	want(t, "Sperren", e.Scalar(`SELECT count(*) FROM lock_object`), "0")
	b.Do("ENTER", fields{"number": "M1"}, nil).WantOK("nach Freigabe")
	want(t, "neuer Stand", b.Field("description"), "Fremd")
}

func TestAnzeigen(t *testing.T) {
	e := newEnv(t)
	anlegen(e, fields{"number": "M1", "description": "Teil"})
	exec(e, `UPDATE material SET changed_by = 'import'`)
	d := e.Start("MM03").Do("ENTER", fields{"number": "M1"}, nil).WantOK("öffnen")
	want(t, "angelegt von", d.Field("created_by"), "tester")
	want(t, "geändert von (nicht auflösbar)", d.Field("changed_by"), "import")
	if d.Field("created_at") == "" || d.Field("changed_at") == "" {
		t.Error("Zeitpunkte fehlen")
	}
	for _, f := range d.S.Fields {
		if !f.ReadOnly {
			t.Errorf("Feld %s ist änderbar", f.Name)
		}
	}
	for _, code := range []string{"SAVE", "BLOCK", "UNBLOCK"} {
		d.Do(code, fields{"description": "x"}, nil).WantError("nicht verfügbar", code)
	}
	want(t, "unverändert", e.Scalar(`SELECT concat_ws('|', description, version) FROM material`), "Teil|1")
	want(t, "keine Sperre", e.Scalar(`SELECT count(*) FROM lock_object`), "0")
}

func TestSucheUndAuswahl(t *testing.T) {
	e := newEnv(t)
	exec(e, `INSERT INTO material (tenant_id, number, description, type, base_unit, created_by, changed_by)
		SELECT $1, 'S' || lpad(n::text, 3, '0'), CASE n WHEN 7 THEN 'Rabatt 50%' ELSE 'Serie' END, 'RAW', 'ST', 'x', 'x' FROM generate_series(1, 101) n`, e.Tenant)
	d := e.Start("MM02")
	d.Do("SEARCH", nil, nil).WantOK("alle")
	if n := len(d.Table("hits").Rows); n != 100 || !strings.Contains(d.Msg("W"), "mehr als 100") {
		t.Errorf("%d Zeilen, Hinweis %q", n, d.Msg("W"))
	}
	d.Do("ENTER", fields{"search": "serie"}, nil).WantOK("genau 100")
	want(t, "Hinweis bei genau 100", d.Msg("W"), "")
	d.Do("ENTER", fields{"search": "50%"}, nil).WantOK("Sonderzeichen")
	if rows := d.Table("hits").Rows; len(rows) != 1 || rows[0][0] != "S007" {
		t.Fatalf("Treffer: %v", rows)
	}
	d.Pick("hits", 0).WantOK("auswählen")
	want(t, "geöffnet", d.Field("number"), "S007")
	d.Do("BACK", nil, nil).WantOK("zurück")
	want(t, "Suche bleibt", d.Field("search"), "50%")
	d.Do("ENTER", fields{"search": "gibtsnicht"}, nil).WantOK("ohne Treffer")
	want(t, "ohne Treffer", d.Msg("I"), "Keine Materialien gefunden")
}

func TestFremderMandant(t *testing.T) {
	a, b := newEnv(t), newEnv(t)
	anlegen(a, fields{"number": "GEHEIM", "description": "Mandant A"})
	d := b.Start("MM03")
	d.Do("ENTER", fields{"number": "GEHEIM"}, nil).WantError("nicht vorhanden", "fremdes Material")
	d.Do("SEARCH", fields{"number": "", "search": "GEHEIM"}, nil).WantOK("suchen")
	want(t, "Suche", d.Msg("I"), "Keine Materialien gefunden")
	if v, err := d.Help("material_all", "GEHEIM"); err != nil || len(v) != 0 {
		t.Errorf("Wertehilfe: %v %v", v, err)
	}
	anlegen(b, fields{"number": "GEHEIM", "description": "Mandant B"})
	want(t, "Mandant A unberührt", a.Scalar(`SELECT description FROM material WHERE number = 'GEHEIM' AND tenant_id = $1`, a.Tenant), "Mandant A")
}

func TestBarcode(t *testing.T) {
	e := newEnv(t)
	anlegen(e, fields{"number": "M1", "description": "Eins", "barcode": " 036000291452 "})
	want(t, "UPC als EAN-13", e.Scalar(`SELECT barcode FROM material`), "0036000291452")
	anlegen(e, fields{"number": "M2", "description": "Zwei"})
	anlegen(e, fields{"number": "M3", "description": "Drei"}) // leer darf mehrfach vorkommen

	d := e.Start("MM01")
	d.Do("SAVE", fields{"number": "M4", "description": "Vier", "barcode": "0036000291452"}, nil).WantError("gehört schon", "doppelt")
	want(t, "Fehlerfeld", d.S.Messages[0].Field, "barcode")
	d.Do("SAVE", fields{"barcode": "Größe"}, nil).WantError("ASCII", "Zeichen")
	d.Do("SAVE", fields{"barcode": "m2"}, nil).WantError("zugleich die Nummer von Material M2", "Nummer eines anderen Materials")
	d.Do("SAVE", fields{"number": "036000291452", "barcode": ""}, nil).WantError("zugleich die Nummer", "Nummer ist fremder Barcode")
	d.Do("SAVE", fields{"number": "M4", "barcode": "M4"}, nil).WantOK("eigene Nummer als Barcode")

	d = e.Start("MM02").Do("ENTER", fields{"number": "M2"}, nil)
	d.Do("SAVE", fields{"barcode": "0036000291452"}, nil).WantError("gehört schon", "doppelt ändern")
	d.Do("SAVE", fields{"barcode": "4006381333931"}, nil).WantOK("ändern")
	want(t, "Audit", e.Scalar(`SELECT new_value->>'barcode' FROM audit_log WHERE action = 'update' AND obj_type = 'material'`), "4006381333931")

	hits := e.Start("MM03").Do("ENTER", fields{"search": "036000291452"}, nil).Table("hits").Rows
	if len(hits) != 1 || hits[0][0] != "M1" {
		t.Errorf("Suche nach Barcode: %v", hits)
	}
}
