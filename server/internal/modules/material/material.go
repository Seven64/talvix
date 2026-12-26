// Package material enthält die Pflege des Materialstamms: MM01 anlegen,
// MM02 ändern, MM03 anzeigen, ZLABEL Etiketten drucken. Anwenderdoku: docs/transactions/material.md.
package material

import (
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
)

const (
	helpAll     = "material_all"
	firstNumber = 1000001
	maxHits     = 100
	maxBarcode  = 80

	okSearch  = "SEARCH"
	okBlock   = "BLOCK"
	okUnblock = "UNBLOCK"
)

var (
	numberPattern  = regexp.MustCompile(`^[A-Z0-9._/-]{1,18}$`)
	barcodePattern = regexp.MustCompile(`^[!-~]([ -~]*[!-~])?$`)

	types = []txn.Option{{Value: "RAW", Text: txn.T("Rohstoff")}, {Value: "SEMI", Text: txn.T("Halbfabrikat")},
		{Value: "FINISHED", Text: txn.T("Fertigerzeugnis")}, {Value: "TRADE", Text: txn.T("Handelsware")}, {Value: "SERVICE", Text: txn.T("Dienstleistung")}}
	weightUnits = []txn.Option{{Value: "KG", Text: txn.T("Kilogramm")}, {Value: "G", Text: txn.T("Gramm")}}
)

// Register meldet die Transaktionen des Moduls an.
func Register(r *txn.Registry) {
	r.Program("MM01", func() txn.Program { return &create{} })
	r.Program("MM02", func() txn.Program { return &maintain{} })
	r.Program("MM03", func() txn.Program { return &maintain{display: true} })
	r.Program(codeLabels, func() txn.Program { return &labelProgram{} })
	r.Help(helpAll, func(c *txn.Ctx, q string) ([]txn.Option, error) {
		return master.BlockedOptions(c, `SELECT number, CASE WHEN blocked THEN 'X' ELSE '-' END || description FROM material
			WHERE tenant_id = current_setting('app.tenant_id')::uuid AND (number ILIKE $1 OR description ILIKE $1)
			ORDER BY number LIMIT $2`, q)
	})
}

// data sind die pflegbaren Werte; vergleichbar, um Änderungen zu erkennen.
type data struct {
	Number, Description, Type, Group, Unit string
	Barcode                                string // vereinheitlicht, siehe master.Barcode
	Price                                  int64  // Cent
	Currency                               string
	Weight                                 int64 // 3 Nachkommastellen
	WeightUnit, Note                       string
	Blocked                                bool
}

