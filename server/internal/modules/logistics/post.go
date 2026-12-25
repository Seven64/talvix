package logistics

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/finance"
	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
)

// request ist eine geprüfte Eingabe, bereit zum Buchen.
type request struct {
	documentDate, postingDate time.Time
	reference, note           string
	lines                     []requestLine
}

type requestLine struct {
	pos      *position
	quantity int64
	net      int64 // nur Rechnungen
	tax      finance.TaxCode
	final    bool // Restmenge schließen, nur Bewegungen
}

// totals summiert Buchungsbeträge je Vorgang.
type totals map[finance.Purpose]int64

// entries in fester Reihenfolge, Soll vor Haben.
func (t totals) entries(text string) (out []finance.Entry) {
	for _, p := range slices.Sorted(maps.Keys(t)) {
		out = append(out, finance.Entry{Purpose: p, Amount: t[p], Text: text})
	}
	slices.SortStableFunc(out, func(a, b finance.Entry) int {
		switch {
		case a.Amount > 0 && b.Amount <= 0:
			return -1
		case b.Amount > 0 && a.Amount <= 0:
			return 1
		}
		return 0
	})
	return out
}

func newDoc(k *kind, o *order, r request) *doc {
	return &doc{k: k, OrderID: o.ID, Order: o.Number, PartnerID: o.PartnerID, Partner: o.Partner, PartnerName: o.PartnerName,
		OrderType: o.Type, Credit: k.invoice && o.credit(), DocumentDate: r.documentDate, PostingDate: r.postingDate, Reference: r.reference, Note: r.note, Currency: o.Currency}
}

// text ist der Kopftext des Buchungsbelegs.
func (d *doc) text() string {
	s := fmt.Sprintf("%s %s zu %s %s", d.kind(), d.Number, d.k.name(d.OrderType), d.Order)
	if d.k.buying() {
		s += " (" + d.Reference + ")"
	}
	return s
}

// book zieht die Nummer nicht selbst: Sie steht schon in d. Danach folgen Buchung und Beleg.
func (d *doc) book(c *txn.Ctx, entries []finance.Entry) (err error) {
	if d.GLID, d.GL, err = finance.Post(c, finance.Posting{DocumentDate: d.DocumentDate, PostingDate: d.PostingDate, Reference: d.Number,
		HeaderText: d.text(), Currency: d.Currency, Entries: entries}); err != nil {
		return err
	}
	return d.insert(c)
}

func (k *kind) nextNumber(c *txn.Ctx) (string, error) { return c.NextNumber("LOG_"+k.db, k.first) }

