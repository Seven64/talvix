package logistics

import (
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/finance"
	"github.com/talvix/server/internal/modules/flow"
	"github.com/talvix/server/internal/txn"
)

// Movement ist eine Bewegung ohne Bestellung und Kundenauftrag: Entnahme und Zugang der
// Fertigung, Anfangsbestände, Ein- und Ausgänge ohne Auftrag sowie Kassenumsätze. Andere Module buchen sie
// über PostMovement und ReverseMovement, damit Bestandssperre, Bewertung und Buchung an einer Stelle bleiben.
type Movement struct {
	Kind            flow.Kind // siehe internalKinds
	Date            time.Time
	Reference, Note string     // ohne Auftrag ist Note Pflicht: der Grund
	Currency        string     // Zugänge; Entnahmen übernehmen die Bewertungswährung
	OrderID         *uuid.UUID // Fertigungsauftrag
	Order           string     // dessen Nummer
	Lines           []MovementLine

	ID     uuid.UUID // ab hier von Post gefüllt
	Number string
	GL     string
	Value  int64 // Summe der Positionswerte
}

// MovementLine ist eine Position. Value ist bei Zugängen vorgegeben, bei Entnahmen
// liefert Post den gleitenden Durchschnitt.
type MovementLine struct {
	Material    uuid.UUID
	Description string
	Unit        string
	Component   *uuid.UUID
	Quantity    int64
	Value       int64
}

type internalKind struct {
	db      string
	first   int64
	account finance.Purpose // Gegenkonto zum Warenbestand
	issue   bool
}

var internalKinds = map[flow.Kind]internalKind{
	flow.ComponentIssue: {"CONSUME", 4700000001, finance.WIP, true},
	flow.ProductReceipt: {"PRODUCE", 5300000001, finance.WIP, false},
	flow.StockOpening:   {"OPENING", 5600000001, finance.Opening, false},
	flow.FreeReceipt:    {"FREE_IN", 5700000001, finance.FreeReceipt, false},
	flow.FreeIssue:      {"FREE_OUT", 4600000001, finance.FreeIssue, true},
	flow.POSSale:        {"POS_OUT", 4400000001, finance.COGS, true},
	flow.POSReturn:      {"POS_IN", 5800000001, finance.COGS, false},
}

func (m *Movement) text() string {
	s := string(m.Kind) + " " + m.Number
	if m.Order != "" {
		s += " zu " + string(flow.ProductionOrder) + " " + m.Order
	}
	return s
}

// PostMovement bucht die Bewegung samt Beleg. Ein Fertigungsauftrag muss gesperrt sein.
func PostMovement(c *txn.Ctx, m *Movement) error {
	k, known := internalKinds[m.Kind]
	if !known || len(m.Lines) == 0 {
		return errors.New("logistics: unvollständige Warenbewegung")
	}
	if err := finance.EnsureDefaults(c); err != nil {
		return err
	}
	ids := make([]uuid.UUID, len(m.Lines))
	for i, l := range m.Lines {
		ids[i] = l.Material
	}
	if m.Currency == "" {
		m.Currency = "EUR" // nur für neu angelegte, leere Bestandszeilen
	}
	stocks, err := lockStock(c, ids, m.Currency)
	if err != nil {
		return err
	}
	m.Value = 0
	for i := range m.Lines {
		l := &m.Lines[i]
		s := stocks[l.Material]
		if s.Service {
			return txn.Errorf("Material %s ist eine Dienstleistung und hat keinen Bestand", s.Material)
		}
		if err := s.checkUnit(l.Unit); err != nil {
			return err
		}
		if k.issue {
			if l.Value, err = s.remove(l.Quantity); err != nil {
				return err
			}
			if i > 0 && m.Currency != s.Currency {
				return txn.Errorf("Die Materialien werden in verschiedenen Währungen bewertet (%s, %s). Bitte getrennt ausbuchen", m.Currency, s.Currency)
			}
			m.Currency = s.Currency
		} else if err := s.add(l.Quantity, l.Value, m.Currency); err != nil {
			return err
		}
		if m.Value += l.Value; m.Value > maxAmount {
			return txn.Errorf("Belegsumme ist zu groß")
		}
	}
	if err := saveStock(c, stocks); err != nil {
		return err
	}
	if m.Number, err = c.NextNumber("LOG_"+k.db, k.first); err != nil {
		return err
	}
	sign := int64(1)
	if k.issue {
		sign = -1
	}
	gl, key, err := finance.Post(c, finance.Posting{DocumentDate: m.Date, PostingDate: m.Date, Reference: m.Number, HeaderText: m.text(), Currency: m.Currency,
		Entries: totals{finance.Stock: sign * m.Value, k.account: -sign * m.Value}.entries(m.text())})
	if err != nil {
		return err
	}
	m.GL = key
	return m.insert(c, k, 1, gl, nil)
}

