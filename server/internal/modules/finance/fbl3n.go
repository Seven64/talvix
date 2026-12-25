package finance

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/archive"
	"github.com/talvix/server/internal/modules/flow"
	"github.com/talvix/server/internal/txn"
)

const (
	okExecute = "EXECUTE"
	okReverse = "REVERSE"

	maxPostings = 500
)

type view int

const (
	viewBalances view = iota
	viewPostings
	viewDocument
	viewReverse
	viewAttach
)

type selection struct {
	from, to time.Time
	currency string
	account  string // leer = alle Konten mit Bewegung oder Saldo
	reversed bool   // stornierte Belege und Stornobelege mitzählen
}

// balances ist FBL3N. Salden sind Soll minus Haben.
type balances struct {
	view    view
	sel     selection // zuletzt ausgeführte Auswahl
	account string    // Konto der Einzelpostenliste
	year    int       // angezeigter Beleg
	number  string
	flow    flow.Pane
}

func init() {
	flow.SetViewer(flow.Posting, func(c *txn.Ctx, key string) (*txn.Screen, error) {
		number, y, _ := strings.Cut(key, "/")
		year, err := strconv.Atoi(y)
		if err != nil {
			return nil, txn.Errorf("Beleg %s ist nicht vorhanden", key)
		}
		return documentView(c, year, number)
	})
}

func (p *balances) Start(*txn.Ctx) (*txn.Screen, error) {
	y := today().Year()
	return selectionForm(selection{
		from: time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC), to: time.Date(y, 12, 31, 0, 0, 0, 0, time.UTC), currency: "EUR",
	}), nil
}

func (p *balances) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if p.flow.Active() {
		s, err := p.flow.Input(c, in)
		if s != nil || err != nil {
			return s, err
		}
		if s, err = documentView(c, p.year, p.number); err == nil {
			p.flow.Close()
		}
		return s, err
	}
	switch p.view {
	case viewPostings:
		switch in.OK {
		case txn.OKBack:
			s, err := balanceList(c, p.sel)
			if err == nil {
				p.view = viewBalances
			}
			return s, err
		case txn.OKPick:
			year, err := strconv.Atoi(in.PickRow["year"])
			if err != nil {
				return nil, err
			}
			s, err := documentView(c, year, in.PickRow["number"])
			if err == nil {
				p.view, p.year, p.number = viewDocument, year, in.PickRow["number"]
			}
			return s, err
		}
		return postingList(c, p.sel, p.account)
	case viewDocument:
		switch in.OK {
		case txn.OKBack:
			s, err := postingList(c, p.sel, p.account)
			if err == nil {
				p.view = viewPostings
			}
			return s, err
		case flow.Code:
			return p.flow.Open(c, flow.Ref{Kind: flow.Posting, Number: p.number + "/" + strconv.Itoa(p.year)})
		case okReverse:
			d, err := p.reversible(c)
			if err != nil {
				return nil, err
			}
			p.view = viewReverse
			date := today()
			if d.PostingDate.After(date) {
				date = d.PostingDate
			}
			return reverseForm(d, date), nil
		case archive.OKAttach:
			if err := mayReverse(c); err != nil {
				return nil, err
			}
			p.view = viewAttach
			return archive.Form("FBL3N", txn.T("Beleg %s", p.number+"/"+strconv.Itoa(p.year))), nil
		}
		return documentView(c, p.year, p.number)
	case viewReverse:
		return p.reverse(c, in)
	case viewAttach:
		return p.attach(c, in)
	}

	if in.OK == txn.OKPick {
		s, err := postingList(c, p.sel, in.PickRow["number"])
		if err == nil {
			p.view, p.account = viewPostings, in.PickRow["number"]
		}
		return s, err
	}
	sel, err := parseSelection(in)
	if err != nil {
		return nil, err
	}
	s, err := balanceList(c, sel)
	if err == nil {
		p.sel = sel
	}
	return s, err
}

