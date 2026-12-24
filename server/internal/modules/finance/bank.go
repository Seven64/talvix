package finance

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
)

const (
	okImport = "IMPORT"
	okAssign = "ASSIGN"
	okClose  = "CLOSE"
	okReopen = "REOPEN"

	// Mit Reserve unter dem Nachrichtenlimit des Dialogs (api.defaultReadLimit, 1 MB).
	maxStatement = 400_000
	maxBankLines = 200
	minReference = 4 // kürzere Lieferantenreferenzen kommen zu oft zufällig vor
)

// bankLine ist ein gespeicherter Kontoumsatz.
type bankLine struct {
	ID          uuid.UUID
	IBAN        string
	Booking     time.Time
	Amount      int64
	Currency    string
	Party       string
	PartyIBAN   string
	Purpose     string
	Reference   string
	Closed      bool
	Payment     string // Buchungsbeleg der wirksamen Zahlung, sonst leer
	Account     string
	AccountName string
}

func (l bankLine) open() bool { return !l.Closed && l.Payment == "" }

func (l bankLine) kind() *payKind {
	if l.Amount > 0 {
		return incoming
	}
	return outgoing
}

func (l bankLine) state() string {
	switch {
	case l.Payment != "":
		return txn.T("Zugeordnet")
	case l.Closed:
		return txn.T("Erledigt")
	}
	return txn.T("Offen")
}

// Eine stornierte Zahlung zählt nicht: Der Umsatz ist dann wieder offen.
const bankLineSQL = `SELECT l.id, l.iban, l.booking_date, (l.amount*100)::bigint, l.currency, l.party_name, l.party_iban, l.purpose, l.reference, l.closed,
		coalesce(d.number || '/' || d.fiscal_year, ''), a.number, a.name
	FROM bank_line l
	JOIN bank_account b ON b.tenant_id = l.tenant_id AND b.iban = l.iban
	JOIN gl_account a ON a.tenant_id = b.tenant_id AND a.id = b.account_id
	LEFT JOIN payment p ON p.tenant_id = l.tenant_id AND p.id = l.payment_id
	LEFT JOIN gl_document d ON d.tenant_id = p.tenant_id AND d.id = p.gl_document_id
		AND NOT EXISTS (SELECT 1 FROM gl_document r WHERE r.tenant_id = d.tenant_id AND r.reversal_of = d.id)
	WHERE l.tenant_id = $1 AND `

// bank ist FF_5: Kontoauszug einlesen und Umsätze Rechnungen zuordnen.
type bank struct {
	scope string
	lines []bankLine // wie angezeigt
	line  *bankLine  // geöffneter Umsatz
	pay   *payment   // Zuordnung zum geöffneten Umsatz
}

func (b *bank) Start(c *txn.Ctx) (*txn.Screen, error) {
	if err := EnsureDefaults(c); err != nil {
		return nil, err
	}
	b.scope = scopeOpen
	return b.list(c, b.scope, defaultBank)
}

var bankScopes = []txn.Option{
	{Value: scopeOpen, Text: txn.T("Nur offene Umsätze")},
	{Value: scopeAll, Text: txn.T("Alle Umsätze")},
}

