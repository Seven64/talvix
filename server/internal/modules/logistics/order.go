package logistics

import (
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/txn"
)

// position ist eine Auftragsposition mit ihrem Fortschritt. Mengen haben
// 3 Nachkommastellen, Beträge sind Cent.
type position struct {
	ID                uuid.UUID
	Pos               int
	MaterialID        *uuid.UUID
	Material          string
	Description       string
	Unit              string
	Ordered, Price    int64
	Moved, MovedValue int64
	Billed, Cleared   int64
	Free              int64 // freier Bestand des Materials, nur zur Anzeige
}

// open ist die Menge, die der Vorgang noch buchen darf.
func (p *position) open(k *kind) int64 {
	if k.invoice {
		return p.Moved - p.Billed
	}
	return p.Ordered - p.Moved
}

type order struct {
	ID          uuid.UUID
	Number      string
	Status      string
	Version     int
	PartnerID   uuid.UUID
	Partner     string
	PartnerName string
	Currency    string
	Items       []position
}

// loadOrder liest den Auftrag samt Fortschritt. Mit lock bleibt die Kopfzeile bis
// zum Ende des Schritts gesperrt; dieselbe Zeile sperren Ändern und Storno des Auftrags.
func loadOrder(c *txn.Ctx, k *kind, number string, lock bool) (*order, error) {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE OF o"
	}
	o := &order{}
	err := c.Tx.QueryRow(c, `SELECT o.id, o.number, o.status, o.version, p.id, p.number, p.name, o.currency
		FROM `+k.table+` o JOIN partner p ON p.tenant_id = o.tenant_id AND p.id = o.`+k.partnerCol+`
		WHERE o.tenant_id = $1 AND o.number = $2`+suffix, c.TenantID, number).
		Scan(&o.ID, &o.Number, &o.Status, &o.Version, &o.PartnerID, &o.Partner, &o.PartnerName, &o.Currency)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, txn.FieldErrorf("order_number", "%s %s ist nicht vorhanden", txn.Label(k.name), number)
	}
	if err != nil {
		return nil, err
	}
	rows, err := c.Tx.Query(c, `SELECT i.id, i.pos, i.material_id, coalesce(m.number, ''), i.description, i.unit,
			(i.quantity*1000)::bigint, (i.price*100)::bigint,
			(coalesce(g.quantity, 0)*1000)::bigint, (coalesce(g.value, 0)*100)::bigint,
			(coalesce(v.quantity, 0)*1000)::bigint, (coalesce(v.cleared, 0)*100)::bigint, (coalesce(s.quantity, 0)*1000)::bigint
		FROM `+k.itemTable+` i
		LEFT JOIN material m ON m.tenant_id = i.tenant_id AND m.id = i.material_id
		LEFT JOIN stock s ON s.tenant_id = i.tenant_id AND s.material_id = i.material_id
		LEFT JOIN LATERAL (SELECT sum(x.quantity) AS quantity, sum(x.value) AS value
			FROM goods_movement_item x WHERE x.tenant_id = i.tenant_id AND x.`+k.itemCol+` = i.id) g ON true
		LEFT JOIN LATERAL (SELECT sum(x.quantity) AS quantity, sum(x.cleared) AS cleared
			FROM invoice_item x WHERE x.tenant_id = i.tenant_id AND x.`+k.itemCol+` = i.id) v ON true
		WHERE i.tenant_id = $1 AND i.order_id = $2 ORDER BY i.pos`, c.TenantID, o.ID)
	if err != nil {
		return nil, err
	}
	o.Items, err = pgx.CollectRows(rows, pgx.RowToStructByPos[position])
	return o, err
}

// openOrders listet Aufträge mit mindestens einer offenen Position.
func openOrders(c *txn.Ctx, k *kind, pattern string) ([][]string, error) {
	open := "i.quantity > coalesce(g.quantity, 0)"
	if k.invoice {
		open = "coalesce(g.quantity, 0) > coalesce(v.quantity, 0)"
	}
	rows, err := c.Tx.Query(c, `SELECT o.number, to_char(o.order_date, 'YYYYMMDD'), p.number, p.name, replace(o.total::text, '.', ','), o.currency
		FROM `+k.table+` o JOIN partner p ON p.tenant_id = o.tenant_id AND p.id = o.`+k.partnerCol+`
		WHERE o.tenant_id = $1 AND o.status = 'OPEN' AND (o.number ILIKE $2 OR p.number ILIKE $2 OR p.name ILIKE $2)
			AND EXISTS (SELECT 1 FROM `+k.itemTable+` i
				LEFT JOIN LATERAL (SELECT sum(x.quantity) AS quantity FROM goods_movement_item x WHERE x.tenant_id = i.tenant_id AND x.`+k.itemCol+` = i.id) g ON true
				LEFT JOIN LATERAL (SELECT sum(x.quantity) AS quantity FROM invoice_item x WHERE x.tenant_id = i.tenant_id AND x.`+k.itemCol+` = i.id) v ON true
				WHERE i.tenant_id = o.tenant_id AND i.order_id = o.id AND `+open+`)
		ORDER BY o.created_at DESC, length(o.number) DESC, o.number DESC LIMIT $3`, c.TenantID, pattern, maxHits)
	return collectText(rows, err, 6)
}

// collectText liest Zeilen, deren Spalten alle Text sind.
func collectText(rows pgx.Rows, err error, n int) ([][]string, error) {
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) ([]string, error) {
		cells, dest := make([]string, n), make([]any, n)
		for i := range cells {
			dest[i] = &cells[i]
		}
		return cells, r.Scan(dest...)
	})
	if out == nil {
		out = [][]string{}
	}
	return out, err
}
