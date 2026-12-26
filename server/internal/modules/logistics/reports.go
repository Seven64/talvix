package logistics

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/flow"
	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
)

const okExecute = "EXECUTE"

// Offene Mengen je Material; other zählt Positionen in abweichender Einheit, die nicht addierbar sind.
// Retouren und Gutschriften reservieren nichts; geschlossene Restmengen zählen nicht.
func openSQL(s side) string {
	return `SELECT i.material_id, sum(i.quantity - coalesce(g.quantity, 0)) FILTER (WHERE i.unit = m.base_unit) AS quantity,
			count(*) FILTER (WHERE i.unit <> m.base_unit) AS other
		FROM ` + s.itemTable + ` i
		JOIN ` + s.table + ` o ON o.tenant_id = i.tenant_id AND o.id = i.order_id AND o.status = 'OPEN' AND ` + s.typeCol + ` = 'STANDARD'
		JOIN material m ON m.tenant_id = i.tenant_id AND m.id = i.material_id
		LEFT JOIN LATERAL (SELECT sum(x.quantity) AS quantity FROM goods_movement_item x WHERE x.tenant_id = i.tenant_id AND x.` + s.itemCol + ` = i.id) g ON true
		WHERE i.tenant_id = $1 AND NOT i.closed AND i.quantity > coalesce(g.quantity, 0) GROUP BY i.material_id`
}

// stockOverview ist MMBE.
type stockOverview struct{}

func (p stockOverview) Start(c *txn.Ctx) (*txn.Screen, error) { return p.list(c, "") }

func (p stockOverview) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	return p.list(c, in.Get("search"))
}

func (stockOverview) list(c *txn.Ctx, search string) (*txn.Screen, error) {
	pattern := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search) + "%"
	rows, err := c.Tx.Query(c, `WITH po AS (`+openSQL(purchase)+`), so AS (`+openSQL(sales)+`), `+productionSQL+`
		SELECT m.number, m.description, m.base_unit, (coalesce(s.quantity, 0)*1000)::bigint, ((coalesce(po.quantity, 0) + coalesce(pin.quantity, 0))*1000)::bigint,
			((coalesce(so.quantity, 0) + coalesce(pout.quantity, 0))*1000)::bigint, (coalesce(s.value, 0)*100)::bigint, coalesce(s.currency, m.currency),
			(coalesce(po.other, 0) + coalesce(so.other, 0))::bigint
		FROM material m
		LEFT JOIN stock s ON s.tenant_id = m.tenant_id AND s.material_id = m.id
		LEFT JOIN po ON po.material_id = m.id LEFT JOIN so ON so.material_id = m.id
		LEFT JOIN pin ON pin.material_id = m.id LEFT JOIN pout ON pout.material_id = m.id
		WHERE m.tenant_id = $1 AND m.type <> 'SERVICE' AND (m.number ILIKE $2 OR m.description ILIKE $2 OR (m.barcode <> '' AND m.barcode = $4))
		ORDER BY m.number LIMIT $3`, c.TenantID, pattern, maxList+1, master.Barcode(search))
	if err != nil {
		return nil, err
	}
	t := txn.Table{Name: "stock", Title: "Bestand", Rows: [][]string{}, Columns: []txn.Column{
		charCol("material", "Material", 130), charCol("description", "Bezeichnung", 240), charCol("unit", "Einheit", 80),
		decCol("free", "Frei"), decCol("ordered", "Bestellt"), decCol("reserved", "Reserviert"), decCol("available", "Verfügbar"),
		decCol("average", "Ø-Preis"), decCol("value", "Bestandswert"), charCol("currency", "Währung", 80),
	}}
	var number, description, unit, currency string
	var free, ordered, reserved, value, other, foreign int64
	if _, err = pgx.ForEachRow(rows, []any{&number, &description, &unit, &free, &ordered, &reserved, &value, &currency, &other}, func() error {
		average := ""
		if free > 0 {
			average = money(share(value, 1000, free))
		}
		foreign += other
		t.Rows = append(t.Rows, []string{number, description, unit, qty(free), qty(ordered), qty(reserved), qty(free - reserved), average, money(value), currency})
		return nil
	}); err != nil {
		return nil, err
	}
	s := txn.NewScreen("MMBE.1", "Bestandsübersicht").Add(
		txn.Field{Name: "search", Label: "Material (Nummer, Bezeichnung oder Barcode)", Type: txn.Char, Length: 80, Value: search, Scan: txn.ScanEnter},
	).Fn(okExecute, "Ausführen", "▶", "recommended")
	if len(t.Rows) > maxList {
		t.Rows = t.Rows[:maxList]
		s.Msg("W", "Liste gekürzt: Es werden nur die ersten %d Materialien gezeigt", maxList)
	}
	if len(t.Rows) == 0 {
		s.Msg("I", "Keine Materialien gefunden")
	}
	if foreign > 0 {
		s.Msg("W", "%d offene Positionen in abweichender Einheit sind in „Bestellt“ und „Reserviert“ nicht enthalten", foreign)
	}
	return s.AddTable(t), nil
}

