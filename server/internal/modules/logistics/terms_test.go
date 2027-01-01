package logistics_test

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/txn/txntest"
)

func terms(e *txntest.Env, partner string, net, days int, rate string) {
	e.T.Helper()
	exec(e, `UPDATE partner SET net_days = $3, discount_days = $4, discount_rate = $5::text::numeric WHERE tenant_id = $1 AND number = $2`, e.Tenant, partner, net, days, rate)
}

func day(offset int) string { return time.Now().AddDate(0, 0, offset).Format("20060102") }

// setIn ändert Zellen einer benannten Tabelle.
func setIn(d *txntest.Dialog, table string, args ...any) map[string][][]string {
	t := d.Table(table)
	rows := [][]string{}
	for _, r := range t.Rows {
		rows = append(rows, slices.Clone(r))
	}
	for i := 0; i < len(args); i += 3 {
		for col, c := range t.Columns {
			if c.Field == args[i+1] {
				rows[args[i].(int)][col] = args[i+2].(string)
			}
		}
	}
	return map[string][][]string{table: rows}
}

// mixed ist eine Faktura über 119,00 + 107,00 mit zwei Steuersätzen.
func mixed(e *txntest.Env) string {
	e.T.Helper()
	n := so(e, pos{material: "SVC", quantity: "1", price: "100"}, pos{material: "SVC", quantity: "1", price: "100"})
	book(e, "VL01N", n, nil)
	return book(e, "VF01", n, nil, 1, "tax_code", "A07")
}

func reconcile(e *txntest.Env, code, date string, accounts ...string) {
	e.T.Helper()
	d := e.Start(code).Do("EXECUTE", fields{"date": date, "currency": "EUR"}, nil).WantOK(code)
	got := e.Scalar(`SELECT coalesce(sum(CASE i.side WHEN 'DEBIT' THEN i.amount ELSE -i.amount END), 0) FROM gl_item i JOIN gl_account a ON a.id = i.account_id
		JOIN gl_document g ON g.id = i.document_id WHERE a.number = ANY($1) AND g.posting_date <= to_date($2, 'YYYYMMDD')`, accounts, date)
	want := strings.Replace(d.Field("sum_open"), ",", ".", 1)
	if code == "FBL1N" { // Verbindlichkeiten stehen im Haben
		if want = "-" + want; strings.HasPrefix(want, "--") {
			want = want[2:]
		}
	}
	if strings.TrimSuffix(strings.TrimPrefix(got, "-"), ".00") == "0" {
		got = "0.00"
	}
	if strings.TrimPrefix(want, "-") == "0.00" {
		want = "0.00"
	}
	if got != want {
		e.T.Errorf("%s zum %s: Liste %s, Konten %s", code, date, want, got)
	}
}

func TestSkontoMitSteuerkorrektur(t *testing.T) {
	e := newEnv(t)
	terms(e, "K1", 30, 10, "3")
	number := mixed(e)
	doc := e.Start("VF01").Do("ENTER", fields{"document_number": number}, nil).WantOK("Faktura")
	if doc.Field("due_date") != day(30) || doc.Field("discount_date") != day(10) || doc.Field("discount_rate") != "3,00" {
		t.Errorf("Bedingungen: %s %s %s", doc.Field("due_date"), doc.Field("discount_date"), doc.Field("discount_rate"))
	}
	// Spätere Änderungen am Partner wirken nicht auf gebuchte Rechnungen.
	terms(e, "K1", 0, 0, "0")

	d := pay(e, "F-28", "K1").Do("ALL", nil, nil).WantOK("Vorschlag")
	if r := d.Table("items").Rows[0]; r[8] != "219,22" || r[9] != "6,78" || d.Field("total") != "219,22" {
		t.Fatalf("Vorschlag %q, Zahlbetrag %s", r, d.Field("total"))
	}
	late := pay(e, "F-28", "K1").Do("ALL", fields{"posting_date": day(11)}, nil).WantOK("nach der Frist")
	if r := late.Table("items").Rows[0]; r[8] != "226,00" || r[9] != "" {
		t.Errorf("nach der Frist: %q", r)
	}
	late.Do("ENTER", fields{"posting_date": day(11)}, set(late, 0, "amount", "219,22", 0, "discount", "6,78")).WantOK("Kulanz")
	if !strings.Contains(late.Msg("W"), "vereinbarte Skonto 0,00") {
		t.Errorf("Warnung fehlt: %q", late.Msg("W"))
	}
	late.Do("SAVE", nil, set(late, 0, "amount", "219,23", 0, "discount", "6,78")).WantError("höher als der offene Betrag", "zu viel")
	late.Do("SAVE", nil, set(late, 0, "amount", "", 0, "discount", "6,78")).WantError("nur zusammen", "Skonto allein")

	d.Do("SAVE", nil, nil).WantOK("buchen")
	// 6,78 brutto: 3 % aus 19,00 und 7,00 Steuer sind 0,57 und 0,21.
	for account, want := range map[string]string{"1020": "219.22", "1110": "0.00", "4020": "6.00", "2050": "-25.22"} {
		if got := saldo(e, account); got != want {
			t.Errorf("Konto %s: %s statt %s", account, got, want)
		}
	}
	reversePosting(e, e.Scalar(lastPayment))
	if got := saldo(e, "4020") + saldo(e, "2050") + saldo(e, "1110"); got != "0.00-26.00226.00" {
		t.Errorf("nach Storno: %s", got)
	}
}

