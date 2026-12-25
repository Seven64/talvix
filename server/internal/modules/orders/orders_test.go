package orders

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
	"github.com/talvix/server/internal/txn/txntest"
)

type (
	fields = map[string]string
	tables = map[string][][]string
)

func newEnv(t *testing.T) *txntest.Env {
	reg := txn.NewRegistry()
	master.Register(reg)
	Register(reg)
	e := txntest.New(t, reg)
	for _, role := range []string{master.Supplier, master.Customer} {
		exec(e, `INSERT INTO partner (tenant_id, role, number, name, currency, blocked, created_by) VALUES
			($1,$2,'P1','Alpha','EUR',false,'t'), ($1,$2,'P2','Beta','USD',false,'t'), ($1,$2,'P9','Gesperrt','EUR',true,'t')`, e.Tenant, role)
	}
	exec(e, `INSERT INTO material (tenant_id, number, description, type, base_unit, price, currency, blocked, created_by, changed_by) VALUES
		($1,'M1','Schraube','TRADE','ST',2.50,'EUR',false,'t','t'), ($1,'M2','Import','TRADE','KG',4,'USD',false,'t','t'),
		($1,'M9','Alt','TRADE','ST',1,'EUR',true,'t','t')`, e.Tenant)
	return e
}

func exec(e *txntest.Env, sql string, args ...any) {
	e.T.Helper()
	e.Tx(func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, sql, args...)
		return err
	})
}

// both führt den Test für beide Belegarten aus.
func both(t *testing.T, fn func(t *testing.T, e *txntest.Env, k *kind)) {
	for _, k := range []*kind{&purchaseOrder, &salesOrder} {
		t.Run(k.name, func(t *testing.T) { fn(t, newEnv(t), k) })
	}
}

// Spalten: pos, material, Bezeichnung, Menge, Einheit, Preis, Wert, Lieferdatum
func row(pos, mat, desc, qty, unit, price, delivery string) []string {
	return []string{pos, mat, desc, qty, unit, price, "999999", delivery} // Wert vom Client ist immer falsch
}

func items(rows ...[]string) tables { return tables{"items": rows} }

func head(extra fields) fields {
	f := fields{"partner": "P1", "order_date": "20270110"}
	for k, v := range extra {
		f[k] = v
	}
	return f
}

// newDoc legt einen Beleg mit den Positionen 10 (M1) und 20 (Freitext) an.
func newDoc(e *txntest.Env, k *kind) string {
	e.T.Helper()
	d := e.Start(k.codes[create]).Do("SAVE", head(fields{"note": "alt", "reference": "REF-1"}), items(
		row("", "m1", "", "3", "", "", ""), row("", "", "Montage", "1,5", "H", "80", "20270201"))).WantOK("anlegen")
	number := strings.Fields(d.Msg("S"))[1]
	return number
}

func openDoc(e *txntest.Env, code, number string) *txntest.Dialog {
	e.T.Helper()
	return e.Start(code).Do("ENTER", fields{"number": number}, nil).WantOK("öffnen")
}

func itemState(e *txntest.Env, k *kind) string {
	e.T.Helper()
	return e.Scalar(`SELECT string_agg(concat_ws('|', pos, description, quantity, unit, price, amount, delivery_date), ';' ORDER BY pos)
		FROM ` + k.itemTable)
}

func want(t *testing.T, what, got, expected string) {
	t.Helper()
	if got != expected {
		t.Errorf("%s:\n bekam    %q\n erwartet %q", what, got, expected)
	}
}