// list zeigt die Umsätze; bei Erfolg gilt sie als angezeigt.
func (b *bank) list(c *txn.Ctx, scope, account string) (*txn.Screen, error) {
	rows, err := c.Tx.Query(c, bankLineSQL+`($2 = 'ALL' OR (NOT l.closed AND d.id IS NULL)) ORDER BY l.booking_date DESC, l.seq DESC LIMIT $3`,
		c.TenantID, scope, maxBankLines+1)
	if err != nil {
		return nil, err
	}
	lines, err := pgx.CollectRows(rows, pgx.RowToStructByPos[bankLine])
	if err != nil {
		return nil, err
	}
	more := len(lines) > maxBankLines
	lines = lines[:min(len(lines), maxBankLines)]
	found, err := suggestions(c, lines)
	if err != nil {
		return nil, err
	}
	s := txn.NewScreen("FF_5.1", "Kontoauszug einlesen").Add(
		txn.Field{Name: "xml", Label: "Kontoauszug (CAMT.053, Inhalt der XML-Datei einfügen)", Type: txn.Text, Length: maxStatement},
		txn.Field{Name: "account", Label: "Geldkonto", Type: txn.Numc, Length: 10, Help: helpMoney, Value: account},
		txn.Field{Name: "scope", Label: "Umfang", Type: txn.Select, Options: bankScopes, Required: true, Value: scope},
	).Fn(okImport, "Einlesen", "⇪", "recommended").Fn(okExecute, "Ausführen", "▶", "")
	t := txn.Table{Name: "lines", Title: "Kontoumsätze", Pickable: true, Rows: [][]string{}, Columns: []txn.Column{
		{Field: "pos", Header: "Pos.", Type: txn.Char, Width: 50, Align: "right"},
		{Field: "booking_date", Header: "Buchungsdatum", Type: txn.Date, Width: 110},
		amountCol("amount", "Betrag"),
		{Field: "currency", Header: "Währung", Type: txn.Char, Width: 80},
		{Field: "party", Header: "Zahlungspartner", Type: txn.Char, Width: 180},
		{Field: "purpose", Header: "Verwendungszweck", Type: txn.Char, Width: 260},
		{Field: "proposal", Header: "Vorschlag", Type: txn.Char, Width: 180},
		{Field: "state", Header: "Status", Type: txn.Char, Width: 90},
		{Field: "document", Header: "Beleg", Type: txn.Char, Width: 90},
	}}
	for i, l := range lines {
		proposal := ""
		if m := found[l.ID]; m.partner != "" {
			proposal = m.partner + ": " + strings.Join(m.invoices, ", ")
		}
		t.Rows = append(t.Rows, []string{strconv.Itoa(i + 1), txn.FormatDate(l.Booking), money(l.Amount), l.Currency, l.Party, l.Purpose, proposal, l.state(), l.Payment})
	}
	if more {
		s.Msg("W", "Es werden nur die neuesten %d Umsätze gezeigt", maxBankLines)
	}
	b.lines, b.scope = lines, scope
	return s.AddTable(t), nil
}

func (b *bank) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	switch {
	case b.pay != nil:
		return b.payInput(c, in)
	case b.line != nil:
		return b.lineInput(c, in)
	case in.OK == txn.OKPick:
		n, err := strconv.Atoi(in.PickRow["pos"])
		if err != nil || n < 1 || n > len(b.lines) {
			return nil, txn.Errorf("Zeile nicht gefunden")
		}
		return b.openLine(c, b.lines[n-1].ID)
	}
	scope, account := in.Get("scope"), in.Get("account")
	if err := txn.OneOf("scope", "Umfang", scope, bankScopes); err != nil {
		return nil, err
	}
	if in.OK != okImport {
		s, err := b.list(c, scope, account)
		if err == nil && in.Get("xml") != "" { // eingefügten Text nicht verlieren
			s.Fields[0].Value = in.Get("xml")
			s.Msg("I", "Der eingefügte Kontoauszug ist noch nicht eingelesen")
		}
		return s, err
	}
	if in.Get("xml") == "" {
		return nil, txn.FieldErrorf("xml", "Bitte den Inhalt der XML-Datei einfügen")
	}
	st, err := parseStatement(in.Get("xml"))
	if err != nil {
		return nil, err
	}
	added, err := saveStatement(c, st, account)
	if err != nil {
		return nil, err
	}
	s, err := b.list(c, scope, account)
	if err != nil {
		return nil, err
	}
	return s.Msg("S", "Kontoauszug %s: %d Umsätze übernommen, %d bereits vorhanden, %d nicht gebuchte übersprungen",
		st.IBAN, added, len(st.Lines)-added, st.Skipped), nil
}

