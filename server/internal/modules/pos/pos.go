// Package pos übernimmt Umsätze eines fremden Kassensystems: über die Schnittstelle
// /api/v1/pos oder als Datei in ZKASSE. TALVIX ist selbst keine Kasse; Einzelaufzeichnung,
// Bon und technische Sicherheitseinrichtung bleiben Sache des Kassensystems.
// Regeln: docs/KASSE.md.
package pos

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/datev"
	"github.com/talvix/server/internal/modules/finance"
	"github.com/talvix/server/internal/modules/logistics"
	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
)

// Code ist die Transaktion; ihr Recht gilt auch für die Schnittstelle.
const Code = "ZKASSE"

// Stand eines Umsatzes.
const (
	Open      = "OPEN" // gespeichert, aber noch nicht gebucht
	Posted    = "POSTED"
	Reversed  = "REVERSED"
	Discarded = "DISCARDED"
)

// Herkunft eines Umsatzes.
const (
	FromAPI  = "API"
	FromFile = "FILE"
)

const (
	Currency  = "EUR"
	maxLines  = 500
	maxAmount = 99_999_999_999 // Cent je Bon
)

// Line ist eine Position. Quantity und Gross sind bei Rückgaben negativ.
type Line struct {
	Code        string // Barcode oder Materialnummer; leer: ohne Artikel
	Description string
	Quantity    int64 // Tausendstel der Basismengeneinheit
	Gross       int64 // Cent
	TaxRate     int64 // Hundertstel Prozent
}

// Sale ist ein Bon oder ein Tagesabschluss.
type Sale struct {
	Register, Receipt string
	Date              time.Time
	Lines             []Line
	Cash, Card        int64 // Cent
}

func (s *Sale) gross() (sum int64) {
	for _, l := range s.Lines {
		sum += l.Gross
	}
	return sum
}

func text(label, v string, limit int, required bool) error {
	switch {
	case required && v == "":
		return txn.Errorf("%s ist Pflicht", txn.Label(label))
	case utf8.RuneCountInString(v) > limit:
		return txn.Errorf("%s: höchstens %d Zeichen", txn.Label(label), limit)
	case !utf8.ValidString(v) || strings.ContainsFunc(v, unicode.IsControl):
		return txn.Errorf("%s enthält ungültige Zeichen", txn.Label(label))
	}
	return nil
}

func money(v int64) string { return txn.FormatDecimal(v, 2) }

// check prüft den Umsatz in sich, ohne Datenbank. Was hier scheitert, wird nicht gespeichert.
func (s *Sale) check() error {
	if err := text("Kasse", s.Register, 20, true); err != nil {
		return err
	}
	if err := text("Bon", s.Receipt, 40, true); err != nil {
		return err
	}
	// Der Server kann in einer anderen Zeitzone stehen als die Kasse.
	if s.Date.After(time.Now().Add(14 * time.Hour)) {
		return txn.Errorf("Verkaufsdatum darf nicht in der Zukunft liegen")
	}
	if len(s.Lines) == 0 {
		return txn.Errorf("Der Umsatz hat keine Positionen")
	}
	if len(s.Lines) > maxLines {
		return txn.Errorf("Höchstens %d Positionen je Bon", maxLines)
	}
	for i, l := range s.Lines {
		if err := text("Code", l.Code, 40, false); err != nil {
			return err
		}
		if err := text("Bezeichnung", l.Description, 200, false); err != nil {
			return err
		}
		switch {
		case l.Quantity == 0:
			return txn.Errorf("Position %d: Menge darf nicht 0 sein", i+1)
		case l.TaxRate < 0 || l.TaxRate > 10000:
			return txn.Errorf("Position %d: Steuersatz muss zwischen 0 und 100 liegen", i+1)
		case l.Code != "" && (l.Quantity < 0 && l.Gross > 0 || l.Quantity > 0 && l.Gross < 0):
			return txn.Errorf("Position %d: Menge und Betrag müssen dasselbe Vorzeichen haben", i+1)
		case max(l.Gross, -l.Gross) > maxAmount:
			return txn.Errorf("Betrag ist zu groß")
		}
	}
	gross := s.gross()
	if max(gross, -gross, s.Cash, -s.Cash, s.Card, -s.Card) > maxAmount {
		return txn.Errorf("Betrag ist zu groß")
	}
	if paid := s.Cash + s.Card; paid != gross {
		return txn.Errorf("Zahlungen (%s) und Positionen (%s) ergeben nicht denselben Betrag", money(paid), money(gross))
	}
	return nil
}

