package finance

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/datev"
	"github.com/talvix/server/internal/modules/flow"
	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
)

// taxedPart ist ein versteuerter Teil eines Belegs: aus einer Rechnung oder dem Skonto
// einer Zahlung. Vorzeichen wie im Beleg: Soll positiv.
type taxedPart struct {
	Code       string
	Rate       int64
	Base, Tax  int64
	TaxAccount string // Steuerkonto des Kennzeichens in TALVIX
	Invoice    string // Nummer der Rechnung
	Reference  string // Belegfeld 1
	Discount   bool
	POS        bool // Kassenumsatz, ohne Rechnung und Partner
}

// invoiceRef ist eine Rechnung, die ein Beleg bucht oder ausgleicht.
type invoiceRef struct {
	Number, Reference, Kind string
	Gross                   int64
	Amount, Discount        int64 // nur Zahlungen
	Partner, Account        string
	payment                 bool
	credit                  bool // Rechnungskorrektur
	reversed                bool // Stornobeleg der Zahlung
}

// field1 ist das Belegfeld 1: bei Eingangsrechnungen die Nummer des Lieferanten.
func (r invoiceRef) field1() string {
	if r.Kind == "SUPPLIER" && r.Reference != "" {
		return r.Reference
	}
	return r.Number
}

type ledgerLine struct {
	Account uuid.UUID
	Number  string
	Kind    string
	Amount  int64
	Text    string
}

// ledgerDoc ist ein Buchungsbeleg mit allem, was über seine Steuern bekannt ist.
type ledgerDoc struct {
	ID                        uuid.UUID
	Number                    string
	Year                      int
	DocumentDate, PostingDate time.Time
	Reference, Text, Currency string
	Closing                   bool
	lines                     []ledgerLine
	invoices                  []invoiceRef
	taxes                     []taxedPart
	unresolved                bool // Skonto ohne gespeicherte Aufteilung und nicht eindeutig
}

func (d *ledgerDoc) key() string { return d.Number + "/" + strconv.Itoa(d.Year) }

