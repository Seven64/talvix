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
	list          string // Transaktion der offenen Posten
	title         string
	listTitle     string
	role, partner string
	help          string
	invoice       string // invoice.kind
	invoiceName   flow.Kind
	sign          int64 // Geldkonto: 1 Soll, -1 Haben

	// Gespeicherte Kopf- und Positionstexte, flow.HeaderText übersetzt sie.
	header, advanceText, settleText string
	advance, discount               Purpose
}

var (
	incoming = &payKind{code: "F-28", db: "IN", list: "FBL5N", title: "Zahlungseingang buchen", listTitle: "Offene Posten Kunden",
		role: master.Customer, partner: "Kunde", help: master.HelpCustomerAll, invoice: "CUSTOMER", invoiceName: flow.CustomerInvoice, sign: 1,
		header: "Zahlungseingang von Kunde ", advanceText: "Anzahlung von Kunde ", settleText: "Verrechnung Kunde ",
		advance: CustomerAdvance, discount: DiscountGranted}
	outgoing = &payKind{code: "F-53", db: "OUT", list: "FBL1N", title: "Zahlungsausgang buchen", listTitle: "Offene Posten Lieferanten",
		role: master.Supplier, partner: "Lieferant", help: master.HelpSupplierAll, invoice: "SUPPLIER", invoiceName: flow.SupplierInvoice, sign: -1,
		header: "Zahlungsausgang an Lieferant ", advanceText: "Anzahlung an Lieferant ", settleText: "Verrechnung Lieferant ",
		advance: SupplierAdvance, discount: DiscountReceived}
)

// allocatedSQL summiert die Spalte über wirksame Zahlungen der Rechnung v.
func allocatedSQL(column string) string {
	return `coalesce((SELECT sum(pi.` + column + `) FROM payment_item pi
	JOIN payment p ON p.tenant_id = pi.tenant_id AND p.id = pi.payment_id
	WHERE pi.tenant_id = v.tenant_id AND pi.invoice_id = v.id
		AND NOT EXISTS (SELECT 1 FROM gl_document r WHERE r.tenant_id = p.tenant_id AND r.reversal_of = p.gl_document_id)), 0)`
}

// paidSQL ist der durch wirksame Zahlungen ausgeglichene Betrag der Rechnung v.
var paidSQL = allocatedSQL("amount")

