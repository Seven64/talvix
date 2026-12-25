package finance_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/finance"
	"github.com/talvix/server/internal/txn"
	"github.com/talvix/server/internal/txn/txntest"
)

const (
	bank    = "1020"
	revenue = "4010"
)

func newEnv(t *testing.T) *txntest.Env {
	r := txn.NewRegistry()
	finance.Register(r)
	return txntest.New(t, r)
}

// withAccounts liefert einen Mandanten mit Startkontenplan.
func withAccounts(t *testing.T) *txntest.Env {
	e := newEnv(t)
	e.Start("FB50").Do("ACCOUNTS_INIT", nil, nil).WantOK("Startkontenplan")
	return e
}

func items(rows ...[]string) map[string][][]string { return map[string][][]string{"items": rows} }

// row ist eine Zeile in Spaltenreihenfolge der Belegmaske.
func row(account, debit, credit, text string) []string {
	return []string{"", account, "", debit, credit, text}
}

func head(date, currency string) map[string]string {
	return map[string]string{"document_date": date, "posting_date": date, "currency": currency, "header_text": "Kopf " + date}
}

func post(e *txntest.Env, date, currency, debit, credit, amount string) {
	e.T.Helper()
	e.Start("FB50").Do("SAVE", head(date, currency), items(row(debit, amount, "", ""), row(credit, "", amount, ""))).WantOK("buchen " + date)
}

func offers(s *txn.Screen, code string) bool {
	return slices.ContainsFunc(s.Status.Functions, func(f txn.Function) bool { return f.Code == code && f.Enabled })
}

func wantRow(t *testing.T, tab txn.Table, i int, want ...string) {
	t.Helper()
	if i >= len(tab.Rows) || !slices.Equal(tab.Rows[i], want) {
		t.Errorf("%s Zeile %d: erwartet %q, Tabelle %q", tab.Name, i, want, tab.Rows)
	}
}

func execute(e *txntest.Env, from, to, currency, account string) *txntest.Dialog {
	e.T.Helper()
	return e.Start("FBL3N").Do("EXECUTE", map[string]string{"from": from, "to": to, "currency": currency, "account": account}, nil).WantOK("Salden")
}

func TestBuchen(t *testing.T) {
	e := withAccounts(t)
	d := e.Start("FB50")
	if today := time.Now().Format("20060102"); d.Field("posting_date") != today || d.Field("document_date") != today {
		t.Error("Datum ist nicht mit heute vorbelegt")
	}
	pos := items(row(bank, "1.234,50", "", "Eingang"), row("", "", "", ""), row(revenue, "", "1234.5", ""))
	h := head("20260315", "EUR")
	h["reference"] = "R-1"

	d.Do("ENTER", h, pos).WantOK("prüfen")
	if d.Field("sum_debit") != "1234,50" || d.Field("difference") != "0,00" {
		t.Errorf("Summen: %s / %s", d.Field("sum_debit"), d.Field("difference"))
	}
	wantRow(t, d.Table("items"), 0, "1", bank, "Bank", "1234,50", "", "Eingang")
	if n := e.Scalar(`SELECT count(*) FROM gl_document`); n != "0" {
		t.Fatal("ENTER hat gebucht")
	}
	d.Do("SAVE", h, pos).WantOK("buchen")
	if !strings.Contains(d.Msg("S"), "1/2026") {
		t.Errorf("Meldung: %q", d.Msg("S"))
	}
	if d.Field("reference") != "" || d.Table("items").Rows[0][1] != "" {
		t.Error("Maske ist nach dem Buchen nicht leer")
	}
	if got := e.Scalar(`SELECT string_agg(pos||side||amount||text, ',' ORDER BY pos) FROM gl_item`); got != "1DEBIT1234.50Eingang,2CREDIT1234.50" {
		t.Errorf("Positionen: %s", got)
	}
	if got := e.Scalar(`SELECT fiscal_year||number||reference||currency FROM gl_document`); got != "20261R-1EUR" {
		t.Errorf("Kopf: %s", got)
	}
	if n := e.Scalar(`SELECT count(*) FROM audit_log WHERE action='create' AND obj_type='gl_document' AND obj_id='1/2026'`); n != "1" {
		t.Errorf("Audit: %s", n)
	}

	// Ein Fehlversuch darf keine Lücke lassen; jedes Jahr zählt für sich.
	d.Do("SAVE", h, items(row(bank, "1", "", ""), row(revenue, "", "2", ""))).WantError("Differenz -1,00", "unausgeglichen")
	post(e, "20260316", "EUR", bank, revenue, "1")
	post(e, "20270101", "EUR", bank, revenue, "1")
	if got := e.Scalar(`SELECT string_agg(number||'/'||fiscal_year, ',' ORDER BY fiscal_year, number) FROM gl_document`); got != "1/2026,2/2026,1/2027" {
		t.Errorf("Nummern: %s", got)
	}
}

