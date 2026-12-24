package orders

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/talvix/server/internal/modules/flow"
	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
)

const (
	okPartner   = "PARTNER_NEW"
	okCancel    = "STORNO"
	okCancelYes = "STORNO_OK"

	blankRows        = 5
	maxRows          = 500 // Obergrenze der Laufzeit je Tabelle
	currencySwitched = "Währung wurde laut Partnerstammdaten auf %s umgestellt, Preise wurden nicht umgerechnet"

	maxTotal = 99_999_999_999_999 // Cent, wie txn.Amount; passt sicher in numeric(17,2)
)

type view int

const (
	viewEntry view = iota
	viewDocument
	viewPartner
	viewCancel
)

// form sind die Eingaben der Belegmaske als Text.
type form struct {
	fields map[string]string
	rows   []map[string]string
}

type program struct {
	k      *kind
	mode   mode
	view   view
	search string
	doc    *document // geladener Beleg (Ändern, Anzeigen)
	form   form
	// ownCurrency: Der Benutzer hat die Währung selbst gewählt; der Partner
	// überschreibt sie dann nicht mehr.
	ownCurrency bool
	flow        flow.Pane
}

func today() time.Time {
	y, m, d := time.Now().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func blankForm() form {
	return form{fields: map[string]string{"order_date": txn.FormatDate(today())}}
}

func (d *document) form() form {
	f := form{fields: map[string]string{"partner": d.Partner, "partner_name": d.PartnerName, "order_date": txn.FormatDate(d.Date),
		"currency": d.Currency, "note": d.Note, "reference": d.Reference, "total": txn.FormatDecimal(d.Total, 2)}}
	for _, it := range d.Items {
		f.rows = append(f.rows, map[string]string{"pos": strconv.Itoa(it.Pos), "material": it.Material, "description": it.Description,
			"quantity": txn.FormatDecimal(it.Quantity, 3), "unit": it.Unit, "price": txn.FormatDecimal(it.Price, 2),
			"amount": txn.FormatDecimal(it.Amount, 2), "delivery_date": txn.FormatDate(it.Delivery)})
	}
	return f
}

func (p *program) Start(c *txn.Ctx) (*txn.Screen, error) {
	if p.mode == create {
		p.view, p.form = viewDocument, blankForm()
		return p.documentScreen(p.form), nil
	}
	return p.entryScreen(c, "")
}

func (p *program) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if p.flow.Active() {
		s, err := p.flow.Input(c, in)
		if s != nil || err != nil {
			return s, err
		}
		p.flow.Close()
		return p.documentScreen(p.form), nil
	}
	switch p.view {
	case viewEntry:
		return p.entryInput(c, in)
	case viewPartner:
		return p.partnerInput(c, in)
	case viewCancel:
		return p.cancelInput(c, in)
	}
	return p.documentInput(c, in)
}

// --- Einstieg ---

// title ist der Titel ohne Belegnummer, etwa „Bestellung ändern".
func (p *program) title() string {
	return p.k.name + " " + [...]string{"anlegen", "ändern", "anzeigen"}[p.mode]
}

func (p *program) documentTitle() string {
	name := txn.Label(p.k.name)
	switch p.mode {
	case create:
		return p.title()
	case change:
		return txn.T("%s %s ändern", name, p.doc.Number)
	}
	return txn.T("%s %s anzeigen", name, p.doc.Number)
}

