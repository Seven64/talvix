package logistics_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/xml"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/text/encoding/charmap"

	"github.com/talvix/server/internal/archive"
	"github.com/talvix/server/internal/audit"
	"github.com/talvix/server/internal/datev"
	"github.com/talvix/server/internal/db"
	"github.com/talvix/server/internal/einvoice"
	"github.com/talvix/server/internal/elster"
	"github.com/talvix/server/internal/files"
	"github.com/talvix/server/internal/txn/txntest"
)

// company pflegt das Firmenprofil.
func company(e *txntest.Env) {
	e.T.Helper()
	e.Start("OBY6").Do("SAVE", fields{"name": "Muster & Söhne GmbH", "street": "Hauptstr. 1", "postal_code": "89073", "city": "Ulm", "country": "de", "vat_id": "de 123456789",
		"tax_number": "88/123/45678", "elster_number": "2888012345678", "iban": "DE02 1203 0000 0000 2020 51", "bic": "BYLADEM1001", "contact_name": "Eva Beispiel",
		"contact_phone": "+49 731 1234", "contact_email": "eva@example.org"}, nil).WantOK("Firmenprofil")
}

// profile pflegt Firma und Partner vollständig.
func profile(e *txntest.Env) {
	e.T.Helper()
	company(e)
	exec(e, `UPDATE partner SET street = 'Weg 2', postal_code = '10115', city = 'Berlin', email = 'eingang@example.com', buyer_reference = '04011000-12345-03' WHERE tenant_id = $1`, e.Tenant)
	exec(e, `UPDATE partner SET vat_id = 'DE987654321' WHERE tenant_id = $1 AND number = 'L1'`, e.Tenant)
}

func verify(e *txntest.Env) (res archive.Result) {
	e.T.Helper()
	e.Tx(func(ctx context.Context, tx pgx.Tx) (err error) {
		chain, err := audit.Verify(ctx, tx, e.Tenant)
		if err != nil || chain.BrokenID != 0 {
			e.T.Errorf("Audit-Kette: %+v %v", chain, err)
		}
		res, err = archive.Verify(ctx, tx, e.Tenant)
		return err
	})
	return res
}

func names(d *txntest.Dialog) string {
	var out []string
	for _, f := range d.S.Files {
		out = append(out, strings.TrimRight(strings.TrimSuffix(strings.TrimSuffix(f.Name, ".pdf"), ".xml"), "0123456789"))
	}
	return strings.Join(out, " ")
}

func TestRechnungAusstellen(t *testing.T) {
	e := newEnv(t)
	n := so(e, pos{material: "M1", quantity: "3", price: "3,33"}, pos{material: "SVC", quantity: "1,5", price: "100"})
	book(e, "MIGO", po(e, pos{material: "M1", quantity: "10", price: "1"}), nil)
	book(e, "VL01N", n, nil)

	// Ohne Stammdaten wird gebucht, aber gesagt, was fehlt.
	d := open(e, "VF01", n)
	d.Do("SAVE", fields{"invoice_format": "XRECHNUNG_UBL"}, set(d, 1, "tax_code", "A07")).WantOK("buchen ohne Stammdaten")
	if w := d.Msg("W"); len(d.S.Files) != 0 || !strings.Contains(w, "Leitweg-ID") || !strings.Contains(w, "Firma, Anschrift der Firma") {
		t.Fatalf("Dateien %s, Meldung %q", names(d), w)
	}
	number := d.Field("document_number")

	profile(e)
	terms(e, "K1", 30, 10, "2")
	issue := func(format string) *txntest.Dialog {
		t.Helper()
		return e.Start("VF01").Do("ENTER", fields{"document_number": number}, nil).Do("EINVOICE", nil, nil).Do("EINVOICE_OK", fields{"invoice_format": format}, nil)
	}
	d = issue("XRECHNUNG_UBL").WantOK("nachträglich")
	if names(d) != "Rechnung_ XRechnung_UBL_" || d.Msg("W") != "" {
		t.Fatalf("Dateien %s, Warnung %q", names(d), d.Msg("W"))
	}
	v, syntax, err := einvoice.Parse(d.File(1).Content)
	if err != nil || syntax != einvoice.SyntaxUBL || v.Gross != 1189+16050 || len(v.Taxes) != 2 || v.Type != "380" || v.Seller.VATID != "DE123456789" ||
		v.IBAN != "DE02120300000000202051" || v.Delivered == nil || v.Lines[1].Quantity != 1500 || len(einvoice.Validate(v)) != 0 {
		t.Fatalf("%v %+v %+v", err, v, einvoice.Validate(v))
	}
	if !bytes.HasPrefix(d.File(0).Content, []byte("%PDF-1.7")) {
		t.Error("kein PDF")
	}
	issue("PDF").WantError("schon in der Ablage", "zweites PDF")
	issue("XRECHNUNG_CII").WantError("schon in der Ablage", "zweite XRechnung")
	issue("X").WantError("Rechnungsformat", "Format")
	d = issue("ZUGFERD").WantOK("ZUGFeRD")
	if v, syntax, err = einvoice.Parse(d.File(2).Content); err != nil || syntax != einvoice.SyntaxPDF || v.Profile != einvoice.EN16931 {
		t.Fatalf("ZUGFeRD: %v %s", err, syntax)
	}

	// Storno: Art 381 mit positiven Beträgen, im selben Format wie das Original.
	cancel(e, "VF01", number).WantOK("Storno")
	reversal := e.Scalar(`SELECT number FROM invoice WHERE reversal_of IS NOT NULL`)
	d = e.Start("VF01").Do("ENTER", fields{"document_number": reversal}, nil)
	if names(d) != "Rechnung_ XRechnung_UBL_" {
		t.Fatalf("Storno: %s", names(d))
	}
	if v, _, err = einvoice.Parse(d.File(1).Content); err != nil || v.Type != "381" || v.Gross != 1189+16050 || v.Preceding != number || len(einvoice.Validate(v)) != 0 {
		t.Errorf("Stornorechnung: %v %+v", err, v)
	}
	if res := verify(e); res.Checked != 5 || len(res.Problems) != 0 {
		t.Errorf("Ablage: %+v", res)
	}
	balanced(e)

	// ZUGFeRD ersetzt das einfache PDF schon beim Buchen.
	n = so(e, pos{material: "SVC", quantity: "1", price: "10"})
	book(e, "VL01N", n, nil)
	if d = open(e, "VF01", n).Do("SAVE", fields{"invoice_format": "ZUGFERD"}, nil).WantOK("ZUGFeRD"); names(d) != "ZUGFeRD_" || d.Msg("W") != "" {
		t.Errorf("%s %q", names(d), d.Msg("W"))
	}
}

