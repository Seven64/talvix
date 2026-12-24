package finance

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/talvix/server/internal/txn"
)

// statementLine ist ein gebuchter Umsatz aus einer CAMT.053-Datei, von fremden
// Zeichen bereinigt. Eingänge sind positiv.
type statementLine struct {
	Booking          time.Time
	Value            *time.Time
	Amount           int64
	Currency         string
	Party, PartyIBAN string
	Purpose          string
	Reference        string
	Key              string // Dublettenschutz je Konto
}

type statement struct {
	IBAN    string
	Lines   []statementLine
	Skipped int // vorgemerkte Umsätze und Nullbeträge
}

// Nur die benötigten Elemente; ohne Namensraum passen alle Fassungen des Formats.
type camtAmount struct {
	Currency string `xml:"Ccy,attr"`
	Value    string `xml:",chardata"`
}

type camtDate struct {
	Date string `xml:"Dt"`
	Time string `xml:"DtTm"`
}

type camtParty struct {
	Name  string `xml:"Nm"`
	Party string `xml:"Pty>Nm"`
}

type camtDetails struct {
	EndToEnd   string     `xml:"Refs>EndToEndId"`
	BankRef    string     `xml:"Refs>AcctSvcrRef"`
	Amount     camtAmount `xml:"Amt"`
	TxAmount   camtAmount `xml:"AmtDtls>TxAmt>Amt"`
	Side       string     `xml:"CdtDbtInd"`
	Debtor     camtParty  `xml:"RltdPties>Dbtr"`
	DebtorIBAN string     `xml:"RltdPties>DbtrAcct>Id>IBAN"`
	Creditor   camtParty  `xml:"RltdPties>Cdtr"`
	CreditIBAN string     `xml:"RltdPties>CdtrAcct>Id>IBAN"`
	Text       []string   `xml:"RmtInf>Ustrd"`
	Reference  []string   `xml:"RmtInf>Strd>CdtrRefInf>Ref"`
	Documents  []string   `xml:"RmtInf>Strd>RfrdDocInf>Nb"`
}

type camtEntry struct {
	Amount camtAmount `xml:"Amt"`
	Side   string     `xml:"CdtDbtInd"`
	Status struct {
		Text string `xml:",chardata"`
		Code string `xml:"Cd"`
	} `xml:"Sts"`
	Booking camtDate      `xml:"BookgDt"`
	Value   camtDate      `xml:"ValDt"`
	BankRef string        `xml:"AcctSvcrRef"`
	Info    string        `xml:"AddtlNtryInf"`
	Details []camtDetails `xml:"NtryDtls>TxDtls"`
}

type camtDocument struct {
	XMLName    xml.Name `xml:"Document"`
	Statements []struct {
		IBAN    string      `xml:"Acct>Id>IBAN"`
		Entries []camtEntry `xml:"Ntry"`
	} `xml:"BkToCstmrStmt>Stmt"`
}

var (
	camtMoney    = regexp.MustCompile(`^([0-9]{1,13})(?:\.([0-9]{1,5}))?$`)
	currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)
	ibanPattern  = regexp.MustCompile(`^[A-Z]{2}[0-9]{2}[A-Z0-9]{11,30}$`)
)

// clean macht aus fremdem Text eine Zeile ohne Steuer- und Formatzeichen.
func clean(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsControl(r):
			return ' '
		case unicode.Is(unicode.Cf, r), r == unicode.ReplacementChar:
			return -1
		}
		return r
	}, s)
	if r := []rune(strings.Join(strings.Fields(s), " ")); len(r) > limit {
		return string(r[:limit])
	} else {
		return string(r)
	}
}

func cleanIBAN(s string) string { return strings.ToUpper(strings.ReplaceAll(clean(s, 60), " ", "")) }

func (a camtAmount) cents() (int64, bool) {
	m := camtMoney.FindStringSubmatch(strings.TrimSpace(a.Value))
	if m == nil {
		return 0, false
	}
	frac := strings.TrimRight(m[2], "0")
	if len(frac) > 2 {
		return 0, false
	}
	v, err := strconv.ParseInt(m[1]+(frac + "00")[:2], 10, 64)
	return v, err == nil
}

func (d camtDate) parse() (time.Time, bool) {
	s := strings.TrimSpace(d.Date + d.Time)
	if len(s) < 10 {
		return time.Time{}, false
	}
	t, err := time.Parse(time.DateOnly, s[:10])
	return t, err == nil && t.Year() >= 1970 && t.Year() <= 9998
}

func (p camtParty) name() string {
	if p.Name != "" {
		return p.Name
	}
	return p.Party
}