func (p *program) entryScreen(c *txn.Ctx, search string) (*txn.Screen, error) {
	rows, more, err := p.k.search(c, search)
	if err != nil {
		return nil, err
	}
	s := txn.NewScreen(p.k.screen+".ENTRY", p.title()).Add(
		txn.Field{Name: "number", Label: p.k.name, Type: txn.Numc, Length: 20},
		txn.Field{Name: "search", Label: "Suche (Nummer, " + p.k.partnerName + ")", Type: txn.Char, Length: 80, Value: search},
	).AddTable(txn.Table{Name: "hits", Title: "Treffer (neueste zuerst)", Pickable: true, Rows: rows, Columns: []txn.Column{
		{Field: "number", Header: "Nummer", Type: txn.Char, Width: 110},
		{Field: "order_date", Header: "Belegdatum", Type: txn.Date, Width: 100},
		{Field: "partner", Header: p.k.partnerName, Type: txn.Char, Width: 100},
		{Field: "partner_name", Header: "Name", Type: txn.Char, Width: 240},
		{Field: "total", Header: "Gesamtwert", Type: txn.Dec, Width: 130, Align: "right"},
		{Field: "currency", Header: "Währung", Type: txn.Char, Width: 80},
		{Field: "status", Header: "Status", Type: txn.Char, Width: 90},
	}})
	if more {
		s.Msg("I", "Nur die neuesten %d Treffer werden gezeigt. Bitte Suche eingrenzen", maxHits)
	}
	if len(rows) == 0 && search != "" {
		s.Msg("I", "Keine Treffer")
	}
	return s, nil
}

func (p *program) entryInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	number, search := in.Get("number"), in.Get("search")
	if in.OK == txn.OKPick {
		number = in.PickRow["number"]
	}
	if number == "" {
		s, err := p.entryScreen(c, search)
		if err == nil {
			p.search = search
		}
		return s, err
	}
	doc, err := p.k.load(c, number)
	if err != nil {
		return nil, err
	}
	if p.mode == change && doc.Status == open {
		if err := c.Lock(p.k.table, doc.Number); err != nil {
			return nil, err
		}
		// Erst der Stand nach dem Sperren ist verlässlich.
		if doc, err = p.k.load(c, number); err != nil {
			return nil, err
		}
	}
	p.show(doc)
	p.search = search
	s := p.documentScreen(p.form)
	if p.mode == change && doc.Status != open {
		s.Msg("I", "%s %s ist storniert und kann nur angezeigt werden", txn.Label(p.k.name), doc.Number)
	}
	return s, nil
}

func (p *program) show(d *document) { p.doc, p.form, p.view = d, d.form(), viewDocument }

// --- Beleg ---

func (p *program) readOnly() bool {
	return p.mode == display || (p.mode == change && p.doc.Status != open)
}

