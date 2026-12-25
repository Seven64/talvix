package logistics

import (
	"strconv"
	"strings"

	"github.com/talvix/server/internal/archive"
	"github.com/talvix/server/internal/einvoice"
	"github.com/talvix/server/internal/files"
	"github.com/talvix/server/internal/modules/finance"
	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
)

const okRead = "EINVOICE_READ"

// incoming ist eine eingelesene E-Rechnung eines Lieferanten. Sie füllt nur die Maske;
// gebucht wird erst durch den Benutzer, danach kommt das Original in die Ablage.
type incoming struct {
	file     *files.File
	invoice  *einvoice.Invoice
	syntax   einvoice.Syntax
	findings []einvoice.Finding
}

func uploadScreen() *txn.Screen {
	return txn.NewScreen("MIRO.UPLOAD", "E-Rechnung einlesen").WithBack().Add(
		txn.Field{Name: "einvoice", Label: "XRechnung (XML) oder ZUGFeRD (PDF)", Type: txn.File, Required: true},
	).Fn(txn.OKSave, "Einlesen", "📥", "recommended")
}

func (p *program) uploadInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	switch in.OK {
	case txn.OKBack:
		return p.back(c)
	case txn.OKSave:
	default:
		return uploadScreen(), nil
	}
	f, err := c.Upload(in, "einvoice")
	if err != nil {
		return nil, err
	}
	v, syntax, err := einvoice.Parse(f.Content)
	if err != nil {
		return nil, txn.FieldErrorf("einvoice", "%s", err)
	}
	if v.Type == einvoice.TypeCreditNote || v.Payable < 0 || v.Gross < 0 {
		return nil, txn.FieldErrorf("einvoice", "Das ist eine Rechnungskorrektur oder Gutschrift. MIRO bucht nur Rechnungen")
	}
	x := &incoming{file: f, invoice: v, syntax: syntax, findings: einvoice.Validate(v)}
	// Die Bestellnummer der Rechnung ist nur ein Vorschlag.
	number := strings.TrimSpace(v.OrderNumber)
	var known bool
	if err := c.Tx.QueryRow(c, `SELECT EXISTS (SELECT 1 FROM purchase_order WHERE tenant_id = $1 AND number = $2)`, c.TenantID, number).Scan(&known); err != nil {
		return nil, err
	}
	if !known {
		number = ""
	}
	s := x.screen(number)
	p.view, p.incoming = viewIncoming, x
	return s, nil
}

func (x *incoming) screen(order string) *txn.Screen {
	v := x.invoice
	due := ""
	if v.Due != nil {
		due = txn.FormatDate(*v.Due)
	}
	date := ""
	if !v.Date.IsZero() {
		date = txn.FormatDate(v.Date)
	}
	s := txn.NewScreen("MIRO.INCOMING", "E-Rechnung prüfen").WithBack().Add(
		show("invoice_number", "Rechnungsnummer des Lieferanten", txn.Char, v.Number), show("document_date", "Rechnungsdatum", txn.Date, date),
		show("seller", "Lieferant", txn.Char, v.Seller.Name), show("vat_id", "USt-IdNr.", txn.Char, v.Seller.VATID),
		show("syntax", "Format", txn.Char, string(x.syntax)), show("due_date", "Fällig am", txn.Date, due),
		show("net", "Netto", txn.Dec, money(v.Net)), show("tax", "Steuer", txn.Dec, money(v.Tax)), show("gross", "Brutto", txn.Dec, money(v.Gross)),
		show("currency", "Währung", txn.Char, v.Currency),
		txn.Field{Name: "order_number", Label: "Bestellung", Type: txn.Numc, Length: 20, Required: true, Value: order},
	)
	lines := txn.Table{Name: "lines", Title: "Positionen der E-Rechnung", Rows: [][]string{}, Columns: []txn.Column{
		charCol("line", "Pos", 60), charCol("order_line", "Bestellposition", 120), charCol("name", "Bezeichnung", 280), decCol("quantity", "Menge"),
		charCol("unit", "Einheit", 80), decCol("net", "Netto"), decCol("rate", "Satz %")}}
	for _, l := range v.Lines {
		lines.Rows = append(lines.Rows, []string{l.ID, l.OrderLine, l.Name, qty(l.Quantity), l.Unit, money(l.Net), money(l.Rate)})
	}
	s.AddTable(lines)
	if len(x.findings) > 0 {
		t := txn.Table{Name: "findings", Title: "Ergebnis der Prüfung", Rows: [][]string{}, Columns: []txn.Column{
			charCol("rule", "Regel", 180), charCol("severity", "Art", 100), charCol("text", "Meldung", 520)}}
		for _, f := range x.findings {
			severity := txn.T("Hinweis")
			if f.Error {
				severity = txn.T("Fehler")
			}
			t.Rows = append(t.Rows, []string{f.Rule, severity, f.Text})
		}
		s.AddTable(t)
	}
	if einvoice.HasErrors(x.findings) {
		s.Msg("W", "Die E-Rechnung verletzt Regeln der EN 16931. Bitte vor dem Buchen mit dem Lieferanten klären")
	} else {
		s.Msg("I", "Pflichtangaben und Summen sind geprüft. Diese Prüfung ersetzt nicht den amtlichen Validator")
	}
	if order == "" {
		s.Msg("I", "Die Rechnung nennt keine bekannte Bestellung. Bitte die Bestellnummer angeben")
	}
	return s.Fn(txn.OKSave, "Mit Bestellung abgleichen", "🔀", "recommended")
}

