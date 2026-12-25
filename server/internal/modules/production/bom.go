package production

import (
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
)

// component ist eine Position der Stückliste.
type component struct {
	MaterialID  uuid.UUID
	Material    string
	Description string
	Unit        string
	Quantity    int64 // je Basismenge
	Scrap       int64 // Hundertstel Prozent
	From, To    time.Time
}

type bom struct {
	ID          uuid.UUID
	Version     int
	MaterialID  uuid.UUID
	Material    string
	Description string
	Unit        string
	Base        int64
	Note        string
	Items       []component
}

func (b *bom) snapshot() map[string]any {
	items := make([]map[string]any, len(b.Items))
	for i, x := range b.Items {
		items[i] = map[string]any{"pos": (i + 1) * 10, "material": x.Material, "quantity": txn.SQLDecimal(x.Quantity, 3), "scrap": txn.SQLDecimal(x.Scrap, 2),
			"valid_from": x.From.Format(time.DateOnly), "valid_to": x.To.Format(time.DateOnly)}
	}
	return map[string]any{"base_quantity": txn.SQLDecimal(b.Base, 3), "note": b.Note, "items": items}
}

// loadBOM liest die Stückliste eines Materials; ohne Stückliste ist ID Nil.
func loadBOM(c *txn.Ctx, material string) (*bom, error) {
	b := &bom{Material: strings.ToUpper(strings.TrimSpace(material))}
	if err := txn.Required("material", "Material", b.Material); err != nil {
		return nil, err
	}
	var service bool
	var id *uuid.UUID
	err := c.Tx.QueryRow(c, `SELECT m.id, m.description, m.base_unit, m.type = 'SERVICE', b.id, coalesce(b.version, 0), (coalesce(b.base_quantity, 1)*1000)::bigint,
			coalesce(b.note, '')
		FROM material m LEFT JOIN bom b ON b.tenant_id = m.tenant_id AND b.material_id = m.id WHERE m.tenant_id = $1 AND m.number = $2`, c.TenantID, b.Material).
		Scan(&b.MaterialID, &b.Description, &b.Unit, &service, &id, &b.Version, &b.Base, &b.Note)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, txn.FieldErrorf("material", "Material %s ist nicht vorhanden", b.Material)
	}
	if err != nil {
		return nil, err
	}
	if service {
		return nil, txn.FieldErrorf("material", "Material %s ist eine Dienstleistung und hat keine Stückliste", b.Material)
	}
	if id == nil {
		return b, nil
	}
	b.ID = *id
	rows, err := c.Tx.Query(c, `SELECT m.id, m.number, m.description, m.base_unit, (i.quantity*1000)::bigint, (i.scrap*100)::bigint, i.valid_from, i.valid_to
		FROM bom_item i JOIN material m ON m.tenant_id = i.tenant_id AND m.id = i.material_id
		WHERE i.tenant_id = $1 AND i.bom_id = $2 ORDER BY i.pos`, c.TenantID, b.ID)
	if err != nil {
		return nil, err
	}
	b.Items, err = pgx.CollectRows(rows, pgx.RowToStructByPos[component])
	return b, err
}

// bomProgram ist CS01, CS02 und CS03.
type bomProgram struct {
	code   string
	mode   mode
	search string
	open   *bom // nil = Einstieg
}

func (p *bomProgram) title() string {
	return [...]string{"Stückliste anlegen", "Stückliste ändern", "Stückliste anzeigen"}[p.mode]
}

func (p *bomProgram) Start(c *txn.Ctx) (*txn.Screen, error) { return p.entry(c, "") }

