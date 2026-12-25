package production

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/flow"
	"github.com/talvix/server/internal/modules/logistics"
	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
)

const (
	open      = "OPEN"
	closed    = "CLOSED"
	cancelled = "CANCELLED"

	okClose  = "CLOSE"
	okReopen = "REOPEN"
	okCancel = "REVOKE"

	firstOrder = 6000000001
)

// need ist eine Komponente des Auftrags mit Entnahmestand.
type need struct {
	ID          uuid.UUID
	Pos         int
	MaterialID  uuid.UUID
	Material    string
	Description string
	Unit        string
	Required    int64
	Withdrawn   int64
}

func (n need) open() int64 { return max(n.Required-n.Withdrawn, 0) }

type order struct {
	ID          uuid.UUID
	Number      string
	MaterialID  uuid.UUID
	Material    string
	Description string
	Unit        string
	Currency    string // des Materials, falls eine Rückmeldung keinen Wert hat
	Quantity    int64
	Delivered   int64
	Start, Due  time.Time
	Note        string
	Status      string
	Version     int
	Needs       []need
}

func (o *order) open() int64 { return max(o.Quantity-o.Delivered, 0) }

func (o *order) snapshot() map[string]any {
	items := make([]map[string]any, len(o.Needs))
	for i, n := range o.Needs {
		items[i] = map[string]any{"pos": n.Pos, "material": n.Material, "quantity": txn.SQLDecimal(n.Required, 3), "unit": n.Unit}
	}
	return map[string]any{"material": o.Material, "quantity": txn.SQLDecimal(o.Quantity, 3), "unit": o.Unit, "start_date": o.Start.Format(time.DateOnly),
		"due_date": o.Due.Format(time.DateOnly), "note": o.Note, "status": o.Status, "components": items}
}

// loadOrder liest den Auftrag; mit lock bleibt er bis zum Ende des Schritts gesperrt.
func loadOrder(c *txn.Ctx, number string, lock bool) (*order, error) {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE OF o"
	}
	o := &order{Number: strings.TrimSpace(number)}
	if err := txn.Required("order_number", "Fertigungsauftrag", o.Number); err != nil {
		return nil, err
	}
	err := c.Tx.QueryRow(c, `SELECT o.id, m.id, m.number, m.description, o.unit, m.currency, (o.quantity*1000)::bigint, o.start_date, o.due_date, o.note, o.status, o.version
		FROM production_order o JOIN material m ON m.tenant_id = o.tenant_id AND m.id = o.material_id
		WHERE o.tenant_id = $1 AND o.number = $2`+suffix, c.TenantID, o.Number).
		Scan(&o.ID, &o.MaterialID, &o.Material, &o.Description, &o.Unit, &o.Currency, &o.Quantity, &o.Start, &o.Due, &o.Note, &o.Status, &o.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, txn.FieldErrorf("order_number", "%s %s ist nicht vorhanden", flow.ProductionOrder.Text(), o.Number)
	}
	if err != nil {
		return nil, err
	}
	// Eigene Anweisung nach der Sperre: Sie sieht auch Rückmeldungen, auf die gewartet wurde.
	if err := c.Tx.QueryRow(c, `SELECT (coalesce(sum(i.quantity), 0)*1000)::bigint FROM goods_movement g
		JOIN goods_movement_item i ON i.tenant_id = g.tenant_id AND i.movement_id = g.id
		WHERE g.tenant_id = $1 AND g.production_order_id = $2 AND g.kind = 'PRODUCE'`, c.TenantID, o.ID).Scan(&o.Delivered); err != nil {
		return nil, err
	}
	rows, err := c.Tx.Query(c, `SELECT p.id, p.pos, p.material_id, m.number, p.description, p.unit, (p.quantity*1000)::bigint,
			(coalesce((SELECT sum(i.quantity) FROM goods_movement_item i WHERE i.tenant_id = p.tenant_id AND i.component_id = p.id), 0)*1000)::bigint
		FROM production_component p JOIN material m ON m.tenant_id = p.tenant_id AND m.id = p.material_id
		WHERE p.tenant_id = $1 AND p.order_id = $2 ORDER BY p.pos`, c.TenantID, o.ID)
	if err != nil {
		return nil, err
	}
	o.Needs, err = pgx.CollectRows(rows, pgx.RowToStructByPos[need])
	return o, err
}

