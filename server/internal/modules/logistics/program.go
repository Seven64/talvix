package logistics

import (
	"strconv"
	"strings"

	"github.com/talvix/server/internal/archive"
	"github.com/talvix/server/internal/modules/finance"
	"github.com/talvix/server/internal/modules/flow"
	"github.com/talvix/server/internal/txn"
)

const (
	okReverse    = "STORNO"
	okReverseYes = "STORNO_OK"
)

type view int

const (
	viewEntry view = iota
	viewPost
	viewDoc
	viewCancel
	viewAttach
	viewIssue
	viewUpload
	viewIncoming
)

// program ist MIGO, MIRO, VL01N oder VF01.
type program struct {
	k        *kind
	view     view
	search   string
	reversed bool   // stornierte Rechnungen anzeigen
	order    *order // Stand der Buchungsmaske
	shown    map[int]row
	doc      *doc
	files    int       // Zahl der Anlagen in der Beleganzeige
	incoming *incoming // eingelesene E-Rechnung, nur MIRO
	flow     flow.Pane
}

// row sind die Eingaben einer Position, wie sie angezeigt werden.
type row struct{ quantity, amount, tax, final string }

var finalOptions = []txn.Option{{Value: "", Text: txn.T("Nein")}, {Value: "J", Text: txn.T("Ja")}}

func (p *program) Start(c *txn.Ctx) (*txn.Screen, error) {
	if err := finance.EnsureDefaults(c); err != nil {
		return nil, err
	}
	return p.entryScreen(c, "", false)
}

func (p *program) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if p.flow.Active() {
		s, err := p.flow.Input(c, in)
		if s != nil || err != nil {
			return s, err
		}
		if s, err = p.docView(c, p.doc); err == nil {
			p.flow.Close()
		}
		return s, err
	}
	switch p.view {
	case viewPost:
		return p.postInput(c, in)
	case viewDoc:
		return p.docInput(c, in)
	case viewCancel:
		return p.cancelInput(c, in)
	case viewAttach:
		return p.attachInput(c, in)
	case viewIssue:
		return p.issueInput(c, in)
	case viewUpload:
		return p.uploadInput(c, in)
	case viewIncoming:
		return p.incomingInput(c, in)
	}
	return p.entryInput(c, in)
}

// --- Einstieg ---

func (p *program) entryScreen(c *txn.Ctx, search string, reversed bool) (*txn.Screen, error) {
	k := p.k
	pattern := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search) + "%"
	orders, err := openOrders(c, k, pattern)
	if err != nil {
		return nil, err
	}
	docs, err := recentDocs(c, k, pattern, reversed)
	if err != nil {
		return nil, err
	}
	s := txn.NewScreen(k.code+".ENTRY", string(k.flow)+" zu "+k.orderName).Add(
		txn.Field{Name: "order_number", Label: k.orderName, Type: txn.Numc, Length: 20},
		txn.Field{Name: "document_number", Label: string(k.flow) + " anzeigen", Type: txn.Numc, Length: 20},
		txn.Field{Name: "search", Label: "Suche (Nummer, " + k.partnerName + ")", Type: txn.Char, Length: 80, Value: search},
	)
	if k.invoice {
		s.Add(finance.ReversedField(reversed))
	}
	if k.buying() {
		s.Fn(okRead, "E-Rechnung einlesen", "📥", "")
	}
	backlog := []txn.Column{charCol("open_items", "Offene Positionen", 130)}
	if k.invoice {
		backlog = append(backlog, charCol("order_type", "Belegart", 170))
	} else {
		backlog = append(backlog, txn.Column{Field: "due", Header: "Nächster Liefertermin", Type: txn.Date, Width: 150},
			txn.Column{Field: "overdue", Header: "Rückstand (Tage)", Type: txn.Char, Width: 130, Align: "right"})
	}
	s.AddTable(
		txn.Table{Name: "orders", Title: "Offen", Pickable: true, Rows: orders, Columns: append([]txn.Column{
			charCol("order_number", k.orderName, 130), {Field: "order_date", Header: "Belegdatum", Type: txn.Date, Width: 100},
			charCol("partner", k.partnerName, 100), charCol("partner_name", "Name", 240), decCol("total", "Gesamtwert"), charCol("currency", "Währung", 80)}, backlog...)},
		txn.Table{Name: "documents", Title: "Gebucht (neueste zuerst)", Pickable: true, Rows: docs, Columns: []txn.Column{
			charCol("document_number", "Nummer", 120), {Field: "posting_date", Header: "Buchungsdatum", Type: txn.Date, Width: 110},
			charCol("order_number", k.orderName, 130), charCol("partner_name", "Name", 220), charCol("reference", "Referenz", 140),
			decCol("amount", "Betrag"), charCol("currency", "Währung", 80), charCol("status", "Status", 110)}},
	)
	if len(orders) == maxHits || len(docs) == maxHits {
		s.Msg("I", "Je Liste werden höchstens die neuesten %d Belege gezeigt. Bitte Suche eingrenzen", maxHits)
	}
	if len(orders) == 0 {
		if k.invoice {
			s.Msg("I", "Es ist nichts zu berechnen")
		} else {
			s.Msg("I", "Es ist nichts zu liefern")
		}
	}
	return s, nil
}