func (p *bomProgram) entry(c *txn.Ctx, search string) (*txn.Screen, error) {
	s := txn.NewScreen(p.code+".1", p.title()).Add(
		txn.Field{Name: "material", Label: "Kopfmaterial", Type: txn.Char, Length: 18, Help: master.HelpMaterial, Required: p.mode == create})
	if p.mode == create {
		return s, nil
	}
	rows, err := c.Tx.Query(c, `SELECT m.number, m.description, replace(b.base_quantity::text, '.', ','), m.base_unit,
			(SELECT count(*) FROM bom_item i WHERE i.tenant_id = b.tenant_id AND i.bom_id = b.id)::text
		FROM bom b JOIN material m ON m.tenant_id = b.tenant_id AND m.id = b.material_id
		WHERE b.tenant_id = $1 AND (m.number ILIKE $2 OR m.description ILIKE $2) ORDER BY m.number LIMIT $3`, c.TenantID, like(search), maxHits+1)
	hits, err := textRows(rows, err, 5)
	if err != nil {
		return nil, err
	}
	s.Add(txn.Field{Name: "search", Label: "Suche", Type: txn.Char, Length: 80, Value: search})
	return limited(s, txn.Table{Name: "hits", Title: "Stücklisten", Pickable: true, Rows: hits, Columns: []txn.Column{
		charCol("material", "Material", 130), charCol("description", "Bezeichnung", 260), qtyCol("base_quantity", "Basismenge"), charCol("unit", "Einheit", 80),
		charCol("count", "Komponenten", 110)}}), nil
}

func (p *bomProgram) screen(b *bom) *txn.Screen {
	t := txn.Table{Name: "items", Title: "Komponenten", Editable: true, Rows: [][]string{}, Columns: []txn.Column{
		{Field: "material", Header: "Material", Type: txn.Char, Width: 130, Editable: true, Length: 18, Help: master.HelpMaterial},
		charCol("description", "Bezeichnung", 240), editQty("quantity", "Menge"), charCol("unit", "Einheit", 80),
		{Field: "scrap", Header: "Ausschuss %", Type: txn.Dec, Width: 100, Align: "right", Editable: true, Length: 6, Decimals: 2},
		{Field: "valid_from", Header: "Gültig ab", Type: txn.Date, Width: 110, Editable: true, Length: 10},
		{Field: "valid_to", Header: "Gültig bis", Type: txn.Date, Width: 110, Editable: true, Length: 10},
	}}
	for _, x := range b.Items {
		t.Rows = append(t.Rows, []string{x.Material, x.Description, qty(x.Quantity), x.Unit, txn.FormatDecimal(x.Scrap, 2), txn.FormatDate(x.From), txn.FormatDate(x.To)})
	}
	s := txn.NewScreen(p.code+".2", p.title()).WithBack().Add(
		show("material", "Kopfmaterial", txn.Char, b.Material), show("description", "Bezeichnung", txn.Char, b.Description),
		txn.Field{Name: "base_quantity", Label: "Basismenge", Type: txn.Dec, Length: 20, Decimals: 3, Required: true, Value: qty(b.Base)},
		show("unit", "Einheit", txn.Char, b.Unit),
		txn.Field{Name: "note", Label: "Notiz", Type: txn.Text, Length: 1000, Value: b.Note})
	if p.mode == display {
		return s.AddTable(t).ReadOnly()
	}
	for range blankRows {
		t.Rows = append(t.Rows, make([]string, len(t.Columns)))
	}
	return s.AddTable(t).Fn(txn.OKSave, "Sichern", "💾", "recommended")
}

