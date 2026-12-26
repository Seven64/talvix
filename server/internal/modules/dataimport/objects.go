package dataimport

import (
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/flow"
	"github.com/talvix/server/internal/modules/logistics"
	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/modules/material"
	"github.com/talvix/server/internal/txn"
)

// record ist eine Zeile der Datei nach der Prüfung.
type record struct {
	line      int
	in        txn.Input
	key, text string // Nummer und Bezeichnung für das Protokoll
	unique    string // Personenkonto oder Barcode: je Mandant nur einmal, leer erlaubt
	exists    bool
	err       error
	warnings  []string // Marken
	write     func()   // merkt die Zeile für apply vor
}

func (r *record) warn(format string, args ...any) {
	r.warnings = append(r.warnings, txn.T(format, args...))
}

// object ist eine importierbare Datenart. fields sind Spalten samt Vorbelegung; required
// darin heißt: Die Spalte muss in der Datei stehen, wenn es keine Vorbelegung gibt.
type object struct {
	name, title, file string
	fields            func() []txn.Field
	example           map[string]string
	// prepare liefert die Prüfung je Zeile und das Schreiben aller vorgemerkten Zeilen.
	prepare func(c *txn.Ctx, date time.Time) (check func(list []*record) error, apply func() error)
}

const stockObject = "STOCK"

var objects = []*object{
	{name: "MATERIAL", title: txn.T("Materialien"), file: "vorlage-material.csv", fields: material.ImportFields,
		example: map[string]string{"number": "M-1000", "description": "Schraube M8", "type": "RAW", "material_group": "NORMTEILE", "base_unit": "ST",
			"price": "0,25", "currency": "EUR", "net_weight": "0,012", "weight_unit": "KG", "barcode": "4006381333931"},
		prepare: func(c *txn.Ctx, _ time.Time) (func([]*record) error, func() error) {
			var out []material.Import
			return func(list []*record) error {
					for _, r := range list {
						if r.err != nil {
							continue
						}
						var m material.Import
						if m, r.err = material.ReadImport(r.in); m.Number() != "" {
							r.key, r.text, r.unique = m.Number(), m.Description(), m.Barcode()
						}
						r.write = func() { out = append(out, m) }
					}
					if err := markExisting(c, list, `SELECT number FROM material WHERE tenant_id = $1 AND number = ANY($2)`); err != nil {
						return err
					}
					return checkUnique(c, list, `SELECT barcode FROM material WHERE tenant_id = $1 AND barcode = ANY($2)`, func(v string) error {
						return txn.Errorf("Barcode %s gehört schon zu einem anderen Material", v)
					})
				}, func() error {
					return material.InsertImport(c, out)
				}
		}},
	partnerObject("CUSTOMER", txn.T("Kunden"), "vorlage-kunden.csv", master.Customer),
	partnerObject("SUPPLIER", txn.T("Lieferanten"), "vorlage-lieferanten.csv", master.Supplier),
	{name: stockObject, title: txn.T("Anfangsbestände"), file: "vorlage-anfangsbestand.csv", fields: stockFields,
		example: map[string]string{"material": "M-1000", "quantity": "500", "unit": "ST", "value": "125,00", "currency": "EUR"},
		prepare: prepareStock},
}

func partnerObject(name, title, file, role string) *object {
	return &object{name: name, title: title, file: file, fields: master.ImportFields,
		example: map[string]string{"number": "10001", "name": "Muster GmbH", "street": "Musterweg 1", "postal_code": "12345", "city": "Musterstadt",
			"country": "DE", "email": "rechnung@example.com", "currency": "EUR", "net_days": "30", "discount_days": "10", "discount_rate": "2,00"},
		prepare: func(c *txn.Ctx, _ time.Time) (func([]*record) error, func() error) {
			var out []master.Import
			return func(list []*record) error {
					for _, r := range list {
						if r.err != nil {
							continue
						}
						var p master.Import
						p, r.err = master.ReadImport(role, r.in)
						r.key, r.text, r.unique = p.Number, p.Name(), p.Account()
						r.write = func() { out = append(out, p) }
					}
					if err := markExisting(c, list, `SELECT number FROM partner WHERE tenant_id = $1 AND number = ANY($2) AND role = $3`, role); err != nil {
						return err
					}
					return checkUnique(c, list, `SELECT datev_account FROM partner WHERE tenant_id = $1 AND datev_account = ANY($2)`, func(v string) error {
						return txn.Errorf("Personenkonto %s ist schon vergeben", v)
					})
				}, func() error {
					return master.InsertImport(c, role, out)
				}
		}}
}

