// Package material enthält die Pflege des Materialstamms: MM01 anlegen,
// MM02 ändern, MM03 anzeigen. Anwenderdoku: docs/transactions/material.md.
package material

import (
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
)

const (
	helpAll     = "material_all"
	firstNumber = 1000001
	maxHits     = 100

	okSearch  = "SEARCH"
	okBlock   = "BLOCK"
	okUnblock = "UNBLOCK"
)

var (
	numberPattern = regexp.MustCompile(`^[A-Z0-9._/-]{1,18}$`)

	types = []txn.Option{{Value: "RAW", Text: txn.T("Rohstoff")}, {Value: "SEMI", Text: txn.T("Halbfabrikat")},
		{Value: "FINISHED", Text: txn.T("Fertigerzeugnis")}, {Value: "TRADE", Text: txn.T("Handelsware")}, {Value: "SERVICE", Text: txn.T("Dienstleistung")}}
	weightUnits = []txn.Option{{Value: "KG", Text: txn.T("Kilogramm")}, {Value: "G", Text: txn.T("Gramm")}}
)

// Register meldet die Transaktionen des Moduls an.
func Register(r *txn.Registry) {
	r.Program("MM01", func() txn.Program { return create{} })
	r.Program("MM02", func() txn.Program { return &maintain{} })
	r.Program("MM03", func() txn.Program { return &maintain{display: true} })
	r.Help(helpAll, func(c *txn.Ctx, q string) ([]txn.Option, error) {
		return master.BlockedOptions(c, `SELECT number, CASE WHEN blocked THEN 'X' ELSE '-' END || description FROM material
			WHERE tenant_id = current_setting('app.tenant_id')::uuid AND (number ILIKE $1 OR description ILIKE $1)
			ORDER BY number LIMIT $2`, q)
	})
}

// data sind die pflegbaren Werte; vergleichbar, um Änderungen zu erkennen.
type data struct {
	Number, Description, Type, Group, Unit string
	Price                                  int64 // Cent
	Currency                               string
	Weight                                 int64 // 3 Nachkommastellen
	WeightUnit, Note                       string
	Blocked                                bool
}

func (d data) audit() map[string]any {
	return map[string]any{
		"number": d.Number, "description": d.Description, "type": d.Type, "material_group": d.Group, "base_unit": d.Unit,
		"price": txn.SQLDecimal(d.Price, 2), "currency": d.Currency, "net_weight": txn.SQLDecimal(d.Weight, 3),
		"weight_unit": d.WeightUnit, "note": d.Note, "blocked": d.Blocked,
	}
}

type record struct {
	data
	id                   uuid.UUID
	version              int
	createdAt, changedAt time.Time
	createdBy, changedBy string
}

// parse prüft die Felder außer der Materialnummer.
func parse(in txn.Input) (data, error) {
	d := data{Description: in.Get("description"), Type: in.Get("type"), Group: in.Get("material_group"), Unit: in.Get("base_unit"),
		Currency: in.Get("currency"), WeightUnit: in.Get("weight_unit"), Note: in.Get("note")}
	if err := txn.Required("description", "Bezeichnung", d.Description); err != nil {
		return d, err
	}
	for _, f := range []struct {
		name, label, value string
		options            []txn.Option
	}{
		{"type", "Materialart", d.Type, types},
		{"base_unit", "Basismengeneinheit", d.Unit, txn.Units},
		{"currency", "Währung", d.Currency, txn.Currencies},
		{"weight_unit", "Gewichtseinheit", d.WeightUnit, weightUnits},
	} {
		if err := txn.OneOf(f.name, f.label, f.value, f.options); err != nil {
			return d, err
		}
	}
	var err error
	if d.Price, err = decimal(in, "price", "Preis", 2); err != nil {
		return d, err
	}
	d.Weight, err = decimal(in, "net_weight", "Nettogewicht", 3)
	return d, err
}

func decimal(in txn.Input, field, label string, scale int) (int64, error) {
	v, err := txn.ParseDecimal(label, in.Get(field), scale)
	if err != nil {
		return 0, txn.FieldErrorf(field, "%s", err)
	}
	return v, nil
}

