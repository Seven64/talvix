package einvoice

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/talvix/server/internal/i18n"
	"github.com/talvix/server/internal/pdfa"
)

func example(profile Profile, kind string) *Invoice {
	day := func(d int) *time.Time { t := time.Date(2026, 3, d, 0, 0, 0, 0, time.UTC); return &t }
	v := &Invoice{Profile: profile, Number: "9000000001", Type: kind, Date: *day(1), Due: day(31), Delivered: day(1), Currency: "EUR",
		BuyerReference: "04011000-12345-03", OrderNumber: "B-77 <&>", SalesOrder: "4711", Notes: []string{"Vielen Dank für Ihren Auftrag"},
		Seller: Party{Name: "Muster & Söhne GmbH", Street: "Hauptstr. 1", PostalCode: "89073", City: "Ulm", Country: "DE", VATID: "DE123456789", TaxNumber: "88/123/45678",
			Address: "rechnung@example.org", Scheme: "EM", ContactName: "Eva Beispiel", ContactPhone: "+49 731 1234", ContactEmail: "eva@example.org"},
		Buyer:        Party{Name: "Stadt Beispiel", Street: "Rathausplatz 2", PostalCode: "10115", City: "Berlin", Country: "DE", Address: "eingang@example.com", Scheme: "EM"},
		PaymentMeans: "58", IBAN: "DE02120300000000202051", BIC: "BYLADEM1001", Terms: "#SKONTO#TAGE=10#PROZENT=2.00#\n",
		Lines: []Line{{ID: "1", Name: "Schraube", SellerItem: "M1", OrderLine: "10", Quantity: 3000, Unit: "H87", Net: 1000, Category: "S", Rate: 1900},
			{ID: "2", Name: "Buch", Quantity: 1500, Unit: "H87", Net: 1500, Category: "S", Rate: 700},
			{ID: "3", Name: "Schulung", Quantity: 1000, Unit: "LS", Net: 20000, Category: "E", Rate: 0}},
		Taxes: []Tax{{"S", 1900, 1000, 190, ""}, {"S", 700, 1500, 105, ""}, {"E", 0, 20000, 0, "Steuerfrei nach § 4 Nr. 21 UStG"}}}
	if kind == TypeCreditNote {
		v.Preceding, v.PrecedingDate = "9000000000", day(1)
	}
	v.Total()
	return v
}

func texts(list []Finding) string {
	var out []string
	for _, f := range list {
		out = append(out, f.Rule+" "+i18n.Resolve(i18n.De, f.Text))
	}
	return strings.Join(out, "\n")
}

func TestRundweg(t *testing.T) {
	for _, kind := range []string{TypeInvoice, TypeCreditNote} {
		for name, write := range map[Syntax]func(*Invoice) []byte{SyntaxUBL: UBL, SyntaxCII: CII} {
			want := example(XRechnung, kind)
			if list := Validate(want); len(list) > 0 {
				t.Fatalf("Vorlage: %s", texts(list))
			}
			raw := write(want)
			got, syntax, err := Parse(raw)
			if err != nil || syntax != name {
				t.Fatalf("%s %s: %v\n%s", kind, name, err, raw)
			}
			want.Terms = strings.TrimSpace(want.Terms) // Leerraum am Rand zählt nicht
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s %s:\n got %+v\nwant %+v", kind, name, got, want)
			}
		}
	}
}

func TestZUGFeRD(t *testing.T) {
	want := example(EN16931, TypeInvoice)
	d := pdfa.New(pdfa.Meta{Title: "Rechnung", FacturX: "EN 16931"})
	d.Page()
	d.Attach("factur-x.xml", "text/xml", "Alternative", "Rechnung", CII(want))
	got, syntax, err := Parse(d.Bytes())
	if err != nil || syntax != SyntaxPDF || got.Gross != want.Gross || len(got.Taxes) != 3 {
		t.Fatalf("%v %s %+v", err, syntax, got)
	}
	d = pdfa.New(pdfa.Meta{})
	d.Page()
	if _, _, err := Parse(d.Bytes()); err == nil || !strings.Contains(i18n.Resolve(i18n.De, err.Error()), "keine E-Rechnung") {
		t.Errorf("PDF ohne XML: %v", err)
	}
}

