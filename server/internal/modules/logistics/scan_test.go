package logistics_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/txn"
	"github.com/talvix/server/internal/txn/txntest"
)

const (
	ean1 = "4006381333931"
	upc2 = "036000291452" // 12 Ziffern, gespeichert als EAN-13
)

func scanEnv(t *testing.T) *txntest.Env {
	t.Helper()
	e := newEnv(t)
	exec(e, `UPDATE material SET barcode = CASE number WHEN 'M1' THEN '`+ean1+`' ELSE '0`+upc2+`' END WHERE number IN ('M1','M2')`)
	return e
}

// mode wählt in ZSCAN einen Vorgang.
func mode(e *txntest.Env, d *txntest.Dialog, code string) *txntest.Dialog {
	e.T.Helper()
	i := slices.IndexFunc(d.Table("modes").Rows, func(r []string) bool { return r[1] == code })
	if i < 0 {
		e.T.Fatalf("Vorgang %s fehlt: %v", code, d.Table("modes").Rows)
	}
	return d.Pick("modes", i)
}

// cells sind alle Werte einer Spalte der Positionstabelle.
func cells(d *txntest.Dialog, field string) string {
	t, out := d.Table("items"), []string{}
	for i, c := range t.Columns {
		if c.Field == field {
			for _, r := range t.Rows {
				out = append(out, r[i])
			}
		}
	}
	return strings.Join(out, "|")
}

func TestScanZurBestellung(t *testing.T) {
	e := scanEnv(t)
	n := po(e, pos{material: "M1", quantity: "3", price: "2,50"}, pos{material: "M2", quantity: "10", price: "1"},
		pos{material: "M1", quantity: "2", price: "2,50"}, pos{quantity: "1", unit: "ST", price: "5"})
	d := mode(e, e.Start("ZSCAN"), "MIGO").Do("ENTER", fields{"order_number": n}, nil).WantOK("Bestellung öffnen")
	want(e, "nichts vorbelegt", cells(d, "quantity"), "|||")

	d.Do("SAVE", nil, nil).WantError("mindestens eine Menge", "leer buchen")
	d.Do("ENTER", fields{"scan": ean1}, nil).WantOK("erster Scan")
	want(e, "Feld geleert", d.Field("scan"), "")
	want(e, "Meldung", d.Msg("S"), "M1 Schraube: 1 von 5 ST gezählt")
	for range 3 {
		d.Do("ENTER", fields{"scan": ean1}, nil).WantOK("Scan")
	}
	want(e, "auf Positionen verteilt", cells(d, "quantity"), "3||1|")
	d.Do("ENTER", fields{"scan": ean1, "step": "2"}, nil).WantError("Offen sind nur 5 ST", "zu viel")
	d.Do("ENTER", fields{"scan": upc2, "step": "2,5"}, nil).WantOK("UPC mit Menge je Scan")
	want(e, "abgelehnter Scan zählt nicht", cells(d, "quantity"), "3|2,5|1|")
	d.Do("ENTER", fields{"scan": "m2", "step": "1"}, nil).WantOK("Materialnummer")
	d.Do("ENTER", fields{"scan": "999"}, nil).WantError("gibt es kein Material", "unbekannt")
	want(e, "Fehlerfeld", d.S.Messages[0].Field, "scan")
	d.Do("ENTER", fields{"scan": "SVC"}, nil).WantError("nicht offen", "nicht bestellt")
	d.Do("SAVE", fields{"scan": ean1}, nil).WantError("noch nicht gezählt", "vergessener Code")
	d.Do("ENTER", fields{"scan": ean1, "step": "0"}, nil).WantError("größer als 0", "Menge 0")
	// Die Zählung lässt sich von Hand berichtigen.
	d.Do("SAVE", fields{"scan": "", "step": "1", "reference": "LS-7"}, set(d, 1, "quantity", "4")).WantOK("buchen")
	want(e, "Beleg", d.S.ID+" "+d.Field("reference"), "MIGO.DOC LS-7")
	stock(e, "M1", "4.000 / 10.00")
	stock(e, "M2", "4.000 / 4.00")
	balanced(e)

	// Belegfluss und Storno wie in MIGO, danach zurück zur Auswahl.
	d.Do("FLOW", nil, nil).WantOK("Belegfluss").Do("BACK", nil, nil).WantOK("zurück zum Beleg")
	d.Do("STORNO", nil, nil).WantOK("Storno").Do("STORNO_OK", nil, nil).WantOK("Storno buchen")
	stock(e, "M1", "0.000 / 0.00")
	want(e, "zurück zur Auswahl", d.Do("BACK", nil, nil).S.ID, "ZSCAN.MIGO")
	want(e, "zurück zum Menü", d.Do("BACK", nil, nil).S.ID, "ZSCAN.1")
	balanced(e)
}