func (p *program) incomingInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	switch in.OK {
	case txn.OKBack:
		return p.back(c)
	case txn.OKSave:
	default:
		return p.incoming.screen(in.Get("order_number")), nil
	}
	number := in.Get("order_number")
	if err := txn.Required("order_number", "Bestellung", number); err != nil {
		return nil, err
	}
	if _, err := loadOrder(c, p.k, number, false); err != nil {
		return nil, err
	}
	if err := c.Lock(p.k.table, number); err != nil {
		return nil, err
	}
	o, err := loadOrder(c, p.k, number, false)
	if err != nil {
		return nil, err
	}
	if err := p.postable(o); err != nil {
		return nil, err
	}
	if v := p.incoming.invoice; v.Currency != o.Currency {
		return nil, txn.FieldErrorf("order_number", "Die Rechnung lautet auf %s, die Bestellung %s auf %s", v.Currency, o.Number, o.Currency)
	}
	rows, fields, warnings, err := p.incoming.match(c, p.k, o)
	if err != nil {
		return nil, err
	}
	s, err := p.postScreen(c, o, fields, rows)
	if err != nil {
		return nil, err
	}
	p.view, p.order, p.shown = viewPost, o, rows
	for _, w := range warnings {
		s.Msg("W", "%s", w)
	}
	return s.Msg("I", "Werte aus der E-Rechnung übernommen, noch nicht gebucht. Bitte prüfen"), nil
}