// needsTable zeigt Bedarf und Verfügbarkeit wie MMBE. saved: Die Reservierung des
// Auftrags selbst zählt nicht gegen ihn. short ist die Zahl der Fehlteile.
func needsTable(c *txn.Ctx, o *order, saved bool) (t txn.Table, short int, err error) {
	t = txn.Table{Name: "components", Title: "Komponenten", Rows: [][]string{}, Columns: []txn.Column{
		charCol("pos", "Pos", 60), charCol("material", "Material", 130), charCol("description", "Bezeichnung", 240), qtyCol("required", "Bedarf"),
		qtyCol("withdrawn", "Entnommen"), charCol("unit", "Einheit", 80), qtyCol("free", "Freier Bestand"), qtyCol("available", "Verfügbar"), qtyCol("missing", "Fehlmenge")}}
	ids := make([]uuid.UUID, len(o.Needs))
	for i, n := range o.Needs {
		ids[i] = n.MaterialID
	}
	levels, err := logistics.Levels(c, ids)
	if err != nil {
		return t, 0, err
	}
	// Mehrere Positionen desselben Materials teilen sich den verfügbaren Bestand.
	left := map[uuid.UUID]int64{}
	for id, l := range levels {
		left[id] = l.Available()
	}
	active := o.Status == open && o.open() > 0
	if saved && active {
		for _, n := range o.Needs {
			left[n.MaterialID] += n.open()
		}
	}
	for _, n := range o.Needs {
		available, missing := max(left[n.MaterialID], 0), int64(0)
		if active {
			if missing = max(n.open()-available, 0); missing > 0 {
				short++
			}
			left[n.MaterialID] -= n.open()
		}
		t.Rows = append(t.Rows, []string{strconv.Itoa(n.Pos), n.Material, n.Description, qty(n.Required), qty(n.Withdrawn), n.Unit,
			qty(levels[n.MaterialID].Free), qty(available), qty(missing)})
	}
	return t, short, nil
}

// --- CO01 ---

type createOrder struct{}

func (p createOrder) Start(*txn.Ctx) (*txn.Screen, error) {
	d := txn.FormatDate(today())
	return p.screen(map[string]string{"start_date": d, "due_date": d}), nil
}

func (createOrder) screen(f map[string]string) *txn.Screen {
	return txn.NewScreen("CO01.1", "Fertigungsauftrag anlegen").Add(
		txn.Field{Name: "material", Label: "Material", Type: txn.Char, Length: 18, Required: true, Help: master.HelpMaterial, Value: f["material"]},
		txn.Field{Name: "quantity", Label: "Auftragsmenge", Type: txn.Dec, Length: 20, Decimals: 3, Required: true, Value: f["quantity"]},
		txn.Field{Name: "start_date", Label: "Starttermin", Type: txn.Date, Length: 10, Required: true, Value: f["start_date"]},
		txn.Field{Name: "due_date", Label: "Endtermin", Type: txn.Date, Length: 10, Required: true, Value: f["due_date"]},
		txn.Field{Name: "note", Label: "Notiz", Type: txn.Text, Length: 1000, Value: f["note"]},
	).Fn(txn.OKSave, "Sichern", "💾", "recommended")
}

func readDates(in txn.Input, o *order) (err error) {
	if o.Start, err = txn.ParseDate("Starttermin", in.Get("start_date")); err != nil {
		return txn.FieldErrorf("start_date", "%s", err)
	}
	if o.Due, err = txn.ParseDate("Endtermin", in.Get("due_date")); err != nil {
		return txn.FieldErrorf("due_date", "%s", err)
	}
	if o.Due.Before(o.Start) {
		return txn.FieldErrorf("due_date", "Der Endtermin liegt vor dem Starttermin")
	}
	in.Fields["start_date"], in.Fields["due_date"] = txn.FormatDate(o.Start), txn.FormatDate(o.Due)
	return nil
}