func (p *program) entryInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	number, document, search := in.Get("order_number"), in.Get("document_number"), in.Get("search")
	reversed := finance.ShowReversed(in)
	if in.OK == okRead && p.k.buying() {
		p.view, p.search, p.reversed = viewUpload, search, reversed
		return uploadScreen(), nil
	}
	if in.OK == txn.OKPick {
		number, document = "", ""
		if in.PickTable == "orders" {
			number = in.PickRow["order_number"]
		} else {
			document = in.PickRow["document_number"]
		}
	}
	switch {
	case number != "" && document != "":
		return nil, txn.Errorf("Bitte entweder %s oder %s angeben", txn.Label(p.k.orderName), p.k.flow.Text())
	case document != "":
		d, err := loadDoc(c, p.k, document)
		if err != nil {
			return nil, err
		}
		s, err := p.docView(c, d)
		if err == nil {
			p.view, p.doc, p.search = viewDoc, d, search
			p.reversed = reversed
		}
		return s, err
	case number != "":
		o, err := loadOrder(c, p.k, number, false)
		if err != nil {
			return nil, err
		}
		if err := c.Lock(p.k.table, o.Number); err != nil {
			return nil, err
		}
		// Erst der Stand nach dem Sperren ist verlässlich.
		if o, err = loadOrder(c, p.k, number, false); err != nil {
			return nil, err
		}
		if err := p.postable(o); err != nil {
			return nil, err
		}
		rows := map[int]row{}
		for _, it := range o.Items {
			if open := it.open(p.k); open > 0 {
				r := row{quantity: qty(open), tax: p.k.taxCode}
				if o.credit() {
					r.tax = it.TaxCode
				}
				if p.k.invoice {
					r.amount = money(it.billValue(p.k, open))
				}
				rows[it.Pos] = r
			}
		}
		t := money(0)
		f := map[string]string{"document_date": txn.FormatDate(today()), "posting_date": txn.FormatDate(today()), "net": t, "tax": t, "gross": t}
		s, err := p.postScreen(c, o, f, rows)
		if err == nil {
			p.view, p.order, p.shown, p.search = viewPost, o, rows, search
			p.reversed = reversed
		}
		return s, err
	}
	s, err := p.entryScreen(c, search, reversed)
	if err == nil {
		p.search, p.reversed = search, reversed
	}
	return s, err
}

func (p *program) postable(o *order) error {
	if o.Status != "OPEN" {
		return txn.FieldErrorf("order_number", "%s %s ist storniert", p.k.name(o.Type).Text(), o.Number)
	}
	switch {
	case p.k == &goodsIssue && o.Type == flow.TypeReturn:
		return txn.FieldErrorf("order_number", "%s %s: Den Wareneingang der Retoure bitte in ZRET buchen", p.k.name(o.Type).Text(), o.Number)
	case p.k == &goodsReturn && o.Type != flow.TypeReturn, p.k == &goodsIssue && o.credit():
		return txn.FieldErrorf("order_number", "%s %s hat keine Warenbewegung dieser Art", p.k.name(o.Type).Text(), o.Number)
	}
	for i := range o.Items {
		if o.Items[i].open(p.k) > 0 {
			return nil
		}
	}
	if p.k.invoice {
		return txn.FieldErrorf("order_number", "%s %s: Es gibt keine gelieferte Menge, die noch zu berechnen ist", p.k.name(o.Type).Text(), o.Number)
	}
	return txn.FieldErrorf("order_number", "%s %s ist vollständig geliefert", p.k.name(o.Type).Text(), o.Number)
}

