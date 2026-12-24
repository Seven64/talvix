package finance

import (
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/txn"
)

const okReopen = "REOPEN"

// closingText ist der gespeicherte Kopftext eines Abschlussbelegs (ohne Jahr), flow.HeaderText übersetzt ihn.
const closingText = "Jahresabschluss "

func yearStart(year int) time.Time { return time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC) }
func yearEnd(year int) time.Time   { return time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC) }

// lockPeriodsExclusive wartet laufende Buchungen ab und hält neue auf, bis der Schritt endet.
func lockPeriodsExclusive(c *txn.Ctx) error {
	_, err := c.Tx.Exec(c, `SELECT pg_advisory_xact_lock(hashtext($1))`, periodLockKey(c))
	return err
}

// activeClosing liefert den gültigen Abschluss des Jahres, sonst nil.
func activeClosing(c *txn.Ctx, year int) (id *uuid.UUID, err error) {
	err = c.Tx.QueryRow(c, `SELECT (SELECT id FROM fiscal_closing WHERE tenant_id = $1 AND fiscal_year = $2 AND reopened_at IS NULL)`,
		c.TenantID, year).Scan(&id)
	return
}

// closing ist FAGLGVTR.
type closing struct {
	view  closingView
	year  int
	shown []report // Stand des Testlaufs
}

type closingView int

const (
	closingSelect closingView = iota
	closingTest
	closingUndo
)

func (p *closing) Start(c *txn.Ctx) (*txn.Screen, error) {
	if err := EnsureDefaults(c); err != nil {
		return nil, err
	}
	return closingForm(c, today().Year()-1)
}

func closingForm(c *txn.Ctx, year int) (*txn.Screen, error) {
	rows, err := c.Tx.Query(c, `
		SELECT f.fiscal_year::text, CASE WHEN f.reopened_at IS NULL THEN 'CLOSED' ELSE 'REOPENED' END,
		       to_char(f.closed_at, 'DD.MM.YYYY HH24:MI') || coalesce(' ' || a.username, ''),
		       coalesce(to_char(f.reopened_at, 'DD.MM.YYYY HH24:MI') || coalesce(' ' || b.username, ''), ''),
		       coalesce((SELECT string_agg(d.number || '/' || d.fiscal_year || ' ' || d.currency, ', ' ORDER BY d.currency)
		          FROM fiscal_closing_document x JOIN gl_document d ON d.tenant_id = x.tenant_id AND d.id = x.gl_document_id
		          WHERE x.tenant_id = f.tenant_id AND x.closing_id = f.id), '')
		FROM fiscal_closing f
		LEFT JOIN user_account a ON a.tenant_id = f.tenant_id AND a.id::text = f.closed_by
		LEFT JOIN user_account b ON b.tenant_id = f.tenant_id AND b.id::text = f.reopened_by
		WHERE f.tenant_id = $1 ORDER BY f.fiscal_year DESC, f.closed_at DESC LIMIT $2`, c.TenantID, maxItems)
	if err != nil {
		return nil, err
	}
	t := txn.Table{Name: "closings", Title: "Bisherige Abschlüsse", Pickable: true, Rows: [][]string{}, Columns: []txn.Column{
		{Field: "year", Header: "Geschäftsjahr", Type: txn.Char, Width: 120},
		{Field: "status", Header: "Status", Type: txn.Char, Width: 160},
		{Field: "closed", Header: "Abgeschlossen am", Type: txn.Char, Width: 200},
		{Field: "reopened", Header: "Zurückgenommen am", Type: txn.Char, Width: 200},
		{Field: "documents", Header: "Abschlussbelege", Type: txn.Char, Width: 220},
	}}
	if t.Rows, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) ([]string, error) {
		r := make([]string, 5)
		err := row.Scan(&r[0], &r[1], &r[2], &r[3], &r[4])
		if r[1] == "CLOSED" {
			r[1] = txn.T("Abgeschlossen")
		} else {
			r[1] = txn.T("Zurückgenommen")
		}
		return r, err
	}); err != nil {
		return nil, err
	}
	return txn.NewScreen("FAGLGVTR.1", "Jahresabschluss").Add(
		txn.Field{Name: "year", Label: "Geschäftsjahr", Type: txn.Numc, Length: 4, Required: true, Value: strconv.Itoa(year)},
	).AddTable(t).Fn(okExecute, "Testlauf", "▶", "recommended"), nil
}

