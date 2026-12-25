package einvoice

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"math/big"
	"strings"
	"time"
)

// builder schreibt eingerücktes XML. Leere Elemente entfallen, weil die Norm sie verbietet.
type builder struct {
	bytes.Buffer
	depth int
}

func (b *builder) indent() { b.WriteString("\n" + strings.Repeat("  ", b.depth)) }

func attributes(list []string) string {
	s := &strings.Builder{}
	for i := 0; i+1 < len(list); i += 2 {
		s.WriteString(" " + list[i] + `="`)
		_ = xml.EscapeText(s, []byte(list[i+1]))
		s.WriteString(`"`)
	}
	return s.String()
}

// text schreibt ein Element mit Inhalt, attrs sind Paare aus Name und Wert.
func (b *builder) text(name, value string, attrs ...string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	b.indent()
	b.WriteString("<" + name + attributes(attrs) + ">")
	_ = xml.EscapeText(b, []byte(value))
	b.WriteString("</" + name + ">")
}

// group schreibt ein Element mit Kindern; ohne Inhalt entfällt es.
func (b *builder) group(name string, body func(), attrs ...string) {
	before := b.Len()
	b.indent()
	b.WriteString("<" + name + attributes(attrs) + ">")
	opened := b.Len()
	b.depth++
	body()
	b.depth--
	if b.Len() == opened {
		b.Truncate(before)
		return
	}
	b.indent()
	b.WriteString("</" + name + ">")
}

func decimal(v int64, scale int) string {
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	s := fmt.Sprintf("%0*d", scale+1, v)
	return sign + s[:len(s)-scale] + "." + s[len(s)-scale:]
}

func amount(v int64) string { return decimal(v, 2) }

func formatAmount(v int64) string { return strings.Replace(amount(v), ".", ",", 1) }

// trimmed lässt überflüssige Nullen am Ende weg.
func trimmed(v int64, scale int) string {
	return strings.TrimSuffix(strings.TrimRight(decimal(v, scale), "0"), ".")
}

// price liefert Nettopreis und Bezugsmenge so, dass Menge · Preis / Bezugsmenge den
// Nettobetrag genau ergibt: möglichst je Einheit, sonst der ganze Betrag je Gesamtmenge.
func price(net, quantity int64) (value, per string) {
	if quantity != 0 {
		p, rest := new(big.Int).QuoRem(new(big.Int).Mul(big.NewInt(net), big.NewInt(100_000)), big.NewInt(quantity), new(big.Int))
		if rest.Sign() == 0 && p.IsInt64() {
			s := decimal(p.Int64(), 4)
			return strings.TrimSuffix(strings.TrimSuffix(s, "0"), "0"), "1"
		}
	}
	return amount(net), trimmed(quantity, 3)
}

func iso(d *time.Time) string {
	if d == nil {
		return ""
	}
	return d.Format(time.DateOnly)
}

const (
	ublInvoice = "urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"
	ublCredit  = "urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2"
)

