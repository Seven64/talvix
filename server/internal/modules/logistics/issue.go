package logistics

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/talvix/server/internal/archive"
	"github.com/talvix/server/internal/einvoice"
	"github.com/talvix/server/internal/modules/finance"
	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/pdfa"
	"github.com/talvix/server/internal/txn"
)

// Formate der Ausgangsrechnung. Ein PDF/A-3 entsteht in jedem Fall.
const (
	FormatPDF          = "PDF"
	FormatXRechnungUBL = "XRECHNUNG_UBL"
	FormatXRechnungCII = "XRECHNUNG_CII"
	FormatZUGFeRD      = "ZUGFERD"

	okIssue    = "EINVOICE"
	okIssueYes = "EINVOICE_OK"

	pdfMime = "application/pdf"
	xmlMime = "text/xml"
)

func formatField(value string) txn.Field {
	if value == "" {
		value = FormatPDF
	}
	return txn.Field{Name: "invoice_format", Label: "Rechnungsformat", Type: txn.Select, Required: true, Value: value, Options: []txn.Option{
		{Value: FormatPDF, Text: txn.T("Nur PDF/A-3")}, {Value: FormatZUGFeRD, Text: txn.T("ZUGFeRD (PDF/A-3 mit XML)")},
		{Value: FormatXRechnungUBL, Text: txn.T("XRechnung (UBL)")}, {Value: FormatXRechnungCII, Text: txn.T("XRechnung (CII)")}}}
}

// Issue erstellt und archiviert die Dateien einer gebuchten Faktura (auch Storno und
// Rechnungskorrektur). Fehlende Stammdaten verhindern nur die Datei, nie die Buchung:
// Sie kommen als Meldungen zurück, und die Datei lässt sich in VF01 nachholen.
func Issue(c *txn.Ctx, number, format string) (warnings []string, err error) {
	d, err := loadDoc(c, &customerInvoice, number)
	if err != nil {
		return nil, err
	}
	return d.issue(c, format)
}

func (d *doc) target() archive.Target {
	return archive.Target{GLDocument: d.GLID, Invoice: &d.ID, ObjType: "invoice", ObjID: d.Number, Codes: []string{d.k.code, "FBL3N"}}
}