func (p createOrder) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if in.Get("material") == "" && in.OK != txn.OKSave {
		return p.screen(in.Fields), nil
	}
	o := &order{Status: open, Note: in.Get("note")}
	if err := readDates(in, o); err != nil {
		return nil, err
	}
	b, err := loadBOM(c, in.Get("material"))
	if err != nil {
		return nil, err
	}
	if _, err := master.FindMaterial(c, b.Material); err != nil { // gesperrt?
		return nil, err
	}
	if b.ID == uuid.Nil {
		return nil, txn.FieldErrorf("material", "Material %s hat keine Stückliste", b.Material)
	}
	o.MaterialID, o.Material, o.Description, o.Unit = b.MaterialID, b.Material, b.Description, b.Unit
	if o.Quantity, err = txn.ParseDecimal("Auftragsmenge", in.Get("quantity"), 3); err != nil {
		return nil, txn.FieldErrorf("quantity", "%s", err)
	}
	if o.Quantity == 0 {
		return nil, txn.FieldErrorf("quantity", "Menge muss größer als 0 sein")
	}
	for _, x := range b.Items {
		if o.Start.Before(x.From) || o.Start.After(x.To) {
			continue
		}
		if _, err := master.FindMaterial(c, x.Material); err != nil {
			return nil, err
		}
		q, err := requirement(x.Quantity, b.Base, o.Quantity, x.Scrap)
		if err != nil {
			return nil, err
		}
		o.Needs = append(o.Needs, need{Pos: (len(o.Needs) + 1) * 10, MaterialID: x.MaterialID, Material: x.Material, Description: x.Description, Unit: x.Unit, Required: q})
	}
	if len(o.Needs) == 0 {
		return nil, txn.FieldErrorf("start_date", "Die Stückliste hat zum Starttermin keine gültigen Komponenten")
	}
	t, short, err := needsTable(c, o, false)
	if err != nil {
		return nil, err
	}
	in.Fields["material"], in.Fields["quantity"] = o.Material, qty(o.Quantity)
	if in.OK != txn.OKSave {
		s := p.screen(in.Fields).AddTable(t)
		if short > 0 {
			s.Msg("W", "%d Komponenten sind nicht ausreichend verfügbar", short)
		}
		return s.Msg("I", "Eingaben geprüft, noch nicht gesichert"), nil
	}
	if err := insertOrder(c, o); err != nil {
		return nil, err
	}
	s, err := p.Start(c)
	if err != nil {
		return nil, err
	}
	if short > 0 {
		s.Msg("W", "%d Komponenten sind nicht ausreichend verfügbar", short)
	}
	return s.Msg("S", "%s %s angelegt", flow.ProductionOrder.Text(), o.Number), nil
}

func insertOrder(c *txn.Ctx, o *order) (err error) {
	if o.Number, err = c.NextNumber("PRODUCTION_ORDER", firstOrder); err != nil {
		return err
	}
	if err = c.Tx.QueryRow(c, `INSERT INTO production_order (tenant_id, number, material_id, quantity, unit, start_date, due_date, note, created_by, changed_by)
		VALUES ($1,$2,$3,$4::text::numeric,$5,$6,$7,$8,$9,$9) RETURNING id`, c.TenantID, o.Number, o.MaterialID, txn.SQLDecimal(o.Quantity, 3), o.Unit,
		o.Start, o.Due, o.Note, c.UserID.String()).Scan(&o.ID); err != nil {
		return err
	}
	b := &pgx.Batch{}
	for _, n := range o.Needs {
		b.Queue(`INSERT INTO production_component (tenant_id, order_id, pos, material_id, description, unit, quantity) VALUES ($1,$2,$3,$4,$5,$6,$7::text::numeric)`,
			c.TenantID, o.ID, n.Pos, n.MaterialID, n.Description, n.Unit, txn.SQLDecimal(n.Required, 3))
	}
	if err = c.Tx.SendBatch(c, b).Close(); err != nil {
		return err
	}
	return c.Audit("create", "production_order", o.Number, nil, o.snapshot())
}

// --- CO02, CO03 ---

type orderProgram struct {
	code    string
	display bool
	search  string
	open    *order // nil = Einstieg
	flow    flow.Pane
}

func (p *orderProgram) Start(c *txn.Ctx) (*txn.Screen, error) { return p.entry(c, "") }

func (p *orderProgram) entry(c *txn.Ctx, search string) (*txn.Screen, error) {
	title := "Fertigungsauftrag ändern"
	if p.display {
		title = "Fertigungsauftrag anzeigen"
	}
	return orderList(c, txn.NewScreen(p.code+".1", title), search, false)
}