func TestScanZumKundenauftrag(t *testing.T) {
	e := scanEnv(t)
	book(e, "MIGO", po(e, pos{material: "M1", quantity: "2", price: "2"}), nil)
	n := so(e, pos{material: "M1", quantity: "5", price: "9"})
	d := mode(e, e.Start("ZSCAN"), "VL01N").Pick("orders", 0).WantOK("Auftrag wählen")
	want(e, "Auftrag", d.Field("order_number"), n)
	want(e, "freier Bestand", cells(d, "free"), "2")
	d.Do("ENTER", fields{"scan": ean1, "step": "3"}, nil).WantOK("Scan")
	d.Do("SAVE", nil, nil).WantError("Bestand reicht nicht", "mehr als Bestand")
	d.Do("SAVE", nil, set(d, 0, "quantity", "2")).WantOK("buchen")
	stock(e, "M1", "0.000 / 0.00")
	accounts(e, map[string]string{"5010": "4.00"})
	balanced(e)

	// Wird der Auftrag nebenher geändert, gilt die Zählung nicht mehr.
	d = mode(e, e.Start("ZSCAN"), "VL01N").Do("ENTER", fields{"order_number": n}, nil).WantOK("öffnen")
	exec(e, `UPDATE sales_order SET version = version + 1`)
	d.Do("ENTER", fields{"scan": ean1}, nil).WantError("inzwischen geändert", "veraltet")
}

func TestEingangOhneBestellung(t *testing.T) {
	e := scanEnv(t)
	d := e.Start("MB1C")
	d.Do("ENTER", fields{"scan": ean1}, nil).WantOK("Scan")
	want(e, "Vorschlag aus dem Materialstamm", cells(d, "value"), "2,50")
	d.Do("ENTER", fields{"scan": ean1}, nil).WantOK("Scan")
	d.Do("ENTER", fields{"scan": upc2}, set(d, 0, "price", "3")).WantOK("Preis eintragen")
	want(e, "Zeilen", cells(d, "quantity")+" "+cells(d, "value"), "2|1 6,00|1,00")
	d.Do("SAVE", nil, nil).WantError("Grund", "Grund fehlt")
	d.Do("SAVE", fields{"note": "Musterware"}, nil).WantOK("buchen")
	number := d.Field("document_number")
	want(e, "Nummernkreis", number, "5700000001")
	want(e, "Grund im Beleg", d.Field("note"), "Musterware")
	stock(e, "M1", "2.000 / 6.00")
	accounts(e, map[string]string{"1310": "7.00", "4510": "-7.00", "1150": "0.00", "2050": "0.00"})

	// Mit Bestand gilt der gleitende Durchschnitt, Preis 0 heißt: ohne Wert.
	d = e.Start("MB1C").Do("ENTER", fields{"scan": "M1"}, nil).WantOK("Scan")
	want(e, "Vorschlag Durchschnitt", cells(d, "value"), "3,00")
	d.Do("ENTER", fields{"scan": "M2"}, set(d, 0, "price", "0")).WantOK("ohne Wert")
	d.Do("SAVE", fields{"note": "Fund"}, set(d, 1, "quantity", "0")).WantOK("Menge 0 entfernt die Zeile")
	if !strings.Contains(d.Msg("W"), "Wert 0") || d.Field("gl_document") != "" {
		t.Errorf("Zugang ohne Wert: %q, Beleg %q", d.Msg("W"), d.Field("gl_document"))
	}
	stock(e, "M1", "3.000 / 6.00")
	stock(e, "M2", "1.000 / 1.00")

	d = e.Start("MB1C")
	d.Do("ENTER", fields{"scan": "SVC"}, nil).WantError("Dienstleistung", "Dienstleistung")
	exec(e, `UPDATE material SET blocked = true WHERE number = 'M2'`)
	d.Do("ENTER", fields{"scan": "M2"}, nil).WantError("gesperrt", "gesperrt")

	// Belege ansehen verwirft die Erfassung nicht; Storno zum ursprünglichen Wert.
	d.Do("ENTER", fields{"scan": "M1", "note": "Rest"}, nil).WantOK("Scan")
	d.Do("DOCS", nil, nil).WantOK("Belege")
	want(e, "Belege", d.Table("documents").Rows[1][0], number)
	d.Pick("documents", 1).WantOK("Beleg").Do("STORNO", nil, nil).WantOK("Storno").Do("STORNO_OK", nil, nil).WantOK("Storno buchen")
	want(e, "Stornobeleg", d.Field("reversed_by"), "5700000003")
	d.Do("STORNO", nil, nil).WantError("nicht verfügbar", "zweites Storno")
	d.Do("BACK", nil, nil).Do("BACK", nil, nil).WantOK("zurück zur Erfassung")
	want(e, "Erfassung erhalten", cells(d, "quantity")+" "+d.Field("note"), "1 Rest")
	stock(e, "M1", "1.000 / 0.00")
	accounts(e, map[string]string{"4510": "0.00"})
	balanced(e)
}

