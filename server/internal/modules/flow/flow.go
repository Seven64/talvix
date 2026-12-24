// Package flow zeigt den Belegfluss: Auftrag → Warenbewegung → Rechnung →
// Buchungsbeleg samt Stornos. Programme betten Pane ein und bieten die Funktion Code an.
package flow

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/txn"
)

// Code ist der Funktionscode „Belegfluss".
const Code = "FLOW"

// Kind ist eine Belegart, zugleich ihr deutscher Anzeigetext und dessen Schlüssel in i18n.
type Kind string

// Text ist die übersetzbare Bezeichnung für Masken; sie darf nicht in die Datenbank.
func (k Kind) Text() string { return txn.Label(string(k)) }

// KindOf liest die Belegart aus einer mit Text gefüllten Tabellenzelle.
func KindOf(cell string) Kind {
	for k := range codes {
		if cell == k.Text() {
			return k
		}
	}
	return ""
}

const (
	PurchaseOrder   Kind = "Bestellung"
	GoodsReceipt    Kind = "Wareneingang"
	SupplierInvoice Kind = "Eingangsrechnung"
	SalesOrder      Kind = "Kundenauftrag"
	GoodsIssue      Kind = "Warenausgang"
	CustomerInvoice Kind = "Faktura"
	Posting         Kind = "Buchungsbeleg"
)

// codes: Eine dieser Transaktionen muss der Benutzer ausführen dürfen, um Belege der Art zu sehen.
var codes = map[Kind][]string{
	PurchaseOrder:   {"ME23N", "ME22N"},
	GoodsReceipt:    {"MIGO", "MB51"},
	SupplierInvoice: {"MIRO"},
	SalesOrder:      {"VA03", "VA02"},
	GoodsIssue:      {"VL01N", "MB51"},
	CustomerInvoice: {"VF01"},
	Posting:         {"FBL3N"},
}

// Ref bezeichnet einen Beleg. Number ist bei Buchungsbelegen „Nummer/Jahr".
type Ref struct {
	Kind   Kind
	Number string
}

// Viewer liefert die Anzeigemaske eines Belegs.
type Viewer func(c *txn.Ctx, number string) (*txn.Screen, error)

var viewers = map[Kind]Viewer{}

// SetViewer meldet die Anzeige einer Belegart an; nur aus init aufrufen.
func SetViewer(k Kind, v Viewer) { viewers[k] = v }

// allowed meldet, ob der Benutzer Belege dieser Art anzeigen darf.
func allowed(c *txn.Ctx, k Kind) (bool, error) {
	for _, code := range codes[k] {
		err := c.Check("transaction", code, "execute")
		var denied *txn.UserError
		if err == nil {
			return true, nil
		}
		if !errors.As(err, &denied) {
			return false, err
		}
	}
	return false, nil
}

// Pane ist die Belegfluss-Ansicht innerhalb eines Programms.
type Pane struct {
	ref  Ref
	open bool
	doc  *Ref // angezeigter Beleg, sonst nil
}

func (p *Pane) Active() bool { return p.open }

// Close verlässt die Ansicht, nachdem das Programm seinen Beleg wieder zeigt.
func (p *Pane) Close() { *p = Pane{} }

func (p *Pane) Open(c *txn.Ctx, ref Ref) (*txn.Screen, error) {
	s, err := screen(c, ref)
	if err == nil {
		p.ref, p.open, p.doc = ref, true, nil
	}
	return s, err
}

// Input verarbeitet eine Eingabe. Maske nil ohne Fehler: „Zurück" zum Programm;
// dieses zeigt seinen Beleg und ruft danach Close auf.
func (p *Pane) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if p.doc != nil {
		if in.OK != txn.OKBack {
			return view(c, *p.doc)
		}
		s, err := screen(c, p.ref)
		if err == nil {
			p.doc = nil
		}
		return s, err
	}
	switch in.OK {
	case txn.OKBack:
		return nil, nil
	case txn.OKPick:
		ref := Ref{KindOf(in.PickRow["KIND"]), in.PickRow["NUMBER"]}
		s, err := view(c, ref)
		if err == nil {
			p.doc = &ref
		}
		return s, err
	}
	return screen(c, p.ref)
}

