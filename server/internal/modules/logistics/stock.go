package logistics

import (
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/txn"
)

// stockRow ist der gesperrte Bestand eines Materials während einer Buchung.
type stockRow struct {
	ID       uuid.UUID
	Material string
	Unit     string
	Service  bool // Dienstleistung: keine Lagerführung
	Quantity int64
	Value    int64 // Cent
	Currency string
}

// lockStock sperrt Materialien und Bestände in der Reihenfolge der Material-ID;
// alle Buchungen nutzen dieselbe Reihenfolge und blockieren sich nicht gegenseitig.
func lockStock(c *txn.Ctx, ids []uuid.UUID, currency string) (map[uuid.UUID]*stockRow, error) {
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	ids = slices.Compact(ids)
	out := map[uuid.UUID]*stockRow{}
	// Teilsperre: verhindert, dass MM02 währenddessen Einheit oder Materialart ändert.
	rows, err := c.Tx.Query(c, `SELECT id, number, base_unit, type = 'SERVICE' FROM material
		WHERE tenant_id = $1 AND id = ANY($2) ORDER BY id FOR SHARE`, c.TenantID, ids)
	if err != nil {
		return nil, err
	}
	var managed []uuid.UUID
	var r stockRow
	if _, err = pgx.ForEachRow(rows, []any{&r.ID, &r.Material, &r.Unit, &r.Service}, func() error {
		row := r
		row.Currency = currency
		out[r.ID] = &row
		if !r.Service {
			managed = append(managed, r.ID)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if _, err = c.Tx.Exec(c, `INSERT INTO stock (tenant_id, material_id, currency)
		SELECT $1, id, $3 FROM unnest($2::uuid[]) WITH ORDINALITY AS t(id, n) ORDER BY n ON CONFLICT DO NOTHING`, c.TenantID, managed, currency); err != nil {
		return nil, err
	}
	rows, err = c.Tx.Query(c, `SELECT material_id, (quantity*1000)::bigint, (value*100)::bigint, currency FROM stock
		WHERE tenant_id = $1 AND material_id = ANY($2) ORDER BY material_id FOR UPDATE`, c.TenantID, managed)
	if err != nil {
		return nil, err
	}
	_, err = pgx.ForEachRow(rows, []any{&r.ID, &r.Quantity, &r.Value, &r.Currency}, func() error {
		s := out[r.ID]
		s.Quantity, s.Value, s.Currency = r.Quantity, r.Value, r.Currency
		return nil
	})
	return out, err
}

func (s *stockRow) checkUnit(unit string) error {
	if unit != s.Unit {
		return txn.Errorf("Material %s: Einheit %s weicht von der Basismengeneinheit %s ab. Mengen werden nicht umgerechnet", s.Material, unit, s.Unit)
	}
	return nil
}

// add bucht Menge und Wert zu. Die Bewertungswährung ist die des ersten Zugangs;
// sie darf nur bei leerem Bestand wechseln.
func (s *stockRow) add(quantity, value int64, currency string) error {
	if s.Quantity == 0 {
		s.Currency = currency
	}
	if s.Currency != currency {
		return txn.Errorf("Material %s wird in %s bewertet, der Vorgang ist in %s. Eine Währungsumrechnung gibt es nicht", s.Material, s.Currency, currency)
	}
	if s.Quantity+quantity > maxQuantity || s.Value+value > maxAmount {
		return txn.Errorf("Material %s: Bestand oder Bestandswert wird zu groß", s.Material)
	}
	s.Quantity, s.Value = s.Quantity+quantity, s.Value+value
	return nil
}

func (s *stockRow) checkFree(quantity int64) error {
	if quantity > s.Quantity {
		return txn.Errorf("Material %s: Bestand reicht nicht, frei sind %s %s, benötigt werden %s", s.Material, qty(s.Quantity), s.Unit, qty(quantity))
	}
	return nil
}

// remove bucht zum gleitenden Durchschnitt ab und liefert den Wert. Der letzte
// Abgang nimmt den ganzen Restwert mit, damit kein Rundungsrest ohne Menge bleibt.
func (s *stockRow) remove(quantity int64) (int64, error) {
	if err := s.checkFree(quantity); err != nil {
		return 0, err
	}
	value := share(s.Value, quantity, s.Quantity)
	s.Quantity, s.Value = s.Quantity-quantity, s.Value-value
	return value, nil
}

// undoReceipt nimmt einen Zugang zu seinem ursprünglichen Wert zurück. Passt dieser
// nicht mehr zum Bestand, gilt der gleitende Durchschnitt.
func (s *stockRow) undoReceipt(quantity, value int64) (int64, error) {
	if quantity >= s.Quantity || value > s.Value {
		return s.remove(quantity)
	}
	s.Quantity, s.Value = s.Quantity-quantity, s.Value-value
	return value, nil
}

// undo ist undoReceipt mit Prüfung der Bewertungswährung.
func (s *stockRow) undo(quantity, value int64, currency string) (int64, error) {
	if s.Quantity > 0 && s.Currency != currency {
		return 0, txn.Errorf("Material %s wird inzwischen in %s bewertet; der Beleg ist in %s", s.Material, s.Currency, currency)
	}
	return s.undoReceipt(quantity, value)
}

func saveStock(c *txn.Ctx, stocks map[uuid.UUID]*stockRow) error {
	b := &pgx.Batch{}
	for _, s := range stocks {
		if !s.Service {
			b.Queue(`UPDATE stock SET quantity = $3::text::numeric, value = $4::text::numeric, currency = $5 WHERE tenant_id = $1 AND material_id = $2`,
				c.TenantID, s.ID, txn.SQLDecimal(s.Quantity, 3), txn.SQLDecimal(s.Value, 2), s.Currency)
		}
	}
	return c.Tx.SendBatch(c, b).Close()
}
