// Package logistics verbindet Bestellung und Kundenauftrag mit Bestand und
// Buchhaltung: Wareneingang (MIGO), Eingangsrechnung (MIRO), Warenausgang (VL01N),
// Faktura (VF01), Kundenretoure (ZRET), Bestandsübersicht (MMBE), Materialbewegungen (MB51)
// sowie Scannen (ZSCAN) und Bewegungen ohne Auftrag (MB1C, MB1A).
// Regeln zu Bewertung und Rundung: docs/transactions/logistik.md.
package logistics

import (
	"time"

	"github.com/talvix/server/internal/modules/finance"
	"github.com/talvix/server/internal/modules/flow"
	"github.com/talvix/server/internal/txn"
)

const (
	maxAmount   = 99_999_999_999_999  // Cent, wie txn.Amount
	maxQuantity = 999_999_999_999_999 // numeric(15,3)
	maxHits     = 100
	maxList     = 500
)

// side ist die Auftragsseite einer Kette. SQL-Bezeichner stammen nur aus den festen Werten unten.
type side struct {
	table, itemTable, partnerCol string // Auftrag
	orderCol, itemCol            string // Verweise in Bewegung und Rechnung
	orderName, partnerName       string
	typeCol, baseCol             string // Auftragsart und Faktura zum Auftrag o
}

var (
	purchase = side{"purchase_order", "purchase_order_item", "supplier_id", "purchase_order_id", "purchase_item_id", "Bestellung", "Lieferant", "'STANDARD'", "NULL::uuid"}
	sales    = side{"sales_order", "sales_order_item", "customer_id", "sales_order_id", "sales_item_id", "Kundenauftrag", "Kunde", "o.type", "o.base_invoice_id"}
)

// kind ist eine Vorgangsart mit eigener Transaktion.
type kind struct {
	side
	code    string
	flow    flow.Kind
	db      string // Wert der Spalte kind
	invoice bool   // sonst Warenbewegung
	first   int64
	tax     string // Art der Steuerkennzeichen, nur Rechnungen
	taxCode string // Vorgabe
}

var (
	goodsReceipt    = kind{side: purchase, code: "MIGO", flow: flow.GoodsReceipt, db: "RECEIPT", first: 5000000001}
	supplierInvoice = kind{side: purchase, code: "MIRO", flow: flow.SupplierInvoice, db: "SUPPLIER", invoice: true, first: 5100000001, tax: finance.InputTax, taxCode: "V19"}
	goodsIssue      = kind{side: sales, code: "VL01N", flow: flow.GoodsIssue, db: "ISSUE", first: 4900000001}
	customerInvoice = kind{side: sales, code: "VF01", flow: flow.CustomerInvoice, db: "CUSTOMER", invoice: true, first: 9000000001, tax: finance.OutputTax, taxCode: "A19"}
	goodsReturn     = kind{side: sales, code: "ZRET", flow: flow.GoodsReturn, db: "RETURN", first: 4800000001}

	kinds = []*kind{&goodsReceipt, &supplierInvoice, &goodsIssue, &customerInvoice, &goodsReturn}
)

func (k *kind) receipt() bool { return k.db == "RECEIPT" }
func (k *kind) buying() bool  { return k.db == "SUPPLIER" }

func init() {
	viewer := func(k *kind) flow.Viewer {
		return func(c *txn.Ctx, number string) (*txn.Screen, error) {
			d, err := loadDoc(c, k, number)
			if err != nil {
				return nil, err
			}
			return docScreen(d), nil
		}
	}
	for _, k := range kinds {
		flow.SetViewer(k.flow, viewer(k))
	}
	flow.SetViewer(flow.CreditNote, viewer(&customerInvoice))
	for k := range internalKinds {
		flow.SetViewer(k, func(c *txn.Ctx, number string) (*txn.Screen, error) { return internalScreen(c, k, number) })
	}
}

// Register meldet die Transaktionen des Moduls an.
func Register(r *txn.Registry) {
	for _, k := range kinds {
		r.Program(k.code, func() txn.Program { return &program{k: k} })
	}
	r.Program("ZSCAN", func() txn.Program { return &scanProgram{code: "ZSCAN"} })
	for _, m := range scanModes {
		if m.free != "" {
			r.Program(m.code, func() txn.Program { return &scanProgram{code: m.code, mode: m, direct: true} })
		}
	}
	r.Program("MMBE", func() txn.Program { return stockOverview{} })
	r.Program("MB51", func() txn.Program { return &movementList{} })
}

func share(total, part, whole int64) int64 { return finance.Share(total, part, whole) }

func today() time.Time {
	y, m, d := time.Now().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func money(v int64) string { return txn.FormatDecimal(v, 2) }
func qty(v int64) string   { return txn.FormatDecimal(v, 3) }

func show(name, label, typ, value string) txn.Field {
	return txn.Field{Name: name, Label: label, Type: typ, ReadOnly: true, Value: value}
}

func charCol(field, header string, width int) txn.Column {
	return txn.Column{Field: field, Header: header, Type: txn.Char, Width: width}
}

func decCol(field, header string) txn.Column {
	return txn.Column{Field: field, Header: header, Type: txn.Dec, Width: 115, Align: "right"}
}

// inputCol ist eine editierbare Zahlenspalte.
func inputCol(field, header string, decimals int) txn.Column {
	c := decCol(field, header)
	c.Editable, c.Length, c.Decimals = true, 20, decimals
	return c
}

func parseDate(in txn.Input, field, label string) (time.Time, error) {
	if err := txn.Required(field, label, in.Get(field)); err != nil {
		return time.Time{}, err
	}
	d, err := txn.ParseDate(label, in.Get(field))
	if err != nil {
		return d, txn.FieldErrorf(field, "%s", err)
	}
	return d, nil
}
