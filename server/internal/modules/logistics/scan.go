package logistics

import (
	"strconv"
	"strings"

	"github.com/talvix/server/internal/modules/finance"
	"github.com/talvix/server/internal/modules/flow"
	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/modules/material"
	"github.com/talvix/server/internal/txn"
)

const okDocs = "DOCS"

// scanMode ist ein Vorgang, den ZSCAN anbietet. code ist zugleich das nötige Recht.
type scanMode struct {
	code string
	k    *kind     // Bewegung zu einem Auftrag, sonst nil
	free flow.Kind // Bewegung ohne Auftrag
	name string    // weder noch: Produkt nachschlagen oder anlegen
}

var scanModes = []*scanMode{
	{code: "MIGO", k: &goodsReceipt},
	{code: "VL01N", k: &goodsIssue},
	{code: "MB1C", free: flow.FreeReceipt},
	{code: "MB1A", free: flow.FreeIssue},
	productMode,
	{code: "MM01", name: "Produkt anlegen"},
}

var productMode = &scanMode{code: "MM03", name: "Produkt nachschlagen"}

func (m *scanMode) title() string {
	if m.k != nil {
		return string(m.k.flow) + " zu " + m.k.orderName
	}
	return string(m.free) + m.name
}

type scanView int

const (
	scanMenu   scanView = iota
	scanOrders          // Auftrag wählen
	scanCount           // zum Auftrag zählen
	scanPosted          // gebuchter Beleg zum Auftrag, geführt von program
	scanFree            // ohne Auftrag zählen
	scanDocs            // Belege ohne Auftrag
	scanDoc
	scanCancel
	scanProduct // Material zum Code
	scanCreate  // Material anlegen, auch aus scanFree
)

// scanProgram ist ZSCAN: erst den Vorgang wählen, dann scannen. MB1C und MB1A beginnen
// mit direct sofort beim Scannen ohne Auftrag. Jeder Scan ist ein Dialogschritt, gebucht
// wird erst mit „Buchen".
type scanProgram struct {
	code   string
	direct bool
	mode   *scanMode
	view   scanView
	search string
	order  *order
	posted *program
	draft  freeDraft // Erfassung ohne Auftrag, während Belege angesehen werden
	doc    string    // gezeigter Beleg ohne Auftrag
	listed bool      // aus der Belegliste geöffnet
	flow   flow.Pane

	product string // gezeigtes Material
	labels  material.Labels
}

func (p *scanProgram) Start(c *txn.Ctx) (*txn.Screen, error) {
	if err := finance.EnsureDefaults(c); err != nil {
		return nil, err
	}
	if p.direct {
		p.view, p.draft = scanFree, newDraft()
		return p.freeScreen(p.draft), nil
	}
	return p.menuScreen(c)
}

func (p *scanProgram) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	// Die Laufzeit prüft nur das Recht auf ZSCAN, gebucht wird mit dem Recht des Vorgangs.
	if p.mode != nil && !p.direct {
		ok, err := p.mode.allowed(c)
		if err != nil {
			return nil, err
		}
		if !ok {
			s, err := p.toMenu(c)
			if err != nil {
				return nil, err
			}
			return s.Msg("E", "Die Berechtigung für diesen Vorgang fehlt"), nil
		}
	}
	switch p.view {
	case scanOrders:
		return p.ordersInput(c, in)
	case scanCount:
		return p.countInput(c, in)
	case scanPosted:
		if in.OK == txn.OKBack && p.posted.view == viewDoc && !p.posted.flow.Active() {
			return p.toOrders(c)
		}
		return p.posted.Input(c, in)
	case scanFree:
		return p.freeInput(c, in)
	case scanDocs:
		return p.docsInput(c, in)
	case scanDoc:
		return p.docInput(c, in)
	case scanCancel:
		return p.cancelInput(c, in)
	case scanProduct:
		return p.productInput(c, in)
	case scanCreate:
		return p.createInput(c, in)
	}
	return p.menuInput(c, in)
}

// --- Vorgang wählen ---

func (m *scanMode) allowed(c *txn.Ctx) (bool, error) { return c.Allowed(m.code) }

