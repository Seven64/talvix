package logistics

import (
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/flow"
	"github.com/talvix/server/internal/txn"
)

// position ist eine Auftragsposition mit ihrem Fortschritt. Mengen haben
// 3 Nachkommastellen, Beträge sind Cent. Auch bei Retouren und Gutschriften sind alle
// Werte positiv; das Vorzeichen setzt erst die Buchung.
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
	Net, BilledNet    int64 // Auftragswert nach allen Rabatten, davon berechnet
	Closed            bool  // Restmenge wird nicht mehr geliefert
	Type              string
	TaxCode           string     // Kennzeichen der Faktura, nur Retoure und Gutschrift
	OriginID          *uuid.UUID // ursprüngliche Auftragsposition, nur Retoure und Gutschrift
}

// open ist die Menge, die der Vorgang noch buchen darf.
func (p *position) open(k *kind) int64 {
	switch {
	case p.Closed && (!k.invoice || p.Type == flow.TypeCredit):
		return 0
	case !k.invoice:
		return p.Ordered - p.Moved
	}
	return p.billable() - p.Billed
}

// billable ist die Menge, die berechnet werden darf. Eine Gutschriftsanforderung hat
// keine Warenbewegung.
func (p *position) billable() int64 {
	if p.Type == flow.TypeCredit {
		return p.Ordered
	}
	return p.Moved
}

// part ist der Auftragswert der ersten quantity Einheiten.
func (p *position) part(quantity int64) int64 { return share(p.Net, quantity, p.Ordered) }

// moveValue ist der Auftragswert der nächsten gelieferten Menge. Die letzte Teilmenge
// nimmt den Rest: Alle Lieferungen zusammen ergeben genau den Auftragswert.
func (p *position) moveValue(quantity int64) int64 {
	return max(p.part(p.Moved+quantity)-p.MovedValue, 0)
}

// billValue ist der Nettobetrag der nächsten berechneten Menge, mit derselben Regel. Im
// Einkauf zählt der Wert des Wareneingangs, solange der Auftrag ihm bis auf
// Rundungscent entspricht; sonst gilt der geänderte Auftragspreis.
func (p *position) billValue(k *kind, quantity int64) int64 {
	target, done := p.part(p.billable()), p.BilledNet
	if k.buying() {
		done = p.Cleared
		if d := target - p.MovedValue; d >= -2 && d <= 2 {
			target = p.MovedValue
		}
	}
	return share(max(target-done, 0), quantity, p.billable()-p.Billed)
}

func (p *position) state() string {
	text, _ := flow.OrderState("OPEN", flow.ItemProgress(p.Type, p.Ordered, p.Moved, p.Billed, p.Closed))
	return text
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
	Type        string     // Auftragsart, siehe flow
	BaseID      *uuid.UUID // Faktura, nur Retoure und Gutschrift
	Items       []position
}

// credit meldet, ob Rechnungen zu diesem Auftrag Rechnungskorrekturen sind.
func (o *order) credit() bool { return o.Type != flow.TypeStandard }

// name ist die Bezeichnung der Auftragsart.
func (s side) name(orderType string) flow.Kind {
	if s.table == sales.table {
		return flow.OrderKind(orderType)
	}
	return flow.PurchaseOrder
}

// loadOrder liest den Auftrag samt Fortschritt. Mit lock bleibt die Kopfzeile bis
// zum Ende des Schritts gesperrt; dieselbe Zeile sperren Ändern und Storno des Auftrags.
func loadOrder(c *txn.Ctx, k *kind, number string, lock bool) (*order, error) {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE OF o"
	}
	o := &order{}
	err := c.Tx.QueryRow(c, `SELECT o.id, o.number, o.status, o.version, p.id, p.number, p.name, o.currency, `+k.typeCol+`, `+k.baseCol+`
		FROM `+k.table+` o JOIN partner p ON p.tenant_id = o.tenant_id AND p.id = o.`+k.partnerCol+`
		WHERE o.tenant_id = $1 AND o.number = $2`+suffix, c.TenantID, number).
		Scan(&o.ID, &o.Number, &o.Status, &o.Version, &o.PartnerID, &o.Partner, &o.PartnerName, &o.Currency, &o.Type, &o.BaseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, txn.FieldErrorf("order_number", "%s %s ist nicht vorhanden", txn.Label(k.orderName), number)
	}
	if err != nil {
		return nil, err
	}
	base, origin := "''", "NULL::uuid"
	if k.table == sales.table {
		base = "coalesce((SELECT b.tax_code FROM invoice_item b WHERE b.tenant_id = i.tenant_id AND b.id = i.base_invoice_item_id), '')"
		origin = "(SELECT b.sales_item_id FROM invoice_item b WHERE b.tenant_id = i.tenant_id AND b.id = i.base_invoice_item_id)"
	}
	rows, err := c.Tx.Query(c, `SELECT i.id, i.pos, i.material_id, coalesce(m.number, ''), i.description, i.unit,
			(i.quantity*1000)::bigint, (i.price*100)::bigint,
			(coalesce(g.quantity, 0)*1000)::bigint, (coalesce(g.value, 0)*100)::bigint,
			(abs(coalesce(v.quantity, 0))*1000)::bigint, (coalesce(v.cleared, 0)*100)::bigint, (coalesce(s.quantity, 0)*1000)::bigint,
			(i.amount*100)::bigint, (abs(coalesce(v.net, 0))*100)::bigint, i.closed, $3::text, `+base+`, `+origin+`
		FROM `+k.itemTable+` i
		LEFT JOIN material m ON m.tenant_id = i.tenant_id AND m.id = i.material_id
		LEFT JOIN stock s ON s.tenant_id = i.tenant_id AND s.material_id = i.material_id
		LEFT JOIN LATERAL (SELECT sum(x.quantity) AS quantity, sum(x.value) AS value
			FROM goods_movement_item x WHERE x.tenant_id = i.tenant_id AND x.`+k.itemCol+` = i.id) g ON true
		LEFT JOIN LATERAL (SELECT sum(x.quantity) AS quantity, sum(x.cleared) AS cleared, sum(x.net) AS net
			FROM invoice_item x WHERE x.tenant_id = i.tenant_id AND x.`+k.itemCol+` = i.id) v ON true
		WHERE i.tenant_id = $1 AND i.order_id = $2 ORDER BY i.pos`, c.TenantID, o.ID, o.Type)
	if err != nil {
		return nil, err
	}
	o.Items, err = pgx.CollectRows(rows, pgx.RowToStructByPos[position])
	return o, err
}