func TestAnlegen(t *testing.T) {
	both(t, func(t *testing.T, e *txntest.Env, k *kind) {
		d := e.Start(k.codes[create])
		if len(d.Table("items").Rows) != blankRows || d.Field("order_date") == "" || d.Field("currency") != "" {
			t.Fatalf("Startmaske: %+v", d.S)
		}
		// ENTER ergänzt und rechnet, speichert aber nicht.
		d.Do("ENTER", head(nil), items(row("", "m1", "", "3", "", "", ""), row("77", "", "Montage", "1,5", "H", "80", "01.02.2027"))).WantOK("enter")
		want(t, "ergänzte Zeile", strings.Join(d.Table("items").Rows[0], "|"), "10|M1|Schraube|3,000|ST|2,50|7,50|20270110|||Materialpreis")
		want(t, "Freitextzeile", strings.Join(d.Table("items").Rows[1], "|"), "20||Montage|1,500|H|80,00|120,00|20270201|||Manuell")
		want(t, "Kopf", d.Field("total")+d.Field("currency")+d.Field("partner_name"), "127,50EURAlpha")
		want(t, "Belege nach ENTER", e.Scalar(`SELECT count(*) FROM `+k.table), "0")

		d.Do("SAVE", fields{"note": "N", "reference": "REF-1"}, items(d.Table("items").Rows...)).WantOK("sichern")
		number := fmt.Sprint(k.firstNumber)
		if !strings.Contains(d.Msg("S"), number) || d.Field("partner") != "" || d.Table("items").Rows[0][1] != "" {
			t.Errorf("nach dem Sichern: %q %q", d.Msg("S"), d.Field("partner"))
		}
		want(t, "Kopfstand", e.Scalar(`SELECT concat_ws('|', number, order_date, currency, note, status, total, version) FROM `+k.table),
			number+"|2027-01-10|EUR|N|OPEN|127.50|1")
		want(t, "Positionsstand", itemState(e, k), "10|Schraube|3.000|ST|2.50|7.50|2027-01-10;20|Montage|1.500|H|80.00|120.00|2027-02-01")
		if k.refCol != "" {
			want(t, "Kundenreferenz", e.Scalar(`SELECT customer_reference FROM sales_order`), "REF-1")
		}
		want(t, "Audit", e.Scalar(`SELECT concat_ws('|', obj_id, new_value->>'total', jsonb_array_length(new_value->'items'))
			FROM audit_log WHERE action = 'create' AND obj_type = $1`, k.table), number+"|127.50|2")
		want(t, "zweite Nummer", newDoc(e, k), fmt.Sprint(k.firstNumber+1))
	})
}

