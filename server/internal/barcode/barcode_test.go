package barcode

import (
	"strings"
	"testing"
)

// pattern schreibt Striche als 1 und Lücken als 0.
func pattern(b Bars) string {
	s := &strings.Builder{}
	for i, w := range b {
		s.WriteString(strings.Repeat(string(rune('1'-i%2)), w))
	}
	return s.String()
}

func TestTabelleCode128(t *testing.T) {
	if len(patterns) != 107 {
		t.Fatalf("%d Zeichen", len(patterns))
	}
	seen := map[string]bool{}
	for i, p := range patterns {
		sum, bars := 0, 0
		for n, w := range p {
			sum += int(w - '0')
			if n%2 == 0 {
				bars += int(w - '0')
			}
		}
		// Jedes Zeichen hat 11 Module und eine gerade Zahl schwarzer Module, das Ende 13.
		if want := map[bool]int{true: 13, false: 11}[i == stop]; sum != want || i != stop && bars%2 != 0 || seen[p] {
			t.Errorf("Zeichen %d (%s) ist falsch", i, p)
		}
		seen[p] = true
	}
}

func TestEncode(t *testing.T) {
	b, err := Encode("4006381333931")
	if err != nil || b.Modules() != 95 {
		t.Fatalf("EAN-13: %d Module, %v", b.Modules(), err)
	}
	if got := pattern(b); got[:3] != "101" || got[3:10] != "0001101" || got[45:50] != "01010" || got[92:] != "101" {
		t.Errorf("EAN-13: %s", got)
	}
	if b, _ := Encode("96385074"); b.Modules() != 67 {
		t.Errorf("EAN-8: %d Module", b.Modules())
	}
	for code, modules := range map[string]int{
		"4006381333932": 11*(1+1+1+6+1) + 13, // falsche Prüfziffer, also Code 128: B, eine Ziffer, C, sechs Paare
		"1000001":       11*(1+1+1+3+1) + 13,
		"12345678":      11*(1+4+1) + 13, // keine gültige EAN-8
		"M-1":           11*(1+3+1) + 13,
		"AB123456CD":    11*(1+2+1+3+1+2+1) + 13,
		"42":            11*(1+1+1) + 13,
	} {
		b, err := Encode(code)
		if err != nil || b.Modules() != modules {
			t.Errorf("%s: %d Module statt %d, %v", code, b.Modules(), modules, err)
		}
	}
	for _, code := range []string{"", "Ä", "a\n"} {
		if _, err := Encode(code); err == nil {
			t.Errorf("%q angenommen", code)
		}
	}
}