// checkUnique meldet Werte, die schon vergeben sind oder in der Datei doppelt stehen.
// sql liefert die vergebenen Werte aus $2.
func checkUnique(c *txn.Ctx, list []*record, sql string, duplicate func(v string) error) error {
	values := []string{}
	for _, r := range list {
		if r.unique != "" {
			values = append(values, r.unique)
		}
	}
	if len(values) == 0 {
		return nil
	}
	rows, err := c.Tx.Query(c, sql, c.TenantID, values)
	if err != nil {
		return err
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	taken := map[string]bool{}
	for _, v := range found {
		taken[v] = true
	}
	for _, r := range list {
		if r.unique == "" || r.err != nil || r.exists {
			continue
		}
		if taken[r.unique] {
			r.err = duplicate(r.unique)
		}
		taken[r.unique] = true
	}
	return nil
}

func markExisting(c *txn.Ctx, list []*record, sql string, args ...any) error {
	keys := []string{}
	for _, r := range list {
		if r.key != "" {
			keys = append(keys, r.key)
		}
	}
	rows, err := c.Tx.Query(c, sql, append([]any{c.TenantID, keys}, args...)...)
	if err != nil {
		return err
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	known := map[string]bool{}
	for _, k := range found {
		known[k] = true
	}
	for _, r := range list {
		r.exists = known[r.key]
	}
	return nil
}

func stockFields() []txn.Field {
	return []txn.Field{
		{Name: "material", Label: "Materialnummer", Type: txn.Char, Length: 18, Required: true},
		{Name: "quantity", Label: "Menge", Type: txn.Dec, Length: 20, Decimals: 3, Required: true},
		{Name: "unit", Label: "Einheit", Type: txn.Char, Length: 10},
		{Name: "value", Label: "Wert", Type: txn.Dec, Length: 20, Decimals: 2, Required: true},
		{Name: "currency", Label: "Währung", Type: txn.Char, Length: 3, Value: "EUR"},
	}
}

// prepareStock bucht je Währung eine Bewegung gegen das Eröffnungskonto. Erlaubt ist das
// nur für Materialien ohne jede Warenbewegung: Danach gilt der laufende Bestand.
func prepareStock(c *txn.Ctx, date time.Time) (func([]*record) error, func() error) {
	movements, order := map[string]*logistics.Movement{}, []string{}
	check := func(list []*record) error {
		type info struct {
			ID                      uuid.UUID
			Number                  string
			Description             string
			Unit                    string
			Service, Blocked, Moved bool
		}
		numbers := []string{}
		for _, r := range list {
			if r.key = upper(r.in.Get("material")); r.key != "" {
				numbers = append(numbers, r.key)
			}
		}
		rows, err := c.Tx.Query(c, `SELECT m.id, m.number, m.description, m.base_unit, m.type = 'SERVICE', m.blocked,
				EXISTS (SELECT 1 FROM goods_movement_item i WHERE i.tenant_id = m.tenant_id AND i.material_id = m.id)
			FROM material m WHERE m.tenant_id = $1 AND m.number = ANY($2)`, c.TenantID, numbers)
		if err != nil {
			return err
		}
		found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[info])
		if err != nil {
			return err
		}
		known := map[string]info{}
		for _, m := range found {
			known[m.Number] = m
		}
		for _, r := range list {
			if r.err == nil {
				r.err = txn.Required("material", "Materialnummer", r.key)
			}
			m, ok := known[r.key]
			if r.text = m.Description; r.err != nil {
				continue
			}
			unit, currency := upper(r.in.Get("unit")), r.in.Get("currency")
			quantity, errQ := txn.ParseDecimal("Menge", r.in.Get("quantity"), 3)
			value, errV := txn.ParseDecimal("Wert", r.in.Get("value"), 2)
			switch {
			case !ok:
				r.err = txn.Errorf("Material %s ist nicht vorhanden", r.key)
			case m.Service:
				r.err = txn.Errorf("Material %s ist eine Dienstleistung und hat keinen Bestand", r.key)
			case unit != "" && unit != m.Unit:
				r.err = txn.Errorf("Material %s: Einheit %s weicht von der Basismengeneinheit %s ab. Mengen werden nicht umgerechnet", r.key, unit, m.Unit)
			case errQ != nil:
				r.err = errQ
			case errV != nil:
				r.err = errV
			case quantity == 0:
				r.err = txn.Errorf("Menge muss größer als 0 sein")
			default:
				r.err = txn.OneOf("currency", "Währung", currency, txn.Currencies)
			}
			if r.err != nil {
				continue
			}
			r.exists = m.Moved
			if value == 0 {
				r.warn("Der Bestand geht mit Wert 0 zu")
			}
			if m.Blocked {
				r.warn("Material %s ist gesperrt", r.key)
			}
			r.write = func() {
				if movements[currency] == nil {
					movements[currency] = &logistics.Movement{Kind: flow.StockOpening, Date: date, Currency: currency}
					order = append(order, currency)
				}
				movements[currency].Lines = append(movements[currency].Lines, logistics.MovementLine{Material: m.ID, Description: m.Description, Unit: m.Unit,
					Quantity: quantity, Value: value})
			}
		}
		return nil
	}
	return check, func() error {
		ids := []uuid.UUID{}
		for _, m := range movements {
			for _, l := range m.Lines {
				ids = append(ids, l.Material)
			}
		}
		// Erst sperren, dann noch einmal prüfen: Eine gleichzeitige Buchung ist jetzt sichtbar.
		if err := logistics.LockStock(c, ids, "EUR"); err != nil {
			return err
		}
		var moved bool
		if err := c.Tx.QueryRow(c, `SELECT EXISTS (SELECT 1 FROM goods_movement_item WHERE tenant_id = $1 AND material_id = ANY($2))`, c.TenantID, ids).Scan(&moved); err != nil {
			return err
		}
		if moved {
			return errChanged()
		}
		for _, currency := range order {
			if err := logistics.PostMovement(c, movements[currency]); err != nil {
				return err
			}
		}
		return nil
	}
}
