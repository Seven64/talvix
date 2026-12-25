package orders

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/flow"
	"github.com/talvix/server/internal/txn"
)

const (
	open      = "OPEN"
	cancelled = "CANCELLED"

	maxHits = 100
)

type item struct {
	Pos         int
	MaterialID  *uuid.UUID
	Material    string
	Description string
	Quantity    int64 // 3 Nachkommastellen
	Unit        string
	Price       int64 // Cent
	Amount      int64 // Cent, netto nach allen Rabatten
	Delivery    time.Time

	PriceSource     string     // siehe pricing
	DiscountPercent int64      // Hundertstel Prozent
	DiscountAmount  int64      // Cent
	HeaderDiscount  int64      // Anteil am Kopfrabatt, Cent
	Closed          bool       // Restmenge wird nicht mehr geliefert
	BaseItemID      *uuid.UUID // Position der Faktura, nur Retoure und Gutschrift

	Moved, Billed int64 // Fortschritt, nur gelesen; Mengen ohne Vorzeichen
}

// settled meldet, ob nichts mehr zu berechnen ist.
func (it item) settled() bool {
	return it.Billed > 0 && (it.Billed >= it.Quantity || it.Closed && it.Billed >= it.Moved)
}

type document struct {
	ID          uuid.UUID
	Number      string
	Status      string
	StatusText  string // abgeleitet, siehe flow.OrderState
	Version     int
	PartnerID   uuid.UUID
	Partner     string
	PartnerName string
	Date        time.Time
	Currency    string
	Note        string
	Reference   string
	Total       int64 // Cent
	Items       []item

	Type            string // Auftragsart, siehe flow
	BaseID          *uuid.UUID
	Base            string // Nummer der Faktura
	DiscountPercent int64  // Kopfrabatt, Hundertstel Prozent
	DiscountAmount  int64  // Kopfrabatt, Cent
}

// kind ist die Belegart für Anzeige und Belegfluss.
func (d *document) kind(k *kind) flow.Kind {
	if k.selling() {
		return flow.OrderKind(d.Type)
	}
	return k.flow
}

// snapshot ist der Stand für das Audit-Protokoll.
func (d *document) snapshot(k *kind) map[string]any {
	items := make([]map[string]any, len(d.Items))
	for i, it := range d.Items {
		items[i] = map[string]any{"pos": it.Pos, "material": it.Material, "description": it.Description,
			"quantity": txn.SQLDecimal(it.Quantity, 3), "unit": it.Unit, "price": txn.SQLDecimal(it.Price, 2),
			"amount": txn.SQLDecimal(it.Amount, 2), "delivery_date": it.Delivery.Format(time.DateOnly), "price_source": it.PriceSource,
			"discount_percent": txn.SQLDecimal(it.DiscountPercent, 2), "discount_amount": txn.SQLDecimal(it.DiscountAmount, 2),
			"header_discount": txn.SQLDecimal(it.HeaderDiscount, 2), "closed": it.Closed}
	}
	s := map[string]any{"partner": d.Partner, "order_date": d.Date.Format(time.DateOnly), "currency": d.Currency,
		"note": d.Note, "status": d.Status, "total": txn.SQLDecimal(d.Total, 2), "items": items,
		"discount_percent": txn.SQLDecimal(d.DiscountPercent, 2), "discount_amount": txn.SQLDecimal(d.DiscountAmount, 2)}
	if k.refCol != "" {
		s[k.refCol] = d.Reference
		s["type"] = d.Type
	}
	if d.Base != "" {
		s["base_invoice"] = d.Base
	}
	return s
}

