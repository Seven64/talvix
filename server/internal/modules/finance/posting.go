package finance

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/flow"
	"github.com/talvix/server/internal/txn"
)

// Entry ist eine Buchungszeile eines anderen Moduls: entweder über Purpose
// (Kontenfindung) oder über Tax (Konto des Steuerkennzeichens). Amount ist
// Soll positiv, Haben negativ; Zeilen mit 0 entfallen.
type Entry struct {
	Purpose Purpose
	Tax     TaxCode
	Amount  int64 // Cent
	Text    string
}

type Posting struct {
	DocumentDate, PostingDate       time.Time
	Reference, HeaderText, Currency string
	Entries                         []Entry
}

// Post bucht wie FB50 und liefert ID und „Nummer/Jahr". Ein Vorgang ohne Wert
// erzeugt keinen Beleg; id ist dann nil.
func Post(c *txn.Ctx, p Posting) (id *uuid.UUID, key string, err error) {
	d := document{DocumentDate: p.DocumentDate, PostingDate: p.PostingDate, Reference: p.Reference, HeaderText: p.HeaderText, Currency: p.Currency}
	if d.Lines, err = entryLines(c, p.Entries); err != nil || len(d.Lines) == 0 {
		return nil, "", err
	}
	if err := post(c, &d); err != nil {
		return nil, "", err
	}
	return &d.ID, d.key(), nil
}

// entryLines ermittelt die Konten und lässt Zeilen ohne Betrag weg.
func entryLines(c *txn.Ctx, entries []Entry) ([]line, error) {
	rows, err := c.Tx.Query(c, `SELECT purpose, account_number FROM account_determination WHERE tenant_id = $1`, c.TenantID)
	if err != nil {
		return nil, err
	}
	determination, numbers := map[string]string{}, []string{}
	var purpose, number string
	if _, err = pgx.ForEachRow(rows, []any{&purpose, &number}, func() error {
		determination[purpose] = number
		numbers = append(numbers, number)
		return nil
	}); err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.Tax.Code != "" {
			numbers = append(numbers, e.Tax.Account)
		}
	}
	accounts, err := findAccounts(c, numbers)
	if err != nil {
		return nil, err
	}
	var out []line
	for _, e := range entries {
		if e.Amount == 0 {
			continue
		}
		l := line{Text: e.Text}
		var a account
		if e.Tax.Code != "" {
			l.Account = e.Tax.Account
			a, err = usable(e.Tax.Text(), e.Tax.Account, accounts, balanceSheet)
		} else {
			l.Account, a, err = resolve(e.Purpose, determination, accounts)
		}
		if err != nil {
			return nil, err
		}
		l.AccountID, l.Name = a.id, a.name
		if e.Amount > 0 {
			l.Debit = e.Amount
		} else {
			l.Credit = -e.Amount
		}
		out = append(out, l)
	}
	return out, nil
}

// Reverse bucht den Gegenbeleg zu einem mit Post erzeugten Beleg auf dessen Konten.
// extra ergänzt ausgeglichene Zeilen, etwa eine Preisdifferenz.
func Reverse(c *txn.Ctx, id uuid.UUID, date time.Time, reference string, extra ...Entry) (uuid.UUID, string, error) {
	var year int
	var number string
	if err := c.Tx.QueryRow(c, `SELECT fiscal_year, number FROM gl_document WHERE tenant_id = $1 AND id = $2`, c.TenantID, id).
		Scan(&year, &number); err != nil {
		return uuid.Nil, "", err
	}
	d, _, _, err := readDocument(c, year, number)
	if err != nil {
		return uuid.Nil, "", err
	}
	lines, err := entryLines(c, extra)
	if err != nil {
		return uuid.Nil, "", err
	}
	r, err := reverse(c, d, date, reference, lines...)
	return r.ID, r.key(), err
}

// origin nennt den Vorgang, der den Beleg erzeugt hat, sonst leer.
func origin(c *txn.Ctx, id uuid.UUID) (string, error) {
	var kind, number string
	err := c.Tx.QueryRow(c, `SELECT kind, number
		FROM goods_movement WHERE tenant_id = $1 AND gl_document_id = $2
		UNION ALL SELECT CASE WHEN kind = 'SUPPLIER' THEN 'SI' WHEN credit_note THEN 'CN' ELSE 'CI' END, number
		FROM invoice WHERE tenant_id = $1 AND gl_document_id = $2
		UNION ALL SELECT 'YC', f.fiscal_year::text FROM fiscal_closing_document x
		JOIN fiscal_closing f ON f.tenant_id = x.tenant_id AND f.id = x.closing_id
		WHERE x.tenant_id = $1 AND x.gl_document_id = $2
		UNION ALL SELECT 'POS', register || ' ' || receipt FROM pos_sale WHERE tenant_id = $1 AND gl_document_id = $2 LIMIT 1`, c.TenantID, id).Scan(&kind, &number)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	switch kind {
	case "RECEIPT":
		return txn.T("Wareneingang %s", number), nil
	case "ISSUE":
		return txn.T("Warenausgang %s", number), nil
	case "RETURN", "OPENING", "CONSUME", "PRODUCE", "FREE_IN", "FREE_OUT", "POS_IN", "POS_OUT":
		return txn.T("%s %s", flow.MovementKind(kind).Text(), number), nil
	case "CN":
		return txn.T("%s %s", flow.CreditNote.Text(), number), nil
	case "SI":
		return txn.T("Eingangsrechnung %s", number), nil
	case "POS":
		return txn.T("Kassenumsatz %s", number), nil
	case "YC":
		return txn.T("Jahresabschluss %s", number), nil
	}
	return txn.T("Faktura %s", number), nil
}

// reversalText ist der gespeicherte Kopftext eines Stornobelegs (ohne Belegschlüssel).
const reversalText = "Storno zu Beleg "

// reverse bucht den Gegenbeleg zu d mit vertauschten Seiten.
func reverse(c *txn.Ctx, d document, date time.Time, reference string, extra ...line) (document, error) {
	original := d.ID
	r := document{DocumentDate: date, PostingDate: date, Reference: reference, HeaderText: reversalText + d.key(),
		Currency: d.Currency, ReversalOf: &original, closing: d.closing}
	for _, l := range d.Lines {
		l.Debit, l.Credit = l.Credit, l.Debit
		r.Lines = append(r.Lines, l)
	}
	r.Lines = append(r.Lines, extra...)
	if err := post(c, &r); err != nil {
		return r, err
	}
	return r, c.Audit("reverse", "gl_document", d.key(), map[string]any{"reversed_by": nil}, map[string]any{"reversed_by": r.key()})
}