// insert schreibt Kopf, Positionen und Audit; sign ist -1 für den Gegenbeleg.
func (m *Movement) insert(c *txn.Ctx, k internalKind, sign int64, gl, reversalOf *uuid.UUID) error {
	if err := c.Tx.QueryRow(c, `INSERT INTO goods_movement (tenant_id, number, kind, production_order_id, posting_date, reference, note, currency,
			reversal_of, gl_document_id, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`, c.TenantID, m.Number, k.db, m.OrderID, m.Date, m.Reference, m.Note, m.Currency,
		reversalOf, gl, c.UserID.String()).Scan(&m.ID); err != nil {
		return err
	}
	stockSign := sign
	if k.issue {
		stockSign = -sign
	}
	b, items := &pgx.Batch{}, make([]map[string]any, len(m.Lines))
	for i, l := range m.Lines {
		b.Queue(`INSERT INTO goods_movement_item (tenant_id, movement_id, pos, component_id, material_id, description, unit, quantity, value, stock_quantity, stock_value)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8::text::numeric,$9::text::numeric,$10::text::numeric,$11::text::numeric)`, c.TenantID, m.ID, i+1, l.Component,
			l.Material, l.Description, l.Unit, txn.SQLDecimal(sign*l.Quantity, 3), txn.SQLDecimal(sign*l.Value, 2),
			txn.SQLDecimal(stockSign*l.Quantity, 3), txn.SQLDecimal(stockSign*l.Value, 2))
		items[i] = map[string]any{"pos": i + 1, "material_id": l.Material, "quantity": txn.SQLDecimal(sign*l.Quantity, 3), "unit": l.Unit,
			"value": txn.SQLDecimal(sign*l.Value, 2)}
	}
	if err := c.Tx.SendBatch(c, b).Close(); err != nil {
		return err
	}
	return c.Audit("create", "goods_movement", m.Number, nil, map[string]any{"kind": k.db, "order": m.Order, "posting_date": m.Date.Format(time.DateOnly),
		"reference": m.Reference, "currency": m.Currency, "gl_document": m.GL, "reversal_of": reversalOf, "items": items})
}

// ReverseMovement storniert eine Bewegung durch einen Gegenbeleg. Zugänge gehen zu ihrem
// ursprünglichen Wert zurück, soweit der Bestand das hergibt; der Unterschied geht auf
// Preisdifferenzen, wie beim Wareneingang.
func ReverseMovement(c *txn.Ctx, id uuid.UUID, date time.Time) (*Movement, error) {
	var db string
	var gl *uuid.UUID
	var posted time.Time
	r := &Movement{Date: date}
	var original string
	if err := c.Tx.QueryRow(c, `SELECT m.kind, m.number, m.posting_date, m.reference, m.currency, m.production_order_id, coalesce(o.number, ''), m.gl_document_id
		FROM goods_movement m LEFT JOIN production_order o ON o.tenant_id = m.tenant_id AND o.id = m.production_order_id
		WHERE m.tenant_id = $1 AND m.id = $2 AND m.reversal_of IS NULL`, c.TenantID, id).
		Scan(&db, &original, &posted, &r.Reference, &r.Currency, &r.OrderID, &r.Order, &gl); err != nil {
		return nil, err
	}
	r.Kind = flow.MovementKind(db)
	k, known := internalKinds[r.Kind]
	if !known {
		return nil, errors.New("logistics: Bewegung gehört zu einem Auftrag")
	}
	var reversed bool
	if err := c.Tx.QueryRow(c, `SELECT EXISTS (SELECT 1 FROM goods_movement WHERE tenant_id = $1 AND reversal_of = $2)`, c.TenantID, id).Scan(&reversed); err != nil {
		return nil, err
	}
	if reversed {
		return nil, txn.Errorf("%s %s wurde bereits storniert", r.Kind.Text(), original)
	}
	if date.Before(posted) {
		return nil, txn.FieldErrorf("reversal_date", "Stornodatum darf nicht vor dem Buchungsdatum des Belegs liegen")
	}
	rows, err := c.Tx.Query(c, `SELECT material_id, description, unit, component_id, (quantity*1000)::bigint, (value*100)::bigint
		FROM goods_movement_item WHERE tenant_id = $1 AND movement_id = $2 ORDER BY pos`, c.TenantID, id)
	if err != nil {
		return nil, err
	}
	if r.Lines, err = pgx.CollectRows(rows, pgx.RowToStructByPos[MovementLine]); err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(r.Lines))
	for i, l := range r.Lines {
		ids[i] = l.Material
	}
	stocks, err := lockStock(c, ids, r.Currency)
	if err != nil {
		return nil, err
	}
	var diff int64
	for i := range r.Lines {
		l := &r.Lines[i]
		s := stocks[l.Material]
		if k.issue {
			err = s.add(l.Quantity, l.Value, r.Currency)
		} else {
			var value int64
			value, err = s.undo(l.Quantity, l.Value, r.Currency)
			diff += l.Value - value
			l.Value = value
		}
		if err != nil {
			return nil, err
		}
		r.Value += l.Value
	}
	if err := saveStock(c, stocks); err != nil {
		return nil, err
	}
	if r.Number, err = c.NextNumber("LOG_"+k.db, k.first); err != nil {
		return nil, err
	}
	extra := totals{finance.Stock: diff, finance.PriceDiff: -diff}.entries("Preisdifferenz aus Storno " + original)
	var glID *uuid.UUID
	if gl != nil {
		reversal, key, err := finance.Reverse(c, *gl, date, r.Number, extra...)
		if err != nil {
			return nil, err
		}
		glID, r.GL = &reversal, key
	} else if glID, r.GL, err = finance.Post(c, finance.Posting{DocumentDate: date, PostingDate: date, Reference: r.Number, HeaderText: r.text(),
		Currency: r.Currency, Entries: extra}); err != nil {
		return nil, err
	}
	if err := r.insert(c, k, -1, glID, &id); err != nil {
		return nil, err
	}
	return r, c.Audit("reverse", "goods_movement", original, map[string]any{"reversed_by": nil}, map[string]any{"reversed_by": r.Number})
}

