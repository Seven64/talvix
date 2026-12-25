// Package einvoice erzeugt, liest und prüft elektronische Rechnungen nach EN 16931:
// XRechnung 3.0 in den Syntaxen UBL 2.1 und UN/CEFACT CII D16B sowie das XML für
// ZUGFeRD 2 / Factur-X im Profil EN 16931. Bezeichner wie „BT-10" sind die Felder der Norm.
//
// Validate prüft Pflichtfelder und Rechenregeln, ersetzt aber nicht den
// KoSIT-Validator: Codelisten und Syntaxbindung sind nur teilweise abgedeckt.
package einvoice

import (
	"math/big"
	"regexp"
	"strings"
	"time"

	"github.com/talvix/server/internal/i18n"
)

// Profile legt Kennung und zusätzliche Regeln fest.
type Profile string

const (
	XRechnung Profile = "urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0"
	EN16931   Profile = "urn:cen.eu:en16931:2017" // ZUGFeRD / Factur-X, Profil EN 16931

	// process ist BT-23, bei XRechnung Pflicht (PEPPOL-EN16931-R001).
	process = "urn:fdc:peppol.eu:2017:poacc:billing:01:1.0"
)

// Arten der Rechnung (BT-3, UNTDID 1001).
const (
	TypeInvoice    = "380"
	TypeCreditNote = "381" // Rechnungskorrektur: Beträge positiv, wirkt mindernd
	TypeCorrected  = "384"
)

type Party struct {
	Name, Street, PostalCode, City, Country string
	VATID, TaxNumber                        string
	Address, Scheme                         string // elektronische Adresse, Schema „EM" = E-Mail
	ContactName, ContactPhone, ContactEmail string
}

// Line ist eine Rechnungsposition. Net in Cent, Quantity in Tausendstel.
type Line struct {
	ID         string
	Name       string
	SellerItem string // BT-155
	BuyerItem  string // BT-156
	OrderLine  string // BT-132, Position der Bestellung
	Quantity   int64
	Unit       string // UN/ECE Rec 20
	Net        int64
	Category   string
	Rate       int64 // Hundertstel Prozent
}

// Tax ist eine Zeile der Steueraufschlüsselung (BG-23).
type Tax struct {
	Category  string
	Rate      int64
	Base, Tax int64
	Reason    string // Pflicht bei Befreiung
}

// Invoice ist eine Rechnung im Modell der Norm; Beträge in Cent.
type Invoice struct {
	Profile        Profile
	Number         string
	Type           string
	Date           time.Time
	Due            *time.Time
	Delivered      *time.Time
	Currency       string
	BuyerReference string // BT-10, bei Behörden die Leitweg-ID
	OrderNumber    string // BT-13, Bestellnummer des Käufers
	SalesOrder     string // BT-14
	Preceding      string // BT-25, Nummer der korrigierten Rechnung
	PrecedingDate  *time.Time
	Notes          []string
	Seller, Buyer  Party
	PaymentMeans   string // UNTDID 4461, 58 = SEPA-Überweisung
	IBAN, BIC      string
	Terms          string // BT-20
	Lines          []Line
	Taxes          []Tax

	LineTotal, Allowances, Charges int64 // BT-106, -107, -108
	Net, Tax, Gross                int64 // BT-109, -110, -112
	Prepaid, Rounding, Payable     int64 // BT-113, -114, -115
}

// Total setzt die Summen aus Positionen und Steuerzeilen.
func (v *Invoice) Total() {
	v.LineTotal, v.Tax = 0, 0
	for _, l := range v.Lines {
		v.LineTotal += l.Net
	}
	for _, t := range v.Taxes {
		v.Tax += t.Tax
	}
	v.Net = v.LineTotal - v.Allowances + v.Charges
	v.Gross = v.Net + v.Tax
	v.Payable = v.Gross - v.Prepaid + v.Rounding
}