// UBL schreibt die Rechnung als UBL 2.1. Typ 381 ist dort ein eigenes Dokument (CreditNote).
func UBL(v *Invoice) []byte {
	b := &builder{}
	b.WriteString(xml.Header[:len(xml.Header)-1])
	root, ns, line, quantity, credit := "Invoice", ublInvoice, "cac:InvoiceLine", "cbc:InvoicedQuantity", v.Type == TypeCreditNote
	if credit {
		root, ns, line, quantity = "CreditNote", ublCredit, "cac:CreditNoteLine", "cbc:CreditedQuantity"
	}
	money := func(name string, value int64) { b.text(name, amount(value), "currencyID", v.Currency) }
	scheme := func() { b.group("cac:TaxScheme", func() { b.text("cbc:ID", "VAT") }) }
	category := func(name, code string, rate int64, reason string) {
		b.group(name, func() {
			b.text("cbc:ID", code)
			if code != "O" { // „nicht steuerbar" hat keinen Satz
				b.text("cbc:Percent", trimmed(rate, 2))
			}
			b.text("cbc:TaxExemptionReason", reason)
			scheme()
		})
	}
	party := func(name string, p Party) {
		b.group(name, func() {
			b.group("cac:Party", func() {
				b.text("cbc:EndpointID", p.Address, "schemeID", p.Scheme)
				b.group("cac:PostalAddress", func() {
					b.text("cbc:StreetName", p.Street)
					b.text("cbc:CityName", p.City)
					b.text("cbc:PostalZone", p.PostalCode)
					b.group("cac:Country", func() { b.text("cbc:IdentificationCode", p.Country) })
				})
				for _, id := range [][2]string{{p.VATID, "VAT"}, {p.TaxNumber, "FC"}} {
					if id[0] != "" {
						b.group("cac:PartyTaxScheme", func() {
							b.text("cbc:CompanyID", id[0])
							b.group("cac:TaxScheme", func() { b.text("cbc:ID", id[1]) })
						})
					}
				}
				b.group("cac:PartyLegalEntity", func() { b.text("cbc:RegistrationName", p.Name) })
				b.group("cac:Contact", func() {
					b.text("cbc:Name", p.ContactName)
					b.text("cbc:Telephone", p.ContactPhone)
					b.text("cbc:ElectronicMail", p.ContactEmail)
				})
			})
		})
	}
	b.group(root, func() {
		b.text("cbc:CustomizationID", string(v.Profile))
		b.text("cbc:ProfileID", process)
		b.text("cbc:ID", v.Number)
		b.text("cbc:IssueDate", iso(&v.Date))
		if credit {
			b.text("cbc:CreditNoteTypeCode", v.Type)
		} else {
			b.text("cbc:DueDate", iso(v.Due))
			b.text("cbc:InvoiceTypeCode", v.Type)
		}
		for _, n := range v.Notes {
			b.text("cbc:Note", n)
		}
		b.text("cbc:DocumentCurrencyCode", v.Currency)
		b.text("cbc:BuyerReference", v.BuyerReference)
		if v.OrderNumber != "" { // UBL verlangt die Bestellnummer, sobald die Gruppe da ist
			b.group("cac:OrderReference", func() {
				b.text("cbc:ID", v.OrderNumber)
				b.text("cbc:SalesOrderID", v.SalesOrder)
			})
		}
		if v.Preceding != "" {
			b.group("cac:BillingReference", func() {
				b.group("cac:InvoiceDocumentReference", func() {
					b.text("cbc:ID", v.Preceding)
					b.text("cbc:IssueDate", iso(v.PrecedingDate))
				})
			})
		}
		party("cac:AccountingSupplierParty", v.Seller)
		party("cac:AccountingCustomerParty", v.Buyer)
		b.group("cac:Delivery", func() { b.text("cbc:ActualDeliveryDate", iso(v.Delivered)) })
		if v.PaymentMeans != "" {
			b.group("cac:PaymentMeans", func() {
				b.text("cbc:PaymentMeansCode", v.PaymentMeans)
				if credit {
					b.text("cbc:PaymentDueDate", iso(v.Due))
				}
				b.text("cbc:PaymentID", v.Number)
				if v.IBAN != "" {
					b.group("cac:PayeeFinancialAccount", func() {
						b.text("cbc:ID", v.IBAN)
						b.text("cbc:Name", v.Seller.Name)
						b.group("cac:FinancialInstitutionBranch", func() { b.text("cbc:ID", v.BIC) })
					})
				}
			})
		}
		b.group("cac:PaymentTerms", func() { b.text("cbc:Note", v.Terms) })
		b.group("cac:TaxTotal", func() {
			money("cbc:TaxAmount", v.Tax)
			for _, t := range v.Taxes {
				b.group("cac:TaxSubtotal", func() {
					money("cbc:TaxableAmount", t.Base)
					money("cbc:TaxAmount", t.Tax)
					category("cac:TaxCategory", t.Category, t.Rate, t.Reason)
				})
			}
		})
		b.group("cac:LegalMonetaryTotal", func() {
			money("cbc:LineExtensionAmount", v.LineTotal)
			money("cbc:TaxExclusiveAmount", v.Net)
			money("cbc:TaxInclusiveAmount", v.Gross)
			if v.Prepaid != 0 {
				money("cbc:PrepaidAmount", v.Prepaid)
			}
			money("cbc:PayableAmount", v.Payable)
		})
		for _, l := range v.Lines {
			b.group(line, func() {
				b.text("cbc:ID", l.ID)
				b.text(quantity, trimmed(l.Quantity, 3), "unitCode", l.Unit)
				money("cbc:LineExtensionAmount", l.Net)
				b.group("cac:OrderLineReference", func() { b.text("cbc:LineID", l.OrderLine) })
				b.group("cac:Item", func() {
					b.text("cbc:Name", l.Name)
					b.group("cac:BuyersItemIdentification", func() { b.text("cbc:ID", l.BuyerItem) })
					b.group("cac:SellersItemIdentification", func() { b.text("cbc:ID", l.SellerItem) })
					category("cac:ClassifiedTaxCategory", l.Category, l.Rate, "")
				})
				b.group("cac:Price", func() {
					value, per := price(l.Net, l.Quantity)
					b.text("cbc:PriceAmount", value, "currencyID", v.Currency)
					b.text("cbc:BaseQuantity", per, "unitCode", l.Unit)
				})
			})
		}
	}, "xmlns", ns, "xmlns:cac", "urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2",
		"xmlns:cbc", "urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2")
	b.WriteByte('\n')
	return b.Bytes()
}

