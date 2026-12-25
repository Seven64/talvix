package master

import (
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/txn"
)

const maxPartners = 200

var (
	roles   = []txn.Option{{Value: Customer, Text: txn.T("Kunde")}, {Value: Supplier, Text: txn.T("Lieferant")}}
	yesNo   = []txn.Option{{Value: "N", Text: txn.T("Nein")}, {Value: "J", Text: txn.T("Ja")}}
	okQuery = "EXECUTE"
)

// partnerRecord ist der geladene Stand eines Partners.
type partnerRecord struct {
	partnerData
	ID      uuid.UUID
	Role    string
	Number  string
	Blocked bool
	Version int
	Changed string
}

func (r partnerRecord) snapshot() map[string]any {
	s := r.partnerData.snapshot()
	s["blocked"] = r.Blocked
	return s
}

// partners ist BP: Kunden und Lieferanten anzeigen, ändern und sperren.
type partners struct {
	role, search string
	open         *partnerRecord
}

func (p *partners) Start(c *txn.Ctx) (*txn.Screen, error) {
	p.role = Customer
	return p.list(c, p.role, "")
}

func (p *partners) list(c *txn.Ctx, role, search string) (*txn.Screen, error) {
	pattern := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search) + "%"
	rows, err := c.Tx.Query(c, `SELECT number, name, city, currency, net_days::text, blocked FROM partner
		WHERE tenant_id = $1 AND role = $2 AND (number ILIKE $3 OR name ILIKE $3 OR city ILIKE $3) ORDER BY number LIMIT $4`,
		c.TenantID, role, pattern, maxPartners+1)
	if err != nil {
		return nil, err
	}
	t := txn.Table{Name: "partners", Title: "Geschäftspartner", Pickable: true, Rows: [][]string{}, Columns: []txn.Column{
		{Field: "number", Header: "Nummer", Type: txn.Char, Width: 110}, {Field: "name", Header: "Name", Type: txn.Char, Width: 260},
		{Field: "city", Header: "Ort", Type: txn.Char, Width: 160}, {Field: "currency", Header: "Währung", Type: txn.Char, Width: 80},
		{Field: "net_days", Header: "Zahlungsziel (Tage)", Type: txn.Char, Width: 150, Align: "right"},
		{Field: "blocked", Header: "Gesperrt", Type: txn.Char, Width: 100},
	}}
	var number, name, city, currency, days string
	var blocked bool
	if _, err = pgx.ForEachRow(rows, []any{&number, &name, &city, &currency, &days, &blocked}, func() error {
		state := ""
		if blocked {
			state = txn.T("Ja")
		}
		t.Rows = append(t.Rows, []string{number, name, city, currency, days, state})
		return nil
	}); err != nil {
		return nil, err
	}
	s := txn.NewScreen("BP.1", "Geschäftspartner pflegen").Add(
		txn.Field{Name: "role", Label: "Rolle", Type: txn.Select, Options: roles, Required: true, Value: role},
		txn.Field{Name: "search", Label: "Suche", Type: txn.Char, Length: 80, Value: search},
	).Fn(okQuery, "Ausführen", "▶", "recommended")
	if len(t.Rows) > maxPartners {
		t.Rows = t.Rows[:maxPartners]
		s.Msg("I", "Es werden höchstens %d Partner gezeigt. Bitte Suche eingrenzen", maxPartners)
	}
	if len(t.Rows) == 0 {
		s.Msg("I", "Keine Partner gefunden")
	}
	return s.AddTable(t), nil
}

