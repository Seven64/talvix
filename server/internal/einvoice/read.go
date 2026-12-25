package einvoice

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"time"

	"golang.org/x/text/encoding/charmap"

	"github.com/talvix/server/internal/i18n"
	"github.com/talvix/server/internal/pdfa"
)

// Grenzen für fremde Rechnungen.
const (
	maxXML   = 10 << 20
	maxDepth = 40
	maxNodes = 200_000
	maxLines = 2000
)

// Syntax ist das Format einer gelesenen Datei.
type Syntax string

const (
	SyntaxUBL Syntax = "UBL"
	SyntaxCII Syntax = "CII"
	SyntaxPDF Syntax = "ZUGFeRD" // CII in einem PDF
)

// Error ist ein Lesefehler; Error() liefert eine übersetzbare Marke.
type Error struct{ text string }

func (e *Error) Error() string { return e.text }

func failf(format string, args ...any) error { return &Error{i18n.T(format, args...)} }

// node ist ein Element ohne Namensraum: Beide Syntaxen sind an lokalen Namen eindeutig.
type node struct {
	name     string
	text     strings.Builder
	attrs    map[string]string
	children []*node
}

// Parse liest eine XRechnung (UBL oder CII) oder das XML aus einem ZUGFeRD-PDF.
func Parse(data []byte) (*Invoice, Syntax, error) {
	if bytes.Contains(data[:min(len(data), 1024)], []byte("%PDF-")) {
		files, err := pdfa.EmbeddedFiles(data)
		switch {
		case errors.Is(err, pdfa.ErrEncrypted):
			return nil, "", failf("Die PDF-Datei ist verschlüsselt und kann nicht gelesen werden")
		case err != nil:
			return nil, "", failf("Die PDF-Datei ist beschädigt oder zu groß")
		}
		for _, f := range files {
			switch strings.ToLower(f.Name) {
			case "factur-x.xml", "zugferd-invoice.xml", "xrechnung.xml":
				v, _, err := parseXML(f.Content)
				return v, SyntaxPDF, err
			}
		}
		return nil, "", failf("Die PDF-Datei enthält keine E-Rechnung (factur-x.xml)")
	}
	return parseXML(data)
}

func parseXML(data []byte) (*Invoice, Syntax, error) {
	root, err := readTree(data)
	if err != nil {
		return nil, "", err
	}
	r := &reader{}
	var v *Invoice
	syntax := SyntaxUBL
	switch root.name {
	case "Invoice", "CreditNote":
		v = r.ubl(root)
	case "CrossIndustryInvoice":
		syntax = SyntaxCII
		v = r.cii(root)
	default:
		return nil, "", failf("Die Datei ist keine E-Rechnung in UBL oder CII")
	}
	if len(v.Lines) > maxLines {
		return nil, "", failf("Die Rechnung hat mehr als %d Positionen", maxLines)
	}
	return v, syntax, r.err
}

// readTree liest XML ohne Dokumenttyp: Entitäten und externe Verweise gibt es damit nicht.
func readTree(data []byte) (*node, error) {
	if len(data) > maxXML {
		return nil, failf("Die XML-Datei ist zu groß")
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.CharsetReader = func(charset string, in io.Reader) (io.Reader, error) {
		switch strings.ToLower(charset) {
		case "iso-8859-1", "windows-1252":
			return charmap.Windows1252.NewDecoder().Reader(in), nil
		case "iso-8859-15":
			return charmap.ISO8859_15.NewDecoder().Reader(in), nil
		}
		return nil, errors.New("Zeichensatz nicht unterstützt")
	}
	var root *node
	var stack []*node
	count := 0
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, failf("Die Datei ist kein gültiges XML")
		}
		switch t := tok.(type) {
		case xml.Directive:
			return nil, failf("XML mit Dokumenttyp (DOCTYPE) wird nicht angenommen")
		case xml.StartElement:
			if count++; count > maxNodes || len(stack) >= maxDepth {
				return nil, failf("Die XML-Datei ist zu groß")
			}
			n := &node{name: t.Name.Local, attrs: map[string]string{}}
			for _, a := range t.Attr {
				n.attrs[a.Name.Local] = a.Value
			}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.children = append(p.children, n)
			} else {
				root = n
			}
			stack = append(stack, n)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text.Write(t)
			}
		}
	}
	if root == nil {
		return nil, failf("Die Datei ist kein gültiges XML")
	}
	return root, nil
}