func (p *closing) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	switch p.view {
	case closingTest:
		switch in.OK {
		case txn.OKBack:
			s, err := closingForm(c, p.year)
			if err == nil {
				p.view = closingSelect
			}
			return s, err
		case txn.OKSave:
			return p.close(c)
		case okReopen:
			if err := p.reopenable(c); err != nil {
				return nil, err
			}
			p.view = closingUndo
			return p.undoForm(), nil
		}
		return p.test(c, p.year)
	case closingUndo:
		switch in.OK {
		case txn.OKBack:
			return p.test(c, p.year)
		case txn.OKSave:
			return p.reopen(c)
		}
		return p.undoForm(), nil
	}
	value := in.Get("year")
	if in.OK == txn.OKPick {
		value = in.PickRow["year"]
	}
	year, err := parseYear(value)
	if err != nil {
		return nil, err
	}
	return p.test(c, year)
}

func parseYear(s string) (int, error) {
	year, err := strconv.Atoi(s)
	if err != nil || year < 1900 || year > 2199 {
		return 0, txn.FieldErrorf("year", "Geschäftsjahr: bitte ein Jahr von 1900 bis 2199 angeben")
	}
	return year, nil
}

// obstacles nennt alles, was dem Abschluss entgegensteht.
func obstacles(c *txn.Ctx, year int) (out []error, err error) {
	if !yearEnd(year).Before(today()) {
		out = append(out, txn.Errorf("Geschäftsjahr %d ist noch nicht beendet", year))
	}
	var locked int
	var earlier *int
	if err = c.Tx.QueryRow(c, `SELECT (SELECT count(*) FROM posting_period WHERE tenant_id = $1 AND fiscal_year = $2 AND locked),
			(SELECT min(d.fiscal_year) FROM gl_document d WHERE d.tenant_id = $1 AND d.fiscal_year < $2
				AND NOT EXISTS (SELECT 1 FROM fiscal_closing f WHERE f.tenant_id = $1 AND f.fiscal_year = d.fiscal_year AND f.reopened_at IS NULL))`,
		c.TenantID, year).Scan(&locked, &earlier); err != nil {
		return nil, err
	}
	if locked < 12 {
		out = append(out, txn.Errorf("Es sind erst %d von 12 Buchungsperioden gesperrt. Bitte in OB52 alle Perioden des Jahres %d sperren", locked, year))
	}
	if earlier != nil {
		out = append(out, txn.Errorf("Geschäftsjahr %d enthält Buchungen und ist noch nicht abgeschlossen. Bitte zuerst dieses abschließen", *earlier))
	}
	return out, nil
}

// test zeigt Bilanz und GuV des Jahres und ob es abgeschlossen werden kann.
func (p *closing) test(c *txn.Ctx, year int) (*txn.Screen, error) {
	accounts, reports, err := queryStatement(c, yearStart(year), yearEnd(year), "")
	if err != nil {
		return nil, err
	}
	closed, err := activeClosing(c, year)
	if err != nil {
		return nil, err
	}
	status := txn.T("Nicht abgeschlossen")
	if closed != nil {
		status = txn.T("Abgeschlossen")
	}
	s := txn.NewScreen("FAGLGVTR.2", txn.T("Jahresabschluss %d", year)).WithBack().Add(
		show("fiscal_year", "Geschäftsjahr", txn.Char, strconv.Itoa(year)),
		show("status", "Status", txn.Char, status),
	).AddTable(statementTables(accounts, reports)...)
	if closed != nil {
		s.Fn(okReopen, "Abschluss zurücknehmen", "⟲", "critical")
	} else {
		list, err := obstacles(c, year)
		if err != nil {
			return nil, err
		}
		for _, o := range list {
			s.Msg("W", "%s", o)
		}
		if len(list) == 0 {
			s.Fn(txn.OKSave, "Jahr abschließen", "💾", "recommended")
			s.Msg("I", "Testlauf ohne Hindernisse, es ist noch nichts gebucht")
		}
	}
	p.view, p.year, p.shown = closingTest, year, reports
	return s, nil
}