func TestBelegablage(t *testing.T) {
	e := newEnv(t)
	number := invoiced(e)
	content := []byte("%PDF-1.4 fremdes Dokument")
	d := e.Start("VF01").Do("ENTER", fields{"document_number": number}, nil).Do("ATTACH", nil, nil).WantOK("Maske")
	d.Do("SAVE", nil, nil).WantError("Datei", "ohne Datei")
	d.Do("SAVE", fields{"attachment": e.Upload("VF01", "Vertrag.pdf", content)}, nil).WantOK("ablegen")
	if got := d.File(0).Content; !bytes.Equal(got, content) {
		t.Error("Anlage verändert")
	}
	// Dieselbe Anlage hängt auch am Buchungsbeleg; dort lässt sich eine weitere hinzufügen.
	gl := e.Start("FBL3N").Do("EXECUTE", fields{"account": "1110"}, nil).Pick("balances", 0).Pick("postings", 0).WantOK("Beleg")
	if len(gl.S.Files) != 1 {
		t.Fatalf("Anlagen am Buchungsbeleg: %d", len(gl.S.Files))
	}
	gl.Do("ATTACH", nil, nil).Do("SAVE", fields{"attachment": e.Upload("FBL3N", "../böse\n.txt", []byte("x"))}, nil).WantOK("am Buchungsbeleg")
	if len(gl.S.Files) != 2 {
		t.Errorf("Anlagen: %d", len(gl.S.Files))
	}
	if res := verify(e); res.Checked != 2 || len(res.Problems) != 0 {
		t.Fatalf("Ablage: %+v", res)
	}

	// Nur anzeigen: keine Anlage hinzufügen; ohne Recht auch nicht herunterladen.
	reader, stranger := e.AddUser("leser"), e.AddUser("fremd")
	e.Grant(reader, "transaction", "FBL3N", "execute")
	view := e.StartAs(reader, "FBL3N").Do("EXECUTE", fields{"account": "1110"}, nil).Pick("balances", 0).Pick("postings", 0)
	view.Do("ATTACH", nil, nil).WantError("", "ohne Buchungsrecht")
	other := newEnv(t)
	for _, tc := range []struct {
		env  *txntest.Env
		user uuid.UUID
		ok   bool
	}{{e, reader, true}, {e, stranger, false}, {other, other.User, false}} {
		tc.env.Tx(func(ctx context.Context, tx pgx.Tx) error {
			if _, err := files.Load(ctx, tx, tc.env.Tenant, tc.user, gl.S.Files[0].ID); (err == nil) != tc.ok {
				t.Errorf("Laden: %v, erwartet %v", err, tc.ok)
			}
			return nil
		})
	}

	// Unveränderlich für die Anwendung.
	ctx := context.Background()
	for _, sql := range []string{`UPDATE document_attachment SET sha256 = 'x'`, `DELETE FROM document_attachment`, `UPDATE stored_file SET content = 'x' WHERE kind = 'ARCHIVE'`} {
		if err := e.Pool.WithTenant(ctx, e.Tenant, func(tx pgx.Tx) error { _, err := tx.Exec(ctx, sql); return err }); err == nil {
			t.Errorf("möglich: %s", sql)
		}
	}
	// Wer die Trigger als Datenbankverwalter umgeht, fällt bei der Prüfung auf.
	dsn := os.Getenv("TALVIX_TEST_DB_ADMIN_DSN")
	if dsn == "" {
		t.Skip("TALVIX_TEST_DB_ADMIN_DSN nicht gesetzt")
	}
	admin, err := db.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	for i, sql := range []string{`UPDATE stored_file SET content = 'gefälscht', size = octet_length('gefälscht'), sha256 = '` + sum([]byte("gefälscht")) + `' WHERE tenant_id = $1 AND name = 'Vertrag.pdf'`,
		`DELETE FROM document_attachment a USING stored_file f WHERE a.tenant_id = $1 AND f.id = a.file_id AND f.name <> 'Vertrag.pdf'`} {
		if err := pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `SET LOCAL session_replication_role = replica`); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, sql, e.Tenant)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if res := verify(e); len(res.Problems) != i+1 {
			t.Errorf("Fälschung %d nicht erkannt: %+v", i+1, res)
		}
	}
}

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// incomingInvoice ist die E-Rechnung des Lieferanten L1 zu einer Bestellung.
func incomingInvoice(order string) *einvoice.Invoice {
	date := time.Now().UTC().Truncate(24 * time.Hour)
	due := date.AddDate(0, 0, 14)
	v := &einvoice.Invoice{Profile: einvoice.XRechnung, Number: "RE-77", Type: "380", Date: date, Due: &due, Currency: "EUR", BuyerReference: "Einkauf", OrderNumber: order,
		Seller: einvoice.Party{Name: "Lieferant Eins", Street: "A 1", PostalCode: "1", City: "B", Country: "DE", VATID: "DE987654321", Address: "a@example.org", Scheme: "EM",
			ContactName: "X", ContactPhone: "12345", ContactEmail: "a@example.org"},
		Buyer:        einvoice.Party{Name: "Muster", PostalCode: "2", City: "C", Country: "DE", VATID: "DE123456789", Address: "b@example.org", Scheme: "EM"},
		PaymentMeans: "58", IBAN: "DE02120300000000202051",
		Lines: []einvoice.Line{{ID: "1", Name: "Schraube", OrderLine: "10", Quantity: 10_000, Unit: "H87", Net: 2500, Category: "S", Rate: 1900},
			{ID: "2", Name: "montage", Quantity: 2000, Unit: "HUR", Net: 16000, Category: "S", Rate: 700}},
		Taxes: []einvoice.Tax{{Category: "S", Rate: 1900, Base: 2500, Tax: 475}, {Category: "S", Rate: 700, Base: 16000, Tax: 1120}}}
	v.Total()
	return v
}