// postMovement bucht Wareneingang oder Warenausgang. o muss gesperrt gelesen sein.
//
// Wareneingang: Bestand (oder Aufwand) an WE/RE-Verrechnung, bewertet zum Bestellpreis.
// Warenausgang: Wareneinsatz an Bestand, bewertet zum gleitenden Durchschnitt.
// Kundenretoure: Bestand an Wareneinsatz, bewertet zum ursprünglichen Abgangswert.
func postMovement(c *txn.Ctx, k *kind, o *order, r request) (*doc, error) {
	d := newDoc(k, o, r)
	if o.credit() {
		if err := lockOrigin(c, o); err != nil {
			return nil, err
		}
	}
	var ids []uuid.UUID
	for _, l := range r.lines {
		if l.pos.MaterialID != nil {
			ids = append(ids, *l.pos.MaterialID)
		}
	}
	stocks, err := lockStock(c, ids, o.Currency)
	if err != nil {
		return nil, err
	}
	sums, valuation := totals{}, ""
	for _, l := range r.lines {
		p := l.pos
		it := docItem{Pos: p.Pos, ItemID: p.ID, MaterialID: p.MaterialID, Material: p.Material, Description: p.Description, Unit: p.Unit, Quantity: l.quantity, Final: l.final}
		var s *stockRow
		if p.MaterialID != nil {
			if s = stocks[*p.MaterialID]; s.Service {
				s = nil
			} else if err := s.checkUnit(p.Unit); err != nil {
				return nil, err
			}
		}
		if k.receipt() {
			it.Value = p.moveValue(l.quantity)
			account := finance.Expense
			if s != nil {
				if err := s.add(l.quantity, it.Value, o.Currency); err != nil {
					return nil, err
				}
				it.StockQuantity, it.StockValue, account = l.quantity, it.Value, finance.Stock
			}
			sums[account] += it.Value
			sums[finance.GRIR] -= it.Value
		} else if s != nil {
			currency := ""
			if k == &goodsReturn {
				if it.Value, currency, err = returnValue(c, p, l.quantity); err == nil {
					err = s.add(l.quantity, it.Value, currency)
				}
			} else {
				it.Value, err = s.remove(l.quantity)
			}
			if err != nil {
				return nil, err
			}
			if valuation != "" && valuation != s.Currency {
				return nil, txn.Errorf("Die Materialien werden in verschiedenen Währungen bewertet (%s, %s). Bitte getrennt ausbuchen", valuation, s.Currency)
			}
			valuation = s.Currency
			sign := int64(-1)
			if k == &goodsReturn {
				sign = 1
			}
			it.StockQuantity, it.StockValue = sign*l.quantity, sign*it.Value
			sums[finance.COGS] -= sign * it.Value
			sums[finance.Stock] += sign * it.Value
		}
		d.Items = append(d.Items, it)
	}
	if err := sums.check(); err != nil {
		return nil, err
	}
	if valuation != "" {
		d.Currency = valuation
	}
	if err := saveStock(c, stocks); err != nil {
		return nil, err
	}
	if d.Number, err = k.nextNumber(c); err != nil {
		return nil, err
	}
	if err := d.book(c, sums.entries(d.text())); err != nil {
		return nil, err
	}
	return d, closeItems(c, k, o.ID, o.Number, d.Items, true)
}

func (t totals) check() error {
	for _, v := range t {
		if v > maxAmount || v < -maxAmount {
			return txn.Errorf("Belegsumme ist zu groß")
		}
	}
	return nil
}

// taxes rechnet die Steuer je Kennzeichen auf die Nettosumme, kaufmännisch gerundet.
func taxes(lines []requestLine) (net, tax int64, out []docTax, codes map[string]finance.TaxCode) {
	base := map[string]int64{}
	codes = map[string]finance.TaxCode{}
	for _, l := range lines {
		base[l.tax.Code] += l.net
		codes[l.tax.Code] = l.tax
		net += l.net
	}
	for _, code := range slices.Sorted(maps.Keys(base)) {
		t := docTax{Code: code, Rate: codes[code].Rate, Base: base[code], Tax: share(base[code], codes[code].Rate, 10000)}
		tax += t.Tax
		out = append(out, t)
	}
	return
}

// clearing ist der Anteil der offenen WE/RE-Verrechnung für die Menge. Die letzte
// Teilmenge nimmt den Rest, damit das Verrechnungskonto aufgeht.
func (p *position) clearing(quantity int64) int64 {
	return share(p.MovedValue-p.Cleared, quantity, p.Moved-p.Billed)
}