// close bucht je Währung einen Abschlussbeleg und merkt das Jahr als abgeschlossen vor.
func (p *closing) close(c *txn.Ctx) (*txn.Screen, error) {
	if err := lockPeriodsExclusive(c); err != nil {
		return nil, err
	}
	if id, err := activeClosing(c, p.year); err != nil {
		return nil, err
	} else if id != nil {
		return nil, txn.Errorf("Geschäftsjahr %d ist bereits abgeschlossen", p.year)
	}
	list, err := obstacles(c, p.year)
	if err != nil {
		return nil, err
	}
	if len(list) > 0 {
		return nil, list[0]
	}
	_, reports, err := queryStatement(c, yearStart(p.year), yearEnd(p.year), "")
	if err != nil {
		return nil, err
	}
	if !slices.Equal(reports, p.shown) {
		return nil, txn.Errorf("Seit dem Testlauf wurde gebucht. Bitte den Testlauf mit ENTER wiederholen")
	}

	docs, err := closingDocuments(c, p.year)
	if err != nil {
		return nil, err
	}
	var id uuid.UUID
	if err := c.Tx.QueryRow(c, `INSERT INTO fiscal_closing (tenant_id, fiscal_year, closed_by) VALUES ($1,$2,$3) RETURNING id`,
		c.TenantID, p.year, c.UserID.String()).Scan(&id); err != nil {
		return nil, err
	}
	keys := []string{}
	for i := range docs {
		if err := post(c, &docs[i]); err != nil {
			return nil, err
		}
		if _, err := c.Tx.Exec(c, `INSERT INTO fiscal_closing_document (tenant_id, closing_id, gl_document_id) VALUES ($1,$2,$3)`,
			c.TenantID, id, docs[i].ID); err != nil {
			return nil, err
		}
		keys = append(keys, docs[i].key())
	}
	if err := c.Audit("close", "fiscal_year", strconv.Itoa(p.year), nil, map[string]any{"documents": keys}); err != nil {
		return nil, err
	}
	s, err := p.test(c, p.year)
	if err != nil {
		return nil, err
	}
	return s.Msg("S", "Geschäftsjahr %d ist abgeschlossen, gebuchte Abschlussbelege: %d", p.year, len(docs)), nil
}

