package logistics

import (
	"errors"
	"maps"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/finance"
	"github.com/talvix/server/internal/txn"
)

// baseTaxes liest die Steuern der ursprünglichen Faktura: Eine Korrektur verwendet deren
// Sätze, auch wenn das Kennzeichen inzwischen einen anderen Satz hat.
func baseTaxes(c *txn.Ctx, o *order) (map[string]finance.TaxCode, error) {
	rows, err := c.Tx.Query(c, `SELECT t.code, t.name, (x.rate*100)::bigint, t.account_number
		FROM invoice_tax x JOIN tax_code t ON t.tenant_id = x.tenant_id AND t.code = x.tax_code
		WHERE x.tenant_id = $1 AND x.invoice_id = $2`, c.TenantID, o.BaseID)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[finance.TaxCode])
	out := map[string]finance.TaxCode{}
	for _, t := range list {
		out[t.Code] = t
	}
	return out, err
}

// computeTaxes rechnet die Steuer der Rechnung. Bei Korrekturen gilt der Anteil an der
// Steuer der Faktura, abzüglich schon korrigierter Beträge: Alle Korrekturen zusammen
// ergeben centgenau die berechnete Steuer. Zum Buchen muss die Faktura gesperrt sein.
func computeTaxes(c *txn.Ctx, o *order, lines []requestLine) (net, tax int64, out []docTax, codes map[string]finance.TaxCode, err error) {
	net, tax, out, codes = taxes(lines)
	if !o.credit() {
		return
	}
	tax = 0
	for i, t := range out {
		var base, total, doneBase, doneTax int64
		if err = c.Tx.QueryRow(c, `SELECT (x.base*100)::bigint, (x.tax*100)::bigint, (-coalesce(d.base, 0)*100)::bigint, (-coalesce(d.tax, 0)*100)::bigint
			FROM invoice_tax x
			LEFT JOIN LATERAL (SELECT sum(y.base) AS base, sum(y.tax) AS tax FROM invoice_tax y
				JOIN invoice v ON v.tenant_id = y.tenant_id AND v.id = y.invoice_id AND v.reversal_of IS NULL AND NOT v.cancelled
				JOIN sales_order s ON s.tenant_id = v.tenant_id AND s.id = v.sales_order_id
				WHERE s.tenant_id = x.tenant_id AND s.base_invoice_id = x.invoice_id AND y.tax_code = x.tax_code) d ON true
			WHERE x.tenant_id = $1 AND x.invoice_id = $2 AND x.tax_code = $3`, c.TenantID, o.BaseID, t.Code).
			Scan(&base, &total, &doneBase, &doneTax); err != nil {
			return
		}
		out[i].Tax = 0
		if base > 0 {
			out[i].Tax = max(share(total, min(doneBase+t.Base, base), base)-doneTax, 0)
		}
		tax += out[i].Tax
	}
	return
}

// returnValue ist der ursprüngliche Wareneinsatz der zurückgenommenen Menge: der
// Durchschnitt aller Lieferungen der Auftragsposition. Die letzte Rücknahme nimmt den
// Rest. Aufruf nach lockOrigin.
func returnValue(c *txn.Ctx, p *position, quantity int64) (value int64, currency string, err error) {
	var issued, issuedValue, returned, returnedValue int64
	err = c.Tx.QueryRow(c, `WITH part AS (
			SELECT g.kind, g.currency, g.seq, i.quantity, i.value FROM goods_movement_item i
			JOIN goods_movement g ON g.tenant_id = i.tenant_id AND g.id = i.movement_id
			WHERE i.tenant_id = $1 AND i.stock_quantity <> 0 AND (i.sales_item_id = $2 OR i.sales_item_id IN (SELECT s.id FROM sales_order_item s
				JOIN invoice_item b ON b.tenant_id = s.tenant_id AND b.id = s.base_invoice_item_id WHERE s.tenant_id = $1 AND b.sales_item_id = $2)))
		SELECT (coalesce(sum(quantity) FILTER (WHERE kind = 'ISSUE'), 0)*1000)::bigint, (coalesce(sum(value) FILTER (WHERE kind = 'ISSUE'), 0)*100)::bigint,
			(coalesce(sum(quantity) FILTER (WHERE kind = 'RETURN'), 0)*1000)::bigint, (coalesce(sum(value) FILTER (WHERE kind = 'RETURN'), 0)*100)::bigint,
			coalesce((array_agg(currency ORDER BY seq DESC) FILTER (WHERE kind = 'ISSUE'))[1], '')
		FROM part`, c.TenantID, p.OriginID).Scan(&issued, &issuedValue, &returned, &returnedValue, &currency)
	if err != nil {
		return
	}
	if rest := issued - returned; quantity <= rest {
		return share(max(issuedValue-returnedValue, 0), quantity, rest), currency, nil
	}
	return 0, currency, txn.Errorf("Position %d: Es wurde weniger geliefert als zurückgenommen werden soll", p.Pos)
}

// lockOrigin sperrt den ursprünglichen Auftrag: Gleichzeitige Rücknahmen rechnen dann
// nacheinander. Vorher ist immer schon der Retourenauftrag gesperrt.
func lockOrigin(c *txn.Ctx, o *order) error {
	_, err := c.Tx.Exec(c, `SELECT 1 FROM sales_order WHERE tenant_id = $1
		AND id = (SELECT sales_order_id FROM invoice WHERE tenant_id = $1 AND id = $2) FOR UPDATE`, c.TenantID, o.BaseID)
	return err
}

// checkNoReturns verhindert das Storno einer Faktura mit wirksamen Retouren oder Gutschriften.
func (d *doc) checkNoReturns(c *txn.Ctx) error {
	if !d.k.invoice || d.k.buying() || d.Credit {
		return nil
	}
	var number, orderType string
	err := c.Tx.QueryRow(c, `SELECT number, type FROM sales_order WHERE tenant_id = $1 AND base_invoice_id = $2 AND status = 'OPEN' ORDER BY created_at LIMIT 1`,
		c.TenantID, d.ID).Scan(&number, &orderType)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return txn.Errorf("%s %s kann nicht storniert werden: %s %s bezieht sich darauf. Bitte zuerst diese stornieren", d.kind().Text(), d.Number,
		sales.name(orderType).Text(), number)
}

func sortedCodes(codes map[string]finance.TaxCode) []finance.TaxCode {
	out := []finance.TaxCode{}
	for _, code := range slices.Sorted(maps.Keys(codes)) {
		out = append(out, codes[code])
	}
	return out
}

// invoiceTaxCodes sind die wählbaren Kennzeichen einer Rechnung zum Auftrag.
func invoiceTaxCodes(c *txn.Ctx, k *kind, o *order) ([]finance.TaxCode, error) {
	if o.credit() {
		codes, err := baseTaxes(c, o)
		return sortedCodes(codes), err
	}
	return finance.TaxCodes(c, k.tax)
}

func lockInvoice(c *txn.Ctx, id *uuid.UUID) error {
	_, err := c.Tx.Exec(c, `SELECT 1 FROM invoice WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, c.TenantID, id)
	return err
}