// postInvoice bucht Eingangsrechnung oder Faktura. o muss gesperrt gelesen sein.
//
// Eingangsrechnung: WE/RE-Verrechnung, Preisdifferenz und Vorsteuer an Verbindlichkeiten.
// Faktura: Forderungen an Erlöse und Umsatzsteuer; die Rechnungskorrektur umgekehrt, mit
// negativen Mengen und Beträgen.
func postInvoice(c *txn.Ctx, k *kind, o *order, r request) (*doc, error) {
	d := newDoc(k, o, r)
	if d.Credit {
		if err := lockInvoice(c, o.BaseID); err != nil {
			return nil, err
		}
	}
	net, tax, list, codes, err := computeTaxes(c, o, r.lines)
	if err != nil {
		return nil, err
	}
	d.Net, d.Tax, d.Taxes = net, tax, list
	if d.Gross = d.Net + d.Tax; d.Gross > maxAmount {
		return nil, txn.Errorf("Rechnungsbetrag ist zu groß")
	}
	terms, err := master.LoadTerms(c, d.PartnerID)
	if err != nil {
		return nil, err
	}
	quantitySign := int64(1)
	if d.Credit { // sofort verrechenbar, ohne Skonto
		terms, quantitySign = master.Terms{}, -1
		d.Net, d.Tax, d.Gross = -d.Net, -d.Tax, -d.Gross
		for i := range d.Taxes {
			d.Taxes[i].Base, d.Taxes[i].Tax = -d.Taxes[i].Base, -d.Taxes[i].Tax
		}
	}
	due := terms.Due(d.DocumentDate)
	d.Due, d.DiscountUntil, d.DiscountRate = &due, terms.DiscountUntil(d.DocumentDate), terms.DiscountRate
	sums, sign := totals{}, int64(1)
	for _, l := range r.lines {
		p := l.pos
		it := docItem{Pos: p.Pos, ItemID: p.ID, MaterialID: p.MaterialID, Material: p.Material, Description: p.Description, Unit: p.Unit,
			Quantity: quantitySign * l.quantity, Value: quantitySign * l.net, TaxCode: l.tax.Code}
		if k.buying() {
			it.Cleared = p.clearing(l.quantity)
			sums[finance.GRIR] += it.Cleared
			sums[finance.PriceDiff] += l.net - it.Cleared
		}
		d.Items = append(d.Items, it)
	}
	if k.buying() {
		sums[finance.Payable] = -d.Gross
	} else {
		sign = -1
		sums[finance.Receivable], sums[finance.Revenue] = d.Gross, -d.Net
	}
	if d.Number, err = k.nextNumber(c); err != nil {
		return nil, err
	}
	if k.buying() {
		// Der Nummernkreis ist jetzt gesperrt: Gleichzeitige Rechnungen sind schon sichtbar.
		var other string
		err := c.Tx.QueryRow(c, `SELECT number FROM invoice WHERE tenant_id = $1 AND partner_id = $2 AND upper(reference) = upper($3)
			AND kind = 'SUPPLIER' AND reversal_of IS NULL AND NOT cancelled`, c.TenantID, d.PartnerID, d.Reference).Scan(&other)
		if err == nil {
			return nil, txn.FieldErrorf("reference", "Rechnungsnummer %s von Lieferant %s ist bereits als Eingangsrechnung %s erfasst", d.Reference, d.Partner, other)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	entries := sums.entries(d.text())
	for _, t := range d.Taxes {
		entries = append(entries, finance.Entry{Tax: codes[t.Code], Amount: sign * t.Tax, Text: d.text()})
	}
	return d, d.book(c, entries)
}

// checkReversible prüft, ob der Beleg storniert werden darf.
func (d *doc) checkReversible(c *txn.Ctx) error {
	if d.ReversalOf != nil {
		return txn.Errorf("%s %s ist selbst ein Stornobeleg und kann nicht storniert werden", d.kind().Text(), d.Number)
	}
	if d.By != "" {
		return txn.Errorf("%s %s wurde bereits durch %s storniert", d.kind().Text(), d.Number, d.By)
	}
	if d.k.invoice {
		return d.checkNoReturns(c)
	}
	var invoice string
	err := c.Tx.QueryRow(c, `SELECT v.number FROM goods_movement_item m
		JOIN invoice_item i ON i.tenant_id = m.tenant_id AND i.`+d.k.itemCol+` = m.`+d.k.itemCol+`
		JOIN invoice v ON v.tenant_id = i.tenant_id AND v.id = i.invoice_id
		WHERE m.tenant_id = $1 AND m.movement_id = $2 AND v.seq > $3 AND v.reversal_of IS NULL AND NOT v.cancelled
		ORDER BY v.seq LIMIT 1`, c.TenantID, d.ID, d.Seq).Scan(&invoice)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return txn.Errorf("%s %s kann nicht storniert werden: Rechnung %s ist nachgefolgt. Bitte zuerst diese stornieren", d.k.flow.Text(), d.Number, invoice)
}

// reverseDoc storniert durch einen Gegenbeleg mit negativen Mengen und Werten.
// Der Auftrag muss gesperrt sein, bevor d gelesen wurde.
func reverseDoc(c *txn.Ctx, d *doc, date time.Time) (*doc, error) {
	if err := d.checkReversible(c); err != nil {
		return nil, err
	}
	if date.Before(d.PostingDate) {
		return nil, txn.FieldErrorf("reversal_date", "Stornodatum darf nicht vor dem Buchungsdatum des Belegs liegen")
	}
	if d.k.invoice {
		if err := finance.CheckUnpaid(c, d.ID, txn.T("%s %s", d.kind().Text(), d.Number)); err != nil {
			return nil, err
		}
		// Noch einmal nach der Zeilensperre: Eine gleichzeitige Retoure ist jetzt sichtbar.
		if err := d.checkNoReturns(c); err != nil {
			return nil, err
		}
	}
	r := *d
	r.DocumentDate, r.PostingDate, r.ReversalOf, r.Of, r.GLID, r.GL = date, date, &d.ID, d.Number, nil, ""
	r.Net, r.Tax, r.Gross = -d.Net, -d.Tax, -d.Gross
	r.Items, r.Taxes = nil, nil
	for _, t := range d.Taxes {
		r.Taxes = append(r.Taxes, docTax{t.Code, t.Rate, -t.Base, -t.Tax})
	}
	var ids []uuid.UUID
	for _, it := range d.Items {
		if it.StockQuantity != 0 {
			ids = append(ids, *it.MaterialID)
		}
	}
	stocks, err := lockStock(c, ids, d.Currency)
	if err != nil {
		return nil, err
	}
	var diff int64 // ursprünglicher Wert minus tatsächlich abgebuchter Bestandswert
	for _, it := range d.Items {
		if it.StockQuantity > 0 {
			value, err := stocks[*it.MaterialID].undo(it.StockQuantity, it.StockValue, d.Currency)
			if err != nil {
				return nil, err
			}
			diff += it.StockValue - value
			it.StockValue = value
		} else if it.StockQuantity < 0 {
			if err := stocks[*it.MaterialID].add(-it.StockQuantity, -it.StockValue, d.Currency); err != nil {
				return nil, err
			}
		}
		it.Quantity, it.Value, it.StockQuantity, it.StockValue, it.Cleared = -it.Quantity, -it.Value, -it.StockQuantity, -it.StockValue, -it.Cleared
		r.Items = append(r.Items, it)
	}
	if err := saveStock(c, stocks); err != nil {
		return nil, err
	}
	if r.Number, err = d.k.nextNumber(c); err != nil {
		return nil, err
	}
	extra := totals{finance.Stock: diff, finance.PriceDiff: -diff}.entries("Preisdifferenz aus Storno " + d.Number)
	if d.GLID != nil {
		id, key, err := finance.Reverse(c, *d.GLID, date, r.Number, extra...)
		if err != nil {
			return nil, err
		}
		r.GLID, r.GL = &id, key
		err = r.insert(c)
		if err != nil {
			return nil, err
		}
	} else if err := r.book(c, extra); err != nil {
		return nil, err
	}
	if d.k.invoice {
		tag, err := c.Tx.Exec(c, `UPDATE invoice SET cancelled = true WHERE tenant_id = $1 AND id = $2 AND NOT cancelled`, c.TenantID, d.ID)
		if err == nil && tag.RowsAffected() != 1 {
			err = txn.Errorf("%s %s wurde bereits storniert", d.kind().Text(), d.Number)
		}
		if err != nil {
			return nil, err
		}
	}
	// Das Storno einer Endlieferung öffnet die Restmenge wieder.
	if err := closeItems(c, d.k, d.OrderID, d.Order, d.Items, false); err != nil {
		return nil, err
	}
	return &r, c.Audit("reverse", d.auditType(), d.Number, map[string]any{"reversed_by": nil}, map[string]any{"reversed_by": r.Number})
}