func TestERechnungEinlesen(t *testing.T) {
	e := newEnv(t)
	profile(e)
	order := po(e, pos{material: "M1", quantity: "10", price: "2,50"}, pos{material: "SVC", quantity: "2", price: "80"})
	read := func(content []byte) *txntest.Dialog {
		t.Helper()
		return e.Start("MIRO").Do("EINVOICE_READ", nil, nil).WantOK("Maske").Do("SAVE", fields{"einvoice": e.Upload("MIRO", "rechnung.xml", content)}, nil)
	}
	raw := einvoice.UBL(incomingInvoice(order))
	read(raw).WantOK("lesen").Do("SAVE", nil, nil).WantError("keine gelieferte Menge", "vor Wareneingang")
	book(e, "MIGO", order, nil)

	for _, content := range [][]byte{raw, einvoice.CII(incomingInvoice(order))} {
		d := read(content).WantOK("lesen")
		if d.Field("order_number") != order || d.Field("gross") != "200,95" || d.Msg("W") != "" {
			t.Fatalf("Bestellung %q, brutto %s, %q", d.Field("order_number"), d.Field("gross"), d.Msg("W"))
		}
		d.Do("SAVE", nil, nil).WantOK("abgleichen")
		if d.S.ID != "MIRO.POST" || d.Msg("W") != "" || d.Field("reference") != "RE-77" || d.Field("gross_check") != "200,95" || d.Table("items").Rows[1][10] != "V07" {
			t.Fatalf("%s %q %q", d.S.ID, d.Msg("W"), d.Table("items").Rows)
		}
	}
	if got := e.Scalar(`SELECT count(*) FROM invoice`); got != "0" {
		t.Fatal("ohne Benutzer gebucht")
	}

	// Abweichungen werden genannt, nicht übernommen.
	v := incomingInvoice("unbekannt")
	v.Seller.VATID, v.Lines[0].Quantity, v.Lines[1].Net, v.Taxes[1].Base, v.Taxes[1].Tax = "DE111111111", 11_000, 17000, 17000, 1190
	v.Lines = append(v.Lines, einvoice.Line{ID: "3", Name: "Fracht", Quantity: 1000, Unit: "C62", Net: 100, Category: "S", Rate: 1900})
	v.Taxes[0].Base, v.Taxes[0].Tax = 2600, 494
	v.Total()
	d := read(einvoice.UBL(v)).WantOK("lesen")
	d.Do("SAVE", nil, nil).WantError("", "ohne Bestellung")
	d.Do("SAVE", fields{"order_number": order}, nil).WantOK("abgleichen")
	for _, want := range []string{"DE111111111", "Berechnet sind 11,000", "170,00 statt 160,00", "Fracht", "die Rechnung lautet über"} {
		if !strings.Contains(d.Msg("W"), want) {
			t.Errorf("%q fehlt in %q", want, d.Msg("W"))
		}
	}
	d.Do("SAVE", nil, nil).WantError("stimmt nicht", "Kontrollsumme")

	bad := incomingInvoice(order)
	bad.Payable++
	if d = read(einvoice.CII(bad)).WantOK("Regelverstoß"); !strings.Contains(d.Msg("W"), "verletzt Regeln") || !strings.Contains(d.Table("findings").Rows[0][0], "BR-CO-16") {
		t.Errorf("%q", d.Msg("W"))
	}
	bad.Type = "381"
	read(einvoice.UBL(bad)).WantError("Rechnungskorrektur", "Gutschrift")
	read([]byte(`<!DOCTYPE x [<!ENTITY a "b">]><Invoice/>`)).WantError("DOCTYPE", "Entität")
	read([]byte("abc")).WantError("kein gültiges XML", "Unsinn")
	usd := incomingInvoice(order)
	usd.Currency = "USD"
	read(einvoice.UBL(usd)).Do("SAVE", nil, nil).WantError("lautet auf USD", "Währung")

	d = read(raw).Do("SAVE", nil, nil).WantOK("abgleichen").Do("SAVE", nil, nil).WantOK("buchen")
	if d.S.ID != "MIRO.DOC" || !bytes.Equal(d.File(0).Content, raw) {
		t.Fatalf("Original fehlt oder ist verändert: %s", names(d))
	}
	accounts(e, map[string]string{"2010": "-200.95", "1150": "15.95", "2110": "0.00"})
	if res := verify(e); res.Checked != 1 || len(res.Problems) != 0 {
		t.Errorf("Ablage: %+v", res)
	}
}

