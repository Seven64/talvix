package finance

import (
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/flow"
	"github.com/talvix/server/internal/txn"
)

// Rechnungskorrekturen (invoice.credit_note) haben negative Beträge. In F-28 werden sie mit
// Rechnungen verrechnet oder erstattet; payment_item.amount ist auch dafür positiv.

// queryCredits liest offene Rechnungskorrekturen; Gross und Paid sind positiv.
func queryCredits(c *txn.Ctx, k *payKind, partner uuid.UUID, currency string, ids []uuid.UUID) ([]openItem, error) {
	if k != incoming {
		return nil, nil
	}
	rows, err := c.Tx.Query(c, `
		SELECT v.id, v.number, v.reference, v.document_date, coalesce(v.due_date, v.document_date), NULL::date, 0::bigint,
			(-v.gross*100)::bigint, (`+paidSQL+`*100)::bigint, 0::bigint, a.id, a.number, a.name
		FROM invoice v
		JOIN LATERAL (SELECT i.account_id FROM gl_item i JOIN gl_account x ON x.tenant_id = i.tenant_id AND x.id = i.account_id
			WHERE i.tenant_id = v.tenant_id AND i.document_id = v.gl_document_id AND i.amount = -v.gross AND i.side = 'CREDIT' AND x.kind = 'ASSET'
			ORDER BY i.pos LIMIT 1) l ON true
		JOIN gl_account a ON a.tenant_id = v.tenant_id AND a.id = l.account_id
		WHERE v.tenant_id = $1 AND v.credit_note AND v.partner_id = $2 AND v.currency = $3
			AND v.reversal_of IS NULL AND NOT v.cancelled AND -v.gross > `+paidSQL+` AND ($4::uuid[] IS NULL OR v.id = ANY($4))
		ORDER BY v.document_date, v.seq LIMIT $5`, c.TenantID, partner, currency, ids, maxItems)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[openItem])
}

func (p *payment) creditTable(s *txn.Screen, a allocation) {
	if len(p.credits) == 0 {
		return
	}
	t := txn.Table{Name: "credits", Title: "Offene Rechnungskorrekturen", Editable: true, FixedRows: true, Rows: [][]string{}, Columns: []txn.Column{
		{Field: "number", Header: "Beleg", Type: txn.Char, Width: 110},
		{Field: "document_date", Header: "Belegdatum", Type: txn.Date, Width: 110},
		{Field: "reference", Header: "Referenz", Type: txn.Char, Width: 160},
		amountCol("gross", "Betrag"), amountCol("paid", "Verrechnet"), amountCol("open", "Offen"), inputCol("amount", "Verrechnung"),
	}}
	for i, o := range p.credits {
		t.Rows = append(t.Rows, []string{o.Number, txn.FormatDate(o.Date), o.Reference, money(o.Gross), money(o.Paid), money(o.open()), amountOrEmpty(a.credits[i])})
	}
	s.AddTable(t)
}

// allocateCredits liest die Verrechnungsbeträge in a.credits.
func (p *payment) allocateCredits(in txn.Input, a allocation) error {
	for _, r := range in.Rows["credits"] {
		n, err := strconv.Atoi(r[txn.RowNo])
		if err != nil || n < 1 || n > len(p.credits) {
			return txn.Errorf("Zeile nicht gefunden")
		}
		o := p.credits[n-1]
		where := txn.T("Rechnungskorrektur %s", o.Number)
		amount, err := txn.ParseDecimal(txn.T("%s, %s", where, txn.Label("Verrechnung")), r["amount"], 2)
		if err != nil {
			return err
		}
		if amount > o.open() {
			return txn.Errorf("%s: Verrechnung %s ist höher als der offene Betrag %s", where, money(amount), money(o.open()))
		}
		a.credits[n-1] = amount
	}
	return nil
}

// bookCredits prüft die gesperrten Rechnungskorrekturen und liefert ihre Buchungszeilen
// auf dem Forderungskonto, Betrag im Soll.
func (p *payment) bookCredits(c *txn.Ctx, a allocation, ids []uuid.UUID) (lines []line, audit []map[string]any, err error) {
	audit = []map[string]any{}
	if sum(a.credits) == 0 {
		return nil, audit, nil
	}
	now, err := queryCredits(c, p.k, p.partner.ID, p.currency, ids)
	if err != nil {
		return nil, nil, err
	}
	for i, shown := range p.credits {
		if a.credits[i] == 0 {
			continue
		}
		n := slices.IndexFunc(now, func(o openItem) bool { return o.ID == shown.ID })
		if n < 0 || now[n].open() != shown.open() {
			return nil, nil, txn.Errorf("Rechnungskorrektur %s wurde inzwischen verrechnet oder storniert. Bitte zurückgehen und neu öffnen", shown.Number)
		}
		text := "Ausgleich " + string(flow.CreditNote) + " " + shown.Number
		if shown.Reference != "" {
			text += " (" + shown.Reference + ")"
		}
		lines = append(lines, line{AccountID: shown.AccountID, Account: shown.Account, Name: shown.AccountName, Text: text, Debit: a.credits[i]})
		audit = append(audit, map[string]any{"invoice": shown.Number, "amount": txn.SQLDecimal(a.credits[i], 2)})
	}
	return lines, audit, nil
}

// deductCredits zieht offene Rechnungskorrekturen vom Mahnbetrag ab. Wer damit nichts mehr
// schuldet, wird nicht gemahnt.
func deductCredits(c *txn.Ctx, list []reminder, date time.Time) ([]reminder, error) {
	if len(list) == 0 {
		return list, nil
	}
	ids := make([]uuid.UUID, len(list))
	for i, r := range list {
		ids[i] = r.items[0].PartnerID
	}
	rows, err := c.Tx.Query(c, `SELECT v.partner_id, v.currency, (sum(-v.gross - `+paidSQL+`)*100)::bigint FROM invoice v
		WHERE v.tenant_id = $1 AND v.credit_note AND v.reversal_of IS NULL AND NOT v.cancelled AND v.partner_id = ANY($2) AND v.posting_date <= $3
		GROUP BY v.partner_id, v.currency`, c.TenantID, ids, date)
	if err != nil {
		return nil, err
	}
	type key struct {
		partner  uuid.UUID
		currency string
	}
	credits := map[key]int64{}
	var k key
	var n int64
	if _, err = pgx.ForEachRow(rows, []any{&k.partner, &k.currency, &n}, func() error { credits[k] = n; return nil }); err != nil {
		return nil, err
	}
	var out []reminder
	for _, r := range list {
		r.credit = credits[key{r.items[0].PartnerID, r.items[0].Currency}]
		if r.total -= r.credit; r.total > 0 {
			out = append(out, r)
		}
	}
	return out, nil
}
