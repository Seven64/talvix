package datev

import (
	"bytes"
	"encoding/csv"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding/charmap"
)

var (
	day    = time.Date(2026, 2, 5, 0, 0, 0, 0, time.UTC)
	header = Header{Created: time.Date(2026, 3, 1, 10, 0, 0, 5e6, time.UTC), Consultant: 1001, Client: 456, YearStart: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		AccountLength: 4, From: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC), Name: "Februar", Lock: true, Chart: "SKR03"}
	rates = map[string]int64{"3": 1900, "2": 700, "9": 1900, "8": 700}
	taxes = map[string]string{"3": "1770", "2": "1770", "9": "1570", "8": "1570"}
)

func saldo(lines []Line) map[string]int64 {
	out := map[string]int64{}
	for _, l := range lines {
		if out[l.Account] += l.Amount; out[l.Account] == 0 {
			delete(out, l.Account)
		}
	}
	return out
}

func check(t *testing.T, name string, d Document) Result {
	t.Helper()
	r := Convert(d)
	got := Balances(r.Rows, func(k string) int64 { return rates[k] }, func(k string) string { return taxes[k] })
	if want := saldo(d.Lines); !maps.Equal(got, want) {
		t.Errorf("%s: Salden %v statt %v (%+v)", name, got, want, r.Rows)
	}
	for _, x := range r.Rows {
		if x.Amount == 0 || x.Account == x.Contra {
			t.Errorf("%s: Zeile %+v", name, x)
		}
	}
	return r
}

func TestUmsetzung(t *testing.T) {
	sale := Document{Number: "1/2026", Date: day, Reference: "9000", Lines: []Line{{"10000", 22600, "F", ""}, {"8200", -20000, "F", ""}, {"1770", -1900, "F", ""}, {"1770", -700, "F", ""}},
		Taxes: []TaxPart{{"10000", "8200", "1770", -10000, -1900, 1900, "3", "F", ""}, {"10000", "8200", "1770", -10000, -700, 700, "2", "F", ""}}}
	r := check(t, "Faktura", sale)
	if len(r.Rows) != 2 || r.Rows[0].Amount != 11900 || r.Rows[0].Key != "3" || r.Rows[0].Account != "10000" || r.Rows[0].Contra != "8200" || r.Direct != 0 {
		t.Errorf("Faktura: %+v", r)
	}

	// Storno: dieselben Teile mit umgekehrtem Vorzeichen.
	back := sale
	back.Lines, back.Taxes = slices.Clone(sale.Lines), slices.Clone(sale.Taxes)
	for i := range back.Lines {
		back.Lines[i].Amount *= -1
	}
	for i := range back.Taxes {
		back.Taxes[i].BaseAmount *= -1
		back.Taxes[i].TaxAmount *= -1
	}
	if r = check(t, "Storno", back); len(r.Rows) != 2 || r.Rows[0].Amount != -11900 {
		t.Errorf("Storno: %+v", r)
	}

	// Eingangsrechnung 100 netto, verrechnet 90, Preisdifferenz 10.
	r = check(t, "Eingangsrechnung", Document{Date: day, Lines: []Line{{"1792", 9000, "", ""}, {"3960", 1000, "", ""}, {"1570", 1900, "", ""}, {"70000", -11900, "", ""}},
		Taxes: []TaxPart{{"70000", "1792", "1570", 10000, 1900, 1900, "9", "", ""}}})
	if len(r.Rows) != 2 || r.Rows[0].Amount != -11900 || r.Rows[1].Amount != 1000 {
		t.Errorf("Eingangsrechnung: %+v", r)
	}

	// Zahlung zweier Rechnungen mit Skonto auf eine.
	r = check(t, "Skonto", Document{Date: day, Lines: []Line{{"1200", 20800, "", ""}, {"8730", 252, "", ""}, {"1770", 48, "", ""}, {"10000", -11900, "", "A"}, {"10000", -9200, "", "B"}},
		Taxes: []TaxPart{{"10000", "8730", "1770", 252, 48, 1900, "3", "Skonto", "A"}}})
	if len(r.Rows) != 3 || r.Rows[0].Reference != "A" || r.Rows[0].Amount != -300 {
		t.Errorf("Skonto: %+v", r)
	}

	// Rückrechnung nicht centgenau: Steuer wird direkt gebucht.
	r = check(t, "Rundung", Document{Date: day, Lines: []Line{{"10000", 11901, "", ""}, {"8200", -10000, "", ""}, {"1770", -1901, "", ""}},
		Taxes: []TaxPart{{"10000", "8200", "1770", -10000, -1901, 1900, "3", "", ""}}})
	if r.Direct != 1 || len(r.Rows) != 2 {
		t.Errorf("Rundung: %+v", r)
	}

	if r = check(t, "neutral", Document{Date: day, Lines: []Line{{"4900", 500, "", ""}, {"4900", -500, "", ""}}}); r.Neutral != 1 || len(r.Rows) != 0 {
		t.Errorf("neutral: %+v", r)
	}
	if r = check(t, "überkreuz", Document{Date: day, Lines: []Line{{"1", 5, "", ""}, {"2", 5, "", ""}, {"1", -5, "", ""}, {"2", -5, "", ""}}}); len(r.Rows) != 2 {
		t.Errorf("überkreuz: %+v", r)
	}
}