// loadLedger liest die Belege eines Zeitraums in einer Währung, sortiert nach Datum und Nummer.
func loadLedger(c *txn.Ctx, from, to time.Time, currency string) ([]*ledgerDoc, error) {
	const scope = `d.tenant_id = $1 AND d.posting_date BETWEEN $2 AND $3 AND d.currency = $4`
	args := []any{c.TenantID, from, to, currency}
	var docs []*ledgerDoc
	byID := map[uuid.UUID]*ledgerDoc{}
	rows, err := c.Tx.Query(c, `SELECT d.id, d.number, d.fiscal_year, d.document_date, d.posting_date, d.reference, d.header_text, d.currency,
			EXISTS (SELECT 1 FROM fiscal_closing_document x WHERE x.tenant_id = d.tenant_id AND x.gl_document_id IN (d.id, d.reversal_of))
		FROM gl_document d WHERE `+scope+` ORDER BY d.posting_date, d.fiscal_year, d.number::bigint`, args...)
	if err != nil {
		return nil, err
	}
	var d ledgerDoc
	if _, err = pgx.ForEachRow(rows, []any{&d.ID, &d.Number, &d.Year, &d.DocumentDate, &d.PostingDate, &d.Reference, &d.Text, &d.Currency, &d.Closing}, func() error {
		x := d
		docs = append(docs, &x)
		byID[x.ID] = &x
		return nil
	}); err != nil {
		return nil, err
	}

	var id uuid.UUID
	var l ledgerLine
	if rows, err = c.Tx.Query(c, `SELECT i.document_id, a.id, a.number, a.kind, (CASE i.side WHEN 'DEBIT' THEN i.amount ELSE -i.amount END*100)::bigint, i.text
		FROM gl_item i JOIN gl_document d ON d.tenant_id = i.tenant_id AND d.id = i.document_id
		JOIN gl_account a ON a.tenant_id = i.tenant_id AND a.id = i.account_id WHERE `+scope+` ORDER BY i.document_id, i.pos`, args...); err != nil {
		return nil, err
	}
	if _, err = pgx.ForEachRow(rows, []any{&id, &l.Account, &l.Number, &l.Kind, &l.Amount, &l.Text}, func() error {
		byID[id].lines = append(byID[id].lines, l)
		return nil
	}); err != nil {
		return nil, err
	}

	// Rechnungen und ihre Stornobelege; Letztere haben eigene Zeilen mit negativen Beträgen.
	var r invoiceRef
	if rows, err = c.Tx.Query(c, `SELECT d.id, v.number, v.reference, v.kind, (v.gross*100)::bigint, p.number, p.datev_account, v.credit_note
		FROM gl_document d JOIN invoice v ON v.tenant_id = d.tenant_id AND v.gl_document_id = d.id
		JOIN partner p ON p.tenant_id = v.tenant_id AND p.id = v.partner_id WHERE `+scope, args...); err != nil {
		return nil, err
	}
	if _, err = pgx.ForEachRow(rows, []any{&id, &r.Number, &r.Reference, &r.Kind, &r.Gross, &r.Partner, &r.Account, &r.credit}, func() error {
		byID[id].invoices = append(byID[id].invoices, r)
		return nil
	}); err != nil {
		return nil, err
	}
	var t taxedPart
	var kind string
	if rows, err = c.Tx.Query(c, `SELECT d.id, x.tax_code, (x.rate*100)::bigint, (x.base*100)::bigint, (x.tax*100)::bigint, t.account_number, v.number, v.reference, v.kind
		FROM gl_document d JOIN invoice v ON v.tenant_id = d.tenant_id AND v.gl_document_id = d.id
		JOIN invoice_tax x ON x.tenant_id = v.tenant_id AND x.invoice_id = v.id
		JOIN tax_code t ON t.tenant_id = x.tenant_id AND t.code = x.tax_code WHERE `+scope+` ORDER BY d.id, x.tax_code`, args...); err != nil {
		return nil, err
	}
	if _, err = pgx.ForEachRow(rows, []any{&id, &t.Code, &t.Rate, &t.Base, &t.Tax, &t.TaxAccount, &t.Invoice, &t.Reference, &kind}, func() error {
		x := t
		if x.Reference = (invoiceRef{Number: x.Invoice, Reference: x.Reference, Kind: kind}).field1(); kind == "CUSTOMER" {
			x.Base, x.Tax = -x.Base, -x.Tax
		}
		byID[id].taxes = append(byID[id].taxes, x)
		return nil
	}); err != nil {
		return nil, err
	}

	// Kassenumsätze: Der Stornobeleg verweist nur auf das Original.
	var reversed bool
	t = taxedPart{POS: true}
	if rows, err = c.Tx.Query(c, `SELECT d.id, x.tax_code, (x.rate*100)::bigint, (x.base*100)::bigint, (x.tax*100)::bigint, t.account_number, s.receipt, s.gl_document_id <> d.id
		FROM gl_document d JOIN pos_sale s ON s.tenant_id = d.tenant_id AND s.gl_document_id IN (d.id, d.reversal_of)
		JOIN pos_sale_tax x ON x.tenant_id = s.tenant_id AND x.sale_id = s.id
		JOIN tax_code t ON t.tenant_id = x.tenant_id AND t.code = x.tax_code WHERE `+scope+` ORDER BY d.id, x.tax_code`, args...); err != nil {
		return nil, err
	}
	if _, err = pgx.ForEachRow(rows, []any{&id, &t.Code, &t.Rate, &t.Base, &t.Tax, &t.TaxAccount, &t.Reference, &reversed}, func() error {
		x := t
		if !reversed { // Erlöse stehen im Haben
			x.Base, x.Tax = -x.Base, -x.Tax
		}
		byID[id].taxes = append(byID[id].taxes, x)
		return nil
	}); err != nil {
		return nil, err
	}

	// Zahlungen: Der Stornobeleg hat keine eigene Zahlung, er verweist auf das Original.
	const payments = ` FROM gl_document d JOIN payment y ON y.tenant_id = d.tenant_id AND y.gl_document_id IN (d.id, d.reversal_of)
		JOIN payment_item i ON i.tenant_id = y.tenant_id AND i.payment_id = y.id
		JOIN invoice v ON v.tenant_id = i.tenant_id AND v.id = i.invoice_id `
	r = invoiceRef{payment: true}
	if rows, err = c.Tx.Query(c, `SELECT d.id, v.number, v.reference, v.kind, (v.gross*100)::bigint, (i.amount*100)::bigint, (i.discount*100)::bigint,
			p.number, p.datev_account, y.gl_document_id <> d.id, v.credit_note`+payments+`
		JOIN partner p ON p.tenant_id = v.tenant_id AND p.id = v.partner_id WHERE `+scope+` ORDER BY d.id, v.seq`, args...); err != nil {
		return nil, err
	}
	if _, err = pgx.ForEachRow(rows, []any{&id, &r.Number, &r.Reference, &r.Kind, &r.Gross, &r.Amount, &r.Discount, &r.Partner, &r.Account, &r.reversed, &r.credit}, func() error {
		byID[id].invoices = append(byID[id].invoices, r)
		return nil
	}); err != nil {
		return nil, err
	}
	// Fehlt die Aufteilung (Zahlungen vor Version 0.5), ist sie nur bei einem einzigen
	// Steuerkennzeichen eindeutig.
	var count int
	if rows, err = c.Tx.Query(c, `SELECT d.id, x.tax_code, (x.rate*100)::bigint, (coalesce(s.base, 0)*100)::bigint, (coalesce(s.tax, 0)*100)::bigint, t.account_number,
			v.number, CASE WHEN s.tax_code IS NOT NULL THEN 0 ELSE count(*) OVER (PARTITION BY d.id, v.id) END`+payments+`
		JOIN invoice_tax x ON x.tenant_id = v.tenant_id AND x.invoice_id = v.id
		JOIN tax_code t ON t.tenant_id = x.tenant_id AND t.code = x.tax_code
		LEFT JOIN payment_item_tax s ON s.tenant_id = i.tenant_id AND s.payment_id = i.payment_id AND s.invoice_id = i.invoice_id AND s.tax_code = x.tax_code
		WHERE `+scope+` AND i.discount > 0 ORDER BY d.id, v.seq, x.tax_code`, args...); err != nil {
		return nil, err
	}
	t = taxedPart{Discount: true}
	_, err = pgx.ForEachRow(rows, []any{&id, &t.Code, &t.Rate, &t.Base, &t.Tax, &t.TaxAccount, &t.Invoice, &count}, func() error {
		doc, x := byID[id], t
		n := slices.IndexFunc(doc.invoices, func(r invoiceRef) bool { return r.Number == x.Invoice })
		ref := doc.invoices[n]
		switch {
		case count > 1:
			doc.unresolved = true
			return nil
		case count == 1:
			x.Tax = datev.Included(ref.Discount, x.Rate)
			x.Base = ref.Discount - x.Tax
		}
		x.Reference = ref.field1()
		if (ref.Kind == "SUPPLIER") != ref.reversed {
			x.Base, x.Tax = -x.Base, -x.Tax
		}
		doc.taxes = append(doc.taxes, x)
		return nil
	})
	return docs, err
}

