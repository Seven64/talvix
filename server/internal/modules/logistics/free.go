package logistics

import (
	"errors"
	"maps"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/flow"
	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
)

// freeDraft ist die Erfassung einer Bewegung ohne Auftrag.
type freeDraft struct {
	fields map[string]string
	lines  []freeLine
}

func newDraft() freeDraft {
	return freeDraft{fields: map[string]string{"step": "1", "posting_date": txn.FormatDate(today())}}
}

// freeMaterial ist ein Material mit seinem Bestand.
type freeMaterial struct {
	ID                  uuid.UUID
	Number, Description string
	Unit                string
	Service, Blocked    bool
	Price               int64 // Cent, aus dem Materialstamm
	PriceCurrency       string
	Stock, Value        int64
	Currency            string // Bewertungswährung des Bestands
}

type freeLine struct {
	freeMaterial
	count int64
	price string // eingetragener Preis je Einheit; leer: Vorschlag
	value int64  // nur Zugänge
}

// valuation ist die Währung, in der ein Zugang bewertet wird.
func (m *freeMaterial) valuation() string {
	if m.Stock > 0 {
		return m.Currency
	}
	return m.PriceCurrency
}

// evaluate bewertet einen Zugang: zum eingetragenen Preis, sonst zum gleitenden
// Durchschnitt, ohne Bestand zum Preis im Materialstamm.
func (l *freeLine) evaluate() (err error) {
	price := l.Price
	if l.price != "" {
		if price, err = txn.ParseDecimal(txn.T("Material %s, %s", l.Number, txn.Label("Preis je Einheit")), l.price, 2); err != nil {
			return err
		}
		l.price = money(price)
	} else if l.Stock > 0 {
		if l.value = share(l.Value, l.count, l.Stock); l.value > maxAmount {
			return txn.Errorf("Betrag ist zu groß")
		}
		return nil
	}
	l.value, err = txn.Amount(l.count, price)
	return err
}

func (p *scanProgram) receipt() bool { return p.mode.free == flow.FreeReceipt }

func (p *scanProgram) freeScreen(d freeDraft) *txn.Screen {
	f := d.fields
	s := txn.NewScreen(p.mode.code+".1", p.mode.title()).Add(scanField(), stepField(f),
		txn.Field{Name: "note", Label: "Grund", Type: txn.Char, Length: 200, Required: true, Value: f["note"]},
		dateField(f),
		txn.Field{Name: "reference", Label: "Referenz", Type: txn.Char, Length: 40, Value: f["reference"], Scan: txn.ScanFill})
	if !p.direct {
		s.WithBack()
	}
	t := txn.Table{Name: "items", Title: "Gezählt", Editable: true, FixedRows: true, Rows: [][]string{}, Columns: []txn.Column{
		charCol("material", "Material", 130), charCol("description", "Bezeichnung", 240), inputCol("quantity", "Menge", 3), charCol("unit", "Einheit", 80)}}
	if p.receipt() {
		t.Columns = append(t.Columns, inputCol("price", "Preis je Einheit", 2), decCol("value", "Wert"), charCol("currency", "Währung", 80))
	} else {
		t.Columns = append(t.Columns, decCol("free", "Freier Bestand"))
	}
	for _, l := range d.lines {
		row := []string{l.Number, l.Description, short(l.count), l.Unit}
		if p.receipt() {
			row = append(row, l.price, money(l.value), l.valuation())
		} else {
			row = append(row, short(l.Stock))
		}
		t.Rows = append(t.Rows, row)
	}
	return s.AddTable(t).Fn(txn.OKEnter, "Zählen", "✓", "").Fn(okDocs, "Belege", "📄", "").Fn(txn.OKSave, "Buchen", "💾", "recommended")
}

func freeMaterials(c *txn.Ctx, numbers []string) (map[string]freeMaterial, error) {
	rows, err := c.Tx.Query(c, `SELECT m.id, m.number, m.description, m.base_unit, m.type = 'SERVICE', m.blocked, (m.price*100)::bigint, m.currency,
			(coalesce(s.quantity, 0)*1000)::bigint, (coalesce(s.value, 0)*100)::bigint, coalesce(s.currency, m.currency)
		FROM material m LEFT JOIN stock s ON s.tenant_id = m.tenant_id AND s.material_id = m.id
		WHERE m.tenant_id = $1 AND m.number = ANY($2)`, c.TenantID, numbers)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[freeMaterial])
	out := map[string]freeMaterial{}
	for _, m := range list {
		out[m.Number] = m
	}
	return out, err
}

