package finance_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/txn"
	"github.com/talvix/server/internal/txn/txntest"
)

func setPeriods(e *txntest.Env, year, state string) *txntest.Dialog {
	e.T.Helper()
	d := e.Start("OB52").Do("ENTER", map[string]string{"year": year}, nil).WantOK("Jahr laden")
	args := []any{}
	for n := 1; n <= 12; n++ {
		args = append(args, n, state)
	}
	return d.Do("SAVE", nil, states(d, args...))
}

func testRun(e *txntest.Env, year string) *txntest.Dialog {
	e.T.Helper()
	return e.Start("FAGLGVTR").Do("EXECUTE", map[string]string{"year": year}, nil).WantOK("Testlauf " + year)
}

func hasRow(tab txn.Table, want ...string) bool {
	return slices.ContainsFunc(tab.Rows, func(r []string) bool { return slices.Equal(r, want) })
}

func balanceOf(e *txntest.Env, account, until string) string {
	return e.Scalar(`SELECT coalesce(sum(CASE i.side WHEN 'DEBIT' THEN i.amount ELSE -i.amount END), 0) FROM gl_item i
		JOIN gl_document d ON d.id = i.document_id JOIN gl_account a ON a.id = i.account_id
		WHERE a.number = $1 AND d.currency = 'EUR' AND d.posting_date <= $2::text::date`, account, until)
}

