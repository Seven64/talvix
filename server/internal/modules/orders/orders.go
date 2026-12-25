// Package orders enthält Bestellungen (ME21N–ME23N) und Kundenaufträge
// (VA01–VA03). Beide Belegarten teilen sich ein Programm; Unterschiede stehen in kind.
package orders

import (
	"github.com/talvix/server/internal/modules/flow"
	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/modules/pricing"
	"github.com/talvix/server/internal/txn"
)

type mode int

const (
	create mode = iota
	change
	display
)

// kind beschreibt eine Belegart. Die SQL-Bezeichner werden in Abfragen
// eingesetzt und dürfen nur aus den festen Werten unten stammen.
type kind struct {
	table      string // Kopftabelle, zugleich Nummernkreis, Sperr- und Audit-Objekt
	itemTable  string
	partnerCol string
	refCol     string // leer: keine Kundenreferenz
	linkCol    string // Verweis auf die Position in Warenbewegung und Rechnung
	priceSide  string // Seite der Preislisten
	flow       flow.Kind

	name        string
	partnerName string
	role        string
	help        string
	screen      string
	firstNumber int64
	codes       [3]string // je mode
}

var purchaseOrder = kind{
	table: "purchase_order", itemTable: "purchase_order_item", partnerCol: "supplier_id", linkCol: "purchase_item_id", flow: flow.PurchaseOrder, priceSide: pricing.Purchase,
	name: "Bestellung", partnerName: "Lieferant", role: master.Supplier, help: master.HelpSupplier,
	screen: "PO", firstNumber: 4500000001, codes: [3]string{"ME21N", "ME22N", "ME23N"},
}

var salesOrder = kind{
	table: "sales_order", itemTable: "sales_order_item", partnerCol: "customer_id", refCol: "customer_reference",
	linkCol: "sales_item_id", flow: flow.SalesOrder, priceSide: pricing.Sales,
	name: "Kundenauftrag", partnerName: "Kunde", role: master.Customer, help: master.HelpCustomer,
	screen: "SO", firstNumber: 1, codes: [3]string{"VA01", "VA02", "VA03"},
}

func init() {
	for _, k := range []*kind{&purchaseOrder, &salesOrder} {
		flow.SetViewer(k.flow, k.view)
	}
	flow.SetViewer(flow.ReturnOrder, salesOrder.view)
	flow.SetViewer(flow.CreditRequest, salesOrder.view)
}

func (k *kind) view(c *txn.Ctx, number string) (*txn.Screen, error) {
	doc, err := k.load(c, number)
	if err != nil {
		return nil, err
	}
	p := &program{k: k, mode: display}
	p.show(doc)
	return p.documentScreen(p.form), nil
}

func (k *kind) selling() bool { return k.refCol != "" }

// Register meldet die Transaktionen des Moduls an.
func Register(r *txn.Registry) {
	for _, k := range []*kind{&purchaseOrder, &salesOrder} {
		for m, code := range k.codes {
			r.Program(code, func() txn.Program { return &program{k: k, mode: mode(m)} })
		}
	}
}