func (s *Sale) digest() (string, error) {
	b, err := json.Marshal(struct {
		Sale
		Date string // ohne Uhrzeit
	}{*s, s.Date.Format(time.DateOnly)})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), err
}

// ErrConflict: Unter dieser Nummer ist ein Umsatz mit anderem Inhalt gespeichert.
var ErrConflict = errors.New("pos: Bon mit anderem Inhalt vorhanden")

// State ist der gespeicherte Stand eines Umsatzes.
type State struct {
	ID                uuid.UUID
	Register, Receipt string
	Date              time.Time
	Gross             int64
	Source            string
	Status, Message   string
	Document          string // Buchungsbeleg „Nummer/Jahr"
	Issue, Return     string // Nummern der Warenbewegungen

	gl, issue, back *uuid.UUID
}

const selectState = `SELECT s.id, s.register, s.receipt, s.sold_on, (s.gross*100)::bigint, s.source, s.status, s.message,
		coalesce(g.number || '/' || g.fiscal_year, ''), coalesce(a.number, ''), coalesce(r.number, ''), s.gl_document_id, s.issue_id, s.return_id
	FROM pos_sale s LEFT JOIN gl_document g ON g.tenant_id = s.tenant_id AND g.id = s.gl_document_id
	LEFT JOIN goods_movement a ON a.tenant_id = s.tenant_id AND a.id = s.issue_id
	LEFT JOIN goods_movement r ON r.tenant_id = s.tenant_id AND r.id = s.return_id WHERE s.tenant_id = $1 `

func scanState(row pgx.CollectableRow) (s State, err error) {
	err = row.Scan(&s.ID, &s.Register, &s.Receipt, &s.Date, &s.Gross, &s.Source, &s.Status, &s.Message, &s.Document, &s.Issue, &s.Return, &s.gl, &s.issue, &s.back)
	return s, err
}

func one(c *txn.Ctx, where string, args ...any) (State, error) {
	rows, err := c.Tx.Query(c, selectState+where, append([]any{c.TenantID}, args...)...)
	if err != nil {
		return State{}, err
	}
	return pgx.CollectExactlyOneRow(rows, scanState)
}

// Find liefert den Umsatz zu Kasse und Bon; pgx.ErrNoRows, wenn es ihn nicht gibt.
func Find(c *txn.Ctx, register, receipt string) (State, error) {
	return one(c, `AND s.register = $2 AND s.receipt = $3`, register, receipt)
}

func key(register, receipt string) string { return register + "/" + receipt }

// Take prüft, speichert und bucht einen Umsatz. Derselbe Umsatz darf beliebig oft kommen:
// Er wird einmal gebucht, und was noch offen ist, wird erneut versucht. Lässt er sich nicht
// buchen, bleibt er mit dem Grund offen.
func Take(c *txn.Ctx, s Sale, source string) (st State, created bool, err error) {
	if err := s.check(); err != nil {
		return st, false, err
	}
	if created, err = s.save(c, source); err != nil {
		return st, false, err
	}
	if st, err = Find(c, s.Register, s.Receipt); err != nil || st.Status != Open {
		return st, created, err
	}
	st, err = Post(c, st.ID)
	return st, created, err
}