func (p *scanProgram) menuScreen(c *txn.Ctx) (*txn.Screen, error) {
	t := txn.Table{Name: "modes", Title: "Was möchten Sie erfassen?", Pickable: true, FixedRows: true, Rows: [][]string{}, Columns: []txn.Column{
		charCol("title", "Vorgang", 320), charCol("code", "Code", 90)}}
	for _, m := range scanModes {
		ok, err := m.allowed(c)
		if err != nil {
			return nil, err
		}
		if ok {
			t.Rows = append(t.Rows, []string{txn.Label(m.title()), m.code})
		}
	}
	s := txn.NewScreen("ZSCAN.1", "Ware scannen")
	lookup, err := productMode.allowed(c)
	if err != nil {
		return nil, err
	}
	if lookup {
		s.Add(scanField()) // ein Code ohne Vorgang zeigt sein Produkt
	}
	s.AddTable(t)
	if len(t.Rows) == 0 {
		s.Msg("W", "Dafür fehlen Ihnen Rechte. Nötig ist mindestens eines auf MIGO, VL01N, MB1C, MB1A, MM03 oder MM01")
	}
	return s, nil
}

func (p *scanProgram) toMenu(c *txn.Ctx) (*txn.Screen, error) {
	s, err := p.menuScreen(c)
	if err == nil {
		c.ReleaseLocks()
		*p = scanProgram{code: p.code}
	}
	return s, err
}

func (p *scanProgram) menuInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if in.OK == txn.OKPick {
		for _, m := range scanModes {
			if m.code != in.PickRow["code"] {
				continue
			}
			ok, err := m.allowed(c)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, txn.Errorf("Die Berechtigung für diesen Vorgang fehlt")
			}
			if m.free != "" {
				p.mode, p.view, p.draft = m, scanFree, newDraft()
				return p.freeScreen(p.draft), nil
			}
			if m.k == nil {
				s, err := (&scanProgram{mode: m}).productScreen(c, "")
				if err == nil {
					p.mode, p.view, p.product = m, scanProduct, ""
				}
				return s, err
			}
			s, err := ordersScreen(c, m, "")
			if err == nil {
				p.mode, p.view, p.search = m, scanOrders, ""
			}
			return s, err
		}
	}
	if in.Get("scan") != "" {
		ok, err := productMode.allowed(c)
		if err != nil {
			return nil, err
		}
		if ok {
			next := &scanProgram{code: p.code, mode: productMode, view: scanProduct}
			s, err := next.productInput(c, txn.Input{OK: txn.OKEnter, Fields: in.Fields})
			if err == nil {
				*p = *next
			}
			return s, err
		}
	}
	return p.menuScreen(c)
}

// --- Zum Auftrag ---

func ordersScreen(c *txn.Ctx, m *scanMode, search string) (*txn.Screen, error) {
	k := m.k
	pattern := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search) + "%"
	orders, err := openOrders(c, k, pattern)
	if err != nil {
		return nil, err
	}
	t := txn.Table{Name: "orders", Title: "Offen", Pickable: true, Rows: [][]string{}, Columns: []txn.Column{
		charCol("order_number", k.orderName, 130), charCol("partner_name", "Name", 240),
		{Field: "due", Header: "Nächster Liefertermin", Type: txn.Date, Width: 150}, charCol("open_items", "Offene Positionen", 130)}}
	for _, o := range orders {
		t.Rows = append(t.Rows, []string{o[0], o[3], o[7], o[6]})
	}
	s := txn.NewScreen("ZSCAN."+k.code, m.title()).WithBack().Add(
		txn.Field{Name: "order_number", Label: k.orderName, Type: txn.Char, Length: 20, Scan: txn.ScanEnter},
		txn.Field{Name: "search", Label: "Suche (Nummer, " + k.partnerName + ")", Type: txn.Char, Length: 80, Value: search},
	).AddTable(t).Fn(txn.OKEnter, "Weiter", "✓", "recommended")
	if len(orders) == maxHits {
		s.Msg("I", "Je Liste werden höchstens die neuesten %d Belege gezeigt. Bitte Suche eingrenzen", maxHits)
	}
	if len(orders) == 0 {
		s.Msg("I", "Es ist nichts zu liefern")
	}
	return s, nil
}

