package finance_test

import "testing"

func TestStornoPaareAusgeblendet(t *testing.T) {
	e := withAccounts(t)
	post(e, "20260310", "EUR", bank, revenue, "60")
	openDocument(e).Do("REVERSE", nil, nil).Do("SAVE", map[string]string{"reversal_date": "20260412"}, nil).WantOK("stornieren")
	post(e, "20260315", "EUR", bank, revenue, "100")

	list := func(from, to, reversed string) []string {
		t.Helper()
		d := e.Start("FBL3N").Do("EXECUTE", map[string]string{"from": from, "to": to, "currency": "EUR", "account": bank, "reversed": reversed}, nil).WantOK("Salden")
		return d.Table("balances").Rows[0][3:]
	}
	for _, tc := range []struct {
		name, from, to, reversed string
		want                     [4]string
	}{
		{"Vorgabe", "20260101", "20261231", "", [4]string{"0,00", "100,00", "0,00", "100,00"}},
		{"einblenden", "20260101", "20261231", "SHOW", [4]string{"0,00", "160,00", "60,00", "100,00"}},
		{"Storno nach Zeitraum", "20260301", "20260331", "", [4]string{"0,00", "160,00", "0,00", "160,00"}},
		{"Original vor Zeitraum", "20260401", "20260430", "", [4]string{"160,00", "0,00", "60,00", "100,00"}},
	} {
		if got := [4]string(list(tc.from, tc.to, tc.reversed)); got != tc.want {
			t.Errorf("%s: %q statt %q", tc.name, got, tc.want)
		}
	}
	d := execute(e, "20260101", "20261231", "EUR", bank).Pick("balances", 0).WantOK("Einzelposten")
	if rows := d.Table("postings").Rows; len(rows) != 1 || rows[0][6] != "100,00" {
		t.Errorf("Einzelposten: %q", rows)
	}
}