func selectionForm(sel selection) *txn.Screen {
	return txn.NewScreen("FBL3N.1", "Kontensalden").Add(
		txn.Field{Name: "from", Label: "Stichtag von", Type: txn.Date, Required: true, Value: txn.FormatDate(sel.from)},
		txn.Field{Name: "to", Label: "Stichtag bis", Type: txn.Date, Required: true, Value: txn.FormatDate(sel.to)},
		txn.Field{Name: "currency", Label: "Währung", Type: txn.Select, Options: txn.Currencies, Required: true, Value: sel.currency},
		txn.Field{Name: "account", Label: "Kontonummer", Type: txn.Numc, Length: 10, Help: helpAccountAll, Value: sel.account},
		ReversedField(sel.reversed),
	).Fn(okExecute, "Ausführen", "▶", "recommended")
}

// ReversedField ist der Schalter für stornierte Belege; Vorgabe ist Ausblenden.
func ReversedField(shown bool) txn.Field {
	f := txn.Field{Name: "reversed", Label: "Stornierte Belege", Type: txn.Select, Value: "HIDE", Options: []txn.Option{
		{Value: "HIDE", Text: txn.Label("Ausblenden")}, {Value: "SHOW", Text: txn.Label("Anzeigen")}}}
	if shown {
		f.Value = "SHOW"
	}
	return f
}

// ShowReversed liest den Schalter aus ReversedField.
func ShowReversed(in txn.Input) bool { return in.Get("reversed") == "SHOW" }

func parseSelection(in txn.Input) (sel selection, err error) {
	sel.reversed = ShowReversed(in)
	sel.currency, sel.account = in.Get("currency"), in.Get("account")
	if sel.from, err = parseDate(in, "from", "Stichtag von"); err != nil {
		return sel, err
	}
	if sel.to, err = parseDate(in, "to", "Stichtag bis"); err != nil {
		return sel, err
	}
	if sel.to.Before(sel.from) {
		return sel, txn.FieldErrorf("to", "„Stichtag bis“ liegt vor „Stichtag von“")
	}
	return sel, txn.OneOf("currency", "Währung", sel.currency, txn.Currencies)
}

type balance struct {
	Number, Name, Kind     string
	Opening, Debit, Credit int64
}

func (b balance) closing() int64 { return b.Opening + b.Debit - b.Credit }

// neutralSQL erkennt Belege d, die sich mit ihrem Gegenbeleg im Zeitraum aufheben. Liegt
// einer von beiden außerhalb oder bleibt auf einem Konto ein Rest (Preisdifferenz beim
// Storno), zählen beide, damit Anfangs- und Endsalden immer stimmen.
func neutralSQL(from, to string) string {
	return `(d.posting_date BETWEEN ` + from + ` AND ` + to + ` AND EXISTS (SELECT 1 FROM gl_document r
		WHERE r.tenant_id = d.tenant_id AND (r.reversal_of = d.id OR r.id = d.reversal_of) AND r.posting_date BETWEEN ` + from + ` AND ` + to + `
		AND NOT EXISTS (SELECT 1 FROM gl_item x WHERE x.tenant_id = d.tenant_id AND x.document_id IN (d.id, r.id)
			GROUP BY x.account_id HAVING sum(CASE x.side WHEN 'DEBIT' THEN x.amount ELSE -x.amount END) <> 0)))`
}

