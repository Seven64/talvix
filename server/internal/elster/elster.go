// Package elster erzeugt die Umsatzsteuer-Voranmeldung als XML und übergibt sie an
// einen Übermittler: Mock (Vorgabe, sendet nichts) oder ERiC über ein vom Betreiber
// bereitgestelltes Hilfsprogramm.
//
// Aufbau und Namensraum folgen den amtlichen Schemas UStVA-2026.xsd und UStVA-2027.xsd aus
// der ERiC-Dokumentation 45.2.6.0. Beispiele beider Jahre sind dagegen geprüft, ERiC selbst
// wurde nicht eingesetzt. Die Schemas liegen nicht bei.
package elster

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/encoding/charmap"

	"github.com/talvix/server/internal/i18n"
)

// years sind die Jahre, deren Vordruck USt 1 A hinterlegt ist, aufsteigend. Kennzahlen und
// Schema ändern sich jährlich; ein Jahr kommt erst dazu, wenn beides amtlich belegt ist.
// Das Vorjahr bleibt: Dezember und 4. Quartal meldet man erst im Januar.
//
// 2027 (BMF III C 3 - S 7344/00039/008/033, Dezember 2026) hat dieselben Kennzahlen wie 2026.
// Kz 09 besteht jetzt aus genau fünf Ziffern, mehr hat TALVIX nie geschrieben. Die längere
// Wirtschafts-Identifikationsnummer betrifft TALVIX nicht.
var years = []int{2026, 2027}

// Years liefert die Jahre mit hinterlegtem Vordruck, aufsteigend.
func Years() []int { return slices.Clone(years) }

// Supported sagt, ob für das Jahr ein Vordruck hinterlegt ist.
func Supported(year int) bool { return slices.Contains(years, year) }

// Value ist eine Kennzahl in Cent. Entgelte stehen im XML in vollen Euro.
type Value struct {
	Box    string
	Amount int64
	Euro   bool // Bemessungsgrundlage
}

// Return ist eine Voranmeldung.
type Return struct {
	Year                                         int
	Period                                       string // 01–12 oder 41–44
	Corrected                                    bool
	Created                                      time.Time
	Name, Street, PostalCode, City, Phone, Email string
	TaxNumber                                    string // 13 Stellen
	Values                                       []Value
}

// Payload schreibt das XML in ISO-8859-15.
func (r Return) Payload(manufacturer string) ([]byte, error) {
	b := &bytes.Buffer{}
	el := func(indent, name, value string) {
		if value == "" {
			return
		}
		b.WriteString(indent + "<" + name + ">")
		_ = xml.EscapeText(b, []byte(value))
		b.WriteString("</" + name + ">\n")
	}
	fmt.Fprintf(b, "<Anmeldungssteuern xmlns=\"http://finkonsens.de/elster/elsteranmeldung/ustva/v%d\" version=\"%d\">\n", r.Year, r.Year)
	el("  ", "Erstellungsdatum", r.Created.Format("20060102"))
	b.WriteString("  <DatenLieferant>\n")
	el("    ", "Name", cut(r.Name, 45))
	el("    ", "Strasse", cut(r.Street, 30))
	el("    ", "PLZ", cut(r.PostalCode, 12))
	el("    ", "Ort", cut(r.City, 30))
	// Gekürzt wären Telefon und E-Mail falsch. Beide sind freiwillig.
	if r.Phone == cut(r.Phone, 20) {
		el("    ", "Telefon", r.Phone)
	}
	if r.Email == cut(r.Email, 70) {
		el("    ", "Email", r.Email)
	}
	b.WriteString("  </DatenLieferant>\n")
	b.WriteString("  <Steuerfall>\n    <Umsatzsteuervoranmeldung>\n")
	el("      ", "Jahr", strconv.Itoa(r.Year))
	el("      ", "Zeitraum", r.Period)
	el("      ", "Steuernummer", r.TaxNumber)
	el("      ", "Kz09", manufacturer)
	values := slices.DeleteFunc(slices.Clone(r.Values), func(v Value) bool { return v.Amount == 0 && v.Box != "83" })
	// Kz 35 und 36 sind nur gemeinsam zulässig, auch wenn eine davon 0 ist.
	has := func(box string) bool { return slices.ContainsFunc(values, func(v Value) bool { return v.Box == box }) }
	switch base, tax := has("35"), has("36"); {
	case base && !tax:
		values = append(values, Value{Box: "36"})
	case tax && !base:
		values = append(values, Value{Box: "35", Euro: true})
	}
	if r.Corrected {
		values = append(values, Value{Box: "10", Amount: 100, Euro: true})
	}
	slices.SortFunc(values, func(a, b Value) int { return strings.Compare(a.Box, b.Box) })
	for _, v := range values {
		el("      ", "Kz"+v.Box, v.format())
	}
	b.WriteString("    </Umsatzsteuervoranmeldung>\n  </Steuerfall>\n</Anmeldungssteuern>\n")
	enc := charmap.ISO8859_15.NewEncoder()
	out := []byte("<?xml version=\"1.0\" encoding=\"ISO-8859-15\"?>\n")
	for _, c := range b.String() {
		s, err := enc.String(string(c))
		if err != nil { // Zeichen außerhalb des Zeichensatzes
			enc.Reset()
			s = "?"
		}
		out = append(out, s...)
	}
	return out, nil
}

