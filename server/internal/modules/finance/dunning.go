package finance

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
)

const (
	okHistory = "HISTORY"

	maxLevel        = 3
	defaultInterval = 14   // Tage zwischen zwei Mahnungen derselben Rechnung
	payWithin       = 10   // neue Zahlungsfrist im Brief
	maxOverdue      = 2000 // Rechnungen je Vorschlag
)

var yesNo = []txn.Option{{Value: "J", Text: txn.T("Ja")}, {Value: "N", Text: txn.T("Nein")}}

// overdue ist eine zu mahnende Rechnung.
type overdue struct {
	ID        uuid.UUID
	Number    string
	Date, Due time.Time
	Open      int64
	Level     int // bisher höchste Stufe
	PartnerID uuid.UUID
	Partner   string
	Name      string
	Street    string
	Place     string
	Currency  string
}

// reminder ist der Vorschlag für eine Mahnung: ein Kunde, eine Währung.
type reminder struct {
	items  []overdue
	level  int
	credit int64 // offene Rechnungskorrekturen, in total abgezogen
	total  int64
}

// dunning ist F150.
type dunning struct {
	partner  string
	date     time.Time
	interval int
	proposal []reminder // nil = Auswahlmaske
	history  bool       // Liste der Mahnungen
	open     bool       // Mahnung aus der Liste geöffnet
}

func (p *dunning) Start(*txn.Ctx) (*txn.Screen, error) {
	return dunningForm("", today(), defaultInterval), nil
}

func dunningForm(partner string, date time.Time, interval int) *txn.Screen {
	return txn.NewScreen("F150.1", "Mahnlauf").Add(
		txn.Field{Name: "partner", Label: "Kunde", Type: txn.Char, Length: 20, Help: master.HelpCustomerAll, Value: partner},
		txn.Field{Name: "date", Label: "Mahndatum", Type: txn.Date, Required: true, Value: txn.FormatDate(date)},
		txn.Field{Name: "interval", Label: "Mindestabstand (Tage)", Type: txn.Numc, Length: 3, Required: true, Value: strconv.Itoa(interval)},
	).Fn(okExecute, "Vorschlag erstellen", "▶", "recommended").Fn(okHistory, "Mahnungen anzeigen", "☰", "")
}

func (p *dunning) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	switch {
	case p.history:
		return p.historyInput(c, in)
	case p.proposal != nil && in.OK == txn.OKBack:
		p.proposal = nil
		return dunningForm(p.partner, p.date, p.interval), nil
	case p.proposal != nil:
		return p.proposalInput(c, in)
	}
	partner := in.Get("partner")
	if partner != "" {
		if _, err := master.FindPartnerAny(c, "partner", master.Customer, partner); err != nil {
			return nil, err
		}
	}
	if in.OK == okHistory {
		s, err := dunningList(c, partner)
		if err == nil {
			p.partner, p.date, p.interval, p.history = partner, today(), defaultInterval, true
		}
		return s, err
	}
	date, err := parseDate(in, "date", "Mahndatum")
	if err != nil {
		return nil, err
	}
	if date.After(today()) {
		return nil, txn.FieldErrorf("date", "Das Mahndatum darf nicht in der Zukunft liegen")
	}
	interval, err := strconv.Atoi(in.Get("interval"))
	if err != nil || interval < 1 || interval > 365 {
		return nil, txn.FieldErrorf("interval", "Mindestabstand: bitte 1 bis 365 Tage angeben")
	}
	list, final, more, err := proposeDunning(c, partner, date, interval)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		s := dunningForm(partner, date, interval).Msg("I", "Keine Rechnung ist zu mahnen")
		return finalNote(s, final), nil
	}
	p.partner, p.date, p.interval, p.proposal = partner, date, interval, list
	s := proposalScreen(p.date, list, nil)
	if more {
		s.Msg("W", "Vorschlag gekürzt. Bitte nach diesem Lauf einen weiteren starten")
	}
	return finalNote(s, final), nil
}

func finalNote(s *txn.Screen, final int) *txn.Screen {
	if final > 0 {
		s.Msg("I", "%d überfällige Rechnungen haben schon die letzte Mahnstufe und werden nicht erneut gemahnt", final)
	}
	return s
}

