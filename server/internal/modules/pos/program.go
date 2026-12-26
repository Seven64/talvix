package pos

import (
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/txn"
)

const (
	maxList  = 500
	maxBatch = 500 // Buchungen je Schritt

	okPost       = "POST"
	okPostAll    = "POST_ALL"
	okFile       = "FILE"
	okRead       = "READ"
	okTemplate   = "TEMPLATE"
	okDiscard    = "DISCARD"
	okDiscardYes = "DISCARD_OK"
	okStorno     = "STORNO"
	okStornoYes  = "STORNO_OK"
)

// Register meldet ZKASSE an.
func Register(r *txn.Registry) {
	r.Program(Code, func() txn.Program { return &program{} })
}

type view int

const (
	viewList view = iota
	viewFile
	viewSale
	viewDiscard
	viewStorno
)

type program struct {
	view   view
	filter map[string]string
	sale   uuid.UUID
}

var statusOptions = []txn.Option{{Value: Open, Text: "Offen"}, {Value: Posted, Text: "Gebucht"}, {Value: Reversed, Text: "Storniert"}, {Value: Discarded, Text: "Verworfen"}}

func statusText(status string) string {
	for _, o := range statusOptions {
		if o.Value == status {
			return txn.Label(o.Text)
		}
	}
	return status
}

func show(name, label, typ, value string) txn.Field {
	return txn.Field{Name: name, Label: label, Type: typ, Value: value, ReadOnly: true}
}

func today() time.Time {
	y, m, d := time.Now().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func (p *program) Start(c *txn.Ctx) (*txn.Screen, error) {
	p.filter = map[string]string{"status": Open}
	return p.list(c, p.filter)
}

func (p *program) list(c *txn.Ctx, f map[string]string) (*txn.Screen, error) {
	where, args := `AND ($2 = '' OR s.status = $2) AND ($3 = '' OR s.register = $3)`, []any{c.TenantID, f["status"], f["register"]}
	for _, d := range []struct{ field, label, op string }{{"from", "Von", ">="}, {"to", "Bis", "<="}} {
		if f[d.field] == "" {
			continue
		}
		date, err := txn.ParseDate(d.label, f[d.field])
		if err != nil {
			return nil, txn.FieldErrorf(d.field, "%s", err)
		}
		args = append(args, date)
		where += " AND s.sold_on " + d.op + " $" + string(rune('0'+len(args)))
	}
	rows, err := c.Tx.Query(c, selectState+where+` ORDER BY s.seq DESC LIMIT 501`, args...)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, scanState)
	if err != nil {
		return nil, err
	}
	s := txn.NewScreen("ZKASSE.1", "Kassenumsätze").Add(
		txn.Field{Name: "status", Label: "Status", Type: txn.Select, Options: slices.Concat([]txn.Option{{Text: "Alle"}}, statusOptions), Value: f["status"]},
		txn.Field{Name: "register", Label: "Kasse", Type: txn.Char, Length: 20, Value: f["register"]},
		txn.Field{Name: "from", Label: "Von", Type: txn.Date, Length: 10, Value: f["from"]},
		txn.Field{Name: "to", Label: "Bis", Type: txn.Date, Length: 10, Value: f["to"]})
	if len(list) > maxList {
		list = list[:maxList]
		s.Msg("W", "Liste gekürzt: Es werden nur die ersten %d Umsätze gezeigt", maxList)
	}
	t := txn.Table{Name: "sales", Title: "Kassenumsätze", Pickable: true, Rows: [][]string{}, Columns: []txn.Column{
		{Field: "REGISTER", Header: "Kasse", Type: txn.Char, Width: 100}, {Field: "RECEIPT", Header: "Bon", Type: txn.Char, Width: 120},
		{Field: "DATE", Header: "Datum", Type: txn.Date, Width: 110}, {Field: "GROSS", Header: "Brutto", Type: txn.Dec, Width: 110, Align: "right"},
		{Field: "STATUS", Header: "Status", Type: txn.Char, Width: 100}, {Field: "MESSAGE", Header: "Hinweis", Type: txn.Char, Width: 420}}}
	for _, x := range list {
		t.Rows = append(t.Rows, []string{x.Register, x.Receipt, txn.FormatDate(x.Date), money(x.Gross), statusText(x.Status), x.Message})
	}
	return s.AddTable(t).Fn(txn.OKEnter, "Anzeigen", "🔍", "recommended").Fn(okPostAll, "Alle offenen buchen", "💾", "").Fn(okFile, "Datei einlesen", "⬆", ""), nil
}

func fileScreen(value string) *txn.Screen {
	return txn.NewScreen("ZKASSE.FILE", "Umsätze aus Datei").WithBack().Add(
		txn.Field{Name: "file", Label: "Datei (CSV oder XLSX)", Type: txn.File, Value: value},
	).Fn(okRead, "Einlesen und buchen", "💾", "recommended").Fn(okTemplate, "Vorlage herunterladen", "⬇", "")
}