func TestBuchenPrueftEingaben(t *testing.T) {
	e := withAccounts(t)
	e.Tx(func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE gl_account SET blocked = true WHERE tenant_id = $1 AND number = '5210'`, e.Tenant)
		return err
	})
	d, h := e.Start("FB50"), head("20260315", "EUR")
	ok := row(revenue, "", "5", "")
	for _, tc := range []struct {
		want string
		row  []string
	}{
		{"Konto fehlt", row("", "5", "", "")},
		{"nicht vorhanden", row("9999", "5", "", "")},
		{"gesperrt", row("5210", "5", "", "")},
		{"entweder Soll oder Haben", row(bank, "5", "5", "")},
		{"entweder Soll oder Haben", row(bank, "0", "", "")},
		{"keine gültige Zahl", row(bank, "-5", "", "")},
		{"Zeile 1, Soll: „abc“ ist keine gültige Zahl", row(bank, "abc", "", "")},
		{"Zeile 1, Haben: „1x“ ist keine gültige Zahl", row(bank, "", "1x", "")},
		{"Zeile 1, Konto: nur Ziffern", row("10a0", "5", "", "")},
		{"Nachkommastellen", row(bank, "5,001", "", "")},
	} {
		d.Do("ENTER", h, items(tc.row, ok)).WantError(tc.want, tc.want)
	}
	// Die Meldung nennt die sichtbare Zeile, nicht die vom Client gesendete Spalte „pos".
	d.Do("ENTER", h, items(row("", "", "", ""), []string{"7", "9999", "", "5", "", ""})).WantError("Position 2:", "Zeilennummer")
	d.Do("SAVE", h, items(row(bank, "5", "", ""))).WantError("mindestens zwei", "eine Position")
	d.Do("SAVE", h, items()).WantError("mindestens zwei", "keine Position")
	d.Do("ENTER", head("20260231", "EUR"), items(ok)).WantError("kein gültiges Datum", "Datum")
	d.Do("ENTER", head("", "EUR"), items(ok)).WantError("Belegdatum ist Pflicht", "leeres Datum")
	d.Do("ENTER", head("20260315", "XXX"), items(ok)).WantError("Währung", "Währung")
	if n := e.Scalar(`SELECT count(*) FROM gl_document`); n != "0" {
		t.Errorf("trotz Fehlern gebucht: %s", n)
	}
	if v, err := d.Help("gl_account", "miete"); err != nil || len(v) != 0 {
		t.Errorf("gesperrtes Konto in der Wertehilfe: %v %v", v, err)
	}
	if v, err := e.Start("FBL3N").Help("gl_account_all", "miete"); err != nil || len(v) != 1 {
		t.Errorf("Wertehilfe mit gesperrten Konten: %v %v", v, err)
	}
}

func TestKontoAnlegen(t *testing.T) {
	e := newEnv(t)
	d := e.Start("FB50")
	h, pos := head("20260315", "CHF"), items(row("7000", "12,5", "", "bleibt"))
	d.Do("ACCOUNT_NEW", h, pos).WantOK("öffnen")
	account := func(number, name, kind string) map[string]string {
		return map[string]string{"number": number, "name": name, "kind": kind}
	}
	for _, n := range []string{"", "123"} {
		d.Do("SAVE", account(n, "Test", "ASSET"), nil).WantError("4 bis 10 Ziffern", n)
	}
	for _, n := range []string{"12a4", "١٢٣٤"} {
		d.Do("SAVE", account(n, "Test", "ASSET"), nil).WantError("Kontonummer: nur Ziffern", n)
	}
	d.Do("SAVE", account("7000", "", "ASSET"), nil).WantError("Bezeichnung ist Pflicht", "Name")
	d.Do("SAVE", account("7000", "Test", ""), nil).WantError("Kontenart", "Art")
	d.Do("ENTER", account("7000", "Test", "ASSET"), nil).WantOK("prüfen")
	if n := e.Scalar(`SELECT count(*) FROM gl_account`); n != "0" {
		t.Error("ENTER hat ein Konto angelegt")
	}
	d.Do("SAVE", account("7000", "Test", "ASSET"), nil).WantOK("anlegen")
	if d.Field("currency") != "CHF" || d.Field("header_text") != "Kopf 20260315" {
		t.Error("Kopfeingaben gingen verloren")
	}
	wantRow(t, d.Table("items"), 0, "1", "7000", "", "12,5", "", "bleibt")
	if got := e.Scalar(`SELECT number||name||kind FROM gl_account`); got != "7000TestASSET" {
		t.Errorf("Konto: %s", got)
	}
	if n := e.Scalar(`SELECT count(*) FROM audit_log WHERE action='create' AND obj_type='gl_account' AND obj_id='7000'`); n != "1" {
		t.Errorf("Audit: %s", n)
	}
	d.Do("ACCOUNT_NEW", h, pos).Do("SAVE", account("7000", "Doppelt", "ASSET"), nil).WantError("bereits vorhanden", "doppelt")
	d.Do("BACK", nil, nil)
	if d.Closed || d.Table("items").Rows[0][5] != "bleibt" {
		t.Error("Zurück verwirft die Belegeingaben")
	}
}

func TestStartkontenplanGleichzeitig(t *testing.T) {
	e := newEnv(t)
	dialogs := make([]*txntest.Dialog, 4)
	for i := range dialogs {
		dialogs[i] = e.Start("FB50")
		if !offers(dialogs[i].S, "ACCOUNTS_INIT") {
			t.Fatal("Startkontenplan wird ohne Konten nicht angeboten")
		}
	}
	var wg sync.WaitGroup
	for _, d := range dialogs {
		wg.Go(func() { d.Do("ACCOUNTS_INIT", nil, nil) })
	}
	wg.Wait()
	created := 0
	for _, d := range dialogs {
		d.WantOK("Startkontenplan")
		if d.Msg("S") != "" {
			created++
		}
		if offers(d.S, "ACCOUNTS_INIT") {
			t.Error("Startkontenplan wird trotz Konten angeboten")
		}
	}
	accounts := e.Scalar(`SELECT count(*) FROM gl_account`)
	if created != 1 || accounts != "25" || e.Scalar(`SELECT count(*) FROM audit_log WHERE obj_type='gl_account'`) != accounts {
		t.Errorf("%d-mal angelegt, %s Konten", created, accounts)
	}
}

func TestSaldenJahreswechselUndWaehrung(t *testing.T) {
	e := withAccounts(t)
	post(e, "20251231", "EUR", bank, revenue, "100")
	post(e, "20260101", "EUR", bank, revenue, "20,50")
	post(e, "20261231", "EUR", revenue, bank, "0,75")
	post(e, "20270101", "EUR", bank, revenue, "1000")
	post(e, "20260601", "USD", bank, revenue, "7")

	d := execute(e, "20260101", "20261231", "EUR", "")
	if n := len(d.Table("balances").Rows); n != 2 {
		t.Errorf("%d Konten statt 2", n)
	}
	wantRow(t, d.Table("balances"), 0, bank, "Bank", "Aktiva (Vermögen)", "100,00", "20,50", "0,75", "119,75")
	wantRow(t, d.Table("balances"), 1, revenue, "Umsatzerlöse", "Ertrag", "-100,00", "0,75", "20,50", "-119,75")
	if d.Field("sum_debit") != "21,25" || d.Field("sum_credit") != "21,25" || d.Field("sum_closing") != "0,00" {
		t.Error("Summen falsch")
	}

	d.Pick("balances", 0).WantOK("Einzelposten")
	p := d.Table("postings")
	wantRow(t, p, 0, "20260101", "1", "2026", "Kopf 20260101", "20,50", "", "120,50")
	wantRow(t, p, 1, "20261231", "2", "2026", "Kopf 20261231", "", "0,75", "119,75")
	if len(p.Rows) != 2 || d.Field("sum_opening") != "100,00" || d.Field("sum_closing") != "119,75" {
		t.Errorf("Einzelposten: %v", p.Rows)
	}

	wantRow(t, execute(e, "20260101", "20261231", "USD", "").Table("balances"), 0, bank, "Bank", "Aktiva (Vermögen)", "0,00", "7,00", "0,00", "7,00")
	// Nur Anfangssaldo, keine Bewegung im Zeitraum.
	wantRow(t, execute(e, "20280101", "20281231", "USD", "").Table("balances"), 0, bank, "Bank", "Aktiva (Vermögen)", "7,00", "0,00", "0,00", "7,00")
	// Angegebenes Konto erscheint auch ohne Bewegung.
	wantRow(t, execute(e, "20260101", "20261231", "EUR", "1010").Table("balances"), 0, "1010", "Kasse", "Aktiva (Vermögen)", "0,00", "0,00", "0,00", "0,00")

	d = e.Start("FBL3N")
	d.Do("ENTER", map[string]string{"account": "Bank"}, nil).WantError("Kontonummer: nur Ziffern", "Konto als Text")
	d.Do("ENTER", map[string]string{"account": "9999"}, nil).WantError("nicht vorhanden", "Konto")
	d.Do("ENTER", map[string]string{"account": "", "from": "20270101", "to": "20260101"}, nil).WantError("liegt vor", "Zeitraum")
}

func TestEinzelpostenGekuerzt(t *testing.T) {
	e := withAccounts(t)
	e.Tx(func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `WITH d AS (INSERT INTO gl_document (tenant_id, fiscal_year, number, document_date, posting_date, currency, created_by)
				VALUES ($1, 2026, '1', '2026-02-01', '2026-02-01', 'EUR', 'test') RETURNING id)
			INSERT INTO gl_item (tenant_id, document_id, pos, account_id, side, amount)
			SELECT $1, d.id, n, a.id, CASE WHEN n <= 501 THEN 'DEBIT' ELSE 'CREDIT' END, CASE WHEN n <= 501 THEN 1 ELSE 501 END
			FROM d, generate_series(1, 502) n JOIN gl_account a ON a.tenant_id = $1 AND a.number = CASE WHEN n <= 501 THEN '1020' ELSE '4010' END`, e.Tenant)
		return err
	})
	d := execute(e, "20260101", "20261231", "EUR", bank).Pick("balances", 0).WantOK("Einzelposten")
	rows := d.Table("postings").Rows
	if len(rows) != 500 || rows[499][6] != "500,00" || d.Field("sum_closing") != "501,00" || !strings.Contains(d.Msg("W"), "500 von 501") {
		t.Errorf("%d Zeilen, Endsaldo %s, Hinweis %q", len(rows), d.Field("sum_closing"), d.Msg("W"))
	}
}

// openDocument öffnet den einzigen Bankposten des Jahres 2026 in der Beleganzeige.
func openDocument(e *txntest.Env) *txntest.Dialog {
	e.T.Helper()
	return execute(e, "20260101", "20261231", "EUR", bank).Pick("balances", 0).WantOK("Konto").Pick("postings", 0).WantOK("Beleg")
}

func TestBelegUndStorno(t *testing.T) {
	e := withAccounts(t)
	post(e, "20260315", "EUR", bank, revenue, "50")
	d := openDocument(e)
	wantRow(t, d.Table("items"), 0, "1", bank, "Bank", "50,00", "", "")
	wantRow(t, d.Table("items"), 1, "2", revenue, "Umsatzerlöse", "", "50,00", "")

	// Zurück geht je eine Ebene höher.
	for _, id := range []string{"FBL3N.2", "FBL3N.1"} {
		if d.Do("BACK", nil, nil); d.Closed || d.S.ID != id {
			t.Fatalf("Zurück: Maske %s statt %s", d.S.ID, id)
		}
	}
	if d.Do("BACK", nil, nil); !d.Closed {
		t.Error("Zurück beendet die erste Maske nicht")
	}

	d = openDocument(e)
	d.Do("REVERSE", nil, nil).WantOK("Bestätigung")
	if n := e.Scalar(`SELECT count(*) FROM gl_document`); n != "1" {
		t.Fatal("Storno ohne Bestätigung gebucht")
	}
	d.Do("SAVE", map[string]string{"reversal_date": "20260314"}, nil).WantError("nicht vor dem Buchungsdatum", "Datum")
	d.Do("SAVE", map[string]string{"reversal_date": "20270102"}, nil).WantOK("stornieren")
	if got := e.Scalar(`SELECT header_text FROM gl_document WHERE reversal_of IS NOT NULL`); got != "Storno zu Beleg 1/2026" {
		t.Errorf("gespeicherter Kopftext: %q", got)
	}
	if d.Field("reversed_by") != "1/2027" || offers(d.S, "REVERSE") {
		t.Error("Storno ist im Beleg nicht erkennbar")
	}
	d.Do("REVERSE", nil, nil).WantError("nicht verfügbar", "zweites Storno")
	if got := e.Scalar(`SELECT string_agg(i.pos||i.side||i.amount, ',' ORDER BY i.pos) FROM gl_item i JOIN gl_document d ON d.id=i.document_id WHERE d.reversal_of IS NOT NULL`); got != "1CREDIT50.00,2DEBIT50.00" {
		t.Errorf("Gegenbeleg: %s", got)
	}
	if got := e.Scalar(`SELECT new_value->>'reversed_by' FROM audit_log WHERE action='reverse' AND obj_id='1/2026'`); got != "1/2027" {
		t.Errorf("Audit: %q", got)
	}

	s := execute(e, "20270101", "20271231", "EUR", bank)
	wantRow(t, s.Table("balances"), 0, bank, "Bank", "Aktiva (Vermögen)", "50,00", "0,00", "50,00", "0,00")
	s.Pick("balances", 0).Pick("postings", 0).WantOK("Stornobeleg")
	if got := s.Field("header_text"); got != "Storno zu Beleg 1/2026" {
		t.Errorf("Kopftext: %q", got)
	}
	if s.Field("reversal_of") != "1/2026" || offers(s.S, "REVERSE") {
		t.Error("Stornobeleg darf nicht stornierbar sein")
	}
}

func TestStornoBrauchtBuchungsrecht(t *testing.T) {
	e := withAccounts(t)
	post(e, "20260315", "EUR", bank, revenue, "50")
	reader := e.AddUser("leser")
	e.Grant(reader, "transaction", "FBL3N", "execute")
	d := e.StartAs(reader, "FBL3N").Do("EXECUTE", map[string]string{"from": "20260101", "to": "20261231"}, nil).
		Pick("balances", 0).Pick("postings", 0).WantOK("anzeigen")
	if offers(d.S, "REVERSE") {
		t.Error("Stornieren ohne Recht angeboten")
	}

	// Entzug zwischen Bestätigungsmaske und Buchung.
	d = openDocument(e).Do("REVERSE", nil, nil).WantOK("Bestätigung")
	e.Tx(func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM role_perm rp USING perm_object o WHERE o.id = rp.object_id AND o.obj_name = 'FB50' AND rp.tenant_id = $1`, e.Tenant)
		return err
	})
	d.Do("SAVE", nil, nil).WantError("Keine Berechtigung", "Entzug")
	if n := e.Scalar(`SELECT count(*) FROM gl_document`); n != "1" {
		t.Errorf("%s Belege", n)
	}
}