// proposeDunning gruppiert fällige Rechnungen nach Kunde und Währung. final zählt
// Rechnungen, die nach der letzten Stufe weiter offen sind.
func proposeDunning(c *txn.Ctx, partner string, date time.Time, interval int) (list []reminder, final int, more bool, err error) {
	rows, err := c.Tx.Query(c, `
		SELECT v.id, v.number, v.document_date, coalesce(v.due_date, v.document_date), ((v.gross - `+paidSQL+`)*100)::bigint, coalesce(l.level, 0),
			p.id, p.number, p.name, p.street, trim(p.postal_code || ' ' || p.city), v.currency
		FROM invoice v
		JOIN partner p ON p.tenant_id = v.tenant_id AND p.id = v.partner_id
		LEFT JOIN LATERAL (SELECT max(i.level) AS level, max(d.run_date) AS run_date FROM dunning_item i
			JOIN dunning d ON d.tenant_id = i.tenant_id AND d.id = i.dunning_id WHERE i.tenant_id = v.tenant_id AND i.invoice_id = v.id) l ON true
		WHERE v.tenant_id = $1 AND v.kind = 'CUSTOMER' AND v.reversal_of IS NULL AND NOT v.cancelled AND v.gross > `+paidSQL+`
			AND coalesce(v.due_date, v.document_date) < $2 AND (l.run_date IS NULL OR l.run_date + $3::int <= $2) AND ($4 = '' OR p.number = $4)
		ORDER BY p.number, v.currency, coalesce(v.due_date, v.document_date), v.seq LIMIT $5`, c.TenantID, date, interval, partner, maxOverdue+1)
	if err != nil {
		return nil, 0, false, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[overdue])
	if err != nil {
		return nil, 0, false, err
	}
	more = len(items) > maxOverdue
	for _, o := range items {
		if o.Level >= maxLevel {
			final++
			continue
		}
		if n := len(list); n == 0 || list[n-1].items[0].PartnerID != o.PartnerID || list[n-1].items[0].Currency != o.Currency {
			list = append(list, reminder{})
		}
		r := &list[len(list)-1]
		r.items = append(r.items, o)
		r.level = max(r.level, o.Level+1)
		r.total += o.Open
	}
	if more && len(list) > 1 {
		list = list[:len(list)-1] // der letzte Kunde ist womöglich unvollständig
	}
	if list, err = deductCredits(c, list, date); err != nil {
		return nil, 0, false, err
	}
	if len(list) > maxItems {
		list, more = list[:maxItems], true
	}
	return list, final, more, nil
}

func proposalScreen(date time.Time, list []reminder, chosen []string) *txn.Screen {
	t := txn.Table{Name: "proposal", Title: "Mahnvorschlag", Editable: true, FixedRows: true, Rows: [][]string{}, Columns: []txn.Column{
		{Field: "run", Header: "Mahnen", Type: txn.Select, Width: 90, Editable: true, Options: yesNo},
		{Field: "partner", Header: "Kunde", Type: txn.Char, Width: 100},
		{Field: "partner_name", Header: "Name", Type: txn.Char, Width: 220},
		{Field: "level", Header: "Mahnstufe", Type: txn.Char, Width: 90, Align: "right"},
		amountCol("total", "Betrag"),
		{Field: "currency", Header: "Währung", Type: txn.Char, Width: 80},
		amountCol("credit", "Abzgl. Gutschriften"),
	}}
	d := txn.Table{Name: "invoices", Title: "Überfällige Rechnungen", Rows: [][]string{}, Columns: []txn.Column{
		{Field: "partner", Header: "Kunde", Type: txn.Char, Width: 100},
		{Field: "number", Header: "Rechnung", Type: txn.Char, Width: 110},
		{Field: "due_date", Header: "Fällig am", Type: txn.Date, Width: 100},
		{Field: "days", Header: "Tage überfällig", Type: txn.Char, Width: 110, Align: "right"},
		{Field: "last", Header: "Bisherige Stufe", Type: txn.Char, Width: 120, Align: "right"},
		amountCol("open", "Offen"),
		{Field: "currency", Header: "Währung", Type: txn.Char, Width: 80},
	}}
	for i, r := range list {
		run := "J"
		if chosen != nil {
			run = chosen[i]
		}
		first := r.items[0]
		t.Rows = append(t.Rows, []string{run, first.Partner, first.Name, strconv.Itoa(r.level), money(r.total), first.Currency, amountOrEmpty(r.credit)})
		for _, o := range r.items {
			d.Rows = append(d.Rows, []string{o.Partner, o.Number, txn.FormatDate(o.Due), strconv.Itoa(int(date.Sub(o.Due).Hours() / 24)),
				strconv.Itoa(o.Level), money(o.Open), o.Currency})
		}
	}
	return txn.NewScreen("F150.2", "Mahnvorschlag").WithBack().Add(show("date", "Mahndatum", txn.Date, txn.FormatDate(date))).
		AddTable(t).AddTable(d).Fn(txn.OKSave, "Mahnungen erstellen", "💾", "recommended")
}