// openOrders listet Aufträge mit mindestens einer offenen Position, bei Lieferungen mit
// dem nächsten offenen Liefertermin und dem Rückstand in Tagen.
func openOrders(c *txn.Ctx, k *kind, pattern string) ([][]string, error) {
	open, types := "NOT i.closed AND i.quantity > coalesce(g.quantity, 0)", flow.TypeStandard
	switch {
	case k.invoice:
		open = `CASE WHEN ` + k.typeCol + ` = 'CREDIT' THEN NOT i.closed AND i.quantity > abs(coalesce(v.quantity, 0))
			ELSE coalesce(g.quantity, 0) > abs(coalesce(v.quantity, 0)) END`
		types = ""
	case k == &goodsReturn:
		types = flow.TypeReturn
	}
	rows, err := c.Tx.Query(c, `SELECT o.number, to_char(o.order_date, 'YYYYMMDD'), p.number, p.name, replace(o.total::text, '.', ','), o.currency,
			x.items::text, to_char(x.due, 'YYYYMMDD'), CASE WHEN x.due < $5::date THEN ($5::date - x.due)::text ELSE '' END, `+k.typeCol+`
		FROM `+k.table+` o JOIN partner p ON p.tenant_id = o.tenant_id AND p.id = o.`+k.partnerCol+`
		CROSS JOIN LATERAL (SELECT count(*) AS items, min(i.delivery_date) AS due FROM `+k.itemTable+` i
			LEFT JOIN LATERAL (SELECT sum(x.quantity) AS quantity FROM goods_movement_item x WHERE x.tenant_id = i.tenant_id AND x.`+k.itemCol+` = i.id) g ON true
			LEFT JOIN LATERAL (SELECT sum(x.quantity) AS quantity FROM invoice_item x WHERE x.tenant_id = i.tenant_id AND x.`+k.itemCol+` = i.id) v ON true
			WHERE i.tenant_id = o.tenant_id AND i.order_id = o.id AND `+open+`) x
		WHERE o.tenant_id = $1 AND o.status = 'OPEN' AND (o.number ILIKE $2 OR p.number ILIKE $2 OR p.name ILIKE $2)
			AND ($4 = '' OR `+k.typeCol+` = $4) AND x.items > 0
		ORDER BY o.created_at DESC, length(o.number) DESC, o.number DESC LIMIT $3`, c.TenantID, pattern, maxHits, types, today())
	list, err := collectText(rows, err, 10)
	for i, r := range list {
		if k.invoice {
			list[i] = append(r[:7:7], k.name(r[9]).Text())
		} else {
			list[i] = r[:9]
		}
	}
	return list, err
}

// closeItems setzt oder löscht das Kennzeichen „Rest geschlossen". Der Auftrag muss
// gesperrt sein; die neue Version macht offene Änderungsmasken ungültig.
func closeItems(c *txn.Ctx, k *kind, order uuid.UUID, number string, items []docItem, closed bool) error {
	ids, positions := []uuid.UUID{}, []int{}
	for _, it := range items {
		if it.Final {
			ids, positions = append(ids, it.ItemID), append(positions, it.Pos)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	if _, err := c.Tx.Exec(c, `UPDATE `+k.itemTable+` SET closed = $3 WHERE tenant_id = $1 AND id = ANY($2)`, c.TenantID, ids, closed); err != nil {
		return err
	}
	if _, err := c.Tx.Exec(c, `UPDATE `+k.table+` SET version = version + 1, changed_at = now(), changed_by = $3 WHERE tenant_id = $1 AND id = $2`,
		c.TenantID, order, c.UserID.String()); err != nil {
		return err
	}
	return c.Audit("update", k.table, number, map[string]any{"positions": positions, "closed": !closed}, map[string]any{"positions": positions, "closed": closed})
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