// Viele kleine Skonti dürfen die Steuer weder über- noch unterkorrigieren.
func TestSkontoRundungInRaten(t *testing.T) {
	e := newEnv(t)
	mixed(e)
	for range 7 {
		d := pay(e, "F-28", "K1")
		d.Do("SAVE", nil, set(d, 0, "amount", "31,95", 0, "discount", "0,33")).WantOK("Rate")
	}
	d := pay(e, "F-28", "K1")
	if open := d.Table("items").Rows[0][6]; open != "0,04" {
		t.Fatalf("Rest %s", open)
	}
	d.Do("SAVE", nil, set(d, 0, "amount", "0,01", 0, "discount", "0,03")).WantOK("Rest")
	// Skonto gesamt 2,34: Steueranteile 2,34·19/226 = 0,20 und 2,34·7/226 = 0,07.
	if got := saldo(e, "1110") + " " + saldo(e, "4020") + " " + saldo(e, "2050"); got != "0.00 2.07 -25.73" {
		t.Errorf("Forderung, Skonto, Steuer: %s", got)
	}
}

func TestSkontoLieferant(t *testing.T) {
	e := newEnv(t)
	terms(e, "L1", 14, 7, "2")
	n := po(e, pos{material: "M1", quantity: "10", price: "10"})
	book(e, "MIGO", n, nil)
	book(e, "MIRO", n, nil)
	pay(e, "F-53", "L1").Do("ALL", nil, nil).WantOK("Vorschlag").Do("SAVE", nil, nil).WantOK("buchen")
	for account, want := range map[string]string{"1020": "-116.62", "2010": "0.00", "5030": "-2.00", "1150": "18.62"} {
		if got := saldo(e, account); got != want {
			t.Errorf("Konto %s: %s statt %s", account, got, want)
		}
	}
	reconcile(e, "FBL1N", day(0), "2010", "1160")
}