func TestRegeln(t *testing.T) {
	for rule, change := range map[string]func(*Invoice){
		"BR-02":               func(v *Invoice) { v.Number = "" },
		"BR-CO-10":            func(v *Invoice) { v.LineTotal++ },
		"BR-CO-13":            func(v *Invoice) { v.Net++ },
		"BR-CO-14":            func(v *Invoice) { v.Tax++ },
		"BR-CO-15":            func(v *Invoice) { v.Gross++ },
		"BR-CO-16":            func(v *Invoice) { v.Payable++ },
		"BR-CO-17":            func(v *Invoice) { v.Taxes[0].Tax += 100; v.Total() },
		"BR-CO-18":            func(v *Invoice) { v.Lines[0].Rate = 1600 },
		"BR-CO-25":            func(v *Invoice) { v.Due, v.Terms = nil, "" },
		"BR-CO-26":            func(v *Invoice) { v.Seller.VATID = "" },
		"BR-S-08":             func(v *Invoice) { v.Taxes[0].Base++ },
		"BR-S-02":             func(v *Invoice) { v.Seller.VATID, v.Seller.TaxNumber = "", "" },
		"BR-E-10":             func(v *Invoice) { v.Taxes[2].Reason = "" },
		"BR-IC-02":            func(v *Invoice) { v.Taxes[2].Category, v.Lines[2].Category = "K", "K" },
		"BR-61":               func(v *Invoice) { v.IBAN = "" },
		"BR-DE-15":            func(v *Invoice) { v.BuyerReference = "" },
		"BR-DE-6":             func(v *Invoice) { v.Seller.ContactPhone = "" },
		"PEPPOL-EN16931-R010": func(v *Invoice) { v.Buyer.Address = "" },
	} {
		v := example(XRechnung, TypeInvoice)
		change(v)
		if list := Validate(v); !HasErrors(list) || !strings.Contains(texts(list), rule+" ") {
			t.Errorf("%s nicht gemeldet: %s", rule, texts(list))
		}
	}
	v := example(EN16931, TypeInvoice)
	v.BuyerReference, v.Seller.ContactPhone = "", ""
	if list := Validate(v); len(list) > 0 {
		t.Errorf("deutsche Zusatzregeln gelten nur für XRechnung: %s", texts(list))
	}
}

func TestPruefziffern(t *testing.T) {
	for id, want := range map[string]bool{"04011000-12345-03": true, "04011000-12345-04": false, "991-01234-44": false, "abc": false, "": false} {
		if ValidLeitwegID(id) != want {
			t.Errorf("Leitweg-ID %q", id)
		}
	}
	for id, want := range map[string]bool{"DE02120300000000202051": true, "DE03120300000000202051": false, "DE": false, "de02120300000000202051": false} {
		if ValidIBAN(id) != want {
			t.Errorf("IBAN %q", id)
		}
	}
}

func TestPreis(t *testing.T) {
	for _, tc := range []struct {
		net, quantity int64
		value, per    string
	}{{1000, 4000, "2.50", "1"}, {1000, 3000, "10.00", "3"}, {1, 8000, "0.0013", ""}, {125, 1000000, "1.25", "1000"}, {99_999_999_999_999, 1000, "999999999999.99", "1"}} {
		value, per := price(tc.net, tc.quantity)
		if tc.per == "" { // 0,01 / 8 hat mehr als vier Stellen
			tc.value, tc.per = "0.01", "8"
		}
		if value != tc.value || per != tc.per {
			t.Errorf("%d/%d: %s je %s", tc.net, tc.quantity, value, per)
		}
	}
}

func TestBoesartigeEingaben(t *testing.T) {
	deep := strings.Repeat("<a>", 100) + strings.Repeat("</a>", 100)
	good := string(UBL(example(XRechnung, TypeInvoice)))
	for name, in := range map[string]string{
		"leer":           "",
		"kein XML":       "Hallo",
		"offen":          "<Invoice><ID>1",
		"fremd":          "<html/>",
		"Entität":        `<?xml version="1.0"?><!DOCTYPE x [<!ENTITY a SYSTEM "file:///etc/passwd">]><Invoice><ID>&a;</ID></Invoice>`,
		"Bombe":          `<!DOCTYPE x [<!ENTITY a "aaaa"><!ENTITY b "&a;&a;&a;">]><Invoice>&b;</Invoice>`,
		"tief":           deep,
		"Betrag":         strings.Replace(good, `<cbc:PayableAmount currencyID="EUR">227.95`, `<cbc:PayableAmount currencyID="EUR">1e9`, 1),
		"zu lang":        strings.Replace(good, `<cbc:PayableAmount currencyID="EUR">227.95`, `<cbc:PayableAmount currencyID="EUR">99999999999999999999`, 1),
		"Nachkomma":      strings.Replace(good, `<cbc:PayableAmount currencyID="EUR">227.95`, `<cbc:PayableAmount currencyID="EUR">227.955`, 1),
		"Datum":          strings.Replace(good, "2026-03-01", "2026-13-01", 1),
		"Zeichensatz":    `<?xml version="1.0" encoding="utf-7"?><Invoice/>`,
		"viele Zeilen":   "<Invoice>" + strings.Repeat("<InvoiceLine/>", maxLines+1) + "</Invoice>",
		"viele Knoten":   "<Invoice>" + strings.Repeat("<a/>", maxNodes) + "</Invoice>",
		"PDF beschädigt": "%PDF-1.7\nxx",
	} {
		if in == good {
			t.Fatalf("%s: Vorlage unverändert", name)
		}
		if _, _, err := Parse([]byte(in)); err == nil {
			t.Errorf("%s angenommen", name)
		}
	}
	if _, _, err := Parse(bytes.Repeat([]byte(" "), maxXML+1)); err == nil {
		t.Error("zu große Datei angenommen")
	}
	// Unvollständig, aber lesbar: Die Prüfung meldet die Lücken.
	v, _, err := Parse([]byte("<CreditNote/>"))
	if err != nil || !HasErrors(Validate(v)) {
		t.Errorf("%v", err)
	}
}

func FuzzParse(f *testing.F) {
	f.Add(UBL(example(XRechnung, TypeInvoice)))
	f.Add(CII(example(EN16931, TypeCreditNote)))
	f.Fuzz(func(_ *testing.T, b []byte) {
		if v, _, err := Parse(b); err == nil {
			_ = fmt.Sprint(len(UBL(v)), len(CII(v)), len(Validate(v)))
		}
	})
}
