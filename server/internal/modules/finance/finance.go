// Package finance enthält die Sachbuchhaltung: Belege erfassen (FB50), Salden,
// Einzelposten, Beleganzeige und Storno (FBL3N), Zahlungen mit Ausgleich offener
// Rechnungen (F-28, F-53), offene Posten (FBL5N, FBL1N), Mahnungen (F150),
// Kontoauszüge (FF_5), Buchungsperioden (OB52), Bilanz und GuV (FC10) und
// Jahresabschluss (FAGLGVTR).
package finance

import (
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
)

const (
	helpAccount    = "gl_account"
	helpAccountAll = "gl_account_all"
)

var kinds = []txn.Option{
	{Value: "ASSET", Text: txn.T("Aktiva (Vermögen)")},
	{Value: "LIABILITY", Text: txn.T("Passiva (Verbindlichkeiten)")},
	{Value: "EQUITY", Text: txn.T("Eigenkapital")},
	{Value: "REVENUE", Text: txn.T("Ertrag")},
	{Value: "EXPENSE", Text: txn.T("Aufwand")},
}

// Register meldet die Transaktionen des Moduls an.
func Register(r *txn.Registry) {
	r.Program("FB50", func() txn.Program { return &entry{} })
	r.Program("FBL3N", func() txn.Program { return &balances{} })
	r.Program("OB52", func() txn.Program { return &periods{} })
	r.Program("F150", func() txn.Program { return &dunning{} })
	r.Program("FF_5", func() txn.Program { return &bank{} })
	r.Program("FC10", func() txn.Program { return financialStatement{} })
	r.Program("FAGLGVTR", func() txn.Program { return &closing{} })
	r.Program("FTXP", func() txn.Program { return &taxSettings{} })
	r.Program("ZDATEV", func() txn.Program { return &datevExport{} })
	r.Program("ZGOBD", func() txn.Program { return gobdExport{} })
	r.Program("FOTV", func() txn.Program { return &vatReturn{} })
	for _, k := range []*payKind{incoming, outgoing} {
		r.Program(k.code, func() txn.Program { return &payment{k: k} })
		r.Program(k.list, func() txn.Program { return &openItems{k: k} })
	}
	r.Help(helpMoney, func(c *txn.Ctx, q string) ([]txn.Option, error) {
		return c.QueryOptions(`SELECT number, name FROM gl_account
			WHERE NOT blocked AND kind = 'ASSET' AND (number ILIKE $1 OR name ILIKE $1) ORDER BY number LIMIT $2`, q)
	})
	r.Help(helpAccount, func(c *txn.Ctx, q string) ([]txn.Option, error) {
		return c.QueryOptions(`SELECT number, name FROM gl_account
			WHERE NOT blocked AND (number ILIKE $1 OR name ILIKE $1) ORDER BY number LIMIT $2`, q)
	})
	r.Help(helpAccountAll, func(c *txn.Ctx, q string) ([]txn.Option, error) {
		return master.BlockedOptions(c, `SELECT number, CASE WHEN blocked THEN 'X' ELSE '-' END || name FROM gl_account
			WHERE number ILIKE $1 OR name ILIKE $1 ORDER BY number LIMIT $2`, q)
	})
}

type line struct {
	AccountID uuid.UUID `json:"-"`
	Account   string    `json:"account"`
	Name      string    `json:"-"`
	Debit     int64     `json:"debit_cents"`
	Credit    int64     `json:"credit_cents"`
	Text      string    `json:"text"`
}

type document struct {
	ID           uuid.UUID
	Year         int
	Number       string
	DocumentDate time.Time
	PostingDate  time.Time
	Reference    string
	HeaderText   string
	Currency     string
	ReversalOf   *uuid.UUID
	Lines        []line
	closing      bool // Abschlussbeleg oder dessen Gegenbeleg: bucht trotz gesperrter Periode
}

func (d document) key() string { return d.Number + "/" + strconv.Itoa(d.Year) }

func (d document) sums() (debit, credit int64) {
	for _, l := range d.Lines {
		debit += l.Debit
		credit += l.Credit
	}
	return
}