func form(id, title string, d data) *txn.Screen {
	return txn.NewScreen(id, title).Add(
		txn.Field{Name: "number", Label: "Materialnummer", Type: txn.Char, Length: 18, Value: d.Number},
		txn.Field{Name: "description", Label: "Bezeichnung", Type: txn.Char, Length: 80, Required: true, Value: d.Description},
		txn.Field{Name: "type", Label: "Materialart", Type: txn.Select, Options: types, Required: true, Value: d.Type},
		txn.Field{Name: "material_group", Label: "Warengruppe", Type: txn.Char, Length: 20, Value: d.Group},
		txn.Field{Name: "base_unit", Label: "Basismengeneinheit", Type: txn.Select, Options: txn.Units, Required: true, Value: d.Unit},
		txn.Field{Name: "price", Label: "Preis", Type: txn.Dec, Length: 18, Decimals: 2, Value: txn.FormatDecimal(d.Price, 2)},
		txn.Field{Name: "currency", Label: "Währung", Type: txn.Select, Options: txn.Currencies, Required: true, Value: d.Currency},
		txn.Field{Name: "net_weight", Label: "Nettogewicht", Type: txn.Dec, Length: 18, Decimals: 3, Value: txn.FormatDecimal(d.Weight, 3)},
		txn.Field{Name: "weight_unit", Label: "Gewichtseinheit", Type: txn.Select, Options: weightUnits, Required: true, Value: d.WeightUnit},
		txn.Field{Name: "note", Label: "Notiz", Type: txn.Text, Length: 4000, Value: d.Note},
	)
}

// create ist MM01.
type create struct{}

func (create) screen(d data) *txn.Screen {
	return form("MM01.1", "Material anlegen", d).Fn(txn.OKSave, "Sichern", "💾", "recommended")
}

func (p create) Start(*txn.Ctx) (*txn.Screen, error) {
	return p.screen(data{Type: "RAW", Unit: "ST", Currency: "EUR", WeightUnit: "KG"}), nil
}

func (p create) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	number := strings.ToUpper(in.Get("number"))
	if err := checkNumber(number); err != nil {
		return nil, err
	}
	d, err := parse(in)
	if err != nil {
		return nil, err
	}
	d.Number = number
	if in.OK != txn.OKSave {
		return p.screen(d), nil
	}
	for {
		if number == "" {
			if d.Number, err = c.NextNumber("MATERIAL", firstNumber); err != nil {
				return nil, err
			}
		}
		tag, err := c.Tx.Exec(c, insertSQL, d.insertArgs(c)...)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 1 {
			break
		}
		if number != "" {
			return nil, txn.FieldErrorf("number", "Material %s ist bereits vorhanden", number)
		}
		// Nummer wurde schon manuell vergeben: nächste ziehen.
	}
	if err := c.Audit("create", "material", d.Number, nil, d.audit()); err != nil {
		return nil, err
	}
	s, err := p.Start(c)
	if err != nil {
		return nil, err
	}
	return s.Msg("S", "Material %s wurde angelegt", d.Number), nil
}

// maintain ist MM02 und, mit display, MM03. cur ist nil in der Einstiegsmaske.
type maintain struct {
	display bool
	cur     *record
	search  string
	listed  bool // Trefferliste wird gezeigt
}

func (p *maintain) title() (id, title string) {
	if p.display {
		return "MM03", "Material anzeigen"
	}
	return "MM02", "Material ändern"
}

func (p *maintain) Start(c *txn.Ctx) (*txn.Screen, error) { return p.entry(c, "", false) }

// entry baut die Einstiegsmaske, mit list samt Trefferliste zu search.
func (p *maintain) entry(c *txn.Ctx, search string, list bool) (*txn.Screen, error) {
	id, title := p.title()
	s := txn.NewScreen(id+".1", txn.T("%s: Einstieg", txn.Label(title))).Add(
		txn.Field{Name: "number", Label: "Materialnummer", Type: txn.Char, Length: 18, Help: helpAll},
		txn.Field{Name: "search", Label: "Suche (Nummer oder Bezeichnung)", Type: txn.Char, Length: 80, Value: search},
	).Fn(txn.OKEnter, "Weiter", "✓", "recommended").Fn(okSearch, "Suchen", "🔍", "")
	if !list {
		return s, nil
	}
	rows, err := c.Tx.Query(c, `SELECT number, description, type, material_group, blocked FROM material
		WHERE tenant_id = $1 AND (position(lower($2) in lower(number)) > 0 OR position(lower($2) in lower(description)) > 0)
		ORDER BY number LIMIT $3`, c.TenantID, search, maxHits+1)
	if err != nil {
		return nil, err
	}
	hits, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) ([]string, error) {
		var d data
		err := row.Scan(&d.Number, &d.Description, &d.Type, &d.Group, &d.Blocked)
		for _, o := range types {
			if o.Value == d.Type {
				d.Type = o.Text
			}
		}
		blocked := ""
		if d.Blocked {
			blocked = txn.T("gesperrt")
		}
		return []string{d.Number, d.Description, d.Type, d.Group, blocked}, err
	})
	if err != nil {
		return nil, err
	}
	if len(hits) == 0 {
		return s.Msg("I", "Keine Materialien gefunden"), nil
	}
	if len(hits) > maxHits {
		hits = hits[:maxHits]
		s.Msg("W", "Es gibt mehr als %d Treffer; nur die ersten %d werden gezeigt. Bitte die Suche eingrenzen.", maxHits, maxHits)
	}
	return s.AddTable(txn.Table{Name: "hits", Title: "Treffer", Pickable: true, Rows: hits, Columns: []txn.Column{
		{Field: "number", Header: "Material", Type: txn.Char, Width: 140},
		{Field: "description", Header: "Bezeichnung", Type: txn.Char, Width: 320},
		{Field: "type", Header: "Materialart", Type: txn.Char, Width: 130},
		{Field: "material_group", Header: "Warengruppe", Type: txn.Char, Width: 130},
		{Field: "blocked", Header: "Sperre", Type: txn.Char, Width: 90},
	}}), nil
}

