package txn

import (
	"regexp"
	"testing"
)

func TestKatalogCodesEindeutig(t *testing.T) {
	format := regexp.MustCompile(`^[A-Z]{2}\.[A-Z]{3}\.\d{3}$`)
	seen := map[string]bool{"MM.PUR.001": true} // in Seeds und bootstrap vergeben
	for _, e := range catalog {
		if !format.MatchString(e.Own) || e.Title == "" || e.Group == "" {
			t.Errorf("Eintrag unvollständig: %+v", e)
		}
		for _, code := range []string{e.Code, e.Own} {
			if seen[code] {
				t.Errorf("Code doppelt: %s", code)
			}
			seen[code] = true
		}
	}
}

func TestResolve(t *testing.T) {
	r := NewRegistry()
	r.Program("MM01", func() Program { return nil })
	r.Program("ZZ99", func() Program { return nil }) // ohne Katalogeintrag
	for _, tc := range []struct {
		code    string
		ownOnly bool
		want    string
		ok      bool
	}{
		{"MM01", false, "MM01", true},
		{"MM.MAT.010", false, "MM01", true},
		{"MM.MAT.010", true, "MM01", true},
		{"MM01", true, "", false},
		{"MIGO", true, "", false}, // im Katalog, nicht registriert
		{"ZZ99", true, "", false},
		{"MM.PUR.001", true, "MM.PUR.001", true},
	} {
		if got, ok := r.Resolve(tc.code, tc.ownOnly); got != tc.want || ok != tc.ok {
			t.Errorf("Resolve(%s, %v) = %q, %v", tc.code, tc.ownOnly, got, ok)
		}
	}
	if c := r.Catalog(); len(c) != 1 || c[0].Code != "MM01" {
		t.Errorf("Katalog enthält nicht registrierte Programme: %v", c)
	}
	s := NewScreen("MM02.1", "")
	if v := s.WithOwnID(); v.ID != "MM.MAT.020.1" || s.ID != "MM02.1" {
		t.Errorf("Masken-ID: %q, Original %q", v.ID, s.ID)
	}
}