// productionSQL sind offene Zugänge (pin) und Bedarfe (pout) aus Fertigungsaufträgen. Ist
// die Auftragsmenge fertig, braucht der Auftrag keine Komponenten mehr.
const productionSQL = `prod AS (
		SELECT o.id, o.material_id, o.quantity - coalesce((SELECT sum(i.quantity) FROM goods_movement_item i JOIN goods_movement g ON g.tenant_id = i.tenant_id
			AND g.id = i.movement_id AND g.kind = 'PRODUCE' WHERE g.tenant_id = o.tenant_id AND g.production_order_id = o.id), 0) AS open
		FROM production_order o WHERE o.tenant_id = $1 AND o.status = 'OPEN'),
	pin AS (SELECT material_id, sum(open) AS quantity FROM prod WHERE open > 0 GROUP BY material_id),
	pout AS (SELECT p.material_id, sum(greatest(p.quantity - coalesce((SELECT sum(i.quantity) FROM goods_movement_item i
			WHERE i.tenant_id = p.tenant_id AND i.component_id = p.id), 0), 0)) AS quantity
		FROM production_component p JOIN prod ON prod.id = p.order_id AND prod.open > 0 WHERE p.tenant_id = $1 GROUP BY p.material_id)`

// Level ist der Stand eines Materials wie in MMBE.
type Level struct{ Free, Ordered, Reserved int64 }

func (l Level) Available() int64 { return l.Free - l.Reserved }

// Levels liefert Bestand, Zugänge und Reservierungen je Material wie MMBE.
func Levels(c *txn.Ctx, ids []uuid.UUID) (map[uuid.UUID]Level, error) {
	rows, err := c.Tx.Query(c, `WITH po AS (`+openSQL(purchase)+`), so AS (`+openSQL(sales)+`), `+productionSQL+`
		SELECT m.id, (coalesce(s.quantity, 0)*1000)::bigint, ((coalesce(po.quantity, 0) + coalesce(pin.quantity, 0))*1000)::bigint,
			((coalesce(so.quantity, 0) + coalesce(pout.quantity, 0))*1000)::bigint
		FROM material m LEFT JOIN stock s ON s.tenant_id = m.tenant_id AND s.material_id = m.id
		LEFT JOIN po ON po.material_id = m.id LEFT JOIN so ON so.material_id = m.id
		LEFT JOIN pin ON pin.material_id = m.id LEFT JOIN pout ON pout.material_id = m.id
		WHERE m.tenant_id = $1 AND m.id = ANY($2)`, c.TenantID, ids)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID]Level{}
	var id uuid.UUID
	var l Level
	_, err = pgx.ForEachRow(rows, []any{&id, &l.Free, &l.Ordered, &l.Reserved}, func() error { out[id] = l; return nil })
	return out, err
}

type movementFilter struct {
	material string
	from, to time.Time
}

// movementList ist MB51.
type movementList struct {
	filter movementFilter
	doc    *flow.Ref
	flow   flow.Pane
}

func (p *movementList) Start(c *txn.Ctx) (*txn.Screen, error) {
	y := today().Year()
	f := movementFilter{from: time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC), to: time.Date(y, 12, 31, 0, 0, 0, 0, time.UTC)}
	s, err := f.list(c)
	if err == nil {
		p.filter = f
	}
	return s, err
}

func (p *movementList) document(c *txn.Ctx, ref flow.Ref) (*txn.Screen, error) {
	if _, ok := internalKinds[ref.Kind]; ok {
		s, err := internalScreen(c, ref.Kind, ref.Number)
		if err != nil {
			return nil, err
		}
		return s.Fn(flow.Code, "Belegfluss", "🔗", ""), nil
	}
	for _, k := range kinds {
		if k.flow == ref.Kind {
			d, err := loadDoc(c, k, ref.Number)
			if err != nil {
				return nil, err
			}
			return docScreen(d).Fn(flow.Code, "Belegfluss", "🔗", ""), nil
		}
	}
	return nil, fmt.Errorf("logistics: unbekannte Belegart %q", ref.Kind)
}

