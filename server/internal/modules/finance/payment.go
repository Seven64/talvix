package finance

import (
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/flow"
	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
)

const (
	helpMoney   = "gl_account_asset"
	okClearAll  = "ALL"
	defaultBank = "1020"
)

// payKind unterscheidet Zahlungseingang (F-28) und Zahlungsausgang (F-53).
type payKind struct {
	code, db      string
	title         string
	header        string // gespeicherter Kopftext, flow.HeaderText übersetzt ihn
	role, partner string
	help          string
	invoice       string // invoice.kind
	invoiceName   flow.Kind
}

var (
	incoming = &payKind{"F-28", "IN", "Zahlungseingang buchen", "Zahlungseingang von Kunde ", master.Customer, "Kunde", master.HelpCustomer, "CUSTOMER", flow.CustomerInvoice}
	outgoing = &payKind{"F-53", "OUT", "Zahlungsausgang buchen", "Zahlungsausgang an Lieferant ", master.Supplier, "Lieferant", master.HelpSupplier, "SUPPLIER", flow.SupplierInvoice}
)

// paidSQL ist der durch wirksame Zahlungen ausgeglichene Betrag der Rechnung v.
const paidSQL = `coalesce((SELECT sum(pi.amount) FROM payment_item pi
	JOIN payment p ON p.tenant_id = pi.tenant_id AND p.id = pi.payment_id
	WHERE pi.tenant_id = v.tenant_id AND pi.invoice_id = v.id
		AND NOT EXISTS (SELECT 1 FROM gl_document r WHERE r.tenant_id = p.tenant_id AND r.reversal_of = p.gl_document_id)), 0)`

// Paid liefert den ausgeglichenen Betrag einer Rechnung in Cent.
func Paid(c *txn.Ctx, invoice uuid.UUID) (paid int64, err error) {
	err = c.Tx.QueryRow(c, `SELECT (`+paidSQL+`*100)::bigint FROM invoice v WHERE v.tenant_id = $1 AND v.id = $2`, c.TenantID, invoice).Scan(&paid)
	return
}