func TestPflichtUndUngueltigeWerte(t *testing.T) {
	both(t, func(t *testing.T, e *txntest.Env, k *kind) {
		ok := row("", "", "Text", "1", "ST", "1", "")
		big := row("", "", "Groß", "9999999999", "ST", "90", "")
		cases := []struct {
			name, want string
			head       fields
			rows       [][]string
		}{
			{"Partner fehlt", "ist Pflicht", fields{"partner": ""}, [][]string{ok}},
			{"Partner unbekannt", "nicht vorhanden", fields{"partner": "X"}, [][]string{ok}},
			{"Partner gesperrt", "gesperrt", fields{"partner": "P9"}, [][]string{ok}},
			{"Datum fehlt", "Belegdatum ist Pflicht", fields{"order_date": ""}, [][]string{ok}},
			{"Datum ungültig", "Belegdatum", fields{"order_date": "20270230"}, [][]string{ok}},
			{"Währung ungültig", "Währung", fields{"currency": "XXX"}, [][]string{ok}},
			{"keine Position", "mindestens eine Position", nil, [][]string{make([]string, 8)}},
			{"Menge fehlt", "Zeile 2 (B): Menge ist Pflicht", nil, [][]string{ok, row("", "", "B", "", "ST", "1", "")}},
			{"nach Leerzeile", "Zeile 3 (B): Menge ist Pflicht", nil, [][]string{ok, make([]string, 8), row("", "", "B", "", "ST", "1", "")}},
			{"Menge 0", "größer als 0", nil, [][]string{row("", "", "B", "0", "ST", "1", "")}},
			{"Menge negativ", "keine gültige Zahl", nil, [][]string{row("", "", "B", "-1", "ST", "1", "")}},
			{"Menge zu genau", "höchstens 3", nil, [][]string{row("", "", "B", "1,2345", "ST", "1", "")}},
			{"Preis zu genau", "höchstens 2", nil, [][]string{row("", "", "B", "1", "ST", "1,234", "")}},
			{"Bezeichnung fehlt", "Zeile 1: Bezeichnung ist Pflicht", nil, [][]string{row("", "", "", "1", "ST", "1", "")}},
			{"Einheit fehlt", "Einheit ist Pflicht", nil, [][]string{row("", "", "B", "1", "", "1", "")}},
			{"Einheit unbekannt", "Einheit", nil, [][]string{row("", "", "B", "1", "XX", "1", "")}},
			{"Material unbekannt", "Zeile 1 (NIX): Material NIX ist nicht vorhanden", nil, [][]string{row("", "NIX", "", "1", "", "", "")}},
			{"Material gesperrt", "gesperrt", nil, [][]string{row("", "M9", "", "1", "", "", "")}},
			{"Lieferdatum zu früh", "vor dem Belegdatum", nil, [][]string{row("", "", "B", "1", "ST", "1", "20270109")}},
			{"Fremdwährung ohne Preis", "Bitte Preis eintragen", nil, [][]string{row("", "M2", "", "1", "", "", "")}},
			{"Summe zu groß", "Gesamtwert ist zu groß", nil, [][]string{big, big}},
		}
		for _, c := range cases {
			d := e.Start(k.codes[create]).Do("SAVE", head(c.head), items(c.rows...))
			d.WantError(c.want, c.name)
			want(t, c.name+": Eingabe bleibt", d.Table("items").Rows[0][2], c.rows[0][2])
		}
		want(t, "gespeicherte Belege", e.Scalar(`SELECT count(*) FROM `+k.table), "0")
	})
}

func TestNurZahlen(t *testing.T) {
	both(t, func(t *testing.T, e *txntest.Env, k *kind) {
		for _, ok := range []string{"ENTER", "SAVE"} {
			e.Start(k.codes[create]).Do(ok, head(nil), items(row("", "", "B", "abc", "ST", "1", ""))).
				WantError("Zeile 1, Menge: „abc“ ist keine gültige Zahl", "Menge")
			e.Start(k.codes[create]).Do(ok, head(nil), items(row("", "", "B", "1", "ST", "1x", ""))).
				WantError("Zeile 1, Preis: „1x“ ist keine gültige Zahl", "Preis")
		}
		e.Start(k.codes[display]).Do("ENTER", fields{"number": "45A"}, nil).WantError(k.name+": nur Ziffern erlaubt", "Belegnummer")
	})
}

func TestWaehrung(t *testing.T) {
	both(t, func(t *testing.T, e *txntest.Env, k *kind) {
		priced := items(row("", "", "B", "1", "ST", "5", ""))
		d := e.Start(k.codes[create]).Do("ENTER", head(fields{"partner": "P2"}), items(row("", "M1", "", "1", "", "", ""))).WantOK("enter")
		want(t, "Vorgabe vom Partner", d.Field("currency"), "USD")
		if d.Table("items").Rows[0][5] != "" || !strings.Contains(d.Msg("W"), "Materialpreis") {
			t.Errorf("abweichende Währung: %v %q", d.Table("items").Rows[0], d.Msg("W"))
		}
		// Selbst gewählte Währung bleibt.
		d.Do("ENTER", fields{"currency": "CHF"}, priced).Do("ENTER", fields{"partner": "P1", "currency": "CHF"}, priced).WantOK("eigene Währung")
		want(t, "eigene Währung", d.Field("currency"), "CHF")

		// Automatische Umstellung bei erfassten Preisen speichert nicht sofort.
		d = e.Start(k.codes[create]).Do("ENTER", head(nil), priced).WantOK("enter")
		d.Do("SAVE", fields{"partner": "P2", "currency": "EUR"}, priced).WantOK("umgestellt")
		if d.Field("currency") != "USD" || !strings.Contains(d.Msg("W"), "Noch nicht gesichert") {
			t.Errorf("Umstellung: %q %q", d.Field("currency"), d.Msg("W"))
		}
		want(t, "Belege", e.Scalar(`SELECT count(*) FROM `+k.table), "0")
		d.Do("SAVE", nil, priced).WantOK("bestätigt")
		want(t, "Währung im Beleg", e.Scalar(`SELECT currency FROM `+k.table), "USD")
	})
}