// view zeigt einen Beleg nur lesend und ohne eigene Funktionen.
func view(c *txn.Ctx, ref Ref) (*txn.Screen, error) {
	ok, err := allowed(c, ref.Kind)
	if err != nil {
		return nil, err
	}
	if v := viewers[ref.Kind]; ok && v != nil {
		s, err := v(c, ref.Number)
		if err != nil {
			return nil, err
		}
		plain := txn.NewScreen(s.ID, s.Title).WithBack().Add(s.Fields...).AddTable(s.Tables...).ReadOnly()
		for i := range plain.Tables {
			plain.Tables[i].Pickable = false
		}
		return plain, nil
	}
	return nil, txn.Errorf("Keine Berechtigung zum Anzeigen (%s)", ref.Kind.Text())
}

type node struct {
	ref      Ref
	title    string
	date     time.Time
	status   string
	tone     string
	amount   int64
	currency string
}

// graph sind Belege (Auftrag, Bewegungen und Rechnungen, dann Buchungen) und Kanten Vorgänger → Nachfolger.
type graph struct {
	nodes []node
	ids   map[uuid.UUID]int
	edges [][2]int
}

func (g *graph) add(id uuid.UUID, n node) int {
	g.ids[id] = len(g.nodes)
	g.nodes = append(g.nodes, n)
	return len(g.nodes) - 1
}

func (g *graph) edge(from, to uuid.UUID) {
	a, okA := g.ids[from]
	b, okB := g.ids[to]
	if okA && okB {
		g.edges = append(g.edges, [2]int{a, b})
	}
}

func screen(c *txn.Ctx, ref Ref) (*txn.Screen, error) {
	g, err := load(c, ref)
	if err != nil {
		return nil, err
	}
	hidden, err := g.restrict(c, ref)
	if err != nil {
		return nil, err
	}
	t := txn.Table{Name: txn.FlowTable, Title: "Belege", Pickable: true, Rows: [][]string{}, Columns: []txn.Column{
		{Field: "KIND", Header: "Belegart", Type: txn.Char, Width: 140},
		{Field: "NUMBER", Header: "Nummer", Type: txn.Char, Width: 120},
		{Field: "TITLE", Header: "Bezeichnung", Type: txn.Char, Width: 260},
		{Field: "DATE", Header: "Datum", Type: txn.Date, Width: 100},
		{Field: "STATUS", Header: "Status", Type: txn.Char, Width: 150},
		{Field: "AMOUNT", Header: "Betrag", Type: txn.Dec, Width: 130, Align: "right"},
		{Field: "CURRENCY", Header: "Währung", Type: txn.Char, Width: 80},
	}}
	f := &txn.Flow{Edges: [][2]int{}, Tones: []string{}}
	for i, n := range g.nodes {
		if n.ref == ref {
			f.Current = i
		}
		f.Tones = append(f.Tones, n.tone)
		t.Rows = append(t.Rows, []string{n.ref.Kind.Text(), n.ref.Number, n.title, txn.FormatDate(n.date), n.status,
			txn.FormatDecimal(n.amount, 2), n.currency})
	}
	f.Edges = append(f.Edges, g.edges...)
	s := txn.NewScreen("FLOW.1", txn.T("Belegfluss zu %s %s", ref.Kind.Text(), ref.Number)).WithBack().AddTable(t)
	s.Flow = f
	if hidden {
		s.Msg("I", "Einige Belege werden nicht gezeigt, weil Ihnen die Berechtigung zum Anzeigen fehlt")
	}
	return s, nil
}