func TestAnzahlung(t *testing.T) {
	e := newEnv(t)
	d := pay(e, "F-28", "K1")
	if !strings.Contains(d.Msg("I"), "keine offenen Rechnungen") {
		t.Errorf("Hinweis: %q", d.Msg("I"))
	}
	d.Do("SAVE", nil, nil).WantError("oder eine Anzahlung", "leer")
	d.Do("SAVE", fields{"advance": "150"}, nil).WantOK("Anzahlung")
	advance := e.Scalar(lastPayment)
	if saldo(e, "2060") != "-150.00" || saldo(e, "1020") != "150.00" {
		t.Errorf("Anzahlung %s, Bank %s", saldo(e, "2060"), saldo(e, "1020"))
	}
	number := invoiced(e)
	reconcile(e, "FBL5N", day(0), "1110", "2060")

	d = pay(e, "F-28", "K1")
	apply := func(pay, used string) map[string][][]string {
		in := set(d, 0, "amount", pay)
		in["advances"] = setIn(d, "advances", 0, "amount", used)["advances"]
		return in
	}
	d.Do("SAVE", nil, apply("100", "101")).WantError("höher als die Zahlungen", "mehr verrechnet als bezahlt")
	d.Do("SAVE", nil, apply("119", "151")).WantError("höher als der offene Betrag", "mehr als die Anzahlung")
	d.Do("SAVE", fields{"advance": "5"}, apply("119", "100")).WantError("entweder", "beides")
	d.Do("SAVE", fields{"advance": "", "posting_date": day(-1)}, apply("119", "100")).WantError("nicht vor dem Datum der Anzahlung", "Datum")
	stale := pay(e, "F-28", "K1")
	d.Do("SAVE", fields{"posting_date": day(0)}, apply("119", "100")).WantOK("verrechnen")
	if got := saldo(e, "1110") + " " + saldo(e, "2060") + " " + saldo(e, "1020"); got != "0.00 -50.00 169.00" {
		t.Errorf("Forderung, Anzahlung, Bank: %s", got)
	}
	settle := e.Scalar(lastPayment)
	d = stale
	d.Do("SAVE", nil, apply("119", "100")).WantError("inzwischen", "veralteter Stand")

	// Erst die Verrechnung, dann die Anzahlung stornieren.
	view := e.Start("FBL3N").Do("EXECUTE", fields{"account": "2060"}, nil).Pick("balances", 0)
	i := slices.IndexFunc(view.Table("postings").Rows, func(r []string) bool { return r[1]+"/"+r[2] == advance })
	view.Pick("postings", i).Do("REVERSE", nil, nil).WantError("mit Beleg "+settle+" verrechnet", "Anzahlung verrechnet")
	cancel(e, "VF01", number).WantError(settle, "Rechnung bezahlt")
	reversePosting(e, settle)
	reversePosting(e, advance)
	if got := saldo(e, "1110") + " " + saldo(e, "2060") + " " + saldo(e, "1020"); got != "119.00 0.00 0.00" {
		t.Errorf("nach beiden Stornos: %s", got)
	}
	reconcile(e, "FBL5N", day(0), "1110", "2060")
}

func TestUeberzahlungUndVerrechnungOhneGeld(t *testing.T) {
	e := newEnv(t)
	invoiced(e)
	d := pay(e, "F-28", "K1")
	d.Do("SAVE", fields{"advance": "119"}, set(d, 0, "amount", "119")).WantOK("Überzahlung")
	if !strings.Contains(d.Msg("S"), "238,00") || saldo(e, "2060") != "-119.00" {
		t.Errorf("Meldung %q, Anzahlung %s", d.Msg("S"), saldo(e, "2060"))
	}
	invoiced(e)
	d = pay(e, "F-28", "K1")
	in := set(d, 0, "amount", "119")
	in["advances"] = setIn(d, "advances", 0, "amount", "119")["advances"]
	d.Do("SAVE", fields{"account": ""}, in).WantOK("ohne Geldkonto verrechnen")
	if !strings.Contains(d.Msg("S"), "Verrechnung mit Beleg") || saldo(e, "2060") != "0.00" || saldo(e, "1020") != "238.00" {
		t.Errorf("Meldung %q, Anzahlung %s, Bank %s", d.Msg("S"), saldo(e, "2060"), saldo(e, "1020"))
	}
	flow := e.Start("FBL5N").Do("EXECUTE", fields{"scope": "ALL"}, nil).WantOK("alle")
	if n := len(flow.Table("items").Rows); n != 3 {
		t.Fatalf("%d Posten statt 3: %q", n, flow.Table("items").Rows)
	}
	i := slices.IndexFunc(flow.Table("items").Rows, func(r []string) bool { return r[2] == "Rechnung" })
	flow.Pick("items", i).WantOK("Belegfluss").Do("BACK", nil, nil).WantOK("zurück")
	if flow.S.ID != "FBL5N.1" {
		t.Errorf("Maske %s", flow.S.ID)
	}
}