func TestPartnerAnlegen(t *testing.T) {
	both(t, func(t *testing.T, e *txntest.Env, k *kind) {
		d := e.Start(k.codes[create])
		// Auch noch unvollständige oder ungültige Eingaben bleiben erhalten; Nichtzahlen lehnt schon die Laufzeit ab.
		f, rows := fields{"order_date": "20270110", "note": "N"}, items(row("", "M1", "eigen", "", "ST", "1", "abc"))
		check := func(when string) {
			t.Helper()
			want(t, when, d.Field("note")+"|"+d.Field("order_date")+"|"+d.Table("items").Rows[0][2]+"|"+d.Table("items").Rows[0][7], "N|20270110|eigen|abc")
		}
		d.Do(okPartner, f, rows).WantOK("öffnen").Do("BACK", nil, nil)
		check("nach Zurück")
		d.Do(okPartner, f, rows).Do("SAVE", fields{"name": ""}, nil).WantError("Name ist Pflicht", "leerer Name")
		d.Do("ENTER", fields{"name": "Neu GmbH"}, nil).WantOK("enter")
		want(t, "Partnername nach ENTER", d.Field("name"), "Neu GmbH")
		d.Do("SAVE", fields{"name": "Neu GmbH", "currency": "CHF"}, nil).WantOK("Partner sichern")
		check("nach dem Sichern")
		want(t, "Partner im Beleg", d.Field("partner_name")+d.Field("currency"), "Neu GmbHCHF")
		want(t, "Partner in der Datenbank", e.Scalar(`SELECT role FROM partner WHERE number = $1`, d.Field("partner")), k.role)
		d.Do("SAVE", nil, items(row("", "", "B", "1", "ST", "1", ""))).WantOK("Beleg sichern")
	})
}

func TestAendern(t *testing.T) {
	both(t, func(t *testing.T, e *txntest.Env, k *kind) {
		number := newDoc(e, k)
		d := openDoc(e, k.codes[change], number)
		rows := d.Table("items").Rows
		exec(e, `UPDATE material SET blocked = true WHERE number = 'M1'`)
		exec(e, `UPDATE partner SET blocked = true WHERE number = 'P1'`)

		// Position 20 entfernen, neue anlegen; Partner vom Client wird ignoriert.
		rows[0][3] = "4"
		d.Do("SAVE", fields{"note": "neu", "partner": "P2"}, items(rows[0], row("", "", "Zusatz", "2", "ST", "1", ""))).WantOK("ändern")
		want(t, "Positionen", itemState(e, k), "10|Schraube|4.000|ST|2.50|10.00|2027-01-10;30|Zusatz|2.000|ST|1.00|2.00|2027-01-10")
		want(t, "Kopf", e.Scalar(`SELECT concat_ws('|', p.number, o.note, o.total, o.version) FROM `+k.table+` o JOIN partner p ON p.id = o.`+k.partnerCol), "P1|neu|12.00|2")
		want(t, "Audit", e.Scalar(`SELECT concat_ws('|', old_value->>'note', new_value->>'note', old_value->'items'->1->>'pos', new_value->'items'->1->>'pos')
			FROM audit_log WHERE action = 'update' AND obj_type = $1 AND obj_id = $2`, k.table, number), "alt|neu|20|30")

		rows = d.Table("items").Rows
		d.Do("SAVE", nil, items(rows[0], row("", "M1", "", "1", "", "", ""))).WantError("Material M1 ist gesperrt", "neue Position mit gesperrtem Material")
		d.Do("SAVE", nil, items(rows[1], append([]string{"30", "M1"}, rows[1][2:]...))).WantError("doppelt", "doppelte Position")
		d.Do("SAVE", nil, items(row("30", "M1", "", "1", "", "", ""))).WantError("gesperrt", "Materialwechsel auf gesperrtes Material")
		d.Do("SAVE", nil, items(row("99", "", "B", "1", "ST", "1", ""))).WantError("nicht vorhanden", "fremde Position")
		d.Do("SAVE", nil, items()).WantError("mindestens eine Position", "alle Positionen entfernt")
		d.Do("ENTER", fields{"currency": "CHF"}, items(rows...)).WantOK("Währung ändern")
		if !strings.Contains(d.Msg("W"), "nicht umgerechnet") {
			t.Errorf("Hinweis zur Währung fehlt: %q", d.Msg("W"))
		}
		want(t, "Version nach Fehlern", e.Scalar(`SELECT version FROM `+k.table), "2")
	})
}