// units ordnet Mengeneinheiten den Codes nach UN/ECE Rec 20 zu.
var units = map[string]string{"ST": "H87", "KG": "KGM", "G": "GRM", "L": "LTR", "M": "MTR", "M2": "MTK", "H": "HUR", "PAU": "LS"}

// UnitCode übersetzt eine Einheit; unbekannte gelten als Stück ohne nähere Angabe (C62).
func UnitCode(unit string) string {
	if c, ok := units[unit]; ok {
		return c
	}
	return "C62"
}

// Finding ist ein Ergebnis der Prüfung. Text ist eine übersetzbare Marke.
type Finding struct {
	Rule  string
	Error bool // sonst Hinweis
	Text  string
}

// HasErrors sagt, ob ein Verstoß dabei ist.
func HasErrors(list []Finding) bool {
	for _, f := range list {
		if f.Error {
			return true
		}
	}
	return false
}

var (
	leitweg   = regexp.MustCompile(`^[0-9]{2,12}(-[A-Z0-9]{1,30})?-[0-9]{2}$`)
	email     = regexp.MustCompile(`^[^@\s]+@([^@.\s]+\.)+[^@.\s]+$`)
	threeNums = regexp.MustCompile(`([0-9].*){3}`)
	country   = regexp.MustCompile(`^[A-Z]{2}$`)
	currency  = regexp.MustCompile(`^[A-Z]{3}$`)
)

// ValidLeitwegID prüft Aufbau und Prüfziffer (ISO 7064 MOD 97-10).
func ValidLeitwegID(s string) bool {
	s = strings.ToUpper(s)
	return leitweg.MatchString(s) && mod97(strings.ReplaceAll(s, "-", "")) == 1
}

// ValidIBAN prüft Aufbau und Prüfziffer; Leerzeichen sind schon entfernt.
func ValidIBAN(s string) bool {
	if len(s) < 15 || len(s) > 34 || !country.MatchString(s[:2]) || strings.ContainsFunc(s, func(r rune) bool {
		return (r < '0' || r > '9') && (r < 'A' || r > 'Z')
	}) {
		return false
	}
	return mod97(s[4:]+s[:4]) == 1
}

func mod97(s string) int {
	n := 0
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			n = (n*10 + int(r-'0')) % 97
		case r >= 'A' && r <= 'Z':
			n = (n*100 + int(r-'A') + 10) % 97
		default:
			return 0
		}
	}
	return n
}

// Percent = base · rate, kaufmännisch gerundet; auch für negative Beträge.
func Percent(base, rate int64) int64 {
	sign := int64(1)
	if base < 0 {
		sign, base = -1, -base
	}
	p := new(big.Int).Mul(big.NewInt(base), big.NewInt(rate))
	return sign * p.Add(p, big.NewInt(5000)).Quo(p, big.NewInt(10000)).Int64()
}

func abs(v int64) int64 { return max(v, -v) }

