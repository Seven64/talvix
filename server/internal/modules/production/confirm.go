package production

import (
	"slices"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/flow"
	"github.com/talvix/server/internal/modules/logistics"
	"github.com/talvix/server/internal/txn"
)

// confirmProgram ist CO11N: Rückmeldung mit Entnahme der Komponenten und Zugang des
// Erzeugnisses. Der Zugang erhält genau den Wert der Entnahme derselben Rückmeldung; das
// Konto „Fertigung in Arbeit" ist danach immer ausgeglichen.
type confirmProgram struct {
	search  string
	order   *order         // nil = Einstieg
	shown   map[int]string // zuletzt gezeigte Entnahme je Position
	yield   string         // dazu gehörende Gutmenge
	reverse string         // Fertigungszugang, dessen Rückmeldung storniert werden soll
	flow    flow.Pane
}

var yesNo = []txn.Option{{Value: "N", Text: txn.T("Nein")}, {Value: "J", Text: txn.T("Ja")}}

// confirmations listet die Rückmeldungen des Auftrags.
func confirmations(c *txn.Ctx, o *order) (txn.Table, error) {
	rows, err := c.Tx.Query(c, `SELECT r.number, to_char(r.posting_date, 'YYYYMMDD'), replace(i.quantity::text, '.', ','), replace(i.value::text, '.', ','), r.currency,
			coalesce(g.number, ''), coalesce(x.number, '')
		FROM production_confirmation p
		JOIN goods_movement r ON r.tenant_id = p.tenant_id AND r.id = p.receipt_id
		JOIN goods_movement_item i ON i.tenant_id = r.tenant_id AND i.movement_id = r.id
		LEFT JOIN goods_movement g ON g.tenant_id = p.tenant_id AND g.id = p.issue_id
		LEFT JOIN goods_movement x ON x.tenant_id = p.tenant_id AND x.reversal_of = r.id
		WHERE p.tenant_id = $1 AND p.order_id = $2 ORDER BY r.seq`, c.TenantID, o.ID)
	list, err := textRows(rows, err, 7)
	return txn.Table{Name: "confirmations", Title: "Rückmeldungen", Rows: list, Columns: []txn.Column{
		charCol("receipt", "Fertigungszugang", 140), {Field: "posting_date", Header: "Buchungsdatum", Type: txn.Date, Width: 120}, qtyCol("quantity", "Gutmenge"),
		{Field: "value", Header: "Wert", Type: txn.Dec, Width: 120, Align: "right", Decimals: 2}, charCol("currency", "Währung", 80),
		charCol("issue", "Komponentenentnahme", 170), charCol("reversed_by", "Storniert durch", 130)}}, err
}

// propose ist die noch fehlende Entnahme, damit nach yield Einheiten anteilig entnommen ist.
func (o *order) propose(yield int64) (map[int]string, error) {
	out := map[int]string{}
	for _, n := range o.Needs {
		total, err := ceilDiv(n.Required, min(o.Delivered+yield, o.Quantity), o.Quantity)
		if err != nil {
			return nil, err
		}
		out[n.Pos] = ""
		if q := total - n.Withdrawn; q > 0 {
			out[n.Pos] = qty(q)
		}
	}
	return out, nil
}

func (p *confirmProgram) Start(c *txn.Ctx) (*txn.Screen, error) { return p.entry(c, "") }

func (p *confirmProgram) entry(c *txn.Ctx, search string) (*txn.Screen, error) {
	return orderList(c, txn.NewScreen("CO11N.1", "Fertigungsauftrag rückmelden"), search, true)
}