// usedSQL ist der durch wirksame Belege verrechnete Betrag der Anzahlung a.
const usedSQL = `coalesce((SELECT sum(pa.amount) FROM payment_advance pa
	JOIN payment p ON p.tenant_id = pa.tenant_id AND p.id = pa.payment_id
	WHERE pa.tenant_id = a.tenant_id AND pa.advance_id = a.id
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

// checkAdvanceUnused verhindert das Storno einer Anzahlung, solange sie verrechnet
// ist. Die Sperre lässt gleichzeitige Verrechnungen warten.
func checkAdvanceUnused(c *txn.Ctx, d document) error {
	if _, err := c.Tx.Exec(c, `SELECT 1 FROM payment WHERE tenant_id = $1 AND gl_document_id = $2 FOR UPDATE`, c.TenantID, d.ID); err != nil {
		return err
	}
	var key string
	err := c.Tx.QueryRow(c, `SELECT u.number || '/' || u.fiscal_year FROM payment a
		JOIN payment_advance pa ON pa.tenant_id = a.tenant_id AND pa.advance_id = a.id
		JOIN payment p ON p.tenant_id = pa.tenant_id AND p.id = pa.payment_id
		JOIN gl_document u ON u.tenant_id = p.tenant_id AND u.id = p.gl_document_id
		WHERE a.tenant_id = $1 AND a.gl_document_id = $2
			AND NOT EXISTS (SELECT 1 FROM gl_document r WHERE r.tenant_id = u.tenant_id AND r.reversal_of = u.id)
		ORDER BY p.created_at LIMIT 1`, c.TenantID, d.ID).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return txn.Errorf("Beleg %s kann nicht storniert werden: Die Anzahlung ist mit Beleg %s verrechnet. Bitte zuerst diesen stornieren", d.key(), key)
}

type openItem struct {
	ID          uuid.UUID
	Number      string
	Reference   string
	Date, Due   time.Time
	Until       *time.Time // letzter Tag mit Skonto
	Rate        int64      // Skonto in Hundertstel Prozent
	Gross, Paid int64
	Discounted  int64 // bisher gewährtes Skonto, in Paid enthalten
	AccountID   uuid.UUID
	Account     string
	AccountName string
}

func (o openItem) open() int64 { return o.Gross - o.Paid }

// offer ist das vereinbarte Skonto bei Zahlung am Tag date. Es gilt für die ganze
// Rechnung; nach einer Teilzahlung gibt es keinen Vorschlag mehr.
func (o openItem) offer(date time.Time) int64 {
	if o.Rate == 0 || o.Until == nil || date.After(*o.Until) || o.Paid > 0 {
		return 0
	}
	if d := Share(o.Gross, o.Rate, 10000); d < o.Gross {
		return d
	}
	return 0
}

// queryOpen liest offene Rechnungen, älteste Fälligkeit zuerst. Der Ausgleich läuft über das
// Konto, auf dem die Rechnung gebucht ist, auch wenn die Kontenfindung inzwischen abweicht.
func queryOpen(c *txn.Ctx, k *payKind, partner uuid.UUID, currency string, ids []uuid.UUID) ([]openItem, error) {
	rows, err := c.Tx.Query(c, `
		SELECT v.id, v.number, v.reference, v.document_date, coalesce(v.due_date, v.document_date), v.discount_date, (v.discount_rate*100)::bigint,
			(v.gross*100)::bigint, (`+paidSQL+`*100)::bigint, (`+allocatedSQL("discount")+`*100)::bigint, a.id, a.number, a.name
		FROM invoice v
		JOIN LATERAL (SELECT i.account_id FROM gl_item i JOIN gl_account x ON x.tenant_id = i.tenant_id AND x.id = i.account_id
			WHERE i.tenant_id = v.tenant_id AND i.document_id = v.gl_document_id AND i.amount = v.gross
				AND (i.side, x.kind) = (CASE v.kind WHEN 'CUSTOMER' THEN 'DEBIT' ELSE 'CREDIT' END, CASE v.kind WHEN 'CUSTOMER' THEN 'ASSET' ELSE 'LIABILITY' END)
			ORDER BY i.pos LIMIT 1) l ON true
		JOIN gl_account a ON a.tenant_id = v.tenant_id AND a.id = l.account_id
		WHERE v.tenant_id = $1 AND v.kind = $2 AND v.partner_id = $3 AND v.currency = $4
			AND v.reversal_of IS NULL AND NOT v.cancelled AND v.gross > `+paidSQL+` AND ($5::uuid[] IS NULL OR v.id = ANY($5))
		ORDER BY coalesce(v.due_date, v.document_date), v.seq LIMIT $6`, c.TenantID, k.invoice, partner, currency, ids, maxItems+1)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[openItem])
}

// advance ist eine Anzahlung mit offenem Rest.
type advance struct {
	ID           uuid.UUID
	Key          string
	Reference    string
	Date         time.Time
	Amount, Used int64
	AccountID    uuid.UUID
	Account      string
	AccountName  string
}

func (a advance) open() int64 { return a.Amount - a.Used }

func queryAdvances(c *txn.Ctx, k *payKind, partner uuid.UUID, currency string, ids []uuid.UUID) ([]advance, error) {
	rows, err := c.Tx.Query(c, `
		SELECT a.id, d.number || '/' || d.fiscal_year, d.reference, d.posting_date, (a.advance*100)::bigint, (`+usedSQL+`*100)::bigint, x.id, x.number, x.name
		FROM payment a
		JOIN gl_document d ON d.tenant_id = a.tenant_id AND d.id = a.gl_document_id
		JOIN gl_account x ON x.tenant_id = a.tenant_id AND x.id = a.advance_account_id
		WHERE a.tenant_id = $1 AND a.kind = $2 AND a.partner_id = $3 AND d.currency = $4 AND a.advance > `+usedSQL+`
			AND NOT EXISTS (SELECT 1 FROM gl_document r WHERE r.tenant_id = d.tenant_id AND r.reversal_of = d.id)
			AND ($5::uuid[] IS NULL OR a.id = ANY($5))
		ORDER BY d.posting_date, a.created_at LIMIT $6`, c.TenantID, k.db, partner, currency, ids, maxItems)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[advance])
}

// allocation verteilt eine Zahlung; Beträge in Cent, Reihenfolge wie angezeigt.
type allocation struct {
	pay, discount []int64 // je Rechnung
	used          []int64 // je Anzahlung
	credits       []int64 // je Rechnungskorrektur
	advance       int64   // neue Anzahlung
}

func sum(list []int64) (n int64) {
	for _, v := range list {
		n += v
	}
	return
}

// cash ist der Betrag auf dem Geldkonto; negativ nur bei der Erstattung einer Rechnungskorrektur.
func (a allocation) cash() int64 { return sum(a.pay) + a.advance - sum(a.used) - sum(a.credits) }

// payment ist F-28 oder F-53.
type payment struct {
	k        *payKind
	partner  *master.Partner // nil = Auswahlmaske
	currency string
	items    []openItem // wie angezeigt
	advances []advance
	credits  []openItem // offene Rechnungskorrekturen
	more     bool       // Liste gekürzt

	// bank ist der Kontoumsatz, den die Zahlung bucht (FF_5), sonst nil. Betrag
	// und Geldkonto stehen damit fest.
	bank *bankLine
}

func (p *payment) Start(c *txn.Ctx) (*txn.Screen, error) {
	if err := EnsureDefaults(c); err != nil {
		return nil, err
	}
	return p.selection("", "EUR"), nil
}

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
		return p.reset(), nil
	}
	return p.payInput(c, in)
}

// reset zeigt wieder die Auswahl für denselben Partner.
func (p *payment) reset() *txn.Screen {
	s := p.selection(p.partner.Number, p.currency)
	p.partner, p.items, p.advances, p.credits = nil, nil, nil, nil
	return s
}

func (p *payment) selectInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	currency := in.Get("currency")
	if err := txn.OneOf("currency", "Währung", currency, txn.Currencies); err != nil {
		return nil, err
	}
	partner, err := master.FindPartnerAny(c, "partner", p.k.role, in.Get("partner"))
	if err != nil {
		return nil, err
	}
	next := payment{k: p.k}
	if err := next.load(c, partner, currency); err != nil {
		return nil, err
	}
	accounts, err := findAccounts(c, []string{defaultBank})
	if err != nil {
		return nil, err
	}
	bank := ""
	if a, ok := accounts[defaultBank]; ok && !a.blocked && a.kind == "ASSET" {
		bank = defaultBank
	}
	*p = next
	s := p.payScreen(map[string]string{"posting_date": txn.FormatDate(today()), "account": bank}, p.blank())
	if len(p.items) == 0 {
		s.Msg("I", "%s %s hat keine offenen Rechnungen in %s", txn.Label(p.k.partner), partner.Number, currency)
	}
	return s, nil
}

// load liest offene Rechnungen und Anzahlungen des Partners.
func (p *payment) load(c *txn.Ctx, partner master.Partner, currency string) (err error) {
	p.partner, p.currency = &partner, currency
	if p.items, err = queryOpen(c, p.k, partner.ID, currency, nil); err != nil {
		return err
	}
	p.more = len(p.items) > maxItems
	p.items = p.items[:min(len(p.items), maxItems)]
	if p.advances, err = queryAdvances(c, p.k, partner.ID, currency, nil); err != nil {
		return err
	}
	p.credits, err = queryCredits(c, p.k, partner.ID, currency, nil)
	return err
}

func (p *payment) blank() allocation {
	return allocation{pay: make([]int64, len(p.items)), discount: make([]int64, len(p.items)), used: make([]int64, len(p.advances)),
		credits: make([]int64, len(p.credits))}
}

func inputCol(field, header string) txn.Column {
	c := amountCol(field, header)
	c.Editable, c.Length = true, 17
	return c
}

func (p *payment) payScreen(f map[string]string, a allocation) *txn.Screen {
	s := txn.NewScreen(p.k.code+".2", p.k.title).WithBack().Add(
		show("partner", p.k.partner, txn.Char, p.partner.Number),
		show("partner_name", "Name", txn.Char, p.partner.Name),
		show("currency", "Währung", txn.Char, p.currency),
		txn.Field{Name: "posting_date", Label: "Buchungsdatum", Type: txn.Date, Required: true, Value: f["posting_date"]},
		txn.Field{Name: "account", Label: "Geldkonto", Type: txn.Numc, Length: 10, Help: helpMoney, Value: f["account"], ReadOnly: p.bank != nil},
		txn.Field{Name: "reference", Label: "Referenz", Type: txn.Char, Length: 30, Value: f["reference"]},
		txn.Field{Name: "advance", Label: "Anzahlung (ohne Rechnung)", Type: txn.Dec, Decimals: 2, Length: 17, Value: amountOrEmpty(a.advance)},
		show("total", "Zahlbetrag", txn.Dec, money(a.cash())),
	)
	if p.bank != nil {
		s.Add(show("bank_amount", "Kontoumsatz", txn.Dec, money(p.k.sign*p.bank.Amount)))
	}
	if len(p.items) > 0 {
		t := txn.Table{Name: "items", Title: "Offene Rechnungen", Editable: true, FixedRows: true, Rows: [][]string{}, Columns: []txn.Column{
			{Field: "number", Header: "Rechnung", Type: txn.Char, Width: 110},
			{Field: "document_date", Header: "Belegdatum", Type: txn.Date, Width: 100},
			{Field: "due_date", Header: "Fällig am", Type: txn.Date, Width: 100},
			{Field: "reference", Header: "Referenz", Type: txn.Char, Width: 130},
			amountCol("gross", "Brutto"), amountCol("paid", "Bezahlt"), amountCol("open", "Offen"),
			{Field: "discount_date", Header: "Skonto bis", Type: txn.Date, Width: 100},
			inputCol("amount", "Zahlung"), inputCol("discount", "Skonto"),
		}}
		for i := range t.Columns { // alle Eingabespalten ohne Rollen sichtbar
			t.Columns[i].Width = min(t.Columns[i].Width, 100)
		}
		for i, o := range p.items {
			t.Rows = append(t.Rows, []string{o.Number, txn.FormatDate(o.Date), txn.FormatDate(o.Due), o.Reference, money(o.Gross), money(o.Paid), money(o.open()),
				dateOrEmpty(o.Until), amountOrEmpty(a.pay[i]), amountOrEmpty(a.discount[i])})
		}
		s.AddTable(t).Fn(txn.OKSave, "Buchen", "💾", "recommended").Fn(okClearAll, "Alle ausgleichen", "✓", "")
	} else {
		s.Fn(txn.OKSave, "Buchen", "💾", "recommended")
	}
	if len(p.advances) > 0 {
		t := txn.Table{Name: "advances", Title: "Offene Anzahlungen", Editable: true, FixedRows: true, Rows: [][]string{}, Columns: []txn.Column{
			{Field: "document", Header: "Beleg", Type: txn.Char, Width: 110},
			{Field: "posting_date", Header: "Buchungsdatum", Type: txn.Date, Width: 110},
			{Field: "reference", Header: "Referenz", Type: txn.Char, Width: 160},
			amountCol("gross", "Betrag"), amountCol("paid", "Verrechnet"), amountCol("open", "Offen"), inputCol("amount", "Verrechnung"),
		}}
		for i, v := range p.advances {
			t.Rows = append(t.Rows, []string{v.Key, txn.FormatDate(v.Date), v.Reference, money(v.Amount), money(v.Used), money(v.open()), amountOrEmpty(a.used[i])})
		}
		s.AddTable(t)
	}
	p.creditTable(s, a)
	if p.more {
		s.Msg("W", "Es werden nur die ältesten %d offenen Rechnungen gezeigt", maxItems)
	}
	return s
}

func dateOrEmpty(d *time.Time) string {
	if d == nil {
		return ""
	}
	return txn.FormatDate(*d)
}

func (p *payment) payInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	a, err := p.allocate(in)
	if err != nil {
		return nil, err
	}
	date, err := parseDate(in, "posting_date", "Buchungsdatum")
	if err != nil {
		return nil, err
	}
	f := in.Fields
	f["posting_date"] = txn.FormatDate(date)
	if in.OK == okClearAll {
		for i, o := range p.items {
			a.discount[i] = o.offer(date)
			a.pay[i] = o.open() - a.discount[i]
		}
	}
	paid, used, cash := sum(a.pay), sum(a.used), a.cash()
	switch {
	case used > 0 && a.advance > 0:
		return nil, txn.FieldErrorf("advance", "Bitte entweder eine neue Anzahlung erfassen oder eine vorhandene verrechnen")
	case cash < 0 && paid+used+a.advance > 0:
		if sum(a.credits) > 0 {
			return nil, txn.Errorf("Verrechnung und Gutschriften %s sind höher als die Zahlungen auf Rechnungen %s", money(used+sum(a.credits)), money(paid+a.advance))
		}
		fallthrough
	case cash < 0 && sum(a.credits) == 0:
		return nil, txn.Errorf("Die Verrechnung %s ist höher als die Zahlungen auf Rechnungen %s", money(used), money(paid))
	}
	for i, v := range p.advances {
		if a.used[i] > 0 && date.Before(v.Date) {
			return nil, txn.FieldErrorf("posting_date", "Buchungsdatum darf nicht vor dem Datum der Anzahlung %s liegen", v.Key)
		}
	}
	var bank line
	if cash != 0 && in.OK != okClearAll {
		if bank, err = p.moneyAccount(c, in.Get("account")); err != nil {
			return nil, err
		}
	}
	if paid+a.advance+sum(a.credits) == 0 {
		if in.OK == txn.OKSave {
			return nil, txn.Errorf("Bitte mindestens eine Rechnung mit einem Zahlbetrag versehen oder eine Anzahlung eintragen")
		}
		return p.payScreen(f, a), nil
	}
	if in.OK != txn.OKSave {
		s := p.payScreen(f, a)
		for i, o := range p.items {
			if offer := o.offer(date); a.discount[i] > offer {
				s.Msg("W", "Rechnung %s: Skonto %s ist höher als das vereinbarte Skonto %s", o.Number, money(a.discount[i]), money(offer))
			}
		}
		if p.bank != nil && cash != p.k.sign*p.bank.Amount {
			s.Msg("W", "Zahlbetrag %s und Kontoumsatz %s sind verschieden", money(cash), money(p.k.sign*p.bank.Amount))
		}
		return s.Msg("I", "Eingaben geprüft, noch nicht gebucht"), nil
	}
	if p.bank != nil && cash != p.k.sign*p.bank.Amount {
		return nil, txn.Errorf("Zahlbetrag %s und Kontoumsatz %s sind verschieden", money(cash), money(p.k.sign*p.bank.Amount))
	}
	b, err := p.book(c, date, bank, in.Get("reference"), a)
	if err != nil {
		return nil, err
	}
	if p.bank != nil {
		if err := linkBank(c, p.bank, b.id); err != nil {
			return nil, err
		}
	}
	currency := p.currency
	s := p.reset()
	if cash == 0 {
		return s.Msg("S", "Verrechnung mit Beleg %s gebucht, vollständig ausgeglichene Rechnungen: %d", b.key, b.cleared), nil
	}
	return s.Msg("S", "Zahlung über %s %s mit Beleg %s gebucht, vollständig ausgeglichene Rechnungen: %d", money(cash), currency, b.key, b.cleared), nil
}

// allocate liest die Beträge und prüft sie gegen die angezeigten offenen Posten.
func (p *payment) allocate(in txn.Input) (allocation, error) {
	a := p.blank()
	var err error
	for _, r := range in.Rows["items"] {
		n, err := strconv.Atoi(r[txn.RowNo])
		if err != nil || n < 1 || n > len(p.items) {
			return a, txn.Errorf("Zeile nicht gefunden")
		}
		o := p.items[n-1]
		where := txn.T("Rechnung %s", o.Number)
		pay, err := txn.ParseDecimal(txn.T("%s, %s", where, txn.Label("Zahlung")), r["amount"], 2)
		if err != nil {
			return a, err
		}
		discount, err := txn.ParseDecimal(txn.T("%s, %s", where, txn.Label("Skonto")), r["discount"], 2)
		if err != nil {
			return a, err
		}
		if pay+discount > o.open() {
			return a, txn.Errorf("%s: Zahlung %s ist höher als der offene Betrag %s", where, money(pay+discount), money(o.open()))
		}
		if discount > 0 && pay == 0 {
			return a, txn.Errorf("%s: Skonto gibt es nur zusammen mit einer Zahlung", where)
		}
		a.pay[n-1], a.discount[n-1] = pay, discount
	}
	for _, r := range in.Rows["advances"] {
		n, err := strconv.Atoi(r[txn.RowNo])
		if err != nil || n < 1 || n > len(p.advances) {
			return a, txn.Errorf("Zeile nicht gefunden")
		}
		v := p.advances[n-1]
		where := txn.T("Anzahlung %s", v.Key)
		used, err := txn.ParseDecimal(txn.T("%s, %s", where, txn.Label("Verrechnung")), r["amount"], 2)
		if err != nil {
			return a, err
		}
		if used > v.open() {
			return a, txn.Errorf("%s: Verrechnung %s ist höher als der offene Betrag %s", where, money(used), money(v.open()))
		}
		a.used[n-1] = used
	}
	if err = p.allocateCredits(in, a); err != nil {
		return a, err
	}
	if a.advance, err = txn.ParseDecimal("Anzahlung (ohne Rechnung)", in.Get("advance"), 2); err != nil {
		return a, txn.FieldErrorf("advance", "%s", err)
	}
	return a, nil
}

// moneyAccount prüft das Konto, über das gezahlt wird: ein Aktivkonto, das keine
// Automatik bebucht (Forderungen, Bestand, Vorsteuer, Anzahlungen).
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
	}
	var automatic bool
	if err := c.Tx.QueryRow(c, `SELECT EXISTS (SELECT 1 FROM account_determination WHERE tenant_id = $1 AND account_number = $2)
		OR EXISTS (SELECT 1 FROM tax_code WHERE tenant_id = $1 AND account_number = $2)`, c.TenantID, number).Scan(&automatic); err != nil {
		return l, err
	}
	if automatic || a.kind != "ASSET" || slices.ContainsFunc(p.items, func(o openItem) bool { return o.AccountID == a.id }) ||
		slices.ContainsFunc(p.advances, func(v advance) bool { return v.AccountID == a.id }) {
		return l, txn.FieldErrorf("account", "Konto %s ist kein Geldkonto. Bitte ein Bank- oder Kassenkonto wählen", number)
	}
	l.AccountID, l.Name = a.id, a.name
	return l, nil
}

// booked ist das Ergebnis einer gebuchten Zahlung.
type booked struct {
	id      uuid.UUID
	key     string
	cleared int // vollständig ausgeglichene Rechnungen
}

// discountTax ist der Anteil eines Steuerkennzeichens am Skonto einer Rechnung.
type discountTax struct {
	code            string
	rate, base, tax int64
}

// discountEntries teilt das Skonto in Nettoanteil und Steuerkorrektur je
// Kennzeichen; parts hält die Aufteilung für Voranmeldung und DATEV fest. Gerundet wird auf die Summe aller Skonti der Rechnung, der
// Nettoanteil nimmt den Rest: So geht jeder Beleg centgenau auf.
func (p *payment) discountEntries(c *txn.Ctx, o openItem, discount int64, text string) (out []Entry, parts []discountTax, err error) {
	rows, err := c.Tx.Query(c, `SELECT t.code, t.name, (x.rate*100)::bigint, t.account_number, (x.tax*100)::bigint, (x.base*100)::bigint
		FROM invoice_tax x JOIN tax_code t ON t.tenant_id = x.tenant_id AND t.code = x.tax_code
		WHERE x.tenant_id = $1 AND x.invoice_id = $2 ORDER BY t.code`, c.TenantID, o.ID)
	if err != nil {
		return nil, nil, err
	}
	net := discount
	var t TaxCode
	var tax, base int64
	if _, err = pgx.ForEachRow(rows, []any{&t.Code, &t.Name, &t.Rate, &t.Account, &tax, &base}, func() error {
		part := Share(o.Discounted+discount, tax, o.Gross) - Share(o.Discounted, tax, o.Gross)
		net -= part
		parts = append(parts, discountTax{t.Code, t.Rate, Share(o.Discounted+discount, base, o.Gross) - Share(o.Discounted, base, o.Gross), part})
		out = append(out, Entry{Tax: t, Amount: p.k.sign * part, Text: text})
		return nil
	}); err != nil {
		return nil, nil, err
	}
	// Der größte Teil nimmt den Rundungsrest, damit die Entgelte genau das Nettoskonto ergeben.
	largest, rest := 0, net
	for i, x := range parts {
		rest -= x.base
		if x.base > parts[largest].base {
			largest = i
		}
	}
	if len(parts) > 0 {
		parts[largest].base += rest
	}
	return append([]Entry{{Purpose: p.k.discount, Amount: p.k.sign * net, Text: text}}, out...), parts, nil
}

// book bucht die Zahlung und gleicht die Rechnungen aus. Aus Sicht des Eingangs:
// Geldkonto, verrechnete Anzahlungen und Skonto an Forderungen und neue Anzahlung.
func (p *payment) book(c *txn.Ctx, date time.Time, bank line, reference string, a allocation) (out booked, err error) {
	invoices, advances := []uuid.UUID{}, []uuid.UUID{}
	for i, o := range p.items {
		if a.pay[i] > 0 {
			invoices = append(invoices, o.ID)
		}
	}
	for i, v := range p.advances {
		if a.used[i] > 0 {
			advances = append(advances, v.ID)
		}
	}
	for i, o := range p.credits {
		if a.credits[i] > 0 {
			invoices = append(invoices, o.ID)
		}
	}
	// Erst sperren, dann in einer neuen Anweisung lesen: So zählen auch Zahlungen
	// und Stornos, auf deren Ende die Sperre gewartet hat.
	if _, err = c.Tx.Exec(c, `SELECT 1 FROM invoice WHERE tenant_id = $1 AND id = ANY($2) ORDER BY id FOR UPDATE`, c.TenantID, invoices); err != nil {
		return out, err
	}
	if _, err = c.Tx.Exec(c, `SELECT 1 FROM payment WHERE tenant_id = $1 AND id = ANY($2) ORDER BY id FOR UPDATE`, c.TenantID, advances); err != nil {
		return out, err
	}
	nowItems, err := queryOpen(c, p.k, p.partner.ID, p.currency, invoices)
	if err != nil {
		return out, err
	}
	nowAdvances, err := queryAdvances(c, p.k, p.partner.ID, p.currency, advances)
	if err != nil {
		return out, err
	}

	d := document{DocumentDate: date, PostingDate: date, Reference: reference, Currency: p.currency}
	add := func(l line, amount int64) { // amount: Soll positiv
		if amount > 0 {
			l.Debit = amount
		} else {
			l.Credit = -amount
		}
		if amount != 0 {
			d.Lines = append(d.Lines, l)
		}
	}
	sign, cash := p.k.sign, a.cash()
	switch {
	case cash < 0:
		d.HeaderText = "Erstattung an Kunde " + p.partner.Number
	case cash == 0:
		d.HeaderText = p.k.settleText + p.partner.Number
	case len(invoices) == 0:
		d.HeaderText = p.k.advanceText + p.partner.Number
	default:
		d.HeaderText = p.k.header + p.partner.Number
	}
	add(bank, sign*cash)
	usedAudit, itemAudit := []map[string]any{}, []map[string]any{}
	for i, shown := range p.advances {
		if a.used[i] == 0 {
			continue
		}
		n := slices.IndexFunc(nowAdvances, func(v advance) bool { return v.ID == shown.ID })
		if n < 0 || nowAdvances[n].open() != shown.open() {
			return out, txn.Errorf("Anzahlung %s wurde inzwischen verrechnet oder storniert. Bitte zurückgehen und neu öffnen", shown.Key)
		}
		add(line{AccountID: shown.AccountID, Account: shown.Account, Name: shown.AccountName, Text: "Verrechnung Anzahlung " + shown.Key}, sign*a.used[i])
		usedAudit = append(usedAudit, map[string]any{"document": shown.Key, "amount": txn.SQLDecimal(a.used[i], 2)})
	}
	credits, creditAudit, err := p.bookCredits(c, a, invoices)
	if err != nil {
		return out, err
	}
	for _, l := range credits {
		add(l, sign*l.Debit)
	}
	var entries []Entry
	discounts := map[uuid.UUID][]discountTax{}
	for i, shown := range p.items {
		if a.pay[i] == 0 {
			continue
		}
		n := slices.IndexFunc(nowItems, func(o openItem) bool { return o.ID == shown.ID })
		if n < 0 || nowItems[n].open() != shown.open() {
			return out, txn.Errorf("Rechnung %s wurde inzwischen bezahlt oder storniert. Bitte zurückgehen und neu öffnen", shown.Number)
		}
		o, amount := nowItems[n], a.pay[i]+a.discount[i]
		if amount == o.open() {
			out.cleared++
		}
		suffix := " " + string(p.k.invoiceName) + " " + o.Number
		if o.Reference != "" {
			suffix += " (" + o.Reference + ")"
		}
		add(line{AccountID: o.AccountID, Account: o.Account, Name: o.AccountName, Text: "Ausgleich" + suffix}, -sign*amount)
		if a.discount[i] > 0 {
			more, parts, err := p.discountEntries(c, o, a.discount[i], "Skonto"+suffix)
			if err != nil {
				return out, err
			}
			discounts[o.ID] = parts
			entries = append(entries, more...)
		}
		itemAudit = append(itemAudit, map[string]any{"invoice": o.Number, "amount": txn.SQLDecimal(amount, 2), "discount": txn.SQLDecimal(a.discount[i], 2)})
	}
	if a.advance > 0 {
		entries = append(entries, Entry{Purpose: p.k.advance, Amount: -sign * a.advance, Text: p.k.advanceText + p.partner.Number})
	}
	var advanceAccount *uuid.UUID
	if len(entries) > 0 {
		lines, err := entryLines(c, entries)
		if err != nil {
			return out, err
		}
		if a.advance > 0 {
			advanceAccount = &lines[len(lines)-1].AccountID
		}
		d.Lines = append(d.Lines, lines...)
	}
	slices.SortStableFunc(d.Lines, func(x, y line) int { // Soll vor Haben
		return min(int(x.Credit), 1) - min(int(y.Credit), 1)
	})
	if err = post(c, &d); err != nil {
		return out, err
	}

	if err = c.Tx.QueryRow(c, `INSERT INTO payment (tenant_id, kind, partner_id, gl_document_id, advance, advance_account_id, created_by)
		VALUES ($1,$2,$3,$4,$5::text::numeric,$6,$7) RETURNING id`, c.TenantID, p.k.db, p.partner.ID, d.ID, txn.SQLDecimal(a.advance, 2),
		advanceAccount, c.UserID.String()).Scan(&out.id); err != nil {
		return out, err
	}
	b := &pgx.Batch{}
	for i, o := range p.items {
		if a.pay[i] > 0 {
			b.Queue(`INSERT INTO payment_item (tenant_id, payment_id, invoice_id, amount, discount) VALUES ($1,$2,$3,$4::text::numeric,$5::text::numeric)`,
				c.TenantID, out.id, o.ID, txn.SQLDecimal(a.pay[i]+a.discount[i], 2), txn.SQLDecimal(a.discount[i], 2))
		}
		for _, x := range discounts[o.ID] {
			b.Queue(`INSERT INTO payment_item_tax (tenant_id, payment_id, invoice_id, tax_code, rate, base, tax)
				VALUES ($1,$2,$3,$4,$5::text::numeric,$6::text::numeric,$7::text::numeric)`,
				c.TenantID, out.id, o.ID, x.code, txn.SQLDecimal(x.rate, 2), txn.SQLDecimal(x.base, 2), txn.SQLDecimal(x.tax, 2))
		}
	}
	for i, o := range p.credits {
		if a.credits[i] > 0 {
			b.Queue(`INSERT INTO payment_item (tenant_id, payment_id, invoice_id, amount, discount) VALUES ($1,$2,$3,$4::text::numeric,0)`,
				c.TenantID, out.id, o.ID, txn.SQLDecimal(a.credits[i], 2))
		}
	}
	for i, v := range p.advances {
		if a.used[i] > 0 {
			b.Queue(`INSERT INTO payment_advance (tenant_id, payment_id, advance_id, amount) VALUES ($1,$2,$3,$4::text::numeric)`,
				c.TenantID, out.id, v.ID, txn.SQLDecimal(a.used[i], 2))
		}
	}
	if err = c.Tx.SendBatch(c, b).Close(); err != nil {
		return out, err
	}
	out.key = d.key()
	return out, c.Audit("create", "payment", out.key, nil, map[string]any{"kind": p.k.db, "partner": p.partner.Number, "currency": p.currency,
		"cash": txn.SQLDecimal(cash, 2), "advance": txn.SQLDecimal(a.advance, 2), "invoices": itemAudit, "advances_used": usedAudit,
		"credits_used": creditAudit})
}
