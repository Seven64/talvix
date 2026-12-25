package orders

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/finance"
	"github.com/talvix/server/internal/modules/flow"
	"github.com/talvix/server/internal/modules/pricing"
	"github.com/talvix/server/internal/txn"
)

// Retoure und Gutschriftsanforderung sind Kundenaufträge mit Bezug zu einer Faktura.
// Mengen und Werte sind im Auftrag positiv; erst die Rechnungskorrektur ist negativ.

var orderTypes = []txn.Option{{Value: flow.TypeStandard, Text: txn.T("Standard")}, {Value: flow.TypeReturn, Text: txn.T("Retoure")},
	{Value: flow.TypeCredit, Text: txn.T("Gutschriftsanforderung")}}

// returnLine ist eine Position der Faktura mit dem, was noch offen ist. Die Menge zählt je
// Auftragsart, der Wert gemeinsam: Ein Preisnachlass hindert die Rückgabe der Ware nicht,
// zusammen gibt es aber nie mehr als den berechneten Wert zurück.
type returnLine struct {
	ID          uuid.UUID
	Pos         int
	MaterialID  *uuid.UUID
	Material    string
	Description string
	Unit        string
	TaxCode     string
	Billed, Net int64
	Quantity    int64 // schon zurückgegeben bzw. gutgeschrieben
	Value       int64 // schon gutgeschrieben, alle Auftragsarten
}

func (l returnLine) restQuantity() int64 { return max(l.Billed-l.Quantity, 0) }
func (l returnLine) restValue() int64    { return max(l.Net-l.Value, 0) }

type returnBase struct {
	Type        string
	ID          uuid.UUID
	Number      string
	Date        time.Time
	PartnerID   uuid.UUID
	Partner     string
	PartnerName string
	Currency    string
	Lines       []returnLine
	shown       map[int][2]string // zuletzt gezeigte Menge und Wert je Position
}

func loadReturnBase(c *txn.Ctx, orderType, number string) (*returnBase, error) {
	if err := txn.OneOf("order_type", "Auftragsart", orderType, orderTypes); err != nil {
		return nil, err
	}
	if err := txn.Required("base_invoice", "Bezug zur Faktura", number); err != nil {
		return nil, err
	}
	b := &returnBase{Type: orderType, Number: number}
	var cancelled, unusable bool
	err := c.Tx.QueryRow(c, `SELECT v.id, v.document_date, p.id, p.number, p.name, v.currency, v.cancelled, v.credit_note OR v.reversal_of IS NOT NULL
		FROM invoice v JOIN partner p ON p.tenant_id = v.tenant_id AND p.id = v.partner_id
		WHERE v.tenant_id = $1 AND v.kind = 'CUSTOMER' AND v.number = $2`, c.TenantID, number).
		Scan(&b.ID, &b.Date, &b.PartnerID, &b.Partner, &b.PartnerName, &b.Currency, &cancelled, &unusable)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil, txn.FieldErrorf("base_invoice", "Faktura %s ist nicht vorhanden", number)
	case err != nil:
		return nil, err
	case cancelled:
		return nil, txn.FieldErrorf("base_invoice", "Faktura %s ist storniert", number)
	case unusable:
		return nil, txn.FieldErrorf("base_invoice", "Beleg %s ist keine Faktura, sondern eine Korrektur oder ein Storno", number)
	}
	rows, err := c.Tx.Query(c, `SELECT i.id, i.pos, i.material_id, coalesce(m.number, ''), i.description, i.unit, i.tax_code,
			(i.quantity*1000)::bigint, (i.net*100)::bigint, (coalesce(u.quantity, 0)*1000)::bigint, (coalesce(u.value, 0)*100)::bigint
		FROM invoice_item i LEFT JOIN material m ON m.tenant_id = i.tenant_id AND m.id = i.material_id
		LEFT JOIN LATERAL (SELECT sum(x.quantity) FILTER (WHERE x.type = $3) AS quantity, sum(x.value) AS value FROM (`+returnedSQL+`) x) u ON true
		WHERE i.tenant_id = $1 AND i.invoice_id = $2 ORDER BY i.pos`, c.TenantID, b.ID, orderType)
	if err != nil {
		return nil, err
	}
	b.Lines, err = pgx.CollectRows(rows, pgx.RowToStructByPos[returnLine])
	return b, err
}

