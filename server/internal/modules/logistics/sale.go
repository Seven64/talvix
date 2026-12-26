package logistics

import (
	"time"

	"github.com/google/uuid"

	"github.com/talvix/server/internal/modules/flow"
	"github.com/talvix/server/internal/txn"
)

// SaleLine ist Ware eines Kassenumsatzes; Quantity ist immer positiv.
type SaleLine struct {
	Number   string // Materialnummer
	Quantity int64
}

// PostSale bucht die Ware eines Kassenumsatzes gegen den Wareneinsatz: zurückgegebene
// zum gleitenden Durchschnitt zu, danach verkaufte ab. Dienstleistungen haben keinen
// Bestand und entfallen. issue und back sind nil, wenn es nichts zu buchen gab.
func PostSale(c *txn.Ctx, date time.Time, reference, note string, sold, returned []SaleLine) (issue, back *Movement, err error) {
	var numbers []string
	for _, l := range append(append([]SaleLine{}, sold...), returned...) {
		numbers = append(numbers, l.Number)
	}
	known, err := freeMaterials(c, numbers)
	if err != nil {
		return nil, nil, err
	}
	var ids []uuid.UUID
	for _, m := range known {
		ids = append(ids, m.ID)
	}
	// Erst sperren, dann bewerten: Der Durchschnitt darf sich bis zur Buchung nicht ändern.
	if err := LockStock(c, ids, "EUR"); err != nil {
		return nil, nil, err
	}
	if known, err = freeMaterials(c, numbers); err != nil {
		return nil, nil, err
	}
	move := func(kind flow.Kind, lines []SaleLine) (*Movement, error) {
		m := &Movement{Kind: kind, Date: date, Reference: reference, Note: note}
		for _, l := range lines {
			f, ok := known[l.Number]
			if !ok {
				return nil, txn.Errorf("Material %s ist nicht vorhanden", l.Number)
			}
			if f.Service {
				continue
			}
			line := freeLine{freeMaterial: f, count: l.Quantity}
			if kind == flow.POSReturn {
				if err := line.evaluate(); err != nil {
					return nil, err
				}
				if m.Currency != "" && m.Currency != f.valuation() {
					return nil, txn.Errorf("Die Materialien werden in verschiedenen Währungen bewertet (%s, %s). Bitte getrennt buchen", m.Currency, f.valuation())
				}
				m.Currency = f.valuation()
			}
			m.Lines = append(m.Lines, MovementLine{Material: f.ID, Description: f.Description, Unit: f.Unit, Quantity: l.Quantity, Value: line.value})
		}
		if len(m.Lines) == 0 {
			return nil, nil
		}
		return m, PostMovement(c, m)
	}
	if back, err = move(flow.POSReturn, returned); err != nil {
		return nil, nil, err
	}
	issue, err = move(flow.POSSale, sold)
	return issue, back, err
}