// queryBalances rechnet je Konto. Die Umwandlung nach bigint meldet einen
// Überlauf als Fehler, statt still falsche Beträge zu liefern.
func queryBalances(c *txn.Ctx, sel selection) ([]balance, error) {
	rows, err := c.Tx.Query(c, `
		SELECT a.number, a.name, a.kind, (coalesce(s.opening, 0)*100)::bigint,
		       (coalesce(s.debit, 0)*100)::bigint, (coalesce(s.credit, 0)*100)::bigint
		FROM gl_account a LEFT JOIN (
			SELECT i.account_id,
			       sum(CASE i.side WHEN 'DEBIT' THEN i.amount ELSE -i.amount END) FILTER (WHERE d.posting_date < $3) AS opening,
			       sum(i.amount) FILTER (WHERE d.posting_date >= $3 AND i.side = 'DEBIT') AS debit,
			       sum(i.amount) FILTER (WHERE d.posting_date >= $3 AND i.side = 'CREDIT') AS credit
			FROM gl_item i JOIN gl_document d ON d.tenant_id = i.tenant_id AND d.id = i.document_id
			WHERE i.tenant_id = $1 AND d.currency = $2 AND d.posting_date <= $4 AND ($6 OR NOT `+neutralSQL("$3", "$4")+`)
			GROUP BY i.account_id
		) s ON s.account_id = a.id
		WHERE a.tenant_id = $1 AND (a.number = $5 OR ($5 = '' AND
			(s.opening <> 0 OR s.debit IS NOT NULL OR s.credit IS NOT NULL)))
		ORDER BY a.number`, c.TenantID, sel.currency, sel.from, sel.to, sel.account, sel.reversed)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[balance])
}

func balanceList(c *txn.Ctx, sel selection) (*txn.Screen, error) {
	list, err := queryBalances(c, sel)
	if err != nil {
		return nil, err
	}
	if sel.account != "" && len(list) == 0 {
		return nil, txn.FieldErrorf("account", "Konto %s ist nicht vorhanden", sel.account)
	}
	var sum balance
	t := txn.Table{Name: "balances", Title: "Salden", Pickable: true, Rows: [][]string{}, Columns: []txn.Column{
		{Field: "number", Header: "Konto", Type: txn.Char, Width: 110},
		{Field: "name", Header: "Bezeichnung", Type: txn.Char, Width: 240},
		{Field: "kind", Header: "Kontenart", Type: txn.Char, Width: 190},
		amountCol("opening", "Anfangssaldo"), amountCol("debit", "Soll"), amountCol("credit", "Haben"), amountCol("closing", "Endsaldo"),
	}}
	for _, b := range list {
		sum.Opening, sum.Debit, sum.Credit = sum.Opening+b.Opening, sum.Debit+b.Debit, sum.Credit+b.Credit
		t.Rows = append(t.Rows, []string{b.Number, b.Name, kindText(b.Kind), money(b.Opening), money(b.Debit), money(b.Credit), money(b.closing())})
	}
	s := selectionForm(sel).Add(totals(sum)...).AddTable(t)
	if len(list) == 0 {
		s.Msg("I", "Keine Konten mit Bewegung oder Anfangssaldo in dieser Auswahl")
	}
	return s, nil
}

func totals(b balance) []txn.Field {
	return []txn.Field{
		show("sum_opening", "Anfangssaldo", txn.Dec, money(b.Opening)),
		show("sum_debit", "Summe Soll", txn.Dec, money(b.Debit)),
		show("sum_credit", "Summe Haben", txn.Dec, money(b.Credit)),
		show("sum_closing", "Endsaldo", txn.Dec, money(b.closing())),
	}
}