func TestStornoGleichzeitig(t *testing.T) {
	e := withAccounts(t)
	post(e, "20260315", "EUR", bank, revenue, "50")
	// Verschiedene Jahre: Der gemeinsame Nummernkreis reiht die Schritte dann nicht.
	dialogs := make([]*txntest.Dialog, 4)
	for i := range dialogs {
		dialogs[i] = openDocument(e).Do("REVERSE", nil, nil).WantOK("Bestätigung")
	}
	var wg sync.WaitGroup
	for i, d := range dialogs {
		wg.Go(func() { d.Do("SAVE", map[string]string{"reversal_date": fmt.Sprintf("%d0601", 2027+i%2)}, nil) })
	}
	wg.Wait()
	done := 0
	for _, d := range dialogs {
		if d.Msg("E") == "" {
			done++
		} else {
			d.WantError("storniert", "Verlierer")
		}
	}
	if n := e.Scalar(`SELECT count(*) FROM gl_document WHERE reversal_of IS NOT NULL`); done != 1 || n != "1" {
		t.Errorf("%d Erfolge, %s Stornobelege", done, n)
	}
	if n := e.Scalar(`SELECT coalesce(sum(current_nr), 0) FROM number_range WHERE obj_name IN ('GL_2027','GL_2028')`); n != "1" {
		t.Errorf("Nummernkreis hat Lücken: %s", n)
	}
}