func (d *doc) issue(c *txn.Ctx, format string) (warnings []string, err error) {
	// Die Zeilensperre verhindert, dass zwei Benutzer dieselbe Datei doppelt ablegen.
	if _, err := c.Tx.Exec(c, `SELECT 1 FROM invoice WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, c.TenantID, d.ID); err != nil {
		return nil, err
	}
	var hasPDF, hasX, hasZ bool
	if err := c.Tx.QueryRow(c, `SELECT coalesce(bool_or(kind IN ('INVOICE_PDF','ZUGFERD')), false), coalesce(bool_or(kind = 'XRECHNUNG'), false),
			coalesce(bool_or(kind = 'ZUGFERD'), false) FROM document_attachment WHERE tenant_id = $1 AND invoice_id = $2`, c.TenantID, d.ID).Scan(&hasPDF, &hasX, &hasZ); err != nil {
		return nil, err
	}
	profile := einvoice.EN16931
	switch format {
	case FormatPDF, FormatZUGFeRD:
	case FormatXRechnungUBL, FormatXRechnungCII:
		profile = einvoice.XRechnung
	default:
		return nil, txn.FieldErrorf("invoice_format", "Bitte ein Rechnungsformat aus der Liste wählen")
	}
	if format == FormatPDF && hasPDF || format == FormatZUGFeRD && hasZ || profile == einvoice.XRechnung && hasX {
		return nil, txn.Errorf("In diesem Format liegt die Rechnung schon in der Ablage")
	}
	v, err := d.model(c, profile)
	if err != nil {
		return nil, err
	}
	var broken bool
	if format != FormatPDF {
		for _, f := range einvoice.Validate(v) {
			broken = broken || f.Error
			warnings = append(warnings, txn.T("E-Rechnung: %s (%s)", f.Text, f.Rule))
		}
		if broken {
			warnings = append(warnings, txn.T("Die E-Rechnung wurde nicht erstellt. Bitte Stammdaten ergänzen (OBY6, BP, FTXP) und im Beleg „Rechnung erstellen“ wählen"))
		}
	}
	company, err := master.LoadCompany(c)
	if err != nil {
		return nil, err
	}
	switch {
	case format == FormatZUGFeRD && !broken:
		pdf := d.pdf(v, company.LegalNote, einvoice.CII(v))
		if _, err := archive.Attach(c, d.target(), archive.ZUGFeRD, "ZUGFeRD_"+d.Number+".pdf", pdfMime, pdf); err != nil {
			return nil, err
		}
		return warnings, nil
	case profile == einvoice.XRechnung && !broken:
		name, content := "XRechnung_UBL_"+d.Number+".xml", einvoice.UBL(v)
		if format == FormatXRechnungCII {
			name, content = "XRechnung_CII_"+d.Number+".xml", einvoice.CII(v)
		}
		if _, err := archive.Attach(c, d.target(), archive.XRechnung, name, xmlMime, content); err != nil {
			return nil, err
		}
	}
	if hasPDF {
		return warnings, nil
	}
	if missing := required(v); len(missing) > 0 {
		return append(warnings, txn.T("Das Rechnungs-PDF wurde nicht erstellt, es fehlen Pflichtangaben: %s. Bitte ergänzen (OBY6, BP) und im Beleg „Rechnung erstellen“ wählen",
			strings.Join(missing, ", "))), nil
	}
	_, err = archive.Attach(c, d.target(), archive.InvoicePDF, "Rechnung_"+d.Number+".pdf", pdfMime, d.pdf(v, company.LegalNote, nil))
	return warnings, err
}

// required nennt fehlende Pflichtangaben einer Rechnung nach § 14 Abs. 4 UStG, soweit
// sie aus Stammdaten kommen.
func required(v *einvoice.Invoice) (out []string) {
	for _, f := range []struct{ value, label string }{
		{v.Seller.Name, "Firma"}, {v.Seller.Street + v.Seller.City, "Anschrift der Firma"}, {v.Seller.VATID + v.Seller.TaxNumber, "Steuernummer oder USt-IdNr. der Firma"},
		{v.Buyer.Name, "Name des Kunden"}, {v.Buyer.Street + v.Buyer.City, "Anschrift des Kunden"},
	} {
		if f.value == "" {
			out = append(out, txn.Label(f.label))
		}
	}
	return out
}

// model überträgt die Faktura in das Modell der EN 16931. Storno und Rechnungskorrektur
// werden zur Art 381 mit positiven Beträgen.
func (d *doc) model(c *txn.Ctx, profile einvoice.Profile) (*einvoice.Invoice, error) {
	company, err := master.LoadCompany(c)
	if err != nil {
		return nil, err
	}
	categories, err := finance.TaxCategories(c)
	if err != nil {
		return nil, err
	}
	v := &einvoice.Invoice{Profile: profile, Number: d.Number, Type: einvoice.TypeInvoice, Date: d.DocumentDate, Due: d.Due, Currency: d.Currency, SalesOrder: d.Order,
		Seller: einvoice.Party{Name: company.Name, Street: company.Street, PostalCode: company.PostalCode, City: company.City, Country: company.Country, VATID: company.VATID,
			TaxNumber: company.TaxNumber, Address: company.ElectronicAddress(), ContactName: company.ContactName, ContactPhone: company.ContactPhone, ContactEmail: company.ContactEmail},
		PaymentMeans: "58", IBAN: company.IBAN, BIC: company.BIC}
	// Eine Rechnungskorrektur nennt die ursprüngliche Rechnung und deren Lieferdatum,
	// nicht den Tag der Rücknahme.
	order, seq := d.OrderID, d.Seq
	if d.Credit {
		var date time.Time
		if err := c.Tx.QueryRow(c, `SELECT sales_order_id, seq, document_date FROM invoice WHERE tenant_id = $1 AND kind = 'CUSTOMER' AND number = $2`,
			c.TenantID, d.Base).Scan(&order, &seq, &date); err != nil {
			return nil, err
		}
		v.Preceding, v.PrecedingDate = d.Base, &date
	}
	b := &v.Buyer
	if err := c.Tx.QueryRow(c, `SELECT p.name, p.street, p.postal_code, p.city, p.country, p.vat_id, p.tax_number, p.buyer_reference,
			coalesce(nullif(p.electronic_address, ''), p.email), o.customer_reference,
			(SELECT max(m.posting_date) FROM goods_movement m WHERE m.tenant_id = o.tenant_id AND m.sales_order_id = o.id AND m.kind = 'ISSUE' AND m.reversal_of IS NULL AND m.seq < $3
				AND NOT EXISTS (SELECT 1 FROM goods_movement r WHERE r.tenant_id = m.tenant_id AND r.reversal_of = m.id AND r.seq < $3))
		FROM sales_order o JOIN partner p ON p.tenant_id = o.tenant_id AND p.id = o.customer_id WHERE o.tenant_id = $1 AND o.id = $2`, c.TenantID, order, seq).
		Scan(&b.Name, &b.Street, &b.PostalCode, &b.City, &b.Country, &b.VATID, &b.TaxNumber, &v.BuyerReference, &b.Address, &v.OrderNumber, &v.Delivered); err != nil {
		return nil, err
	}
	for _, p := range []*einvoice.Party{&v.Seller, &v.Buyer} {
		if p.Address != "" {
			p.Scheme = "EM"
		}
	}
	if v.Currency != "EUR" {
		v.PaymentMeans = "30" // SEPA gibt es nur in Euro
	}
	sign := int64(1)
	if d.Gross < 0 {
		sign = -1
		v.Type, v.Due, v.PaymentMeans, v.IBAN, v.BIC = einvoice.TypeCreditNote, nil, "1", "", "" // „1" = nicht festgelegt
		v.Terms = "Der Betrag wird verrechnet oder erstattet."
	} else if d.Credit { // Storno einer Rechnungskorrektur: keine eigene Forderung
		v.Due, v.Terms = nil, "Die Rechnungskorrektur entfällt. Es gelten Betrag und Fälligkeit der Rechnung "+d.Base+"."
	} else if d.DiscountUntil != nil {
		days := int(d.DiscountUntil.Sub(d.DocumentDate).Hours() / 24)
		if profile == einvoice.XRechnung { // maschinenlesbare Form nach BR-DE-18
			v.Terms = fmt.Sprintf("#SKONTO#TAGE=%d#PROZENT=%s#\n", days, txn.SQLDecimal(d.DiscountRate, 2))
		} else {
			v.Terms = fmt.Sprintf("%s %% Skonto bei Zahlung bis %s.", money(d.DiscountRate), d.DiscountUntil.Format("02.01.2006"))
		}
	}
	if d.ReversalOf != nil {
		v.Preceding = d.Of
		var date time.Time
		if err := c.Tx.QueryRow(c, `SELECT document_date FROM invoice WHERE tenant_id = $1 AND id = $2`, c.TenantID, *d.ReversalOf).Scan(&date); err != nil {
			return nil, err
		}
		v.PrecedingDate = &date
	}
	if d.Note != "" {
		v.Notes = []string{d.Note}
	}
	rates := map[string]int64{}
	for _, t := range d.Taxes {
		rates[t.Code] = t.Rate
		x := einvoice.Tax{Category: categories[t.Code].Category, Rate: t.Rate, Base: sign * t.Base, Tax: sign * t.Tax, Reason: categories[t.Code].Reason}
		merged := false
		for i := range v.Taxes { // zwei Kennzeichen mit gleicher Kategorie und gleichem Satz sind eine Zeile
			if y := &v.Taxes[i]; y.Category == x.Category && y.Rate == x.Rate {
				y.Base, y.Tax, merged = y.Base+x.Base, y.Tax+x.Tax, true
			}
		}
		if !merged {
			v.Taxes = append(v.Taxes, x)
		}
	}
	for _, it := range d.Items {
		name := it.Description
		if name == "" {
			name = it.Material
		}
		v.Lines = append(v.Lines, einvoice.Line{ID: strconv.Itoa(it.Pos), Name: name, SellerItem: it.Material, Quantity: sign * it.Quantity, Unit: einvoice.UnitCode(it.Unit),
			Net: sign * it.Value, Category: categories[it.TaxCode].Category, Rate: rates[it.TaxCode]})
	}
	v.Total()
	return v, nil
}

// pdf setzt die lesbare Rechnung. Mit xml entsteht ZUGFeRD: dieselbe Rechnung als Anhang.
func (d *doc) pdf(v *einvoice.Invoice, footer string, xml []byte) []byte {
	const left, right, bottom = 56.0, 540.0, 770.0
	title := "Rechnung"
	switch {
	case d.ReversalOf != nil && d.Credit:
		title = "Storno einer Rechnungskorrektur"
	case d.ReversalOf != nil:
		title = "Stornorechnung"
	case v.Type == einvoice.TypeCreditNote:
		title = "Rechnungskorrektur"
	}
	meta := pdfa.Meta{Author: v.Seller.Name, Created: time.Now()}
	meta.Title = title + " " + v.Number
	if xml != nil {
		meta.FacturX = "EN 16931"
	}
	p := pdfa.New(meta)
	p.Page()
	day := func(t time.Time) string { return t.Format("02.01.2006") }
	s := v.Seller
	join := func(sep string, parts ...string) string {
		out := []string{}
		for _, x := range parts {
			if strings.TrimSpace(x) != "" {
				out = append(out, strings.TrimSpace(x))
			}
		}
		return strings.Join(out, sep)
	}

	y := 60.0
	for _, line := range p.Wrap(s.Name, 14, true, right-left) {
		p.Text(left, y, 14, true, line)
		y += 17
	}
	y = 130
	for _, line := range p.Wrap(join(" · ", s.Name, s.Street, s.PostalCode+" "+s.City), 7, false, 250) {
		p.Text(left, y, 7, false, line)
		y += 9
	}
	y += 6
	for _, block := range []string{v.Buyer.Name, v.Buyer.Street, v.Buyer.PostalCode + " " + v.Buyer.City, v.Buyer.Country} {
		for _, line := range p.Wrap(strings.TrimSpace(block), 10, false, 250) {
			if line != "" {
				p.Text(left, y, 10, false, line)
				y += 13
			}
		}
	}
	info := y
	y = 140
	for _, f := range [][2]string{{"Nummer", v.Number}, {"Rechnungsdatum", day(v.Date)}, {"Kundennummer", d.Partner}, {"Auftrag", d.Order}, {"Ihre Bestellung", v.OrderNumber},
		{"Ihre Referenz", v.BuyerReference}, {"Ihre USt-IdNr.", v.Buyer.VATID}} {
		if f[1] == "" {
			continue
		}
		p.Text(340, y, 9, false, f[0])
		for _, line := range p.Wrap(f[1], 9, false, right-430) {
			p.Text(430, y, 9, false, line)
			y += 12
		}
	}
	y = max(info, y) + 30
	p.Text(left, y, 13, true, title+" "+v.Number)
	y += 18
	paragraph := func(text string, size float64) {
		for _, line := range p.Wrap(text, size, false, right-left) {
			if y > bottom {
				p.Page()
				y = 60
			}
			p.Text(left, y, size, false, line)
			y += size + 3
		}
	}
	if v.Preceding != "" {
		text := "Korrektur zu Rechnung "
		switch {
		case d.ReversalOf != nil && d.Credit:
			text = "Storno zu Rechnungskorrektur "
		case d.ReversalOf != nil:
			text = "Storno zu Rechnung "
		}
		paragraph(text+v.Preceding+" vom "+day(*v.PrecedingDate), 10)
	}
	if v.Delivered != nil {
		paragraph("Liefer- bzw. Leistungsdatum: "+day(*v.Delivered), 10)
	}
	for _, n := range v.Notes {
		paragraph(n, 10)
	}
	y += 10

	head := func() {
		for _, h := range []struct {
			x    float64
			text string
			num  bool
		}{{left, "Pos", false}, {left + 30, "Bezeichnung", false}, {345, "Menge", true}, {425, "Einzelpreis", true}, {465, "USt %", true}, {right, "Netto " + v.Currency, true}} {
			if h.num {
				p.TextRight(h.x, y, 9, true, h.text)
			} else {
				p.Text(h.x, y, 9, true, h.text)
			}
		}
		p.Line(left, y+4, right, y+4)
		y += 18
	}
	need := func(h float64) {
		if y+h > bottom {
			p.Page()
			y = 60
			head()
		}
	}
	head()
	for i, l := range v.Lines {
		name := p.Wrap(join(" ", l.SellerItem, l.Name), 9, false, 235)
		need(12)
		p.Text(left, y, 9, false, l.ID)
		p.TextRight(345, y, 9, false, strings.TrimSuffix(strings.TrimRight(qty(l.Quantity), "0"), ",")+" "+d.Items[i].Unit)
		p.TextRight(425, y, 9, false, unitPrice(l.Net, l.Quantity))
		p.TextRight(465, y, 9, false, strings.TrimSuffix(money(l.Rate), ",00"))
		p.TextRight(right, y, 9, false, money(l.Net))
		for _, line := range name {
			need(12)
			p.Text(left+30, y, 9, false, line)
			y += 12
		}
	}
	need(float64(50 + 14*len(v.Taxes)))
	p.Line(left, y-4, right, y-4)
	total := func(label string, value int64, bold bool) {
		y += 14
		p.TextRight(440, y, 10, bold, label)
		p.TextRight(right, y, 10, bold, money(value))
	}
	total("Netto", v.Net, false)
	for _, t := range v.Taxes {
		total("Umsatzsteuer "+strings.TrimSuffix(money(t.Rate), ",00")+" % auf "+money(t.Base), t.Tax, false)
	}
	gross := "Rechnungsbetrag "
	if v.Type == einvoice.TypeCreditNote {
		gross = "Gutschriftsbetrag " // mindert die ursprüngliche Rechnung
	}
	total(gross+v.Currency, v.Gross, true)
	y += 28
	for _, t := range v.Taxes {
		if t.Reason != "" {
			paragraph(t.Reason, 10)
		}
	}
	if v.Type == einvoice.TypeInvoice && v.Due != nil {
		paragraph("Zahlbar bis "+day(*v.Due)+" ohne Abzug.", 10)
		if d.DiscountUntil != nil {
			paragraph(money(d.DiscountRate)+" % Skonto bei Zahlung bis "+day(*d.DiscountUntil)+".", 10)
		}
		if v.IBAN != "" {
			paragraph(join(" · ", "IBAN "+v.IBAN, join(" ", "BIC", v.BIC), "Verwendungszweck "+v.Number), 10)
		}
	} else {
		paragraph(v.Terms, 10)
	}

	var foot []string
	tax := s.TaxNumber
	if tax != "" {
		tax = "Steuernummer " + tax
	}
	vat := s.VATID
	if vat != "" {
		vat = "USt-IdNr. " + vat
	}
	for _, line := range []string{join(" · ", s.Name, s.Street, s.PostalCode+" "+s.City, tax, vat), join(" · ", s.ContactPhone, s.ContactEmail), footer} {
		foot = append(foot, p.Wrap(line, 7, false, right-left)...)
	}
	for n := range p.Pages() {
		for i, line := range foot[:min(len(foot), 5)] {
			p.TextOn(n, left, 787+float64(i)*9, 7, false, line)
		}
		page := fmt.Sprintf("%s · Seite %d von %d", v.Number, n+1, p.Pages())
		p.TextOn(n, right-p.TextWidth(page, 7, false), 832, 7, false, page)
	}
	if xml != nil {
		p.Attach("factur-x.xml", xmlMime, "Alternative", "Rechnung als XML (Factur-X/ZUGFeRD)", xml)
	}
	return p.Bytes()
}

// unitPrice ist der Preis je Einheit, gerundet auf höchstens vier Stellen.
func unitPrice(net, quantity int64) string {
	if quantity == 0 {
		return ""
	}
	s := txn.FormatDecimal(share(net, 100_000, quantity), 4)
	return strings.TrimSuffix(strings.TrimSuffix(s, "0"), "0")
}

// issueReversal erstellt die Stornorechnung in den Formaten, in denen die
// ursprüngliche Rechnung vorliegt.
func (d *doc) issueReversal(c *txn.Ctx, original *doc) ([]string, error) {
	refs, err := archive.List(c, nil, &original.ID)
	if err != nil {
		return nil, err
	}
	format := FormatPDF
	for _, r := range refs {
		switch {
		case strings.HasPrefix(r.Name, "XRechnung_UBL_"):
			format = FormatXRechnungUBL
		case strings.HasPrefix(r.Name, "XRechnung_CII_"):
			format = FormatXRechnungCII
		case strings.HasPrefix(r.Name, "ZUGFeRD_") && format == FormatPDF:
			format = FormatZUGFeRD
		}
	}
	return d.issue(c, format)
}

// issueInput erstellt ein Format nachträglich.
func (p *program) issueInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if in.OK != txn.OKBack && in.OK != okIssueYes {
		return issueScreen(p.doc, in.Get("invoice_format")), nil
	}
	var warnings []string
	if in.OK == okIssueYes {
		d, err := loadDoc(c, p.k, p.doc.Number)
		if err != nil {
			return nil, err
		}
		if warnings, err = d.issue(c, in.Get("invoice_format")); err != nil {
			return nil, err
		}
	}
	s, d, err := p.reload(c, p.doc.Number)
	if err != nil {
		return nil, err
	}
	if in.OK == okIssueYes {
		for _, w := range warnings {
			s.Msg("W", "%s", w)
		}
		if len(s.Files) > p.files {
			s.Msg("S", "Die Rechnung liegt in der Ablage")
		}
	}
	p.view, p.doc = viewDoc, d
	return s, nil
}

func issueScreen(d *doc, format string) *txn.Screen {
	return txn.NewScreen(d.k.code+".ISSUE", txn.T("Rechnung %s erstellen", d.Number)).WithBack().Add(formatField(format)).
		Fn(okIssueYes, "Erstellen und ablegen", "📄", "recommended")
}

// attachInput legt eine Anlage an der Rechnung ab.
func (p *program) attachInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	name := ""
	switch in.OK {
	case txn.OKSave:
		ref, err := archive.Add(c, in, p.doc.target())
		if err != nil {
			return nil, err
		}
		name = ref.Name
	case txn.OKBack:
	default:
		return archive.Form(p.k.code, txn.T("%s %s", p.doc.kind().Text(), p.doc.Number)), nil
	}
	s, d, err := p.reload(c, p.doc.Number)
	if err != nil {
		return nil, err
	}
	p.view, p.doc = viewDoc, d
	if name != "" {
		s.Msg("S", "%s wurde abgelegt", name)
	}
	return s, nil
}