// back zeigt die Einstiegsmaske und gibt Sperren frei.
func (p *program) back(c *txn.Ctx) (*txn.Screen, error) {
	s, err := p.entryScreen(c, p.search, p.reversed)
	if err != nil {
		return nil, err
	}
	c.ReleaseLocks()
	*p = program{k: p.k, search: p.search, reversed: p.reversed}
	return s, nil
}

// --- Buchen ---

func (p *program) postScreen(c *txn.Ctx, o *order, f map[string]string, rows map[int]row) (*txn.Screen, error) {
	k, flowKind := p.k, p.k.flow
	if k.invoice && o.credit() {
		flowKind = flow.CreditNote
	}
	s := txn.NewScreen(k.code+".POST", txn.T("%s zu %s %s", flowKind.Text(), k.name(o.Type).Text(), o.Number)).WithBack().Add(
		show("order_number", string(k.name(o.Type)), txn.Char, o.Number),
		show("partner", k.partnerName, txn.Char, o.Partner),
		show("partner_name", "Name", txn.Char, o.PartnerName),
		show("currency", "Währung", txn.Char, o.Currency),
	)
	if k.invoice {
		s.Add(txn.Field{Name: "document_date", Label: "Rechnungsdatum", Type: txn.Date, Length: 10, Required: true, Value: f["document_date"]})
	}
	s.Add(txn.Field{Name: "posting_date", Label: "Buchungsdatum", Type: txn.Date, Length: 10, Required: true, Value: f["posting_date"]})
	if k.buying() {
		s.Add(txn.Field{Name: "reference", Label: "Rechnungsnummer des Lieferanten", Type: txn.Char, Length: 40, Required: true, Value: f["reference"]},
			txn.Field{Name: "gross_check", Label: "Rechnungsbetrag brutto (Kontrolle)", Type: txn.Dec, Length: 20, Decimals: 2, Value: f["gross_check"]})
	} else if !k.invoice {
		s.Add(txn.Field{Name: "reference", Label: "Lieferschein", Type: txn.Char, Length: 40, Value: f["reference"]})
	}
	if k == &customerInvoice {
		s.Add(formatField(f["invoice_format"]))
	}
	s.Add(txn.Field{Name: "note", Label: "Notiz", Type: txn.Text, Length: 1000, Value: f["note"]})

	cols := []txn.Column{charCol("pos", "Pos", 60), charCol("material", "Material", 130), charCol("description", "Bezeichnung", 240)}
	if k.invoice {
		cols = append(cols, decCol("moved", "Geliefert"), decCol("billed", "Berechnet"))
	} else {
		cols = append(cols, decCol("ordered", "Auftragsmenge"), decCol("moved", "Geliefert"))
	}
	cols = append(cols, decCol("open", "Offen"), inputCol("quantity", "Menge", 3), charCol("unit", "Einheit", 80))
	switch {
	case k.invoice:
		amount := decCol("amount", "Netto")
		if k.buying() {
			amount = inputCol("amount", "Netto", 2)
		}
		codes, err := invoiceTaxCodes(c, k, o)
		if err != nil {
			return nil, err
		}
		tax := txn.Column{Field: "tax_code", Header: "Steuer", Type: txn.Select, Width: 160, Editable: true, Length: 10}
		for _, t := range codes {
			tax.Options = append(tax.Options, txn.Option{Value: t.Code, Text: t.Text()})
		}
		if o.credit() { // Es gilt das Kennzeichen der Faktura.
			tax.Editable, tax.Type, tax.Options = false, txn.Char, nil
			s.Msg("I", "Es wird eine Rechnungskorrektur gebucht: Beträge erscheinen im Beleg negativ")
		}
		cols = append(cols, decCol("price", "Preis"), amount, tax)
		s.Add(show("net", "Netto", txn.Dec, f["net"]), show("tax", "Steuer", txn.Dec, f["tax"]), show("gross", "Brutto", txn.Dec, f["gross"]))
	case k.receipt():
		cols = append(cols, decCol("price", "Preis"))
	default:
		cols = append(cols, decCol("free", "Freier Bestand"))
	}
	if !k.invoice {
		cols = append(cols, txn.Column{Field: "final", Header: "Endlieferung", Type: txn.Select, Width: 110, Editable: true, Options: finalOptions})
	}
	cols = append(cols, charCol("state", "Status", 200))
	t := txn.Table{Name: "items", Title: "Offene Positionen", Editable: true, FixedRows: true, Rows: [][]string{}, Columns: cols}
	for i := range o.Items {
		it := &o.Items[i]
		open := it.open(k)
		if open <= 0 {
			continue
		}
		r := rows[it.Pos]
		values := map[string]string{"pos": strconv.Itoa(it.Pos), "material": it.Material, "description": it.Description, "unit": it.Unit,
			"ordered": qty(it.Ordered), "moved": qty(it.Moved), "billed": qty(it.Billed), "open": qty(open), "price": money(it.Price),
			"quantity": r.quantity, "amount": r.amount, "tax_code": r.tax, "free": qty(it.Free),
			"final": r.final, "state": it.state()}
		cells := make([]string, len(cols))
		for n, col := range cols {
			cells[n] = values[col.Field]
		}
		t.Rows = append(t.Rows, cells)
	}
	return s.AddTable(t).Fn(txn.OKSave, "Buchen", "💾", "recommended"), nil
}