func postingList(c *txn.Ctx, sel selection, account string) (*txn.Screen, error) {
	sel.account = account
	list, err := queryBalances(c, sel)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, txn.Errorf("Konto %s ist nicht vorhanden", account)
	}
	b := list[0]
	t := txn.Table{Name: "postings", Title: "Einzelposten", Pickable: true, Rows: [][]string{}, Columns: []txn.Column{
		{Field: "posting_date", Header: "Buchungsdatum", Type: txn.Date, Width: 110},
		{Field: "number", Header: "Belegnummer", Type: txn.Char, Width: 100},
		{Field: "year", Header: "Jahr", Type: txn.Char, Width: 60},
		{Field: "text", Header: "Text", Type: txn.Char, Width: 260},
		amountCol("debit", "Soll"), amountCol("credit", "Haben"), amountCol("balance", "Saldo"),
	}}
	rows, err := c.Tx.Query(c, `
		SELECT d.posting_date, d.number, d.fiscal_year, coalesce(nullif(i.text, ''), d.header_text), i.side, (i.amount*100)::bigint, count(*) OVER ()
		FROM gl_item i
		JOIN gl_document d ON d.tenant_id = i.tenant_id AND d.id = i.document_id
		JOIN gl_account a ON a.tenant_id = i.tenant_id AND a.id = i.account_id
		WHERE i.tenant_id = $1 AND a.number = $2 AND d.currency = $3 AND d.posting_date BETWEEN $4 AND $5 AND ($7 OR NOT `+neutralSQL("$4", "$5")+`)
		ORDER BY d.posting_date, d.fiscal_year, d.number::bigint, i.pos LIMIT $6`,
		c.TenantID, account, sel.currency, sel.from, sel.to, maxPostings, sel.reversed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	running, total := b.Opening, 0
	for rows.Next() {
		var date time.Time
		var number, text, side string
		var year int
		var amount int64
		if err := rows.Scan(&date, &number, &year, &text, &side, &amount, &total); err != nil {
			return nil, err
		}
		debit, credit := amount, int64(0)
		if side == "CREDIT" {
			debit, credit = 0, amount
		}
		running += debit - credit
		t.Rows = append(t.Rows, []string{txn.FormatDate(date), number, strconv.Itoa(year), flow.HeaderText(text), amountOrEmpty(debit), amountOrEmpty(credit), money(running)})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s := txn.NewScreen("FBL3N.2", txn.T("Einzelposten Konto %s", b.Number)).WithBack().Add(
		show("account", "Konto", txn.Char, b.Number+" "+b.Name),
		show("from", "Stichtag von", txn.Date, txn.FormatDate(sel.from)),
		show("to", "Stichtag bis", txn.Date, txn.FormatDate(sel.to)),
		show("currency", "Währung", txn.Char, sel.currency),
	).Add(totals(b)...).AddTable(t)
	if total > maxPostings {
		s.Msg("W", "Liste gekürzt: Es werden nur die ersten %d von %d Posten gezeigt. Summen und Endsaldo im Kopf enthalten alle Posten.", maxPostings, total)
	}
	return s, nil
}

// readDocument liest den Beleg samt Verweisen: storniertes Original (of) und
// Stornobeleg (by), jeweils als „Nummer/Jahr" oder leer.
func readDocument(c *txn.Ctx, year int, number string) (d document, of, by string, err error) {
	d.Year, d.Number = year, number
	err = c.Tx.QueryRow(c, `
		SELECT d.id, d.document_date, d.posting_date, d.reference, d.header_text, d.currency, d.reversal_of,
		       coalesce(o.number || '/' || o.fiscal_year, ''), coalesce(r.number || '/' || r.fiscal_year, '')
		FROM gl_document d
		LEFT JOIN gl_document o ON o.tenant_id = d.tenant_id AND o.id = d.reversal_of
		LEFT JOIN gl_document r ON r.tenant_id = d.tenant_id AND r.reversal_of = d.id
		WHERE d.tenant_id = $1 AND d.fiscal_year = $2 AND d.number = $3`, c.TenantID, year, number).
		Scan(&d.ID, &d.DocumentDate, &d.PostingDate, &d.Reference, &d.HeaderText, &d.Currency, &d.ReversalOf, &of, &by)
	if errors.Is(err, pgx.ErrNoRows) {
		err = txn.Errorf("Beleg %s ist nicht vorhanden", d.key())
	}
	if err != nil {
		return d, of, by, err
	}
	rows, err := c.Tx.Query(c, `SELECT a.id, a.number, a.name, i.side, (i.amount*100)::bigint, i.text
		FROM gl_item i JOIN gl_account a ON a.tenant_id = i.tenant_id AND a.id = i.account_id
		WHERE i.tenant_id = $1 AND i.document_id = $2 ORDER BY i.pos`, c.TenantID, d.ID)
	if err != nil {
		return d, of, by, err
	}
	d.Lines, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (l line, err error) {
		var side string
		var amount int64
		err = row.Scan(&l.AccountID, &l.Account, &l.Name, &side, &amount, &l.Text)
		if side == "DEBIT" {
			l.Debit = amount
		} else {
			l.Credit = amount
		}
		return
	})
	return d, of, by, err
}