func (p *dunning) proposalInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	chosen := make([]string, len(p.proposal))
	for i := range chosen {
		chosen[i] = "J"
	}
	for _, r := range in.Rows["proposal"] {
		n, err := strconv.Atoi(r[txn.RowNo])
		if err != nil || n < 1 || n > len(chosen) {
			return nil, txn.Errorf("Zeile nicht gefunden")
		}
		if err := txn.OneOf("", "Mahnen", r["run"], yesNo); err != nil {
			return nil, err
		}
		chosen[n-1] = r["run"]
	}
	if in.OK != txn.OKSave {
		return proposalScreen(p.date, p.proposal, chosen), nil
	}
	var ids []uuid.UUID
	for i, r := range p.proposal {
		if chosen[i] == "J" {
			for _, o := range r.items {
				ids = append(ids, o.ID)
			}
		}
	}
	if len(ids) == 0 {
		return nil, txn.Errorf("Bitte mindestens einen Kunden zum Mahnen auswählen")
	}
	// Erst sperren, dann neu rechnen: Eine gleichzeitige Zahlung oder ein zweiter
	// Mahnlauf ist danach sichtbar.
	if _, err := c.Tx.Exec(c, `SELECT 1 FROM invoice WHERE tenant_id = $1 AND id = ANY($2) ORDER BY id FOR UPDATE`, c.TenantID, ids); err != nil {
		return nil, err
	}
	now, _, _, err := proposeDunning(c, p.partner, p.date, p.interval)
	if err != nil {
		return nil, err
	}
	count := 0
	for i, r := range p.proposal {
		if chosen[i] != "J" {
			continue
		}
		if !slices.ContainsFunc(now, func(n reminder) bool {
			return n.level == r.level && n.credit == r.credit && slices.Equal(n.items, r.items)
		}) {
			return nil, txn.Errorf("Die offenen Rechnungen von Kunde %s haben sich geändert. Bitte zurückgehen und den Vorschlag neu erstellen", r.items[0].Partner)
		}
		if err := saveDunning(c, r, p.date); err != nil {
			return nil, err
		}
		count++
	}
	s, err := dunningList(c, p.partner)
	if err != nil {
		return nil, err
	}
	p.proposal, p.history = nil, true
	return s.Msg("S", "%d Mahnungen erstellt. Zum Drucken eine Mahnung öffnen", count), nil
}

func saveDunning(c *txn.Ctx, r reminder, date time.Time) error {
	number, err := c.NextNumber("DUNNING", 1)
	if err != nil {
		return err
	}
	first, payBy := r.items[0], date.AddDate(0, 0, payWithin)
	var id uuid.UUID
	if err := c.Tx.QueryRow(c, `INSERT INTO dunning (tenant_id, number, partner_id, currency, level, run_date, pay_by, total, letter, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8::text::numeric,$9,$10) RETURNING id`, c.TenantID, number, first.PartnerID, first.Currency, r.level, date, payBy,
		txn.SQLDecimal(r.total, 2), letter(r, number, date, payBy), c.UserID.String()).Scan(&id); err != nil {
		return err
	}
	b := &pgx.Batch{}
	invoices := []string{}
	for _, o := range r.items {
		b.Queue(`INSERT INTO dunning_item (tenant_id, dunning_id, invoice_id, level, due_date, amount) VALUES ($1,$2,$3,$4,$5,$6::text::numeric)`,
			c.TenantID, id, o.ID, o.Level+1, o.Due, txn.SQLDecimal(o.Open, 2))
		invoices = append(invoices, o.Number)
	}
	if err := c.Tx.SendBatch(c, b).Close(); err != nil {
		return err
	}
	return c.Audit("create", "dunning", number, nil, map[string]any{"partner": first.Partner, "level": r.level, "currency": first.Currency,
		"total": txn.SQLDecimal(r.total, 2), "invoices": invoices})
}

// letter ist der Brief im Wortlaut. Er geht an den Kunden und bleibt deshalb
// unabhängig von der Anzeigesprache deutsch.
func letter(r reminder, number string, date, payBy time.Time) string {
	day := func(t time.Time) string { return t.Format("02.01.2006") }
	first := r.items[0]
	subject := []string{"Zahlungserinnerung", "2. Mahnung", "Letzte Mahnung"}[r.level-1]
	intro := []string{
		"sicher haben Sie es nur übersehen: Folgende Rechnungen sind noch offen.",
		"trotz unserer Erinnerung haben wir zu folgenden Rechnungen noch keinen vollständigen Zahlungseingang festgestellt.",
		"auf unsere bisherigen Schreiben haben Sie nicht gezahlt. Folgende Rechnungen sind weiterhin offen.",
	}[r.level-1]
	out := []string{first.Name}
	for _, s := range []string{first.Street, first.Place} {
		if s != "" {
			out = append(out, s)
		}
	}
	out = append(out, "", fmt.Sprintf("%s Nr. %s vom %s", subject, number, day(date)), "Kundennummer "+first.Partner, "",
		"Guten Tag,", "", intro, "")
	for _, o := range r.items {
		out = append(out, fmt.Sprintf("Rechnung %s vom %s, fällig am %s: %s %s", o.Number, day(o.Date), day(o.Due), money(o.Open), o.Currency))
	}
	if r.credit > 0 {
		out = append(out, fmt.Sprintf("Abzüglich offener Gutschriften: %s %s", money(r.credit), first.Currency))
	}
	return strings.Join(append(out, "", fmt.Sprintf("Offener Gesamtbetrag: %s %s", money(r.total), first.Currency), "",
		fmt.Sprintf("Bitte zahlen Sie diesen Betrag bis zum %s.", day(payBy)),
		"Haben Sie inzwischen gezahlt, betrachten Sie dieses Schreiben als gegenstandslos.", "", "Mit freundlichen Grüßen"), "\n")
}