func TestBelegeUnveraenderlich(t *testing.T) {
	e := withAccounts(t)
	post(e, "20260315", "EUR", bank, revenue, "50")
	for _, sql := range []string{`UPDATE gl_document SET header_text = 'x'`, `UPDATE gl_item SET amount = 1`} {
		err := e.Pool.WithTenant(context.Background(), e.Tenant, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), sql)
			return err
		})
		if err == nil || !strings.Contains(err.Error(), "unveraenderlich") {
			t.Errorf("%s: %v", sql, err)
		}
	}
}

func TestFremderMandant(t *testing.T) {
	a := withAccounts(t)
	post(a, "20260315", "EUR", bank, revenue, "50")
	b := newEnv(t)
	d := b.Start("FB50")
	if !offers(d.S, "ACCOUNTS_INIT") {
		t.Error("fremde Konten zählen mit")
	}
	d.Do("ENTER", head("20260315", "EUR"), items(row(bank, "1", "", ""))).WantError("nicht vorhanden", "fremdes Konto")
	if v, err := d.Help("gl_account", ""); err != nil || len(v) != 0 {
		t.Errorf("fremde Konten in der Wertehilfe: %v %v", v, err)
	}
	if rows := execute(b, "20260101", "20261231", "EUR", "").Table("balances").Rows; len(rows) != 0 {
		t.Errorf("fremde Salden: %v", rows)
	}
}
