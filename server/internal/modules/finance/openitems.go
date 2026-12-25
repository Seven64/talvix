package finance

import (
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/flow"
	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
)

const (
	scopeOpen = "OPEN"
	scopeAll  = "ALL"
)

var scopes = []txn.Option{
	{Value: scopeOpen, Text: txn.T("Nur offene Posten")},
	{Value: scopeAll, Text: txn.T("Auch ausgeglichene")},
}

// openItems ist FBL5N (Kunden) oder FBL1N (Lieferanten).
type openItems struct {
	k    *payKind
	sel  itemSelection
	flow flow.Pane
}

type itemSelection struct {
	partner, currency, scope string
	date                     time.Time
}

// ledgerRow ist ein Posten zum Stichtag. Anzahlungen und Zahlungen ohne am
// Stichtag gebuchte Rechnung stehen mit negativem Vorzeichen.
type ledgerRow struct {
	Kind                    string // INVOICE, CREDIT, ADVANCE oder PAYMENT
	Partner, Name           string
	Number, Reference       string
	Date, Due               time.Time
	Until                   *time.Time
	Gross, Paid             int64
	Total, Overdue, Records int64 // über alle Zeilen, auch jenseits der Obergrenze
}

func (r ledgerRow) open() int64 { return r.Gross - r.Paid }

// queryLedger rechnet den Stand am Stichtag aus Buchungsdaten: Ein Beleg zählt,
// wenn er bis dahin gebucht und bis dahin nicht storniert war. Die Summe
// entspricht damit dem Saldo der Forderungs- bzw. Verbindlichkeits- und
// Anzahlungskonten, soweit dort nichts von Hand gebucht wurde.
func queryLedger(c *txn.Ctx, k *payKind, sel itemSelection) ([]ledgerRow, error) {
	rows, err := c.Tx.Query(c, `
		WITH pay AS (
			SELECT p.id, p.partner_id, p.advance, d.number || '/' || d.fiscal_year AS key, d.reference, d.posting_date
			FROM payment p JOIN gl_document d ON d.tenant_id = p.tenant_id AND d.id = p.gl_document_id
			WHERE p.tenant_id = $1 AND p.kind = $3 AND d.currency = $4 AND d.posting_date <= $5
				AND NOT EXISTS (SELECT 1 FROM gl_document r WHERE r.tenant_id = d.tenant_id AND r.reversal_of = d.id AND r.posting_date <= $5)
		), inv AS (
			SELECT v.id, v.partner_id, v.number, v.reference, v.document_date, coalesce(v.due_date, v.document_date) AS due_date, v.discount_date, v.gross, v.credit_note
			FROM invoice v WHERE v.tenant_id = $1 AND v.kind = $2 AND v.currency = $4 AND v.posting_date <= $5 AND v.reversal_of IS NULL AND v.gross <> 0
				AND NOT EXISTS (SELECT 1 FROM invoice r WHERE r.tenant_id = v.tenant_id AND r.reversal_of = v.id AND r.posting_date <= $5)
		), item AS (
			SELECT i.invoice_id, CASE WHEN x.credit_note THEN -i.amount ELSE i.amount END AS amount, pay.* FROM payment_item i JOIN pay ON pay.id = i.payment_id
			JOIN invoice x ON x.tenant_id = i.tenant_id AND x.id = i.invoice_id WHERE i.tenant_id = $1
		), used AS (
			SELECT a.advance_id, a.amount, pay.* FROM payment_advance a JOIN pay ON pay.id = a.payment_id WHERE a.tenant_id = $1
		), ledger AS (
			SELECT CASE WHEN credit_note THEN 'CREDIT' ELSE 'INVOICE' END AS kind, partner_id, number, reference, document_date, due_date, discount_date, gross,
				coalesce((SELECT sum(amount) FROM item WHERE item.invoice_id = inv.id), 0) AS paid FROM inv
			UNION ALL
			SELECT 'ADVANCE', partner_id, key, reference, posting_date, posting_date, NULL, -advance,
				-coalesce((SELECT sum(amount) FROM used WHERE used.advance_id = pay.id), 0) FROM pay WHERE advance > 0
			UNION ALL
			SELECT 'PAYMENT', partner_id, key, reference, posting_date, posting_date, NULL, -amount, 0 FROM item
				WHERE NOT EXISTS (SELECT 1 FROM inv WHERE inv.id = item.invoice_id)
			UNION ALL
			SELECT 'PAYMENT', partner_id, key, reference, posting_date, posting_date, NULL, amount, 0 FROM used
				WHERE NOT EXISTS (SELECT 1 FROM pay WHERE pay.id = used.advance_id)
		)
		SELECT l.kind, p.number, p.name, l.number, l.reference, l.document_date, l.due_date, l.discount_date, (l.gross*100)::bigint, (l.paid*100)::bigint,
			(sum(l.gross - l.paid) OVER ()*100)::bigint,
			(coalesce(sum(l.gross - l.paid) FILTER (WHERE l.kind = 'INVOICE' AND l.due_date < $5) OVER (), 0)*100)::bigint, count(*) OVER ()
		FROM ledger l JOIN partner p ON p.tenant_id = $1 AND p.id = l.partner_id
		WHERE ($6 = '' OR p.number = $6) AND ($7 = 'ALL' OR l.gross <> l.paid)
		ORDER BY p.number, l.due_date, l.number LIMIT $8`,
		c.TenantID, k.invoice, k.db, sel.currency, sel.date, sel.partner, sel.scope, maxItems)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ledgerRow])
}