func dunningList(c *txn.Ctx, partner string) (*txn.Screen, error) {
	rows, err := c.Tx.Query(c, `SELECT d.number, d.run_date, p.number, p.name, d.level::text, (d.total*100)::bigint, d.currency
		FROM dunning d JOIN partner p ON p.tenant_id = d.tenant_id AND p.id = d.partner_id
		WHERE d.tenant_id = $1 AND ($2 = '' OR p.number = $2) ORDER BY d.number::bigint DESC LIMIT $3`, c.TenantID, partner, maxItems)
	if err != nil {
		return nil, err
	}
	t := txn.Table{Name: "dunnings", Title: "Mahnungen", Pickable: true, Rows: [][]string{}, Columns: []txn.Column{
		{Field: "number", Header: "Mahnung", Type: txn.Char, Width: 100},
		{Field: "date", Header: "Mahndatum", Type: txn.Date, Width: 110},
		{Field: "partner", Header: "Kunde", Type: txn.Char, Width: 100},
		{Field: "partner_name", Header: "Name", Type: txn.Char, Width: 220},
		{Field: "level", Header: "Mahnstufe", Type: txn.Char, Width: 90, Align: "right"},
		amountCol("total", "Betrag"),
		{Field: "currency", Header: "Währung", Type: txn.Char, Width: 80},
	}}
	var number, customer, name, level, currency string
	var date time.Time
	var total int64
	if _, err = pgx.ForEachRow(rows, []any{&number, &date, &customer, &name, &level, &total, &currency}, func() error {
		t.Rows = append(t.Rows, []string{number, txn.FormatDate(date), customer, name, level, money(total), currency})
		return nil
	}); err != nil {
		return nil, err
	}
	s := txn.NewScreen("F150.3", "Mahnungen").WithBack().AddTable(t)
	if len(t.Rows) == 0 {
		s.Msg("I", "Noch keine Mahnungen vorhanden")
	}
	if len(t.Rows) == maxItems {
		s.Msg("W", "Es werden nur die neuesten %d Mahnungen gezeigt", maxItems)
	}
	return s, nil
}

func (p *dunning) historyInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	switch {
	case in.OK == txn.OKPick && !p.open:
		s, err := dunningScreen(c, in.PickRow["number"])
		if err == nil {
			p.open = true
		}
		return s, err
	case in.OK == txn.OKBack && !p.open:
		p.history = false
		return dunningForm(p.partner, p.date, p.interval), nil
	}
	s, err := dunningList(c, p.partner)
	if err == nil {
		p.open = false
	}
	return s, err
}

// dunningScreen zeigt den Brief zeilenweise: So druckt „Drucken" ihn vollständig.
func dunningScreen(c *txn.Ctx, number string) (*txn.Screen, error) {
	var text, partner, name, level string
	var date, payBy time.Time
	err := c.Tx.QueryRow(c, `SELECT d.letter, p.number, p.name, d.level::text, d.run_date, d.pay_by FROM dunning d
		JOIN partner p ON p.tenant_id = d.tenant_id AND p.id = d.partner_id WHERE d.tenant_id = $1 AND d.number = $2`, c.TenantID, number).
		Scan(&text, &partner, &name, &level, &date, &payBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, txn.Errorf("Zeile nicht gefunden")
	}
	if err != nil {
		return nil, err
	}
	t := txn.Table{Name: "letter", Title: "Mahntext", Rows: [][]string{}, Columns: []txn.Column{{Field: "text", Header: "Text", Type: txn.Char, Width: 900}}}
	for l := range strings.SplitSeq(text, "\n") {
		t.Rows = append(t.Rows, []string{l})
	}
	return txn.NewScreen("F150.4", txn.T("Mahnung %s", number)).WithBack().Add(
		show("partner", "Kunde", txn.Char, partner), show("partner_name", "Name", txn.Char, name),
		show("level", "Mahnstufe", txn.Char, level), show("date", "Mahndatum", txn.Date, txn.FormatDate(date)),
		show("pay_by", "Zahlbar bis", txn.Date, txn.FormatDate(payBy)),
	).AddTable(t), nil
}