// saveStatement speichert neue Umsätze; bereits vorhandene bleiben unberührt.
func saveStatement(c *txn.Ctx, st *statement, account string) (int, error) {
	gl, err := (&payment{}).moneyAccount(c, account)
	if err != nil {
		return 0, err
	}
	if _, err := c.Tx.Exec(c, `INSERT INTO bank_account (tenant_id, iban, account_id, created_by) VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`,
		c.TenantID, st.IBAN, gl.AccountID, c.UserID.String()); err != nil {
		return 0, err
	}
	var known string
	if err := c.Tx.QueryRow(c, `SELECT a.number FROM bank_account b JOIN gl_account a ON a.tenant_id = b.tenant_id AND a.id = b.account_id
		WHERE b.tenant_id = $1 AND b.iban = $2 FOR UPDATE OF b`, c.TenantID, st.IBAN).Scan(&known); err != nil {
		return 0, err
	}
	if known != account {
		// Eine falsche erste Angabe lässt sich berichtigen, solange nichts darüber gebucht ist.
		tag, err := c.Tx.Exec(c, `UPDATE bank_account b SET account_id = $3 WHERE tenant_id = $1 AND iban = $2
			AND NOT EXISTS (SELECT 1 FROM bank_line l WHERE l.tenant_id = b.tenant_id AND l.iban = b.iban AND l.payment_id IS NOT NULL)`,
			c.TenantID, st.IBAN, gl.AccountID)
		if err != nil {
			return 0, err
		}
		if tag.RowsAffected() == 0 {
			return 0, txn.FieldErrorf("account", "IBAN %s gehört zu Konto %s. Darüber sind schon Zahlungen gebucht", st.IBAN, known)
		}
	}
	b := &pgx.Batch{}
	for _, l := range st.Lines {
		b.Queue(`INSERT INTO bank_line (tenant_id, iban, dedup_key, booking_date, value_date, amount, currency, party_name, party_iban, purpose, reference, created_by)
			VALUES ($1,$2,$3,$4,$5,$6::text::numeric,$7,$8,$9,$10,$11,$12) ON CONFLICT (tenant_id, iban, dedup_key) DO NOTHING`,
			c.TenantID, st.IBAN, l.Key, l.Booking, l.Value, txn.SQLDecimal(l.Amount, 2), l.Currency, l.Party, l.PartyIBAN, l.Purpose, l.Reference, c.UserID.String())
	}
	res := c.Tx.SendBatch(c, b)
	added := 0
	for range st.Lines {
		tag, err := res.Exec()
		if err != nil {
			_ = res.Close()
			return 0, err
		}
		added += int(tag.RowsAffected())
	}
	if err := res.Close(); err != nil {
		return 0, err
	}
	return added, c.Audit("import", "bank_statement", st.IBAN, nil, map[string]any{"account": account, "lines": len(st.Lines), "added": added, "skipped": st.Skipped})
}

// match ist ein Vorschlag: offene Rechnungen eines Partners, deren Nummer im Umsatz steht.
type match struct {
	partner  string
	invoices []string
}

var blanks = regexp.MustCompile(`\s+`)

// mentions sucht key als eigenständige Angabe in text. Banken trennen lange
// Zeilen, deshalb zählt auch ein Fund über Leerzeichen hinweg, solange davor und
// danach keine weitere Ziffer steht.
func mentions(text, key string) bool {
	if key == "" {
		return false
	}
	text, key = strings.ToUpper(text), strings.ToUpper(key)
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	return contains(text, key, word) || contains(blanks.ReplaceAllString(text, ""), blanks.ReplaceAllString(key, ""), unicode.IsDigit)
}

// contains: key steht in text, ohne dass ein Zeichen aus joined angrenzt.
func contains(text, key string, joined func(rune) bool) bool {
	t, k := []rune(text), []rune(key)
	for i := 0; i+len(k) <= len(t); i++ {
		if slices.Equal(t[i:i+len(k)], k) && (i == 0 || !joined(t[i-1])) && (i+len(k) == len(t) || !joined(t[i+len(k)])) {
			return true
		}
	}
	return false
}