// orderList ergänzt Auftragsnummer, Suche und Trefferliste.
func orderList(c *txn.Ctx, s *txn.Screen, search string, openOnly bool) (*txn.Screen, error) {
	rows, err := c.Tx.Query(c, `SELECT o.number, m.number, m.description, replace(o.quantity::text, '.', ','), replace(d.quantity::text, '.', ','), o.unit,
			to_char(o.start_date, 'YYYYMMDD'), to_char(o.due_date, 'YYYYMMDD'), o.status
		FROM production_order o JOIN material m ON m.tenant_id = o.tenant_id AND m.id = o.material_id
		CROSS JOIN LATERAL (SELECT coalesce(sum(i.quantity), 0.000) AS quantity FROM goods_movement g
			JOIN goods_movement_item i ON i.tenant_id = g.tenant_id AND i.movement_id = g.id
			WHERE g.tenant_id = o.tenant_id AND g.production_order_id = o.id AND g.kind = 'PRODUCE') d
		WHERE o.tenant_id = $1 AND (o.number ILIKE $2 OR m.number ILIKE $2 OR m.description ILIKE $2) AND (NOT $4 OR o.status = 'OPEN' AND d.quantity < o.quantity)
		ORDER BY o.created_at DESC, o.number DESC LIMIT $3`, c.TenantID, like(search), maxHits+1, openOnly)
	hits, err := textRows(rows, err, 9)
	if err != nil {
		return nil, err
	}
	for _, r := range hits {
		r[8], _ = flow.ProductionState(r[8])
	}
	s.Add(txn.Field{Name: "order_number", Label: string(flow.ProductionOrder), Type: txn.Numc, Length: 20},
		txn.Field{Name: "search", Label: "Suche", Type: txn.Char, Length: 80, Value: search})
	return limited(s, txn.Table{Name: "hits", Title: "Fertigungsaufträge (neueste zuerst)", Pickable: true, Rows: hits, Columns: []txn.Column{
		charCol("number", "Nummer", 120), charCol("material", "Material", 130), charCol("description", "Bezeichnung", 240), qtyCol("quantity", "Auftragsmenge"),
		qtyCol("delivered", "Geliefert"), charCol("unit", "Einheit", 80), {Field: "start_date", Header: "Starttermin", Type: txn.Date, Width: 110},
		{Field: "due_date", Header: "Endtermin", Type: txn.Date, Width: 110}, charCol("status", "Status", 120)}}), nil
}

func orderScreen(c *txn.Ctx, code string, o *order) (*txn.Screen, error) {
	status, _ := flow.ProductionState(o.Status)
	s := txn.NewScreen(code+".2", txn.T("%s %s", flow.ProductionOrder.Text(), o.Number)).WithBack().Add(
		show("order_number", string(flow.ProductionOrder), txn.Char, o.Number), show("status", "Status", txn.Char, status),
		show("material", "Material", txn.Char, o.Material), show("description", "Bezeichnung", txn.Char, o.Description),
		show("quantity", "Auftragsmenge", txn.Dec, qty(o.Quantity)), show("delivered", "Geliefert", txn.Dec, qty(o.Delivered)),
		show("open", "Offen", txn.Dec, qty(o.open())), show("unit", "Einheit", txn.Char, o.Unit),
		txn.Field{Name: "start_date", Label: "Starttermin", Type: txn.Date, Length: 10, Required: true, Value: txn.FormatDate(o.Start)},
		txn.Field{Name: "due_date", Label: "Endtermin", Type: txn.Date, Length: 10, Required: true, Value: txn.FormatDate(o.Due)},
		txn.Field{Name: "note", Label: "Notiz", Type: txn.Text, Length: 1000, Value: o.Note})
	t, short, err := needsTable(c, o, true)
	if err != nil {
		return nil, err
	}
	confirmed, err := confirmations(c, o)
	if err != nil {
		return nil, err
	}
	if short > 0 {
		s.Msg("W", "%d Komponenten sind nicht ausreichend verfügbar", short)
	}
	return s.AddTable(t, confirmed), nil
}