// internalScreen zeigt eine Bewegung ohne Bestellung und Kundenauftrag.
func internalScreen(c *txn.Ctx, k flow.Kind, number string) (*txn.Screen, error) {
	var id uuid.UUID
	var order, reference, note, currency, gl, of, by string
	var posted time.Time
	err := c.Tx.QueryRow(c, `SELECT m.id, coalesce(o.number, ''), m.reference, m.note, m.currency, m.posting_date, coalesce(g.number || '/' || g.fiscal_year, ''),
			coalesce(orig.number, ''), coalesce(rev.number, '')
		FROM goods_movement m
		LEFT JOIN production_order o ON o.tenant_id = m.tenant_id AND o.id = m.production_order_id
		LEFT JOIN gl_document g ON g.tenant_id = m.tenant_id AND g.id = m.gl_document_id
		LEFT JOIN goods_movement orig ON orig.tenant_id = m.tenant_id AND orig.id = m.reversal_of
		LEFT JOIN goods_movement rev ON rev.tenant_id = m.tenant_id AND rev.reversal_of = m.id
		WHERE m.tenant_id = $1 AND m.kind = $2 AND m.number = $3`, c.TenantID, internalKinds[k].db, number).
		Scan(&id, &order, &reference, &note, &currency, &posted, &gl, &of, &by)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, txn.Errorf("%s %s ist nicht vorhanden", k.Text(), number)
	}
	if err != nil {
		return nil, err
	}
	status, _ := flow.State(of != "", by != "")
	s := txn.NewScreen("MOVEMENT.DOC", txn.T("%s %s", k.Text(), number)).WithBack().Add(
		show("document_number", string(k), txn.Char, number), show("status", "Status", txn.Char, status))
	if order != "" {
		s.Add(show("order_number", string(flow.ProductionOrder), txn.Char, order))
	}
	s.Add(show("posting_date", "Buchungsdatum", txn.Date, txn.FormatDate(posted)), show("reference", "Referenz", txn.Char, reference),
		show("gl_document", "Buchungsbeleg", txn.Char, gl), show("currency", "Währung", txn.Char, currency))
	if note != "" {
		s.Add(show("note", "Notiz", txn.Char, note))
	}
	if of != "" {
		s.Add(show("reversal_of", "Storno zu", txn.Char, of))
	}
	if by != "" {
		s.Add(show("reversed_by", "Storniert durch", txn.Char, by))
	}
	rows, err := c.Tx.Query(c, `SELECT i.pos, m.number, i.description, (i.quantity*1000)::bigint, i.unit, (i.value*100)::bigint
		FROM goods_movement_item i JOIN material m ON m.tenant_id = i.tenant_id AND m.id = i.material_id
		WHERE i.tenant_id = $1 AND i.movement_id = $2 ORDER BY i.pos LIMIT $3`, c.TenantID, id, maxList+1)
	if err != nil {
		return nil, err
	}
	t := txn.Table{Name: "items", Title: "Positionen", Rows: [][]string{}, Columns: []txn.Column{
		charCol("pos", "Pos", 60), charCol("material", "Material", 130), charCol("description", "Bezeichnung", 260),
		decCol("quantity", "Menge"), charCol("unit", "Einheit", 80), decCol("amount", "Wert")}}
	var pos int
	var material, description, unit string
	var quantity, value int64
	if _, err = pgx.ForEachRow(rows, []any{&pos, &material, &description, &quantity, &unit, &value}, func() error {
		t.Rows = append(t.Rows, []string{strconv.Itoa(pos), material, description, qty(quantity), unit, money(value)})
		return nil
	}); err != nil {
		return nil, err
	}
	if len(t.Rows) > maxList {
		t.Rows = t.Rows[:maxList]
		s.Msg("W", "Liste gekürzt: Es werden nur die ersten %d Positionen gezeigt", maxList)
	}
	return s.AddTable(t), nil
}

// LockStock sperrt Materialien und Bestände vorab. Wer mehrere Bewegungen in einem Schritt
// bucht, sperrt so alles in der einheitlichen Reihenfolge.
func LockStock(c *txn.Ctx, ids []uuid.UUID, currency string) error {
	_, err := lockStock(c, ids, currency)
	return err
}