// business bucht einen Querschnitt aller Belegarten.
func business(e *txntest.Env) {
	e.T.Helper()
	terms(e, "K1", 30, 10, "3")
	terms(e, "L1", 14, 7, "2")
	n := po(e, pos{material: "M1", quantity: "10", price: "2,50"}, pos{material: "SVC", quantity: "2", price: "80"})
	book(e, "MIGO", n, nil)
	book(e, "MIRO", n, fields{"reference": "RE 1/26"}, 0, "amount", "27,77", 1, "tax_code", "V07")
	first := mixed(e)
	cancelled := mixed(e)
	cancel(e, "VF01", cancelled).WantOK("Storno")
	s := so(e, pos{material: "M1", quantity: "3", price: "0,13"})
	book(e, "VL01N", s, nil)
	book(e, "VF01", s, nil)
	pay(e, "F-28", "K1").Do("ALL", nil, nil).Do("SAVE", nil, nil).WantOK("Zahlung mit Skonto")
	reversePosting(e, e.Scalar(lastPayment))
	d := pay(e, "F-28", "K1")
	i := slices.IndexFunc(d.Table("items").Rows, func(r []string) bool { return r[0] == first })
	d.Do("SAVE", nil, set(d, i, "amount", "100", i, "discount", "3,33")).WantOK("Rate mit Skonto")
	pay(e, "F-53", "L1").Do("ALL", nil, nil).Do("SAVE", nil, nil).WantOK("Zahlungsausgang")
	pay(e, "F-28", "K1").Do("SAVE", fields{"advance": "50"}, nil).WantOK("Anzahlung")
	d = pay(e, "F-28", "K1")
	in := set(d, 0, "amount", "20")
	in["advances"] = setIn(d, "advances", 0, "amount", "20")["advances"]
	d.Do("SAVE", fields{"account": ""}, in).WantOK("Verrechnung")
	balanced(e)
}

func month() fields {
	now := time.Now()
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	return fields{"from": first.Format("20060102"), "to": first.AddDate(0, 1, -1).Format("20060102")}
}