// returnedSQL sind Menge und Wert wirksamer Retouren und Gutschriften zur Fakturaposition
// i. Eine geschlossene Position zählt nur, soweit sie zurückkam bzw. gutgeschrieben ist.
const returnedSQL = `SELECT o.type, CASE WHEN s.closed THEN d.quantity ELSE s.quantity END AS quantity,
			CASE WHEN s.closed THEN round(s.amount * d.quantity / s.quantity, 2) ELSE s.amount END AS value
		FROM sales_order_item s JOIN sales_order o ON o.tenant_id = s.tenant_id AND o.id = s.order_id AND o.status = 'OPEN'
		CROSS JOIN LATERAL (SELECT CASE o.type
			WHEN 'RETURN' THEN (SELECT coalesce(sum(g.quantity), 0) FROM goods_movement_item g WHERE g.tenant_id = s.tenant_id AND g.sales_item_id = s.id)
			ELSE (SELECT -coalesce(sum(v.quantity), 0) FROM invoice_item v WHERE v.tenant_id = s.tenant_id AND v.sales_item_id = s.id) END AS quantity) d
		WHERE s.tenant_id = i.tenant_id AND s.base_invoice_item_id = i.id`

// lockBase sperrt die Faktura gegen Storno und gleichzeitige Retouren.
func lockBase(c *txn.Ctx, id uuid.UUID) error {
	_, err := c.Tx.Exec(c, `SELECT 1 FROM invoice WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, c.TenantID, id)
	return err
}

// checkReturnLimits prüft nach dem Schreiben alle Retouren und Gutschriften der Faktura
// gemeinsam. Aufruf nach lockBase, sonst bliebe ein gleichzeitiger Vorgang unbemerkt.
func checkReturnLimits(c *txn.Ctx, id uuid.UUID) error {
	var pos int
	err := c.Tx.QueryRow(c, `SELECT i.pos FROM invoice_item i
		CROSS JOIN LATERAL (SELECT coalesce(sum(x.quantity) FILTER (WHERE x.type = 'RETURN'), 0) AS returned,
			coalesce(sum(x.quantity) FILTER (WHERE x.type = 'CREDIT'), 0) AS credited, coalesce(sum(x.value), 0) AS value FROM (`+returnedSQL+`) x) u
		WHERE i.tenant_id = $1 AND i.invoice_id = $2 AND (u.returned > i.quantity OR u.credited > i.quantity OR u.value > i.net)
		ORDER BY i.pos LIMIT 1`, c.TenantID, id).Scan(&pos)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return txn.Errorf("Position %d der Faktura: Retouren und Gutschriften sind zusammen höher als berechnet. Bitte neu öffnen", pos)
}

// --- Anlegen ---

func (p *program) startReturn(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	b, err := loadReturnBase(c, in.Get("order_type"), in.Get("base_invoice"))
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(b.Lines, func(l returnLine) bool { return l.restQuantity() > 0 && (l.restValue() > 0 || l.Net == 0) }) {
		return nil, txn.FieldErrorf("base_invoice", "Faktura %s ist bereits vollständig zurückgegeben oder gutgeschrieben", b.Number)
	}
	rows := map[int][2]string{}
	for _, l := range b.Lines {
		if l.restQuantity() > 0 {
			rows[l.Pos] = [2]string{txn.FormatDecimal(l.restQuantity(), 3), txn.FormatDecimal(l.restValue(), 2)}
		}
	}
	b.shown = rows
	s := p.returnScreen(b, map[string]string{"order_date": txn.FormatDate(today())}, rows)
	p.keep(form{fields: in.Fields, rows: in.Rows["items"]})
	p.ret, p.view = b, viewReturn
	return s, nil
}

func (p *program) returnScreen(b *returnBase, f map[string]string, rows map[int][2]string) *txn.Screen {
	show := func(name, label, typ, value string) txn.Field {
		return txn.Field{Name: name, Label: label, Type: typ, ReadOnly: true, Value: value}
	}
	dec := func(field, header string, decimals int, editable bool) txn.Column {
		col := txn.Column{Field: field, Header: header, Type: txn.Dec, Width: 120, Align: "right", Decimals: decimals, Editable: editable}
		if editable {
			col.Length = 20
		}
		return col
	}
	t := txn.Table{Name: "items", Title: "Positionen der Faktura", Editable: true, FixedRows: true, Rows: [][]string{}, Columns: []txn.Column{
		{Field: "pos", Header: "Pos", Type: txn.Numc, Width: 60}, {Field: "material", Header: "Material", Type: txn.Char, Width: 130},
		{Field: "description", Header: "Bezeichnung", Type: txn.Char, Width: 240},
		dec("billed", "Berechnet", 3, false), dec("rest", "Noch möglich", 3, false), dec("quantity", "Menge", 3, true),
		{Field: "unit", Header: "Einheit", Type: txn.Char, Width: 80},
		dec("rest_value", "Wert noch möglich", 2, false), dec("amount", "Netto", 2, true), {Field: "tax_code", Header: "Steuer", Type: txn.Char, Width: 80},
	}}
	for _, l := range b.Lines {
		if l.restQuantity() == 0 {
			continue
		}
		r := rows[l.Pos]
		t.Rows = append(t.Rows, []string{strconv.Itoa(l.Pos), l.Material, l.Description, txn.FormatDecimal(l.Billed, 3), txn.FormatDecimal(l.restQuantity(), 3),
			r[0], l.Unit, txn.FormatDecimal(l.restValue(), 2), r[1], l.TaxCode})
	}
	return txn.NewScreen("SO.RETURN", txn.T("%s zu Faktura %s", flow.OrderKind(b.Type).Text(), b.Number)).WithBack().Add(
		show("base_invoice", "Faktura", txn.Char, b.Number), show("base_date", "Rechnungsdatum", txn.Date, txn.FormatDate(b.Date)),
		show("partner", "Kunde", txn.Char, b.Partner), show("partner_name", "Name", txn.Char, b.PartnerName), show("currency", "Währung", txn.Char, b.Currency),
		txn.Field{Name: "order_date", Label: "Belegdatum", Type: txn.Date, Length: 10, Required: true, Value: f["order_date"]},
		txn.Field{Name: "reference", Label: "Kundenreferenz", Type: txn.Char, Length: 60, Value: f["reference"]},
		txn.Field{Name: "note", Label: "Notiz", Type: txn.Text, Length: 1000, Value: f["note"]},
		show("total", "Gesamtwert", txn.Dec, f["total"]),
	).AddTable(t).Fn(txn.OKSave, "Sichern", "💾", "recommended")
}

func (p *program) returnInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if in.OK == txn.OKBack {
		p.view, p.ret = viewDocument, nil
		return p.documentScreen(p.form), nil
	}
	save := in.OK == txn.OKSave
	if save {
		if err := lockBase(c, p.ret.ID); err != nil {
			return nil, err
		}
	}
	b, err := loadReturnBase(c, p.ret.Type, p.ret.Number)
	if err != nil {
		return nil, err
	}
	b.shown = p.ret.shown
	d, rows, err := b.evaluate(in)
	if err != nil {
		return nil, err
	}
	if !save {
		b.shown = rows
		p.ret = b
		return p.returnScreen(b, in.Fields, rows).Msg("I", "Eingaben geprüft, noch nicht gesichert"), nil
	}
	if err := p.k.insert(c, d); err != nil {
		return nil, err
	}
	if err := checkReturnLimits(c, b.ID); err != nil {
		return nil, err
	}
	p.form, p.ownCurrency, p.view, p.ret = blankForm(), false, viewDocument, nil
	return p.documentScreen(p.form).Msg("S", "%s %s angelegt, Gesamtwert %s %s", d.kind(p.k).Text(), d.Number, txn.FormatDecimal(d.Total, 2), d.Currency), nil
}

// evaluate prüft die Eingaben gegen das, was von der Faktura noch offen ist.
func (b *returnBase) evaluate(in txn.Input) (*document, map[int][2]string, error) {
	d := &document{Status: open, Type: b.Type, BaseID: &b.ID, Base: b.Number, PartnerID: b.PartnerID, Partner: b.Partner, PartnerName: b.PartnerName,
		Currency: b.Currency, Reference: in.Get("reference"), Note: in.Get("note")}
	if err := txn.Required("order_date", "Belegdatum", in.Get("order_date")); err != nil {
		return nil, nil, err
	}
	var err error
	if d.Date, err = txn.ParseDate("Belegdatum", in.Get("order_date")); err != nil {
		return nil, nil, txn.FieldErrorf("order_date", "%s", err)
	}
	if d.Date.Before(b.Date) {
		return nil, nil, txn.FieldErrorf("order_date", "Belegdatum liegt vor dem Rechnungsdatum der Faktura")
	}
	in.Fields["order_date"] = txn.FormatDate(d.Date)
	rows := map[int][2]string{}
	for _, row := range in.Rows["items"] {
		pos, convErr := strconv.Atoi(row["pos"])
		n := slices.IndexFunc(b.Lines, func(l returnLine) bool { return l.Pos == pos })
		if _, dup := rows[pos]; convErr != nil || n < 0 || dup {
			return nil, nil, txn.Errorf("Position %s ist im Beleg nicht vorhanden oder doppelt", row["pos"])
		}
		l, where := b.Lines[n], txn.T("Position %d", pos)
		q, err := txn.ParseDecimal(txn.T("%s, %s", where, txn.Label("Menge")), row["quantity"], 3)
		if err != nil {
			return nil, nil, err
		}
		if q == 0 {
			rows[pos] = [2]string{}
			continue
		}
		if q > l.restQuantity() {
			return nil, nil, txn.Errorf("%s: Es sind nur noch %s %s möglich", where, txn.FormatDecimal(l.restQuantity(), 3), l.Unit)
		}
		// Ein selbst eingetragener Wert gilt; ein nur vorgeschlagener folgt der Menge.
		value, text, before := finance.Share(l.restValue(), q, l.restQuantity()), strings.TrimSpace(row["amount"]), b.shown[pos]
		if text != "" && (text != before[1] || txn.FormatDecimal(q, 3) == before[0]) {
			if value, err = txn.ParseDecimal(txn.T("%s, %s", where, txn.Label("Netto")), text, 2); err != nil {
				return nil, nil, err
			}
		}
		if value > l.restValue() {
			return nil, nil, txn.Errorf("%s: Es ist nur noch ein Wert von %s möglich", where, txn.FormatDecimal(l.restValue(), 2))
		}
		rows[pos] = [2]string{txn.FormatDecimal(q, 3), txn.FormatDecimal(value, 2)}
		d.Items = append(d.Items, item{Pos: pos, MaterialID: l.MaterialID, Material: l.Material, Description: l.Description, Quantity: q, Unit: l.Unit,
			Price: finance.Share(value, 1000, q), Amount: value, Delivery: d.Date, PriceSource: pricing.Invoice, BaseItemID: &l.ID})
		d.Total += value
	}
	if len(d.Items) == 0 {
		return nil, nil, txn.Errorf("Bitte mindestens eine Menge angeben")
	}
	in.Fields["total"] = txn.FormatDecimal(d.Total, 2)
	return d, rows, nil
}

// --- Ändern ---

// changeReturn ändert Notiz, Referenz und das Schließen von Restmengen. Für andere
// Mengen oder Werte wird der Auftrag storniert und neu angelegt.
func (p *program) changeReturn(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	d := *p.doc
	d.Note, d.Reference, d.Items = in.Get("note"), in.Get("reference"), slices.Clone(p.doc.Items)
	f := d.form()
	for _, row := range in.Rows["items"] {
		n := slices.IndexFunc(d.Items, func(it item) bool { return strconv.Itoa(it.Pos) == row["pos"] })
		if n < 0 {
			return nil, txn.Errorf("Position %s ist im Beleg nicht vorhanden oder doppelt", row["pos"])
		}
		if err := txn.OneOf("", "Rest geschlossen", row["closed"], closedOptions); err != nil {
			return nil, err
		}
		d.Items[n].Closed = row["closed"] == closedYes
		f.rows[n]["closed"] = row["closed"]
	}
	if in.OK != txn.OKSave {
		p.form = f
		return p.documentScreen(f), nil
	}
	// Erst der Auftrag, dann die Faktura: dieselbe Reihenfolge wie in VF01.
	if err := p.k.update(c, p.doc, &d); err != nil {
		return nil, err
	}
	if err := lockBase(c, *d.BaseID); err != nil {
		return nil, err
	}
	if err := checkReturnLimits(c, *d.BaseID); err != nil {
		return nil, err
	}
	return p.saved(c, &result{doc: &d})
}
