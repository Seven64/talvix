package logistics

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/talvix/server/internal/einvoice"
)

// TestSamples schreibt Beispielrechnungen nach TALVIX_EINVOICE_SAMPLES. Die CI prüft sie
// mit veraPDF und dem KoSIT-Validator (.github/scripts/erechnung-pruefen.sh).
func TestSamples(t *testing.T) {
	dir := os.Getenv("TALVIX_EINVOICE_SAMPLES")
	if dir == "" {
		dir = t.TempDir()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	date := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	due, discount := date.AddDate(0, 0, 30), date.AddDate(0, 0, 10)
	build := func(profile einvoice.Profile, credit bool) (*doc, *einvoice.Invoice) {
		d := &doc{k: &customerInvoice, Number: "9000000001", Order: "4500000007", Partner: "100001", DocumentDate: date, Due: &due, DiscountUntil: &discount, DiscountRate: 200, Currency: "EUR"}
		v := &einvoice.Invoice{Profile: profile, Number: d.Number, Type: einvoice.TypeInvoice, Date: date, Due: &due, Delivered: &date, Currency: "EUR",
			BuyerReference: "04011000-12345-03", OrderNumber: "B-2026/17", SalesOrder: d.Order, Notes: []string{"Vielen Dank für Ihren Auftrag – Größe & Maß geprüft."},
			Seller: einvoice.Party{Name: "Muster & Söhne GmbH", Street: "Hauptstraße 1", PostalCode: "89073", City: "Ulm", Country: "DE", VATID: "DE123456789", TaxNumber: "88/123/45678",
				Address: "rechnung@example.org", Scheme: "EM", ContactName: "Eva Beispiel", ContactPhone: "+49 731 123456", ContactEmail: "eva@example.org"},
			Buyer:        einvoice.Party{Name: "Stadt Beispiel", Street: "Rathausplatz 2", PostalCode: "10115", City: "Berlin", Country: "DE", Address: "eingang@example.com", Scheme: "EM"},
			PaymentMeans: "58", IBAN: "DE02120300000000202051", BIC: "BYLADEM1001", Terms: "#SKONTO#TAGE=10#PROZENT=2.00#\n",
			Lines: []einvoice.Line{{ID: "10", Name: "Schraube M8 × 40, verzinkt", SellerItem: "M-1", Quantity: 3000, Unit: "H87", Net: 1000, Category: "S", Rate: 1900},
				{ID: "20", Name: "Fachbuch", SellerItem: "B-1", Quantity: 1500, Unit: "H87", Net: 1500, Category: "S", Rate: 700},
				{ID: "30", Name: "Schulung", Quantity: 1000, Unit: "LS", Net: 20000, Category: "E", Rate: 0}},
			Taxes: []einvoice.Tax{{Category: "S", Rate: 1900, Base: 1000, Tax: 190}, {Category: "S", Rate: 700, Base: 1500, Tax: 105},
				{Category: "E", Base: 20000, Reason: "Steuerfrei nach § 4 Nr. 21 UStG"}}}
		if profile == einvoice.EN16931 {
			v.Terms = "2,00 % Skonto bei Zahlung bis 12.03.2026."
		}
		if credit {
			v.Number, v.Type, v.Preceding, v.PrecedingDate = "9000000002", einvoice.TypeCreditNote, "9000000001", &date
			v.Due, v.PaymentMeans, v.IBAN, v.BIC, v.Terms = nil, "1", "", "", "Der Betrag wird verrechnet oder erstattet."
			d.Number = v.Number
			d.DiscountUntil = nil
		}
		for _, l := range v.Lines {
			d.Items = append(d.Items, docItem{Unit: map[string]string{"H87": "ST", "LS": "PAU"}[l.Unit]})
		}
		v.Total()
		return d, v
	}
	files := map[string][]byte{}
	for suffix, credit := range map[string]bool{"rechnung": false, "korrektur": true} {
		d, v := build(einvoice.XRechnung, credit)
		files["xrechnung-ubl-"+suffix+".xml"], files["xrechnung-cii-"+suffix+".xml"] = einvoice.UBL(v), einvoice.CII(v)
		if list := einvoice.Validate(v); len(list) > 0 {
			t.Errorf("%s: %+v", suffix, list)
		}
		d, v = build(einvoice.EN16931, credit)
		if list := einvoice.Validate(v); len(list) > 0 {
			t.Errorf("%s: %+v", suffix, list)
		}
		files["zugferd-"+suffix+".pdf"] = d.pdf(v, "Geschäftsführung: Eva Beispiel · Amtsgericht Ulm HRB 0000", einvoice.CII(v))
		if suffix == "rechnung" { // mehrere Seiten
			for len(v.Lines) < 90 {
				v.Lines = append(v.Lines, v.Lines[0])
				v.Lines[len(v.Lines)-1].ID = strconv.Itoa(1000 + len(v.Lines))
				d.Items = append(d.Items, d.Items[0])
				v.Taxes[0].Base += v.Lines[0].Net
			}
			v.Taxes[0].Tax = einvoice.Percent(v.Taxes[0].Base, 1900)
			v.Total()
			files["zugferd-mehrseitig.pdf"] = d.pdf(v, "", einvoice.CII(v))
		}
	}
	for name, content := range files {
		if got, _, err := einvoice.Parse(content); err != nil || einvoice.HasErrors(einvoice.Validate(got)) {
			t.Errorf("%s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
