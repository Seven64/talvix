package logistics_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/txn"
	"github.com/talvix/server/internal/txn/txntest"
)

// invoiced liefert eine Faktura über 119,00 (Dienstleistung, 100,00 netto).
func invoiced(e *txntest.Env) string {
	e.T.Helper()
	n := so(e, pos{material: "SVC", quantity: "1", price: "100"})
	book(e, "VL01N", n, nil)
	return book(e, "VF01", n, nil)
}

func pay(e *txntest.Env, code, partner string) *txntest.Dialog {
	e.T.Helper()
	return e.Start(code).Do("EXECUTE", fields{"partner": partner, "currency": "EUR"}, nil).WantOK(code + " Auswahl")
}

func reversePosting(e *txntest.Env, key string) *txntest.Dialog {
	e.T.Helper()
	return reverseOn(e, "1020", key)
}

// reverseOn storniert über die Einzelposten eines Kontos, das der Beleg berührt. FBL3N
// schlägt das laufende Jahr vor, und Belegnummern beginnen jedes Jahr neu: Beides
// richtet sich deshalb nach dem Jahr im Schlüssel.
func reverseOn(e *txntest.Env, account, key string) *txntest.Dialog {
	e.T.Helper()
	number, year, _ := strings.Cut(key, "/")
	d := e.Start("FBL3N").Do("EXECUTE", fields{"account": account, "from": year + "0101", "to": year + "1231"}, nil).WantOK("Salden").Pick("balances", 0)
	i := slices.IndexFunc(d.Table("postings").Rows, func(r []string) bool { return r[1] == number && r[2] == year })
	if i < 0 {
		e.T.Fatalf("Beleg %s fehlt in den Einzelposten", key)
	}
	return d.Pick("postings", i).Do("REVERSE", nil, nil).WantOK("Storno öffnen").Do("SAVE", nil, nil).WantOK("Storno buchen")
}

const lastPayment = `SELECT d.number || '/' || d.fiscal_year FROM payment p JOIN gl_document d ON d.id = p.gl_document_id ORDER BY p.created_at DESC LIMIT 1`