func TestJahresabschluss(t *testing.T) {
	e := withAccounts(t)
	post(e, "20240301", "EUR", bank, revenue, "1000")
	post(e, "20240401", "EUR", "5210", bank, "300")
	post(e, "20240501", "USD", "5210", bank, "40")
	post(e, "20250105", "EUR", bank, revenue, "50")

	// Hindernisse: offene Perioden, laufendes Jahr, offenes Vorjahr
	d := testRun(e, "2024")
	if !strings.Contains(d.Msg("W"), "0 von 12") || offers(d.S, "SAVE") {
		t.Errorf("offene Perioden: %q", d.Msg("W"))
	}
	setPeriods(e, "2025", "LOCKED").WantOK("sperren")
	if d := testRun(e, "2025"); !strings.Contains(d.Msg("W"), "Geschäftsjahr 2024 enthält Buchungen") || offers(d.S, "SAVE") {
		t.Errorf("offenes Vorjahr: %q", d.Msg("W"))
	}
	if d := testRun(e, "2199"); !strings.Contains(d.Msg("W"), "noch nicht beendet") {
		t.Errorf("Zukunft: %q", d.Msg("W"))
	}

	setPeriods(e, "2024", "LOCKED").WantOK("sperren")
	d = testRun(e, "2024")
	wantRow(t, d.Table("totals"), 0, "EUR", "1000,00", "300,00", "700,00", "700,00", "0,00", "0,00", "700,00")
	wantRow(t, d.Table("totals"), 1, "USD", "0,00", "40,00", "-40,00", "-40,00", "0,00", "0,00", "-40,00")
	if n := e.Scalar(`SELECT count(*) FROM gl_document`); n != "4" {
		t.Fatal("Testlauf hat gebucht")
	}
	d.Do("SAVE", nil, nil).WantOK("abschließen")
	if !strings.Contains(d.Msg("S"), "Abschlussbelege: 2") || d.Field("status") != "Abgeschlossen" {
		t.Errorf("Meldung %q", d.Msg("S"))
	}
	// GuV bleibt lesbar, die Bilanz zeigt den Vortrag statt des offenen Ergebnisses.
	wantRow(t, d.Table("totals"), 0, "EUR", "1000,00", "300,00", "700,00", "700,00", "0,00", "700,00", "0,00")
	if !hasRow(d.Table("balance_sheet"), "EUR", "Eigenkapital", "3020", "Ergebnisvortrag", "700,00") ||
		!hasRow(d.Table("profit_loss"), "EUR", "Aufwand", "5210", "Miete", "300,00") {
		t.Errorf("Bilanz %q, GuV %q", d.Table("balance_sheet").Rows, d.Table("profit_loss").Rows)
	}
	if got := e.Scalar(`SELECT string_agg(header_text||posting_date||currency, ',' ORDER BY currency) FROM gl_document WHERE header_text LIKE 'Jahres%'`); got !=
		"Jahresabschluss 20242024-12-31EUR,Jahresabschluss 20242024-12-31USD" {
		t.Errorf("Belege: %s", got)
	}
	// Erfolgskonten beginnen das Folgejahr mit 0.
	wantRow(t, execute(e, "20250101", "20251231", "EUR", revenue).Table("balances"), 0, revenue, "Umsatzerlöse", "Ertrag", "0,00", "0,00", "50,00", "-50,00")

	// Sperren bleiben zu, auch im Einzelnen; kein Einzelstorno des Abschlussbelegs.
	setPeriods(e, "2024", "OPEN").WantError("Geschäftsjahr 2024 ist abgeschlossen", "OB52")
	e.Start("FB50").Do("SAVE", head("20241231", "EUR"), items(row(bank, "1", "", ""), row(revenue, "", "1", ""))).WantError("gesperrt", "FB50")
	// Ein früheres, leeres Jahr ist mit zu: Sonst änderte sich der Vortrag nachträglich.
	e.Start("FB50").Do("SAVE", head("20230615", "EUR"), items(row(bank, "1", "", ""), row(revenue, "", "1", ""))).WantError("Geschäftsjahr 2024 ist abgeschlossen", "Vorjahr")
	doc := execute(e, "20240101", "20241231", "EUR", "3020").Pick("balances", 0).Pick("postings", 0).WantOK("Abschlussbeleg")
	if offers(doc.S, "REVERSE") || doc.Field("origin") != "Jahresabschluss 2024" {
		t.Errorf("Abschlussbeleg stornierbar, Ursprung %q", doc.Field("origin"))
	}

	// Rücknahme nur in umgekehrter Reihenfolge.
	testRun(e, "2025").Do("SAVE", nil, nil).WantOK("2025 abschließen")
	if got := balanceOf(e, "3020", "20251231"); got != "-750.00" {
		t.Errorf("Vortrag 2025: %s", got)
	}
	d = testRun(e, "2024")
	d.Do("REOPEN", nil, nil).WantError("Geschäftsjahr 2025 ist ebenfalls abgeschlossen", "Reihenfolge")
	testRun(e, "2025").Do("REOPEN", nil, nil).WantOK("öffnen").Do("SAVE", nil, nil).WantOK("2025 zurücknehmen")
	d.Do("REOPEN", nil, nil).WantOK("öffnen").Do("SAVE", nil, nil).WantOK("zurücknehmen")
	if !strings.Contains(d.Msg("S"), "Gegenbelege: 2") || balanceOf(e, "3020", "20251231") != "0.00" || balanceOf(e, revenue, "20241231") != "-1000.00" {
		t.Errorf("Rücknahme: %q", d.Msg("S"))
	}
	wantRow(t, d.Table("totals"), 0, "EUR", "1000,00", "300,00", "700,00", "700,00", "0,00", "0,00", "700,00")

	// Danach: öffnen, nachbuchen, neu abschließen.
	setPeriods(e, "2024", "OPEN").WantOK("wieder öffnen")
	post(e, "20241230", "EUR", bank, revenue, "1")
	setPeriods(e, "2024", "LOCKED").WantOK("sperren")
	testRun(e, "2024").Do("SAVE", nil, nil).WantOK("erneut abschließen")
	if got := balanceOf(e, "3020", "20241231"); got != "-701.00" {
		t.Errorf("Vortrag nach erneutem Abschluss: %s", got)
	}
	if got := e.Scalar(`SELECT string_agg(action||obj_id, ',' ORDER BY id) FROM audit_log WHERE obj_type = 'fiscal_year'`); got != "close2024,close2025,reopen2025,reopen2024,close2024" {
		t.Errorf("Audit: %s", got)
	}
	if rows := e.Start("FAGLGVTR").Table("closings").Rows; len(rows) != 3 || rows[1][1] != "Abgeschlossen" || rows[2][1] != "Zurückgenommen" || !strings.Contains(rows[1][2], "tester") {
		t.Errorf("Liste: %q", rows)
	}
}