func (p *program) postInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if in.OK == txn.OKBack {
		return p.back(c)
	}
	save := in.OK == txn.OKSave
	o, err := loadOrder(c, p.k, p.order.Number, save)
	if err != nil {
		return nil, err
	}
	if o.Version != p.order.Version {
		return nil, txn.Errorf("%s %s wurde inzwischen geändert. Bitte zurückgehen und neu öffnen", p.k.name(o.Type).Text(), o.Number)
	}
	r, rows, err := p.evaluate(c, o, in, save)
	if err != nil {
		return nil, err
	}
	warnings := []string{}
	if p.k.buying() {
		for _, l := range r.lines {
			if d := l.net - l.pos.clearing(l.quantity); d != 0 {
				warnings = append(warnings, txn.T("Position %d: Abweichung vom Wareneingangswert %s %s, wird als Preisdifferenz gebucht", l.pos.Pos, money(d), o.Currency))
			}
		}
	}
	if !save {
		s, err := p.postScreen(c, o, in.Fields, rows)
		if err != nil {
			return nil, err
		}
		p.order, p.shown = o, rows
		for _, w := range warnings {
			s.Msg("W", "%s", w)
		}
		return s.Msg("I", "Eingaben geprüft, noch nicht gebucht"), nil
	}

	post := postMovement
	if p.k.invoice {
		post = postInvoice
	}
	d, err := post(c, p.k, o, r)
	if err != nil {
		return nil, err
	}
	if p.k == &customerInvoice {
		notes, err := Issue(c, d.Number, in.Get("invoice_format"))
		if err != nil {
			return nil, err
		}
		warnings = append(warnings, notes...)
	}
	if p.incoming != nil {
		if err := p.incoming.archive(c, d); err != nil {
			return nil, err
		}
	}
	s, d, err := p.reload(c, d.Number)
	if err != nil {
		return nil, err
	}
	c.ReleaseLocks()
	p.view, p.doc, p.order, p.shown, p.incoming = viewDoc, d, nil, nil, nil
	for _, w := range warnings {
		s.Msg("W", "%s", w)
	}
	if d.GL == "" {
		return s.Msg("S", "%s %s gebucht, ohne Buchungsbeleg, weil kein Wert anfällt", d.kind().Text(), d.Number), nil
	}
	return s.Msg("S", "%s %s gebucht, Buchungsbeleg %s", d.kind().Text(), d.Number, d.GL), nil
}

