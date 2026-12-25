package logistics

import (
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/finance"
	"github.com/talvix/server/internal/modules/flow"
	"github.com/talvix/server/internal/txn"
)

// doc ist eine gebuchte Warenbewegung oder Rechnung.
type doc struct {
	k                    *kind
	ID                   uuid.UUID
	Seq                  int64
	Number               string
	OrderID              uuid.UUID
	Order                string
	PartnerID            uuid.UUID
	Partner, PartnerName string
	DocumentDate         time.Time // nur Rechnungen
	PostingDate          time.Time
	Reference, Note      string
	Currency             string
	ReversalOf           *uuid.UUID
	Of, By               string // Nummern von Original und Stornobeleg
	GLID                 *uuid.UUID
	GL                   string // „Nummer/Jahr"
	Net, Tax, Gross      int64
	Due, DiscountUntil   *time.Time
	DiscountRate         int64 // Hundertstel Prozent
	Paid                 int64 // durch Zahlungen ausgeglichen, nur Rechnungen
	OrderType            string
	Credit               bool   // Rechnungskorrektur: Mengen und Beträge negativ
	Base                 string // Nummer der korrigierten Faktura
	Items                []docItem
	Taxes                []docTax
}

// kind ist die Belegart: Rechnungen zu Retoure und Gutschrift sind Rechnungskorrekturen.
func (d *doc) kind() flow.Kind {
	if d.Credit {
		return flow.CreditNote
	}
	return d.k.flow
}

// docItem: Value ist bei Bewegungen der gebuchte Wert, bei Rechnungen der Nettobetrag.
type docItem struct {
	Pos           int
	ItemID        uuid.UUID // Auftragsposition
	MaterialID    *uuid.UUID
	Material      string
	Description   string
	Unit          string
	Quantity      int64
	Value         int64
	StockQuantity int64
	StockValue    int64
	Cleared       int64
	TaxCode       string
	Final         bool // hat die Restmenge der Position geschlossen
}

type docTax struct {
	Code            string
	Rate, Base, Tax int64
}

func (d *doc) status() string {
	text, _ := flow.State(d.ReversalOf != nil, d.By != "")
	return text
}

func loadDoc(c *txn.Ctx, k *kind, number string) (*doc, error) {
	table, extra := "goods_movement", "x.posting_date, 0::bigint, 0::bigint, 0::bigint, NULL::date, NULL::date, 0::bigint, false"
	if k.invoice {
		table, extra = "invoice", "x.document_date, (x.net*100)::bigint, (x.tax*100)::bigint, (x.gross*100)::bigint, coalesce(x.due_date, x.document_date), x.discount_date, (x.discount_rate*100)::bigint, x.credit_note"
	}
	d := &doc{k: k}
	base := "''"
	if k.table == sales.table {
		base = "coalesce((SELECT b.number FROM invoice b WHERE b.tenant_id = o.tenant_id AND b.id = o.base_invoice_id), '')"
	}
	err := c.Tx.QueryRow(c, `SELECT `+k.typeCol+`, `+base+`, x.id, x.seq, x.number, o.id, o.number, p.id, p.number, p.name, x.posting_date, x.reference, x.note, x.currency,
			x.reversal_of, coalesce(orig.number, ''), coalesce(rev.number, ''), x.gl_document_id, coalesce(g.number || '/' || g.fiscal_year, ''), `+extra+`
		FROM `+table+` x
		JOIN `+k.table+` o ON o.tenant_id = x.tenant_id AND o.id = x.`+k.orderCol+`
		JOIN partner p ON p.tenant_id = o.tenant_id AND p.id = o.`+k.partnerCol+`
		LEFT JOIN `+table+` orig ON orig.tenant_id = x.tenant_id AND orig.id = x.reversal_of
		LEFT JOIN `+table+` rev ON rev.tenant_id = x.tenant_id AND rev.reversal_of = x.id
		LEFT JOIN gl_document g ON g.tenant_id = x.tenant_id AND g.id = x.gl_document_id
		WHERE x.tenant_id = $1 AND x.kind = $2 AND x.number = $3`, c.TenantID, k.db, number).
		Scan(&d.OrderType, &d.Base, &d.ID, &d.Seq, &d.Number, &d.OrderID, &d.Order, &d.PartnerID, &d.Partner, &d.PartnerName, &d.PostingDate, &d.Reference, &d.Note, &d.Currency,
			&d.ReversalOf, &d.Of, &d.By, &d.GLID, &d.GL, &d.DocumentDate, &d.Net, &d.Tax, &d.Gross, &d.Due, &d.DiscountUntil, &d.DiscountRate, &d.Credit)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, txn.FieldErrorf("document_number", "%s %s ist nicht vorhanden", k.flow.Text(), number)
	}
	if err != nil {
		return nil, err
	}
	sql := `SELECT i.pos, i.` + k.itemCol + `, i.material_id, coalesce(m.number, ''), i.description, i.unit, (i.quantity*1000)::bigint,
			(i.value*100)::bigint, (i.stock_quantity*1000)::bigint, (i.stock_value*100)::bigint, 0::bigint, '', i.final
		FROM goods_movement_item i LEFT JOIN material m ON m.tenant_id = i.tenant_id AND m.id = i.material_id
		WHERE i.tenant_id = $1 AND i.movement_id = $2 ORDER BY i.pos`
	if k.invoice {
		sql = `SELECT i.pos, i.` + k.itemCol + `, i.material_id, coalesce(m.number, ''), i.description, i.unit, (i.quantity*1000)::bigint,
				(i.net*100)::bigint, 0::bigint, 0::bigint, (i.cleared*100)::bigint, i.tax_code, false
			FROM invoice_item i LEFT JOIN material m ON m.tenant_id = i.tenant_id AND m.id = i.material_id
			WHERE i.tenant_id = $1 AND i.invoice_id = $2 ORDER BY i.pos`
	}
	rows, err := c.Tx.Query(c, sql, c.TenantID, d.ID)
	if err != nil {
		return nil, err
	}
	if d.Items, err = pgx.CollectRows(rows, pgx.RowToStructByPos[docItem]); err != nil || !k.invoice {
		return d, err
	}
	if rows, err = c.Tx.Query(c, `SELECT tax_code, (rate*100)::bigint, (base*100)::bigint, (tax*100)::bigint FROM invoice_tax
		WHERE tenant_id = $1 AND invoice_id = $2 ORDER BY tax_code`, c.TenantID, d.ID); err != nil {
		return nil, err
	}
	if d.Taxes, err = pgx.CollectRows(rows, pgx.RowToStructByPos[docTax]); err != nil {
		return nil, err
	}
	d.Paid, err = finance.Paid(c, d.ID)
	return d, err
}