func (d data) audit() map[string]any {
	return map[string]any{
		"number": d.Number, "description": d.Description, "type": d.Type, "material_group": d.Group, "base_unit": d.Unit,
		"price": txn.SQLDecimal(d.Price, 2), "currency": d.Currency, "net_weight": txn.SQLDecimal(d.Weight, 3), "barcode": d.Barcode,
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
		Currency: in.Get("currency"), WeightUnit: in.Get("weight_unit"), Note: in.Get("note"), Barcode: master.Barcode(in.Get("barcode"))}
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
	if d.Barcode != "" && !barcodePattern.MatchString(d.Barcode) {
		return d, txn.FieldErrorf("barcode", "Barcode: Umlaute und Sonderzeichen außerhalb von ASCII sind nicht erlaubt")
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
		txn.Field{Name: "barcode", Label: "Barcode", Type: txn.Char, Length: maxBarcode, Value: d.Barcode, Scan: txn.ScanFill},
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

// isDuplicateBarcode meldet, ob der Barcode schon einem anderen Material gehört.
func isDuplicateBarcode(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.ConstraintName == "material_barcode_key"
}

// checkBarcodes prüft gespeicherte Materialien: Ein Barcode darf nicht die Nummer eines
// anderen Materials sein, sonst wäre beim Scannen nicht klar, welches gemeint ist.
func checkBarcodes(c *txn.Ctx, list ...data) error {
	clash := func(barcode, owner, other string) error {
		return txn.FieldErrorf("barcode", "Barcode %s von Material %s ist zugleich die Nummer von Material %s", barcode, owner, other)
	}
	byNumber, byBarcode := map[string]data{}, map[string]string{}
	numbers, barcodes := []string{}, []string{}
	for _, d := range list {
		code := master.Barcode(d.Number)
		byBarcode[code], barcodes = d.Number, append(barcodes, code)
		if d.Barcode == "" {
			continue
		}
		for _, number := range []string{strings.ToUpper(d.Barcode), strings.TrimPrefix(d.Barcode, "0")} {
			if master.Barcode(number) == d.Barcode || number == strings.ToUpper(d.Barcode) {
				byNumber[number], numbers = d, append(numbers, number)
			}
		}
	}
	rows, err := c.Tx.Query(c, `SELECT number, '' FROM material WHERE tenant_id = $1 AND number = ANY($2)
		UNION ALL SELECT number, barcode FROM material WHERE tenant_id = $1 AND barcode <> '' AND barcode = ANY($3)`, c.TenantID, numbers, barcodes)
	if err != nil {
		return err
	}
	var number, barcode string
	_, err = pgx.ForEachRow(rows, []any{&number, &barcode}, func() error {
		if barcode != "" {
			if other := byBarcode[barcode]; other != number {
				return clash(barcode, number, other)
			}
		} else if d := byNumber[number]; d.Number != number {
			return clash(d.Barcode, d.Number, number)
		}
		return nil
	})
	return err
}

// create ist MM01. last ist das zuletzt angelegte Material, für das es Etiketten gibt.
type create struct {
	last   string
	labels Labels
}

func (*create) screen(d data) *txn.Screen {
	return form("MM01.1", "Material anlegen", d).Fn(txn.OKSave, "Sichern", "💾", "recommended")
}

func (p *create) Start(*txn.Ctx) (*txn.Screen, error) {
	return p.screen(data{Type: "RAW", Unit: "ST", Currency: "EUR", WeightUnit: "KG"}), nil
}

func (p *create) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if p.labels.Active() {
		s, err := p.labels.Input(c, in)
		if s != nil || err != nil {
			return s, err
		}
		p.labels.Close()
		return p.Start(c)
	}
	if in.OK == OKLabel {
		return p.labels.Open(c, p.last)
	}
	d, err := readForm(in)
	if err != nil {
		return nil, err
	}
	if in.OK != txn.OKSave {
		return p.screen(d), nil
	}
	number, err := insert(c, d)
	if err != nil {
		return nil, err
	}
	s, err := p.Start(c)
	if err != nil {
		return nil, err
	}
	if err := p.labels.Offer(c, s); err != nil {
		return nil, err
	}
	p.last = number
	return s.Msg("S", "Material %s wurde angelegt", number), nil
}

// readForm prüft alle Felder der Anlagemaske.
func readForm(in txn.Input) (data, error) {
	number := strings.ToUpper(in.Get("number"))
	if err := checkNumber(number); err != nil {
		return data{}, err
	}
	d, err := parse(in)
	d.Number = number
	return d, err
}

// insert legt das Material an, ohne Nummer mit der nächsten aus dem Nummernkreis.
func insert(c *txn.Ctx, d data) (number string, err error) {
	manual := d.Number != ""
	for {
		if !manual {
			if d.Number, err = c.NextNumber("MATERIAL", firstNumber); err != nil {
				return "", err
			}
		}
		tag, err := c.Tx.Exec(c, insertSQL, d.insertArgs(c)...)
		if isDuplicateBarcode(err) {
			return "", txn.FieldErrorf("barcode", "Barcode %s gehört schon zu einem anderen Material", d.Barcode)
		}
		if err != nil {
			return "", err
		}
		if tag.RowsAffected() == 1 {
			break
		}
		if manual {
			return "", txn.FieldErrorf("number", "Material %s ist bereits vorhanden", d.Number)
		}
		// Nummer wurde schon manuell vergeben: nächste ziehen.
	}
	if err := checkBarcodes(c, d); err != nil {
		return "", err
	}
	return d.Number, c.Audit("create", "material", d.Number, nil, d.audit())
}

func quickForm(d data) *txn.Screen {
	return form("MM01.SCAN", "Material anlegen", d).WithBack().Fn(txn.OKSave, "Sichern", "💾", "recommended")
}

// NewForm ist die Anlagemaske für einen gescannten Code; ihre Eingaben gehen an CreateFromForm.
func NewForm(code string) *txn.Screen {
	return quickForm(data{Type: "TRADE", Unit: "ST", Currency: "EUR", WeightUnit: "KG", Barcode: master.Barcode(code)})
}

// CreateFromForm legt bei SAVE das Material an und liefert seine Nummer, sonst die geprüfte Maske.
func CreateFromForm(c *txn.Ctx, in txn.Input) (number string, s *txn.Screen, err error) {
	d, err := readForm(in)
	if err != nil {
		return "", nil, err
	}
	if in.OK != txn.OKSave {
		return "", quickForm(d), nil
	}
	number, err = insert(c, d)
	return number, nil, err
}

// Summary sind die wichtigsten Angaben eines Materials zur Anzeige.
func Summary(c *txn.Ctx, number string) ([]txn.Field, error) {
	r, err := load(c, number)
	if err != nil {
		return nil, err
	}
	var out []txn.Field
	for _, f := range form("", "", r.data).ReadOnly().Fields {
		switch f.Name {
		case "number", "description", "barcode", "type", "material_group", "base_unit", "price", "currency":
			out = append(out, f)
		}
	}
	return out, nil
}

// maintain ist MM02 und, mit display, MM03. cur ist nil in der Einstiegsmaske.
type maintain struct {
	display bool
	cur     *record
	search  string
	listed  bool // Trefferliste wird gezeigt
	labels  Labels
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
		txn.Field{Name: "search", Label: "Suche (Nummer, Bezeichnung oder Barcode)", Type: txn.Char, Length: 80, Value: search, Scan: txn.ScanEnter},
	).Fn(txn.OKEnter, "Weiter", "✓", "recommended").Fn(okSearch, "Suchen", "🔍", "")
	if !list {
		return s, nil
	}
	rows, err := c.Tx.Query(c, `SELECT number, description, type, material_group, blocked FROM material
		WHERE tenant_id = $1 AND (position(lower($2) in lower(number)) > 0 OR position(lower($2) in lower(description)) > 0
			OR (barcode <> '' AND barcode = $4))
		ORDER BY number LIMIT $3`, c.TenantID, search, maxHits+1, master.Barcode(search))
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
	if p.labels.Active() {
		s, err := p.labels.Input(c, in)
		if s != nil || err != nil {
			return s, err
		}
		p.labels.Close()
		return p.shown(c, p.cur)
	}
	if in.OK == OKLabel {
		return p.labels.Open(c, p.cur.Number)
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
		return p.shown(c, p.cur)
	}
	return p.inputChange(c, in)
}