// restrict entfernt Belege ohne Anzeigerecht; ihre Vorgänger und Nachfolger
// werden direkt verbunden. Der geöffnete Beleg bleibt immer sichtbar.
func (g *graph) restrict(c *txn.Ctx, ref Ref) (hidden bool, err error) {
	rights := map[Kind]bool{}
	keep := make([]bool, len(g.nodes))
	for i, n := range g.nodes {
		ok, known := rights[n.ref.Kind]
		if !known {
			if ok, err = allowed(c, n.ref.Kind); err != nil {
				return false, err
			}
			rights[n.ref.Kind] = ok
		}
		keep[i] = ok || n.ref == ref
	}
	next := make([][]int, len(g.nodes))
	for _, e := range g.edges {
		next[e[0]] = append(next[e[0]], e[1])
	}
	index, nodes := make([]int, len(g.nodes)), []node{}
	for i, n := range g.nodes {
		if keep[i] {
			index[i] = len(nodes)
			nodes = append(nodes, n)
		}
	}
	hidden = len(nodes) < len(g.nodes)
	edges := [][2]int{}
	for i := range g.nodes {
		if !keep[i] {
			continue
		}
		seen := map[int]bool{}
		var walk func(int)
		walk = func(from int) {
			for _, to := range next[from] {
				if seen[to] {
					continue
				}
				seen[to] = true
				if keep[to] {
					edges = append(edges, [2]int{index[i], index[to]})
				} else {
					walk(to)
				}
			}
		}
		walk(i)
	}
	g.nodes, g.edges = nodes, edges
	return hidden, nil
}

// side sind die Tabellen und Spalten einer Belegkette; nur feste Werte.
type side struct {
	order, movement, invoice Kind
	table, itemTable         string
	partnerCol               string
	orderCol, itemCol        string // in goods_movement/invoice und deren Positionen
}

var (
	purchase = side{PurchaseOrder, GoodsReceipt, SupplierInvoice, "purchase_order", "purchase_order_item", "supplier_id", "purchase_order_id", "purchase_item_id"}
	sales    = side{SalesOrder, GoodsIssue, CustomerInvoice, "sales_order", "sales_order_item", "customer_id", "sales_order_id", "sales_item_id"}
)