func (p *scanProgram) toOrders(c *txn.Ctx) (*txn.Screen, error) {
	s, err := ordersScreen(c, p.mode, p.search)
	if err == nil {
		c.ReleaseLocks()
		p.view, p.order, p.posted = scanOrders, nil, nil
	}
	return s, err
}

func (p *scanProgram) ordersInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if in.OK == txn.OKBack {
		return p.toMenu(c)
	}
	number, search := in.Get("order_number"), in.Get("search")
	if in.OK == txn.OKPick {
		number = in.PickRow["order_number"]
	}
	if number == "" {
		s, err := ordersScreen(c, p.mode, search)
		if err == nil {
			p.search = search
		}
		return s, err
	}
	o, err := (&program{k: p.mode.k}).openOrder(c, number)
	if err != nil {
		return nil, err
	}
	p.view, p.order, p.search = scanCount, o, search
	return countScreen(p.mode.k, o, map[string]string{"step": "1", "posting_date": txn.FormatDate(today())}, nil), nil
}

// short ist eine Menge ohne überflüssige Nachkommastellen: 3 statt 3,000.
func short(v int64) string {
	return strings.TrimSuffix(strings.TrimRight(qty(v), "0"), ",")
}

func scanField() txn.Field {
	return txn.Field{Name: "scan", Label: "Barcode oder Materialnummer", Type: txn.Char, Length: 80, Help: master.HelpMaterial, Scan: txn.ScanSeries}
}

func stepField(f map[string]string) txn.Field {
	return txn.Field{Name: "step", Label: "Menge je Scan", Type: txn.Dec, Length: 14, Decimals: 3, Required: true, Value: f["step"]}
}

func dateField(f map[string]string) txn.Field {
	return txn.Field{Name: "posting_date", Label: "Buchungsdatum", Type: txn.Date, Length: 10, Required: true, Value: f["posting_date"]}
}

// readStep liest die Menge je Scan.
func readStep(in txn.Input) (int64, error) {
	step, err := txn.ParseDecimal("Menge je Scan", in.Get("step"), 3)
	if err != nil {
		return 0, txn.FieldErrorf("step", "%s", err)
	}
	if step == 0 {
		return 0, txn.FieldErrorf("step", "Menge je Scan muss größer als 0 sein")
	}
	return step, nil
}

// pendingScan verhindert, dass ein eingetippter, noch nicht gezählter Code beim Buchen verloren geht.
func pendingScan(in txn.Input) error {
	if code := in.Get("scan"); code != "" {
		return txn.FieldErrorf("scan", "„%s“ ist noch nicht gezählt. Bitte mit der Eingabetaste übernehmen oder das Feld leeren", code)
	}
	return nil
}

func countScreen(k *kind, o *order, f map[string]string, counted map[int]int64) *txn.Screen {
	s := txn.NewScreen("ZSCAN."+k.code+".POST", txn.T("%s zu %s %s", k.flow.Text(), k.name(o.Type).Text(), o.Number)).WithBack().Add(
		scanField(), stepField(f),
		show("order_number", string(k.name(o.Type)), txn.Char, o.Number), show("partner_name", k.partnerName, txn.Char, o.PartnerName),
		dateField(f),
		txn.Field{Name: "reference", Label: "Lieferschein", Type: txn.Char, Length: 40, Value: f["reference"], Scan: txn.ScanFill},
		txn.Field{Name: "note", Label: "Notiz", Type: txn.Text, Length: 1000, Value: f["note"]},
	)
	t := txn.Table{Name: "items", Title: "Offene Positionen", Editable: true, FixedRows: true, Rows: [][]string{}, Columns: []txn.Column{
		charCol("pos", "Pos", 60), charCol("material", "Material", 130), charCol("description", "Bezeichnung", 240),
		inputCol("quantity", "Gezählt", 3), decCol("open", "Offen"), charCol("unit", "Einheit", 80)}}
	if !k.receipt() {
		t.Columns = append(t.Columns, decCol("free", "Freier Bestand"))
	}
	for i := range o.Items {
		it := &o.Items[i]
		open := it.open(k)
		if open <= 0 {
			continue
		}
		quantity := ""
		if n := counted[it.Pos]; n > 0 {
			quantity = short(n)
		}
		row := []string{strconv.Itoa(it.Pos), it.Material, it.Description, quantity, short(open), it.Unit}
		if !k.receipt() {
			row = append(row, short(it.Free))
		}
		t.Rows = append(t.Rows, row)
	}
	return s.AddTable(t).Fn(txn.OKEnter, "Zählen", "✓", "").Fn(txn.OKSave, "Buchen", "💾", "recommended")
}