func TestZahlungseingang(t *testing.T) {
	e := newEnv(t)
	first, second := invoiced(e), invoiced(e)

	d := pay(e, "F-28", "K1")
	if rows := d.Table("items").Rows; len(rows) != 2 || rows[0][0] != first || rows[1][0] != second || rows[0][6] != "119,00" {
		t.Fatalf("offene Posten: %q", rows)
	}
	d.Do("SAVE", nil, nil).WantError("mindestens eine Rechnung", "ohne Betrag")
	d.Do("SAVE", nil, set(d, 0, "amount", "119,01")).WantError("höher als der offene Betrag", "Überzahlung")
	d.Do("SAVE", nil, set(d, 0, "amount", "-1")).WantError("keine gültige Zahl", "negativ")
	for account, want := range map[string]string{"1110": "kein Geldkonto", "2010": "kein Geldkonto", "9999": "nicht vorhanden", "": "Geldkonto"} {
		d.Do("SAVE", fields{"account": account}, set(d, 0, "amount", "1")).WantError(want, "Konto "+account)
	}
	if n := e.Scalar(`SELECT count(*) FROM payment`); n != "0" {
		t.Fatalf("Fehlversuche haben gebucht: %s", n)
	}

	// Teilzahlung auf die erste, volle Zahlung auf die zweite Rechnung.
	d.Do("ENTER", fields{"account": "1020"}, set(d, 0, "amount", "19", 1, "amount", "119")).WantOK("prüfen")
	if d.Field("total") != "138,00" {
		t.Errorf("Zahlbetrag %s", d.Field("total"))
	}
	d.Do("SAVE", nil, nil).WantOK("buchen")
	if m := d.Msg("S"); !strings.Contains(m, "138,00 EUR") || !strings.HasSuffix(m, ": 1") {
		t.Errorf("Meldung %q", m)
	}
	if bank, receivable := saldo(e, "1020"), saldo(e, "1110"); bank != "138.00" || receivable != "100.00" {
		t.Errorf("Bank %s, Forderungen %s", bank, receivable)
	}
	key := e.Scalar(lastPayment)

	doc := e.Start("VF01").Do("ENTER", fields{"document_number": first}, nil).WantOK("Faktura")
	if doc.Field("paid") != "19,00" || doc.Field("open") != "100,00" {
		t.Errorf("bezahlt %s, offen %s", doc.Field("paid"), doc.Field("open"))
	}
	doc.Do("FLOW", nil, nil).WantOK("Belegfluss")
	if !slices.ContainsFunc(doc.Table(txn.FlowTable).Rows, func(r []string) bool { return r[1] == key && r[2] == "Zahlungseingang von Kunde K1" }) {
		t.Errorf("Zahlung fehlt im Belegfluss: %q", doc.Table(txn.FlowTable).Rows)
	}

	d = pay(e, "F-28", "K1").Do("ALL", nil, nil).WantOK("alle")
	if rows := d.Table("items").Rows; len(rows) != 1 || rows[0][8] != "100,00" || d.Field("total") != "100,00" {
		t.Fatalf("Rest: %q", rows)
	}

	// Bezahlte Rechnungen sind erst nach Storno der Zahlung stornierbar.
	cancel(e, "VF01", second).WantError("Zahlung mit Beleg "+key, "Storno trotz Zahlung")
	reversePosting(e, key)
	if bank, receivable := saldo(e, "1020"), saldo(e, "1110"); bank != "0.00" || receivable != "238.00" {
		t.Errorf("nach Storno: Bank %s, Forderungen %s", bank, receivable)
	}
	// Die vorhin geöffnete Maske kennt den alten Stand und darf nicht buchen.
	d.Do("SAVE", nil, nil).WantError("inzwischen bezahlt oder storniert", "veralteter Stand")
	cancel(e, "VF01", second).WantOK("Storno")
	if rows := pay(e, "F-28", "K1").Table("items").Rows; len(rows) != 1 || rows[0][0] != first || rows[0][6] != "119,00" {
		t.Errorf("offen nach Storno: %q", rows)
	}
}

func TestZahlungsausgang(t *testing.T) {
	e := newEnv(t)
	n := po(e, pos{material: "M1", quantity: "10", price: "10"})
	book(e, "MIGO", n, nil)
	number := book(e, "MIRO", n, fields{"reference": "RE-7"})
	// Eine spätere Änderung der Kontenfindung darf den Ausgleich nicht umlenken.
	exec(e, `INSERT INTO gl_account (tenant_id, number, name, kind, created_by) VALUES ($1,'2011','Neu','LIABILITY','t')`, e.Tenant)
	exec(e, `UPDATE account_determination SET account_number = '2011' WHERE tenant_id = $1 AND purpose = 'PAYABLE'`, e.Tenant)

	d := pay(e, "F-53", "L1")
	d.Do("SAVE", nil, set(d, 0, "amount", "119")).WantOK("buchen")
	if bank, payable := saldo(e, "1020"), saldo(e, "2010"); bank != "-119.00" || payable != "0.00" {
		t.Errorf("Bank %s, Verbindlichkeiten %s", bank, payable)
	}
	if text := e.Scalar(`SELECT i.text FROM gl_item i JOIN payment p ON p.gl_document_id = i.document_id WHERE i.pos = 1`); text != "Ausgleich Eingangsrechnung "+number+" (RE-7)" {
		t.Errorf("Text %q", text)
	}
	if d := pay(e, "F-53", "L1"); !strings.Contains(d.Msg("I"), "keine offenen Rechnungen") {
		t.Errorf("Meldung %q", d.Msg("I"))
	}
	if d := pay(e, "F-53", "L2"); !strings.Contains(d.Msg("I"), "keine offenen Rechnungen") {
		t.Errorf("fremder Lieferant: %q", d.Msg("I"))
	}
	if n := e.Scalar(`SELECT count(*) FROM audit_log WHERE obj_type = 'payment'`); n != "1" {
		t.Errorf("Audit: %s", n)
	}
}

