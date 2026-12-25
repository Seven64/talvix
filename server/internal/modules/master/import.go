package master

import (
	"regexp"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/txn"
)

// Import ist ein geprüfter Partner aus einer Datei.
type Import struct {
	Role, Number string
	d            partnerData
}

func (p Import) Name() string { return p.d.Name }

// Account ist das Personenkonto aus der Datei, leer = automatisch.
func (p Import) Account() string { return p.d.Account }

var importNumber = regexp.MustCompile(`^[A-Z0-9._/-]{1,20}$`)

// ImportFields sind die Partnernummer und die Felder der Pflegemaske mit deren Vorbelegung.
func ImportFields() []txn.Field {
	return append([]txn.Field{{Name: "number", Label: "Nummer", Type: txn.Char, Length: 20, Required: true}},
		partnerFields(partnerData{Country: "DE", Currency: "EUR"})...)
}

// ReadImport prüft die Werte wie BP. Anders als dort kommt die Nummer aus der Datei.
func ReadImport(role string, in txn.Input) (Import, error) {
	p := Import{Role: role, Number: in.Get("number")}
	if err := txn.Required("number", "Nummer", p.Number); err != nil {
		return p, err
	}
	if !importNumber.MatchString(p.Number) {
		return p, txn.FieldErrorf("number", "Nummer: höchstens 20 Zeichen, erlaubt sind A-Z, 0-9 und - _ . /")
	}
	var err error
	if p.d, err = readPartner(in); err == nil && p.d.Account != "" {
		err = accountsOf(role).check(p.d.Account)
	}
	return p, err
}

// InsertImport legt alle Partner an oder keinen und hebt den Nummernkreis über die
// übernommenen Nummern: Neue Partner bekommen sonst eine schon vergebene.
func InsertImport(c *txn.Ctx, role string, list []Import) error {
	first := int64(100001)
	if role == Customer {
		first = 200001
	}
	highest, open, given := first-1, 0, map[string]bool{}
	for _, p := range list {
		if p.d.Account == "" {
			open++
		} else {
			given[p.d.Account] = true
		}
	}
	accounts, err := nextAccounts(c, role, open, given)
	if err != nil {
		return err
	}
	b, audits := &pgx.Batch{}, make([]txn.AuditEntry, len(list))
	for i, p := range list {
		d := p.d
		if d.Account == "" {
			d.Account, accounts = accounts[0], accounts[1:]
		}
		b.Queue(`INSERT INTO partner (tenant_id, role, number, name, street, postal_code, city, country, email, currency,
				net_days, discount_days, discount_rate, created_by, changed_by, vat_id, tax_number, buyer_reference, electronic_address, datev_account)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::text::numeric,$14,$14,$15,$16,$17,$18,$19) ON CONFLICT DO NOTHING`, c.TenantID, role, p.Number, d.Name, d.Street,
			d.PostalCode, d.City, d.Country, d.Email, d.Currency, d.NetDays, d.DiscountDays, txn.SQLDecimal(d.DiscountRate, 2), c.UserID.String(),
			d.VATID, d.TaxNumber, d.BuyerReference, d.Address, d.Account)
		// Nummern ab zehn Stellen erreicht der Nummernkreis nie.
		if n, err := strconv.ParseInt(p.Number, 10, 64); err == nil && len(p.Number) < 10 && p.Number[0] != '0' {
			highest = max(highest, n)
		}
		after := d.snapshot()
		after["role"] = role
		audits[i] = txn.AuditEntry{Action: "create", Type: "partner", ID: p.Number, New: after}
	}
	if highest >= first {
		b.Queue(`INSERT INTO number_range (tenant_id, obj_name, current_nr) VALUES ($1,$2,$3)
			ON CONFLICT (tenant_id, obj_name) DO UPDATE SET current_nr = greatest(number_range.current_nr, EXCLUDED.current_nr)`, c.TenantID, "PARTNER_"+role, highest)
	}
	r := c.Tx.SendBatch(c, b)
	for _, p := range list {
		tag, err := r.Exec()
		if err == nil && tag.RowsAffected() == 0 {
			err = txn.Errorf("%s %s oder das angegebene Personenkonto ist bereits vorhanden", roleText(role), p.Number)
		}
		if err != nil {
			r.Close()
			return err
		}
	}
	if err := r.Close(); err != nil {
		return err
	}
	return c.AuditAll(audits)
}