func TestAusgangOhneAuftrag(t *testing.T) {
	e := scanEnv(t)
	book(e, "MIGO", po(e, pos{material: "M1", quantity: "3", price: "1"}), nil)
	d := e.Start("MB1A")
	d.Do("ENTER", fields{"scan": ean1, "step": "4"}, nil).WantError("Bestand reicht nicht", "mehr als frei")
	want(e, "nicht gezählt", cells(d, "quantity"), "")
	exec(e, `UPDATE material SET blocked = true WHERE number = 'M1'`) // Verschrotten bleibt möglich
	d.Do("ENTER", fields{"scan": ean1, "step": "2"}, nil).WantOK("Scan")
	d.Do("SAVE", fields{"note": "Bruch"}, nil).WantOK("buchen")
	want(e, "Nummernkreis", d.Field("document_number"), "4600000001")
	stock(e, "M1", "1.000 / 1.00")
	accounts(e, map[string]string{"5910": "2.00", "1310": "1.00"})
	r := e.Start("MB51").Table("movements").Rows[0]
	want(e, "MB51", r[1]+" "+r[6]+" "+r[8], "Warenausgang ohne Auftrag -2,000 -2,00")
	d.Do("FLOW", nil, nil).WantOK("Belegfluss")
	want(e, "Belegfluss", d.Table("DOC_FLOW").Rows[0][1], "4600000001")
	d.Do("BACK", nil, nil).Do("STORNO", nil, nil).WantOK("Storno").Do("STORNO_OK", nil, nil).WantOK("Storno buchen")
	stock(e, "M1", "3.000 / 3.00")
	accounts(e, map[string]string{"5910": "0.00"})
	balanced(e)
}

func TestScanWaehrungen(t *testing.T) {
	e := scanEnv(t)
	exec(e, `UPDATE material SET currency = 'USD' WHERE number = 'M2'`)
	d := e.Start("MB1C").Do("ENTER", fields{"scan": "M1"}, nil).Do("ENTER", fields{"scan": "M2", "note": "x"}, nil).WantOK("erfassen")
	d.Do("SAVE", nil, nil).WantError("verschiedenen Währungen", "gemischt")
	want(e, "nichts gebucht", e.Scalar(`SELECT count(*) FROM goods_movement`), "0")
	d.Do("SAVE", nil, set(d, 0, "quantity", "0")).WantOK("nur USD")
	want(e, "Bewertungswährung", e.Scalar(`SELECT s.currency FROM stock s JOIN material m ON m.id = s.material_id WHERE m.number = 'M2'`), "USD")
}