// Anzahlung verrechnen und stornieren gleichzeitig: Es gilt genau eines.
func TestVerrechnungGegenStorno(t *testing.T) {
	e := newEnv(t)
	pay(e, "F-28", "K1").Do("SAVE", fields{"advance": "119"}, nil).WantOK("Anzahlung")
	invoiced(e)
	for range 3 {
		d, second := pay(e, "F-28", "K1"), pay(e, "F-28", "K1")
		in := set(d, 0, "amount", "119")
		in["advances"] = setIn(d, "advances", 0, "amount", "119")["advances"]
		view := e.Start("FBL3N").Do("EXECUTE", fields{"account": "2060"}, nil).Pick("balances", 0)
		view.Pick("postings", 0).Do("REVERSE", nil, nil).WantOK("Storno öffnen")
		var wg sync.WaitGroup
		wg.Go(func() { d.Do("SAVE", nil, in) })
		wg.Go(func() { second.Do("SAVE", nil, in) })
		wg.Go(func() { view.Do("SAVE", nil, nil) })
		wg.Wait()
		ok := 0
		for _, x := range []*txntest.Dialog{d, second, view} {
			if x.Msg("S") != "" {
				ok++
			}
		}
		if ok != 1 {
			t.Fatalf("%d von 3 erfolgreich: %q %q %q", ok, d.Msg("E"), second.Msg("E"), view.Msg("E"))
		}
		if view.Msg("S") != "" { // Anzahlung ist weg, neue anlegen
			break
		}
		reverseOn(e, "2060", e.Scalar(lastPayment)) // eine reine Verrechnung berührt kein Geldkonto
	}
	reconcile(e, "FBL5N", day(0), "1110", "2060")
}

// Der Stand zum Stichtag folgt den Buchungsdaten, auch über Stornos hinweg.
func TestOffenePostenStichtag(t *testing.T) {
	e := newEnv(t)
	terms(e, "K1", 10, 0, "0")
	n := so(e, pos{material: "SVC", quantity: "1", price: "100"})
	book(e, "VL01N", n, fields{"posting_date": day(-40)})
	number := book(e, "VF01", n, fields{"document_date": day(-30), "posting_date": day(-30)})
	d := pay(e, "F-28", "K1")
	d.Do("SAVE", fields{"posting_date": day(-10), "advance": "7"}, set(d, 0, "amount", "50")).WantOK("Teilzahlung")
	list := func(date string) *txntest.Dialog {
		return e.Start("FBL5N").Do("EXECUTE", fields{"date": date, "partner": "K1"}, nil).WantOK("Liste")
	}
	for _, tc := range []struct{ date, open, overdue, days string }{
		{day(-31), "0,00", "0,00", ""}, {day(-20), "119,00", "0,00", ""}, {day(-15), "119,00", "119,00", "5"}, {day(-10), "62,00", "69,00", "10"},
	} {
		l := list(tc.date)
		if l.Field("sum_open") != tc.open || l.Field("sum_overdue") != tc.overdue {
			t.Errorf("%s: offen %s, überfällig %s", tc.date, l.Field("sum_open"), l.Field("sum_overdue"))
		}
		if i := slices.IndexFunc(l.Table("items").Rows, func(r []string) bool { return r[3] == number }); i >= 0 && l.Table("items").Rows[i][7] != tc.days {
			t.Errorf("%s: Tage %q statt %q", tc.date, l.Table("items").Rows[i][7], tc.days)
		}
		reconcile(e, "FBL5N", tc.date, "1110", "2060")
	}
	reversePosting(e, e.Scalar(lastPayment))
	cancel(e, "VF01", number).WantOK("Storno")
	for _, date := range []string{day(-10), day(-1), day(0)} {
		reconcile(e, "FBL5N", date, "1110", "2060")
	}
	if l := list(day(-1)); l.Field("sum_open") != "62,00" {
		t.Errorf("vor den Stornos: %s", l.Field("sum_open"))
	}
	e.Start("FBL5N").Do("EXECUTE", fields{"partner": "L1"}, nil).WantError("nicht vorhanden", "falsche Rolle")
	if got := fmt.Sprint(len(list(day(0)).Table("items").Rows)); got != "0" {
		t.Errorf("heute offen: %s", got)
	}
}