func (s *Sale) save(c *txn.Ctx, source string) (created bool, err error) {
	digest, err := s.digest()
	if err != nil {
		return false, err
	}
	var id uuid.UUID
	err = c.Tx.QueryRow(c, `INSERT INTO pos_sale (tenant_id, register, receipt, sold_on, gross, source, digest, created_by, changed_by)
		VALUES ($1,$2,$3,$4,$5::text::numeric,$6,$7,$8,$8) ON CONFLICT (tenant_id, register, receipt) DO NOTHING RETURNING id`,
		c.TenantID, s.Register, s.Receipt, s.Date, txn.SQLDecimal(s.gross(), 2), source, digest, c.UserID.String()).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		var stored string
		if err := c.Tx.QueryRow(c, `SELECT digest FROM pos_sale WHERE tenant_id = $1 AND register = $2 AND receipt = $3`,
			c.TenantID, s.Register, s.Receipt).Scan(&stored); err != nil {
			return false, err
		}
		if stored != digest {
			return false, ErrConflict
		}
		return false, nil
	}
	if err != nil {
		return false, err
	}
	b := &pgx.Batch{}
	for i, l := range s.Lines {
		b.Queue(`INSERT INTO pos_sale_item (tenant_id, sale_id, pos, code, description, quantity, gross, tax_rate)
			VALUES ($1,$2,$3,$4,$5,$6::text::numeric,$7::text::numeric,$8::text::numeric)`, c.TenantID, id, i+1, l.Code, l.Description,
			txn.SQLDecimal(l.Quantity, 3), txn.SQLDecimal(l.Gross, 2), txn.SQLDecimal(l.TaxRate, 2))
	}
	for method, amount := range map[string]int64{"CASH": s.Cash, "CARD": s.Card} {
		if amount != 0 {
			b.Queue(`INSERT INTO pos_sale_payment (tenant_id, sale_id, method, amount) VALUES ($1,$2,$3,$4::text::numeric)`,
				c.TenantID, id, method, txn.SQLDecimal(amount, 2))
		}
	}
	if err := c.Tx.SendBatch(c, b).Close(); err != nil {
		return false, err
	}
	return true, c.Audit("create", "pos_sale", key(s.Register, s.Receipt), nil, map[string]any{"sold_on": s.Date.Format(time.DateOnly),
		"gross": txn.SQLDecimal(s.gross(), 2), "source": source, "digest": digest})
}