func (p *confirmProgram) screen(c *txn.Ctx, o *order, f map[string]string, rows map[int]string) (*txn.Screen, error) {
	ids := make([]uuid.UUID, len(o.Needs))
	for i, n := range o.Needs {
		ids[i] = n.MaterialID
	}
	levels, err := logistics.Levels(c, ids)
	if err != nil {
		return nil, err
	}
	list, err := confirmations(c, o)
	if err != nil {
		return nil, err
	}
	list.Title, list.Pickable = "Rückmeldungen (Doppelklick: stornieren)", true
	s := txn.NewScreen("CO11N.2", txn.T("%s %s rückmelden", flow.ProductionOrder.Text(), o.Number)).WithBack().Add(
		show("order_number", string(flow.ProductionOrder), txn.Char, o.Number), show("material", "Material", txn.Char, o.Material),
		show("description", "Bezeichnung", txn.Char, o.Description), show("quantity", "Auftragsmenge", txn.Dec, qty(o.Quantity)),
		show("delivered", "Geliefert", txn.Dec, qty(o.Delivered)), show("open", "Offen", txn.Dec, qty(o.open())), show("unit", "Einheit", txn.Char, o.Unit))
	if o.Status != open || o.open() == 0 {
		s.Msg("I", "Der Auftrag ist abgeschlossen oder vollständig geliefert. Rückmeldungen lassen sich hier noch stornieren")
		return s.AddTable(list).Fn(flow.Code, "Belegfluss", "🔗", ""), nil
	}
	s.Add(txn.Field{Name: "posting_date", Label: "Buchungsdatum", Type: txn.Date, Length: 10, Required: true, Value: f["posting_date"]},
		txn.Field{Name: "yield", Label: "Gutmenge", Type: txn.Dec, Length: 20, Decimals: 3, Required: true, Value: f["yield"]},
		txn.Field{Name: "reference", Label: "Referenz", Type: txn.Char, Length: 60, Value: f["reference"]},
		txn.Field{Name: "note", Label: "Notiz", Type: txn.Text, Length: 1000, Value: f["note"]},
		txn.Field{Name: "final", Label: "Auftrag danach abschließen", Type: txn.Select, Options: yesNo, Required: true, Value: f["final"]})
	t := txn.Table{Name: "components", Title: "Entnahme der Komponenten", Editable: true, FixedRows: true, Rows: [][]string{}, Columns: []txn.Column{
		charCol("pos", "Pos", 60), charCol("material", "Material", 130), charCol("description", "Bezeichnung", 240), qtyCol("required", "Bedarf"),
		qtyCol("withdrawn", "Entnommen"), editQty("quantity", "Entnahme"), charCol("unit", "Einheit", 80), qtyCol("free", "Freier Bestand")}}
	for _, n := range o.Needs {
		t.Rows = append(t.Rows, []string{strconv.Itoa(n.Pos), n.Material, n.Description, qty(n.Required), qty(n.Withdrawn), rows[n.Pos], n.Unit, qty(levels[n.MaterialID].Free)})
	}
	return s.AddTable(t, list).Fn(txn.OKSave, "Buchen", "💾", "recommended").Fn(flow.Code, "Belegfluss", "🔗", ""), nil
}

// start zeigt den Auftrag mit frischem Vorschlag und übernimmt ihn in den Zustand.
func (p *confirmProgram) start(c *txn.Ctx, number string) (*txn.Screen, error) {
	o, err := loadOrder(c, number, false)
	if err != nil {
		return nil, err
	}
	rows, err := o.propose(o.open())
	if err != nil {
		return nil, err
	}
	yield := qty(o.open())
	s, err := p.screen(c, o, map[string]string{"posting_date": txn.FormatDate(today()), "yield": yield, "final": "N"}, rows)
	if err == nil {
		p.order, p.shown, p.yield, p.reverse = o, rows, yield, ""
	}
	return s, err
}

func (p *confirmProgram) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if p.flow.Active() {
		s, err := p.flow.Input(c, in)
		if s != nil || err != nil {
			return s, err
		}
		if s, err = p.start(c, p.order.Number); err == nil {
			p.flow.Close()
		}
		return s, err
	}
	switch {
	case p.order == nil:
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
		s, err := p.start(c, number)
		if err == nil {
			p.search = search
		}
		return s, err
	case p.reverse != "":
		return p.reverseInput(c, in)
	case in.OK == txn.OKBack:
		s, err := p.entry(c, p.search)
		if err == nil {
			p.order = nil
		}
		return s, err
	case in.OK == flow.Code:
		return p.flow.Open(c, flow.Ref{Kind: flow.ProductionOrder, Number: p.order.Number})
	case in.OK == txn.OKPick:
		if in.PickTable != "confirmations" {
			return nil, txn.Errorf("Zeile nicht gefunden")
		}
		if by := in.PickRow["reversed_by"]; by != "" {
			return nil, txn.Errorf("Die Rückmeldung wurde bereits durch %s storniert", by)
		}
		p.reverse = in.PickRow["receipt"]
		return p.reverseScreen(txn.FormatDate(today())), nil
	case p.order.Status != open || p.order.open() == 0:
		return p.start(c, p.order.Number)
	}
	return p.confirmInput(c, in)
}