func TestDatevSummenprobe(t *testing.T) {
	for _, chart := range []string{"SKR03", "SKR04"} {
		t.Run(chart, func(t *testing.T) {
			e := newEnv(t)
			business(e)
			extended(e)
			d := e.Start("ZDATEV")
			d.Do("EXECUTE", month(), nil).WantError("Einstellungen", "ohne Einstellungen")
			d.Do("CONFIG", nil, nil).Do("SAVE", fields{"consultant": "12", "client": "1", "chart": chart, "year_month": "1", "account_length": "4"}, nil).WantError("Beraternummer", "Bereich")
			d.Do("SAVE", fields{"consultant": "1001", "client": "77", "chart": chart, "year_month": "1", "account_length": "4"}, nil).WantOK("Einstellungen")

			// Fehlende Zuordnungen: Liste statt Datei.
			d.Do("EXECUTE", month(), nil).WantError("nichts exportiert", "ohne Zuordnung")
			if len(d.S.Files) != 0 || !slices.ContainsFunc(d.Table("missing").Rows, func(r []string) bool { return r[0] == "Personenkonto" && r[1] == "K1" }) ||
				!slices.ContainsFunc(d.Table("missing").Rows, func(r []string) bool { return r[0] == "Sachkonto" && r[1] == "4010" }) {
				t.Fatalf("Liste: %q", d.Table("missing").Rows)
			}
			a := e.Start("ZDATEV").Do("ACCOUNTS", nil, nil).WantOK("Konten")
			auto := map[string]string{"SKR03": "8400", "SKR04": "4400"}[chart]
			a.Do("SAVE", nil, setIn(a, "accounts", 0, "datev", auto)).WantError("Automatikkonto", "Automatik")
			a.Do("SUGGEST", nil, setIn(a, "accounts", 0, "datev", "")).WantOK("Vorschläge").Do("SAVE", nil, nil).WantOK("sichern")
			d.Do("ASSIGN", nil, nil).WantOK("Personenkonten")

			d.Do("EXECUTE", month(), nil).WantOK("Export")
			// Nur die Verrechnung mit der Rechnungskorrektur bleibt auf demselben Personenkonto.
			netting := e.Scalar(`SELECT g.number||'/'||g.fiscal_year FROM payment_item i JOIN payment y ON y.id = i.payment_id JOIN gl_document g ON g.id = y.gl_document_id
				JOIN invoice v ON v.id = i.invoice_id WHERE v.credit_note`)
			if len(d.S.Files) != 3 || !strings.HasSuffix(d.Msg("W"), "nicht enthalten: "+netting) || strings.Contains(d.Msg("W"), "BU-Schlüssel") {
				t.Fatalf("%d Dateien, %q", len(d.S.Files), d.Msg("W"))
			}
			datevProbe(e, d.File(0).Content, 8)
			want(e, "Audit", e.Scalar(`SELECT count(*) FROM audit_log WHERE action = 'export' AND obj_type = 'datev'`), "1")
			d.Do("EXECUTE", fields{"from": "20250701", "to": "20260131"}, nil).WantError("Wirtschaftsjahr", "zwei Jahre")
		})
	}
}

