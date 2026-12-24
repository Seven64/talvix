package txn

import "testing"

func TestParseDecimal(t *testing.T) {
	ok := map[string]int64{"": 0, "1": 100, "1234,5": 123450, "1234.5": 123450, "1.234,50": 123450, "0,01": 1, "007": 700, ",5": 50, "1,500": 150}
	for in, want := range ok {
		if got, err := ParseDecimal("Preis", in, 2); err != nil || got != want {
			t.Errorf("%q: %d, %v; erwartet %d", in, got, err, want)
		}
	}
	for _, in := range []string{"-1", "abc", "1,234", "1.2.3", "12.34,5", ",", ".", "1e5", "99999999999", "1 000"} {
		if got, err := ParseDecimal("Preis", in, 2); err == nil {
			t.Errorf("%q: Fehler erwartet, bekam %d", in, got)
		}
	}
}

func TestAmountUndFormat(t *testing.T) {
	if a, err := Amount(1500, 333); err != nil || a != 500 { // 1,5 · 3,33 = 4,995
		t.Errorf("Rundung: %d %v", a, err)
	}
	if _, err := Amount(9_999_999_999_999, 999_999_999_999); err == nil {
		t.Error("Überlauf nicht erkannt")
	}
	for v, want := range map[int64]string{0: "0,00", 5: "0,05", -5: "-0,05", 123450: "1234,50"} {
		if got := FormatDecimal(v, 2); got != want {
			t.Errorf("%d: %s", v, got)
		}
	}
	if _, err := ParseDate("Datum", "20260230"); err == nil {
		t.Error("30. Februar akzeptiert")
	}
}