// all liefert die Elemente am Pfad „A/B/C"; nil-Knoten sind erlaubt.
func (n *node) all(path string) (out []*node) {
	if n == nil {
		return nil
	}
	name, rest, deeper := strings.Cut(path, "/")
	for _, c := range n.children {
		if c.name != name {
			continue
		}
		if !deeper {
			out = append(out, c)
		} else {
			out = append(out, c.all(rest)...)
		}
	}
	return out
}

func (n *node) at(path string) *node {
	if list := n.all(path); len(list) > 0 {
		return list[0]
	}
	return nil
}

func (n *node) get(path string) string {
	c := n.at(path)
	if c == nil {
		return ""
	}
	s := strings.TrimSpace(c.text.String())
	if r := []rune(s); len(r) > 1000 {
		s = string(r[:1000])
	}
	return strings.ReplaceAll(strings.ToValidUTF8(s, "_"), "\x00", "")
}

func (n *node) attr(path, name string) string {
	if c := n.at(path); c != nil {
		return c.attrs[name]
	}
	return ""
}

// reader merkt sich den ersten Fehler.
type reader struct{ err error }

// number liest eine Dezimalzahl in Einheiten von 10^-scale. Überzählige Stellen
// werden bei exact = false gerundet (Mengen, Sätze), sonst abgelehnt (Beträge).
func (r *reader) number(s, what string, scale int, exact bool) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	digits, negative := strings.CutPrefix(strings.TrimPrefix(s, "+"), "-")
	whole, frac, _ := strings.Cut(digits, ".")
	extra := ""
	if len(frac) > scale {
		frac, extra = frac[:scale], frac[scale:]
	}
	whole = strings.TrimLeft(whole, "0")
	bad := whole+frac+extra == "" && !strings.Contains(digits, "0") || len(whole) > 12 || exact && strings.Trim(extra, "0") != ""
	var v int64
	for _, c := range whole + frac + strings.Repeat("0", scale-len(frac)) {
		bad = bad || c < '0' || c > '9'
		v = v*10 + int64(c-'0')
	}
	for _, c := range extra {
		bad = bad || c < '0' || c > '9'
	}
	if extra != "" && extra[0] >= '5' {
		v++
	}
	if bad {
		if r.err == nil {
			r.err = failf("%s: „%s“ ist kein gültiger Betrag", i18n.Text(what), s)
		}
		return 0
	}
	if negative {
		return -v
	}
	return v
}

func (r *reader) money(n *node, path string) int64 { return r.number(n.get(path), "Betrag", 2, true) }

func (r *reader) date(s, layout string) *time.Time {
	if s == "" {
		return nil
	}
	d, err := time.Parse(layout, s[:min(len(s), len(layout))]) // xsd:date darf eine Zeitzone tragen
	if err != nil || d.Year() < 1900 || d.Year() > 2199 {
		if r.err == nil {
			r.err = failf("„%s“ ist kein gültiges Datum", s)
		}
		return nil
	}
	return &d
}