const ciiNS = "urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100"

// CII schreibt die Rechnung als UN/CEFACT Cross Industry Invoice D16B, die Syntax von ZUGFeRD.
func CII(v *Invoice) []byte {
	b := &builder{}
	b.WriteString(xml.Header[:len(xml.Header)-1])
	date := func(outer, inner string, d *time.Time) {
		if d != nil {
			b.group(outer, func() { b.text(inner, d.Format("20060102"), "format", "102") })
		}
	}
	party := func(name string, p Party) {
		b.group(name, func() {
			b.text("ram:Name", p.Name)
			b.group("ram:DefinedTradeContact", func() {
				b.text("ram:PersonName", p.ContactName)
				b.group("ram:TelephoneUniversalCommunication", func() { b.text("ram:CompleteNumber", p.ContactPhone) })
				b.group("ram:EmailURIUniversalCommunication", func() { b.text("ram:URIID", p.ContactEmail) })
			})
			b.group("ram:PostalTradeAddress", func() {
				b.text("ram:PostcodeCode", p.PostalCode)
				b.text("ram:LineOne", p.Street)
				b.text("ram:CityName", p.City)
				b.text("ram:CountryID", p.Country)
			})
			b.group("ram:URIUniversalCommunication", func() { b.text("ram:URIID", p.Address, "schemeID", p.Scheme) })
			b.group("ram:SpecifiedTaxRegistration", func() { b.text("ram:ID", p.VATID, "schemeID", "VA") })
			b.group("ram:SpecifiedTaxRegistration", func() { b.text("ram:ID", p.TaxNumber, "schemeID", "FC") })
		})
	}
	rate := func(category string, r int64) {
		if category != "O" {
			b.text("ram:RateApplicablePercent", trimmed(r, 2))
		}
	}
	b.group("rsm:CrossIndustryInvoice", func() {
		b.group("rsm:ExchangedDocumentContext", func() {
			b.group("ram:BusinessProcessSpecifiedDocumentContextParameter", func() { b.text("ram:ID", process) })
			b.group("ram:GuidelineSpecifiedDocumentContextParameter", func() { b.text("ram:ID", string(v.Profile)) })
		})
		b.group("rsm:ExchangedDocument", func() {
			b.text("ram:ID", v.Number)
			b.text("ram:TypeCode", v.Type)
			date("ram:IssueDateTime", "udt:DateTimeString", &v.Date)
			for _, n := range v.Notes {
				b.group("ram:IncludedNote", func() { b.text("ram:Content", n) })
			}
		})
		b.group("rsm:SupplyChainTradeTransaction", func() {
			for _, l := range v.Lines {
				b.group("ram:IncludedSupplyChainTradeLineItem", func() {
					b.group("ram:AssociatedDocumentLineDocument", func() { b.text("ram:LineID", l.ID) })
					b.group("ram:SpecifiedTradeProduct", func() {
						b.text("ram:SellerAssignedID", l.SellerItem)
						b.text("ram:BuyerAssignedID", l.BuyerItem)
						b.text("ram:Name", l.Name)
					})
					b.group("ram:SpecifiedLineTradeAgreement", func() {
						b.group("ram:BuyerOrderReferencedDocument", func() { b.text("ram:LineID", l.OrderLine) })
						b.group("ram:NetPriceProductTradePrice", func() {
							value, per := price(l.Net, l.Quantity)
							b.text("ram:ChargeAmount", value)
							b.text("ram:BasisQuantity", per, "unitCode", l.Unit)
						})
					})
					b.group("ram:SpecifiedLineTradeDelivery", func() { b.text("ram:BilledQuantity", trimmed(l.Quantity, 3), "unitCode", l.Unit) })
					b.group("ram:SpecifiedLineTradeSettlement", func() {
						b.group("ram:ApplicableTradeTax", func() {
							b.text("ram:TypeCode", "VAT")
							b.text("ram:CategoryCode", l.Category)
							rate(l.Category, l.Rate)
						})
						b.group("ram:SpecifiedTradeSettlementLineMonetarySummation", func() { b.text("ram:LineTotalAmount", amount(l.Net)) })
					})
				})
			}
			b.group("ram:ApplicableHeaderTradeAgreement", func() {
				b.text("ram:BuyerReference", v.BuyerReference)
				party("ram:SellerTradeParty", v.Seller)
				party("ram:BuyerTradeParty", v.Buyer)
				b.group("ram:SellerOrderReferencedDocument", func() { b.text("ram:IssuerAssignedID", v.SalesOrder) })
				b.group("ram:BuyerOrderReferencedDocument", func() { b.text("ram:IssuerAssignedID", v.OrderNumber) })
			})
			// Die Gruppe ist auch ohne Lieferdatum Pflicht.
			b.indent()
			b.WriteString("<ram:ApplicableHeaderTradeDelivery>")
			b.depth++
			b.group("ram:ActualDeliverySupplyChainEvent", func() { date("ram:OccurrenceDateTime", "udt:DateTimeString", v.Delivered) })
			b.depth--
			b.indent()
			b.WriteString("</ram:ApplicableHeaderTradeDelivery>")
			b.group("ram:ApplicableHeaderTradeSettlement", func() {
				b.text("ram:PaymentReference", v.Number)
				b.text("ram:InvoiceCurrencyCode", v.Currency)
				if v.PaymentMeans != "" {
					b.group("ram:SpecifiedTradeSettlementPaymentMeans", func() {
						b.text("ram:TypeCode", v.PaymentMeans)
						if v.IBAN != "" {
							b.group("ram:PayeePartyCreditorFinancialAccount", func() {
								b.text("ram:IBANID", v.IBAN)
								b.text("ram:AccountName", v.Seller.Name)
							})
							b.group("ram:PayeeSpecifiedCreditorFinancialInstitution", func() { b.text("ram:BICID", v.BIC) })
						}
					})
				}
				for _, t := range v.Taxes {
					b.group("ram:ApplicableTradeTax", func() {
						b.text("ram:CalculatedAmount", amount(t.Tax))
						b.text("ram:TypeCode", "VAT")
						b.text("ram:ExemptionReason", t.Reason)
						b.text("ram:BasisAmount", amount(t.Base))
						b.text("ram:CategoryCode", t.Category)
						rate(t.Category, t.Rate)
					})
				}
				b.group("ram:SpecifiedTradePaymentTerms", func() {
					b.text("ram:Description", v.Terms)
					date("ram:DueDateDateTime", "udt:DateTimeString", v.Due)
				})
				b.group("ram:SpecifiedTradeSettlementHeaderMonetarySummation", func() {
					b.text("ram:LineTotalAmount", amount(v.LineTotal))
					b.text("ram:TaxBasisTotalAmount", amount(v.Net))
					b.text("ram:TaxTotalAmount", amount(v.Tax), "currencyID", v.Currency)
					b.text("ram:GrandTotalAmount", amount(v.Gross))
					if v.Prepaid != 0 {
						b.text("ram:TotalPrepaidAmount", amount(v.Prepaid))
					}
					b.text("ram:DuePayableAmount", amount(v.Payable))
				})
				if v.Preceding != "" {
					b.group("ram:InvoiceReferencedDocument", func() {
						b.text("ram:IssuerAssignedID", v.Preceding)
						date("ram:FormattedIssueDateTime", "qdt:DateTimeString", v.PrecedingDate)
					})
				}
			})
		})
	}, "xmlns:rsm", ciiNS, "xmlns:ram", "urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100",
		"xmlns:udt", "urn:un:unece:uncefact:data:standard:UnqualifiedDataType:100", "xmlns:qdt", "urn:un:unece:uncefact:data:standard:QualifiedDataType:100")
	b.WriteByte('\n')
	return b.Bytes()
}