// cut kürzt auf die Höchstlänge des Schemas.
func cut(s string, limit int) string {
	if r := []rune(s); len(r) > limit {
		return strings.TrimSpace(string(r[:limit]))
	}
	return s
}

func (v Value) format() string {
	if v.Euro {
		return strconv.FormatInt(v.Amount/100, 10)
	}
	sign, a := "", v.Amount
	if a < 0 {
		sign, a = "-", -a
	}
	return fmt.Sprintf("%s%d.%02d", sign, a/100, a%100)
}

// Submission ist ein zu übermittelnder Datensatz.
type Submission struct {
	Year    int
	Payload []byte
}

// Receipt ist die Antwort auf eine Übermittlung.
type Receipt struct{ Ticket, Message string }

// RejectedError: Der Empfänger hat den Datensatz sicher nicht angenommen. Bei jedem
// anderen Fehler von Submit ist der Ausgang unbekannt.
type RejectedError struct{ Message string }

func (e *RejectedError) Error() string { return e.Message }

// Provider prüft und übermittelt Voranmeldungen.
type Provider interface {
	Name() string
	// Test: Nichts davon gilt als abgegeben.
	Test() bool
	Manufacturer() string
	Validate(ctx context.Context, s Submission) error
	Submit(ctx context.Context, s Submission) (Receipt, error)
}

// Mock prüft nur den Aufbau und sendet nichts.
type Mock struct{}

func (Mock) Name() string         { return "MOCK" }
func (Mock) Test() bool           { return true }
func (Mock) Manufacturer() string { return "00000" }

func (Mock) Validate(_ context.Context, s Submission) error {
	dec := xml.NewDecoder(bytes.NewReader(s.Payload))
	dec.CharsetReader = charsetReader
	var doc struct {
		XMLName xml.Name `xml:"Anmeldungssteuern"`
		Version string   `xml:"version,attr"`
		Return  struct {
			Year      string `xml:"Jahr"`
			Period    string `xml:"Zeitraum"`
			TaxNumber string `xml:"Steuernummer"`
			Kz83      string `xml:"Kz83"`
		} `xml:"Steuerfall>Umsatzsteuervoranmeldung"`
	}
	if err := dec.Decode(&doc); err != nil {
		return &RejectedError{i18n.T("Der Datensatz ist kein gültiges XML")}
	}
	v := doc.Return
	if v.Year != strconv.Itoa(s.Year) || doc.Version != v.Year || v.Period == "" || len(v.TaxNumber) != 13 || v.Kz83 == "" {
		return &RejectedError{i18n.T("Der Datensatz ist unvollständig")}
	}
	return nil
}

func (m Mock) Submit(ctx context.Context, s Submission) (Receipt, error) {
	if err := m.Validate(ctx, s); err != nil {
		return Receipt{}, err
	}
	sum := sha256.Sum256(s.Payload)
	return Receipt{"TEST-" + hex.EncodeToString(sum[:6]), "TEST: Es wurde nichts an die Finanzverwaltung übermittelt"}, nil
}

// NotConfiguredError nennt, was dem Betreiber für ERiC fehlt.
type NotConfiguredError struct{ Missing []string }

func (e *NotConfiguredError) Error() string {
	return i18n.T("ERiC ist nicht eingerichtet, es fehlt: %s", strings.Join(e.Missing, ", "))
}

var errUnknownProvider = errors.New("unbekannter Anbieter")

// FromEnv wählt den Übermittler aus den Umgebungsvariablen des Servers.
func FromEnv(getenv func(string) string) (Provider, error) {
	switch p := strings.ToLower(getenv("TALVIX_ELSTER_PROVIDER")); p {
	case "", "mock":
		return Mock{}, nil
	case "eric":
		return ericFromEnv(getenv)
	default:
		return nil, fmt.Errorf("%w: TALVIX_ELSTER_PROVIDER=%q", errUnknownProvider, p)
	}
}