func (p *program) documentScreen(f form) *txn.Screen {
	field := func(name, label, typ string, length int) txn.Field {
		return txn.Field{Name: name, Label: label, Type: typ, Length: length, Value: f.fields[name]}
	}
	s := txn.NewScreen(p.k.screen+".DOC", p.documentTitle())
	if p.mode != create {
		s.WithBack().Add(
			txn.Field{Name: "number", Label: p.k.name, Type: txn.Char, ReadOnly: true, Value: p.doc.Number},
			txn.Field{Name: "status", Label: "Status", Type: txn.Char, ReadOnly: true, Value: statusText(p.doc.Status)})
	}
	partner := field("partner", p.k.partnerName, txn.Char, 20)
	if p.mode == create {
		partner.Required, partner.Help = true, p.k.help
	} else {
		partner.ReadOnly = true
	}
	name := field("partner_name", "Name", txn.Char, 0)
	name.ReadOnly = true
	date := field("order_date", "Belegdatum", txn.Date, 10)
	date.Required = true
	currency := field("currency", "Währung", txn.Select, 3)
	currency.Required, currency.Options = true, txn.Currencies
	s.Add(partner, name, date, currency)
	if p.k.refCol != "" {
		s.Add(field("reference", "Kundenreferenz", txn.Char, 60))
	}
	total := field("total", "Gesamtwert", txn.Dec, 0)
	total.ReadOnly = true
	s.Add(field("note", "Notiz", txn.Text, 1000), total)

	t := txn.Table{Name: "items", Title: "Positionen", Editable: true, Rows: [][]string{}, Columns: []txn.Column{
		{Field: "pos", Header: "Pos", Type: txn.Numc, Width: 60},
		{Field: "material", Header: "Material", Type: txn.Char, Width: 130, Editable: true, Length: 40, Help: master.HelpMaterial},
		{Field: "description", Header: "Bezeichnung", Type: txn.Char, Width: 260, Editable: true, Length: 200},
		{Field: "quantity", Header: "Menge", Type: txn.Dec, Width: 100, Align: "right", Editable: true, Length: 20, Decimals: 3},
		{Field: "unit", Header: "Einheit", Type: txn.Select, Width: 110, Editable: true, Options: txn.Units},
		{Field: "price", Header: "Preis", Type: txn.Dec, Width: 110, Align: "right", Editable: true, Length: 20, Decimals: 2},
		{Field: "amount", Header: "Wert", Type: txn.Dec, Width: 120, Align: "right"},
		{Field: "delivery_date", Header: "Lieferdatum", Type: txn.Date, Width: 110, Editable: true, Length: 10},
	}}
	for _, r := range f.rows {
		cells := make([]string, len(t.Columns))
		for i, col := range t.Columns {
			cells[i] = r[col.Field]
		}
		t.Rows = append(t.Rows, cells)
	}
	if p.mode == create {
		for n := 0; n < blankRows && len(t.Rows) < maxRows; n++ {
			t.Rows = append(t.Rows, make([]string, len(t.Columns)))
		}
	}
	s.AddTable(t)

	switch {
	case p.mode == create:
		s.Fn(txn.OKSave, "Sichern", "💾", "recommended").Fn(okPartner, p.k.partnerName+" anlegen", "➕", "")
	case p.readOnly():
		s.ReadOnly().Fn(flow.Code, "Belegfluss", "🔗", "")
	default:
		s.Fn(txn.OKSave, "Sichern", "💾", "recommended").Fn(okCancel, "Stornieren", "🗑", "critical")
	}
	return s
}

func (p *program) documentInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if in.OK == txn.OKBack {
		s, err := p.entryScreen(c, p.search)
		if err != nil {
			return nil, err
		}
		c.ReleaseLocks()
		p.view, p.doc, p.form = viewEntry, nil, form{}
		return s, nil
	}
	if p.readOnly() {
		if in.OK == flow.Code {
			return p.flow.Open(c, flow.Ref{Kind: p.k.flow, Number: p.doc.Number})
		}
		return p.documentScreen(p.form), nil
	}
	entered := form{fields: in.Fields, rows: in.Rows["items"]}
	switch in.OK {
	case okPartner:
		p.keep(entered)
		p.view = viewPartner
		return master.PartnerForm(p.k.role), nil
	case okCancel:
		p.keep(entered)
		p.view = viewCancel
		return p.cancelScreen(), nil
	}
	save := in.OK == txn.OKSave
	r, err := p.evaluate(c, entered, save)
	if err != nil {
		return nil, err
	}
	if save && r.repriced {
		save = false
		r.warn("Noch nicht gesichert: bitte Preise prüfen und erneut sichern")
	}
	if !save {
		p.form, p.ownCurrency = r.form, r.ownCurrency
		return r.addMessages(p.documentScreen(p.form)), nil
	}
	if p.mode == create {
		if err := p.k.insert(c, r.doc); err != nil {
			return nil, err
		}
		p.form, p.ownCurrency = blankForm(), false
		s := p.documentScreen(p.form).Msg("S", "%s %s angelegt, Gesamtwert %s %s", txn.Label(p.k.name), r.doc.Number,
			txn.FormatDecimal(r.doc.Total, 2), r.doc.Currency)
		return r.addMessages(s), nil
	}
	if err := p.k.update(c, p.doc, r.doc); err != nil {
		return nil, err
	}
	doc, err := p.k.load(c, p.doc.Number)
	if err != nil {
		return nil, err
	}
	p.show(doc)
	return r.addMessages(p.documentScreen(p.form).Msg("S", "%s %s gesichert", txn.Label(p.k.name), doc.Number)), nil
}