func (p *maintain) detail(r *record) *txn.Screen {
	id, title := p.title()
	s := form(id+".2", title, r.data).WithBack()
	s.Fields[0].ReadOnly = true
	blocked := txn.T("Nicht gesperrt")
	if r.Blocked {
		blocked = txn.T("Gesperrt")
	}
	s.Add(txn.Field{Name: "blocked", Label: "Sperrkennzeichen", Type: txn.Char, ReadOnly: true, Value: blocked})
	if p.display {
		const layout = "02.01.2006 15:04 MST"
		return s.Add(
			txn.Field{Name: "created_at", Label: "Angelegt am", Type: txn.Char, Value: r.createdAt.Local().Format(layout)},
			txn.Field{Name: "created_by", Label: "Angelegt von", Type: txn.Char, Value: r.createdBy},
			txn.Field{Name: "changed_at", Label: "Geändert am", Type: txn.Char, Value: r.changedAt.Local().Format(layout)},
			txn.Field{Name: "changed_by", Label: "Geändert von", Type: txn.Char, Value: r.changedBy},
		).ReadOnly()
	}
	s.Fn(txn.OKSave, "Sichern", "💾", "recommended")
	if r.Blocked {
		return s.Fn(okUnblock, "Entsperren", "🔓", "")
	}
	return s.Fn(okBlock, "Sperren", "🔒", "critical")
}

func (p *maintain) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if p.cur == nil {
		return p.inputEntry(c, in)
	}
	if in.OK == txn.OKBack {
		s, err := p.entry(c, p.search, p.listed)
		if err != nil {
			return nil, err
		}
		c.ReleaseLocks()
		p.cur = nil
		return s, nil
	}
	if p.display {
		return p.detail(p.cur), nil
	}
	return p.inputChange(c, in)
}

func (p *maintain) inputEntry(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	number, search := strings.ToUpper(in.Get("number")), in.Get("search")
	switch {
	case in.OK == txn.OKPick:
		number = in.PickRow["number"]
	case in.OK == okSearch || (number == "" && search != ""):
		s, err := p.entry(c, search, true)
		if err != nil {
			return nil, err
		}
		p.search, p.listed = search, true
		return s, nil
	case number == "":
		return nil, txn.FieldErrorf("number", "Bitte eine Materialnummer oder einen Suchbegriff angeben")
	}
	// Erst sperren, dann lesen: So ist der gelesene Stand der aktuelle.
	if !p.display {
		if err := c.Lock("material", number); err != nil {
			return nil, err
		}
	}
	r, err := load(c, number)
	if err != nil {
		return nil, err
	}
	p.cur = r
	return p.detail(r), nil
}

func load(c *txn.Ctx, number string) (*record, error) {
	r := &record{data: data{Number: number}}
	err := c.Tx.QueryRow(c, `SELECT m.id, m.version, m.description, m.type, m.material_group, m.base_unit, (m.price*100)::bigint, m.currency,
			(m.net_weight*1000)::bigint, m.weight_unit, m.note, m.blocked, m.created_at, m.changed_at,
			coalesce(cu.username, m.created_by), coalesce(ch.username, m.changed_by)
		FROM material m
		LEFT JOIN user_account cu ON cu.tenant_id = m.tenant_id AND cu.id::text = m.created_by
		LEFT JOIN user_account ch ON ch.tenant_id = m.tenant_id AND ch.id::text = m.changed_by
		WHERE m.tenant_id = $1 AND m.number = $2`, c.TenantID, number).
		Scan(&r.id, &r.version, &r.Description, &r.Type, &r.Group, &r.Unit, &r.Price, &r.Currency,
			&r.Weight, &r.WeightUnit, &r.Note, &r.Blocked, &r.createdAt, &r.changedAt, &r.createdBy, &r.changedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, txn.FieldErrorf("number", "Material %s ist nicht vorhanden", number)
	}
	return r, err
}