func documentView(c *txn.Ctx, year int, number string) (*txn.Screen, error) {
	d, of, by, err := readDocument(c, year, number)
	if err != nil {
		return nil, err
	}
	debit, credit := d.sums()
	s := txn.NewScreen("FBL3N.3", txn.T("Beleg %s", d.key())).WithBack().Add(
		show("number", "Belegnummer", txn.Char, d.Number),
		show("year", "Geschäftsjahr", txn.Char, strconv.Itoa(d.Year)),
		show("document_date", "Belegdatum", txn.Date, txn.FormatDate(d.DocumentDate)),
		show("posting_date", "Buchungsdatum", txn.Date, txn.FormatDate(d.PostingDate)),
		show("reference", "Referenz", txn.Char, d.Reference),
		show("header_text", "Kopftext", txn.Char, flow.HeaderText(d.HeaderText)),
		show("currency", "Währung", txn.Char, d.Currency),
		show("sum_debit", "Summe Soll", txn.Dec, money(debit)),
		show("sum_credit", "Summe Haben", txn.Dec, money(credit)),
	)
	if of != "" {
		s.Add(show("reversal_of", "Storno zu Beleg", txn.Char, of))
	}
	if by != "" {
		s.Add(show("reversed_by", "Storniert durch Beleg", txn.Char, by))
	}
	t := txn.Table{Name: "items", Title: "Positionen", Rows: [][]string{}, Columns: []txn.Column{
		{Field: "pos", Header: "Pos.", Type: txn.Char, Width: 50},
		{Field: "account", Header: "Konto", Type: txn.Char, Width: 110},
		{Field: "name", Header: "Kontobezeichnung", Type: txn.Char, Width: 220},
		amountCol("debit", "Soll"), amountCol("credit", "Haben"),
		{Field: "text", Header: "Text", Type: txn.Char, Width: 260},
	}}
	for i, l := range d.Lines {
		t.Rows = append(t.Rows, []string{strconv.Itoa(i + 1), l.Account, l.Name, amountOrEmpty(l.Debit), amountOrEmpty(l.Credit), flow.HeaderText(l.Text)})
	}
	s.AddTable(t).Fn(flow.Code, "Belegfluss", "🔗", "")
	attachments, err := archive.List(c, &d.ID, nil)
	if err != nil {
		return nil, err
	}
	s.AddFile(attachments...)
	from, err := origin(c, d.ID)
	if err != nil {
		return nil, err
	}
	if from != "" {
		s.Add(show("origin", "Erzeugt durch", txn.Char, from))
	}
	err = mayReverse(c)
	var denied *txn.UserError
	if err != nil && !errors.As(err, &denied) {
		return nil, err
	}
	if err == nil {
		s.Fn(archive.OKAttach, "Anlage hinzufügen", "📎", "")
		if of == "" && by == "" && from == "" {
			s.Fn(okReverse, "Stornieren", "⟲", "critical")
		}
	}
	return s, nil
}

