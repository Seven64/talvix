package txn

import (
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/talvix/server/internal/i18n"
)

// UserError ist ein Bedienfehler: Er erscheint als E-Meldung in der Maske, die
// Datenbanktransaktion wird zurückgerollt und die Eingaben bleiben stehen.
type UserError struct {
	Field string
	Text  string // Marke, siehe i18n.T
}

// Error liefert den deutschen Text, Marked den übersetzbaren für i18n.
func (e *UserError) Error() string  { return i18n.Resolve(i18n.De, e.Text) }
func (e *UserError) Marked() string { return e.Text }

func Errorf(format string, args ...any) error { return &UserError{Text: i18n.T(format, args...)} }

// FieldErrorf ordnet die Meldung einem Feld zu.
func FieldErrorf(field, format string, args ...any) error {
	return &UserError{Field: field, Text: i18n.T(format, args...)}
}

// ParseDecimal liest eine nicht negative Dezimalzahl als ganzzahliges Vielfaches
// von 10^-scale. Erlaubt sind „1234,5", „1234.5" und „1.234,50"; ein einzelner
// Punkt ist immer das Dezimalzeichen. Leer ergibt 0. Zu viele Nachkommastellen
// sind ein Fehler statt still zu runden.
func ParseDecimal(label, s string, scale int) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	bad := Errorf("%s: „%s“ ist keine gültige Zahl", Label(label), s)
	intPart, frac := s, ""
	if i := strings.LastIndex(s, ","); i >= 0 {
		intPart, frac = s[:i], s[i+1:]
		if groups := strings.Split(intPart, "."); len(groups) > 1 {
			for n, g := range groups {
				if (n > 0 && len(g) != 3) || (n == 0 && (len(g) == 0 || len(g) > 3)) {
					return 0, bad
				}
			}
			intPart = strings.Join(groups, "")
		}
	} else if i := strings.Index(s, "."); i >= 0 {
		intPart, frac = s[:i], s[i+1:]
	}
	if intPart == "" && frac == "" {
		return 0, bad
	}
	for _, r := range intPart + frac {
		if r < '0' || r > '9' {
			return 0, bad
		}
	}
	frac = strings.TrimRight(frac, "0")
	if len(frac) > scale {
		return 0, Errorf("%s: höchstens %d Nachkommastellen", Label(label), scale)
	}
	digits := strings.TrimLeft(intPart, "0")
	if len(digits) > 10 {
		return 0, Errorf("%s: Zahl ist zu groß", Label(label))
	}
	var v int64
	for _, r := range digits + frac + strings.Repeat("0", scale-len(frac)) {
		v = v*10 + int64(r-'0')
	}
	return v, nil
}

// FormatDecimal gibt v·10^-scale mit Dezimalkomma aus (ohne Tausenderpunkte).
func FormatDecimal(v int64, scale int) string {
	return strings.Replace(SQLDecimal(v, scale), ".", ",", 1)
}

// SQLDecimal gibt v·10^-scale mit Punkt aus, für Parameter der Form $1::text::numeric.
func SQLDecimal(v int64, scale int) string {
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	s := fmt.Sprintf("%0*d", scale+1, v)
	if scale == 0 {
		return sign + s
	}
	return sign + s[:len(s)-scale] + "." + s[len(s)-scale:]
}

// Amount = Menge (3 Nachkommastellen) · Preis (Cent), kaufmännisch gerundet auf Cent.
func Amount(quantity, price int64) (int64, error) {
	p := new(big.Int).Mul(big.NewInt(quantity), big.NewInt(price))
	p.Add(p, big.NewInt(500)).Quo(p, big.NewInt(1000))
	if p.Cmp(big.NewInt(99_999_999_999_999)) > 0 {
		return 0, Errorf("Betrag ist zu groß")
	}
	return p.Int64(), nil
}

// ParseDate liest JJJJMMTT oder TT.MM.JJJJ.
func ParseDate(label, s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"20060102", "02.01.2006", "2006-01-02"} {
		if d, err := time.Parse(layout, s); err == nil && d.Year() >= 1900 && d.Year() <= 2199 {
			return d, nil
		}
	}
	return time.Time{}, Errorf("%s: „%s“ ist kein gültiges Datum (JJJJMMTT)", Label(label), s)
}

func FormatDate(d time.Time) string { return d.Format("20060102") }

// Required meldet ein leeres Pflichtfeld.
func Required(field, label, value string) error {
	if strings.TrimSpace(value) == "" {
		return FieldErrorf(field, "%s ist Pflicht", Label(label))
	}
	return nil
}

// Currencies sind die auswählbaren Währungen (alle mit zwei Nachkommastellen).
var Currencies = []Option{{"EUR", T("Euro")}, {"USD", T("US-Dollar")}, {"CHF", T("Schweizer Franken")}, {"GBP", T("Britisches Pfund")}}

// Units sind die auswählbaren Mengeneinheiten.
var Units = []Option{{"ST", T("Stück")}, {"KG", T("Kilogramm")}, {"G", T("Gramm")}, {"L", T("Liter")}, {"M", T("Meter")}, {"M2", T("Quadratmeter")}, {"H", T("Stunde")}, {"PAU", T("Pauschal")}}

// OneOf prüft einen Wert gegen eine Auswahlliste.
func OneOf(field, label, value string, options []Option) error {
	for _, o := range options {
		if o.Value == value {
			return nil
		}
	}
	return FieldErrorf(field, "%s: bitte einen Wert aus der Liste wählen", Label(label))
}
