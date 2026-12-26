package material

import (
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/txn"
)

// Import ist ein geprüftes Material aus einer Datei.
type Import struct{ d data }

func (m Import) Number() string      { return m.d.Number }
func (m Import) Description() string { return m.d.Description }
func (m Import) Barcode() string     { return m.d.Barcode }

// ImportFields sind die Felder der Anlagemaske mit deren Vorbelegung.
func ImportFields() []txn.Field {
	fields := form("", "", data{Unit: "ST", Currency: "EUR", WeightUnit: "KG"}).Fields
	fields[0].Required = true // ohne Nummer ließe sich nicht erkennen, was schon vorhanden ist
	return fields
}

// ReadImport prüft die Werte wie MM01.
func ReadImport(in txn.Input) (Import, error) {
	number := strings.ToUpper(in.Get("number"))
	if err := txn.Required("number", "Materialnummer", number); err != nil {
		return Import{}, err
	}
	if err := checkNumber(number); err != nil {
		return Import{}, err
	}
	d, err := parse(in)
	d.Number = number
	return Import{d}, err
}

func checkNumber(number string) error {
	if number != "" && !numberPattern.MatchString(number) {
		return txn.FieldErrorf("number", "Materialnummer: höchstens 18 Zeichen, erlaubt sind A-Z, 0-9 und - _ . /")
	}
	return nil
}

const insertSQL = `INSERT INTO material (tenant_id, number, description, type, material_group, base_unit, price, currency,
		net_weight, weight_unit, note, created_by, changed_by, barcode)
	VALUES ($1,$2,$3,$4,$5,$6,$7::text::numeric,$8,$9::text::numeric,$10,$11,$12,$12,$13) ON CONFLICT (tenant_id, number) DO NOTHING`

func (d data) insertArgs(c *txn.Ctx) []any {
	return []any{c.TenantID, d.Number, d.Description, d.Type, d.Group, d.Unit, txn.SQLDecimal(d.Price, 2), d.Currency,
		txn.SQLDecimal(d.Weight, 3), d.WeightUnit, d.Note, c.UserID.String(), d.Barcode}
}

// InsertImport legt alle Materialien an oder keines.
func InsertImport(c *txn.Ctx, list []Import) error {
	b, audits, saved := &pgx.Batch{}, make([]txn.AuditEntry, len(list)), make([]data, len(list))
	for i, m := range list {
		b.Queue(insertSQL, m.d.insertArgs(c)...)
		audits[i] = txn.AuditEntry{Action: "create", Type: "material", ID: m.d.Number, New: m.d.audit()}
		saved[i] = m.d
	}
	r := c.Tx.SendBatch(c, b)
	for _, m := range list {
		tag, err := r.Exec()
		if err == nil && tag.RowsAffected() == 0 {
			err = txn.Errorf("Material %s ist bereits vorhanden", m.d.Number)
		}
		if err != nil {
			r.Close()
			return err
		}
	}
	if err := r.Close(); err != nil {
		return err
	}
	if err := checkBarcodes(c, saved...); err != nil {
		return err
	}
	return c.AuditAll(audits)
}