// suggestions sucht zu offenen Umsätzen die genannten offenen Rechnungen. Nennt ein
// Umsatz Rechnungen mehrerer Partner, gibt es keinen Vorschlag.
func suggestions(c *txn.Ctx, lines []bankLine) (map[uuid.UUID]match, error) {
	ids, text := []uuid.UUID{}, map[uuid.UUID]string{}
	for _, l := range lines {
		if l.open() {
			ids = append(ids, l.ID)
			text[l.ID] = l.Purpose + " " + l.Reference
		}
	}
	out := map[uuid.UUID]match{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := c.Tx.Query(c, `
		SELECT l.id, p.number, v.number, CASE WHEN v.kind = 'SUPPLIER' AND length(v.reference) >= $3 THEN v.reference ELSE '' END
		FROM (SELECT id, amount, currency, upper(regexp_replace(purpose || ' ' || reference, '\s', '', 'g')) AS text FROM bank_line WHERE tenant_id = $1 AND id = ANY($2)) l
		JOIN invoice v ON v.tenant_id = $1 AND v.currency = l.currency AND v.kind = CASE WHEN l.amount > 0 THEN 'CUSTOMER' ELSE 'SUPPLIER' END
			AND (position(v.number IN l.text) > 0
				OR (v.kind = 'SUPPLIER' AND length(v.reference) >= $3 AND position(upper(regexp_replace(v.reference, '\s', '', 'g')) IN l.text) > 0))
		JOIN partner p ON p.tenant_id = v.tenant_id AND p.id = v.partner_id
		WHERE v.reversal_of IS NULL AND NOT v.cancelled AND v.gross > `+paidSQL+`
		ORDER BY l.id, coalesce(v.due_date, v.document_date), v.seq`, c.TenantID, ids, minReference)
	if err != nil {
		return nil, err
	}
	var id uuid.UUID
	var partner, number, reference string
	ambiguous := map[uuid.UUID]bool{}
	_, err = pgx.ForEachRow(rows, []any{&id, &partner, &number, &reference}, func() error {
		if !mentions(text[id], number) && !mentions(text[id], reference) {
			return nil
		}
		m := out[id]
		if m.partner != "" && m.partner != partner {
			ambiguous[id] = true
		}
		out[id] = match{partner, append(m.invoices, number)}
		return nil
	})
	for id := range ambiguous {
		delete(out, id)
	}
	return out, err
}

func (b *bank) openLine(c *txn.Ctx, id uuid.UUID) (*txn.Screen, error) {
	rows, err := c.Tx.Query(c, bankLineSQL+`l.id = $2`, c.TenantID, id)
	if err != nil {
		return nil, err
	}
	l, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[bankLine])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, txn.Errorf("Zeile nicht gefunden")
	}
	if err != nil {
		return nil, err
	}
	found, err := suggestions(c, []bankLine{l})
	if err != nil {
		return nil, err
	}
	b.line = &l
	k := l.kind()
	s := txn.NewScreen("FF_5.2", "Kontoumsatz").WithBack().Add(
		show("booking_date", "Buchungsdatum", txn.Date, txn.FormatDate(l.Booking)),
		show("amount", "Betrag", txn.Dec, money(l.Amount)),
		show("currency", "Währung", txn.Char, l.Currency),
		show("state", "Status", txn.Char, l.state()),
		show("party", "Zahlungspartner", txn.Char, l.Party),
		show("party_iban", "IBAN", txn.Char, l.PartyIBAN),
		show("reference", "Referenz", txn.Char, l.Reference),
		show("purpose", "Verwendungszweck", txn.Text, l.Purpose),
	)
	switch {
	case l.Payment != "":
		return s.Add(show("document", "Buchungsbeleg", txn.Char, l.Payment)).
			Msg("I", "Zahlung mit Beleg %s gebucht. Zum Ändern den Beleg in FBL3N stornieren", l.Payment), nil
	case l.Closed:
		return s.Fn(okReopen, "Wieder öffnen", "↶", ""), nil
	}
	s.Add(txn.Field{Name: "partner", Label: k.partner, Type: txn.Char, Length: 20, Help: k.help, Value: found[l.ID].partner}).
		Fn(okAssign, "Zuordnen", "▶", "recommended").Fn(okClose, "Ohne Zahlung erledigen", "✓", "")
	if found[l.ID].partner == "" {
		s.Msg("I", "Keine offene Rechnung im Verwendungszweck gefunden. Bitte Partner wählen")
	}
	return s, nil
}

// back zeigt wieder die Liste.
func (b *bank) back(c *txn.Ctx) (*txn.Screen, error) {
	s, err := b.list(c, b.scope, b.line.Account)
	if err == nil {
		b.line, b.pay = nil, nil
	}
	return s, err
}

func (b *bank) lineInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	switch in.OK {
	case txn.OKBack:
		return b.back(c)
	case okClose, okReopen:
		closed := in.OK == okClose
		if err := claim(c, b.line, closed); err != nil {
			return nil, err
		}
		if _, err := c.Tx.Exec(c, `UPDATE bank_line SET closed = $3 WHERE tenant_id = $1 AND id = $2`, c.TenantID, b.line.ID, closed); err != nil {
			return nil, err
		}
		if err := c.Audit("update", "bank_line", b.line.ID.String(), map[string]any{"closed": !closed}, map[string]any{"closed": closed}); err != nil {
			return nil, err
		}
		s, err := b.back(c)
		if err != nil {
			return nil, err
		}
		if closed {
			return s.Msg("S", "Umsatz als erledigt gekennzeichnet"), nil
		}
		return s.Msg("S", "Umsatz ist wieder offen"), nil
	case okAssign:
		return b.assign(c, in.Get("partner"))
	}
	return b.openLine(c, b.line.ID)
}