// Beliebige ausgeglichene Belege behalten ihre Salden.
func TestSummenprobeZufall(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2))
	accounts := []string{"1", "2", "3", "4"}
	for range 3000 {
		d := Document{Date: day}
		var sum int64
		for range 1 + rnd.IntN(6) {
			v := rnd.Int64N(2000) - 1000
			sum += v
			d.Lines = append(d.Lines, Line{Account: accounts[rnd.IntN(4)], Amount: v})
		}
		d.Lines = append(d.Lines, Line{Account: "5", Amount: -sum})
		check(t, "Zufall", d)
	}
	// Jede Steuer auf eine Nettosumme lässt sich aus dem Brutto zurückrechnen.
	for net := int64(1); net < 30000; net++ {
		for _, rate := range []int64{700, 1600, 1900} {
			tax := (net*rate + 5000) / 10000
			if Included(net+tax, rate) != tax {
				t.Fatalf("%d zu %d", net, rate)
			}
		}
	}
}

func records(t *testing.T, raw []byte) [][]string {
	t.Helper()
	if !bytes.HasSuffix(raw, []byte("\r\n")) || bytes.Count(raw, []byte("\n")) != bytes.Count(raw, []byte("\r\n")) {
		t.Error("Zeilenende ist nicht CRLF")
	}
	text, err := charmap.Windows1252.NewDecoder().Bytes(raw)
	if err != nil {
		t.Fatal(err)
	}
	r := csv.NewReader(bytes.NewReader(text))
	r.Comma, r.FieldsPerRecord = ';', -1
	out, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestDateien(t *testing.T) {
	raw, err := Bookings(header, []Row{{Amount: -123456, Account: "70000", Contra: "3200", Key: "9", Date: day, Reference: "RE 4/7#1", Document: "12/2026",
		DocumentDate: day.AddDate(0, 0, -3), Text: "Größe \"M\"; 5 €\nzweite Zeile " + strings.Repeat("x", 80) + "漢"}})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(raw, []byte(`"EXTF";700;21;"Buchungsstapel";13;20260301100000005;;"TX";"TALVIX";"";1001;456;20260101;4;20260201;20260228;"Februar";"";1;0;1;"EUR";`)) {
		t.Errorf("Kopf: %s", raw[:150])
	}
	r := records(t, raw)
	if len(r[0]) != 31 || len(r[1]) != 125 || len(r[2]) != 125 || r[1][124] != "Abw. Skontokonto" || r[1][113] != "Festschreibung" || r[1][20] != "Beleginfo – Art 1" {
		t.Fatalf("Spalten: %d %d %d", len(r[0]), len(r[1]), len(r[2]))
	}
	b := r[2]
	if b[0] != "1234,56" || b[1] != "H" || b[6] != "70000" || b[7] != "3200" || b[8] != "9" || b[9] != "0502" || b[10] != "RE4/7-1" || b[113] != "1" ||
		!strings.HasPrefix(b[13], `Größe "M"; 5 € zweite`) || len([]rune(b[13])) != 60 || b[21] != "12/2026" || b[23] != "02.02.2026" {
		t.Errorf("Buchung: %q", b[:25])
	}
	for _, bad := range []Row{{Date: day}, {Amount: MaxAmount + 1, Date: day}, {Amount: 1, Date: day.AddDate(0, 1, 0)}} {
		if _, err := Bookings(header, []Row{bad}); err == nil {
			t.Errorf("angenommen: %+v", bad)
		}
	}

	r = records(t, Partners(header, []Partner{{Account: "10000", Name: "Müller", Street: "Weg 1", City: "Ulm", Country: "DE", VATID: "DE123456789", Customer: true, NetDays: 30, DiscountRate: 200},
		{Account: "70000", Name: "Lief", NetDays: 14, DiscountDays: 7, DiscountRate: 250}}))
	if len(r[1]) != 254 || r[1][253] != "Letzte Frist" {
		t.Fatalf("%d Spalten", len(r[1]))
	}
	at := func(row int, column string) string { return r[row][slices.Index(r[1], column)] }
	if at(2, "EU-USt-IdNr.") != "123456789" || at(2, "Fälligkeit in Tagen (Debitor)") != "30" || at(3, "Kreditoren-Skonto 1 (%)") != "2,50" || at(3, "Kreditoren-Ziel 1 (Tage)") != "7" {
		t.Errorf("Personenkonten: %q", r[2:])
	}
	if r = records(t, Labels(header, []Label{{"8200", "Erlöse"}})); r[0][2] != "20" || r[2][1] != "Erlöse" || r[2][2] != "de-DE" {
		t.Errorf("Beschriftung: %q", r)
	}
}