// keep merkt sich ungeprüfte Eingaben, während eine andere Maske offen ist.
// Berechnete Werte entfallen; die nächste Prüfung ermittelt sie neu.
func (p *program) keep(f form) {
	if cur := f.fields["currency"]; cur != p.form.fields["currency"] {
		p.ownCurrency = cur != ""
	}
	if strings.TrimSpace(f.fields["partner"]) != p.form.fields["partner"] {
		f.fields["partner_name"] = ""
	}
	f.fields["total"] = ""
	for _, r := range f.rows {
		r["amount"] = ""
	}
	p.form = f
}

// --- Partner anlegen ---

func (p *program) partnerInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	switch in.OK {
	case txn.OKBack:
		p.view = viewDocument
		return p.documentScreen(p.form), nil
	case txn.OKSave:
		partner, err := master.CreatePartner(c, p.k.role, in)
		if err != nil {
			return nil, err
		}
		f := p.form.fields
		f["partner"], f["partner_name"] = partner.Number, partner.Name
		before := f["currency"]
		if !p.ownCurrency {
			f["currency"] = partner.Currency
		}
		p.view = viewDocument
		s := p.documentScreen(p.form).Msg("S", "%s %s angelegt", txn.Label(p.k.partnerName), partner.Number)
		if before != "" && before != f["currency"] && hasPrice(p.form.rows) {
			s.Msg("W", currencySwitched, f["currency"])
		}
		return s, nil
	}
	s := master.PartnerForm(p.k.role)
	for i, f := range s.Fields {
		s.Fields[i].Value = in.Fields[f.Name]
	}
	return s, nil
}

// --- Stornieren ---

func (p *program) cancelScreen() *txn.Screen {
	return txn.NewScreen(p.k.screen+".CANCEL", txn.T("%s %s stornieren", txn.Label(p.k.name), p.doc.Number)).WithBack().Add(
		txn.Field{Name: "number", Label: p.k.name, Type: txn.Char, ReadOnly: true, Value: p.doc.Number},
		txn.Field{Name: "partner_name", Label: p.k.partnerName, Type: txn.Char, ReadOnly: true, Value: p.doc.PartnerName},
		txn.Field{Name: "total", Label: "Gesamtwert", Type: txn.Dec, ReadOnly: true, Value: txn.FormatDecimal(p.doc.Total, 2)},
		txn.Field{Name: "currency", Label: "Währung", Type: txn.Char, ReadOnly: true, Value: p.doc.Currency},
	).Fn(okCancelYes, "Storno bestätigen", "🗑", "critical").
		Msg("W", "%s %s wirklich stornieren? Das lässt sich nicht rückgängig machen; ungesicherte Änderungen verfallen", txn.Label(p.k.name), p.doc.Number)
}

func (p *program) cancelInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	switch in.OK {
	case txn.OKBack:
		p.view = viewDocument
		return p.documentScreen(p.form), nil
	case okCancelYes:
		if err := p.k.cancel(c, p.doc); err != nil {
			return nil, err
		}
		doc, err := p.k.load(c, p.doc.Number)
		if err != nil {
			return nil, err
		}
		c.ReleaseLocks()
		p.show(doc)
		return p.documentScreen(p.form).Msg("S", "%s %s storniert", txn.Label(p.k.name), doc.Number), nil
	}
	return p.cancelScreen(), nil
}

// --- Prüfen und Ergänzen ---

type result struct {
	doc         *document // nur bei strenger Prüfung vollständig
	form        form
	ownCurrency bool
	repriced    bool     // Währung automatisch umgestellt, obwohl schon Preise erfasst sind
	warnings    []string // Marken, siehe txn.T
}

