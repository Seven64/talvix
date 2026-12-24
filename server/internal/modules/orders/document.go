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
	Amount      int64 // Cent
	Delivery    time.Time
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
}

// snapshot ist der Stand für das Audit-Protokoll.
func (d *document) snapshot(k *kind) map[string]any {
	items := make([]map[string]any, len(d.Items))
	for i, it := range d.Items {
		items[i] = map[string]any{"pos": it.Pos, "material": it.Material, "description": it.Description,
			"quantity": txn.SQLDecimal(it.Quantity, 3), "unit": it.Unit, "price": txn.SQLDecimal(it.Price, 2),
			"amount": txn.SQLDecimal(it.Amount, 2), "delivery_date": it.Delivery.Format(time.DateOnly)}
	}
	s := map[string]any{"partner": d.Partner, "order_date": d.Date.Format(time.DateOnly), "currency": d.Currency,
		"note": d.Note, "status": d.Status, "total": txn.SQLDecimal(d.Total, 2), "items": items}
	if k.refCol != "" {
		s[k.refCol] = d.Reference
	}
	return s
}

func (k *kind) load(c *txn.Ctx, number string) (*document, error) {
	ref := "''"
	if k.refCol != "" {
		ref = "o." + k.refCol
	}
	d := &document{}
	var p flow.Progress
	err := c.Tx.QueryRow(c, `SELECT o.id, o.number, o.status, o.version, p.id, p.number, p.name, o.order_date,
			o.currency, o.note, `+ref+`, (o.total*100)::bigint, `+flow.ProgressCols+`
		FROM `+k.table+` o JOIN partner p ON p.tenant_id = o.tenant_id AND p.id = o.`+k.partnerCol+flow.ProgressJoin(k.itemTable, k.linkCol)+`
		WHERE o.tenant_id = $1 AND o.number = $2`, c.TenantID, number).
		Scan(&d.ID, &d.Number, &d.Status, &d.Version, &d.PartnerID, &d.Partner, &d.PartnerName, &d.Date,
			&d.Currency, &d.Note, &d.Reference, &d.Total, &p.Started, &p.Moved, &p.Billed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, txn.FieldErrorf("number", "%s %s ist nicht vorhanden", txn.Label(k.name), number)
	}
	if err != nil {
		return nil, err
	}
	d.StatusText, _ = flow.OrderState(d.Status, p)
	rows, err := c.Tx.Query(c, `SELECT i.pos, i.material_id, coalesce(m.number, ''), i.description, (i.quantity*1000)::bigint,
			i.unit, (i.price*100)::bigint, (i.amount*100)::bigint, i.delivery_date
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
	args := []any{c.TenantID, d.Number, d.PartnerID, d.Date, d.Currency, d.Note, txn.SQLDecimal(d.Total, 2), c.UserID.String()}
	if k.refCol != "" {
		cols, vals, args = ", "+k.refCol, ",$9", append(args, d.Reference)
	}
	if err = c.Tx.QueryRow(c, `INSERT INTO `+k.table+` (tenant_id, number, `+k.partnerCol+`, order_date, currency, note, total,
			created_by, changed_by`+cols+`)
		VALUES ($1,$2,$3,$4,$5,$6,$7::text::numeric,$8,$8`+vals+`) RETURNING id`, args...).Scan(&d.ID); err != nil {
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
	args := []any{c.TenantID, old.ID, old.Version, d.Date, d.Currency, d.Note, txn.SQLDecimal(d.Total, 2), c.UserID.String()}
	if k.refCol != "" {
		set, args = ", "+k.refCol+" = $9", append(args, d.Reference)
	}
	if err := k.exec(c, `UPDATE `+k.table+` SET order_date = $4, currency = $5, note = $6, total = $7::text::numeric,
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
	for pos, q := range moved {
		if q > 0 {
			return txn.Errorf("%s %s kann nicht storniert werden: Zu Position %d gibt es bereits Warenbewegungen. Bitte zuerst diese stornieren",
				txn.Label(k.name), old.Number, pos)
		}
	}
	d := *old
	d.Status = cancelled
	return c.Audit("cancel", k.table, d.Number, old.snapshot(k), d.snapshot(k))
}

// progress liefert je Position mit Warenbewegungen die gelieferte Menge; nach
// vollständigem Storno steht dort 0. Berechnet wird nie mehr als geliefert.
func (k *kind) progress(c *txn.Ctx, d *document) (map[int]int64, error) {
	rows, err := c.Tx.Query(c, `SELECT i.pos, (sum(m.quantity)*1000)::bigint
		FROM `+k.itemTable+` i JOIN goods_movement_item m ON m.tenant_id = i.tenant_id AND m.`+k.linkCol+` = i.id
		WHERE i.tenant_id = $1 AND i.order_id = $2 GROUP BY i.pos ORDER BY i.pos`, c.TenantID, d.ID)
	if err != nil {
		return nil, err
	}
	out := map[int]int64{}
	var pos int
	var q int64
	_, err = pgx.ForEachRow(rows, []any{&pos, &q}, func() error { out[pos] = q; return nil })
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
		case it.Quantity < q:
			return txn.Errorf("Position %d: Menge darf nicht unter die gelieferte Menge %s %s sinken", was.Pos, txn.FormatDecimal(q, 3), was.Unit)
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
		batch.Queue(`INSERT INTO `+k.itemTable+` (tenant_id, order_id, pos, material_id, description, quantity, unit, price, amount, delivery_date)
			VALUES ($1,$2,$3,$4,$5,$6::text::numeric,$7,$8::text::numeric,$9::text::numeric,$10)
			ON CONFLICT (tenant_id, order_id, pos) DO UPDATE SET material_id = EXCLUDED.material_id, description = EXCLUDED.description,
				quantity = EXCLUDED.quantity, unit = EXCLUDED.unit, price = EXCLUDED.price, amount = EXCLUDED.amount,
				delivery_date = EXCLUDED.delivery_date`,
			c.TenantID, d.ID, it.Pos, it.MaterialID, it.Description, txn.SQLDecimal(it.Quantity, 3), it.Unit,
			txn.SQLDecimal(it.Price, 2), txn.SQLDecimal(it.Amount, 2), it.Delivery)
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
		err := r.Scan(&number, &date, &partner, &name, &total, &currency, &status, &p.Started, &p.Moved, &p.Billed)
		status, _ = flow.OrderState(status, p)
		return []string{number, txn.FormatDate(date), partner, name, txn.FormatDecimal(total, 2), currency, status}, err
	})
	if len(rows) > maxHits {
		return rows[:maxHits], true, err
	}
	return rows, false, err
}