// datevProbe rechnet den Buchungsstapel zurück: Jedes Konto muss den Saldo des Hauptbuchs haben.
func datevProbe(e *txntest.Env, stapel []byte, minKeys int) {
	e.T.Helper()
	mapped := map[string]string{}
	e.Tx(func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT a.number, m.datev_account FROM datev_account_map m JOIN gl_account a ON a.id = m.account_id`)
		if err != nil {
			return err
		}
		var number, target string
		_, err = pgx.ForEachRow(rows, []any{&number, &target}, func() error { mapped[number] = target; return nil })
		return err
	})
	rows := bookings(e.T, stapel)
	keys := 0
	for i := range rows {
		if rows[i].Key != "" {
			keys++
		}
		for _, p := range []*string{&rows[i].Account, &rows[i].Contra} { // Personenkonten auf ihr Sammelkonto
			if len(*p) == 5 {
				*p = mapped[map[bool]string{true: "1110", false: "2010"}[(*p)[0] < '7']]
			}
		}
	}
	if keys < minKeys {
		e.T.Errorf("nur %d Zeilen mit BU-Schlüssel", keys)
	}
	got := datev.Balances(rows, func(k string) int64 { return map[string]int64{"2": 700, "3": 1900, "8": 700, "9": 1900}[k] },
		func(k string) string {
			return mapped[map[bool]string{true: "2050", false: "1150"}[k == "2" || k == "3"]]
		})
	for number, target := range mapped {
		want := saldo(e, number)
		if have := strconv.FormatFloat(float64(got[target])/100, 'f', 2, 64); have != want {
			e.T.Errorf("Konto %s (%s): Export %s, Hauptbuch %s", number, target, have, want)
		}
		delete(got, target)
	}
	if len(got) > 0 {
		e.T.Errorf("unbekannte Konten: %v", got)
	}
}

func bookings(t *testing.T, raw []byte) (out []datev.Row) {
	t.Helper()
	text, err := charmap.Windows1252.NewDecoder().Bytes(raw)
	if err != nil {
		t.Fatal(err)
	}
	r := csv.NewReader(bytes.NewReader(text))
	r.Comma, r.FieldsPerRecord = ';', -1
	list, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range list[2:] {
		n, err := strconv.ParseInt(strings.Replace(c[0], ",", "", 1), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		if c[1] == "H" {
			n = -n
		}
		out = append(out, datev.Row{Amount: n, Account: c[6], Contra: c[7], Key: c[8]})
	}
	return out
}

type gdpdu struct {
	Tables []struct {
		URL, Name string
		Range     struct{ From int }
		Variable  struct {
			Keys    []gdpduColumn `xml:"VariablePrimaryKey"`
			Columns []gdpduColumn `xml:"VariableColumn"`
			Foreign []struct {
				Name       []string
				References string
			} `xml:"ForeignKey"`
		} `xml:"VariableLength"`
	} `xml:"Media>Table"`
}

type gdpduColumn struct {
	Name    string
	Numeric *struct{ Accuracy int }
	Date    *struct{ Format string }
}

func TestPrueferexport(t *testing.T) {
	e := newEnv(t)
	profile(e)
	business(e)
	credit := extended(e)
	exec(e, `UPDATE partner SET name = E'=1+1;"x"\nzweite Zeile' WHERE tenant_id = $1 AND number = 'L2'`, e.Tenant)
	d := e.Start("ZGOBD").Do("EXECUTE", month(), nil).WantOK("Export")
	z, err := zip.NewReader(bytes.NewReader(d.File(0).Content), d.S.Files[0].Size)
	if err != nil {
		t.Fatal(err)
	}
	content := map[string][]byte{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content[f.Name], err = io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(string(content["SHA256SUMS.txt"])), "\n") {
		hash, name, _ := strings.Cut(line, "  ")
		if sum(content[name]) != hash {
			t.Errorf("Prüfsumme %s", name)
		}
	}
	var index gdpdu
	dec := xml.NewDecoder(bytes.NewReader(content["index.xml"]))
	if err := dec.Decode(&index); err != nil {
		t.Fatal(err)
	}
	if len(index.Tables) != 22 || strings.Count(string(content["SHA256SUMS.txt"]), ".csv") != 22 {
		t.Fatalf("%d Tabellen", len(index.Tables))
	}
	known, columns := map[string]int{}, map[string][]string{}
	for _, x := range index.Tables {
		known[x.Name] = len(x.Variable.Keys)
	}
	records := map[string][][]string{}
	for _, x := range index.Tables {
		r := csv.NewReader(bytes.NewReader(content[x.URL]))
		r.Comma = ';'
		rows, err := r.ReadAll()
		if err != nil {
			t.Fatalf("%s: %v", x.URL, err)
		}
		all := append(slices.Clone(x.Variable.Keys), x.Variable.Columns...)
		for _, c := range all {
			columns[x.Name] = append(columns[x.Name], c.Name)
		}
		if !slices.Equal(columns[x.Name], rows[0]) || x.Range.From != 2 {
			t.Errorf("%s: index.xml %v, CSV %v", x.URL, columns[x.Name], rows[0])
		}
		for _, f := range x.Variable.Foreign {
			if keys, ok := known[f.References]; !ok || keys != len(f.Name) || slices.ContainsFunc(f.Name, func(n string) bool { return !slices.Contains(columns[x.Name], n) }) {
				t.Errorf("%s: Fremdschlüssel %+v", x.URL, f)
			}
		}
		for _, row := range rows[1:] {
			for i, c := range all {
				if v := row[i]; v != "" && c.Numeric != nil {
					_, frac, _ := strings.Cut(v, ",")
					if _, err := strconv.ParseFloat(strings.Replace(v, ",", ".", 1), 64); err != nil || len(frac) != c.Numeric.Accuracy {
						t.Errorf("%s.%s: %q", x.URL, c.Name, v)
					}
				} else if v != "" && c.Date != nil {
					if _, err := time.Parse("02.01.2006", v); err != nil {
						t.Errorf("%s.%s: %q", x.URL, c.Name, v)
					}
				}
			}
		}
		records[x.Name] = rows[1:]
	}
	for name, sql := range map[string]string{"Belege": "gl_document", "Positionen": "gl_item", "Rechnungen": "invoice", "Rechnungspositionen": "invoice_item", "Rechnungssteuern": "invoice_tax",
		"Warenbewegungen": "goods_movement", "Zahlungen": "payment", "Zahlungspositionen": "payment_item", "Partner": "partner", "Material": "material", "Konten": "gl_account", "Anlagen": "document_attachment",
		"Preise": "price_condition", "Stuecklisten": "bom_item", "Fertigungsauftraege": "production_order"} {
		want(e, name, strconv.Itoa(len(records[name])), e.Scalar(`SELECT count(*) FROM `+sql))
	}
	field := func(table string, r []string, name string) string { return r[slices.Index(columns[table], name)] }
	orders := map[string]string{}
	for _, r := range records["Warenbewegungen"] {
		orders[field("Warenbewegungen", r, "Art")] = field("Warenbewegungen", r, "Auftrag")
	}
	for _, kind := range []string{"RECEIPT", "ISSUE", "RETURN", "CONSUME", "PRODUCE", "OPENING"} {
		if order, ok := orders[kind]; !ok || (order == "") != (kind == "OPENING") {
			t.Errorf("Bewegungsart %s: vorhanden %v, Auftrag %q", kind, ok, order)
		}
	}
	for _, r := range records["Rechnungen"] {
		correction := field("Rechnungen", r, "Rechnung") == credit
		if (field("Rechnungen", r, "Rechnungskorrektur") == "true") != correction || (field("Rechnungen", r, "Korrigierte_Rechnung") != "") != correction {
			t.Errorf("Rechnungskorrektur: %q", r)
		}
	}
	if !slices.ContainsFunc(records["Partner"], func(r []string) bool { return r[2] == `'=1+1;"x" zweite Zeile` }) || !strings.Contains(string(content["LIESMICH.txt"]), "in diesem Export: 3.") {
		t.Errorf("Formel nicht entschärft: %q", records["Partner"])
	}
	log := records["Auditlog"]
	for i := 1; i < len(log); i++ {
		if log[i][8] != log[i-1][9] {
			t.Fatal("Hash-Kette im Export unterbrochen")
		}
	}
	other := newEnv(t).Start("ZGOBD").Do("EXECUTE", month(), nil).WantOK("anderer Mandant")
	for _, r := range other.Table("files").Rows {
		if r[0] == "belege.csv" && r[1] != "0" {
			t.Errorf("fremde Belege: %s", r[1])
		}
	}
}