func (r *result) warn(format string, args ...any) {
	r.warnings = append(r.warnings, txn.T(format, args...))
}

func (r *result) addMessages(s *txn.Screen) *txn.Screen {
	for _, w := range r.warnings {
		s.Msg("W", "%s", w)
	}
	return s
}

// evaluate prüft und ergänzt die Eingaben ohne zu speichern. strict verlangt
// zusätzlich alle Pflichtangaben. Der Zustand des Programms bleibt unberührt.
func (p *program) evaluate(c *txn.Ctx, f form, strict bool) (*result, error) {
	h := f.fields
	d := &document{Status: open, Note: strings.TrimSpace(h["note"]), Reference: strings.TrimSpace(h["reference"])}
	r := &result{doc: d, form: f, ownCurrency: p.ownCurrency}

	d.Currency = h["currency"]
	if p.mode == create {
		shown := p.form.fields["currency"]
		if d.Currency != shown {
			r.ownCurrency = d.Currency != ""
		}
		h["partner_name"] = ""
		if strict || strings.TrimSpace(h["partner"]) != "" {
			partner, err := master.FindPartner(c, "partner", p.k.role, h["partner"])
			if err != nil {
				return nil, err
			}
			d.PartnerID, d.Partner, d.PartnerName = partner.ID, partner.Number, partner.Name
			if !r.ownCurrency {
				d.Currency = partner.Currency
				if shown != "" && shown != d.Currency && hasPrice(f.rows) {
					r.repriced = true
					r.warn(currencySwitched, d.Currency)
				}
			}
		}
	} else {
		d.ID, d.Number, d.PartnerID, d.Partner, d.PartnerName = p.doc.ID, p.doc.Number, p.doc.PartnerID, p.doc.Partner, p.doc.PartnerName
		if d.Currency != "" && d.Currency != p.doc.Currency {
			r.warn("Währung wurde von %s auf %s geändert, Preise wurden nicht umgerechnet", p.doc.Currency, d.Currency)
		}
	}
	if strict || d.Currency != "" {
		if err := txn.OneOf("currency", "Währung", d.Currency, txn.Currencies); err != nil {
			return nil, err
		}
	}

	d.Date = today()
	if strings.TrimSpace(h["order_date"]) == "" {
		if strict {
			return nil, txn.Required("order_date", "Belegdatum", "")
		}
	} else {
		var err error
		if d.Date, err = txn.ParseDate("Belegdatum", h["order_date"]); err != nil {
			return nil, txn.FieldErrorf("order_date", "%s", err)
		}
	}

	if strict && len(f.rows) == 0 {
		return nil, txn.Errorf("Bitte mindestens eine Position erfassen")
	}
	stored, next := map[int]item{}, 10
	if p.mode != create {
		for _, it := range p.doc.Items {
			stored[it.Pos] = it
			next = max(next, (it.Pos/10+1)*10)
		}
	}
	for _, row := range f.rows {
		it, err := p.evaluateRow(c, r, row, stored, strict)
		var ue *txn.UserError
		if errors.As(err, &ue) {
			return nil, txn.Errorf("%s: %s", rowLabel(row), ue.Text)
		}
		if err != nil {
			return nil, err
		}
		if it.Pos == 0 {
			it.Pos = next
			next += 10
			if p.mode == create {
				row["pos"] = strconv.Itoa(it.Pos)
			}
		}
		if d.Total += it.Amount; d.Total > maxTotal {
			return nil, txn.Errorf("Gesamtwert ist zu groß")
		}
		d.Items = append(d.Items, it)
	}
	h["partner"], h["partner_name"], h["currency"] = d.Partner, d.PartnerName, d.Currency
	h["order_date"], h["total"] = txn.FormatDate(d.Date), txn.FormatDecimal(d.Total, 2)
	return r, nil
}

func hasPrice(rows []map[string]string) bool {
	for _, r := range rows {
		if r["price"] != "" {
			return true
		}
	}
	return false
}