// missing ist eine fehlende Zuordnung, die den Export verhindert.
type missing struct{ kind, number, name string }

// datevMap übersetzt Konten und Kennzeichen; was fehlt, sammelt sich in missing.
type datevMap struct {
	accounts map[string]string // TALVIX-Konto → DATEV-Konto
	names    map[string]string
	taxes    map[string]taxSetting
	scale    int64 // Personenkonten haben eine Stelle mehr als Sachkonten
	missing  map[missing]bool
}

func (m *datevMap) account(number string) string {
	a := m.accounts[number]
	if a == "" {
		m.missing[missing{txn.T("Sachkonto"), number, m.names[number]}] = true
	}
	return a
}

func (m *datevMap) partner(r invoiceRef) string {
	if r.Account == "" {
		role := master.Customer
		if r.Kind == "SUPPLIER" {
			role = master.Supplier
		}
		m.missing[missing{txn.T("Personenkonto"), r.Partner, partnerRole(role)}] = true
		return ""
	}
	return m.personal(r.Account)
}

func (m *datevMap) personal(account string) string {
	n, _ := strconv.ParseInt(account, 10, 64)
	return strconv.FormatInt(n*m.scale, 10)
}

func partnerRole(role string) string {
	if role == master.Supplier {
		return txn.T("Lieferant")
	}
	return txn.T("Kunde")
}