// Validate prüft die Rechnung gegen die Pflichtfelder und Rechenregeln ihres Profils.
func Validate(v *Invoice) (out []Finding) {
	fail := func(ok bool, rule, format string, args ...any) {
		if !ok {
			out = append(out, Finding{rule, true, i18n.T(format, args...)})
		}
	}
	hint := func(ok bool, rule, format string, args ...any) {
		if !ok {
			out = append(out, Finding{rule, false, i18n.T(format, args...)})
		}
	}
	missing := func(value, rule, label string) {
		fail(strings.TrimSpace(value) != "", rule, "%s fehlt", i18n.Text(label))
	}
	missing(v.Number, "BR-02", "Rechnungsnummer (BT-1)")
	fail(!v.Date.IsZero(), "BR-03", "%s fehlt", i18n.Text("Rechnungsdatum (BT-2)"))
	missing(v.Type, "BR-04", "Art der Rechnung (BT-3)")
	fail(currency.MatchString(v.Currency), "BR-05", "%s fehlt", i18n.Text("Währung (BT-5)"))
	missing(v.Seller.Name, "BR-06", "Name des Verkäufers (BT-27)")
	missing(v.Buyer.Name, "BR-07", "Name des Käufers (BT-44)")
	fail(country.MatchString(v.Seller.Country), "BR-09", "%s fehlt", i18n.Text("Land des Verkäufers (BT-40)"))
	fail(country.MatchString(v.Buyer.Country), "BR-11", "%s fehlt", i18n.Text("Land des Käufers (BT-55)"))
	fail(len(v.Lines) > 0, "BR-16", "Die Rechnung hat keine Position (BG-25)")
	missing(v.Seller.VATID, "BR-CO-26", "USt-IdNr. des Verkäufers (BT-31)")
	if id := v.Seller.VATID; id != "" {
		fail(len(id) > 2 && country.MatchString(id[:2]), "BR-CO-09", "USt-IdNr. %s beginnt nicht mit einem Länderkürzel", id)
	}
	if v.Payable > 0 {
		fail(v.Due != nil || strings.TrimSpace(v.Terms) != "", "BR-CO-25", "Fälligkeit (BT-9) oder Zahlungsbedingungen (BT-20) fehlen")
	}
	if v.PaymentMeans == "30" || v.PaymentMeans == "58" {
		missing(v.IBAN, "BR-61", "IBAN des Verkäufers (BT-84)")
		hint(v.IBAN == "" || ValidIBAN(v.IBAN), "BR-DE-19", "IBAN %s ist ungültig", v.IBAN)
	}

	var lines, taxes int64
	type key struct {
		category string
		rate     int64
	}
	base, seen := map[key]int64{}, map[key]bool{}
	for _, l := range v.Lines {
		lines += l.Net
		base[key{l.Category, l.Rate}] += l.Net
		fail(l.ID != "" && strings.TrimSpace(l.Name) != "" && l.Unit != "" && l.Category != "", "BR-21", "Position %s: Nummer, Bezeichnung, Einheit oder Steuerkategorie fehlt", l.ID)
	}
	for _, t := range v.Taxes {
		k := key{t.Category, t.Rate}
		name := t.Category + " " + formatAmount(t.Rate) + " %"
		taxes += t.Tax
		fail(!seen[k], "BR-CO-18", "Steuerzeile %s ist doppelt", name)
		seen[k] = true
		if v.Allowances == 0 && v.Charges == 0 {
			fail(t.Base == base[k], "BR-"+rulePrefix(t.Category)+"-08", "Steuerzeile %s: Bemessungsgrundlage %s passt nicht zur Summe der Positionen %s",
				name, formatAmount(t.Base), formatAmount(base[k]))
		}
		// Die amtliche Prüfregel lässt Abweichungen unter einer Währungseinheit zu.
		want := Percent(t.Base, t.Rate)
		fail(abs(t.Tax-want) < 100, "BR-CO-17", "Steuerzeile %s: Steuer %s statt %s", name, formatAmount(t.Tax), formatAmount(want))
		hint(t.Tax == want || abs(t.Tax-want) >= 100, "BR-CO-17", "Steuerzeile %s: Steuer %s weicht um Rundung von %s ab", name, formatAmount(t.Tax), formatAmount(want))
		switch t.Category {
		case "S":
			fail(t.Rate > 0, "BR-S-05", "Steuerzeile %s: Der Satz muss größer als 0 sein", name)
			fail(v.Seller.VATID != "" || v.Seller.TaxNumber != "", "BR-S-02", "USt-IdNr. oder Steuernummer des Verkäufers fehlt")
		case "Z":
			fail(t.Rate == 0 && t.Tax == 0, "BR-Z-05", "Steuerzeile %s: Satz und Steuer müssen 0 sein", name)
		case "E", "AE", "K", "G", "O":
			prefix := rulePrefix(t.Category)
			fail(t.Rate == 0 && t.Tax == 0, "BR-"+prefix+"-05", "Steuerzeile %s: Satz und Steuer müssen 0 sein", name)
			fail(strings.TrimSpace(t.Reason) != "", "BR-"+prefix+"-10", "Steuerzeile %s: Der Grund der Steuerbefreiung (BT-120) fehlt", name)
			if t.Category == "AE" || t.Category == "K" {
				fail(v.Buyer.VATID != "", "BR-"+prefix+"-02", "USt-IdNr. des Käufers (BT-48) fehlt")
			}
		default:
			fail(false, "BR-47", "Steuerzeile %s: unbekannte Steuerkategorie", name)
		}
	}
	for k := range base {
		fail(seen[k], "BR-CO-18", "Für Kategorie %s mit %s %% fehlt die Steuerzeile", k.category, formatAmount(k.rate))
	}
	sum := func(got, want int64, rule, label string) {
		fail(got == want, rule, "%s: %s statt %s", i18n.Text(label), formatAmount(got), formatAmount(want))
	}
	sum(v.LineTotal, lines, "BR-CO-10", "Summe der Positionen (BT-106)")
	sum(v.Net, v.LineTotal-v.Allowances+v.Charges, "BR-CO-13", "Nettobetrag (BT-109)")
	sum(v.Tax, taxes, "BR-CO-14", "Steuerbetrag (BT-110)")
	sum(v.Gross, v.Net+v.Tax, "BR-CO-15", "Bruttobetrag (BT-112)")
	sum(v.Payable, v.Gross-v.Prepaid+v.Rounding, "BR-CO-16", "Zahlbetrag (BT-115)")

	if !strings.Contains(string(v.Profile), "xrechnung") {
		return out
	}
	missing(v.PaymentMeans, "BR-DE-1", "Zahlungsweg (BG-16)")
	missing(v.Seller.City, "BR-DE-3", "Ort des Verkäufers (BT-37)")
	missing(v.Seller.PostalCode, "BR-DE-4", "Postleitzahl des Verkäufers (BT-38)")
	missing(v.Seller.ContactName, "BR-DE-5", "Ansprechpartner des Verkäufers (BT-41)")
	missing(v.Seller.ContactPhone, "BR-DE-6", "Telefon des Verkäufers (BT-42)")
	missing(v.Seller.ContactEmail, "BR-DE-7", "E-Mail des Verkäufers (BT-43)")
	missing(v.Buyer.City, "BR-DE-8", "Ort des Käufers (BT-52)")
	missing(v.Buyer.PostalCode, "BR-DE-9", "Postleitzahl des Käufers (BT-53)")
	missing(v.BuyerReference, "BR-DE-15", "Leitweg-ID oder Käuferreferenz (BT-10)")
	hint(!leitweg.MatchString(strings.ToUpper(v.BuyerReference)) || ValidLeitwegID(v.BuyerReference), "BR-DE-15", "Leitweg-ID %s hat eine falsche Prüfziffer", v.BuyerReference)
	hint(v.Seller.ContactPhone == "" || threeNums.MatchString(v.Seller.ContactPhone), "BR-DE-27", "Telefon %s hat weniger als drei Ziffern", v.Seller.ContactPhone)
	hint(v.Seller.ContactEmail == "" || email.MatchString(v.Seller.ContactEmail), "BR-DE-28", "E-Mail %s ist ungültig", v.Seller.ContactEmail)
	missing(v.Buyer.Address, "PEPPOL-EN16931-R010", "Elektronische Adresse des Käufers (BT-49)")
	missing(v.Seller.Address, "PEPPOL-EN16931-R020", "Elektronische Adresse des Verkäufers (BT-34)")
	return out
}

// rulePrefix: Die Regeln der Kategorie K heißen BR-IC-….
func rulePrefix(category string) string {
	if category == "K" {
		return "IC"
	}
	return category
}