func rowLabel(row map[string]string) string {
	for _, key := range []string{"material", "description"} {
		if row[key] != "" {
			return txn.T("Zeile %s (%s)", row[txn.RowNo], row[key])
		}
	}
	return txn.T("Zeile %s", row[txn.RowNo])
}

// evaluateRow prüft eine Position und schreibt die ergänzten Werte nach row.
// Übernommene Positionen werden aus stored entfernt, damit keine doppelt zählt.
func (p *program) evaluateRow(c *txn.Ctx, r *result, row map[string]string, stored map[int]item, strict bool) (it item, err error) {
	var old item
	if p.mode != create && row["pos"] != "" {
		pos, err := strconv.Atoi(row["pos"])
		found := false
		if old, found = stored[pos]; err != nil || !found {
			return it, txn.Errorf("Position %s ist im Beleg nicht vorhanden oder doppelt", row["pos"])
		}
		delete(stored, pos)
		it.Pos = pos
	}

	priceHint := ""
	if row["material"] != "" {
		m, err := master.FindMaterial(c, row["material"])
		// Bestehende Positionen bleiben änderbar, auch wenn ihr Material
		// inzwischen gesperrt ist. FindMaterial liefert dann trotzdem die Daten.
		if err != nil && (m.ID == uuid.Nil || old.MaterialID == nil || *old.MaterialID != m.ID) {
			return it, err
		}
		it.MaterialID, it.Material = &m.ID, m.Number
		row["material"] = m.Number
		if row["description"] == "" {
			row["description"] = m.Description
		}
		if row["unit"] == "" {
			row["unit"] = m.Unit
		}
		if row["price"] == "" && r.doc.Currency != "" {
			if m.Currency == r.doc.Currency {
				row["price"] = txn.FormatDecimal(m.Price, 2)
			} else {
				priceHint = txn.T("Materialpreis ist in %s, der Beleg in %s. Bitte Preis eintragen", m.Currency, r.doc.Currency)
			}
		}
	}

	it.Description, it.Unit = row["description"], row["unit"]
	if strict {
		for _, f := range [][2]string{{"description", "Bezeichnung"}, {"quantity", "Menge"}, {"unit", "Einheit"}} {
			if err := txn.Required("", f[1], row[f[0]]); err != nil {
				return it, err
			}
		}
	}
	if it.Unit != "" {
		if err := txn.OneOf("", "Einheit", it.Unit, txn.Units); err != nil {
			return it, err
		}
	}
	if row["quantity"] != "" {
		if it.Quantity, err = txn.ParseDecimal("Menge", row["quantity"], 3); err != nil {
			return it, err
		}
		if it.Quantity == 0 {
			return it, txn.Errorf("Menge muss größer als 0 sein")
		}
		row["quantity"] = txn.FormatDecimal(it.Quantity, 3)
	}
	if priceHint != "" {
		if strict {
			return it, txn.Errorf("%s", priceHint)
		}
		r.warn("%s: %s", it.Material, priceHint)
	}
	if row["price"] != "" {
		if it.Price, err = txn.ParseDecimal("Preis", row["price"], 2); err != nil {
			return it, err
		}
		row["price"] = txn.FormatDecimal(it.Price, 2)
	}
	if it.Amount, err = txn.Amount(it.Quantity, it.Price); err != nil {
		return it, err
	}
	row["amount"] = txn.FormatDecimal(it.Amount, 2)

	it.Delivery = r.doc.Date
	if row["delivery_date"] != "" {
		if it.Delivery, err = txn.ParseDate("Lieferdatum", row["delivery_date"]); err != nil {
			return it, err
		}
		if it.Delivery.Before(r.doc.Date) {
			return it, txn.Errorf("Lieferdatum liegt vor dem Belegdatum")
		}
	}
	row["delivery_date"] = txn.FormatDate(it.Delivery)
	return it, nil
}
