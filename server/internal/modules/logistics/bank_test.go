package logistics_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/txn/txntest"
)

type entry struct{ amount, side, purpose string }

// auszug baut einen CAMT.053-Kontoauszug mit heutigen Umsätzen.
func auszug(entries ...entry) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.02"><BkToCstmrStmt><Stmt><Acct><Id><IBAN>DE02120300000000202051</IBAN></Id></Acct>`)
	for _, e := range entries {
		fmt.Fprintf(&b, `<Ntry><Amt Ccy="EUR">%s</Amt><CdtDbtInd>%s</CdtDbtInd><Sts>BOOK</Sts><BookgDt><Dt>%s</Dt></BookgDt><NtryDtls><TxDtls><RmtInf><Ustrd>%s</Ustrd></RmtInf></TxDtls></NtryDtls></Ntry>`,
			e.amount, e.side, time.Now().Format(time.DateOnly), e.purpose)
	}
	return b.String() + `</Stmt></BkToCstmrStmt></Document>`
}

func einlesen(e *txntest.Env, xml string) *txntest.Dialog {
	e.T.Helper()
	return e.Start("FF_5").Do("IMPORT", fields{"xml": xml}, nil).WantOK("einlesen")
}

// zeile öffnet den Umsatz mit diesem Verwendungszweck.
func zeile(d *txntest.Dialog, purpose string) *txntest.Dialog {
	i := slices.IndexFunc(d.Table("lines").Rows, func(r []string) bool { return r[5] == purpose })
	return d.Pick("lines", i).WantOK("öffnen " + purpose)
}

func TestKontoauszug(t *testing.T) {
	e := newEnv(t)
	terms(e, "K1", 30, 10, "3")
	first := invoiced(e) // 119,00, mit Skonto 115,43
	terms(e, "K1", 0, 0, "0")
	second := invoiced(e)
	n := po(e, pos{material: "M1", quantity: "10", price: "10"})
	book(e, "MIGO", n, nil)
	book(e, "MIRO", n, fields{"reference": "RE-2026/17"})

	x := auszug(entry{"115.43", "CRDT", "Rechnung " + first}, entry{"150.00", "CRDT", second[:5] + " " + second[5:]},
		entry{"50.00", "DBIT", "zu RE-2026/17"}, entry{"9.90", "DBIT", "Kontoführung"}, entry{"1.00", "CRDT", "'); SELECT 1; --"})
	d := einlesen(e, x)
	if !strings.Contains(d.Msg("S"), "5 Umsätze übernommen, 0 bereits") || d.Field("xml") != "" {
		t.Errorf("Meldung %q", d.Msg("S"))
	}
	if d := einlesen(e, x); !strings.Contains(d.Msg("S"), "0 Umsätze übernommen, 5 bereits") {
		t.Errorf("zweites Einlesen: %q", d.Msg("S"))
	}
	e.Start("FF_5").Do("IMPORT", nil, nil).WantError("einfügen", "leer")
	e.Start("FF_5").Do("IMPORT", fields{"xml": "<a/>"}, nil).WantError("kein gültiger", "falsches XML")
	e.Start("FF_5").Do("IMPORT", fields{"xml": x, "account": "1110"}, nil).WantError("kein Geldkonto", "Forderungskonto")
	e.Start("FF_5").Do("IMPORT", fields{"xml": strings.Repeat("x", 400_001)}, nil).WantError("höchstens 400000 Zeichen", "zu lang")

	// Genau passend mit Skonto
	zeile(d, "Rechnung "+first)
	if d.Field("partner") != "K1" {
		t.Fatalf("Vorschlag %q", d.Field("partner"))
	}
	stale := zeile(e.Start("FF_5"), "Rechnung "+first).Do("ASSIGN", nil, nil).WantOK("zweites Fenster")
	d.Do("ASSIGN", nil, nil).WantOK("zuordnen")
	if !strings.Contains(d.Msg("I"), "mit Skonto genau") || d.Field("total") != "115,43" {
		t.Errorf("Vorschlag %q, Betrag %s", d.Msg("I"), d.Field("total"))
	}
	if e.Scalar(`SELECT count(*) FROM payment`) != "0" {
		t.Error("Zuordnen hat ohne Bestätigung gebucht")
	}
	i := slices.IndexFunc(d.Table("items").Rows, func(r []string) bool { return r[0] == first })
	d.Do("SAVE", nil, set(d, i, "amount", "100")).WantError("sind verschieden", "anderer Betrag")
	d.Do("SAVE", fields{"account": "1010"}, set(d, i, "amount", "115,43")).WantOK("buchen")
	if d.S.ID != "FF_5.1" || saldo(e, "1020") != "115.43" || saldo(e, "4020") != "3.00" {
		t.Errorf("Maske %s, Bank %s, Skonto %s", d.S.ID, saldo(e, "1020"), saldo(e, "4020"))
	}
	stale.Do("SAVE", nil, nil).WantError("inzwischen bearbeitet", "zweites Fenster")

	// Überzahlung wird Anzahlung, Nummer über einen Zeilenumbruch hinweg erkannt
	zeile(d, second[:5]+" "+second[5:]).Do("ASSIGN", nil, nil).WantOK("zuordnen")
	if d.Field("advance") != "31,00" {
		t.Errorf("Anzahlung %q (%s)", d.Field("advance"), d.Msg("I"))
	}
	d.Do("SAVE", nil, nil).WantOK("Überzahlung buchen")

	// Ausgang: Lieferantenreferenz, Teilzahlung
	zeile(d, "zu RE-2026/17").Do("ASSIGN", nil, nil).WantOK("zuordnen")
	if d.S.ID != "F-53.2" || d.Field("total") != "50,00" {
		t.Errorf("Maske %s, Betrag %s", d.S.ID, d.Field("total"))
	}
	d.Do("SAVE", nil, nil).WantOK("Teilzahlung buchen")

	// Gebühr: ohne Zahlung erledigen und wieder öffnen
	zeile(d, "Kontoführung").Do("ASSIGN", nil, nil).WantError("Pflicht", "ohne Partner")
	d.Do("CLOSE", nil, nil).WantOK("erledigen")
	if rows := d.Table("lines").Rows; len(rows) != 1 || rows[0][5] != "'); SELECT 1; --" {
		t.Errorf("offen: %q", rows)
	}
	d.Do("EXECUTE", fields{"scope": "ALL"}, nil)
	zeile(d, "Kontoführung").Do("REOPEN", nil, nil).WantOK("wieder öffnen")

	// Nach dem Storno der Zahlung ist der Umsatz wieder offen.
	reversePosting(e, e.Scalar(lastPayment))
	if d := e.Start("FF_5"); len(d.Table("lines").Rows) != 3 {
		t.Errorf("nach Storno: %q", d.Table("lines").Rows)
	}
	err := e.Pool.WithTenant(context.Background(), e.Tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `UPDATE bank_line SET amount = 1`)
		return err
	})
	if err == nil {
		t.Error("Umsatz ist änderbar")
	}
	reconcile(e, "FBL5N", day(0), "1110", "2060")
}