// claim sperrt den Umsatz und prüft, dass er noch offen ist (oder beim
// Wiederöffnen: noch als erledigt gekennzeichnet).
func claim(c *txn.Ctx, l *bankLine, open bool) error {
	if _, err := c.Tx.Exec(c, `SELECT 1 FROM bank_line WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, c.TenantID, l.ID); err != nil {
		return err
	}
	rows, err := c.Tx.Query(c, bankLineSQL+`l.id = $2`, c.TenantID, l.ID)
	if err != nil {
		return err
	}
	now, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[bankLine])
	if err != nil {
		return err
	}
	if now.open() != open || now.Account != l.Account {
		return txn.Errorf("Der Umsatz wurde inzwischen bearbeitet. Bitte zurückgehen und neu öffnen")
	}
	return nil
}

// assign öffnet die Zahlungsmaske mit vorbelegtem Vorschlag. Gebucht wird erst dort.
func (b *bank) assign(c *txn.Ctx, number string) (*txn.Screen, error) {
	l, k := b.line, b.line.kind()
	if err := c.Check("transaction", k.code, "execute"); err != nil {
		return nil, err
	}
	if err := txn.OneOf("", "Währung", l.Currency, txn.Currencies); err != nil {
		return nil, txn.Errorf("Umsätze in %s lassen sich nicht zuordnen", l.Currency)
	}
	partner, err := master.FindPartnerAny(c, "partner", k.role, number)
	if err != nil {
		return nil, err
	}
	p := &payment{k: k, bank: l}
	if err := p.load(c, partner, l.Currency); err != nil {
		return nil, err
	}
	found, err := suggestions(c, []bankLine{*l})
	if err != nil {
		return nil, err
	}
	a, status := p.propose(found[l.ID].invoices, max(l.Amount, -l.Amount), l.Booking)
	b.pay = p
	reference := []rune(l.Reference)
	return p.payScreen(map[string]string{"posting_date": txn.FormatDate(l.Booking), "account": l.Account,
		"reference": string(reference[:min(len(reference), 30)])}, a).Msg("I", "%s", status), nil
}

// propose verteilt den Betrag auf die genannten Rechnungen: passend mit oder ohne
// Skonto, sonst der Reihe nach; ein Rest wird Anzahlung.
func (p *payment) propose(numbers []string, amount int64, date time.Time) (allocation, string) {
	a := p.blank()
	var named []int
	var open, offers int64
	for i, o := range p.items {
		if slices.Contains(numbers, o.Number) {
			named = append(named, i)
			open += o.open()
			offers += o.offer(date)
		}
	}
	if len(named) == 0 {
		return a, txn.T("Keine Rechnung erkannt. Bitte den Betrag verteilen oder als Anzahlung eintragen")
	}
	if offers > 0 && amount == open-offers {
		for _, i := range named {
			a.discount[i] = p.items[i].offer(date)
			a.pay[i] = p.items[i].open() - a.discount[i]
		}
		return a, txn.T("Vorschlag: Betrag passt mit Skonto genau zu den genannten Rechnungen")
	}
	rest := amount
	for _, i := range named {
		a.pay[i] = min(rest, p.items[i].open())
		rest -= a.pay[i]
	}
	a.advance = rest
	switch {
	case amount == open:
		return a, txn.T("Vorschlag: Betrag passt genau zu den genannten Rechnungen")
	case amount < open:
		return a, txn.T("Vorschlag: Der Betrag ist kleiner als die genannten Rechnungen, Teilzahlung")
	}
	return a, txn.T("Vorschlag: Der Betrag ist höher als die genannten Rechnungen, der Rest wird Anzahlung")
}

func (b *bank) payInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if in.OK == txn.OKBack {
		s, err := b.openLine(c, b.line.ID)
		if err == nil {
			b.pay = nil
		}
		return s, err
	}
	if in.OK != txn.OKSave {
		return b.pay.payInput(c, in)
	}
	// Das Recht kann seit dem Öffnen entzogen worden sein.
	if err := c.Check("transaction", b.pay.k.code, "execute"); err != nil {
		return nil, err
	}
	if err := claim(c, b.line, true); err != nil {
		return nil, err
	}
	p := *b.pay // Kopie: Bei einem Fehler bleibt die Maske bedienbar
	booked, err := p.payInput(c, in)
	if err != nil {
		return nil, err
	}
	s, err := b.back(c)
	if err != nil {
		return nil, err
	}
	s.Messages = append(booked.Messages, s.Messages...)
	return s, nil
}

// linkBank hält am Umsatz fest, welche Zahlung ihn gebucht hat.
func linkBank(c *txn.Ctx, l *bankLine, payment uuid.UUID) error {
	_, err := c.Tx.Exec(c, `UPDATE bank_line SET payment_id = $3 WHERE tenant_id = $1 AND id = $2`, c.TenantID, l.ID, payment)
	return err
}