func (p *partners) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if p.open == nil {
		if in.OK == txn.OKPick {
			r, err := loadPartner(c, p.role, in.PickRow["number"])
			if err != nil {
				return nil, err
			}
			p.open = r
			return partnerScreen(r), nil
		}
		role, search := in.Get("role"), in.Get("search")
		if err := txn.OneOf("role", "Rolle", role, roles); err != nil {
			return nil, err
		}
		s, err := p.list(c, role, search)
		if err == nil {
			p.role, p.search = role, search
		}
		return s, err
	}
	if in.OK == txn.OKBack {
		s, err := p.list(c, p.role, p.search)
		if err == nil {
			p.open = nil
		}
		return s, err
	}
	d, err := readPartner(in)
	if err != nil {
		return nil, err
	}
	if err := txn.OneOf("blocked", "Gesperrt", in.Get("blocked"), yesNo); err != nil {
		return nil, err
	}
	if d.Account != "" && d.Account != p.open.Account {
		if err := checkAccount(c, p.open.Role, d.Account, p.open.ID); err != nil {
			return nil, err
		}
	}
	next := *p.open
	next.partnerData, next.Blocked = d, in.Get("blocked") == "J"
	if in.OK != txn.OKSave {
		return partnerScreen(&next).Msg("I", "Änderungen sind noch nicht gesichert"), nil
	}
	if d.Account == "" {
		if d.Account, err = nextAccount(c, next.Role); err != nil {
			return nil, err
		}
		next.Account = d.Account
	}
	tag, err := c.Tx.Exec(c, `UPDATE partner SET name = $4, street = $5, postal_code = $6, city = $7, country = $8, email = $9, currency = $10,
			net_days = $11, discount_days = $12, discount_rate = $13::text::numeric, blocked = $14, version = version + 1, changed_at = now(), changed_by = $15,
			vat_id = $16, tax_number = $17, buyer_reference = $18, electronic_address = $19, datev_account = $20
		WHERE tenant_id = $1 AND id = $2 AND version = $3`, c.TenantID, next.ID, next.Version, d.Name, d.Street, d.PostalCode, d.City, d.Country,
		d.Email, d.Currency, d.NetDays, d.DiscountDays, txn.SQLDecimal(d.DiscountRate, 2), next.Blocked, c.UserID.String(),
		d.VATID, d.TaxNumber, d.BuyerReference, d.Address, d.Account)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, txn.Errorf("%s %s wurde inzwischen geändert. Bitte zurückgehen und neu öffnen", roleText(next.Role), next.Number)
	}
	if err := c.Audit("update", "partner", next.Number, p.open.snapshot(), next.snapshot()); err != nil {
		return nil, err
	}
	r, err := loadPartner(c, next.Role, next.Number)
	if err != nil {
		return nil, err
	}
	p.open = r
	return partnerScreen(r).Msg("S", "%s %s gesichert", roleText(r.Role), r.Number), nil
}

func loadPartner(c *txn.Ctx, role, number string) (*partnerRecord, error) {
	r := &partnerRecord{Role: role, Number: number}
	err := c.Tx.QueryRow(c, `SELECT p.id, p.name, p.street, p.postal_code, p.city, p.country, p.email, p.currency, p.net_days, p.discount_days,
			(p.discount_rate*100)::bigint, p.blocked, p.version, to_char(p.changed_at, 'DD.MM.YYYY HH24:MI') || coalesce(' ' || u.username, ''),
			p.vat_id, p.tax_number, p.buyer_reference, p.electronic_address, p.datev_account
		FROM partner p LEFT JOIN user_account u ON u.tenant_id = p.tenant_id AND u.id::text = p.changed_by
		WHERE p.tenant_id = $1 AND p.role = $2 AND p.number = $3`, c.TenantID, role, number).
		Scan(&r.ID, &r.Name, &r.Street, &r.PostalCode, &r.City, &r.Country, &r.Email, &r.Currency, &r.NetDays, &r.DiscountDays,
			&r.DiscountRate, &r.Blocked, &r.Version, &r.Changed, &r.VATID, &r.TaxNumber, &r.BuyerReference, &r.Address, &r.Account)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, txn.Errorf("%s %s ist nicht vorhanden", roleText(role), number)
	}
	return r, err
}

func partnerScreen(r *partnerRecord) *txn.Screen {
	blocked := "N"
	if r.Blocked {
		blocked = "J"
	}
	return txn.NewScreen("BP.2", txn.T("%s %s", roleText(r.Role), r.Number)).WithBack().
		Add(partnerFields(r.partnerData)...).
		Add(txn.Field{Name: "blocked", Label: "Gesperrt", Type: txn.Select, Options: yesNo, Required: true, Value: blocked},
			txn.Field{Name: "changed", Label: "Zuletzt geändert", Type: txn.Char, ReadOnly: true, Value: r.Changed}).
		Fn(txn.OKSave, "Sichern", "💾", "recommended")
}