func box(d *txntest.Dialog, number string) string {
	for _, r := range d.Table("boxes").Rows {
		if r[0] == number {
			return r[2]
		}
	}
	return ""
}

// thisMonth ist der Zeitraum, in den die Tests buchen. Werte ermittelt FOTV für jedes Jahr.
func thisMonth() fields {
	now := time.Now()
	return fields{"year": now.Format("2006"), "period": now.Format("01")}
}

func TestVoranmeldung(t *testing.T) {
	e := newEnv(t)
	period := thisMonth()
	business(e)
	d := e.Start("FOTV").Do("EXECUTE", period, nil).WantOK("Werte")
	// Erlöse 100,00 + 0,39 zu 19 % und 100,00 zu 7 %; Skonto 3,33 auf 226,00 mindert beide.
	// Vorsteuer 27,77·19 % + 160·7 % = 16,48, abzüglich 2 % Skonto.
	want(e, "Kz 81", box(d, "81"), "98")
	want(e, "Kz 86", box(d, "86"), "98")
	want(e, "Kz 66", box(d, "66"), strings.Replace(saldo(e, "1150"), ".", ",", 1))
	kz83 := 98*19 + 98*7
	vst, _ := strconv.Atoi(strings.Replace(box(d, "66"), ",", "", 1))
	want(e, "Kz 83", box(d, "83"), strings.Replace(strconv.FormatFloat(float64(kz83-vst)/100, 'f', 2, 64), ".", ",", 1))
	if w := d.Msg("W"); strings.Contains(w, "Rechnung oder Skonto") || strings.Contains(w, "weicht um") || !strings.Contains(w, "TESTBETRIEB") {
		t.Errorf("Warnungen: %q", w)
	}

	// Handbuchungen auf Steuerkonten fallen auf.
	e.Start("FB50").Do("SAVE", fields{"document_date": day(0), "posting_date": day(0), "currency": "EUR", "header_text": "Hand"},
		map[string][][]string{"items": {{"", "2050", "", "5", "", "x"}, {"", "1020", "", "", "5", "x"}}}).WantOK("Handbuchung")
	if d.Do("EXECUTE", period, nil); !strings.Contains(d.Msg("W"), "ohne Rechnung oder Skonto") {
		t.Errorf("Handbuchung nicht gemeldet: %q", d.Msg("W"))
	}

	// Ein Kennzeichen ohne Kennzahl verhindert die Anmeldung.
	n := so(e, pos{material: "SVC", quantity: "1", price: "10"})
	book(e, "VL01N", n, nil)
	book(e, "VF01", n, nil, 0, "tax_code", "A00")
	d.Do("EXECUTE", period, nil).WantError("FTXP", "ohne Kennzahl")
	tax := e.Start("FTXP")
	i := slices.IndexFunc(tax.Table("codes").Rows, func(r []string) bool { return r[0] == "A00" })
	tax.Do("SAVE", nil, setIn(tax, "codes", i, "box", "81")).WantError("passt nicht", "falsche Kennzahl")
	tax.Do("SAVE", nil, setIn(tax, "codes", i, "box", "48", i, "key", "-", i, "category", "E", i, "reason", "§ 4 UStG")).WantOK("zuordnen")
	d.Do("EXECUTE", period, nil).WantOK("mit Kennzahl")
	want(e, "Kz 48", box(d, "48"), "10")
}

// Jeder hinterlegte Vordruck lässt sich erzeugen und übermitteln, unabhängig vom heutigen
// Datum: Dezember und 4. Quartal meldet man erst im Folgejahr.
func TestVoranmeldungUebermitteln(t *testing.T) {
	for _, year := range elster.Years() {
		y := strconv.Itoa(year)
		t.Run(y, func(t *testing.T) { transmit(newEnv(t), y) })
	}
}