// closingDocuments stellt je Währung alle Erfolgskonten zum Jahresende auf null.
func closingDocuments(c *txn.Ctx, year int) ([]document, error) {
	rows, err := c.Tx.Query(c, `
		SELECT d.currency, a.id, a.number, a.name, (sum(CASE i.side WHEN 'DEBIT' THEN i.amount ELSE -i.amount END)*100)::bigint
		FROM gl_item i
		JOIN gl_document d ON d.tenant_id = i.tenant_id AND d.id = i.document_id
		JOIN gl_account a ON a.tenant_id = i.tenant_id AND a.id = i.account_id
		WHERE i.tenant_id = $1 AND d.posting_date <= $2 AND a.kind = ANY($3)
		GROUP BY d.currency, a.id, a.number, a.name
		HAVING sum(CASE i.side WHEN 'DEBIT' THEN i.amount ELSE -i.amount END) <> 0
		ORDER BY d.currency, a.number`, c.TenantID, yearEnd(year), profitLoss)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var docs []document
	for rows.Next() {
		var currency string
		var l line
		var balance int64
		if err := rows.Scan(&currency, &l.AccountID, &l.Account, &l.Name, &balance); err != nil {
			return nil, err
		}
		if balance > 0 {
			l.Credit = balance
		} else {
			l.Debit = -balance
		}
		if len(docs) == 0 || docs[len(docs)-1].Currency != currency {
			docs = append(docs, document{DocumentDate: yearEnd(year), PostingDate: yearEnd(year), HeaderText: closingText + strconv.Itoa(year),
				Currency: currency, closing: true})
		}
		d := &docs[len(docs)-1]
		d.Lines = append(d.Lines, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range docs {
		// Heben sich Aufwand und Ertrag auf, ist der Beleg schon ohne Vortrag ausgeglichen.
		debit, credit := docs[i].sums()
		lines, err := entryLines(c, []Entry{{Purpose: Retained, Amount: credit - debit}})
		if err != nil {
			return nil, err
		}
		docs[i].Lines = append(docs[i].Lines, lines...)
	}
	return docs, nil
}

// reopenable verlangt einen gültigen Abschluss ohne abgeschlossenes Folgejahr.
func (p *closing) reopenable(c *txn.Ctx) error {
	id, err := activeClosing(c, p.year)
	if err != nil {
		return err
	}
	if id == nil {
		return txn.Errorf("Geschäftsjahr %d ist nicht abgeschlossen", p.year)
	}
	var later *int
	if err := c.Tx.QueryRow(c, `SELECT max(fiscal_year) FROM fiscal_closing WHERE tenant_id = $1 AND fiscal_year > $2 AND reopened_at IS NULL`,
		c.TenantID, p.year).Scan(&later); err != nil {
		return err
	}
	if later != nil {
		return txn.Errorf("Geschäftsjahr %d ist ebenfalls abgeschlossen. Bitte zuerst dessen Abschluss zurücknehmen", *later)
	}
	return nil
}

func (p *closing) undoForm() *txn.Screen {
	return txn.NewScreen("FAGLGVTR.3", txn.T("Abschluss %d zurücknehmen", p.year)).WithBack().Add(
		show("fiscal_year", "Geschäftsjahr", txn.Char, strconv.Itoa(p.year)),
		show("posting_date", "Buchungsdatum", txn.Date, txn.FormatDate(yearEnd(p.year))),
	).Fn(txn.OKSave, "Rücknahme buchen", "⟲", "critical").
		Msg("W", "Je Abschlussbeleg wird zum 31.12. ein Gegenbeleg gebucht. Danach lassen sich die Perioden in OB52 wieder öffnen.")
}

func (p *closing) reopen(c *txn.Ctx) (*txn.Screen, error) {
	if err := lockPeriodsExclusive(c); err != nil {
		return nil, err
	}
	if err := p.reopenable(c); err != nil {
		return nil, err
	}
	id, err := activeClosing(c, p.year)
	if err != nil {
		return nil, err
	}
	rows, err := c.Tx.Query(c, `SELECT d.number FROM fiscal_closing_document x
		JOIN gl_document d ON d.tenant_id = x.tenant_id AND d.id = x.gl_document_id
		WHERE x.tenant_id = $1 AND x.closing_id = $2 ORDER BY d.number::bigint`, c.TenantID, *id)
	if err != nil {
		return nil, err
	}
	numbers, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	if _, err := c.Tx.Exec(c, `UPDATE fiscal_closing SET reopened_at = now(), reopened_by = $3 WHERE tenant_id = $1 AND id = $2`,
		c.TenantID, *id, c.UserID.String()); err != nil {
		return nil, err
	}
	keys := []string{}
	for _, number := range numbers {
		d, _, _, err := readDocument(c, p.year, number)
		if err != nil {
			return nil, err
		}
		d.closing = true
		r, err := reverse(c, d, yearEnd(p.year), "")
		if err != nil {
			return nil, err
		}
		keys = append(keys, r.key())
	}
	if err := c.Audit("reopen", "fiscal_year", strconv.Itoa(p.year), nil, map[string]any{"documents": keys}); err != nil {
		return nil, err
	}
	s, err := p.test(c, p.year)
	if err != nil {
		return nil, err
	}
	return s.Msg("S", "Abschluss %d wurde zurückgenommen, gebuchte Gegenbelege: %d", p.year, len(keys)), nil
}
