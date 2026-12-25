package logistics_test

import (
	"testing"
)

func TestStornierteRechnungenAusgeblendet(t *testing.T) {
	e := newEnv(t)
	wrong, right := invoiced(e), invoiced(e)
	cancel(e, "VF01", wrong).WantOK("stornieren")
	d := e.Start("VF01").WantOK("Einstieg")
	if rows := d.Table("documents").Rows; len(rows) != 1 || rows[0][0] != right {
		t.Errorf("Vorgabe: %q", rows)
	}
	d.Do("ENTER", fields{"reversed": "SHOW"}, nil).WantOK("einblenden")
	if rows := d.Table("documents").Rows; len(rows) != 3 {
		t.Errorf("eingeblendet: %q", rows)
	}
	// Die Einstellung bleibt nach dem Zurück erhalten; über die Nummer geht es immer.
	d.Do("ENTER", fields{"reversed": "SHOW", "document_number": wrong}, nil).WantOK("öffnen").Do("BACK", nil, nil)
	if rows := d.Table("documents").Rows; len(rows) != 3 {
		t.Errorf("nach Zurück: %q", rows)
	}
}

// Bleibt beim Storno eine Preisdifferenz, dürfen die Endsalden nicht vom Schalter abhängen.
func TestAusblendenLaesstEndsaldenUnveraendert(t *testing.T) {
	e := newEnv(t)
	n := po(e, pos{material: "M1", quantity: "10", price: "2"})
	gr := book(e, "MIGO", n, nil)
	book(e, "MIGO", po(e, pos{material: "M1", quantity: "10", price: "4"}), nil)
	book(e, "VL01N", so(e, pos{material: "M1", quantity: "5", price: "9"}), nil)
	cancel(e, "MIGO", gr).WantOK("Wareneingang stornieren")
	cancel(e, "VF01", invoiced(e)).WantOK("Faktura stornieren")
	closing := func(reversed string) map[string]string {
		out := map[string]string{}
		for _, r := range e.Start("FBL3N").Do("EXECUTE", fields{"reversed": reversed}, nil).WantOK("Salden").Table("balances").Rows {
			if r[6] != "0,00" {
				out[r[0]] = r[6]
			}
		}
		return out
	}
	hidden, shown := closing("HIDE"), closing("SHOW")
	if len(shown) == 0 || len(hidden) != len(shown) {
		t.Fatalf("ausgeblendet %v, eingeblendet %v", hidden, shown)
	}
	for k, v := range shown {
		if hidden[k] != v {
			t.Errorf("Konto %s: ausgeblendet %s, eingeblendet %s", k, hidden[k], v)
		}
	}
}
