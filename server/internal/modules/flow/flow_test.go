package flow

import (
	"testing"

	"github.com/talvix/server/internal/i18n"
)

func TestKindOf(t *testing.T) {
	for k := range codes {
		if got := KindOf(k.Text()); got != k {
			t.Errorf("%q gelesen als %q", k, got)
		}
	}
	if got := KindOf("Unfug"); got != "" {
		t.Errorf("unbekannte Belegart: %q", got)
	}
}

func TestHeaderText(t *testing.T) {
	for in, en := range map[string]string{
		"Wareneingang 5000000001 zu Bestellung 4500000001":                     "Goods receipt 5000000001 for Purchase order 4500000001",
		"Eingangsrechnung 5100000001 zu Bestellung 4500000001 (RE/Bestellung)": "Incoming invoice 5100000001 for Purchase order 4500000001 (RE/Bestellung)",
		"Storno zu Beleg 12/2026":                                              "Reversal of document 12/2026",
		"Zahlungseingang von Kunde K1":                                         "Incoming payment from customer K1",
		"Ausgleich Eingangsrechnung 5100000001 (RE-1)":                         "Clearing of Incoming invoice 5100000001 (RE-1)",
		"Jahresabschluss 2024":                                                 "Year-end closing 2024",
		"Anfangsbestand 5600000001":                                            "Opening stock 5600000001",
		"Warenausgang ohne Auftrag 4600000001":                                 "Goods issue without order 4600000001",
		"Miete Bestellung":                                                     "Miete Bestellung",
	} {
		s := HeaderText(in)
		if got := i18n.Resolve(i18n.De, s); got != in {
			t.Errorf("deutsch %q, erwartet %q", got, in)
		}
		if got := i18n.Resolve(i18n.En, s); got != en {
			t.Errorf("englisch %q, erwartet %q", got, en)
		}
	}
}
