package pricing

import (
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
)

const (
	maxConditions = 200 // Zeilen je Schlüssel
	maxHits       = 200
	blankRows     = 5
	endless       = "99991231"
)

// variant ist eine der vier Transaktionen.
type variant struct {
	code, title string
	side        string
	display     bool
	role        string
	help        string
	partnerName string
}

var variants = []*variant{
	{code: "VK11", title: "Verkaufspreise pflegen", side: Sales, role: master.Customer, help: master.HelpCustomerAll, partnerName: "Kunde"},
	{code: "VK13", title: "Verkaufspreise anzeigen", side: Sales, display: true, role: master.Customer, help: master.HelpCustomerAll, partnerName: "Kunde"},
	{code: "ME11", title: "Einkaufspreise pflegen", side: Purchase, role: master.Supplier, help: master.HelpSupplierAll, partnerName: "Lieferant"},
	{code: "ME13", title: "Einkaufspreise anzeigen", side: Purchase, display: true, role: master.Supplier, help: master.HelpSupplierAll, partnerName: "Lieferant"},
}

// Register meldet die Transaktionen des Moduls an.
func Register(r *txn.Registry) {
	for _, v := range variants {
		r.Program(v.code, func() txn.Program { return &program{v: v} })
	}
}

// key ist der Schlüssel, zu dem Preise gemeinsam gepflegt werden.
type key struct {
	material master.Material
	partner  *master.Partner // nil = allgemeine Liste
	currency string
}

func (k key) text() string {
	partner := "*"
	if k.partner != nil {
		partner = k.partner.Number
	}
	return k.material.Number + "/" + partner + "/" + k.currency
}

// condition ist ein Staffelpreis.
type condition struct {
	From, To   time.Time
	Min, Price int64
}

type program struct {
	v      *variant
	search string
	key    *key // nil = Einstieg
	stored []condition
}

func (p *program) Start(c *txn.Ctx) (*txn.Screen, error) { return p.entry(c, "", nil) }

func (p *program) entry(c *txn.Ctx, search string, f map[string]string) (*txn.Screen, error) {
	pattern := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search) + "%"
	rows, err := c.Tx.Query(c, `SELECT m.number, m.description, coalesce(p.number, ''), coalesce(p.name, ''), x.currency, count(*)::text
		FROM price_condition x JOIN material m ON m.tenant_id = x.tenant_id AND m.id = x.material_id
		LEFT JOIN partner p ON p.tenant_id = x.tenant_id AND p.id = x.partner_id
		WHERE x.tenant_id = $1 AND x.side = $2 AND (m.number ILIKE $3 OR m.description ILIKE $3 OR p.number ILIKE $3 OR p.name ILIKE $3)
		GROUP BY m.number, m.description, p.number, p.name, x.currency ORDER BY m.number, p.number NULLS FIRST, x.currency LIMIT $4`,
		c.TenantID, p.v.side, pattern, maxHits+1)
	if err != nil {
		return nil, err
	}
	hits, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) ([]string, error) {
		row := make([]string, 6)
		return row, r.Scan(&row[0], &row[1], &row[2], &row[3], &row[4], &row[5])
	})
	if err != nil {
		return nil, err
	}
	s := txn.NewScreen(p.v.code+".1", p.v.title)
	currency := f["currency"]
	if currency == "" {
		currency = "EUR"
	}
	s.Add(
		txn.Field{Name: "material", Label: "Material", Type: txn.Char, Length: 18, Help: master.HelpMaterial, Value: f["material"]},
		txn.Field{Name: "partner", Label: p.v.partnerName + " (leer: allgemeine Preisliste)", Type: txn.Char, Length: 20, Help: p.v.help, Value: f["partner"]},
		txn.Field{Name: "currency", Label: "Währung", Type: txn.Select, Options: txn.Currencies, Required: true, Value: currency},
		txn.Field{Name: "search", Label: "Suche", Type: txn.Char, Length: 80, Value: search},
	)
	if len(hits) > maxHits {
		hits = hits[:maxHits]
		s.Msg("I", "Nur die ersten %d Treffer werden gezeigt. Bitte Suche eingrenzen", maxHits)
	}
	if hits == nil {
		hits = [][]string{}
	}
	char := func(field, header string, width int) txn.Column {
		return txn.Column{Field: field, Header: header, Type: txn.Char, Width: width}
	}
	return s.AddTable(txn.Table{Name: "hits", Title: "Vorhandene Preise", Pickable: true, Rows: hits, Columns: []txn.Column{
		char("material", "Material", 130), char("description", "Bezeichnung", 240), char("partner", p.v.partnerName, 110),
		char("partner_name", "Name", 220), char("currency", "Währung", 80), char("count", "Staffeln", 80),
	}}), nil
}

