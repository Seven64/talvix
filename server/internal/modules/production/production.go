// Package production enthält Stücklisten (CS01, CS02, CS03), Fertigungsaufträge (CO01,
// CO02, CO03) und deren Rückmeldung (CO11N). Anwenderdoku: docs/LOGISTIK-ERWEITERT.md.
package production

import (
	"math/big"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/flow"
	"github.com/talvix/server/internal/txn"
)

const (
	maxHits     = 200
	maxItems    = 200 // Komponenten je Stückliste
	maxQuantity = 9_999_999_999_999
	blankRows   = 5
	endless     = "99991231"
)

// Register meldet die Transaktionen des Moduls an.
func Register(r *txn.Registry) {
	r.Program("CS01", func() txn.Program { return &bomProgram{code: "CS01", mode: create} })
	r.Program("CS02", func() txn.Program { return &bomProgram{code: "CS02", mode: change} })
	r.Program("CS03", func() txn.Program { return &bomProgram{code: "CS03", mode: display} })
	r.Program("CO01", func() txn.Program { return createOrder{} })
	r.Program("CO02", func() txn.Program { return &orderProgram{code: "CO02"} })
	r.Program("CO03", func() txn.Program { return &orderProgram{code: "CO03", display: true} })
	r.Program("CO11N", func() txn.Program { return &confirmProgram{} })
	flow.SetViewer(flow.ProductionOrder, func(c *txn.Ctx, number string) (*txn.Screen, error) {
		o, err := loadOrder(c, number, false)
		if err != nil {
			return nil, err
		}
		s, err := orderScreen(c, "CO03", o)
		if err != nil {
			return nil, err
		}
		return s.ReadOnly(), nil
	})
}

type mode int

const (
	create mode = iota
	change
	display
)

func today() time.Time {
	y, m, d := time.Now().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func qty(v int64) string { return txn.FormatDecimal(v, 3) }

func show(name, label, typ, value string) txn.Field {
	return txn.Field{Name: name, Label: label, Type: typ, ReadOnly: true, Value: value}
}

func charCol(field, header string, width int) txn.Column {
	return txn.Column{Field: field, Header: header, Type: txn.Char, Width: width}
}

func qtyCol(field, header string) txn.Column {
	return txn.Column{Field: field, Header: header, Type: txn.Dec, Width: 120, Align: "right", Decimals: 3}
}

func editQty(field, header string) txn.Column {
	c := qtyCol(field, header)
	c.Editable, c.Length = true, 20
	return c
}

func like(search string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search) + "%"
}

// textRows liest Zeilen, deren Spalten alle Text sind.
func textRows(rows pgx.Rows, err error, n int) ([][]string, error) {
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) ([]string, error) {
		cells, dest := make([]string, n), make([]any, n)
		for i := range cells {
			dest[i] = &cells[i]
		}
		return cells, r.Scan(dest...)
	})
	if out == nil {
		out = [][]string{}
	}
	return out, err
}

func limited(s *txn.Screen, t txn.Table) *txn.Screen {
	if len(t.Rows) > maxHits {
		t.Rows = t.Rows[:maxHits]
		s.Msg("I", "Nur die ersten %d Treffer werden gezeigt. Bitte Suche eingrenzen", maxHits)
	}
	return s.AddTable(t)
}

// ceilDiv rechnet a·b/d ohne Überlauf und rundet auf: Ein Bedarf darf nie zu klein sein.
func ceilDiv(a, b, d int64) (int64, error) {
	p := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	p.Add(p, big.NewInt(d-1)).Quo(p, big.NewInt(d))
	if p.Cmp(big.NewInt(maxQuantity)) > 0 {
		return 0, txn.Errorf("Bedarfsmenge ist zu groß")
	}
	return p.Int64(), nil
}

// requirement ist der Bedarf einer Komponente mit Ausschusszuschlag (Hundertstel Prozent).
func requirement(perBase, base, quantity, scrap int64) (int64, error) {
	p := new(big.Int).Mul(big.NewInt(perBase), big.NewInt(quantity))
	p.Mul(p, big.NewInt(10000+scrap))
	d := new(big.Int).Mul(big.NewInt(base), big.NewInt(10000))
	p.Add(p, d).Sub(p, big.NewInt(1)).Quo(p, d)
	if p.Cmp(big.NewInt(maxQuantity)) > 0 {
		return 0, txn.Errorf("Bedarfsmenge ist zu groß")
	}
	return p.Int64(), nil
}