func (p *confirmProgram) confirmInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	date, err := txn.ParseDate("Buchungsdatum", in.Get("posting_date"))
	if err != nil {
		return nil, txn.FieldErrorf("posting_date", "%s", err)
	}
	if date.After(today()) {
		return nil, txn.FieldErrorf("posting_date", "Buchungsdatum darf nicht in der Zukunft liegen")
	}
	if err := txn.OneOf("final", "Auftrag danach abschließen", in.Get("final"), yesNo); err != nil {
		return nil, err
	}
	yield, err := txn.ParseDecimal("Gutmenge", in.Get("yield"), 3)
	if err != nil {
		return nil, txn.FieldErrorf("yield", "%s", err)
	}
	o := p.order
	if in.OK == txn.OKSave {
		if o, err = loadOrder(c, o.Number, true); err != nil {
			return nil, err
		}
		if o.Status != open || o.Version != p.order.Version || o.Delivered != p.order.Delivered || !slices.Equal(o.Needs, p.order.Needs) {
			return nil, txn.Errorf("%s %s wurde inzwischen geändert. Bitte zurückgehen und neu öffnen", flow.ProductionOrder.Text(), o.Number)
		}
	}
	switch {
	case yield == 0:
		return nil, txn.FieldErrorf("yield", "Menge muss größer als 0 sein")
	case yield > o.open():
		return nil, txn.FieldErrorf("yield", "Gutmenge %s ist höher als die offene Menge %s", qty(yield), qty(o.open()))
	}
	proposal, err := o.propose(yield)
	if err != nil {
		return nil, err
	}
	entered := map[int]string{}
	for _, r := range in.Rows["components"] {
		pos, err := strconv.Atoi(r["pos"])
		if _, dup := entered[pos]; err != nil || dup || !slices.ContainsFunc(o.Needs, func(n need) bool { return n.Pos == pos }) {
			return nil, txn.Errorf("Zeile nicht gefunden")
		}
		entered[pos] = r["quantity"]
	}
	rows, lines := map[int]string{}, []logistics.MovementLine{}
	renew := qty(yield) != p.yield
	for i := range o.Needs {
		n := &o.Needs[i]
		text := entered[n.Pos]
		if renew && text == p.shown[n.Pos] { // unveränderter Vorschlag folgt der Gutmenge
			text = proposal[n.Pos]
		}
		q, err := txn.ParseDecimal(txn.T("%s, %s", txn.T("Position %d", n.Pos), txn.Label("Entnahme")), text, 3)
		if err != nil {
			return nil, err
		}
		if q == 0 {
			rows[n.Pos] = ""
			continue
		}
		rows[n.Pos] = qty(q)
		id := n.ID
		lines = append(lines, logistics.MovementLine{Material: n.MaterialID, Description: n.Description, Unit: n.Unit, Component: &id, Quantity: q})
	}
	in.Fields["yield"] = qty(yield)
	if in.OK != txn.OKSave {
		s, err := p.screen(c, o, in.Fields, rows)
		if err != nil {
			return nil, err
		}
		p.shown, p.yield = rows, qty(yield)
		if len(lines) == 0 {
			s.Msg("W", "Ohne Entnahme geht das Erzeugnis mit Wert 0 zu")
		}
		return s.Msg("I", "Eingaben geprüft, noch nicht gebucht"), nil
	}

	ids := []uuid.UUID{o.MaterialID}
	for _, l := range lines {
		ids = append(ids, l.Material)
	}
	if err := logistics.LockStock(c, ids, o.Currency); err != nil {
		return nil, err
	}
	receipt := logistics.Movement{Kind: flow.ProductReceipt, Date: date, Reference: in.Get("reference"), Note: in.Get("note"), Currency: o.Currency,
		OrderID: &o.ID, Order: o.Number, Lines: []logistics.MovementLine{{Material: o.MaterialID, Description: o.Description, Unit: o.Unit, Quantity: yield}}}
	var issueID *uuid.UUID
	if len(lines) > 0 {
		issue := receipt
		issue.Kind, issue.Currency, issue.Lines = flow.ComponentIssue, "", lines
		if err := logistics.PostMovement(c, &issue); err != nil {
			return nil, err
		}
		issueID, receipt.Currency, receipt.Lines[0].Value = &issue.ID, issue.Currency, issue.Value
	}
	if err := logistics.PostMovement(c, &receipt); err != nil {
		return nil, err
	}
	if _, err := c.Tx.Exec(c, `INSERT INTO production_confirmation (tenant_id, order_id, issue_id, receipt_id, created_by) VALUES ($1,$2,$3,$4,$5)`,
		c.TenantID, o.ID, issueID, receipt.ID, c.UserID.String()); err != nil {
		return nil, err
	}
	if in.Get("final") == "J" {
		next := *o
		next.Status = closed
		if err := saveOrder(c, o, &next, "close"); err != nil {
			return nil, err
		}
	}
	s, err := p.start(c, o.Number)
	if err != nil {
		return nil, err
	}
	return s.Msg("S", "%s %s gebucht: %s %s zum Wert %s %s", flow.ProductReceipt.Text(), receipt.Number, qty(yield), o.Unit, txn.FormatDecimal(receipt.Value, 2), receipt.Currency), nil
}