func TestScanRechte(t *testing.T) {
	e := scanEnv(t)
	n := po(e, pos{material: "M1", quantity: "1", price: "1"})
	user := e.AddUser("lager")
	e.Grant(user, "transaction", "ZSCAN", "execute")
	d := e.StartAs(user, "ZSCAN")
	if len(d.Table("modes").Rows) != 0 || d.Msg("W") == "" {
		t.Errorf("ohne Rechte angeboten: %v", d.Table("modes").Rows)
	}
	e.Grant(user, "transaction", "MIGO", "execute")
	d = e.StartAs(user, "ZSCAN")
	if rows := d.Table("modes").Rows; len(rows) != 1 || rows[0][1] != "MIGO" {
		t.Errorf("Vorgänge: %v", rows)
	}
	mode(e, d, "MIGO").Do("ENTER", fields{"order_number": n}, nil).Do("ENTER", fields{"scan": "M1"}, nil).WantOK("Scan")
	// Entzug des Rechts wirkt sofort, auch in der laufenden Erfassung.
	exec(e, `DELETE FROM role_perm rp USING perm_object o WHERE o.id = rp.object_id AND o.obj_name = 'MIGO'
		AND rp.role_id IN (SELECT role_id FROM role_assignment WHERE user_id = $1)`, user)
	if d.Do("SAVE", nil, nil); d.S.ID != "ZSCAN.1" || !strings.Contains(d.Msg("E"), "Berechtigung") {
		t.Errorf("nach Entzug: Maske %s, %q", d.S.ID, d.Msg("E"))
	}
	want(e, "nichts gebucht", e.Scalar(`SELECT count(*) FROM goods_movement`), "0")
	if _, err := e.Reg.Start(context.Background(), e.Pool, nil, e.Tenant, user, "MB1C"); err == nil {
		t.Error("MB1C startet ohne Recht")
	}
}

func TestProduktNachschlagenUndAnlegen(t *testing.T) {
	e := scanEnv(t)
	book(e, "MIGO", po(e, pos{material: "M1", quantity: "3", price: "2"}), nil)
	d := mode(e, e.Start("ZSCAN"), "MM03")
	d.Do("ENTER", fields{"scan": ean1}, nil).WantOK("nachschlagen")
	want(e, "Material", d.Field("number")+" "+d.Field("description")+" "+d.Field("stock"), "M1 Schraube 3")
	d.Do("LABEL", nil, nil).WantOK("Etikett")
	want(e, "Etikett", d.S.ID+" "+strings.Join(d.Table("items").Rows[0], "|"), "ZLABEL.1 M1|Schraube|"+ean1+"|1")
	want(e, "zurück", d.Do("BACK", nil, nil).WantOK("zurück").Field("number"), "M1")

	// Unbekannter Code: Anlagemaske mit dem Barcode, danach ist das Produkt auffindbar.
	d.Do("ENTER", fields{"scan": "4012345678901"}, nil).WantOK("unbekannt")
	want(e, "Maske", d.S.ID+" "+d.Field("barcode")+" "+d.Field("type"), "MM01.SCAN 4012345678901 TRADE")
	d.Do("SAVE", nil, nil).WantError("Pflicht", "ohne Bezeichnung")
	d.Do("SAVE", fields{"description": "Kleber", "price": "1,50"}, nil).WantOK("anlegen")
	want(e, "angelegt", d.S.ID+" "+d.Field("description"), "ZSCAN.PRODUCT Kleber")
	number := d.Field("number")
	d.Do("ENTER", fields{"scan": number}, nil).WantOK("Nummer vom Etikett")
	want(e, "gefunden", d.Field("number"), number)
	want(e, "Abbruch", d.Do("NEW", nil, nil).WantOK("anlegen").Do("BACK", nil, nil).WantOK("zurück").Field("number"), number)
	want(e, "Menü", d.Do("BACK", nil, nil).S.ID, "ZSCAN.1")

	// Ohne gewählten Vorgang führt ein Code direkt zum Produkt.
	want(e, "Code im Menü", e.Start("ZSCAN").Do("ENTER", fields{"scan": ean1}, nil).WantOK("Menü").Field("number"), "M1")

	// Ohne Recht auf MM01 bleibt es bei der Meldung.
	user := e.AddUser("lager")
	for _, code := range []string{"ZSCAN", "MM03", "MB1C"} {
		e.Grant(user, "transaction", code, "execute")
	}
	d = mode(e, e.StartAs(user, "ZSCAN"), "MM03").Do("ENTER", fields{"scan": "555"}, nil).WantError("gibt es kein Material", "ohne MM01")
	if d.Do("ENTER", fields{"scan": "M1"}, nil).WantOK("nachschlagen"); hasField(d, "stock") {
		t.Error("Bestand ohne Recht auf MMBE")
	}
	e.StartAs(user, "MB1C").Do("ENTER", fields{"scan": "555"}, nil).WantError("gibt es kein Material", "Zugang ohne MM01")
}