func (p *program) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	switch p.view {
	case viewFile:
		return p.fileInput(c, in)
	case viewSale:
		return p.saleInput(c, in)
	case viewDiscard, viewStorno:
		return p.confirmInput(c, in)
	}
	switch in.OK {
	case okFile:
		p.view = viewFile
		return fileScreen(""), nil
	case okPostAll:
		return p.postAll(c, in.Fields)
	case txn.OKPick:
		st, err := Find(c, in.PickRow["REGISTER"], in.PickRow["RECEIPT"])
		if err != nil {
			return nil, err
		}
		return p.open(c, st.ID)
	}
	s, err := p.list(c, in.Fields)
	if err == nil {
		p.filter = in.Fields
	}
	return s, err
}

// toList zeigt wieder die Liste mit der letzten Auswahl.
func (p *program) toList(c *txn.Ctx) (*txn.Screen, error) {
	s, err := p.list(c, p.filter)
	if err == nil {
		p.view = viewList
	}
	return s, err
}

// postAll bucht offene Umsätze, die ältesten zuerst; jeder für sich.
func (p *program) postAll(c *txn.Ctx, filter map[string]string) (*txn.Screen, error) {
	rows, err := c.Tx.Query(c, `SELECT id FROM pos_sale WHERE tenant_id = $1 AND status = 'OPEN' ORDER BY sold_on, seq LIMIT $2`, c.TenantID, maxBatch)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, err
	}
	var posted, open int
	for _, id := range ids {
		st, err := Post(c, id)
		if err != nil {
			return nil, err
		}
		if st.Status == Open {
			open++
		} else {
			posted++
		}
	}
	s, err := p.list(c, filter)
	if err != nil {
		return nil, err
	}
	p.filter = filter
	return result(s, posted, open), nil
}

func result(s *txn.Screen, posted, open int) *txn.Screen {
	s.Msg("S", "%d Umsätze gebucht", posted)
	if open > 0 {
		s.Msg("W", "%d Umsätze ließen sich nicht buchen. Der Grund steht in der Spalte Hinweis", open)
	}
	return s
}

func (p *program) fileInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	switch in.OK {
	case txn.OKBack:
		return p.toList(c)
	case okTemplate:
		ref, err := c.SaveExport("Kassenumsaetze.csv", "text/csv", []byte(template))
		if err != nil {
			return nil, err
		}
		return fileScreen(in.Get("file")).AddFile(ref).Msg("S", "Vorlage %s erstellt. Die Beispielzeilen bitte vor dem Einlesen ersetzen", ref.Name), nil
	case okRead:
	default:
		return fileScreen(in.Get("file")), nil
	}
	f, err := c.Upload(in, "file")
	if err != nil {
		return nil, err
	}
	sales, err := readFile(f.Content)
	if err != nil {
		return nil, err
	}
	var posted, open, known int
	for _, sale := range sales {
		st, created, err := Take(c, sale, FromFile)
		if errors.Is(err, ErrConflict) {
			return nil, txn.Errorf("Bon %s der Kasse %s ist schon mit anderem Inhalt gespeichert. Es wurde nichts übernommen", sale.Receipt, sale.Register)
		}
		switch {
		case err != nil:
			return nil, err
		case !created:
			known++
		case st.Status == Open:
			open++
		default:
			posted++
		}
	}
	filter := map[string]string{"status": ""}
	s, err := p.list(c, filter)
	if err != nil {
		return nil, err
	}
	p.view, p.filter = viewList, filter
	if known > 0 {
		s.Msg("I", "%d Umsätze waren schon vorhanden", known)
	}
	return result(s, posted, open), nil
}

func (p *program) open(c *txn.Ctx, id uuid.UUID) (*txn.Screen, error) {
	s, err := saleScreen(c, id)
	if err == nil {
		p.view, p.sale = viewSale, id
	}
	return s, err
}