// lock sperrt den Umsatz, damit ihn niemand gleichzeitig bucht, storniert oder verwirft.
func lock(c *txn.Ctx, id uuid.UUID) (State, error) {
	if _, err := c.Tx.Exec(c, `SELECT 1 FROM pos_sale WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, c.TenantID, id); err != nil {
		return State{}, err
	}
	return one(c, `AND s.id = $2`, id)
}

func lines(c *txn.Ctx, id uuid.UUID) ([]Line, error) {
	rows, err := c.Tx.Query(c, `SELECT code, description, (quantity*1000)::bigint, (gross*100)::bigint, (tax_rate*100)::bigint
		FROM pos_sale_item WHERE tenant_id = $1 AND sale_id = $2 ORDER BY pos`, c.TenantID, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Line])
}

func payments(c *txn.Ctx, id uuid.UUID) (cash, card int64, err error) {
	err = c.Tx.QueryRow(c, `SELECT coalesce(sum(amount) FILTER (WHERE method = 'CASH'), 0)*100, coalesce(sum(amount) FILTER (WHERE method = 'CARD'), 0)*100
		FROM pos_sale_payment WHERE tenant_id = $1 AND sale_id = $2`, c.TenantID, id).Scan(&cash, &card)
	return cash, card, err
}

// Post bucht einen offenen Umsatz ganz oder gar nicht. Ein Bedienfehler (Material fehlt,
// Bestand reicht nicht, Periode geschlossen) ist kein Fehler des Aufrufs: Er steht danach in Message.
func Post(c *txn.Ctx, id uuid.UUID) (State, error) {
	st, err := lock(c, id)
	if err != nil || st.Status != Open {
		return st, err
	}
	savepoint, err := c.Tx.Begin(c)
	if err != nil {
		return st, err
	}
	inner := *c
	inner.Tx = savepoint
	err = book(&inner, &st)
	var user *txn.UserError
	if errors.As(err, &user) {
		if err := savepoint.Rollback(c); err != nil {
			return st, err
		}
		if _, err := c.Tx.Exec(c, `UPDATE pos_sale SET message = $3, changed_at = now(), changed_by = $4 WHERE tenant_id = $1 AND id = $2`,
			c.TenantID, id, user.Error(), c.UserID.String()); err != nil {
			return st, err
		}
		return one(c, `AND s.id = $2`, id)
	}
	if err != nil {
		return st, err // der ganze Schritt wird zurückgerollt
	}
	if err := savepoint.Commit(c); err != nil {
		return st, err
	}
	return one(c, `AND s.id = $2`, id)
}

type taxPart struct {
	code      finance.TaxCode
	base, tax int64
}

// taxes rechnet die Steuer je Satz aus der Summe der Bruttobeträge heraus.
func taxes(c *txn.Ctx, list []Line) (out []taxPart, err error) {
	gross := map[int64]int64{}
	for _, l := range list {
		gross[l.TaxRate] += l.Gross
	}
	codes, err := finance.TaxCodes(c, finance.OutputTax)
	if err != nil {
		return nil, err
	}
	for _, rate := range slices.Backward(slices.Sorted(maps.Keys(gross))) {
		i := slices.IndexFunc(codes, func(t finance.TaxCode) bool { return t.Rate == rate })
		if i < 0 {
			return nil, txn.Errorf("Für %s %% gibt es kein Umsatzsteuerkennzeichen", money(rate))
		}
		tax := datev.Included(gross[rate], rate)
		out = append(out, taxPart{codes[i], gross[rate] - tax, tax})
	}
	return out, nil
}

// goods ordnet die Codes den Materialien zu, verkaufte und zurückgegebene Ware getrennt.
func goods(c *txn.Ctx, list []Line) (sold, returned []logistics.SaleLine, err error) {
	add := func(to *[]logistics.SaleLine, number string, quantity int64) {
		if i := slices.IndexFunc(*to, func(l logistics.SaleLine) bool { return l.Number == number }); i >= 0 {
			(*to)[i].Quantity += quantity
			return
		}
		*to = append(*to, logistics.SaleLine{Number: number, Quantity: quantity})
	}
	for _, l := range list {
		if l.Code == "" {
			continue
		}
		number, err := master.FindScanned(c, "", l.Code)
		if err != nil {
			return nil, nil, err
		}
		if l.Quantity > 0 {
			add(&sold, number, l.Quantity)
		} else {
			add(&returned, number, -l.Quantity)
		}
	}
	return sold, returned, nil
}

func book(c *txn.Ctx, st *State) error {
	if err := finance.EnsureDefaults(c); err != nil {
		return err
	}
	list, err := lines(c, st.ID)
	if err != nil {
		return err
	}
	cash, card, err := payments(c, st.ID)
	if err != nil {
		return err
	}
	parts, err := taxes(c, list)
	if err != nil {
		return err
	}
	sold, returned, err := goods(c, list)
	if err != nil {
		return err
	}
	header := fmt.Sprintf("Kassenumsatz %s %s", st.Register, st.Receipt)
	issue, back, err := logistics.PostSale(c, st.Date, st.Receipt, header, sold, returned)
	if err != nil {
		return err
	}
	entries := []finance.Entry{{Purpose: finance.POSCash, Amount: cash, Text: header}, {Purpose: finance.POSCard, Amount: card, Text: header}}
	b := &pgx.Batch{}
	for _, p := range parts {
		entries = append(entries, finance.Entry{Purpose: finance.Revenue, Amount: -p.base, Text: header}, finance.Entry{Tax: p.code, Amount: -p.tax, Text: header})
		b.Queue(`INSERT INTO pos_sale_tax (tenant_id, sale_id, tax_code, rate, base, tax) VALUES ($1,$2,$3,$4::text::numeric,$5::text::numeric,$6::text::numeric)`,
			c.TenantID, st.ID, p.code.Code, txn.SQLDecimal(p.code.Rate, 2), txn.SQLDecimal(p.base, 2), txn.SQLDecimal(p.tax, 2))
	}
	gl, document, err := finance.Post(c, finance.Posting{DocumentDate: st.Date, PostingDate: st.Date, Reference: st.Receipt, HeaderText: header,
		Currency: Currency, Entries: entries})
	if err != nil {
		return err
	}
	if err := c.Tx.SendBatch(c, b).Close(); err != nil {
		return err
	}
	id := func(m *logistics.Movement) *uuid.UUID {
		if m == nil {
			return nil
		}
		return &m.ID
	}
	return setStatus(c, st, Posted, "", map[string]any{"gl_document": document}, id(issue), id(back), gl)
}

func setStatus(c *txn.Ctx, st *State, status, message string, audit map[string]any, issue, back, gl *uuid.UUID) error {
	if _, err := c.Tx.Exec(c, `UPDATE pos_sale SET status = $3, message = $4, issue_id = $5, return_id = $6, gl_document_id = $7, changed_at = now(), changed_by = $8
		WHERE tenant_id = $1 AND id = $2`, c.TenantID, st.ID, status, message, issue, back, gl, c.UserID.String()); err != nil {
		return err
	}
	audit["status"] = status
	return c.Audit(map[string]string{Posted: "post", Reversed: "reverse", Discarded: "discard"}[status], "pos_sale", key(st.Register, st.Receipt),
		map[string]any{"status": st.Status}, audit)
}

// Discard legt einen offenen Umsatz ab, der nicht gebucht werden soll.
func Discard(c *txn.Ctx, id uuid.UUID, reason string) error {
	if reason == "" {
		return txn.FieldErrorf("reason", "%s ist Pflicht", txn.Label("Grund"))
	}
	st, err := lock(c, id)
	if err != nil {
		return err
	}
	if st.Status != Open {
		return errChanged()
	}
	return setStatus(c, &st, Discarded, reason, map[string]any{"reason": reason}, nil, nil, nil)
}

func errChanged() error {
	return txn.Errorf("Der Umsatz wurde inzwischen geändert. Bitte neu öffnen")
}

// Reverse storniert Beleg und Warenbewegungen eines gebuchten Umsatzes durch Gegenbelege.
func Reverse(c *txn.Ctx, id uuid.UUID, date time.Time) error {
	st, err := lock(c, id)
	if err != nil {
		return err
	}
	if st.Status != Posted {
		return errChanged()
	}
	if date.Before(st.Date) {
		return txn.FieldErrorf("reversal_date", "Stornodatum darf nicht vor dem Buchungsdatum des Belegs liegen")
	}
	// Erst die verkaufte Ware zurück, dann die zurückgegebene heraus: So reicht der Bestand am ehesten.
	audit := map[string]any{}
	if st.issue != nil {
		m, err := logistics.ReverseMovement(c, *st.issue, date)
		if err != nil {
			return err
		}
		audit["issue"] = m.Number
	}
	if st.back != nil {
		m, err := logistics.ReverseMovement(c, *st.back, date)
		if err != nil {
			return err
		}
		audit["return"] = m.Number
	}
	if st.gl != nil {
		_, document, err := finance.Reverse(c, *st.gl, date, st.Receipt)
		if err != nil {
			return err
		}
		audit["gl_document"] = document
	}
	return setStatus(c, &st, Reversed, st.Message, audit, st.issue, st.back, st.gl)
}

// Product ist ein Artikel für den Stamm der Kasse.
type Product struct {
	Number      string  `json:"number"`
	Barcode     string  `json:"barcode"`
	Description string  `json:"description"`
	Unit        string  `json:"unit"`
	NetPrice    *string `json:"net_price"` // EUR ohne Steuer; null, wenn es keinen Preis in EUR gibt
	Stock       *string `json:"stock"`     // null bei Dienstleistungen
}

// Products liefert verkaufbare Materialien nach Nummer, höchstens limit ab after. Der Preis
// ist der allgemeine Verkaufspreis für eine Einheit wie in pricing.Find.
func Products(c *txn.Ctx, after string, limit int) ([]Product, error) {
	rows, err := c.Tx.Query(c, `SELECT m.number, m.barcode, m.description, m.base_unit,
			coalesce(p.price, CASE WHEN m.currency = $4 THEN m.price END)::numeric(17,2)::text,
			CASE WHEN m.type <> 'SERVICE' THEN coalesce(s.quantity, 0)::numeric(17,3)::text END
		FROM material m LEFT JOIN stock s ON s.tenant_id = m.tenant_id AND s.material_id = m.id
		LEFT JOIN LATERAL (SELECT price FROM price_condition x WHERE x.tenant_id = m.tenant_id AND x.side = 'SALES' AND x.material_id = m.id
			AND x.currency = $4 AND current_date BETWEEN x.valid_from AND x.valid_to AND x.min_quantity <= 1 AND x.partner_id IS NULL
			ORDER BY x.valid_from DESC, x.min_quantity DESC LIMIT 1) p ON true
		WHERE m.tenant_id = $1 AND m.number > $2 AND NOT m.blocked ORDER BY m.number LIMIT $3`, c.TenantID, after, limit, Currency)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Product])
}