func transmit(e *txntest.Env, year string) {
	t := e.T
	period := fields{"year": year, "period": "01"}
	posted := fields{"posting_date": year + "0101"}
	n := so(e, pos{material: "SVC", quantity: "1", price: "98"})
	book(e, "VL01N", n, posted)
	book(e, "VF01", n, posted)
	d := e.Start("FOTV").Do("EXECUTE", period, nil).WantOK("Werte")
	if w := d.Msg("W"); strings.Contains(w, "Hinterlegt") {
		t.Errorf("Warnungen: %q", w)
	}
	d.Do("PREPARE", period, nil).WantError("OBY6", "ohne Firmenprofil")
	profile(e)
	d.Do("XML", period, nil).WantOK("XML")
	if x := string(d.File(0).Content); !strings.Contains(x, "<Jahr>"+year+"<") || !strings.Contains(x, "<Kz81>98<") || !strings.Contains(x, "<Steuernummer>2888012345678<") || strings.Contains(x, "Kz10") {
		t.Errorf("XML: %s", x)
	}

	// Testversand gilt nie als abgegeben, auch nicht für die nächste Anmeldung.
	d.Do("PREPARE", period, nil).WantOK("vorbereiten")
	e.Start("FOTV").Do("EXECUTE", period, nil).Do("PREPARE", period, nil).WantError("offen", "zweite Übermittlung")
	d.Do("SUBMIT", nil, nil).WantOK("Testversand")
	if d.Msg("S") != "" || !strings.Contains(d.Msg("W"), "NICHT abgegeben") || !strings.Contains(d.Table("returns").Rows[0][4], "TEST") {
		t.Errorf("%q %q", d.Msg("S"), d.Table("returns").Rows)
	}
	want(e, "Status", e.Scalar(`SELECT status || ' ' || test || ' ' || provider FROM vat_return`), "TEST true MOCK")
	want(e, "Audit", e.Scalar(`SELECT new_value->>'test' FROM audit_log WHERE obj_type = 'vat_return' AND action = 'finish'`), "true")
	if d.Do("EXECUTE", period, nil).WantOK("erneut"); strings.Contains(d.Msg("I"), "berichtigte") {
		t.Error("Test zählt als abgegeben")
	}
	d.Do("EXECUTE", period, nil).Do("PREPARE", period, nil).WantOK("vorbereiten").Do("BACK", nil, nil).WantOK("abbrechen")
	want(e, "abgebrochen", e.Scalar(`SELECT status FROM vat_return ORDER BY seq DESC LIMIT 1`), "REJECTED")

	// Offener Ausgang wird von Hand geklärt; danach ist die nächste Anmeldung berichtigt.
	exec(e, `INSERT INTO vat_return (tenant_id, year, period, corrected, provider, test, boxes, payload, created_by) VALUES ($1, $2::text::int, $3, false, 'ERIC', false, '{"83":1}', 'x', 't')`,
		e.Tenant, year, period["period"])
	d = e.Start("FOTV").Pick("returns", 0).WantOK("klären")
	d.Do("ARRIVED", nil, nil).WantError("", "ohne Ticket")
	d.Do("ARRIVED", fields{"ticket": "et123"}, nil).WantOK("angekommen")
	if d.Do("EXECUTE", period, nil).WantOK("Werte"); !strings.Contains(d.Msg("I"), "berichtigte") {
		t.Errorf("Berichtigung nicht erkannt: %q", d.Msg("I"))
	}
	d.Pick("returns", 0).WantError("schon festgehalten", "zweimal klären")
}

// Ohne hinterlegten Vordruck gibt es Werte, aber weder XML noch Übermittlung.
func TestVoranmeldungOhneVordruck(t *testing.T) {
	e := newEnv(t)
	profile(e)
	years := elster.Years()
	for _, year := range []int{years[0] - 1, years[len(years)-1] + 1} {
		period := fields{"year": strconv.Itoa(year), "period": "12"}
		d := e.Start("FOTV").Do("EXECUTE", period, nil).WantOK("Werte")
		if !strings.Contains(d.Msg("W"), "Hinterlegt") {
			t.Errorf("%d: keine Warnung, %q", year, d.Msg("W"))
		}
		d.Do("XML", period, nil).WantError("Hinterlegt", "XML")
		d.Do("PREPARE", period, nil).WantError("Hinterlegt", "Übermittlung")
	}
	want(e, "nichts vorbereitet", e.Scalar(`SELECT count(*) FROM vat_return`), "0")
}

func TestDachRechteUndMandant(t *testing.T) {
	e := newEnv(t)
	profile(e)
	reader := e.AddUser("leser")
	for _, code := range []string{"OBY6", "FTXP", "ZDATEV", "ZGOBD", "FOTV"} {
		if _, err := e.Reg.Start(context.Background(), e.Pool, nil, e.Tenant, reader, code); err == nil {
			t.Errorf("%s ohne Recht gestartet", code)
		}
	}
	if other := newEnv(t).Start("OBY6"); other.Field("name") != "" {
		t.Errorf("fremdes Firmenprofil: %s", other.Field("name"))
	}
}