func (p *scanProgram) countInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if in.OK == txn.OKBack {
		return p.toOrders(c)
	}
	k, save := p.mode.k, in.OK == txn.OKSave
	o, err := loadOrder(c, k, p.order.Number, save)
	if err != nil {
		return nil, err
	}
	if o.Version != p.order.Version {
		return nil, txn.Errorf("%s %s wurde inzwischen geändert. Bitte zurückgehen und neu öffnen", k.name(o.Type).Text(), o.Number)
	}
	post := &program{k: k}
	if save {
		if err := pendingScan(in); err != nil {
			return nil, err
		}
		r, _, err := post.evaluate(c, o, in, true)
		if err != nil {
			return nil, err
		}
		d, err := postMovement(c, k, o, r)
		if err != nil {
			return nil, err
		}
		s, d, err := post.reload(c, d.Number)
		if err != nil {
			return nil, err
		}
		c.ReleaseLocks()
		post.view, post.doc = viewDoc, d
		p.view, p.posted, p.order = scanPosted, post, nil
		return postedMsg(s, d.kind(), d.Number, d.GL), nil
	}

	counted, positions := map[int]int64{}, map[int]*position{}
	for i := range o.Items {
		positions[o.Items[i].Pos] = &o.Items[i]
	}
	for _, e := range in.Rows["items"] {
		pos, convErr := strconv.Atoi(e["pos"])
		it := positions[pos]
		if _, dup := counted[pos]; convErr != nil || it == nil || dup {
			return nil, txn.Errorf("Position %s ist im Beleg nicht vorhanden oder doppelt", e["pos"])
		}
		l, _, err := post.line(it, e, nil)
		if err != nil {
			return nil, err
		}
		counted[pos] = l.quantity
	}
	code := in.Get("scan")
	if code == "" {
		p.order = o
		return countScreen(k, o, in.Fields, counted).Msg("I", "Eingaben geprüft, noch nicht gebucht"), nil
	}
	step, err := readStep(in)
	if err != nil {
		return nil, err
	}
	number, err := master.FindScanned(c, "scan", code)
	if err != nil {
		return nil, err
	}
	hit, total, open, err := o.count(k, number, step, counted)
	if err != nil {
		return nil, err
	}
	p.order = o
	return countScreen(k, o, in.Fields, counted).Msg("S", "%s %s: %s von %s %s gezählt", hit.Material, hit.Description, short(total), short(open), hit.Unit), nil
}

// count verteilt eine gescannte Menge der Reihe nach auf die offenen Positionen des Materials.
func (o *order) count(k *kind, material string, step int64, counted map[int]int64) (hit *position, total, open int64, err error) {
	for i := range o.Items {
		it := &o.Items[i]
		rest := it.open(k)
		if it.Material != material || rest <= 0 {
			continue
		}
		take := min(step, max(rest-counted[it.Pos], 0))
		if take > 0 || hit == nil {
			hit = it
		}
		counted[it.Pos] += take
		step -= take
		total, open = total+counted[it.Pos], open+rest
	}
	switch {
	case hit == nil:
		err = txn.FieldErrorf("scan", "Material %s ist in %s %s nicht offen", material, k.name(o.Type).Text(), o.Number)
	case step > 0:
		err = txn.FieldErrorf("scan", "Material %s: Offen sind nur %s %s, mehr lässt sich nicht erfassen", material, short(open), hit.Unit)
	}
	return hit, total, open, err
}

// postedMsg ergänzt die Erfolgsmeldung nach dem Buchen.
func postedMsg(s *txn.Screen, k flow.Kind, number, gl string) *txn.Screen {
	if gl == "" {
		return s.Msg("S", "%s %s gebucht, ohne Buchungsbeleg, weil kein Wert anfällt", k.Text(), number)
	}
	return s.Msg("S", "%s %s gebucht, Buchungsbeleg %s", k.Text(), number, gl)
}