func saleScreen(c *txn.Ctx, id uuid.UUID) (*txn.Screen, error) {
	st, err := one(c, `AND s.id = $2`, id)
	if err != nil {
		return nil, err
	}
	list, err := lines(c, id)
	if err != nil {
		return nil, err
	}
	cash, card, err := payments(c, id)
	if err != nil {
		return nil, err
	}
	s := txn.NewScreen("ZKASSE.SALE", "Kassenumsatz").WithBack().Add(
		show("register", "Kasse", txn.Char, st.Register), show("receipt", "Bon", txn.Char, st.Receipt), show("sold_on", "Datum", txn.Date, txn.FormatDate(st.Date)),
		show("status", "Status", txn.Char, statusText(st.Status)), show("gross", "Brutto", txn.Dec, money(st.Gross)),
		show("cash", "Bar", txn.Dec, money(cash)), show("card", "Karte", txn.Dec, money(card)))
	if st.Status == Open && st.Message != "" { // als Meldung, ein Feld schneidet lange Gründe ab
		s.Msg("W", "Der Umsatz ließ sich nicht buchen: %s", st.Message)
		st.Message = ""
	}
	for _, f := range []txn.Field{show("message", "Hinweis", txn.Char, st.Message), show("gl_document", "Buchungsbeleg", txn.Char, st.Document),
		show("issue", "Warenausgang", txn.Char, st.Issue), show("return", "Rückgabe", txn.Char, st.Return)} {
		if f.Value != "" {
			s.Add(f)
		}
	}
	t := txn.Table{Name: "items", Title: "Positionen", Rows: [][]string{}, Columns: []txn.Column{
		{Field: "code", Header: "Code", Type: txn.Char, Width: 160}, {Field: "description", Header: "Bezeichnung", Type: txn.Char, Width: 260},
		{Field: "quantity", Header: "Menge", Type: txn.Dec, Width: 110, Align: "right"}, {Field: "gross", Header: "Brutto", Type: txn.Dec, Width: 110, Align: "right"},
		{Field: "tax_rate", Header: "Steuersatz", Type: txn.Dec, Width: 100, Align: "right"}}}
	for _, l := range list {
		t.Rows = append(t.Rows, []string{l.Code, l.Description, txn.FormatDecimal(l.Quantity, 3), money(l.Gross), money(l.TaxRate)})
	}
	s.AddTable(t)
	switch st.Status {
	case Open:
		s.Fn(okPost, "Buchen", "💾", "recommended").Fn(okDiscard, "Verwerfen", "🗑", "")
	case Posted:
		s.Fn(okStorno, "Stornieren", "↩", "")
	}
	return s, nil
}

func (p *program) saleInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	switch in.OK {
	case txn.OKBack:
		return p.toList(c)
	case okPost:
		st, err := Post(c, p.sale)
		if err != nil {
			return nil, err
		}
		s, err := saleScreen(c, p.sale)
		if err != nil {
			return nil, err
		}
		if st.Status == Open {
			return s, nil
		}
		return s.Msg("S", "Bon %s gebucht", st.Receipt), nil
	case okDiscard, okStorno:
		st, err := one(c, `AND s.id = $2`, p.sale)
		if err != nil {
			return nil, err
		}
		sale := []txn.Field{show("register", "Kasse", txn.Char, st.Register), show("receipt", "Bon", txn.Char, st.Receipt)}
		if in.OK == okStorno {
			p.view = viewStorno
			return txn.NewScreen("ZKASSE.STORNO", "Kassenumsatz stornieren").WithBack().Add(sale...).Add(txn.Field{Name: "reversal_date", Label: "Stornodatum", Type: txn.Date, Length: 10, Required: true, Value: txn.FormatDate(today())}).
				Fn(okStornoYes, "Stornieren", "↩", "critical"), nil
		}
		p.view = viewDiscard
		return txn.NewScreen("ZKASSE.DISCARD", "Kassenumsatz verwerfen").WithBack().Add(sale...).Add(txn.Field{Name: "reason", Label: "Grund", Type: txn.Char, Length: 200, Required: true}).
			Fn(okDiscardYes, "Verwerfen", "🗑", "critical").Msg("W", "Ein verworfener Umsatz wird nicht gebucht. Das lässt sich nicht zurücknehmen"), nil
	}
	return saleScreen(c, p.sale)
}

func (p *program) confirmInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	switch in.OK {
	case txn.OKBack:
		return p.open(c, p.sale)
	case okDiscardYes:
		if err := Discard(c, p.sale, in.Get("reason")); err != nil {
			return nil, err
		}
		s, err := p.open(c, p.sale)
		if err != nil {
			return nil, err
		}
		return s.Msg("S", "Bon %s verworfen", in.Get("receipt")), nil
	case okStornoYes:
		date, err := txn.ParseDate("Stornodatum", in.Get("reversal_date"))
		if err != nil {
			return nil, txn.FieldErrorf("reversal_date", "%s", err)
		}
		if date.After(today()) {
			return nil, txn.FieldErrorf("reversal_date", "Stornodatum darf nicht in der Zukunft liegen")
		}
		if err := Reverse(c, p.sale, date); err != nil {
			return nil, err
		}
		s, err := p.open(c, p.sale)
		if err != nil {
			return nil, err
		}
		return s.Msg("S", "Bon %s storniert", in.Get("receipt")), nil
	}
	return nil, txn.Errorf("Bitte bestätigen oder mit „Zurück“ abbrechen")
}