// parseStatement liest eine CAMT.053-Datei als bereits dekodierten Text. Das
// XML-Paket löst keine externen Verweise auf; eine DTD wird ganz abgelehnt.
func parseStatement(text string) (*statement, error) {
	invalid := txn.FieldErrorf("xml", "Der Text ist kein gültiger CAMT.053-Kontoauszug")
	dec := xml.NewDecoder(strings.NewReader(strings.TrimPrefix(strings.TrimSpace(text), "\ufeff")))
	// Die Kodierungsangabe gilt für die Datei, der eingefügte Text ist schon Unicode.
	dec.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	var doc camtDocument
	for {
		token, err := dec.Token()
		if err != nil {
			return nil, invalid
		}
		switch t := token.(type) {
		case xml.Directive:
			return nil, invalid
		case xml.StartElement:
			if err := dec.DecodeElement(&doc, &t); err != nil {
				return nil, invalid
			}
			if _, err := dec.Token(); !errors.Is(err, io.EOF) {
				return nil, invalid // Inhalt nach dem Dokument
			}
			return doc.statement()
		}
	}
}

func (doc camtDocument) statement() (*statement, error) {
	if len(doc.Statements) == 0 {
		return nil, txn.FieldErrorf("xml", "Der Text ist kein gültiger CAMT.053-Kontoauszug")
	}
	out := &statement{}
	seen := map[string]int{}
	n := 0
	for _, st := range doc.Statements {
		iban := cleanIBAN(st.IBAN)
		if !ibanPattern.MatchString(iban) {
			return nil, txn.FieldErrorf("xml", "Der Kontoauszug nennt keine gültige IBAN")
		}
		if out.IBAN != "" && out.IBAN != iban {
			return nil, txn.FieldErrorf("xml", "Der Kontoauszug enthält mehrere Konten. Bitte je Konto einzeln einlesen")
		}
		out.IBAN = iban
		for _, e := range st.Entries {
			n++
			lines, err := e.lines()
			if err != nil {
				return nil, txn.FieldErrorf("xml", "Umsatz %d im Kontoauszug: Betrag, Währung, Richtung oder Datum ist ungültig", n)
			}
			if len(lines) == 0 {
				out.Skipped++
			}
			for _, l := range lines {
				// Gleiche Umsätze einer Datei unterscheidet nur ihre laufende Nummer;
				// dieselbe Datei ergibt beim zweiten Mal dieselben Schlüssel.
				seen[l.Key]++
				sum := sha256.Sum256([]byte(l.Key + "\x1f" + strconv.Itoa(seen[l.Key])))
				l.Key = hex.EncodeToString(sum[:])
				out.Lines = append(out.Lines, l)
			}
		}
	}
	return out, nil
}

var errEntry = errors.New("umsatz ungültig")

// lines liefert die Umsätze eines Eintrags. Eine Sammelbuchung wird zerlegt, wenn
// ihre Einzelbeträge die Summe ergeben; sonst bleibt sie ein Umsatz.
func (e camtEntry) lines() ([]statementLine, error) {
	if s := strings.TrimSpace(e.Status.Text) + strings.TrimSpace(e.Status.Code); s != "BOOK" {
		return nil, nil
	}
	total, ok := e.Amount.cents()
	booking, dated := e.Booking.parse()
	currency, side := strings.TrimSpace(e.Amount.Currency), strings.TrimSpace(e.Side)
	if !ok || !dated || !currencyCode.MatchString(currency) || (side != "CRDT" && side != "DBIT") {
		return nil, errEntry
	}
	if total == 0 {
		return nil, nil
	}
	base := statementLine{Booking: booking, Amount: total, Currency: currency}
	if v, ok := e.Value.parse(); ok {
		base.Value = &v
	}
	details := e.Details
	amounts := make([]int64, len(details))
	split := len(details) > 1
	var sum int64
	for i, d := range details {
		a := d.Amount
		if strings.TrimSpace(a.Value) == "" {
			a = d.TxAmount
		}
		v, ok := a.cents()
		if s := strings.TrimSpace(d.Side); !ok || v == 0 || strings.TrimSpace(a.Currency) != currency || (s != "" && s != side) {
			split = false
		}
		amounts[i] = v
		sum += v
	}
	if !split || sum != total {
		amounts = []int64{total}
		if len(details) != 1 {
			details = []camtDetails{{}} // Sammler ohne nutzbare Einzelbeträge
		}
	}
	out := make([]statementLine, 0, len(details))
	for i, d := range details {
		l := base
		l.Amount = amounts[i]
		party, iban := d.Debtor.name(), d.DebtorIBAN
		if side == "DBIT" {
			l.Amount = -l.Amount
			party, iban = d.Creditor.name(), d.CreditIBAN
		}
		purpose := strings.Join(append(append(append([]string{}, d.Text...), d.Reference...), d.Documents...), " ")
		if strings.TrimSpace(purpose) == "" {
			purpose = e.Info
		}
		l.Party, l.PartyIBAN, l.Purpose = clean(party, 140), clean(cleanIBAN(iban), 34), clean(purpose, 1000)
		if l.Reference = clean(d.EndToEnd, 100); l.Reference == "NOTPROVIDED" {
			l.Reference = ""
		}
		value := ""
		if l.Value != nil {
			value = txn.FormatDate(*l.Value)
		}
		l.Key = strings.Join([]string{txn.FormatDate(booking), value, strconv.FormatInt(l.Amount, 10), currency, l.Party, l.PartyIBAN,
			l.Purpose, l.Reference, clean(e.BankRef, 100), clean(d.BankRef, 100)}, "\x1f")
		out = append(out, l)
	}
	return out, nil
}