// Dieselbe Datei und derselbe Umsatz gleichzeitig: nichts entsteht doppelt.
func TestKontoauszugGleichzeitig(t *testing.T) {
	e := newEnv(t)
	number := invoiced(e)
	x := auszug(entry{"119.00", "CRDT", number}, entry{"3.00", "CRDT", "a"}, entry{"3.00", "CRDT", "a"})
	run := func(dialogs []*txntest.Dialog, ok string, in fields) (n int) {
		var wg sync.WaitGroup
		for _, d := range dialogs {
			wg.Go(func() { d.Do(ok, in, nil) })
		}
		wg.Wait()
		for _, d := range dialogs {
			if d.Msg("S") != "" {
				n++
			}
		}
		return n
	}
	if n := run([]*txntest.Dialog{e.Start("FF_5"), e.Start("FF_5"), e.Start("FF_5")}, "IMPORT", fields{"xml": x}); n != 3 {
		t.Errorf("%d von 3 Importen erfolgreich", n)
	}
	if n := e.Scalar(`SELECT count(*) FROM bank_line`); n != "3" {
		t.Fatalf("%s Umsätze", n)
	}
	var dialogs []*txntest.Dialog
	for range 3 {
		dialogs = append(dialogs, zeile(e.Start("FF_5"), number).Do("ASSIGN", nil, nil).WantOK("zuordnen"))
	}
	if n := run(dialogs, "SAVE", nil); n != 1 || e.Scalar(`SELECT count(*) FROM payment`) != "1" {
		t.Errorf("%d Buchungen", n)
	}
}

func TestKontoauszugRechte(t *testing.T) {
	e := newEnv(t)
	number := invoiced(e)
	einlesen(e, auszug(entry{"119.00", "CRDT", number}))
	user := e.AddUser("bank")
	e.Grant(user, "transaction", "FF_5", "execute")
	d := zeile(e.StartAs(user, "FF_5"), number)
	d.Do("ASSIGN", nil, nil).WantError("Keine Berechtigung", "ohne F-28")
	e.Grant(user, "transaction", "F-28", "execute")
	d.Do("ASSIGN", nil, nil).WantOK("mit F-28").Do("SAVE", nil, nil).WantOK("buchen")
	if _, err := e.Reg.Start(context.Background(), e.Pool, nil, e.Tenant, user, "F150"); err == nil {
		t.Error("F150 ohne Recht gestartet")
	}
}

// Kontobezeichnungen und IBAN eines Mandanten bleiben bei ihm.
func TestKontoauszugFremderMandant(t *testing.T) {
	a, b := newEnv(t), newEnv(t)
	x := auszug(entry{"3.00", "CRDT", "a"})
	einlesen(a, x)
	if d := b.Start("FF_5"); len(d.Table("lines").Rows) != 0 {
		t.Error("fremder Umsatz sichtbar")
	}
	if d := einlesen(b, x); !strings.Contains(d.Msg("S"), "1 Umsätze übernommen") {
		t.Errorf("Dublettenschutz greift über Mandanten: %q", d.Msg("S"))
	}
}