func (p *openItems) Start(*txn.Ctx) (*txn.Screen, error) {
	return p.form(itemSelection{currency: "EUR", scope: scopeOpen, date: today()}), nil
}

func (p *openItems) form(sel itemSelection) *txn.Screen {
	return txn.NewScreen(p.k.list+".1", p.k.listTitle).Add(
		txn.Field{Name: "partner", Label: p.k.partner, Type: txn.Char, Length: 20, Help: p.k.help, Value: sel.partner},
		txn.Field{Name: "currency", Label: "Währung", Type: txn.Select, Options: txn.Currencies, Required: true, Value: sel.currency},
		txn.Field{Name: "date", Label: "Stichtag", Type: txn.Date, Required: true, Value: txn.FormatDate(sel.date)},
		txn.Field{Name: "scope", Label: "Umfang", Type: txn.Select, Options: scopes, Required: true, Value: sel.scope},
	).Fn(okExecute, "Ausführen", "▶", "recommended")
}

func (p *openItems) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if p.flow.Active() {
		s, err := p.flow.Input(c, in)
		if s != nil || err != nil {
			return s, err
		}
		if s, err = p.list(c, p.sel); err == nil {
			p.flow.Close()
		}
		return s, err
	}
	if in.OK == txn.OKPick {
		ref := flow.Ref{Kind: flow.Posting, Number: in.PickRow["number"]}
		if in.PickRow["kind"] == txn.T("Rechnung") {
			ref.Kind = p.k.invoiceName
		} else if in.PickRow["kind"] == flow.CreditNote.Text() {
			ref.Kind = flow.CreditNote
		}
		return p.flow.Open(c, ref)
	}
	sel := itemSelection{partner: in.Get("partner"), currency: in.Get("currency"), scope: in.Get("scope")}
	var err error
	if sel.date, err = parseDate(in, "date", "Stichtag"); err != nil {
		return nil, err
	}
	if err := txn.OneOf("currency", "Währung", sel.currency, txn.Currencies); err != nil {
		return nil, err
	}
	if err := txn.OneOf("scope", "Umfang", sel.scope, scopes); err != nil {
		return nil, err
	}
	if sel.partner != "" {
		if _, err := master.FindPartnerAny(c, "partner", p.k.role, sel.partner); err != nil {
			return nil, err
		}
	}
	s, err := p.list(c, sel)
	if err == nil {
		p.sel = sel
	}
	return s, err
}

func (p *openItems) list(c *txn.Ctx, sel itemSelection) (*txn.Screen, error) {
	list, err := queryLedger(c, p.k, sel)
	if err != nil {
		return nil, err
	}
	t := txn.Table{Name: "items", Title: "Offene Posten", Pickable: true, Rows: [][]string{}, Columns: []txn.Column{
		{Field: "partner", Header: p.k.partner, Type: txn.Char, Width: 90},
		{Field: "partner_name", Header: "Name", Type: txn.Char, Width: 150},
		{Field: "kind", Header: "Art", Type: txn.Char, Width: 90},
		{Field: "number", Header: "Beleg", Type: txn.Char, Width: 110},
		{Field: "reference", Header: "Referenz", Type: txn.Char, Width: 120},
		{Field: "document_date", Header: "Belegdatum", Type: txn.Date, Width: 100},
		{Field: "due_date", Header: "Fällig am", Type: txn.Date, Width: 100},
		{Field: "days", Header: "Tage überfällig", Type: txn.Char, Width: 110, Align: "right"},
		amountCol("open", "Offen"),
		{Field: "discount_date", Header: "Skonto bis", Type: txn.Date, Width: 100},
		amountCol("gross", "Betrag"), amountCol("paid", "Ausgeglichen"),
	}}
	kinds := map[string]string{"INVOICE": txn.T("Rechnung"), "ADVANCE": txn.T("Anzahlung"), "PAYMENT": txn.T("Zahlung"),
		"CREDIT": flow.CreditNote.Text()}
	var total, overdue, records int64
	for _, r := range list {
		total, overdue, records = r.Total, r.Overdue, r.Records
		days, until := "", ""
		if r.Kind == "INVOICE" && r.open() > 0 {
			if n := int(sel.date.Sub(r.Due).Hours() / 24); n > 0 {
				days = strconv.Itoa(n)
			}
			until = dateOrEmpty(r.Until)
		}
		t.Rows = append(t.Rows, []string{r.Partner, r.Name, kinds[r.Kind], r.Number, r.Reference, txn.FormatDate(r.Date), txn.FormatDate(r.Due), days,
			money(r.open()), until, money(r.Gross), money(r.Paid)})
	}
	s := p.form(sel).Add(show("sum_open", "Summe offen", txn.Dec, money(total)), show("sum_overdue", "Davon überfällig", txn.Dec, money(overdue))).AddTable(t)
	if len(list) == 0 {
		s.Msg("I", "Keine Posten in dieser Auswahl")
	}
	if records > int64(len(list)) {
		s.Msg("W", "Liste gekürzt: Es werden nur die ersten %d von %d Posten gezeigt. Die Summen enthalten alle Posten", len(list), records)
	}
	return s, nil
}