// shown ist die Detailmaske, in MM03 samt „Etikett drucken".
func (p *maintain) shown(c *txn.Ctx, r *record) (*txn.Screen, error) {
	s := p.detail(r)
	if !p.display {
		return s, nil
	}
	return s, p.labels.Offer(c, s)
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
	s, err := p.shown(c, r)
	if err == nil {
		p.cur = r
	}
	return s, err
}

func load(c *txn.Ctx, number string) (*record, error) {
	r := &record{data: data{Number: number}}
	err := c.Tx.QueryRow(c, `SELECT m.id, m.version, m.description, m.type, m.material_group, m.base_unit, (m.price*100)::bigint, m.currency,
			(m.net_weight*1000)::bigint, m.weight_unit, m.note, m.blocked, m.barcode, m.created_at, m.changed_at,
			coalesce(cu.username, m.created_by), coalesce(ch.username, m.changed_by)
		FROM material m
		LEFT JOIN user_account cu ON cu.tenant_id = m.tenant_id AND cu.id::text = m.created_by
		LEFT JOIN user_account ch ON ch.tenant_id = m.tenant_id AND ch.id::text = m.changed_by
		WHERE m.tenant_id = $1 AND m.number = $2`, c.TenantID, number).
		Scan(&r.id, &r.version, &r.Description, &r.Type, &r.Group, &r.Unit, &r.Price, &r.Currency,
			&r.Weight, &r.WeightUnit, &r.Note, &r.Blocked, &r.Barcode, &r.createdAt, &r.changedAt, &r.createdBy, &r.changedBy)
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
			changed_at = now(), changed_by = $14, barcode = $15, version = version + 1
		WHERE tenant_id = $1 AND id = $2 AND version = $3`,
		c.TenantID, old.id, old.version, d.Description, d.Type, d.Group, d.Unit, txn.SQLDecimal(d.Price, 2), d.Currency,
		txn.SQLDecimal(d.Weight, 3), d.WeightUnit, d.Note, d.Blocked, c.UserID.String(), d.Barcode)
	if isDuplicateBarcode(err) {
		return nil, txn.FieldErrorf("barcode", "Barcode %s gehört schon zu einem anderen Material", d.Barcode)
	}
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, txn.Errorf("Material %s wurde inzwischen geändert. Bitte zurückgehen und neu öffnen.", old.Number)
	}
	if d.Barcode != old.Barcode {
		if err := checkBarcodes(c, d); err != nil {
			return nil, err
		}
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
			return nil, txn.FieldErrorf("base_unit", "Material %s wird in Stücklisten, offenen Fertigungsaufträgen oder Preislisten verwendet: Basismengeneinheit und Wechsel zu oder von Dienstleistung sind solange nicht änderbar", old.Number)
		}
	}
	r := *old
	r.data, r.version = d, old.version+1
	return &r, c.Audit(action, "material", d.Number, old.audit(), d.audit())
}
