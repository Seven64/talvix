package datev

import (
	"math/big"
	"time"
)

// Line ist eine Belegposition: Amount in Cent, Soll positiv.
type Line struct {
	Account   string // DATEV-Konto, Sach- oder Personenkonto
	Amount    int64
	Text      string
	Reference string // Belegfeld 1, leer = das des Belegs
}

// TaxPart ist ein versteuerter Teil des Belegs: Entgelt auf Base und Steuer auf Tax
// gegen Partner. Beträge wie Line, also bei Erlösen negativ.
type TaxPart struct {
	Partner, Base, Tax    string // Konten
	BaseAmount, TaxAmount int64
	Rate                  int64 // Hundertstel Prozent
	Key                   string
	Text, Reference       string
}

// Document ist ein ausgeglichener Beleg.
type Document struct {
	Number             string
	Date, DocumentDate time.Time
	Reference, Text    string
	Lines              []Line
	Taxes              []TaxPart
}

// Result ist die Umsetzung eines Belegs.
type Result struct {
	Rows []Row
	// Direct zählt Steuerbeträge, die ohne Schlüssel auf das Steuerkonto gebucht werden,
	// weil DATEV sie aus dem Bruttobetrag nicht centgenau errechnen würde.
	Direct int
	// Neutral zählt Beträge, die sich auf demselben DATEV-Konto aufheben und deshalb entfallen.
	Neutral int
}

// Included ist die Steuer, die DATEV aus einem Bruttobetrag herausrechnet.
func Included(gross, rate int64) int64 {
	sign := int64(1)
	if gross < 0 {
		sign, gross = -1, -gross
	}
	p := new(big.Int).Mul(big.NewInt(gross), big.NewInt(rate))
	d := big.NewInt(10000 + rate)
	p.Lsh(p, 1).Add(p, d).Quo(p, d.Lsh(d, 1))
	return sign * p.Int64()
}

type key struct{ account, reference string }

// Convert zerlegt den Beleg in Zeilen Konto an Gegenkonto. Steuerteile werden zu einer
// Bruttozeile mit Schlüssel, wenn die Rückrechnung centgenau aufgeht; der Rest wird
// paarweise Soll gegen Haben gestellt. Die Kontensalden bleiben dabei immer gleich.
func Convert(d Document) (out Result) {
	ref := func(s string) string {
		if s == "" {
			return d.Reference
		}
		return s
	}
	row := func(amount int64, account, contra, k, text, reference string) {
		out.Rows = append(out.Rows, Row{Amount: amount, Account: account, Contra: contra, Key: k, Date: d.Date, Reference: ref(reference), Text: text,
			Document: d.Number, DocumentDate: d.DocumentDate})
	}
	lines := append([]Line{}, d.Lines...)
	touched, partners := map[string]bool{}, map[string]bool{}
	for _, t := range d.Taxes {
		gross := t.BaseAmount + t.TaxAmount
		if gross == 0 {
			continue
		}
		if t.Key == "" && t.TaxAmount != 0 || Included(gross, t.Rate) != t.TaxAmount {
			out.Direct++
			continue
		}
		partners[t.Partner] = true
		row(-gross, t.Partner, t.Base, t.Key, t.Text, t.Reference)
		for _, l := range []Line{{t.Partner, gross, t.Text, t.Reference}, {t.Base, -t.BaseAmount, t.Text, t.Reference}, {t.Tax, -t.TaxAmount, t.Text, t.Reference}} {
			lines = append(lines, l)
			touched[l.Account] = true
		}
	}
	// Nur Konten der Steuerteile werden verdichtet, alle übrigen Positionen bleiben einzeln.
	var debit, credit []Line
	sums, first := map[key]int64{}, map[key]Line{}
	var order []key
	add := func(l Line) {
		switch {
		case l.Amount > 0:
			debit = append(debit, l)
		case l.Amount < 0:
			l.Amount = -l.Amount
			credit = append(credit, l)
		}
	}
	for _, l := range lines {
		if !touched[l.Account] {
			add(l)
			continue
		}
		k := key{account: l.Account}
		if partners[l.Account] { // offene Posten bleiben je Rechnung getrennt
			k.reference = ref(l.Reference)
		}
		if _, known := first[k]; !known {
			first[k] = l
			order = append(order, k)
		}
		sums[k] += l.Amount
	}
	for _, k := range order {
		l := first[k]
		l.Amount = sums[k]
		add(l)
	}

	for i := 0; i < len(debit); {
		s := &debit[i]
		j := -1
		for n := range credit { // nie dasselbe Konto auf beiden Seiten
			if credit[n].Amount > 0 && credit[n].Account != s.Account {
				j = n
				break
			}
		}
		if j < 0 {
			i++
			continue
		}
		h := &credit[j]
		amount := min(s.Amount, h.Amount)
		text, reference := s.Text, s.Reference
		if text == "" {
			text = h.Text
		}
		if text == "" {
			text = d.Text
		}
		if reference == "" {
			reference = h.Reference
		}
		row(amount, s.Account, h.Account, "", text, reference)
		s.Amount -= amount
		h.Amount -= amount
		if s.Amount == 0 {
			i++
		}
	}
	for _, s := range debit { // was bleibt, steht auf beiden Seiten desselben Kontos
		if s.Amount > 0 {
			out.Neutral++
		}
	}
	return out
}

// Balances rechnet die Kontensalden (Soll positiv) aus Buchungszeilen zurück. rate und
// tax liefern Satz und Steuerkonto zu einem Schlüssel. Für die Summenprobe.
func Balances(rows []Row, rate func(key string) int64, tax func(key string) string) map[string]int64 {
	out := map[string]int64{}
	for _, r := range rows {
		out[r.Account] += r.Amount
		net := r.Amount
		if r.Key != "" {
			t := Included(r.Amount, rate(r.Key))
			out[tax(r.Key)] -= t
			net -= t
		}
		out[r.Contra] -= net
	}
	for k, v := range out {
		if v == 0 {
			delete(out, k)
		}
	}
	return out
}