// match ordnet die Positionen der Rechnung der Bestellung zu und nennt alle Abweichungen.
func (x *incoming) match(c *txn.Ctx, k *kind, o *order) (rows map[int]row, fields map[string]string, warnings []string, err error) {
	v := x.invoice
	warn := func(text string) { warnings = append(warnings, text) }
	var partnerVAT string
	if err = c.Tx.QueryRow(c, `SELECT vat_id FROM partner WHERE tenant_id = $1 AND id = $2`, c.TenantID, o.PartnerID).Scan(&partnerVAT); err != nil {
		return
	}
	company, err := master.LoadCompany(c)
	if err != nil {
		return
	}
	switch seller := compactID(v.Seller.VATID); {
	case partnerVAT == "":
		warn(txn.T("Beim Lieferanten %s ist keine USt-IdNr. hinterlegt; der Aussteller „%s“ ist nicht geprüft", o.Partner, v.Seller.Name))
	case seller != partnerVAT:
		warn(txn.T("Aussteller „%s“ hat die USt-IdNr. %s, Lieferant %s dagegen %s", v.Seller.Name, seller, o.Partner, partnerVAT))
	}
	if id := compactID(v.Buyer.VATID); id != "" && company.VATID != "" && id != company.VATID {
		warn(txn.T("Die Rechnung ist an die USt-IdNr. %s gerichtet, nicht an %s", id, company.VATID))
	}
	if v.Allowances != 0 || v.Charges != 0 || v.Prepaid != 0 {
		warn(txn.T("Zu- und Abschläge oder Vorauszahlungen der Rechnung (%s, %s, %s) sind keiner Position zugeordnet", money(v.Charges), money(v.Allowances), money(v.Prepaid)))
	}
	codes, err := finance.TaxCodes(c, k.tax)
	if err != nil {
		return
	}

	type sum struct {
		quantity, net int64
		code          *finance.TaxCode
	}
	sums := map[int]*sum{}
	for _, l := range v.Lines {
		pos := o.find(l)
		if pos == nil {
			warn(txn.T("Rechnungsposition %s „%s“ passt zu keiner Position der Bestellung", l.ID, l.Name))
			continue
		}
		if pos.open(k) <= 0 {
			warn(txn.T("Position %d: Es ist nichts offen, die Rechnung enthält %s", pos.Pos, qty(l.Quantity)))
			continue
		}
		if want := einvoice.UnitCode(pos.Unit); l.Unit != want && !(want == "H87" && l.Unit == "C62") {
			warn(txn.T("Position %d: Einheit %s statt %s", pos.Pos, l.Unit, pos.Unit))
		}
		s := sums[pos.Pos]
		if s == nil {
			s = &sum{}
			sums[pos.Pos] = s
			// Ein Satz von 0 % hat verschiedene Gründe, ihn wählt der Benutzer.
			for i := range codes {
				if codes[i].Rate == l.Rate && l.Category == "S" {
					s.code = &codes[i]
					break
				}
			}
			if s.code == nil {
				warn(txn.T("Position %d: Für %s %% (Kategorie %s) bitte das Steuerkennzeichen wählen", pos.Pos, money(l.Rate), l.Category))
			}
		} else if s.code != nil && s.code.Rate != l.Rate {
			warn(txn.T("Position %d: Die Rechnung hat mehrere Steuersätze für diese Position", pos.Pos))
			s.code = nil
		}
		s.quantity += l.Quantity
		s.net += l.Net
	}

	rows = map[int]row{}
	var booked []requestLine
	for i := range o.Items {
		pos := &o.Items[i]
		s := sums[pos.Pos]
		if s == nil {
			continue
		}
		quantity, net := s.quantity, s.net
		if quantity <= 0 || net < 0 {
			warn(txn.T("Position %d: Menge oder Betrag der Rechnung ist negativ, bitte von Hand prüfen", pos.Pos))
			continue
		}
		if open := pos.open(k); quantity > open {
			warn(txn.T("Position %d: Berechnet sind %s %s, offen nur %s", pos.Pos, qty(quantity), pos.Unit, qty(open)))
			net = share(net, open, quantity)
			quantity = open
		}
		// Nach Rabatt und Teilrechnungen, wie der Vorschlag beim Buchen von Hand.
		if want := pos.billValue(k, quantity); net != want {
			warn(txn.T("Position %d: Netto %s statt %s laut Bestellung", pos.Pos, money(net), money(want)))
		}
		r := row{quantity: qty(quantity), amount: money(net)}
		l := requestLine{pos: pos, quantity: quantity, net: net}
		if s.code != nil {
			r.tax, l.tax = s.code.Code, *s.code
		}
		rows[pos.Pos] = r
		booked = append(booked, l)
	}
	net, tax, _, _ := taxes(booked)
	if net+tax != v.Gross {
		warn(txn.T("Die übernommenen Positionen ergeben %s, die Rechnung lautet über %s", money(net+tax), money(v.Gross)))
	}
	fields = map[string]string{"reference": v.Number, "posting_date": txn.FormatDate(today()), "gross_check": money(v.Gross),
		"net": money(net), "tax": money(tax), "gross": money(net + tax)}
	if !v.Date.IsZero() {
		fields["document_date"] = txn.FormatDate(v.Date)
	}
	return rows, fields, warnings, nil
}

// find sucht die Bestellposition: nach Positionsnummer, eigener Artikelnummer, dann
// nach genau gleicher Bezeichnung.
func (o *order) find(l einvoice.Line) *position {
	unique := func(match func(*position) bool) (found *position) {
		for i := range o.Items {
			if match(&o.Items[i]) {
				if found != nil {
					return nil
				}
				found = &o.Items[i]
			}
		}
		return found
	}
	if n, err := strconv.Atoi(l.OrderLine); err == nil {
		if p := unique(func(p *position) bool { return p.Pos == n }); p != nil {
			return p
		}
	}
	if l.BuyerItem != "" {
		if p := unique(func(p *position) bool { return strings.EqualFold(p.Material, l.BuyerItem) }); p != nil {
			return p
		}
	}
	return unique(func(p *position) bool {
		return l.Name != "" && strings.EqualFold(strings.TrimSpace(p.Description), l.Name)
	})
}

func compactID(s string) string { return strings.ToUpper(strings.ReplaceAll(s, " ", "")) }

// archive legt das Original nach der Buchung ab.
func (x *incoming) archive(c *txn.Ctx, d *doc) error {
	_, err := archive.Attach(c, d.target(), archive.Original, x.file.Name, x.file.Mime, x.file.Content)
	return err
}