func (p *program) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if p.key != nil {
		return p.editInput(c, in)
	}
	f, search := in.Fields, in.Get("search")
	if in.OK == txn.OKPick {
		f = in.PickRow
	} else if in.Get("material") == "" {
		s, err := p.entry(c, search, f)
		if err == nil {
			p.search = search
		}
		return s, err
	}
	k := key{currency: f["currency"]}
	if err := txn.OneOf("currency", "Währung", k.currency, txn.Currencies); err != nil {
		return nil, err
	}
	var err error
	// Auch für gesperrte Materialien und Partner lassen sich Preise ansehen und pflegen.
	if k.material, err = master.FindMaterial(c, f["material"]); err != nil && k.material.Unit == "" {
		return nil, err
	}
	if strings.TrimSpace(f["partner"]) != "" {
		partner, err := master.FindPartnerAny(c, "partner", p.v.role, f["partner"])
		if err != nil {
			return nil, err
		}
		k.partner = &partner
	}
	if !p.v.display {
		if err := c.Lock("price_condition", p.v.side+"/"+k.text()); err != nil {
			return nil, err
		}
	}
	stored, err := p.load(c, k)
	if err != nil {
		return nil, err
	}
	p.key, p.stored, p.search = &k, stored, search
	return p.edit(format(stored)), nil
}

func (p *program) load(c *txn.Ctx, k key) ([]condition, error) {
	rows, err := c.Tx.Query(c, `SELECT valid_from, valid_to, (min_quantity*1000)::bigint, (price*100)::bigint FROM price_condition
		WHERE tenant_id = $1 AND side = $2 AND material_id = $3 AND partner_id IS NOT DISTINCT FROM $4 AND currency = $5
		ORDER BY valid_from, min_quantity`, c.TenantID, p.v.side, k.material.ID, k.partnerID(), k.currency)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[condition])
}

func (k key) partnerID() any {
	if k.partner == nil {
		return nil
	}
	return k.partner.ID
}

func format(list []condition) (rows [][]string) {
	for _, x := range list {
		rows = append(rows, []string{txn.FormatDate(x.From), txn.FormatDate(x.To), txn.FormatDecimal(x.Min, 3), txn.FormatDecimal(x.Price, 2)})
	}
	return rows
}

func (p *program) edit(rows [][]string) *txn.Screen {
	partner, name := "", txn.T("Allgemeine Preisliste")
	if p.key.partner != nil {
		partner, name = p.key.partner.Number, p.key.partner.Name
	}
	show := func(name, label, value string) txn.Field {
		return txn.Field{Name: name, Label: label, Type: txn.Char, ReadOnly: true, Value: value}
	}
	t := txn.Table{Name: "conditions", Title: "Staffelpreise", Editable: true, Rows: [][]string{}, Columns: []txn.Column{
		{Field: "valid_from", Header: "Gültig ab", Type: txn.Date, Width: 120, Editable: true, Length: 10},
		{Field: "valid_to", Header: "Gültig bis", Type: txn.Date, Width: 120, Editable: true, Length: 10},
		{Field: "min_quantity", Header: "Ab Menge", Type: txn.Dec, Width: 120, Align: "right", Editable: true, Length: 20, Decimals: 3},
		{Field: "price", Header: "Preis", Type: txn.Dec, Width: 120, Align: "right", Editable: true, Length: 20, Decimals: 2},
	}}
	t.Rows = append(t.Rows, rows...)
	s := txn.NewScreen(p.v.code+".2", p.v.title).WithBack().Add(
		show("material", "Material", p.key.material.Number), show("description", "Bezeichnung", p.key.material.Description),
		show("unit", "Preis je", p.key.material.Unit), show("partner", p.v.partnerName, partner), show("partner_name", "Name", name),
		show("currency", "Währung", p.key.currency))
	if p.v.display {
		return s.AddTable(t).ReadOnly()
	}
	for range blankRows {
		t.Rows = append(t.Rows, make([]string, len(t.Columns)))
	}
	return s.AddTable(t).Fn(txn.OKSave, "Sichern", "💾", "recommended")
}