func (p *orderProgram) screen(c *txn.Ctx, o *order) (*txn.Screen, error) {
	s, err := orderScreen(c, p.code, o)
	if err != nil {
		return nil, err
	}
	switch {
	case p.display || o.Status == cancelled:
		s.ReadOnly()
	case o.Status == closed:
		s.ReadOnly().Fn(okReopen, "Wieder öffnen", "↺", "")
	default:
		s.Fn(txn.OKSave, "Sichern", "💾", "recommended").Fn(okClose, "Abschließen", "✓", "").Fn(okCancel, "Stornieren", "✕", "critical")
	}
	return s.Fn(flow.Code, "Belegfluss", "🔗", ""), nil
}

func (p *orderProgram) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if p.flow.Active() {
		s, err := p.flow.Input(c, in)
		if s != nil || err != nil {
			return s, err
		}
		if s, err = p.screen(c, p.open); err == nil {
			p.flow.Close()
		}
		return s, err
	}
	if p.open == nil {
		number, search := in.Get("order_number"), in.Get("search")
		if in.OK == txn.OKPick {
			number = in.PickRow["number"]
		} else if number == "" {
			s, err := p.entry(c, search)
			if err == nil {
				p.search = search
			}
			return s, err
		}
		if !p.display {
			if err := c.Lock("production_order", number); err != nil {
				return nil, err
			}
		}
		o, err := loadOrder(c, number, false)
		if err != nil {
			return nil, err
		}
		s, err := p.screen(c, o)
		if err == nil {
			p.open, p.search = o, search
		}
		return s, err
	}
	switch in.OK {
	case txn.OKBack:
		s, err := p.entry(c, p.search)
		if err == nil {
			c.ReleaseLocks()
			p.open = nil
		}
		return s, err
	case flow.Code:
		return p.flow.Open(c, flow.Ref{Kind: flow.ProductionOrder, Number: p.open.Number})
	}
	if p.display {
		return p.screen(c, p.open)
	}
	next, action, text := *p.open, "update", "%s %s gesichert"
	switch in.OK {
	case txn.OKSave, txn.OKEnter:
		if p.open.Status != open {
			return p.screen(c, p.open)
		}
		next.Note = in.Get("note")
		if err := readDates(in, &next); err != nil {
			return nil, err
		}
		if in.OK == txn.OKEnter {
			return p.screen(c, &next)
		}
	case okClose:
		next.Status, action, text = closed, "close", "%s %s abgeschlossen"
	case okReopen:
		next.Status, action, text = open, "reopen", "%s %s wieder geöffnet"
	case okCancel:
		next.Status, action, text = cancelled, "cancel", "%s %s storniert"
	}
	if err := saveOrder(c, p.open, &next, action); err != nil {
		return nil, err
	}
	o, err := loadOrder(c, next.Number, false)
	if err != nil {
		return nil, err
	}
	s, err := p.screen(c, o)
	if err != nil {
		return nil, err
	}
	p.open = o
	return s.Msg("S", text, flow.ProductionOrder.Text(), o.Number), nil
}

// saveOrder schreibt Termine, Notiz und Status, sofern old noch aktuell ist.
func saveOrder(c *txn.Ctx, old, o *order, action string) error {
	now, err := loadOrder(c, o.Number, true)
	if err != nil {
		return err
	}
	if now.Version != old.Version {
		return txn.Errorf("%s %s wurde inzwischen geändert. Bitte zurückgehen und neu öffnen", flow.ProductionOrder.Text(), o.Number)
	}
	if o.Status == cancelled {
		busy := now.Delivered > 0
		for _, n := range now.Needs {
			busy = busy || n.Withdrawn > 0
		}
		if busy {
			return txn.Errorf("%s %s hat Rückmeldungen. Bitte zuerst diese stornieren oder den Auftrag abschließen", flow.ProductionOrder.Text(), o.Number)
		}
	}
	if _, err := c.Tx.Exec(c, `UPDATE production_order SET start_date = $3, due_date = $4, note = $5, status = $6, version = version + 1, changed_at = now(), changed_by = $7
		WHERE tenant_id = $1 AND id = $2`, c.TenantID, o.ID, o.Start, o.Due, o.Note, o.Status, c.UserID.String()); err != nil {
		return err
	}
	return c.Audit(action, "production_order", o.Number, old.snapshot(), o.snapshot())
}