// readFree prüft die erfassten Zeilen und zählt scanned (Materialnummer) um step hoch.
// Menge 0 entfernt eine Zeile. Alle Angaben zum Material kommen aus der Datenbank.
func (p *scanProgram) readFree(c *txn.Ctx, in txn.Input, scanned string, step int64) (lines []freeLine, err error) {
	type entry struct {
		quantity int64
		price    string
	}
	entries, numbers := map[string]*entry{}, []string{}
	add := func(number string) *entry {
		e := &entry{}
		entries[number], numbers = e, append(numbers, number)
		return e
	}
	for _, r := range in.Rows["items"] {
		number := strings.ToUpper(r["material"])
		if entries[number] != nil {
			return nil, txn.Errorf("Material %s steht mehrfach in der Liste", number)
		}
		e := add(number)
		if e.quantity, err = txn.ParseDecimal(txn.T("Material %s, %s", number, txn.Label("Menge")), r["quantity"], 3); err != nil {
			return nil, err
		}
		e.price = r["price"]
	}
	if scanned != "" {
		e := entries[scanned]
		if e == nil {
			e = add(scanned)
		}
		e.quantity += step
	}
	if len(numbers) > maxList {
		return nil, txn.Errorf("Ein Beleg fasst höchstens %d Materialien. Bitte erst buchen", maxList)
	}
	known, err := freeMaterials(c, numbers)
	if err != nil {
		return nil, err
	}
	for _, number := range numbers {
		e := entries[number]
		if e.quantity == 0 {
			continue
		}
		m, ok := known[number]
		l := freeLine{freeMaterial: m, count: e.quantity, price: e.price}
		switch {
		case !ok:
			return nil, txn.Errorf("Material %s ist nicht vorhanden", number)
		case m.Service:
			return nil, txn.Errorf("Material %s ist eine Dienstleistung und hat keinen Bestand", number)
		case m.Blocked && p.receipt(): // Abgänge bleiben erlaubt, etwa zum Verschrotten.
			return nil, txn.Errorf("Material %s ist gesperrt", number)
		case p.receipt():
			err = l.evaluate()
		default:
			err = (&stockRow{Material: number, Unit: m.Unit, Quantity: m.Stock}).checkFree(l.count)
		}
		if err != nil {
			return nil, err
		}
		lines = append(lines, l)
	}
	return lines, nil
}

func (p *scanProgram) freeInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	switch in.OK {
	case txn.OKBack:
		return p.toMenu(c)
	case txn.OKSave:
		return p.postFree(c, in)
	}
	code, number := in.Get("scan"), ""
	var step int64
	var err error
	if code != "" && in.OK != okDocs {
		if step, err = readStep(in); err != nil {
			return nil, err
		}
		if number, err = master.LookupScanned(c, code); err != nil {
			return nil, err
		}
		if number == "" && !p.receipt() {
			return nil, master.UnknownCode("scan", code)
		}
	}
	lines, err := p.readFree(c, in, number, step)
	if err != nil {
		return nil, err
	}
	d := freeDraft{in.Fields, lines}
	if step > 0 && number == "" { // Neue Ware: anlegen und danach weiterzählen
		s, err := p.unknown(c, code)
		if err == nil {
			p.draft = d
			p.draft.fields = maps.Clone(in.Fields)
			p.draft.fields["scan"] = ""
		}
		return s, err
	}
	if in.OK == okDocs {
		s, err := p.docsScreen(c)
		if err == nil {
			p.view, p.draft = scanDocs, d
		}
		return s, err
	}
	s := p.freeScreen(d)
	for _, l := range lines {
		if l.Number == number {
			return s.Msg("S", "%s %s: %s %s gezählt", l.Number, l.Description, short(l.count), l.Unit), nil
		}
	}
	return s.Msg("I", "Eingaben geprüft, noch nicht gebucht"), nil
}