func TestJahresabschlussSonderfaelle(t *testing.T) {
	e := withAccounts(t)
	// Jahr ohne Erfolgskonten: abgeschlossen, aber ohne Beleg
	post(e, "20230301", "EUR", bank, "1010", "10")
	setPeriods(e, "2023", "LOCKED").WantOK("sperren")
	d := testRun(e, "2023").Do("SAVE", nil, nil).WantOK("abschließen")
	if !strings.Contains(d.Msg("S"), "Abschlussbelege: 0") {
		t.Errorf("%q", d.Msg("S"))
	}
	// Ergebnis genau null: Beleg ohne Vortragszeile
	post(e, "20240301", "EUR", "5210", revenue, "10")
	setPeriods(e, "2024", "LOCKED").WantOK("sperren")
	testRun(e, "2024").Do("SAVE", nil, nil).WantOK("abschließen")
	if n := e.Scalar(`SELECT count(*) FROM gl_item i JOIN fiscal_closing_document f ON f.gl_document_id = i.document_id`); n != "2" {
		t.Errorf("%s Positionen", n)
	}
	// Gesperrtes Vortragskonto wird gemeldet, nichts bleibt halb gebucht.
	post(e, "20250301", "EUR", bank, revenue, "10")
	setPeriods(e, "2025", "LOCKED").WantOK("sperren")
	d = testRun(e, "2025")
	e.Tx(func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE gl_account SET blocked = true WHERE number = '3020'`)
		return err
	})
	d.Do("SAVE", nil, nil).WantError("Konto 3020 für „Ergebnisvortrag“ ist gesperrt", "Vortragskonto")
	if n := e.Scalar(`SELECT count(*) FROM fiscal_closing`); n != "2" {
		t.Errorf("%s Abschlüsse", n)
	}
	d.Do("ENTER", nil, nil).WantOK("Testlauf wiederholen")
	for _, sql := range []string{`DELETE FROM fiscal_closing`, `UPDATE fiscal_closing SET fiscal_year = 1`, `DELETE FROM fiscal_closing_document`} {
		err := e.Pool.WithTenant(context.Background(), e.Tenant, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), sql)
			return err
		})
		if err == nil || !strings.Contains(err.Error(), "unveraenderlich") {
			t.Errorf("%s: %v", sql, err)
		}
	}
}

func TestBilanzUndGuV(t *testing.T) {
	e := withAccounts(t)
	post(e, "20260110", "EUR", bank, revenue, "100")
	post(e, "20260210", "EUR", "5210", "2010", "30")
	post(e, "20260210", "EUR", bank, "3010", "500")
	post(e, "20260310", "CHF", bank, revenue, "7")
	d := e.Start("FC10").Do("EXECUTE", map[string]string{"from": "20260201", "to": "20260228", "currency": ""}, nil).WantOK("Bericht")
	// GuV nur Februar, Bilanz kumuliert: Aktiva = Verbindlichkeiten + Eigenkapital + offenes Ergebnis
	if len(d.Table("totals").Rows) != 1 {
		t.Errorf("CHF nach dem Stichtag gezählt: %q", d.Table("totals").Rows)
	}
	wantRow(t, d.Table("totals"), 0, "EUR", "0,00", "30,00", "-30,00", "600,00", "30,00", "500,00", "70,00")
	d.Do("EXECUTE", map[string]string{"from": "20260101", "to": "20261231", "currency": "CHF"}, nil).WantOK("CHF")
	wantRow(t, d.Table("totals"), 0, "CHF", "7,00", "0,00", "7,00", "7,00", "0,00", "0,00", "7,00")
	d.Do("EXECUTE", map[string]string{"from": "20260301", "to": "20260201"}, nil).WantError("vor dem Beginn", "Zeitraum")
}

// Abschluss gegen Buchung und gegen Periodenöffnung: Nie steht ein abgeschlossenes
// Jahr mit offener Periode oder mit Ergebnis auf Erfolgskonten da.
func TestJahresabschlussGleichzeitig(t *testing.T) {
	e := withAccounts(t)
	post(e, "20240301", "EUR", bank, revenue, "10")
	for round := range 4 {
		setPeriods(e, "2024", "LOCKED")
		closer, second := testRun(e, "2024"), testRun(e, "2024")
		opener := e.Start("OB52").Do("ENTER", map[string]string{"year": "2024"}, nil)
		open := states(opener, 6, "OPEN")
		poster := e.Start("FB50")
		var wg sync.WaitGroup
		wg.Go(func() { closer.Do("SAVE", nil, nil) })
		wg.Go(func() { second.Do("SAVE", nil, nil) })
		wg.Go(func() { opener.Do("SAVE", nil, open) })
		wg.Go(func() {
			poster.Do("SAVE", head("20240615", "EUR"), items(row(bank, "1", "", ""), row(revenue, "", "1", "")))
		})
		wg.Wait()
		closed := e.Scalar(`SELECT count(*) FROM fiscal_closing WHERE reopened_at IS NULL`)
		locked := e.Scalar(`SELECT count(*) FROM posting_period WHERE fiscal_year = 2024 AND locked`)
		if closed == "1" {
			if locked != "12" || balanceOf(e, revenue, "20241231") != "0.00" || opener.Msg("E") == "" || (closer.Msg("S") != "") == (second.Msg("S") != "") {
				t.Fatalf("Runde %d: gesperrt %s, Erlöse %s, Öffnen %q, Abschluss %q/%q", round, locked, balanceOf(e, revenue, "20241231"), opener.Msg("E"), closer.Msg("E"), second.Msg("E"))
			}
			testRun(e, "2024").Do("REOPEN", nil, nil).Do("SAVE", nil, nil).WantOK("zurücknehmen")
		} else if locked != "11" || closer.Msg("E") == "" || second.Msg("E") == "" {
			t.Fatalf("Runde %d: weder abgeschlossen noch geöffnet (%s gesperrt)", round, locked)
		}
	}
}