func load(c *txn.Ctx, ref Ref) (*graph, error) {
	g := &graph{ids: map[uuid.UUID]int{}}
	var po, so *uuid.UUID
	var err error
	switch ref.Kind {
	case PurchaseOrder:
		err = c.Tx.QueryRow(c, `SELECT id, NULL::uuid FROM purchase_order WHERE tenant_id = $1 AND number = $2`, c.TenantID, ref.Number).Scan(&po, &so)
	case SalesOrder:
		err = c.Tx.QueryRow(c, `SELECT NULL::uuid, id FROM sales_order WHERE tenant_id = $1 AND number = $2`, c.TenantID, ref.Number).Scan(&po, &so)
	case GoodsReceipt, GoodsIssue:
		err = c.Tx.QueryRow(c, `SELECT purchase_order_id, sales_order_id FROM goods_movement WHERE tenant_id = $1 AND number = $2`, c.TenantID, ref.Number).Scan(&po, &so)
	case SupplierInvoice, CustomerInvoice:
		err = c.Tx.QueryRow(c, `SELECT purchase_order_id, sales_order_id FROM invoice WHERE tenant_id = $1 AND number = $2`, c.TenantID, ref.Number).Scan(&po, &so)
	case Posting:
		number, y, _ := strings.Cut(ref.Number, "/")
		year, convErr := strconv.Atoi(y)
		if convErr != nil {
			return nil, convErr
		}
		var id uuid.UUID
		if err = c.Tx.QueryRow(c, `SELECT id FROM gl_document WHERE tenant_id = $1 AND fiscal_year = $2 AND number = $3`, c.TenantID, year, number).Scan(&id); err != nil {
			break
		}
		err = c.Tx.QueryRow(c, `SELECT purchase_order_id, sales_order_id FROM goods_movement WHERE tenant_id = $1 AND gl_document_id = $2
			UNION ALL SELECT purchase_order_id, sales_order_id FROM invoice WHERE tenant_id = $1 AND gl_document_id = $2`, c.TenantID, id).Scan(&po, &so)
		if errors.Is(err, pgx.ErrNoRows) {
			return g, g.manualPosting(c, id)
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, txn.Errorf("%s %s ist nicht vorhanden", ref.Kind.Text(), ref.Number)
	}
	if err != nil {
		return nil, err
	}
	if po != nil {
		return g, g.chain(c, purchase, *po)
	}
	if so != nil {
		return g, g.chain(c, sales, *so)
	}
	return nil, fmt.Errorf("flow: %s %s ohne Auftrag", ref.Kind, ref.Number)
}

var (
	logisticsText = regexp.MustCompile(`^(Wareneingang|Eingangsrechnung|Warenausgang|Faktura) ([0-9]+) zu (Bestellung|Kundenauftrag) (\S+)( \(.*\))?$`)
	priceDiffText = regexp.MustCompile(`^Preisdifferenz aus Storno (\S+)$`)
	paymentText   = regexp.MustCompile(`^(Zahlungseingang von Kunde|Zahlungsausgang an Lieferant|Anzahlung von Kunde|Anzahlung an Lieferant|Verrechnung Kunde|Verrechnung Lieferant|Verrechnung Anzahlung) (\S+)$`)
	clearingText  = regexp.MustCompile(`^(Ausgleich|Skonto) (Faktura|Eingangsrechnung) ([0-9]+)( \(.*\))?$`)
	closingText   = regexp.MustCompile(`^Jahresabschluss ([0-9]{4})$`)
	reversalText  = regexp.MustCompile(`^Storno zu Beleg ([0-9]+/[0-9]{4})$`)
)

// HeaderText macht vom System erzeugte Kopftexte von Buchungsbelegen für die
// Anzeige übersetzbar; gespeichert sind sie deutsch. Erfasste Texte bleiben.
func HeaderText(s string) string {
	if m := logisticsText.FindStringSubmatch(s); m != nil {
		return txn.T("%s %s zu %s %s", txn.Label(m[1]), m[2], txn.Label(m[3]), m[4]) + m[5]
	}
	if m := reversalText.FindStringSubmatch(s); m != nil {
		return txn.T("Storno zu Beleg %s", m[1])
	}
	if m := closingText.FindStringSubmatch(s); m != nil {
		return txn.T("Jahresabschluss %s", m[1])
	}
	if m := paymentText.FindStringSubmatch(s); m != nil {
		return txn.T("%s %s", txn.Label(m[1]), m[2])
	}
	if m := clearingText.FindStringSubmatch(s); m != nil {
		return txn.T("%s %s %s", txn.Label(m[1]), txn.Label(m[2]), m[3]) + m[4]
	}
	if m := priceDiffText.FindStringSubmatch(s); m != nil {
		return txn.T("Preisdifferenz aus Storno %s", m[1])
	}
	return s
}

const postingSQL = `SELECT d.id, d.number || '/' || d.fiscal_year, d.header_text, d.posting_date, d.currency, d.reversal_of,
		EXISTS (SELECT 1 FROM gl_document r WHERE r.tenant_id = d.tenant_id AND r.reversal_of = d.id),
		(SELECT (coalesce(sum(amount), 0)*100)::bigint FROM gl_item WHERE tenant_id = d.tenant_id AND document_id = d.id AND side = 'DEBIT')
	FROM gl_document d WHERE d.tenant_id = $1 AND `

type link struct{ from, to uuid.UUID }

// postings liest Buchungsbelege und verbindet Storno und Original.
func (g *graph) postings(c *txn.Ctx, where string, arg any) error {
	rows, err := c.Tx.Query(c, postingSQL+where+` ORDER BY d.created_at, length(d.number), d.number`, c.TenantID, arg)
	if err != nil {
		return err
	}
	defer rows.Close()
	var reversals []link
	for rows.Next() {
		var id uuid.UUID
		var of *uuid.UUID
		var reversed bool
		n := node{ref: Ref{Kind: Posting}}
		if err := rows.Scan(&id, &n.ref.Number, &n.title, &n.date, &n.currency, &of, &reversed, &n.amount); err != nil {
			return err
		}
		n.title = HeaderText(n.title)
		n.status, n.tone = State(of != nil, reversed)
		g.add(id, n)
		if of != nil {
			reversals = append(reversals, link{*of, id})
		}
	}
	for _, l := range reversals {
		g.edge(l.from, l.to)
	}
	return rows.Err()
}

func (g *graph) manualPosting(c *txn.Ctx, id uuid.UUID) error {
	return g.postings(c, `(d.id = $2 OR d.reversal_of = $2 OR d.id = (SELECT reversal_of FROM gl_document WHERE tenant_id = $1 AND id = $2))`, id)
}

// State liefert Statustext und Ton eines gebuchten Belegs.
func State(isReversal, reversed bool) (status, tone string) {
	switch {
	case reversed:
		return txn.T("Storniert"), "E"
	case isReversal:
		return txn.T("Stornobeleg"), ""
	}
	return txn.T("Gebucht"), "S"
}

// Progress ist der Stand von Lieferung und Rechnung eines Auftrags.
type Progress struct {
	Started bool // etwas ist geliefert
	Moved   bool // alles ist geliefert
	Billed  bool // alles ist berechnet
}

// ProgressCols sind die Spalten für Progress, in der Reihenfolge der Felder.
const ProgressCols = `progress.started, progress.moved, progress.billed`

// ProgressJoin ergänzt eine Abfrage auf den Auftrag o um ProgressCols. itemCol
// verweist in Bewegungs- und Rechnungspositionen auf itemTable; nur feste Werte.
func ProgressJoin(itemTable, itemCol string) string {
	return `
		CROSS JOIN LATERAL (SELECT coalesce(bool_or(q.moved > 0), false) AS started,
				coalesce(bool_and(q.moved >= q.quantity), false) AS moved, coalesce(bool_and(q.billed >= q.quantity), false) AS billed
			FROM (SELECT i.quantity,
					coalesce((SELECT sum(x.quantity) FROM goods_movement_item x WHERE x.tenant_id = i.tenant_id AND x.` + itemCol + ` = i.id), 0) AS moved,
					coalesce((SELECT sum(x.quantity) FROM invoice_item x WHERE x.tenant_id = i.tenant_id AND x.` + itemCol + ` = i.id), 0) AS billed
				FROM ` + itemTable + ` i WHERE i.tenant_id = o.tenant_id AND i.order_id = o.id) q) progress`
}

// OrderState ist die einzige Ableitung von Statustext und Ton eines Auftrags.
func OrderState(status string, p Progress) (text, tone string) {
	switch {
	case status == "CANCELLED":
		return txn.T("Storniert"), "E"
	case p.Moved && p.Billed:
		return txn.T("Abgeschlossen"), "S"
	case p.Moved:
		return txn.T("Geliefert, Rechnung offen"), "W"
	case p.Started:
		return txn.T("Teilweise geliefert"), "W"
	}
	return txn.T("Offen"), "W"
}

func (g *graph) chain(c *txn.Ctx, s side, order uuid.UUID) error {
	n := node{ref: Ref{Kind: s.order}}
	var status string
	var p Progress
	if err := c.Tx.QueryRow(c, `SELECT o.number, p.name, o.order_date, o.status, (o.total*100)::bigint, o.currency, `+ProgressCols+`
		FROM `+s.table+` o JOIN partner p ON p.tenant_id = o.tenant_id AND p.id = o.`+s.partnerCol+ProgressJoin(s.itemTable, s.itemCol)+`
		WHERE o.tenant_id = $1 AND o.id = $2`, c.TenantID, order).
		Scan(&n.ref.Number, &n.title, &n.date, &status, &n.amount, &n.currency, &p.Started, &p.Moved, &p.Billed); err != nil {
		return err
	}
	n.status, n.tone = OrderState(status, p)
	g.add(order, n)

	rows, err := c.Tx.Query(c, `
		SELECT m.seq, true, m.id, m.number, m.reference, m.posting_date, m.currency, m.reversal_of, m.gl_document_id,
			(SELECT (sum(value)*100)::bigint FROM goods_movement_item WHERE tenant_id = m.tenant_id AND movement_id = m.id),
			EXISTS (SELECT 1 FROM goods_movement r WHERE r.tenant_id = m.tenant_id AND r.reversal_of = m.id)
		FROM goods_movement m WHERE m.tenant_id = $1 AND m.`+s.orderCol+` = $2
		UNION ALL
		SELECT v.seq, false, v.id, v.number, v.reference, v.posting_date, v.currency, v.reversal_of, v.gl_document_id,
			(v.gross*100)::bigint, v.cancelled
		FROM invoice v WHERE v.tenant_id = $1 AND v.`+s.orderCol+` = $2
		ORDER BY 1`, c.TenantID, order)
	if err != nil {
		return err
	}
	defer rows.Close()
	var links []link
	glIDs := []uuid.UUID{}
	for rows.Next() {
		var seq int64
		var movement, reversed bool
		var id uuid.UUID
		var of, gl *uuid.UUID
		d := node{ref: Ref{Kind: s.invoice}}
		if err := rows.Scan(&seq, &movement, &id, &d.ref.Number, &d.title, &d.date, &d.currency, &of, &gl, &d.amount, &reversed); err != nil {
			return err
		}
		if movement {
			d.ref.Kind = s.movement
		}
		if d.title == "" {
			d.title = n.title
		}
		d.status, d.tone = State(of != nil, reversed)
		g.add(id, d)
		switch {
		case of != nil:
			links = append(links, link{*of, id})
		case movement:
			links = append(links, link{order, id})
		}
		if gl != nil {
			glIDs = append(glIDs, *gl)
			links = append(links, link{id, *gl})
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	// Rechnungen folgen den Bewegungen, die bei ihrer Buchung wirksam waren.
	rows, err = c.Tx.Query(c, `SELECT DISTINCT m.id, v.id
		FROM goods_movement m
		JOIN goods_movement_item mi ON mi.tenant_id = m.tenant_id AND mi.movement_id = m.id
		JOIN invoice_item vi ON vi.tenant_id = mi.tenant_id AND vi.`+s.itemCol+` = mi.`+s.itemCol+`
		JOIN invoice v ON v.tenant_id = vi.tenant_id AND v.id = vi.invoice_id
		LEFT JOIN goods_movement r ON r.tenant_id = m.tenant_id AND r.reversal_of = m.id
		WHERE m.tenant_id = $1 AND m.`+s.orderCol+` = $2 AND m.reversal_of IS NULL AND v.reversal_of IS NULL
			AND m.seq < v.seq AND (r.seq IS NULL OR r.seq > v.seq)`, c.TenantID, order)
	if err != nil {
		return err
	}
	var l link
	if _, err = pgx.ForEachRow(rows, []any{&l.from, &l.to}, func() error { links = append(links, l); return nil }); err != nil {
		return err
	}
	// Zahlungen folgen der Rechnung und einer verrechneten Anzahlung, ihr Storno hängt an der Zahlung.
	rows, err = c.Tx.Query(c, `SELECT DISTINCT v.id, p.gl_document_id, r.id, a.gl_document_id
		FROM invoice v JOIN payment_item pi ON pi.tenant_id = v.tenant_id AND pi.invoice_id = v.id
		JOIN payment p ON p.tenant_id = pi.tenant_id AND p.id = pi.payment_id
		LEFT JOIN gl_document r ON r.tenant_id = p.tenant_id AND r.reversal_of = p.gl_document_id
		LEFT JOIN payment_advance pa ON pa.tenant_id = p.tenant_id AND pa.payment_id = p.id
		LEFT JOIN payment a ON a.tenant_id = pa.tenant_id AND a.id = pa.advance_id
		WHERE v.tenant_id = $1 AND v.`+s.orderCol+` = $2`, c.TenantID, order)
	if err != nil {
		return err
	}
	var reversal, advance *uuid.UUID
	if _, err = pgx.ForEachRow(rows, []any{&l.from, &l.to, &reversal, &advance}, func() error {
		if !slices.Contains(links, l) { // mehrere Anzahlungen ergeben mehrere Zeilen
			links = append(links, l)
		}
		glIDs = append(glIDs, l.to)
		if advance != nil {
			glIDs = append(glIDs, *advance)
			if a := (link{*advance, l.to}); !slices.Contains(links, a) {
				links = append(links, a)
			}
		}
		if reversal != nil {
			glIDs = append(glIDs, *reversal)
		}
		return nil
	}); err != nil {
		return err
	}
	if err := g.postings(c, `d.id = ANY($2)`, glIDs); err != nil {
		return err
	}
	for _, l := range links {
		g.edge(l.from, l.to)
	}
	return nil
}