// attach legt eine Anlage am angezeigten Beleg ab.
func (p *balances) attach(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if in.OK == txn.OKSave {
		if err := mayReverse(c); err != nil {
			return nil, err
		}
		d, _, _, err := readDocument(c, p.year, p.number)
		if err != nil {
			return nil, err
		}
		ref, err := archive.Add(c, in, archive.Target{GLDocument: &d.ID, ObjType: "gl_document", ObjID: d.key(), Codes: []string{"FBL3N", "FB50"}})
		if err != nil {
			return nil, err
		}
		s, err := documentView(c, p.year, p.number)
		if err != nil {
			return nil, err
		}
		p.view = viewDocument
		return s.Msg("S", "%s wurde abgelegt", ref.Name), nil
	}
	if in.OK != txn.OKBack {
		return archive.Form("FBL3N", txn.T("Beleg %s", p.number+"/"+strconv.Itoa(p.year))), nil
	}
	s, err := documentView(c, p.year, p.number)
	if err == nil {
		p.view = viewDocument
	}
	return s, err
}

// mayReverse: Stornieren und Anlagen hinzufügen verändert, das Anzeigerecht FBL3N genügt nicht.
func mayReverse(c *txn.Ctx) error { return c.Check("transaction", "FB50", "execute") }

// reversible liest den angezeigten Beleg und prüft Recht und Stornierbarkeit.
func (p *balances) reversible(c *txn.Ctx) (document, error) {
	if err := mayReverse(c); err != nil {
		return document{}, err
	}
	d, of, by, err := readDocument(c, p.year, p.number)
	if err != nil {
		return d, err
	}
	if of != "" {
		return d, txn.Errorf("Beleg %s ist selbst ein Stornobeleg und kann nicht storniert werden", d.key())
	}
	if by != "" {
		return d, txn.Errorf("Beleg %s wurde bereits durch Beleg %s storniert", d.key(), by)
	}
	from, err := origin(c, d.ID)
	if err == nil && from != "" {
		err = txn.Errorf("Beleg %s stammt aus %s. Bitte dort stornieren, damit Bestand und Buchhaltung übereinstimmen", d.key(), from)
	}
	if err == nil {
		err = checkAdvanceUnused(c, d)
	}
	return d, err
}

func reverseForm(d document, date time.Time) *txn.Screen {
	debit, _ := d.sums()
	return txn.NewScreen("FBL3N.4", txn.T("Beleg %s stornieren", d.key())).WithBack().Add(
		show("document", "Beleg", txn.Char, d.key()),
		show("posting_date", "Buchungsdatum", txn.Date, txn.FormatDate(d.PostingDate)),
		show("amount", "Belegsumme", txn.Dec, money(debit)),
		show("currency", "Währung", txn.Char, d.Currency),
		txn.Field{Name: "reversal_date", Label: "Stornodatum", Type: txn.Date, Required: true, Value: txn.FormatDate(date)},
	).Fn(txn.OKSave, "Storno buchen", "⟲", "critical").
		Msg("W", "Es wird ein Gegenbeleg gebucht. Das lässt sich nicht zurücknehmen.")
}

func (p *balances) reverse(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if in.OK == txn.OKBack {
		s, err := documentView(c, p.year, p.number)
		if err == nil {
			p.view = viewDocument
		}
		return s, err
	}
	d, err := p.reversible(c)
	if err != nil {
		return nil, err
	}
	date, err := parseDate(in, "reversal_date", "Stornodatum")
	if err != nil {
		return nil, err
	}
	if date.Before(d.PostingDate) {
		return nil, txn.FieldErrorf("reversal_date", "Stornodatum darf nicht vor dem Buchungsdatum des Belegs liegen")
	}
	if in.OK != txn.OKSave {
		return reverseForm(d, date), nil
	}
	r, err := reverse(c, d, date, d.Reference)
	if err != nil {
		return nil, err
	}
	s, err := documentView(c, p.year, p.number)
	if err != nil {
		return nil, err
	}
	p.view = viewDocument
	return s.Msg("S", "Beleg %s wurde durch Beleg %s storniert", d.key(), r.key()), nil
}