func hasField(d *txntest.Dialog, name string) bool {
	return slices.ContainsFunc(d.S.Fields, func(f txn.Field) bool { return f.Name == name })
}

// Neue Ware beim Zählen: anlegen und weiterzählen, ohne etwas zu verlieren.
func TestProduktBeimZaehlenAnlegen(t *testing.T) {
	e := scanEnv(t)
	d := e.Start("MB1C").Do("ENTER", fields{"scan": ean1, "note": "Messe"}, nil).WantOK("Scan")
	d.Do("ENTER", fields{"scan": "777", "step": "4", "reference": "R1"}, set(d, 0, "quantity", "2")).WantOK("neu")
	want(e, "Maske", d.S.ID+" "+d.Field("barcode"), "MM01.SCAN 777")
	d.Do("BACK", nil, nil).WantOK("zurück")
	want(e, "Erfassung", cells(d, "quantity")+" "+d.Field("note")+" "+d.Field("reference")+" "+d.Field("scan"), "2 Messe R1 ")
	d.Do("ENTER", fields{"scan": "777", "step": "4"}, nil).WantOK("noch einmal").Do("SAVE", fields{"number": "NEU", "description": "Neu", "price": "3"}, nil).WantOK("anlegen")
	want(e, "gezählt", cells(d, "material")+" "+cells(d, "quantity")+" "+cells(d, "value"), "M1|NEU 2|4 5,00|12,00")
	d.Do("SAVE", nil, nil).WantOK("buchen")
	stock(e, "NEU", "4.000 / 12.00")
	balanced(e)
	e.Start("MB1A").Do("ENTER", fields{"scan": "888"}, nil).WantError("gibt es kein Material", "Ausgang legt nichts an")
}

// Die Datenbank erzwingt Grund und fehlenden Auftragsbezug auch ohne das Programm.
func TestBewegungOhneAuftragInDatenbank(t *testing.T) {
	e := newEnv(t)
	po(e, pos{material: "M1", quantity: "1", price: "1"})
	for constraint, sql := range map[string]string{
		"goods_movement_reason_check": `INSERT INTO goods_movement (tenant_id, number, kind, posting_date, currency, created_by, note)
			VALUES ($1,'1','FREE_IN','2026-01-01','EUR','t','')`,
		"goods_movement_order_check": `INSERT INTO goods_movement (tenant_id, number, kind, posting_date, currency, created_by, note, purchase_order_id)
			SELECT $1,'1','FREE_IN','2026-01-01','EUR','t','x', id FROM purchase_order`,
	} {
		err := e.Pool.WithTenant(context.Background(), e.Tenant, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), sql, e.Tenant)
			return err
		})
		if err == nil || !strings.Contains(err.Error(), constraint) {
			t.Errorf("%s: %v", constraint, err)
		}
	}
}