func (p *movementList) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if p.flow.Active() {
		s, err := p.flow.Input(c, in)
		if s != nil || err != nil {
			return s, err
		}
		if s, err = p.document(c, *p.doc); err == nil {
			p.flow.Close()
		}
		return s, err
	}
	if p.doc != nil {
		switch in.OK {
		case flow.Code:
			return p.flow.Open(c, *p.doc)
		case txn.OKBack:
			s, err := p.filter.list(c)
			if err == nil {
				p.doc = nil
			}
			return s, err
		}
		return p.document(c, *p.doc)
	}
	if in.OK == txn.OKPick {
		ref := flow.Ref{Kind: flow.KindOf(in.PickRow["kind"]), Number: in.PickRow["number"]}
		s, err := p.document(c, ref)
		if err == nil {
			p.doc = &ref
		}
		return s, err
	}
	f := movementFilter{material: strings.ToUpper(in.Get("material"))}
	var err error
	if f.from, err = parseDate(in, "from", "Buchungsdatum von"); err != nil {
		return nil, err
	}
	if f.to, err = parseDate(in, "to", "Buchungsdatum bis"); err != nil {
		return nil, err
	}
	if f.to.Before(f.from) {
		return nil, txn.FieldErrorf("to", "„Buchungsdatum bis“ liegt vor „Buchungsdatum von“")
	}
	s, err := f.list(c)
	if err == nil {
		p.filter = f
	}
	return s, err
}

func (f movementFilter) list(c *txn.Ctx) (*txn.Screen, error) {
	if f.material != "" {
		var known bool
		if err := c.Tx.QueryRow(c, `SELECT EXISTS (SELECT 1 FROM material WHERE tenant_id = $1 AND number = $2)`, c.TenantID, f.material).Scan(&known); err != nil {
			return nil, err
		}
		if !known {
			return nil, txn.FieldErrorf("material", "Material %s ist nicht vorhanden", f.material)
		}
	}
	rows, err := c.Tx.Query(c, `SELECT to_char(g.posting_date, 'YYYYMMDD'), g.kind, g.number,
			CASE WHEN g.reversal_of IS NOT NULL THEN 'REVERSAL' ELSE '' END, coalesce(m.number, ''), i.description,
			replace((CASE WHEN g.kind IN ('ISSUE','CONSUME','FREE_OUT','POS_OUT') THEN -i.quantity ELSE i.quantity END)::text, '.', ','), i.unit,
			replace(i.stock_value::text, '.', ','), g.currency, coalesce(po.number, so.number, pr.number, ''), coalesce(u.username, g.created_by)
		FROM goods_movement g
		JOIN goods_movement_item i ON i.tenant_id = g.tenant_id AND i.movement_id = g.id
		LEFT JOIN material m ON m.tenant_id = i.tenant_id AND m.id = i.material_id
		LEFT JOIN purchase_order po ON po.tenant_id = g.tenant_id AND po.id = g.purchase_order_id
		LEFT JOIN sales_order so ON so.tenant_id = g.tenant_id AND so.id = g.sales_order_id
		LEFT JOIN production_order pr ON pr.tenant_id = g.tenant_id AND pr.id = g.production_order_id
		LEFT JOIN user_account u ON u.tenant_id = g.tenant_id AND u.id::text = g.created_by
		WHERE g.tenant_id = $1 AND g.posting_date BETWEEN $2 AND $3 AND ($4 = '' OR m.number = $4)
		ORDER BY g.posting_date DESC, g.seq DESC, i.pos LIMIT $5`,
		c.TenantID, f.from, f.to, f.material, maxList+1)
	list, err := collectText(rows, err, 12)
	if err != nil {
		return nil, err
	}
	for _, r := range list {
		r[1] = flow.MovementKind(r[1]).Text()
		if r[3] != "" {
			r[3] = txn.T("Storno")
		}
	}
	s := txn.NewScreen("MB51.1", "Materialbewegungen").Add(
		txn.Field{Name: "material", Label: "Material", Type: txn.Char, Length: 40, Help: master.HelpMaterial, Value: f.material},
		txn.Field{Name: "from", Label: "Buchungsdatum von", Type: txn.Date, Length: 10, Required: true, Value: txn.FormatDate(f.from)},
		txn.Field{Name: "to", Label: "Buchungsdatum bis", Type: txn.Date, Length: 10, Required: true, Value: txn.FormatDate(f.to)},
	).Fn(okExecute, "Ausführen", "▶", "recommended")
	if len(list) > maxList {
		list = list[:maxList]
		s.Msg("W", "Liste gekürzt: Es werden nur die neuesten %d Bewegungen gezeigt. Bitte Auswahl eingrenzen", maxList)
	}
	if len(list) == 0 {
		s.Msg("I", "Keine Bewegungen in dieser Auswahl")
	}
	return s.AddTable(txn.Table{Name: "movements", Title: "Bewegungen (neueste zuerst)", Pickable: true, Rows: list, Columns: []txn.Column{
		{Field: "posting_date", Header: "Buchungsdatum", Type: txn.Date, Width: 110}, charCol("kind", "Vorgang", 170), charCol("number", "Beleg", 110),
		charCol("reversal", "Storno", 80), charCol("material", "Material", 130), charCol("description", "Bezeichnung", 220),
		decCol("quantity", "Menge"), charCol("unit", "Einheit", 80), decCol("value", "Bestandswert"), charCol("currency", "Währung", 80),
		charCol("order_number", "Auftrag", 110), charCol("user", "Angelegt von", 120),
	}}), nil
}