// post bucht den Beleg: Nummer je Geschäftsjahr, Kopf, Positionen, Audit.
func post(c *txn.Ctx, d *document) error {
	if debit, credit := d.sums(); len(d.Lines) < 2 || debit != credit {
		return fmt.Errorf("finance: Beleg nicht ausgeglichen")
	}
	if !d.closing {
		if err := checkPeriod(c, d.PostingDate); err != nil {
			return err
		}
	}
	d.Year = d.PostingDate.Year()
	var err error
	if d.Number, err = c.NextNumber("GL_"+strconv.Itoa(d.Year), 1); err != nil {
		return err
	}
	// Ein gleichzeitiges Storno desselben Belegs wartet hier auf den anderen
	// Schritt und erhält dann keine Zeile.
	err = c.Tx.QueryRow(c, `INSERT INTO gl_document (tenant_id, fiscal_year, number, document_date, posting_date,
			reference, header_text, currency, reversal_of, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) ON CONFLICT (tenant_id, reversal_of) DO NOTHING RETURNING id`,
		c.TenantID, d.Year, d.Number, d.DocumentDate, d.PostingDate, d.Reference, d.HeaderText, d.Currency,
		d.ReversalOf, c.UserID.String()).Scan(&d.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return txn.Errorf("Der Beleg wurde bereits storniert")
	}
	if err != nil {
		return err
	}
	b := &pgx.Batch{}
	for i, l := range d.Lines {
		side, amount := "DEBIT", l.Debit
		if l.Credit > 0 {
			side, amount = "CREDIT", l.Credit
		}
		b.Queue(`INSERT INTO gl_item (tenant_id, document_id, pos, account_id, side, amount, text)
			VALUES ($1,$2,$3,$4,$5,$6::text::numeric,$7)`,
			c.TenantID, d.ID, i+1, l.AccountID, side, txn.SQLDecimal(amount, 2), l.Text)
	}
	if err := c.Tx.SendBatch(c, b).Close(); err != nil {
		return err
	}
	return c.Audit("create", "gl_document", d.key(), nil, map[string]any{
		"document_date": txn.FormatDate(d.DocumentDate), "posting_date": txn.FormatDate(d.PostingDate),
		"reference": d.Reference, "header_text": d.HeaderText, "currency": d.Currency,
		"reversal_of": d.ReversalOf, "items": d.Lines})
}

func today() time.Time {
	y, m, d := time.Now().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// parseDate ordnet Datumsfehler dem Feld zu; leer ist ein Fehler.
func parseDate(in txn.Input, field, label string) (time.Time, error) {
	if err := txn.Required(field, label, in.Get(field)); err != nil {
		return time.Time{}, err
	}
	d, err := txn.ParseDate(label, in.Get(field))
	if err != nil {
		return d, txn.FieldErrorf(field, "%s", err)
	}
	return d, nil
}

// Share = total · part / whole, kaufmännisch gerundet; alle Werte nicht negativ, whole > 0.
func Share(total, part, whole int64) int64 {
	p := new(big.Int).Mul(big.NewInt(total), big.NewInt(part))
	p.Add(p.Lsh(p, 1), big.NewInt(whole)).Quo(p, new(big.Int).Lsh(big.NewInt(whole), 1))
	return p.Int64()
}

func money(v int64) string { return txn.FormatDecimal(v, 2) }

// amountOrEmpty lässt die unbenutzte Seite einer Position leer.
func amountOrEmpty(v int64) string {
	if v == 0 {
		return ""
	}
	return money(v)
}

func kindText(kind string) string {
	for _, o := range kinds {
		if o.Value == kind {
			return o.Text
		}
	}
	return kind
}

func show(name, label, typ, value string) txn.Field {
	f := txn.Field{Name: name, Label: label, Type: typ, ReadOnly: true, Value: value}
	if typ == txn.Dec {
		f.Decimals = 2
	}
	return f
}

func amountCol(field, header string) txn.Column {
	return txn.Column{Field: field, Header: header, Type: txn.Dec, Decimals: 2, Width: 130, Align: "right"}
}