func (r *reader) ubl(n *node) *Invoice {
	v := &Invoice{Profile: Profile(n.get("CustomizationID")), Number: n.get("ID"), Type: n.get("InvoiceTypeCode"), Currency: n.get("DocumentCurrencyCode"),
		BuyerReference: n.get("BuyerReference"), OrderNumber: n.get("OrderReference/ID"), SalesOrder: n.get("OrderReference/SalesOrderID"),
		Preceding: n.get("BillingReference/InvoiceDocumentReference/ID"), Terms: n.get("PaymentTerms/Note"),
		PaymentMeans: n.get("PaymentMeans/PaymentMeansCode"), IBAN: n.get("PaymentMeans/PayeeFinancialAccount/ID"),
		BIC: n.get("PaymentMeans/PayeeFinancialAccount/FinancialInstitutionBranch/ID")}
	line, quantity, due := "InvoiceLine", "InvoicedQuantity", n.get("DueDate")
	if n.name == "CreditNote" {
		v.Type, line, quantity, due = n.get("CreditNoteTypeCode"), "CreditNoteLine", "CreditedQuantity", n.get("PaymentMeans/PaymentDueDate")
	}
	if d := r.date(n.get("IssueDate"), time.DateOnly); d != nil {
		v.Date = *d
	}
	v.Due, v.Delivered = r.date(due, time.DateOnly), r.date(n.get("Delivery/ActualDeliveryDate"), time.DateOnly)
	v.PrecedingDate = r.date(n.get("BillingReference/InvoiceDocumentReference/IssueDate"), time.DateOnly)
	for i := range n.all("Note") {
		v.Notes = append(v.Notes, (&node{children: n.all("Note")[i : i+1]}).get("Note"))
	}
	party := func(p *node) (out Party) {
		out = Party{Name: p.get("PartyLegalEntity/RegistrationName"), Street: p.get("PostalAddress/StreetName"), PostalCode: p.get("PostalAddress/PostalZone"),
			City: p.get("PostalAddress/CityName"), Country: p.get("PostalAddress/Country/IdentificationCode"), Address: p.get("EndpointID"), Scheme: p.attr("EndpointID", "schemeID"),
			ContactName: p.get("Contact/Name"), ContactPhone: p.get("Contact/Telephone"), ContactEmail: p.get("Contact/ElectronicMail")}
		if out.Name == "" {
			out.Name = p.get("PartyName/Name")
		}
		for _, t := range p.all("PartyTaxScheme") {
			if t.get("TaxScheme/ID") == "VAT" {
				out.VATID = t.get("CompanyID")
			} else {
				out.TaxNumber = t.get("CompanyID")
			}
		}
		return out
	}
	v.Seller, v.Buyer = party(n.at("AccountingSupplierParty/Party")), party(n.at("AccountingCustomerParty/Party"))
	for _, total := range n.all("TaxTotal") {
		// Eine zweite Summe in Steuerwährung hat keine Aufschlüsselung.
		if c := total.attr("TaxAmount", "currencyID"); c != "" && c != v.Currency {
			continue
		}
		v.Tax = r.money(total, "TaxAmount")
		for _, t := range total.all("TaxSubtotal") {
			v.Taxes = append(v.Taxes, Tax{Category: t.get("TaxCategory/ID"), Rate: r.number(t.get("TaxCategory/Percent"), "Steuersatz", 2, false),
				Base: r.money(t, "TaxableAmount"), Tax: r.money(t, "TaxAmount"), Reason: t.get("TaxCategory/TaxExemptionReason")})
		}
	}
	m := n.at("LegalMonetaryTotal")
	v.LineTotal, v.Allowances, v.Charges = r.money(m, "LineExtensionAmount"), r.money(m, "AllowanceTotalAmount"), r.money(m, "ChargeTotalAmount")
	v.Net, v.Gross = r.money(m, "TaxExclusiveAmount"), r.money(m, "TaxInclusiveAmount")
	v.Prepaid, v.Rounding, v.Payable = r.money(m, "PrepaidAmount"), r.money(m, "PayableRoundingAmount"), r.money(m, "PayableAmount")
	for _, l := range n.all(line) {
		v.Lines = append(v.Lines, Line{ID: l.get("ID"), Name: l.get("Item/Name"), SellerItem: l.get("Item/SellersItemIdentification/ID"),
			BuyerItem: l.get("Item/BuyersItemIdentification/ID"), OrderLine: l.get("OrderLineReference/LineID"),
			Quantity: r.number(l.get(quantity), "Menge", 3, false), Unit: l.attr(quantity, "unitCode"), Net: r.money(l, "LineExtensionAmount"),
			Category: l.get("Item/ClassifiedTaxCategory/ID"), Rate: r.number(l.get("Item/ClassifiedTaxCategory/Percent"), "Steuersatz", 2, false)})
	}
	return v
}