func (p *program) editInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if in.OK == txn.OKBack {
		s, err := p.entry(c, p.search, nil)
		if err == nil {
			c.ReleaseLocks()
			p.key, p.stored = nil, nil
		}
		return s, err
	}
	if p.v.display {
		return p.edit(format(p.stored)), nil
	}
	list, err := parse(in.Rows["conditions"])
	if err != nil {
		return nil, err
	}
	if in.OK != txn.OKSave {
		return p.edit(format(list)).Msg("I", "Änderungen sind noch nicht gesichert"), nil
	}
	// Die Objektsperre gehört dem Benutzer: Ein zweiter Tab fällt erst hier auf.
	if _, err := c.Tx.Exec(c, `SELECT pg_advisory_xact_lock(hashtext($1))`, "price:"+c.TenantID.String()+p.v.side+p.key.text()); err != nil {
		return nil, err
	}
	now, err := p.load(c, *p.key)
	if err != nil {
		return nil, err
	}
	if !slices.EqualFunc(now, p.stored, condition.equal) {
		return nil, txn.Errorf("Die Preise wurden inzwischen geändert. Bitte zurückgehen und neu öffnen")
	}
	if slices.EqualFunc(now, list, condition.equal) {
		return p.edit(format(list)).Msg("I", "Es wurden keine Änderungen vorgenommen"), nil
	}
	b := &pgx.Batch{}
	b.Queue(`DELETE FROM price_condition WHERE tenant_id = $1 AND side = $2 AND material_id = $3 AND partner_id IS NOT DISTINCT FROM $4 AND currency = $5`,
		c.TenantID, p.v.side, p.key.material.ID, p.key.partnerID(), p.key.currency)
	for _, x := range list {
		b.Queue(`INSERT INTO price_condition (tenant_id, side, material_id, partner_id, currency, valid_from, valid_to, min_quantity, price, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8::text::numeric,$9::text::numeric,$10)`, c.TenantID, p.v.side, p.key.material.ID, p.key.partnerID(),
			p.key.currency, x.From, x.To, txn.SQLDecimal(x.Min, 3), txn.SQLDecimal(x.Price, 2), c.UserID.String())
	}
	if err := c.Tx.SendBatch(c, b).Close(); err != nil {
		return nil, err
	}
	if err := c.Audit("update", "price_condition", p.v.side+"/"+p.key.text(), snapshot(now), snapshot(list)); err != nil {
		return nil, err
	}
	p.stored = list
	return p.edit(format(list)).Msg("S", "Preise für Material %s gesichert", p.key.material.Number), nil
}

func (x condition) equal(y condition) bool {
	return x.From.Equal(y.From) && x.To.Equal(y.To) && x.Min == y.Min && x.Price == y.Price
}

func snapshot(list []condition) []map[string]any {
	out := make([]map[string]any, len(list))
	for i, x := range list {
		out[i] = map[string]any{"valid_from": x.From.Format(time.DateOnly), "valid_to": x.To.Format(time.DateOnly),
			"min_quantity": txn.SQLDecimal(x.Min, 3), "price": txn.SQLDecimal(x.Price, 2)}
	}
	return out
}

// parse prüft die Zeilen und sortiert sie. Leeres „Gültig ab" ist heute, leeres „Gültig bis" unbegrenzt.
func parse(rows []map[string]string) ([]condition, error) {
	if len(rows) > maxConditions {
		return nil, txn.Errorf("Höchstens %d Staffeln je Preisliste", maxConditions)
	}
	list := []condition{}
	for _, r := range rows {
		where := txn.T("Zeile %s", r[txn.RowNo])
		if r["price"] == "" {
			return nil, txn.Errorf("%s: Preis fehlt", where)
		}
		from, to := r["valid_from"], r["valid_to"]
		if from == "" {
			from = time.Now().Format("20060102")
		}
		if to == "" {
			to = endless
		}
		var x condition
		var err error
		if x.From, err = txn.ParseDate("Gültig ab", from); err != nil {
			return nil, txn.Errorf("%s: %s", where, err)
		}
		if to == endless {
			x.To = time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
		} else if x.To, err = txn.ParseDate("Gültig bis", to); err != nil {
			return nil, txn.Errorf("%s: %s", where, err)
		}
		if x.To.Before(x.From) {
			return nil, txn.Errorf("%s: „Gültig bis“ liegt vor „Gültig ab“", where)
		}
		if x.Min, err = txn.ParseDecimal("Ab Menge", r["min_quantity"], 3); err != nil {
			return nil, txn.Errorf("%s: %s", where, err)
		}
		if x.Price, err = txn.ParseDecimal("Preis", r["price"], 2); err != nil {
			return nil, txn.Errorf("%s: %s", where, err)
		}
		list = append(list, x)
	}
	slices.SortFunc(list, func(a, b condition) int {
		if n := a.From.Compare(b.From); n != 0 {
			return n
		}
		return int(max(-1, min(1, a.Min-b.Min)))
	})
	for i := 1; i < len(list); i++ {
		a, b := list[i-1], list[i]
		same := a.From.Equal(b.From) && a.To.Equal(b.To)
		if same && a.Min == b.Min {
			return nil, txn.Errorf("Die Staffel ab Menge %s ist für denselben Zeitraum doppelt", txn.FormatDecimal(b.Min, 3))
		}
		if !same && !b.From.After(a.To) {
			return nil, txn.Errorf("Zeiträume überschneiden sich: ab %s und ab %s", a.From.Format("02.01.2006"), b.From.Format("02.01.2006"))
		}
	}
	return list, nil
}