// CheckUnpaid sperrt die Rechnung gegen gleichzeitige Zahlungen und meldet einen
// Bedienfehler, wenn eine wirksame Zahlung sie ausgleicht.
func CheckUnpaid(c *txn.Ctx, invoice uuid.UUID, name string) error {
	if _, err := c.Tx.Exec(c, `SELECT 1 FROM invoice WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, c.TenantID, invoice); err != nil {
		return err
	}
	var key string
	err := c.Tx.QueryRow(c, `SELECT d.number || '/' || d.fiscal_year FROM payment_item pi
		JOIN payment p ON p.tenant_id = pi.tenant_id AND p.id = pi.payment_id
		JOIN gl_document d ON d.tenant_id = p.tenant_id AND d.id = p.gl_document_id
		WHERE pi.tenant_id = $1 AND pi.invoice_id = $2
			AND NOT EXISTS (SELECT 1 FROM gl_document r WHERE r.tenant_id = d.tenant_id AND r.reversal_of = d.id)
		ORDER BY p.created_at LIMIT 1`, c.TenantID, invoice).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return txn.Errorf("%s kann nicht storniert werden: Zahlung mit Beleg %s gleicht sie aus. Bitte zuerst diese in FBL3N stornieren", name, key)
}

type openItem struct {
	ID          uuid.UUID
	Number      string
	Reference   string
	Date        time.Time
	Gross, Paid int64
	AccountID   uuid.UUID
	Account     string
	AccountName string
}

func (o openItem) open() int64 { return o.Gross - o.Paid }

// queryOpen liest offene Rechnungen, älteste zuerst. Der Ausgleich läuft über das
// Konto, auf dem die Rechnung gebucht ist, auch wenn die Kontenfindung inzwischen abweicht.
func queryOpen(c *txn.Ctx, k *payKind, partner uuid.UUID, currency string, ids []uuid.UUID) ([]openItem, error) {
	rows, err := c.Tx.Query(c, `
		SELECT v.id, v.number, v.reference, v.document_date, (v.gross*100)::bigint, (`+paidSQL+`*100)::bigint, a.id, a.number, a.name
		FROM invoice v
		JOIN LATERAL (SELECT i.account_id FROM gl_item i JOIN gl_account x ON x.tenant_id = i.tenant_id AND x.id = i.account_id
			WHERE i.tenant_id = v.tenant_id AND i.document_id = v.gl_document_id AND i.amount = v.gross
				AND (i.side, x.kind) = (CASE v.kind WHEN 'CUSTOMER' THEN 'DEBIT' ELSE 'CREDIT' END, CASE v.kind WHEN 'CUSTOMER' THEN 'ASSET' ELSE 'LIABILITY' END)
			ORDER BY i.pos LIMIT 1) l ON true
		JOIN gl_account a ON a.tenant_id = v.tenant_id AND a.id = l.account_id
		WHERE v.tenant_id = $1 AND v.kind = $2 AND v.partner_id = $3 AND v.currency = $4
			AND v.reversal_of IS NULL AND NOT v.cancelled AND v.gross > `+paidSQL+` AND ($5::uuid[] IS NULL OR v.id = ANY($5))
		ORDER BY v.document_date, v.seq LIMIT $6`, c.TenantID, k.invoice, partner, currency, ids, maxItems+1)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[openItem])
}

// payment ist F-28 oder F-53.
type payment struct {
	k        *payKind
	partner  *master.Partner // nil = Auswahlmaske
	currency string
	items    []openItem // wie angezeigt
	more     bool       // Liste gekürzt
}

func (p *payment) Start(*txn.Ctx) (*txn.Screen, error) { return p.selection("", "EUR"), nil }

func (p *payment) selection(partner, currency string) *txn.Screen {
	return txn.NewScreen(p.k.code+".1", p.k.title).Add(
		txn.Field{Name: "partner", Label: p.k.partner, Type: txn.Char, Length: 20, Required: true, Help: p.k.help, Value: partner},
		txn.Field{Name: "currency", Label: "Währung", Type: txn.Select, Options: txn.Currencies, Required: true, Value: currency},
	).Fn(okExecute, "Offene Rechnungen", "▶", "recommended")
}

func (p *payment) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if p.partner == nil {
		return p.selectInput(c, in)
	}
	if in.OK == txn.OKBack {
		s := p.selection(p.partner.Number, p.currency)
		p.partner, p.items = nil, nil
		return s, nil
	}
	return p.payInput(c, in)
}

func (p *payment) selectInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	currency := in.Get("currency")
	if err := txn.OneOf("currency", "Währung", currency, txn.Currencies); err != nil {
		return nil, err
	}
	partner, err := master.FindPartner(c, "partner", p.k.role, in.Get("partner"))
	if err != nil {
		return nil, err
	}
	items, err := queryOpen(c, p.k, partner.ID, currency, nil)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return p.selection(partner.Number, currency).Msg("I", "%s %s hat keine offenen Rechnungen in %s", txn.Label(p.k.partner), partner.Number, currency), nil
	}
	more := len(items) > maxItems
	items = items[:min(len(items), maxItems)]
	accounts, err := findAccounts(c, []string{defaultBank})
	if err != nil {
		return nil, err
	}
	bank := ""
	if a, ok := accounts[defaultBank]; ok && !a.blocked && a.kind == "ASSET" {
		bank = defaultBank
	}
	p.partner, p.currency, p.items, p.more = &partner, currency, items, more
	return p.payScreen(map[string]string{"posting_date": txn.FormatDate(today()), "account": bank, "total": money(0)}, make([]int64, len(items))), nil
}

func (p *payment) payScreen(f map[string]string, amounts []int64) *txn.Screen {
	s := txn.NewScreen(p.k.code+".2", p.k.title).WithBack().Add(
		show("partner", p.k.partner, txn.Char, p.partner.Number),
		show("partner_name", "Name", txn.Char, p.partner.Name),
		show("currency", "Währung", txn.Char, p.currency),
		txn.Field{Name: "posting_date", Label: "Buchungsdatum", Type: txn.Date, Required: true, Value: f["posting_date"]},
		txn.Field{Name: "account", Label: "Geldkonto", Type: txn.Numc, Length: 10, Required: true, Help: helpMoney, Value: f["account"]},
		txn.Field{Name: "reference", Label: "Referenz", Type: txn.Char, Length: 30, Value: f["reference"]},
		show("total", "Zahlbetrag", txn.Dec, f["total"]),
	)
	amount := amountCol("amount", "Zahlung")
	amount.Editable, amount.Length = true, 17
	t := txn.Table{Name: "items", Title: "Offene Rechnungen", Editable: true, FixedRows: true, Rows: [][]string{}, Columns: []txn.Column{
		{Field: "number", Header: "Rechnung", Type: txn.Char, Width: 120},
		{Field: "document_date", Header: "Rechnungsdatum", Type: txn.Date, Width: 120},
		{Field: "reference", Header: "Referenz", Type: txn.Char, Width: 160},
		amountCol("gross", "Brutto"), amountCol("paid", "Bezahlt"), amountCol("open", "Offen"), amount,
	}}
	for i, o := range p.items {
		t.Rows = append(t.Rows, []string{o.Number, txn.FormatDate(o.Date), o.Reference, money(o.Gross), money(o.Paid), money(o.open()), amountOrEmpty(amounts[i])})
	}
	s.AddTable(t).Fn(txn.OKSave, "Buchen", "💾", "recommended").Fn(okClearAll, "Alle ausgleichen", "✓", "")
	if p.more {
		s.Msg("W", "Es werden nur die ältesten %d offenen Rechnungen gezeigt", maxItems)
	}
	return s
}

func (p *payment) payInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	amounts, total, err := p.amounts(in)
	if err != nil {
		return nil, err
	}
	if in.OK == okClearAll {
		total = 0
		for i, o := range p.items {
			amounts[i] = o.open()
			total += o.open()
		}
	}
	f := in.Fields
	f["total"] = money(total)
	if in.OK == okClearAll {
		return p.payScreen(f, amounts).Msg("I", "Eingaben geprüft, noch nicht gebucht"), nil
	}
	date, err := parseDate(in, "posting_date", "Buchungsdatum")
	if err != nil {
		return nil, err
	}
	f["posting_date"] = txn.FormatDate(date)
	bank, err := p.moneyAccount(c, in.Get("account"))
	if err != nil {
		return nil, err
	}
	if total == 0 {
		if in.OK == txn.OKSave {
			return nil, txn.Errorf("Bitte mindestens eine Rechnung mit einem Zahlbetrag versehen")
		}
		return p.payScreen(f, amounts), nil
	}
	if in.OK != txn.OKSave {
		return p.payScreen(f, amounts).Msg("I", "Eingaben geprüft, noch nicht gebucht"), nil
	}
	key, cleared, err := p.book(c, date, bank, in.Get("reference"), amounts, total)
	if err != nil {
		return nil, err
	}
	s := p.selection(p.partner.Number, p.currency)
	s.Msg("S", "Zahlung über %s %s mit Beleg %s gebucht, vollständig ausgeglichene Rechnungen: %d", money(total), p.currency, key, cleared)
	p.partner, p.items = nil, nil
	return s, nil
}

func (p *payment) amounts(in txn.Input) (amounts []int64, total int64, err error) {
	amounts = make([]int64, len(p.items))
	for _, r := range in.Rows["items"] {
		n, err := strconv.Atoi(r[txn.RowNo])
		if err != nil || n < 1 || n > len(p.items) {
			return nil, 0, txn.Errorf("Zeile nicht gefunden")
		}
		o := p.items[n-1]
		where := txn.T("Rechnung %s", o.Number)
		a, err := txn.ParseDecimal(txn.T("%s, %s", where, txn.Label("Zahlung")), r["amount"], 2)
		if err != nil {
			return nil, 0, err
		}
		if a > o.open() {
			return nil, 0, txn.Errorf("%s: Zahlung %s ist höher als der offene Betrag %s", where, money(a), money(o.open()))
		}
		amounts[n-1] = a
		total += a
	}
	return amounts, total, nil
}

// moneyAccount prüft das Konto, über das gezahlt wird.
func (p *payment) moneyAccount(c *txn.Ctx, number string) (line, error) {
	l := line{Account: number}
	if err := txn.Required("account", "Geldkonto", number); err != nil {
		return l, err
	}
	accounts, err := findAccounts(c, []string{number})
	if err != nil {
		return l, err
	}
	a, ok := accounts[number]
	switch {
	case !ok:
		return l, txn.FieldErrorf("account", "Konto %s ist nicht vorhanden", number)
	case a.blocked:
		return l, txn.FieldErrorf("account", "Konto %s ist gesperrt", number)
	case a.kind != "ASSET" || slices.ContainsFunc(p.items, func(o openItem) bool { return o.AccountID == a.id }):
		return l, txn.FieldErrorf("account", "Konto %s ist kein Geldkonto. Bitte ein Bank- oder Kassenkonto wählen", number)
	}
	l.AccountID, l.Name = a.id, a.name
	return l, nil
}

// book bucht Geldkonto an Forderungen bzw. Verbindlichkeiten an Geldkonto und gleicht die Rechnungen aus.
func (p *payment) book(c *txn.Ctx, date time.Time, bank line, reference string, amounts []int64, total int64) (key string, cleared int, err error) {
	var ids []uuid.UUID
	for i, o := range p.items {
		if amounts[i] > 0 {
			ids = append(ids, o.ID)
		}
	}
	// Erst sperren, dann in einer neuen Anweisung lesen: So zählen auch Zahlungen
	// und Stornos, auf deren Ende die Sperre gewartet hat.
	if _, err = c.Tx.Exec(c, `SELECT 1 FROM invoice WHERE tenant_id = $1 AND id = ANY($2) ORDER BY id FOR UPDATE`, c.TenantID, ids); err != nil {
		return "", 0, err
	}
	now, err := queryOpen(c, p.k, p.partner.ID, p.currency, ids)
	if err != nil {
		return "", 0, err
	}
	current := map[uuid.UUID]openItem{}
	for _, o := range now {
		current[o.ID] = o
	}

	d := document{DocumentDate: date, PostingDate: date, Reference: reference, HeaderText: p.k.header + p.partner.Number, Currency: p.currency}
	in := p.k == incoming
	if in {
		bank.Debit = total
		d.Lines = append(d.Lines, bank)
	}
	audited := []map[string]any{}
	for i, shown := range p.items {
		if amounts[i] == 0 {
			continue
		}
		o, ok := current[shown.ID]
		if !ok || o.open() != shown.open() {
			return "", 0, txn.Errorf("Rechnung %s wurde inzwischen bezahlt oder storniert. Bitte zurückgehen und neu öffnen", shown.Number)
		}
		if amounts[i] == o.open() {
			cleared++
		}
		l := line{AccountID: o.AccountID, Account: o.Account, Name: o.AccountName, Text: "Ausgleich " + string(p.k.invoiceName) + " " + o.Number}
		if o.Reference != "" {
			l.Text += " (" + o.Reference + ")"
		}
		if in {
			l.Credit = amounts[i]
		} else {
			l.Debit = amounts[i]
		}
		d.Lines = append(d.Lines, l)
		audited = append(audited, map[string]any{"invoice": o.Number, "amount": txn.SQLDecimal(amounts[i], 2)})
	}
	if !in {
		bank.Credit = total
		d.Lines = append(d.Lines, bank)
	}
	if err = post(c, &d); err != nil {
		return "", 0, err
	}
	var id uuid.UUID
	if err = c.Tx.QueryRow(c, `INSERT INTO payment (tenant_id, kind, partner_id, gl_document_id, created_by) VALUES ($1,$2,$3,$4,$5) RETURNING id`,
		c.TenantID, p.k.db, p.partner.ID, d.ID, c.UserID.String()).Scan(&id); err != nil {
		return "", 0, err
	}
	b := &pgx.Batch{}
	for i, o := range p.items {
		if amounts[i] > 0 {
			b.Queue(`INSERT INTO payment_item (tenant_id, payment_id, invoice_id, amount) VALUES ($1,$2,$3,$4::text::numeric)`,
				c.TenantID, id, o.ID, txn.SQLDecimal(amounts[i], 2))
		}
	}
	if err = c.Tx.SendBatch(c, b).Close(); err != nil {
		return "", 0, err
	}
	return d.key(), cleared, c.Audit("create", "payment", d.key(), nil, map[string]any{"kind": p.k.db, "partner": p.partner.Number,
		"currency": p.currency, "amount": txn.SQLDecimal(total, 2), "invoices": audited})
}