// Buchung im Vorjahr, Storno heute: Gebucht wird immer über den Jahreswechsel, egal
// wann der Test läuft. Im laufenden Jahr gibt es einen Beleg mit derselben Nummer.
func TestStornoNachJahreswechsel(t *testing.T) {
	e := newEnv(t)
	year := time.Now().Year()
	before, this := strconv.Itoa(year-1), strconv.Itoa(year)
	first, last := before+"0101", before+"1231"
	paid := func(date, amount string) (invoice, key string) {
		n := so(e, pos{material: "SVC", quantity: "1", price: "100"})
		book(e, "VL01N", n, fields{"posting_date": date})
		invoice = book(e, "VF01", n, fields{"document_date": date, "posting_date": date})
		d := pay(e, "F-28", "K1")
		i := slices.IndexFunc(d.Table("items").Rows, func(r []string) bool { return r[0] == invoice })
		d.Do("SAVE", fields{"posting_date": date}, set(d, i, "amount", amount)).WantOK("Teilzahlung")
		return invoice, e.Scalar(lastPayment)
	}
	invoice, old := paid(last, "50")
	_, current := paid(day(0), "20")
	if old != "2/"+before || current != "2/"+this {
		t.Fatalf("Zahlungen %s und %s", old, current)
	}

	postings := func(in fields) string {
		in["account"] = "1020"
		keys := []string{}
		for _, r := range e.Start("FBL3N").Do("EXECUTE", in, nil).WantOK("Salden").Pick("balances", 0).WantOK("Einzelposten").Table("postings").Rows {
			keys = append(keys, r[1]+"/"+r[2])
		}
		return strings.Join(keys, " ")
	}
	want(e, "beide Jahre", postings(fields{"from": first, "to": day(0)}), old+" "+current)
	want(e, "Vorjahr", postings(fields{"from": first, "to": last}), old)
	want(e, "Vorschlag laufendes Jahr", postings(fields{}), current)

	reversePosting(e, old)
	cancel(e, "VF01", invoice).WantOK("Storno")
	reversal := e.Scalar(`SELECT r.number || '/' || r.fiscal_year FROM gl_document r JOIN gl_document d ON d.id = r.reversal_of
		WHERE d.number || '/' || d.fiscal_year = $1`, old)
	want(e, "Storno", reversal, "3/"+this)
	want(e, "Vorjahr nach Storno", postings(fields{"from": first, "to": last}), old)
	want(e, "laufendes Jahr nach Storno", postings(fields{}), current+" "+reversal)
	want(e, "beide Jahre, Paar ausgeblendet", postings(fields{"from": first, "to": day(0)}), current)
	want(e, "beide Jahre, Paar eingeblendet", postings(fields{"from": first, "to": day(0), "reversed": "SHOW"}), old+" "+current+" "+reversal)

	for date, open := range map[string]string{last: "69,00", day(0): "99,00"} {
		l := e.Start("FBL5N").Do("EXECUTE", fields{"date": date, "partner": "K1"}, nil).WantOK("Liste")
		want(e, "offen zum "+date, l.Field("sum_open"), open)
		reconcile(e, "FBL5N", date, "1110", "2060")
	}
}

// Rechnungen aus der Zeit vor den Zahlungsbedingungen sind sofort fällig.
func TestAltbestandOhneFaelligkeit(t *testing.T) {
	e := newEnv(t)
	number := invoiced(e)
	e.Tx(func(ctx context.Context, tx pgx.Tx) error { // eine Transaktion: andere Tests sehen den Trigger immer
		for _, sql := range []string{`ALTER TABLE invoice DISABLE TRIGGER invoice_immutable`, `UPDATE invoice SET due_date = NULL`, `ALTER TABLE invoice ENABLE TRIGGER invoice_immutable`} {
			if _, err := tx.Exec(ctx, sql); err != nil {
				return err
			}
		}
		return nil
	})
	if d := e.Start("VF01").Do("ENTER", fields{"document_number": number}, nil).WantOK("Faktura"); d.Field("due_date") != day(0) {
		t.Errorf("fällig %s", d.Field("due_date"))
	}
	if r := pay(e, "F-28", "K1").Table("items").Rows[0]; r[2] != day(0) || r[7] != "" {
		t.Errorf("offener Posten %q", r)
	}
}