func (p *bomProgram) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if p.open == nil {
		material, search := in.Get("material"), in.Get("search")
		if in.OK == txn.OKPick {
			material = in.PickRow["material"]
		} else if material == "" && p.mode != create {
			s, err := p.entry(c, search)
			if err == nil {
				p.search = search
			}
			return s, err
		}
		b, err := loadBOM(c, material)
		switch {
		case err != nil:
			return nil, err
		case p.mode == create && b.ID != uuid.Nil:
			return nil, txn.FieldErrorf("material", "Material %s hat schon eine Stückliste. Bitte in CS02 ändern", b.Material)
		case p.mode != create && b.ID == uuid.Nil:
			return nil, txn.FieldErrorf("material", "Material %s hat keine Stückliste", b.Material)
		}
		if p.mode != display {
			if err := c.Lock("bom", b.Material); err != nil {
				return nil, err
			}
		}
		p.open, p.search = b, search
		return p.screen(b), nil
	}
	if in.OK == txn.OKBack {
		s, err := p.entry(c, p.search)
		if err == nil {
			c.ReleaseLocks()
			p.open = nil
		}
		return s, err
	}
	if p.mode == display {
		return p.screen(p.open), nil
	}
	next, err := p.read(c, in)
	if err != nil {
		return nil, err
	}
	if in.OK != txn.OKSave {
		return p.screen(next).Msg("I", "Änderungen sind noch nicht gesichert"), nil
	}
	if err := saveBOM(c, p.open, next); err != nil {
		return nil, err
	}
	if p.mode == create {
		s, err := p.entry(c, "")
		if err != nil {
			return nil, err
		}
		c.ReleaseLocks()
		p.open = nil
		return s.Msg("S", "Stückliste zu Material %s angelegt", next.Material), nil
	}
	p.open = next
	return p.screen(next).Msg("S", "Stückliste zu Material %s gesichert", next.Material), nil
}

func (p *bomProgram) read(c *txn.Ctx, in txn.Input) (*bom, error) {
	b := *p.open
	b.Note, b.Items = in.Get("note"), nil
	var err error
	if b.Base, err = txn.ParseDecimal("Basismenge", in.Get("base_quantity"), 3); err != nil {
		return nil, txn.FieldErrorf("base_quantity", "%s", err)
	}
	if b.Base == 0 {
		return nil, txn.FieldErrorf("base_quantity", "Basismenge muss größer als 0 sein")
	}
	rows := in.Rows["items"]
	if len(rows) == 0 && in.OK == txn.OKSave {
		return nil, txn.Errorf("Bitte mindestens eine Komponente angeben")
	}
	if len(rows) > maxItems {
		return nil, txn.Errorf("Höchstens %d Komponenten je Stückliste", maxItems)
	}
	for _, r := range rows {
		x, err := readComponent(c, r)
		if err == nil && x.MaterialID == b.MaterialID {
			err = txn.Errorf("Das Kopfmaterial kann nicht seine eigene Komponente sein")
		}
		if err != nil {
			return nil, txn.Errorf("%s: %s", txn.T("Zeile %s", r[txn.RowNo]), err)
		}
		b.Items = append(b.Items, x)
	}
	return &b, nil
}

func readComponent(c *txn.Ctx, r map[string]string) (x component, err error) {
	if r["material"] == "" {
		return x, txn.Errorf("Material fehlt")
	}
	m, err := master.FindMaterial(c, r["material"])
	if err != nil {
		return x, err
	}
	var service bool
	if err = c.Tx.QueryRow(c, `SELECT type = 'SERVICE' FROM material WHERE tenant_id = $1 AND id = $2`, c.TenantID, m.ID).Scan(&service); err != nil {
		return x, err
	}
	if service {
		return x, txn.Errorf("Material %s ist eine Dienstleistung und hat keinen Bestand", m.Number)
	}
	x = component{MaterialID: m.ID, Material: m.Number, Description: m.Description, Unit: m.Unit, From: today(), To: time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)}
	if x.Quantity, err = txn.ParseDecimal("Menge", r["quantity"], 3); err != nil {
		return x, err
	}
	if x.Quantity == 0 {
		return x, txn.Errorf("Menge muss größer als 0 sein")
	}
	if x.Scrap, err = txn.ParseDecimal("Ausschuss %", r["scrap"], 2); err != nil {
		return x, err
	}
	if x.Scrap > 10000 {
		return x, txn.Errorf("Ausschuss darf höchstens 100 %% betragen")
	}
	if v := r["valid_from"]; v != "" {
		if x.From, err = txn.ParseDate("Gültig ab", v); err != nil {
			return x, err
		}
	}
	if v := r["valid_to"]; v != "" && v != endless {
		if x.To, err = txn.ParseDate("Gültig bis", v); err != nil {
			return x, err
		}
	}
	if x.To.Before(x.From) {
		return x, txn.Errorf("„Gültig bis“ liegt vor „Gültig ab“")
	}
	return x, nil
}