// Zwei gleichzeitige Zahlungen derselben Rechnung: genau eine gewinnt.
func TestZahlungGleichzeitig(t *testing.T) {
	e := newEnv(t)
	invoiced(e)
	dialogs := []*txntest.Dialog{pay(e, "F-28", "K1"), pay(e, "F-28", "K1"), pay(e, "F-28", "K1")}
	var wg sync.WaitGroup
	for _, d := range dialogs {
		rows := set(d, 0, "amount", "119")
		wg.Add(1)
		go func() { defer wg.Done(); d.Do("SAVE", nil, rows) }()
	}
	wg.Wait()
	ok := 0
	for _, d := range dialogs {
		if d.Msg("S") != "" {
			ok++
		} else {
			d.WantError("inzwischen bezahlt", "Verlierer")
		}
	}
	if ok != 1 || saldo(e, "1110") != "0.00" {
		t.Errorf("%d Zahlungen gebucht, Forderungen %s", ok, saldo(e, "1110"))
	}
}

// Zahlung und Rechnungsstorno gleichzeitig: Es gilt höchstens eines von beiden.
func TestZahlungGegenStorno(t *testing.T) {
	e := newEnv(t)
	number := invoiced(e)
	d := pay(e, "F-28", "K1")
	rows := set(d, 0, "amount", "119")
	s := e.Start("VF01").Do("ENTER", fields{"document_number": number}, nil).Do("STORNO", nil, nil).WantOK("Storno öffnen")
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); d.Do("SAVE", nil, rows) }()
	go func() { defer wg.Done(); s.Do("STORNO_OK", nil, nil) }()
	wg.Wait()
	if (d.Msg("S") != "") == (s.Msg("S") != "") {
		t.Errorf("Zahlung %q/%q, Storno %q/%q", d.Msg("S"), d.Msg("E"), s.Msg("S"), s.Msg("E"))
	}
	if saldo(e, "1110") != "0.00" {
		t.Errorf("Forderungen %s", saldo(e, "1110"))
	}
}

// Die Sperre gilt auch für Belege aus Lieferung und Rechnung.
func TestPeriodensperreLogistik(t *testing.T) {
	e := newEnv(t)
	number := invoiced(e)
	now := time.Now()
	exec(e, `INSERT INTO posting_period (tenant_id, fiscal_year, period, locked, changed_by) VALUES ($1,$2,$3,true,'t')`, e.Tenant, now.Year(), int(now.Month()))
	before := e.Scalar(`SELECT count(*) FROM gl_document`)
	cancel(e, "VF01", number).WantError("ist gesperrt", "Storno")
	n := po(e, pos{material: "M1", quantity: "1", price: "1"})
	d := open(e, "MIGO", n)
	d.Do("SAVE", nil, set(d)).WantError("ist gesperrt", "Wareneingang")
	p := pay(e, "F-28", "K1")
	p.Do("SAVE", nil, set(p, 0, "amount", "1")).WantError("ist gesperrt", "Zahlung")
	if e.Scalar(`SELECT count(*) FROM gl_document`) != before || e.Scalar(`SELECT count(*) FROM goods_movement WHERE kind = 'RECEIPT'`) != "0" {
		t.Error("trotz Sperre gebucht")
	}
}

func TestZahlungUnveraenderlich(t *testing.T) {
	e := newEnv(t)
	invoiced(e)
	d := pay(e, "F-28", "K1")
	d.Do("SAVE", nil, set(d, 0, "amount", "1")).WantOK("buchen")
	for _, sql := range []string{`UPDATE payment_item SET amount = 2`, `DELETE FROM payment_item`, `UPDATE payment SET kind = 'OUT'`} {
		err := e.Pool.WithTenant(context.Background(), e.Tenant, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), sql)
			return err
		})
		if err == nil || !strings.Contains(err.Error(), "unveraenderlich") {
			t.Errorf("%s: %v", sql, err)
		}
	}
}