func TestSperreUndVersion(t *testing.T) {
	both(t, func(t *testing.T, e *txntest.Env, k *kind) {
		number := newDoc(e, k)
		d := openDoc(e, k.codes[change], number)
		other := e.AddUser("zwei")
		e.Grant(other, "transaction", k.codes[change], "execute")
		z := e.StartAs(other, k.codes[change]).Do("ENTER", fields{"number": number}, nil)
		z.WantError("anderen Benutzer", "gesperrt")

		d.Do("BACK", nil, nil).WantOK("zurück")
		if d.Closed || d.S.ID != k.screen+".ENTRY" {
			t.Fatalf("Zurück führt nicht zum Einstieg: %s", d.S.ID)
		}
		want(t, "Sperren nach Zurück", e.Scalar(`SELECT count(*) FROM lock_object`), "0")

		z.Do("ENTER", fields{"number": number}, nil).WantOK("nach Freigabe")
		exec(e, `UPDATE `+k.table+` SET version = version + 1`)
		z.Do("SAVE", fields{"note": "x"}, items(z.Table("items").Rows...)).WantError("inzwischen geändert", "veraltete Version")
		z.Do(okCancel, nil, nil).Do(okCancelYes, nil, nil).WantError("inzwischen geändert", "Storno mit veralteter Version")
		want(t, "Notiz unverändert", e.Scalar(`SELECT note||status FROM `+k.table), "altOPEN")
	})
}

func TestStornieren(t *testing.T) {
	both(t, func(t *testing.T, e *txntest.Env, k *kind) {
		number := newDoc(e, k)
		d := openDoc(e, k.codes[change], number)
		d.Do(okCancelYes, nil, nil).WantError("nicht verfügbar", "Storno ohne Rückfrage")
		d.Do(okCancel, fields{"note": "ungesichert"}, items(d.Table("items").Rows...)).WantOK("Rückfrage")
		d.Do("ENTER", nil, nil)
		want(t, "Status nach Rückfrage", e.Scalar(`SELECT status FROM `+k.table), "OPEN")
		d.Do("BACK", nil, nil)
		want(t, "Eingabe nach Zurück", d.Field("note"), "ungesichert")

		d.Do(okCancel, nil, nil).Do(okCancelYes, nil, nil).WantOK("stornieren")
		want(t, "Status", e.Scalar(`SELECT concat_ws('|', status, version, note) FROM `+k.table), "CANCELLED|2|alt")
		want(t, "Sperren", e.Scalar(`SELECT count(*) FROM lock_object`), "0")
		want(t, "Audit", e.Scalar(`SELECT concat_ws('|', old_value->>'status', new_value->>'status') FROM audit_log WHERE action = 'cancel' AND obj_id = $1`, number), "OPEN|CANCELLED")
		d.Do("SAVE", nil, nil).WantError("nicht verfügbar", "Sichern nach Storno")

		d = openDoc(e, k.codes[change], number)
		if !strings.Contains(d.Msg("I"), "storniert") || d.Table("items").Editable || d.Field("status") != "Storniert" {
			t.Errorf("stornierter Beleg ist änderbar: %+v", d.S)
		}
		d.Do("SAVE", nil, nil).WantError("nicht verfügbar", "stornierten Beleg sichern")
	})
}