func (k *kind) load(c *txn.Ctx, number string) (*document, error) {
	ref, base, baseItem := "''", "NULL::uuid, ''", "NULL::uuid"
	if k.selling() {
		ref, base, baseItem = "o."+k.refCol, "o.base_invoice_id, coalesce((SELECT number FROM invoice WHERE tenant_id = o.tenant_id AND id = o.base_invoice_id), '')", "i.base_invoice_item_id"
	}
	d := &document{}
	var p flow.Progress
	err := c.Tx.QueryRow(c, `SELECT o.id, o.number, o.status, o.version, p.id, p.number, p.name, o.order_date,
			o.currency, o.note, `+ref+`, (o.total*100)::bigint, (o.discount_percent*100)::bigint, (o.discount_amount*100)::bigint, `+base+`, `+flow.ProgressCols+`
		FROM `+k.table+` o JOIN partner p ON p.tenant_id = o.tenant_id AND p.id = o.`+k.partnerCol+flow.ProgressJoin(k.itemTable, k.linkCol)+`
		WHERE o.tenant_id = $1 AND o.number = $2`, c.TenantID, number).
		Scan(append([]any{&d.ID, &d.Number, &d.Status, &d.Version, &d.PartnerID, &d.Partner, &d.PartnerName, &d.Date,
			&d.Currency, &d.Note, &d.Reference, &d.Total, &d.DiscountPercent, &d.DiscountAmount, &d.BaseID, &d.Base}, p.Scan()...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, txn.FieldErrorf("number", "%s %s ist nicht vorhanden", txn.Label(k.name), number)
	}
	if err != nil {
		return nil, err
	}
	d.StatusText, _ = flow.OrderState(d.Status, p)
	d.Type = p.Type
	rows, err := c.Tx.Query(c, `SELECT i.pos, i.material_id, coalesce(m.number, ''), i.description, (i.quantity*1000)::bigint,
			i.unit, (i.price*100)::bigint, (i.amount*100)::bigint, i.delivery_date, i.price_source, (i.discount_percent*100)::bigint,
			(i.discount_amount*100)::bigint, (i.header_discount*100)::bigint, i.closed, `+baseItem+`,
			(coalesce((SELECT sum(x.quantity) FROM goods_movement_item x WHERE x.tenant_id = i.tenant_id AND x.`+k.linkCol+` = i.id), 0)*1000)::bigint,
			(abs(coalesce((SELECT sum(x.quantity) FROM invoice_item x WHERE x.tenant_id = i.tenant_id AND x.`+k.linkCol+` = i.id), 0))*1000)::bigint
		FROM `+k.itemTable+` i LEFT JOIN material m ON m.tenant_id = i.tenant_id AND m.id = i.material_id
		WHERE i.tenant_id = $1 AND i.order_id = $2 ORDER BY i.pos`, c.TenantID, d.ID)
	if err != nil {
		return nil, err
	}
	d.Items, err = pgx.CollectRows(rows, pgx.RowToStructByPos[item])
	return d, err
}

func (k *kind) insert(c *txn.Ctx, d *document) error {
	var err error
	if d.Number, err = c.NextNumber(k.table, k.firstNumber); err != nil {
		return err
	}
	d.Status = open
	cols, vals := "", ""
	args := []any{c.TenantID, d.Number, d.PartnerID, d.Date, d.Currency, d.Note, txn.SQLDecimal(d.Total, 2), c.UserID.String(),
		txn.SQLDecimal(d.DiscountPercent, 2), txn.SQLDecimal(d.DiscountAmount, 2)}
	if k.selling() {
		cols, vals, args = ", "+k.refCol+", type, base_invoice_id", ",$11,$12,$13", append(args, d.Reference, d.Type, d.BaseID)
	}
	if err = c.Tx.QueryRow(c, `INSERT INTO `+k.table+` (tenant_id, number, `+k.partnerCol+`, order_date, currency, note, total,
			created_by, changed_by, discount_percent, discount_amount`+cols+`)
		VALUES ($1,$2,$3,$4,$5,$6,$7::text::numeric,$8,$8,$9::text::numeric,$10::text::numeric`+vals+`) RETURNING id`, args...).Scan(&d.ID); err != nil {
		return err
	}
	if err = k.saveItems(c, d); err != nil {
		return err
	}
	return c.Audit("create", k.table, d.Number, nil, d.snapshot(k))
}

// update schreibt d über den Stand old. Der Partner bleibt unverändert.
func (k *kind) update(c *txn.Ctx, old, d *document) error {
	set := ""
	args := []any{c.TenantID, old.ID, old.Version, d.Date, d.Currency, d.Note, txn.SQLDecimal(d.Total, 2), c.UserID.String(),
		txn.SQLDecimal(d.DiscountPercent, 2), txn.SQLDecimal(d.DiscountAmount, 2)}
	if k.selling() {
		set, args = ", "+k.refCol+" = $11", append(args, d.Reference)
	}
	if err := k.exec(c, `UPDATE `+k.table+` SET order_date = $4, currency = $5, note = $6, total = $7::text::numeric,
			discount_percent = $9::text::numeric, discount_amount = $10::text::numeric,
			version = version + 1, changed_at = now(), changed_by = $8`+set+`
		WHERE tenant_id = $1 AND id = $2 AND version = $3 AND status = 'OPEN'`, args...); err != nil {
		return err
	}
	if err := k.checkProgress(c, old, d); err != nil {
		return err
	}
	if err := k.saveItems(c, d); err != nil {
		return err
	}
	return c.Audit("update", k.table, d.Number, old.snapshot(k), d.snapshot(k))
}

func (k *kind) cancel(c *txn.Ctx, old *document) error {
	if err := k.exec(c, `UPDATE `+k.table+` SET status = 'CANCELLED', version = version + 1, changed_at = now(), changed_by = $4
		WHERE tenant_id = $1 AND id = $2 AND version = $3 AND status = 'OPEN'`,
		c.TenantID, old.ID, old.Version, c.UserID.String()); err != nil {
		return err
	}
	moved, err := k.progress(c, old)
	if err != nil {
		return err
	}
	name := old.kind(k).Text()
	for pos, q := range moved {
		if q.moved > 0 {
			return txn.Errorf("%s %s kann nicht storniert werden: Zu Position %d gibt es bereits Warenbewegungen. Bitte zuerst diese stornieren",
				name, old.Number, pos)
		}
		if q.billed > 0 {
			return txn.Errorf("%s %s kann nicht storniert werden: Zu Position %d gibt es bereits Rechnungen. Bitte zuerst diese stornieren",
				name, old.Number, pos)
		}
	}
	d := *old
	d.Status = cancelled
	return c.Audit("cancel", k.table, d.Number, old.snapshot(k), d.snapshot(k))
}

// done ist der Fortschritt einer Position: Mengen und der schon gebuchte Wert. Der Wert
// ist im Einkauf der Wareneingang, im Verkauf die Faktura; nur dort gilt der Auftragswert.
type done struct{ moved, billed, value int64 }

// progress liefert den Fortschritt je Position mit Bewegungen oder Rechnungen; nach
// vollständigem Storno steht dort 0. Berechnet wird nie mehr als geliefert.
func (k *kind) progress(c *txn.Ctx, d *document) (map[int]done, error) {
	value := "g.value"
	if k.selling() {
		value = "abs(v.net)"
	}
	rows, err := c.Tx.Query(c, `SELECT i.pos, (coalesce(g.quantity, 0)*1000)::bigint, (abs(coalesce(v.quantity, 0))*1000)::bigint, (coalesce(`+value+`, 0)*100)::bigint
		FROM `+k.itemTable+` i
		LEFT JOIN LATERAL (SELECT sum(x.quantity) AS quantity, sum(x.value) AS value FROM goods_movement_item x
			WHERE x.tenant_id = i.tenant_id AND x.`+k.linkCol+` = i.id) g ON true
		LEFT JOIN LATERAL (SELECT sum(x.quantity) AS quantity, sum(x.net) AS net FROM invoice_item x
			WHERE x.tenant_id = i.tenant_id AND x.`+k.linkCol+` = i.id) v ON true
		WHERE i.tenant_id = $1 AND i.order_id = $2 AND (g.quantity IS NOT NULL OR v.quantity IS NOT NULL) ORDER BY i.pos`, c.TenantID, d.ID)
	if err != nil {
		return nil, err
	}
	out := map[int]done{}
	var pos int
	var q done
	_, err = pgx.ForEachRow(rows, []any{&pos, &q.moved, &q.billed, &q.value}, func() error { out[pos] = q; return nil })
	return out, err
}

// checkProgress schützt bereits bewegte Positionen. Aufruf nach dem UPDATE des
// Kopfs: Dessen Zeilensperre hält gleichzeitige Warenbewegungen auf.
func (k *kind) checkProgress(c *txn.Ctx, old, d *document) error {
	moved, err := k.progress(c, old)
	if err != nil || len(moved) == 0 {
		return err
	}
	if d.Currency != old.Currency {
		return txn.FieldErrorf("currency", "Währung ist nicht mehr änderbar, weil es bereits Warenbewegungen gibt")
	}
	items := map[int]item{}
	for _, it := range d.Items {
		items[it.Pos] = it
	}
	for _, was := range old.Items {
		q, touched := moved[was.Pos]
		if !touched {
			continue
		}
		it, kept := items[was.Pos]
		switch {
		case !kept:
			return txn.Errorf("Position %d hat Warenbewegungen und kann nicht entfernt werden", was.Pos)
		case it.Material != was.Material || it.Unit != was.Unit:
			return txn.Errorf("Position %d hat Warenbewegungen: Material und Einheit sind nicht mehr änderbar", was.Pos)
		case it.Quantity < q.moved:
			return txn.Errorf("Position %d: Menge darf nicht unter die gelieferte Menge %s %s sinken", was.Pos, txn.FormatDecimal(q.moved, 3), was.Unit)
		}
		// Künftige Teilmengen nehmen den Rest des Auftragswerts: Der darf nicht negativ
		// werden, und eine erledigte Position darf ihren Wert nicht mehr ändern.
		it.Moved, it.Billed = q.moved, q.billed
		if it.settled() && it.Amount != was.Amount && it.Amount != q.value {
			return txn.Errorf("Position %d ist vollständig berechnet: Preis, Rabatt und Wert sind nicht mehr änderbar", was.Pos)
		}
		if !it.settled() && it.Amount < q.value && (k.selling() || q.moved < it.Quantity) {
			return txn.Errorf("Position %d: Wert %s liegt unter dem bereits gebuchten Wert %s", was.Pos, txn.FormatDecimal(it.Amount, 2), txn.FormatDecimal(q.value, 2))
		}
	}
	return nil
}

// exec verlangt genau eine betroffene Zeile (Versionsprüfung).
func (k *kind) exec(c *txn.Ctx, sql string, args ...any) error {
	res, err := c.Tx.Exec(c, sql, args...)
	if err == nil && res.RowsAffected() != 1 {
		err = txn.Errorf("%s wurde inzwischen geändert. Bitte zurückgehen und neu öffnen", txn.Label(k.name))
	}
	return err
}

func (k *kind) saveItems(c *txn.Ctx, d *document) error {
	batch, keep := &pgx.Batch{}, make([]int, len(d.Items))
	for i, it := range d.Items {
		keep[i] = it.Pos
		cols, vals := "", ""
		args := []any{c.TenantID, d.ID, it.Pos, it.MaterialID, it.Description, txn.SQLDecimal(it.Quantity, 3), it.Unit,
			txn.SQLDecimal(it.Price, 2), txn.SQLDecimal(it.Amount, 2), it.Delivery, it.PriceSource, txn.SQLDecimal(it.DiscountPercent, 2),
			txn.SQLDecimal(it.DiscountAmount, 2), txn.SQLDecimal(it.HeaderDiscount, 2), it.Closed}
		if k.selling() {
			cols, vals, args = ", base_invoice_item_id", ",$16", append(args, it.BaseItemID)
		}
		batch.Queue(`INSERT INTO `+k.itemTable+` (tenant_id, order_id, pos, material_id, description, quantity, unit, price, amount, delivery_date,
				price_source, discount_percent, discount_amount, header_discount, closed`+cols+`)
			VALUES ($1,$2,$3,$4,$5,$6::text::numeric,$7,$8::text::numeric,$9::text::numeric,$10,
				$11,$12::text::numeric,$13::text::numeric,$14::text::numeric,$15`+vals+`)
			ON CONFLICT (tenant_id, order_id, pos) DO UPDATE SET material_id = EXCLUDED.material_id, description = EXCLUDED.description,
				quantity = EXCLUDED.quantity, unit = EXCLUDED.unit, price = EXCLUDED.price, amount = EXCLUDED.amount,
				delivery_date = EXCLUDED.delivery_date, price_source = EXCLUDED.price_source, discount_percent = EXCLUDED.discount_percent,
				discount_amount = EXCLUDED.discount_amount, header_discount = EXCLUDED.header_discount, closed = EXCLUDED.closed`, args...)
	}
	batch.Queue(`DELETE FROM `+k.itemTable+` WHERE tenant_id = $1 AND order_id = $2 AND pos <> ALL($3)`, c.TenantID, d.ID, keep)
	return c.Tx.SendBatch(c, batch).Close()
}

// search liefert die neuesten Belege zu einem Suchbegriff als Tabellenzeilen.
func (k *kind) search(c *txn.Ctx, query string) (rows [][]string, more bool, err error) {
	pattern := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(query) + "%"
	// Erst begrenzen, dann den Fortschritt je Treffer ermitteln.
	const order = ` ORDER BY o.created_at DESC, length(o.number) DESC, o.number DESC`
	res, err := c.Tx.Query(c, `SELECT o.number, o.order_date, o.partner, o.partner_name, (o.total*100)::bigint, o.currency, o.status, `+flow.ProgressCols+`
		FROM (SELECT o.*, p.number AS partner, p.name AS partner_name
			FROM `+k.table+` o JOIN partner p ON p.tenant_id = o.tenant_id AND p.id = o.`+k.partnerCol+`
			WHERE o.tenant_id = $1 AND (o.number ILIKE $2 OR p.number ILIKE $2 OR p.name ILIKE $2)`+
		order+` LIMIT `+strconv.Itoa(maxHits+1)+`) o`+flow.ProgressJoin(k.itemTable, k.linkCol)+order, c.TenantID, pattern)
	if err != nil {
		return nil, false, err
	}
	rows, err = pgx.CollectRows(res, func(r pgx.CollectableRow) ([]string, error) {
		var number, partner, name, currency, status string
		var date time.Time
		var total int64
		var p flow.Progress
		err := r.Scan(append([]any{&number, &date, &partner, &name, &total, &currency, &status}, p.Scan()...)...)
		status, _ = flow.OrderState(status, p)
		row := []string{number, txn.FormatDate(date), partner, name, txn.FormatDecimal(total, 2), currency, status}
		if k.selling() {
			row = append(row, flow.OrderKind(p.Type).Text())
		}
		return row, err
	})
	if len(rows) > maxHits {
		return rows[:maxHits], true, err
	}
	return rows, false, err
}