func (p *maintain) inputChange(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	d, err := parse(in)
	d.Number, d.Blocked = p.cur.Number, p.cur.Blocked

	if in.OK == okBlock || in.OK == okUnblock {
		// Nur das Kennzeichen wird gespeichert; ungültige oder ungesicherte
		// Eingaben bleiben unverändert in der Maske stehen.
		pending := err != nil || d != p.cur.data
		flag := p.cur.data
		flag.Blocked = in.OK == okBlock
		action, text := "block", txn.T("Material %s wurde gesperrt", flag.Number)
		if !flag.Blocked {
			action, text = "unblock", txn.T("Material %s wurde entsperrt", flag.Number)
		}
		r, err := update(c, p.cur, flag, action)
		if err != nil {
			return nil, err
		}
		s := p.detail(r).Msg("S", "%s", text)
		if pending {
			for i, f := range s.Fields {
				if !f.ReadOnly {
					s.Fields[i].Value = in.Fields[f.Name]
				}
			}
			s.Msg("W", "Die übrigen Änderungen sind noch nicht gesichert")
		}
		p.cur = r
		return s, nil
	}

	if err != nil {
		return nil, err
	}
	if in.OK != txn.OKSave {
		shown := *p.cur
		shown.data = d
		return p.detail(&shown), nil
	}
	if d == p.cur.data {
		return p.detail(p.cur).Msg("I", "Es wurden keine Änderungen vorgenommen"), nil
	}
	r, err := update(c, p.cur, d, "update")
	if err != nil {
		return nil, err
	}
	p.cur = r
	return p.detail(r).Msg("S", "Material %s wurde geändert", r.Number), nil
}

// update schreibt d, sofern old noch der aktuelle Stand ist.
func update(c *txn.Ctx, old *record, d data, action string) (*record, error) {
	tag, err := c.Tx.Exec(c, `UPDATE material SET description = $4, type = $5, material_group = $6, base_unit = $7,
			price = $8::text::numeric, currency = $9, net_weight = $10::text::numeric, weight_unit = $11, note = $12, blocked = $13,
			changed_at = now(), changed_by = $14, version = version + 1
		WHERE tenant_id = $1 AND id = $2 AND version = $3`,
		c.TenantID, old.id, old.version, d.Description, d.Type, d.Group, d.Unit, txn.SQLDecimal(d.Price, 2), d.Currency,
		txn.SQLDecimal(d.Weight, 3), d.WeightUnit, d.Note, d.Blocked, c.UserID.String())
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, txn.Errorf("Material %s wurde inzwischen geändert. Bitte zurückgehen und neu öffnen.", old.Number)
	}
	// Bestand, Bewegungen, Stücklisten und Preise gelten in der bisherigen Einheit; umgerechnet wird nicht.
	if d.Unit != old.Unit || (d.Type == "SERVICE") != (old.Type == "SERVICE") {
		var moved, used bool
		if err := c.Tx.QueryRow(c, `SELECT EXISTS (SELECT 1 FROM goods_movement_item WHERE tenant_id = $1 AND material_id = $2),
				EXISTS (SELECT 1 FROM bom WHERE tenant_id = $1 AND material_id = $2) OR EXISTS (SELECT 1 FROM bom_item WHERE tenant_id = $1 AND material_id = $2)
				OR EXISTS (SELECT 1 FROM price_condition WHERE tenant_id = $1 AND material_id = $2)
				OR EXISTS (SELECT 1 FROM production_order o LEFT JOIN production_component p ON p.tenant_id = o.tenant_id AND p.order_id = o.id
					WHERE o.tenant_id = $1 AND o.status = 'OPEN' AND (o.material_id = $2 OR p.material_id = $2))`,
			c.TenantID, old.id).Scan(&moved, &used); err != nil {
			return nil, err
		}
		if moved {
			return nil, txn.FieldErrorf("base_unit", "Material %s hat Warenbewegungen: Basismengeneinheit und Wechsel zu oder von Dienstleistung sind nicht mehr änderbar", old.Number)
		}
		if used {
			return nil, txn.FieldErrorf("base_unit", "Material %s steht in Stücklisten, offenen Fertigungsaufträgen oder Preislisten: Basismengeneinheit und Wechsel zu oder von Dienstleistung sind erst nach dem Entfernen dort änderbar", old.Number)
		}
	}
	r := *old
	r.data, r.version = d, old.version+1
	return &r, c.Audit(action, "material", d.Number, old.audit(), d.audit())
}
