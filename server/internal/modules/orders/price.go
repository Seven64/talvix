package orders

import (
	"strings"

	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/modules/pricing"
	"github.com/talvix/server/internal/txn"
)

// automatic liefert die zuletzt gezeigte Zeile, wenn ihr Preis aus der Preisfindung
// stammt und der Benutzer ihn nicht angefasst hat, sonst nil. Die Herkunft kommt nie vom
// Client: Entscheidend ist der Vergleich mit dem Stand des Servers.
func (p *program) automatic(row map[string]string) map[string]string {
	if row["pos"] == "" {
		return nil
	}
	for _, prev := range p.form.rows {
		if prev["pos"] != row["pos"] {
			continue
		}
		a, errA := txn.ParseDecimal("", prev["price"], 2)
		b, errB := txn.ParseDecimal("", row["price"], 2)
		if pricing.Automatic(prev["source"]) && prev["price"] != "" && row["price"] != "" && errA == nil && errB == nil && a == b {
			return prev
		}
		return nil
	}
	return nil
}

// reprice entscheidet, ob ein Preis gesucht wird: immer, wenn er fehlt, sonst nur bei
// automatischen Preisen, deren Grundlage sich geändert hat. Ist eine Position schon
// bewegt oder berechnet, bleibt ihr Preis stehen.
func (p *program) reprice(r *result, row, prev map[string]string, old item) bool {
	switch {
	case row["price"] == "":
		return true
	case prev == nil || old.Moved > 0 || old.Billed > 0:
		return false
	}
	return r.newHead || prev["material"] != row["material"] || prev["unit"] != row["unit"] || prev["quantity"] != row["quantity"]
}

// findPrice trägt den gefundenen Preis ein. hint erklärt, warum es keinen gibt.
func (p *program) findPrice(c *txn.Ctx, r *result, it *item, m master.Material, row map[string]string) (hint string, err error) {
	before := row["price"]
	row["price"], it.PriceSource = "", pricing.Manual
	if row["unit"] != m.Unit {
		return txn.T("Preise gelten je %s, die Position ist in %s. Bitte Preis eintragen", m.Unit, row["unit"]), nil
	}
	price, source, found, err := pricing.Find(c, pricing.Request{Side: p.k.priceSide, Partner: r.doc.PartnerID, Material: m,
		Currency: r.doc.Currency, Date: r.doc.Date, Quantity: it.Quantity})
	if err != nil {
		return "", err
	}
	if !found {
		return txn.T("Materialpreis ist in %s, der Beleg in %s. Bitte Preis eintragen", m.Currency, r.doc.Currency), nil
	}
	row["price"], it.PriceSource = txn.FormatDecimal(price, 2), source
	if before != "" && before != row["price"] {
		r.warn("%s: Preis neu ermittelt, %s statt %s", m.Number, row["price"], before)
	}
	return "", nil
}

// parseDiscount liest Prozentsatz und Betrag und schreibt sie vereinheitlicht zurück.
func parseDiscount(f map[string]string) (percent, amount int64, err error) {
	if percent, err = txn.ParseDecimal("Rabatt %", strings.TrimSpace(f["discount_percent"]), 2); err != nil {
		return
	}
	if percent > 10000 {
		return 0, 0, txn.Errorf("Rabatt darf höchstens 100 %% betragen")
	}
	if amount, err = txn.ParseDecimal("Rabatt (Betrag)", strings.TrimSpace(f["discount_amount"]), 2); err != nil {
		return
	}
	f["discount_percent"], f["discount_amount"] = blankZero(percent), blankZero(amount)
	return
}

func headDiscount(d *document, h map[string]string) (err error) {
	d.DiscountPercent, d.DiscountAmount, err = parseDiscount(h)
	return err
}

// itemDiscount zieht den Positionsrabatt von it.Amount ab.
func itemDiscount(it *item, row map[string]string, strict bool) (err error) {
	if it.DiscountPercent, it.DiscountAmount, err = parseDiscount(row); err != nil {
		return err
	}
	if !strict && it.Amount == 0 { // Menge oder Preis fehlt noch
		return nil
	}
	d, err := pricing.Discount(it.Amount, it.DiscountPercent, it.DiscountAmount)
	it.Amount -= d
	return err
}

// spread verteilt den Kopfrabatt auf die Positionen, sodass deren Summe der Gesamtwert
// ist. fixed sind Anteile bereits berechneter Positionen; sie bleiben unverändert.
func (d *document) spread(fixed map[int]int64, strict bool) error {
	if !strict && d.Total == 0 {
		return nil
	}
	discount, err := pricing.Discount(d.Total, d.DiscountPercent, d.DiscountAmount)
	if err != nil {
		return err
	}
	values, rest, free := make([]int64, len(d.Items)), discount, int64(0)
	for i, it := range d.Items {
		if share, ok := fixed[i]; ok {
			rest -= share
		} else {
			values[i] = it.Amount
			free += it.Amount
		}
	}
	if rest < 0 || rest > free {
		return txn.Errorf("Der Kopfrabatt lässt sich nicht mehr verteilen: Auf bereits berechnete Positionen entfallen %s", txn.FormatDecimal(discount-rest, 2))
	}
	shares := pricing.Distribute(rest, values)
	for i := range d.Items {
		if share, ok := fixed[i]; ok {
			shares[i] = share
		}
		d.Items[i].HeaderDiscount = shares[i]
		d.Items[i].Amount -= shares[i]
	}
	d.Total -= discount
	return nil
}