// snapshot ist der Stand für das Audit-Protokoll.
func (d *doc) snapshot() map[string]any {
	items := make([]map[string]any, len(d.Items))
	for i, it := range d.Items {
		items[i] = map[string]any{"pos": it.Pos, "material": it.Material, "quantity": txn.SQLDecimal(it.Quantity, 3), "unit": it.Unit,
			"value": txn.SQLDecimal(it.Value, 2)}
		if d.k.invoice {
			items[i]["tax_code"] = it.TaxCode
		} else {
			items[i]["stock_value"] = txn.SQLDecimal(it.StockValue, 2)
			if it.Final {
				items[i]["final"] = true
			}
		}
	}
	s := map[string]any{"kind": d.k.db, "order": d.Order, "posting_date": d.PostingDate.Format(time.DateOnly), "reference": d.Reference,
		"currency": d.Currency, "gl_document": d.GL, "items": items}
	if d.Of != "" {
		s["reversal_of"] = d.Of
	}
	if d.k.invoice {
		s["net"], s["tax"], s["gross"] = txn.SQLDecimal(d.Net, 2), txn.SQLDecimal(d.Tax, 2), txn.SQLDecimal(d.Gross, 2)
		if d.Credit {
			s["credit_note"], s["base_invoice"] = true, d.Base
		}
	}
	return s
}

func (d *doc) auditType() string {
	if d.k.invoice {
		return "invoice"
	}
	return "goods_movement"
}