func (p *confirmProgram) reverseScreen(date string) *txn.Screen {
	return txn.NewScreen("CO11N.3", txn.T("%s %s stornieren", flow.ProductReceipt.Text(), p.reverse)).WithBack().Add(
		show("order_number", string(flow.ProductionOrder), txn.Char, p.order.Number), show("receipt", string(flow.ProductReceipt), txn.Char, p.reverse),
		txn.Field{Name: "reversal_date", Label: "Stornodatum", Type: txn.Date, Length: 10, Required: true, Value: date},
	).Fn(txn.OKSave, "Stornieren", "✕", "critical").Msg("W", "Das Storno nimmt den Zugang zurück und bucht die Komponenten wieder ein")
}

func (p *confirmProgram) reverseInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if in.OK == txn.OKBack {
		return p.start(c, p.order.Number)
	}
	date, err := txn.ParseDate("Stornodatum", in.Get("reversal_date"))
	if err != nil {
		return nil, txn.FieldErrorf("reversal_date", "%s", err)
	}
	if date.After(today()) {
		return nil, txn.FieldErrorf("reversal_date", "Stornodatum darf nicht in der Zukunft liegen")
	}
	if in.OK != txn.OKSave {
		return p.reverseScreen(txn.FormatDate(date)), nil
	}
	o, err := loadOrder(c, p.order.Number, true)
	if err != nil {
		return nil, err
	}
	if o.Status != open {
		return nil, txn.Errorf("%s %s ist abgeschlossen. Bitte zuerst in CO02 wieder öffnen", flow.ProductionOrder.Text(), o.Number)
	}
	var receipt uuid.UUID
	var issue *uuid.UUID
	if err := c.Tx.QueryRow(c, `SELECT p.receipt_id, p.issue_id FROM production_confirmation p JOIN goods_movement g ON g.tenant_id = p.tenant_id AND g.id = p.receipt_id
		WHERE p.tenant_id = $1 AND p.order_id = $2 AND g.number = $3`, c.TenantID, o.ID, p.reverse).Scan(&receipt, &issue); err != nil {
		return nil, err
	}
	rows, err := c.Tx.Query(c, `SELECT DISTINCT material_id FROM goods_movement_item WHERE tenant_id = $1 AND (movement_id = $2 OR movement_id = $3)`, c.TenantID, receipt, issue)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, err
	}
	if err := logistics.LockStock(c, ids, o.Currency); err != nil {
		return nil, err
	}
	r, err := logistics.ReverseMovement(c, receipt, date)
	if err != nil {
		return nil, err
	}
	if issue != nil {
		if _, err := logistics.ReverseMovement(c, *issue, date); err != nil {
			return nil, err
		}
	}
	number := p.reverse
	s, err := p.start(c, o.Number)
	if err != nil {
		return nil, err
	}
	return s.Msg("S", "%s %s wurde durch %s storniert", flow.ProductReceipt.Text(), number, r.Number), nil
}
