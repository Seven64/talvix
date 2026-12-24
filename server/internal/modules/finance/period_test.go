package finance_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/talvix/server/internal/txn/txntest"
)

// states liefert die Tabelle mit geänderten Zuständen: states(d, 3, "LOCKED").
func states(d *txntest.Dialog, args ...any) map[string][][]string {
	rows := [][]string{}
	for _, r := range d.Table("periods").Rows {
		rows = append(rows, slices.Clone(r))
	}
	for i := 0; i < len(args); i += 2 {
		rows[args[i].(int)-1][1] = args[i+1].(string)
	}
	return map[string][][]string{"periods": rows}
}

func TestPeriodensperre(t *testing.T) {
	e := withAccounts(t)
	post(e, "20260315", "EUR", bank, revenue, "1")

	d := e.Start("OB52").Do("ENTER", map[string]string{"year": "2026"}, nil).WantOK("Jahr laden")
	if rows := d.Table("periods").Rows; len(rows) != 12 || rows[2][0] != "03/2026" || rows[2][1] != "OPEN" || rows[2][2] != "1" {
		t.Fatalf("Perioden: %q", rows)
	}
	d.Do("SAVE", nil, nil).WantOK("ohne Änderung")
	if d.Msg("I") == "" {
		t.Error("Hinweis fehlt")
	}
	d.Do("SAVE", nil, states(d, 3, "UNFUG")).WantError("aus der Liste", "falscher Status")
	d.Do("SAVE", map[string]string{"year": "2025"}, states(d, 3, "LOCKED")).WantError("zuerst mit ENTER", "Jahr gewechselt")
	d.Do("ENTER", map[string]string{"year": "2026"}, states(d, 3, "LOCKED")).WantOK("prüfen")
	if e.Scalar(`SELECT count(*) FROM posting_period`) != "0" || d.Table("periods").Rows[2][1] != "LOCKED" {
		t.Error("ENTER hat gesichert oder die Eingabe verworfen")
	}
	other := e.Start("OB52").Do("ENTER", map[string]string{"year": "2026"}, nil)
	d.Do("SAVE", nil, nil).WantOK("sperren")
	if !strings.Contains(d.Table("periods").Rows[2][3], "tester") {
		t.Errorf("Änderer fehlt: %q", d.Table("periods").Rows[2])
	}

	f := e.Start("FB50")
	pos := items(row(bank, "1", "", ""), row(revenue, "", "1", ""))
	f.Do("SAVE", head("20260331", "EUR"), pos).WantError("Buchungsperiode 03/2026 ist gesperrt", "letzter Tag")
	f.Do("SAVE", head("20260401", "EUR"), pos).WantOK("Folgemonat")
	f.Do("SAVE", head("20270315", "EUR"), pos).WantOK("anderes Jahr")
	if got := e.Scalar(`SELECT string_agg(number||'/'||fiscal_year, ',' ORDER BY fiscal_year, number) FROM gl_document`); got != "1/2026,2/2026,1/2027" {
		t.Errorf("Nummern: %s", got) // die abgelehnte Buchung lässt keine Lücke
	}

	// Storno in eine offene Periode bleibt möglich, in die gesperrte nicht.
	s := execute(e, "20260101", "20261231", "EUR", bank).Pick("balances", 0).Pick("postings", 0).Do("REVERSE", nil, nil).WantOK("Storno öffnen")
	s.Do("SAVE", map[string]string{"reversal_date": "20260320"}, nil).WantError("gesperrt", "Storno in gesperrter Periode")
	s.Do("SAVE", map[string]string{"reversal_date": "20260402"}, nil).WantOK("Storno")

	// Die zweite, ältere Maske ändert nur ihre eigene Zeile und hebt die Sperre nicht auf.
	other.Do("SAVE", nil, states(other, 1, "LOCKED")).WantOK("zweite Maske")
	if got := e.Scalar(`SELECT string_agg(period::text, ',' ORDER BY period) FROM posting_period WHERE locked`); got != "1,3" {
		t.Errorf("gesperrt: %s", got)
	}
	d.Do("SAVE", nil, states(d, 3, "OPEN")).WantOK("öffnen")
	f.Do("SAVE", head("20260331", "EUR"), pos).WantOK("wieder offen")
	if n := e.Scalar(`SELECT count(*) FROM audit_log WHERE obj_type = 'posting_period'`); n != "3" {
		t.Errorf("Audit: %s", n)
	}
	d.Do("ENTER", map[string]string{"year": "1"}, nil).WantError("1900 bis 2199", "Jahr")
}

// Eine laufende Buchung und die Sperre schließen sich nicht gegenseitig ein, die Sperre wartet.
func TestPeriodensperreWartet(t *testing.T) {
	e := withAccounts(t)
	year := time.Now().Year()
	d := e.Start("OB52")
	in := states(d, 1, "LOCKED")
	done := make(chan struct{})
	go func() { defer close(done); d.Do("SAVE", nil, in) }()
	for range 5 {
		dialog := e.Start("FB50")
		dialog.Do("SAVE", head(time.Date(year, 2, 1, 0, 0, 0, 0, time.UTC).Format("20060102"), "EUR"),
			items(row(bank, "1", "", ""), row(revenue, "", "1", ""))).WantOK("buchen")
	}
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("Sperre hängt")
	}
	d.WantOK("sperren")
}