func (p *scanProgram) postFree(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if err := pendingScan(in); err != nil {
		return nil, err
	}
	date, err := parseDate(in, "posting_date", "Buchungsdatum")
	if err != nil {
		return nil, err
	}
	if err := txn.Required("note", "Grund", in.Get("note")); err != nil {
		return nil, err
	}
	lines, err := p.readFree(c, in, "", 0)
	if err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return nil, txn.Errorf("Bitte mindestens eine Menge angeben")
	}
	// Erst sperren, dann bewerten: Der Durchschnitt darf sich bis zur Buchung nicht ändern.
	ids := make([]uuid.UUID, len(lines))
	for i, l := range lines {
		ids[i] = l.ID
	}
	if err := LockStock(c, ids, lines[0].valuation()); err != nil {
		return nil, err
	}
	if lines, err = p.readFree(c, in, "", 0); err != nil {
		return nil, err
	}
	m := &Movement{Kind: p.mode.free, Date: date, Reference: in.Get("reference"), Note: in.Get("note")}
	var free []string // Zugänge ohne Wert
	for _, l := range lines {
		if p.receipt() {
			if m.Currency != "" && m.Currency != l.valuation() {
				return nil, txn.Errorf("Die Materialien werden in verschiedenen Währungen bewertet (%s, %s). Bitte getrennt buchen", m.Currency, l.valuation())
			}
			if m.Currency = l.valuation(); l.value == 0 {
				free = append(free, l.Number)
			}
		}
		m.Lines = append(m.Lines, MovementLine{Material: l.ID, Description: l.Description, Unit: l.Unit, Quantity: l.count, Value: l.value})
	}
	if err := PostMovement(c, m); err != nil {
		return nil, err
	}
	s, err := p.docScreen(c, m.Number)
	if err != nil {
		return nil, err
	}
	p.view, p.doc, p.listed, p.draft = scanDoc, m.Number, false, newDraft()
	for _, number := range free {
		s.Msg("W", "Material %s geht mit Wert 0 zu", number)
	}
	return postedMsg(s, m.Kind, m.Number, m.GL), nil
}

// --- Belege ohne Auftrag ---

func (p *scanProgram) docsScreen(c *txn.Ctx) (*txn.Screen, error) {
	rows, err := c.Tx.Query(c, `SELECT x.number, to_char(x.posting_date, 'YYYYMMDD'), x.note, x.reference,
			replace((SELECT sum(value) FROM goods_movement_item i WHERE i.tenant_id = x.tenant_id AND i.movement_id = x.id)::text, '.', ','), x.currency,
			CASE WHEN EXISTS (SELECT 1 FROM goods_movement r WHERE r.tenant_id = x.tenant_id AND r.reversal_of = x.id) THEN 'REVERSED'
				WHEN x.reversal_of IS NOT NULL THEN 'REVERSAL' ELSE '' END
		FROM goods_movement x WHERE x.tenant_id = $1 AND x.kind = $2 ORDER BY x.seq DESC LIMIT $3`, c.TenantID, internalKinds[p.mode.free].db, maxHits)
	docs, err := collectText(rows, err, 7)
	if err != nil {
		return nil, err
	}
	for _, r := range docs {
		r[6], _ = flow.State(r[6] == "REVERSAL", r[6] == "REVERSED")
	}
	s := txn.NewScreen(p.mode.code+".DOCS", p.mode.title()).WithBack().Add(
		txn.Field{Name: "document_number", Label: "Nummer", Type: txn.Numc, Length: 20},
	).AddTable(txn.Table{Name: "documents", Title: "Gebucht (neueste zuerst)", Pickable: true, Rows: docs, Columns: []txn.Column{
		charCol("document_number", "Nummer", 120), {Field: "posting_date", Header: "Buchungsdatum", Type: txn.Date, Width: 110},
		charCol("note", "Grund", 260), charCol("reference", "Referenz", 140), decCol("amount", "Wert"), charCol("currency", "Währung", 80),
		charCol("status", "Status", 110)}}).Fn(txn.OKEnter, "Weiter", "✓", "recommended")
	if len(docs) == maxHits {
		s.Msg("I", "Es werden nur die neuesten %d Belege gezeigt. Ältere bitte mit ihrer Nummer öffnen", maxHits)
	}
	return s, nil
}

