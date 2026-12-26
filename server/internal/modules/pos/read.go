package pos

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/talvix/server/internal/modules/dataimport"
	"github.com/talvix/server/internal/txn"
)

const maxReceipts = 500 // je Datei

// Spalten der Datei. Jede Zeile ist eine Position; Zeilen mit gleicher Kasse und gleichem Bon gehören zusammen.
var columns = []string{"Kasse", "Bon", "Datum", "Code", "Bezeichnung", "Menge", "Brutto", "Steuersatz", "Zahlart"}

const template = "\uFEFFKasse;Bon;Datum;Code;Bezeichnung;Menge;Brutto;Steuersatz;Zahlart\r\n" +
	"KASSE1;4711;24.12.2026;4006381333931;Textmarker;2;5,00;19;BAR\r\n" +
	"KASSE1;4711;24.12.2026;;Tragetasche;1;0,50;19;BAR\r\n" +
	"KASSE1;4712;24.12.2026;1000001;Rückgabe;-1;-9,98;19;KARTE\r\n"

func signed(label, s string, scale int) (int64, error) {
	s, negative := strings.CutPrefix(strings.TrimSpace(s), "-")
	if s == "" {
		return 0, txn.Errorf("%s ist Pflicht", txn.Label(label))
	}
	v, err := txn.ParseDecimal(label, s, scale)
	if negative {
		v = -v
	}
	return v, err
}

// readDate nimmt auch die fortlaufende Tageszahl, als die Excel ein Datum speichert.
func readDate(s string) (time.Time, error) {
	if n, err := strconv.Atoi(s); err == nil && n > 20000 && n < 90000 {
		return time.Date(1899, 12, 30+n, 0, 0, 0, 0, time.UTC), nil
	}
	return txn.ParseDate("Datum", s)
}

// readFile liest CSV oder XLSX. Ein Fehler in einer Zeile weist die ganze Datei ab.
func readFile(content []byte) ([]Sale, error) {
	rows, err := dataimport.Read(content)
	if err != nil {
		return nil, err
	}
	if len(rows) < 2 {
		return nil, txn.Errorf("Die Datei enthält keine Umsätze")
	}
	index := make([]int, len(columns))
	for i, name := range columns {
		index[i] = slices.IndexFunc(rows[0].Cells, func(s string) bool { return strings.EqualFold(s, name) })
		if index[i] < 0 && name != "Code" && name != "Bezeichnung" {
			return nil, txn.Errorf("Die Spalte %s fehlt. Bitte die Vorlage verwenden", name)
		}
	}
	var out []Sale
	known := map[string]int{}
	for _, r := range rows[1:] {
		cell := func(i int) string {
			if index[i] < 0 || index[i] >= len(r.Cells) {
				return ""
			}
			return r.Cells[index[i]]
		}
		if err := addRow(&out, known, cell); err != nil {
			var user *txn.UserError
			if errors.As(err, &user) {
				return nil, txn.Errorf("Zeile %d: %s", r.Line, err)
			}
			return nil, err
		}
	}
	if len(out) > maxReceipts {
		return nil, txn.Errorf("Höchstens %d Bons je Datei. Bitte aufteilen", maxReceipts)
	}
	for i := range out {
		if err := out[i].check(); err != nil {
			return nil, txn.Errorf("Bon %s: %s", out[i].Receipt, err)
		}
	}
	return out, nil
}

func addRow(out *[]Sale, known map[string]int, cell func(int) string) error {
	register, receipt := cell(0), cell(1)
	for i, v := range []string{register, receipt} {
		if v == "" {
			return txn.Errorf("%s ist Pflicht", txn.Label(columns[i]))
		}
	}
	date, err := readDate(cell(2))
	if err != nil {
		return err
	}
	l := Line{Code: cell(3), Description: cell(4)}
	if l.Quantity, err = signed("Menge", cell(5), 3); err != nil {
		return err
	}
	if l.Gross, err = signed("Brutto", cell(6), 2); err != nil {
		return err
	}
	if l.TaxRate, err = signed("Steuersatz", strings.TrimSpace(strings.TrimSuffix(cell(7), "%")), 2); err != nil {
		return err
	}
	k := register + "\x00" + receipt
	i, ok := known[k]
	if !ok {
		i, known[k] = len(*out), len(*out)
		*out = append(*out, Sale{Register: register, Receipt: receipt, Date: date})
	}
	s := &(*out)[i]
	if !s.Date.Equal(date) {
		return txn.Errorf("Bon %s hat verschiedene Daten", receipt)
	}
	switch strings.ToUpper(cell(8)) {
	case "BAR", "CASH":
		s.Cash += l.Gross
	case "KARTE", "CARD":
		s.Card += l.Gross
	default:
		return txn.Errorf("Zahlart muss BAR oder KARTE sein")
	}
	s.Lines = append(s.Lines, l)
	return nil
}