// ueberfaellig liefert eine Faktura über 119,00, fällig vor days Tagen.
func ueberfaellig(e *txntest.Env, days int) string {
	e.T.Helper()
	n := so(e, pos{material: "SVC", quantity: "1", price: "100"})
	book(e, "VL01N", n, fields{"posting_date": day(-days)})
	return book(e, "VF01", n, fields{"document_date": day(-days), "posting_date": day(-days)})
}

func TestMahnlauf(t *testing.T) {
	e := newEnv(t)
	run := func(date string) *txntest.Dialog {
		return e.Start("F150").Do("EXECUTE", fields{"date": date}, nil).WantOK("Vorschlag")
	}
	first := ueberfaellig(e, 60)
	invoiced(e) // heute fällig, also nicht überfällig
	e.Start("F150").Do("EXECUTE", fields{"date": day(1)}, nil).WantError("nicht in der Zukunft", "Zukunft")
	e.Start("F150").Do("EXECUTE", fields{"interval": "0"}, nil).WantError("1 bis 365", "Abstand")

	d := run(day(-50))
	if r := d.Table("proposal").Rows; len(r) != 1 || r[0][3] != "1" || r[0][4] != "119,00" || len(d.Table("invoices").Rows) != 1 {
		t.Fatalf("Vorschlag %q", r)
	}
	d.Do("SAVE", nil, setIn(d, "proposal", 0, "run", "N")).WantError("mindestens einen Kunden", "keine Auswahl")
	second := run(day(-50))
	d.Do("SAVE", nil, setIn(d, "proposal", 0, "run", "J")).WantOK("mahnen")
	second.Do("SAVE", nil, nil).WantError("haben sich geändert", "zweiter Lauf mit altem Vorschlag")

	d.Pick("dunnings", 0).WantOK("öffnen")
	text := ""
	for _, r := range d.Table("letter").Rows {
		text += r[0] + "\n"
	}
	for _, want := range []string{"Zahlungserinnerung Nr. 1", "Rechnung " + first, "Offener Gesamtbetrag: 119,00 EUR"} {
		if !strings.Contains(text, want) {
			t.Errorf("Brief ohne %q:\n%s", want, text)
		}
	}
	d.Do("BACK", nil, nil).WantOK("Liste").Do("BACK", nil, nil).WantOK("Auswahl")
	if d.S.ID != "F150.1" {
		t.Errorf("Maske %s", d.S.ID)
	}

	if d := run(day(-37)); d.S.ID != "F150.1" {
		t.Error("vor Ablauf des Mindestabstands vorgeschlagen")
	}
	third := ueberfaellig(e, 45)
	d = run(day(-36))
	if r := d.Table("proposal").Rows; r[0][3] != "2" || r[0][4] != "238,00" {
		t.Errorf("Stufe 2: %q", r)
	}
	d.Do("SAVE", nil, nil).WantOK("Stufe 2")
	run(day(-22)).Do("SAVE", nil, nil).WantOK("Stufe 3")
	d = run(day(0))
	if r := d.Table("invoices").Rows; len(r) != 1 || r[0][1] != third || r[0][4] != "2" || !strings.Contains(d.Msg("I"), "1 überfällige") {
		t.Errorf("nach Stufe 3: %q, %q", r, d.Msg("I"))
	}
	if n := e.Scalar(`SELECT string_agg(level::text, ',' ORDER BY number::int) FROM dunning`); n != "1,2,3" {
		t.Errorf("Stufen %s", n)
	}

	// Zahlung zwischen Vorschlag und Lauf
	pays := pay(e, "F-28", "K1")
	i := slices.IndexFunc(pays.Table("items").Rows, func(r []string) bool { return r[0] == third })
	pays.Do("SAVE", nil, set(pays, i, "amount", "1")).WantOK("Teilzahlung")
	d.Do("SAVE", nil, nil).WantError("haben sich geändert", "Betrag überholt")
	if e.Scalar(`SELECT count(*) FROM dunning`) != "3" {
		t.Error("abgelehnter Lauf hat gespeichert")
	}
}

func TestMahnlaufGleichzeitig(t *testing.T) {
	e := newEnv(t)
	ueberfaellig(e, 20)
	var dialogs []*txntest.Dialog
	for range 4 {
		dialogs = append(dialogs, e.Start("F150").Do("EXECUTE", nil, nil).WantOK("Vorschlag"))
	}
	var wg sync.WaitGroup
	for _, d := range dialogs {
		wg.Go(func() { d.Do("SAVE", nil, nil) })
	}
	wg.Wait()
	if n := e.Scalar(`SELECT count(*) FROM dunning`); n != "1" {
		t.Errorf("%s Mahnungen für eine Rechnung", n)
	}
	if err := e.Pool.WithTenant(context.Background(), e.Tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `UPDATE dunning SET letter = ''`)
		return err
	}); err == nil {
		t.Error("Mahnung ist änderbar")
	}
}