// insert schreibt Kopf, Positionen und Audit. Die Buchung muss schon bestehen.
func (d *doc) insert(c *txn.Ctx) error {
	b := &pgx.Batch{}
	if d.k.invoice {
		if err := c.Tx.QueryRow(c, `INSERT INTO invoice (tenant_id, number, kind, `+d.k.orderCol+`, partner_id, document_date, posting_date, reference, note,
				currency, net, tax, gross, reversal_of, gl_document_id, created_by, due_date, discount_date, discount_rate, credit_note)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::text::numeric,$12::text::numeric,$13::text::numeric,$14,$15,$16,$17,$18,$19::text::numeric,$20) RETURNING id`,
			c.TenantID, d.Number, d.k.db, d.OrderID, d.PartnerID, d.DocumentDate, d.PostingDate, d.Reference, d.Note, d.Currency,
			txn.SQLDecimal(d.Net, 2), txn.SQLDecimal(d.Tax, 2), txn.SQLDecimal(d.Gross, 2), d.ReversalOf, d.GLID, c.UserID.String(),
			d.Due, d.DiscountUntil, txn.SQLDecimal(d.DiscountRate, 2), d.Credit).Scan(&d.ID); err != nil {
			return err
		}
		for _, it := range d.Items {
			b.Queue(`INSERT INTO invoice_item (tenant_id, invoice_id, pos, `+d.k.itemCol+`, material_id, description, unit, quantity, net, cleared, tax_code)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8::text::numeric,$9::text::numeric,$10::text::numeric,$11)`, c.TenantID, d.ID, it.Pos, it.ItemID, it.MaterialID,
				it.Description, it.Unit, txn.SQLDecimal(it.Quantity, 3), txn.SQLDecimal(it.Value, 2), txn.SQLDecimal(it.Cleared, 2), it.TaxCode)
		}
		for _, t := range d.Taxes {
			b.Queue(`INSERT INTO invoice_tax (tenant_id, invoice_id, tax_code, rate, base, tax)
				VALUES ($1,$2,$3,$4::text::numeric,$5::text::numeric,$6::text::numeric)`, c.TenantID, d.ID, t.Code,
				txn.SQLDecimal(t.Rate, 2), txn.SQLDecimal(t.Base, 2), txn.SQLDecimal(t.Tax, 2))
		}
	} else {
		if err := c.Tx.QueryRow(c, `INSERT INTO goods_movement (tenant_id, number, kind, `+d.k.orderCol+`, posting_date, reference, note, currency,
				reversal_of, gl_document_id, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`, c.TenantID, d.Number, d.k.db, d.OrderID, d.PostingDate, d.Reference, d.Note,
			d.Currency, d.ReversalOf, d.GLID, c.UserID.String()).Scan(&d.ID); err != nil {
			return err
		}
		for _, it := range d.Items {
			b.Queue(`INSERT INTO goods_movement_item (tenant_id, movement_id, pos, `+d.k.itemCol+`, material_id, description, unit, quantity, value,
					stock_quantity, stock_value, final)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8::text::numeric,$9::text::numeric,$10::text::numeric,$11::text::numeric,$12)`, c.TenantID, d.ID, it.Pos, it.ItemID,
				it.MaterialID, it.Description, it.Unit, txn.SQLDecimal(it.Quantity, 3), txn.SQLDecimal(it.Value, 2),
				txn.SQLDecimal(it.StockQuantity, 3), txn.SQLDecimal(it.StockValue, 2), it.Final)
		}
	}
	if err := c.Tx.SendBatch(c, b).Close(); err != nil {
		return err
	}
	return c.Audit("create", d.auditType(), d.Number, nil, d.snapshot())
}