func (p *scanProgram) docsInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if in.OK == txn.OKBack {
		p.view = scanFree
		return p.freeScreen(p.draft), nil
	}
	number := in.Get("document_number")
	if in.OK == txn.OKPick {
		number = in.PickRow["document_number"]
	}
	if number == "" {
		return p.docsScreen(c)
	}
	s, err := p.docScreen(c, number)
	if err == nil {
		p.view, p.doc, p.listed = scanDoc, number, true
	}
	return s, err
}

func (p *scanProgram) docScreen(c *txn.Ctx, number string) (*txn.Screen, error) {
	s, err := internalScreen(c, p.mode.free, number)
	if err != nil {
		return nil, err
	}
	s.Fn(flow.Code, "Belegfluss", "🔗", "")
	for _, f := range s.Fields {
		if f.Name == "reversal_of" || f.Name == "reversed_by" {
			return s, nil
		}
	}
	return s.Fn(okReverse, "Stornieren", "⟲", "critical"), nil
}

func (p *scanProgram) docInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if p.flow.Active() {
		s, err := p.flow.Input(c, in)
		if s != nil || err != nil {
			return s, err
		}
		if s, err = p.docScreen(c, p.doc); err == nil {
			p.flow.Close()
		}
		return s, err
	}
	switch in.OK {
	case txn.OKBack:
		if !p.listed {
			p.view = scanFree
			return p.freeScreen(p.draft), nil
		}
		s, err := p.docsScreen(c)
		if err == nil {
			p.view = scanDocs
		}
		return s, err
	case flow.Code:
		return p.flow.Open(c, flow.Ref{Kind: p.mode.free, Number: p.doc})
	case okReverse:
		_, posted, err := p.movement(c)
		if err != nil {
			return nil, err
		}
		date := today()
		if posted.After(date) {
			date = posted
		}
		if err := c.Lock("goods_movement", p.doc); err != nil {
			return nil, err
		}
		p.view = scanCancel
		return p.cancelScreen(posted, txn.FormatDate(date)), nil
	}
	return p.docScreen(c, p.doc)
}

func (p *scanProgram) movement(c *txn.Ctx) (id uuid.UUID, posted time.Time, err error) {
	err = c.Tx.QueryRow(c, `SELECT id, posting_date FROM goods_movement WHERE tenant_id = $1 AND kind = $2 AND number = $3`,
		c.TenantID, internalKinds[p.mode.free].db, p.doc).Scan(&id, &posted)
	if errors.Is(err, pgx.ErrNoRows) {
		err = txn.Errorf("%s %s ist nicht vorhanden", p.mode.free.Text(), p.doc)
	}
	return
}

func (p *scanProgram) cancelScreen(posted time.Time, date string) *txn.Screen {
	return txn.NewScreen(p.mode.code+".CANCEL", txn.T("%s %s stornieren", p.mode.free.Text(), p.doc)).WithBack().Add(
		show("document_number", string(p.mode.free), txn.Char, p.doc),
		show("posting_date", "Buchungsdatum", txn.Date, txn.FormatDate(posted)),
		txn.Field{Name: "reversal_date", Label: "Stornodatum", Type: txn.Date, Length: 10, Required: true, Value: date},
	).Fn(okReverseYes, "Storno buchen", "⟲", "critical").
		Msg("W", "Es wird ein Gegenbeleg gebucht. Das lässt sich nicht zurücknehmen.")
}

func (p *scanProgram) cancelInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if in.OK == txn.OKBack {
		s, err := p.docScreen(c, p.doc)
		if err == nil {
			c.ReleaseLocks()
			p.view = scanDoc
		}
		return s, err
	}
	date, err := parseDate(in, "reversal_date", "Stornodatum")
	if err != nil {
		return nil, err
	}
	id, posted, err := p.movement(c)
	if err != nil {
		return nil, err
	}
	if in.OK != okReverseYes {
		return p.cancelScreen(posted, txn.FormatDate(date)), nil
	}
	r, err := ReverseMovement(c, id, date)
	if err != nil {
		return nil, err
	}
	s, err := p.docScreen(c, p.doc)
	if err != nil {
		return nil, err
	}
	c.ReleaseLocks()
	p.view = scanDoc
	return s.Msg("S", "%s %s wurde durch %s storniert", p.mode.free.Text(), p.doc, r.Number), nil
}