// evaluate prüft die Eingaben gegen den frisch gelesenen Auftrag. strict verlangt
// alle Pflichtangaben. Der Zustand des Programms bleibt unberührt.
func (p *program) evaluate(c *txn.Ctx, o *order, in txn.Input, strict bool) (r request, rows map[int]row, err error) {
	k := p.k
	rows = map[int]row{}
	r.reference, r.note = in.Get("reference"), in.Get("note")
	if r.postingDate, err = parseDate(in, "posting_date", "Buchungsdatum"); err != nil {
		return
	}
	in.Fields["posting_date"], r.documentDate = txn.FormatDate(r.postingDate), r.postingDate
	taxCodes := map[string]finance.TaxCode{}
	if k.invoice {
		if r.documentDate, err = parseDate(in, "document_date", "Rechnungsdatum"); err != nil {
			return
		}
		in.Fields["document_date"] = txn.FormatDate(r.documentDate)
		codes, err := invoiceTaxCodes(c, k, o)
		if err != nil {
			return r, nil, err
		}
		for _, t := range codes {
			taxCodes[t.Code] = t
		}
	}
	if k.buying() && strict {
		if err = txn.Required("reference", "Rechnungsnummer des Lieferanten", r.reference); err != nil {
			return
		}
	}

	positions := map[int]*position{}
	for i := range o.Items {
		positions[o.Items[i].Pos] = &o.Items[i]
	}
	for _, e := range in.Rows["items"] {
		pos, convErr := strconv.Atoi(e["pos"])
		it := positions[pos]
		if _, dup := rows[pos]; convErr != nil || it == nil || dup {
			return r, nil, txn.Errorf("Position %s ist im Beleg nicht vorhanden oder doppelt", e["pos"])
		}
		l, shown, err := p.line(it, e, taxCodes)
		if err != nil {
			return r, nil, err
		}
		rows[pos] = shown
		if l.quantity > 0 {
			r.lines = append(r.lines, l)
		}
	}
	if len(r.lines) == 0 {
		return r, nil, txn.Errorf("Bitte mindestens eine Menge angeben")
	}
	if k.invoice {
		net, tax, _, _, err := computeTaxes(c, o, r.lines)
		if err != nil {
			return r, nil, err
		}
		in.Fields["net"], in.Fields["tax"], in.Fields["gross"] = money(net), money(tax), money(net+tax)
		if check := in.Get("gross_check"); check != "" {
			want, err := txn.ParseDecimal("Rechnungsbetrag", check, 2)
			if err != nil {
				return r, nil, txn.FieldErrorf("gross_check", "%s", err)
			}
			if want != net+tax {
				return r, nil, txn.FieldErrorf("gross_check", "Rechnungsbetrag %s stimmt nicht mit der Summe %s überein (Netto %s, Steuer %s)",
					money(want), money(net+tax), money(net), money(tax))
			}
			in.Fields["gross_check"] = money(want)
		}
	}
	return r, rows, nil
}

// line prüft eine Position; leere Menge oder 0 heißt: nicht buchen.
func (p *program) line(it *position, e map[string]string, codes map[string]finance.TaxCode) (l requestLine, shown row, err error) {
	where := txn.T("Position %d", it.Pos)
	l.pos = it
	if l.quantity, err = txn.ParseDecimal(txn.T("%s, %s", where, txn.Label("Menge")), e["quantity"], 3); err != nil {
		return
	}
	shown = row{quantity: qty(l.quantity), tax: e["tax_code"], final: e["final"]}
	if err = txn.OneOf("", "Endlieferung", shown.final, finalOptions); err != nil {
		return
	}
	if l.quantity == 0 {
		shown.quantity, shown.amount = "", ""
		if shown.final != "" {
			err = txn.Errorf("%s: Endlieferung braucht eine Menge. Ohne Lieferung den Rest bitte im Auftrag schließen", where)
		}
		return
	}
	if open := max(it.open(p.k), 0); l.quantity > open {
		switch {
		case p.k.invoice:
			err = txn.Errorf("%s: Es lassen sich nur gelieferte, noch nicht berechnete Mengen berechnen, offen sind %s %s", where, qty(open), it.Unit)
		case p.k.receipt():
			err = txn.Errorf("%s: Überlieferung ist nicht erlaubt, offen sind %s %s", where, qty(open), it.Unit)
		default:
			err = txn.Errorf("%s: Offen sind nur %s %s", where, qty(open), it.Unit)
		}
		return
	}
	if !p.k.invoice {
		l.final = shown.final != "" && l.quantity < it.open(p.k)
		return
	}
	if it.Type != flow.TypeStandard {
		e["tax_code"], shown.tax = it.TaxCode, it.TaxCode
	}
	var known bool
	if l.tax, known = codes[e["tax_code"]]; !known {
		err = txn.Errorf("%s: bitte ein Steuerkennzeichen aus der Liste wählen", where)
		return
	}
	l.net = it.billValue(p.k, l.quantity)
	// Ein selbst eingetragener Betrag gilt; ein nur vorgeschlagener folgt der Menge.
	before := p.shown[it.Pos]
	if a := e["amount"]; p.k.buying() && a != "" && (a != before.amount || shown.quantity == before.quantity) {
		if l.net, err = txn.ParseDecimal(txn.T("%s, %s", where, txn.Label("Netto")), a, 2); err != nil {
			return
		}
	}
	shown.amount = money(l.net)
	return
}

// --- Beleg ---