// document setzt einen Beleg in DATEV-Konten um. Forderungen und Verbindlichkeiten
// laufen über Personenkonten, soweit der Beleg zu einer Rechnung gehört.
func (m *datevMap) document(d *ledgerDoc) datev.Document {
	out := datev.Document{Number: d.key(), Date: d.PostingDate, DocumentDate: d.DocumentDate, Reference: d.Reference, Text: d.Text}
	taxAccounts := map[string]bool{}
	for _, t := range d.taxes {
		taxAccounts[t.TaxAccount] = true
	}
	partners := map[string]string{} // Rechnung → Personenkonto
	for _, r := range d.invoices {
		partners[r.Number] = m.partner(r)
	}
	var register string // Kassenumsatz: Geldkonto statt Personenkonto
	pos := slices.ContainsFunc(d.taxes, func(t taxedPart) bool { return t.POS })
	var base string // Konto der Entgelte: größte Gegenposition ohne Steuer
	var baseAmount int64
	for _, l := range d.lines {
		x := datev.Line{Amount: l.Amount, Text: l.Text}
		if r := d.partnerLine(l); r != nil {
			x.Account, x.Reference = partners[r.Number], r.field1()
			if !r.payment {
				out.Reference = r.field1()
			}
		} else {
			x.Account = m.account(l.Number)
			if pos && l.Kind == "ASSET" && register == "" {
				register = x.Account
			}
			candidate := !taxAccounts[l.Number] && (len(d.invoices) > 0 && !d.invoices[0].payment || strings.HasPrefix(l.Text, "Skonto ") || pos && l.Kind == "REVENUE")
			if size := max(l.Amount, -l.Amount); candidate && size > baseAmount {
				base, baseAmount = x.Account, size
			}
		}
		out.Lines = append(out.Lines, x)
	}
	for _, t := range d.taxes {
		s := m.taxes[t.Code]
		if s.Key == "" && (t.Base != 0 || t.Tax != 0) {
			m.missing[missing{txn.T("Steuerkennzeichen"), t.Code, s.text()}] = true
		}
		partner := partners[t.Invoice]
		if t.POS {
			partner = register
		}
		if base == "" || partner == "" {
			continue
		}
		text := d.Text
		if t.Discount {
			text = "Skonto " + t.Invoice
		}
		out.Taxes = append(out.Taxes, datev.TaxPart{Partner: partner, Base: base, Tax: m.accounts[t.TaxAccount], BaseAmount: t.Base, TaxAmount: t.Tax,
			Rate: t.Rate, Key: strings.TrimPrefix(s.Key, none), Text: text, Reference: t.Reference})
	}
	return out
}

// partnerLine erkennt die Position auf dem Forderungs- oder Verbindlichkeitskonto.
func (d *ledgerDoc) partnerLine(l ledgerLine) *invoiceRef {
	for i := range d.invoices {
		r := &d.invoices[i]
		want, kind, name := r.Gross, "ASSET", string(flow.CustomerInvoice)
		if r.Kind == "SUPPLIER" {
			want, kind, name = -want, "LIABILITY", string(flow.SupplierInvoice)
		}
		if r.credit {
			name = string(flow.CreditNote)
		}
		if !r.payment {
			if l.Kind == kind && l.Amount == want {
				return r
			}
			continue
		}
		prefix := "Ausgleich " + name + " " + r.Number
		if l.Text == prefix || strings.HasPrefix(l.Text, prefix+" (") {
			return r
		}
	}
	return nil
}