func (r *reader) cii(n *node) *Invoice {
	const layout = "20060102"
	doc, tx := n.at("ExchangedDocument"), n.at("SupplyChainTradeTransaction")
	agreement, settlement := tx.at("ApplicableHeaderTradeAgreement"), tx.at("ApplicableHeaderTradeSettlement")
	v := &Invoice{Profile: Profile(n.get("ExchangedDocumentContext/GuidelineSpecifiedDocumentContextParameter/ID")), Number: doc.get("ID"), Type: doc.get("TypeCode"),
		Currency: settlement.get("InvoiceCurrencyCode"), BuyerReference: agreement.get("BuyerReference"),
		OrderNumber: agreement.get("BuyerOrderReferencedDocument/IssuerAssignedID"), SalesOrder: agreement.get("SellerOrderReferencedDocument/IssuerAssignedID"),
		Preceding: settlement.get("InvoiceReferencedDocument/IssuerAssignedID"), Terms: settlement.get("SpecifiedTradePaymentTerms/Description"),
		PaymentMeans: settlement.get("SpecifiedTradeSettlementPaymentMeans/TypeCode"),
		IBAN:         settlement.get("SpecifiedTradeSettlementPaymentMeans/PayeePartyCreditorFinancialAccount/IBANID"),
		BIC:          settlement.get("SpecifiedTradeSettlementPaymentMeans/PayeeSpecifiedCreditorFinancialInstitution/BICID")}
	if d := r.date(doc.get("IssueDateTime/DateTimeString"), layout); d != nil {
		v.Date = *d
	}
	v.Due = r.date(settlement.get("SpecifiedTradePaymentTerms/DueDateDateTime/DateTimeString"), layout)
	v.Delivered = r.date(tx.get("ApplicableHeaderTradeDelivery/ActualDeliverySupplyChainEvent/OccurrenceDateTime/DateTimeString"), layout)
	v.PrecedingDate = r.date(settlement.get("InvoiceReferencedDocument/FormattedIssueDateTime/DateTimeString"), layout)
	for _, note := range doc.all("IncludedNote") {
		v.Notes = append(v.Notes, note.get("Content"))
	}
	party := func(p *node) (out Party) {
		out = Party{Name: p.get("Name"), Street: p.get("PostalTradeAddress/LineOne"), PostalCode: p.get("PostalTradeAddress/PostcodeCode"),
			City: p.get("PostalTradeAddress/CityName"), Country: p.get("PostalTradeAddress/CountryID"),
			Address: p.get("URIUniversalCommunication/URIID"), Scheme: p.attr("URIUniversalCommunication/URIID", "schemeID"),
			ContactName: p.get("DefinedTradeContact/PersonName"), ContactPhone: p.get("DefinedTradeContact/TelephoneUniversalCommunication/CompleteNumber"),
			ContactEmail: p.get("DefinedTradeContact/EmailURIUniversalCommunication/URIID")}
		for _, t := range p.all("SpecifiedTaxRegistration") {
			if t.attr("ID", "schemeID") == "VA" {
				out.VATID = t.get("ID")
			} else {
				out.TaxNumber = t.get("ID")
			}
		}
		return out
	}
	v.Seller, v.Buyer = party(agreement.at("SellerTradeParty")), party(agreement.at("BuyerTradeParty"))
	for _, t := range settlement.all("ApplicableTradeTax") {
		v.Taxes = append(v.Taxes, Tax{Category: t.get("CategoryCode"), Rate: r.number(t.get("RateApplicablePercent"), "Steuersatz", 2, false),
			Base: r.money(t, "BasisAmount"), Tax: r.money(t, "CalculatedAmount"), Reason: t.get("ExemptionReason")})
	}
	m := settlement.at("SpecifiedTradeSettlementHeaderMonetarySummation")
	v.LineTotal, v.Allowances, v.Charges = r.money(m, "LineTotalAmount"), r.money(m, "AllowanceTotalAmount"), r.money(m, "ChargeTotalAmount")
	v.Net, v.Gross = r.money(m, "TaxBasisTotalAmount"), r.money(m, "GrandTotalAmount")
	for _, t := range m.all("TaxTotalAmount") {
		if c := t.attrs["currencyID"]; c == "" || c == v.Currency {
			v.Tax = r.number(t.text.String(), "Betrag", 2, true)
			break
		}
	}
	v.Prepaid, v.Rounding, v.Payable = r.money(m, "TotalPrepaidAmount"), r.money(m, "RoundingAmount"), r.money(m, "DuePayableAmount")
	for _, l := range tx.all("IncludedSupplyChainTradeLineItem") {
		tax := l.at("SpecifiedLineTradeSettlement/ApplicableTradeTax")
		v.Lines = append(v.Lines, Line{ID: l.get("AssociatedDocumentLineDocument/LineID"), Name: l.get("SpecifiedTradeProduct/Name"),
			SellerItem: l.get("SpecifiedTradeProduct/SellerAssignedID"), BuyerItem: l.get("SpecifiedTradeProduct/BuyerAssignedID"),
			OrderLine: l.get("SpecifiedLineTradeAgreement/BuyerOrderReferencedDocument/LineID"),
			Quantity:  r.number(l.get("SpecifiedLineTradeDelivery/BilledQuantity"), "Menge", 3, false),
			Unit:      l.attr("SpecifiedLineTradeDelivery/BilledQuantity", "unitCode"),
			Net:       r.money(l, "SpecifiedLineTradeSettlement/SpecifiedTradeSettlementLineMonetarySummation/LineTotalAmount"),
			Category:  tax.get("CategoryCode"), Rate: r.number(tax.get("RateApplicablePercent"), "Steuersatz", 2, false)})
	}
	return v
}