func (p *program) reload(c *txn.Ctx, number string) (*txn.Screen, *doc, error) {
	d, err := loadDoc(c, p.k, number)
	if err != nil {
		return nil, nil, err
	}
	s, err := p.docView(c, d)
	return s, d, err
}

func (p *program) docView(c *txn.Ctx, d *doc) (*txn.Screen, error) {
	s := docScreen(d).Fn(flow.Code, "Belegfluss", "🔗", "")
	if d.k.invoice {
		refs, err := archive.List(c, nil, &d.ID)
		if err != nil {
			return nil, err
		}
		p.files = len(refs)
		s.AddFile(refs...).Fn(archive.OKAttach, "Anlage hinzufügen", "📎", "")
		if d.k == &customerInvoice {
			s.Fn(okIssue, "Rechnung erstellen", "📄", "")
		}
	}
	if d.ReversalOf == nil && d.By == "" {
		s.Fn(okReverse, "Stornieren", "⟲", "critical")
	}
	return s, nil
}

func (p *program) docInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	switch in.OK {
	case txn.OKBack:
		return p.back(c)
	case flow.Code:
		return p.flow.Open(c, flow.Ref{Kind: p.doc.kind(), Number: p.doc.Number})
	case archive.OKAttach:
		if p.k.invoice {
			p.view = viewAttach
			return archive.Form(p.k.code, txn.T("%s %s", p.doc.kind().Text(), p.doc.Number)), nil
		}
	case okIssue:
		if p.k == &customerInvoice {
			p.view = viewIssue
			return issueScreen(p.doc, ""), nil
		}
	case okReverse:
		if err := c.Lock(p.k.table, p.doc.Order); err != nil {
			return nil, err
		}
		d, err := loadDoc(c, p.k, p.doc.Number)
		if err != nil {
			return nil, err
		}
		if err := d.checkReversible(c); err != nil {
			return nil, err
		}
		date := today()
		if d.PostingDate.After(date) {
			date = d.PostingDate
		}
		p.view, p.doc = viewCancel, d
		return p.cancelScreen(txn.FormatDate(date)), nil
	}
	s, d, err := p.reload(c, p.doc.Number)
	if err == nil {
		p.doc = d
	}
	return s, err
}

func (p *program) cancelScreen(date string) *txn.Screen {
	d := p.doc
	s := txn.NewScreen(p.k.code+".CANCEL", txn.T("%s %s stornieren", d.kind().Text(), d.Number)).WithBack().Add(
		show("document_number", string(d.kind()), txn.Char, d.Number),
		show("order_number", string(p.k.name(d.OrderType)), txn.Char, d.Order),
		show("posting_date", "Buchungsdatum", txn.Date, txn.FormatDate(d.PostingDate)),
		txn.Field{Name: "reversal_date", Label: "Stornodatum", Type: txn.Date, Length: 10, Required: true, Value: date},
	)
	return s.Fn(okReverseYes, "Storno buchen", "⟲", "critical").
		Msg("W", "Es wird ein Gegenbeleg gebucht. Das lässt sich nicht zurücknehmen.")
}

func (p *program) cancelInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if in.OK == txn.OKBack {
		s, err := p.docView(c, p.doc)
		if err == nil {
			c.ReleaseLocks()
			p.view = viewDoc
		}
		return s, err
	}
	date, err := parseDate(in, "reversal_date", "Stornodatum")
	if err != nil {
		return nil, err
	}
	if in.OK != okReverseYes {
		return p.cancelScreen(txn.FormatDate(date)), nil
	}
	if _, err := loadOrder(c, p.k, p.doc.Order, true); err != nil {
		return nil, err
	}
	d, err := loadDoc(c, p.k, p.doc.Number)
	if err != nil {
		return nil, err
	}
	r, err := reverseDoc(c, d, date)
	if err != nil {
		return nil, err
	}
	var warnings []string
	if p.k == &customerInvoice {
		if r, err = loadDoc(c, p.k, r.Number); err != nil {
			return nil, err
		}
		if warnings, err = r.issueReversal(c, d); err != nil {
			return nil, err
		}
	}
	s, d, err := p.reload(c, d.Number)
	if err != nil {
		return nil, err
	}
	c.ReleaseLocks()
	p.view, p.doc = viewDoc, d
	for _, w := range warnings {
		s.Msg("W", "%s", w)
	}
	return s.Msg("S", "%s %s wurde durch %s storniert", d.kind().Text(), d.Number, r.Number), nil
}