func saveBOM(c *txn.Ctx, old, b *bom) error {
	// Ein Zyklus kann über mehrere Stücklisten entstehen: Alle Änderungen eines Mandanten
	// laufen deshalb nacheinander.
	if _, err := c.Tx.Exec(c, `SELECT pg_advisory_xact_lock(hashtext($1))`, "bom:"+c.TenantID.String()); err != nil {
		return err
	}
	action, before := "update", any(old.snapshot())
	if b.ID == uuid.Nil {
		action, before = "create", nil
		err := c.Tx.QueryRow(c, `INSERT INTO bom (tenant_id, material_id, base_quantity, note, created_by, changed_by)
			VALUES ($1,$2,$3::text::numeric,$4,$5,$5) ON CONFLICT (tenant_id, material_id) DO NOTHING RETURNING id, version`,
			c.TenantID, b.MaterialID, txn.SQLDecimal(b.Base, 3), b.Note, c.UserID.String()).Scan(&b.ID, &b.Version)
		if errors.Is(err, pgx.ErrNoRows) {
			return txn.Errorf("Material %s hat schon eine Stückliste. Bitte in CS02 ändern", b.Material)
		}
		if err != nil {
			return err
		}
	} else {
		tag, err := c.Tx.Exec(c, `UPDATE bom SET base_quantity = $4::text::numeric, note = $5, version = version + 1, changed_at = now(), changed_by = $6
			WHERE tenant_id = $1 AND id = $2 AND version = $3`, c.TenantID, b.ID, b.Version, txn.SQLDecimal(b.Base, 3), b.Note, c.UserID.String())
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return txn.Errorf("Die Stückliste wurde inzwischen geändert. Bitte zurückgehen und neu öffnen")
		}
		b.Version++
	}
	batch := &pgx.Batch{}
	batch.Queue(`DELETE FROM bom_item WHERE tenant_id = $1 AND bom_id = $2`, c.TenantID, b.ID)
	for i, x := range b.Items {
		batch.Queue(`INSERT INTO bom_item (tenant_id, bom_id, pos, material_id, quantity, scrap, valid_from, valid_to)
			VALUES ($1,$2,$3,$4,$5::text::numeric,$6::text::numeric,$7,$8)`, c.TenantID, b.ID, (i+1)*10, x.MaterialID, txn.SQLDecimal(x.Quantity, 3),
			txn.SQLDecimal(x.Scrap, 2), x.From, x.To)
	}
	if err := c.Tx.SendBatch(c, batch).Close(); err != nil {
		return err
	}
	if err := checkCycle(c, b); err != nil {
		return err
	}
	return c.Audit(action, "bom", b.Material, before, b.snapshot())
}

// checkCycle sucht das Kopfmaterial in allen Ebenen seiner Komponenten. Gültigkeiten
// bleiben außer Acht: Auch ein künftiger Zyklus ist ein Fehler.
func checkCycle(c *txn.Ctx, b *bom) error {
	var via string
	err := c.Tx.QueryRow(c, `WITH RECURSIVE part (material_id, first_id) AS (
			SELECT i.material_id, i.material_id FROM bom_item i WHERE i.tenant_id = $1 AND i.bom_id = $2
			UNION
			SELECT i.material_id, p.first_id FROM part p JOIN bom b ON b.tenant_id = $1 AND b.material_id = p.material_id
				JOIN bom_item i ON i.tenant_id = b.tenant_id AND i.bom_id = b.id)
		SELECT m.number FROM part p JOIN material m ON m.tenant_id = $1 AND m.id = p.first_id WHERE p.material_id = $3 ORDER BY m.number LIMIT 1`,
		c.TenantID, b.ID, b.MaterialID).Scan(&via)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return txn.Errorf("Komponente %s enthält über ihre Stückliste wieder das Kopfmaterial %s. Ein solcher Kreis ist nicht erlaubt", via, b.Material)
}