func docScreen(d *doc) *txn.Screen {
	k := d.k
	s := txn.NewScreen(k.code+".DOC", txn.T("%s %s", d.kind().Text(), d.Number)).WithBack().Add(
		show("document_number", string(d.kind()), txn.Char, d.Number),
		show("status", "Status", txn.Char, d.status()),
		show("order_number", string(k.name(d.OrderType)), txn.Char, d.Order),
		show("partner", k.partnerName, txn.Char, d.Partner),
		show("partner_name", "Name", txn.Char, d.PartnerName),
	)
	if d.Base != "" {
		s.Add(show("base_invoice", "Bezug zur Faktura", txn.Char, d.Base))
	}
	if k.invoice {
		s.Add(show("document_date", "Rechnungsdatum", txn.Date, txn.FormatDate(d.DocumentDate)))
	}
	s.Add(show("posting_date", "Buchungsdatum", txn.Date, txn.FormatDate(d.PostingDate)))
	if k.buying() {
		s.Add(show("reference", "Rechnungsnummer des Lieferanten", txn.Char, d.Reference))
	} else if !k.invoice {
		s.Add(show("reference", "Lieferschein", txn.Char, d.Reference))
	}
	s.Add(show("gl_document", "Buchungsbeleg", txn.Char, d.GL), show("currency", "Währung", txn.Char, d.Currency), show("note", "Notiz", txn.Text, d.Note))
	if d.Of != "" {
		s.Add(show("reversal_of", "Storno zu", txn.Char, d.Of))
	}
	if d.By != "" {
		s.Add(show("reversed_by", "Storniert durch", txn.Char, d.By))
	}
	t := txn.Table{Name: "items", Title: "Positionen", Rows: [][]string{}, Columns: []txn.Column{
		charCol("pos", "Pos", 60), charCol("material", "Material", 130), charCol("description", "Bezeichnung", 260),
		decCol("quantity", "Menge"), charCol("unit", "Einheit", 80), decCol("amount", "Wert"),
	}}
	if k.invoice {
		s.Add(show("net", "Netto", txn.Dec, money(d.Net)), show("tax", "Steuer", txn.Dec, money(d.Tax)), show("gross", "Brutto", txn.Dec, money(d.Gross)))
		if d.Credit && d.ReversalOf == nil && d.By == "" {
			s.Add(show("paid", "Verrechnet", txn.Dec, money(-d.Paid)), show("open", "Offen", txn.Dec, money(d.Gross+d.Paid)))
		} else if d.ReversalOf == nil && d.By == "" {
			s.Add(show("due_date", "Fällig am", txn.Date, txn.FormatDate(*d.Due)))
			if d.DiscountUntil != nil {
				s.Add(show("discount_date", "Skonto bis", txn.Date, txn.FormatDate(*d.DiscountUntil)), show("discount_rate", "Skonto %", txn.Dec, money(d.DiscountRate)))
			}
			s.Add(show("paid", "Bezahlt", txn.Dec, money(d.Paid)), show("open", "Offen", txn.Dec, money(d.Gross-d.Paid)))
		}
		t.Columns[5].Header = "Netto"
		t.Columns = append(t.Columns, charCol("tax_code", "Steuer", 80))
	}
	for _, it := range d.Items {
		row := []string{strconv.Itoa(it.Pos), it.Material, it.Description, qty(it.Quantity), it.Unit, money(it.Value)}
		if k.invoice {
			row = append(row, it.TaxCode)
		}
		t.Rows = append(t.Rows, row)
	}
	s.AddTable(t)
	if k.invoice {
		tt := txn.Table{Name: "taxes", Title: "Steuer je Kennzeichen", Rows: [][]string{}, Columns: []txn.Column{
			charCol("tax_code", "Kennzeichen", 110), decCol("rate", "Satz %"), decCol("base", "Netto"), decCol("tax", "Steuer")}}
		for _, x := range d.Taxes {
			tt.Rows = append(tt.Rows, []string{x.Code, money(x.Rate), money(x.Base), money(x.Tax)})
		}
		s.AddTable(tt)
	}
	return s
}

// recentDocs listet die neuesten Belege der Vorgangsart. Ohne reversed fehlen stornierte
// Rechnungen und ihre Stornobelege; Warenbewegungen erscheinen immer.
func recentDocs(c *txn.Ctx, k *kind, pattern string, reversed bool) ([][]string, error) {
	table, amount := "goods_movement", "(SELECT sum(value) FROM goods_movement_item i WHERE i.tenant_id = x.tenant_id AND i.movement_id = x.id)"
	if k.invoice {
		table, amount = "invoice", "x.gross"
	}
	rows, err := c.Tx.Query(c, `SELECT x.number, to_char(x.posting_date, 'YYYYMMDD'), o.number, p.name, x.reference, replace((`+amount+`)::text, '.', ','), x.currency,
			CASE WHEN EXISTS (SELECT 1 FROM `+table+` r WHERE r.tenant_id = x.tenant_id AND r.reversal_of = x.id) THEN 'REVERSED'
				WHEN x.reversal_of IS NOT NULL THEN 'REVERSAL' ELSE '' END
		FROM `+table+` x JOIN `+k.table+` o ON o.tenant_id = x.tenant_id AND o.id = x.`+k.orderCol+`
		JOIN partner p ON p.tenant_id = o.tenant_id AND p.id = o.`+k.partnerCol+`
		WHERE x.tenant_id = $1 AND x.kind = $2 AND (x.number ILIKE $3 OR o.number ILIKE $3 OR p.number ILIKE $3 OR p.name ILIKE $3 OR x.reference ILIKE $3)
			AND ($5 OR (x.reversal_of IS NULL AND NOT EXISTS (SELECT 1 FROM `+table+` r WHERE r.tenant_id = x.tenant_id AND r.reversal_of = x.id)))
		ORDER BY x.seq DESC LIMIT $4`, c.TenantID, k.db, pattern, maxHits, reversed || !k.invoice)
	out, err := collectText(rows, err, 8)
	for _, r := range out {
		r[7], _ = flow.State(r[7] == "REVERSAL", r[7] == "REVERSED")
	}
	return out, err
}