func TestAnzeigenUndSuchen(t *testing.T) {
	both(t, func(t *testing.T, e *txntest.Env, k *kind) {
		first, second := newDoc(e, k), newDoc(e, k)
		d := e.Start(k.codes[display])
		if r := d.Table("hits").Rows; len(r) != 2 || r[0][0] != second {
			t.Fatalf("Trefferliste: %v", r)
		}
		d.Do("ENTER", fields{"number": "0815"}, nil).WantError("nicht vorhanden", "unbekannte Nummer")
		d.Do("ENTER", fields{"number": "", "search": "%"}, nil).WantOK("Suche")
		want(t, "Platzhalter wird maskiert", d.Msg("I"), "Keine Treffer")
		for _, q := range []string{"alph", "P1"} {
			if d.Do("ENTER", fields{"search": q}, nil); len(d.Table("hits").Rows) != 2 {
				t.Errorf("Suche %q: %v", q, d.Table("hits").Rows)
			}
		}
		d.Pick("hits", 1).WantOK("Zeile öffnen")
		want(t, "geöffneter Beleg", d.Field("number")+"|"+d.Field("total"), first+"|127,50")
		for _, f := range d.S.Fields {
			if !f.ReadOnly {
				t.Errorf("Feld %s ist änderbar", f.Name)
			}
		}
		for _, code := range []string{"SAVE", okCancel, okPartner} {
			d.Do(code, nil, nil).WantError("nicht verfügbar", code)
		}
		want(t, "Sperren durch Anzeige", e.Scalar(`SELECT count(*) FROM lock_object`), "0")
		d.Do("BACK", nil, nil)
		want(t, "Suche bleibt", d.Field("search"), "P1")

		exec(e, `INSERT INTO `+k.table+` (tenant_id, number, `+k.partnerCol+`, order_date, currency, created_by, changed_by)
			SELECT $1, 'X'||n, (SELECT id FROM partner WHERE number = 'P1' AND role = $2), now(), 'EUR', 't', 't' FROM generate_series(1,100) n`, e.Tenant, k.role)
		d.Do("ENTER", nil, nil)
		if len(d.Table("hits").Rows) != maxHits || !strings.Contains(d.Msg("I"), "neuesten 100") {
			t.Errorf("Obergrenze: %d %q", len(d.Table("hits").Rows), d.Msg("I"))
		}
	})
}

func TestFremderMandant(t *testing.T) {
	both(t, func(t *testing.T, e *txntest.Env, k *kind) {
		number := newDoc(e, k)
		exec(e, `UPDATE material SET number = 'NUR-A' WHERE number = 'M1'`)
		b := newEnv(t)
		d := b.Start(k.codes[display])
		if len(d.Table("hits").Rows) != 0 {
			t.Errorf("fremde Belege sichtbar: %v", d.Table("hits").Rows)
		}
		d.Do("ENTER", fields{"number": number}, nil).WantError("nicht vorhanden", "fremder Beleg")
		b.Start(k.codes[create]).Do("SAVE", head(nil), items(row("", "NUR-A", "", "1", "", "", ""))).WantError("nicht vorhanden", "fremdes Material")
	})
}
