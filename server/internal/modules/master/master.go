// Package master enthält gemeinsam genutzte Stammdaten: Geschäftspartner
// (Lieferanten, Kunden) samt Anlagemaske sowie das Nachschlagen von Materialien.
package master

import (
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/txn"
)

const (
	Supplier = "SUPPLIER"
	Customer = "CUSTOMER"

	HelpSupplier = "supplier"
	HelpCustomer = "customer"
	HelpMaterial = "material"
)

func Register(r *txn.Registry) {
	partnerHelp := func(role string) txn.HelpFunc {
		return func(c *txn.Ctx, q string) ([]txn.Option, error) {
			return c.QueryOptions(`SELECT number, name || CASE WHEN city <> '' THEN ', ' || city ELSE '' END FROM partner
				WHERE role = '`+role+`' AND NOT blocked AND (number ILIKE $1 OR name ILIKE $1 OR city ILIKE $1)
				ORDER BY number LIMIT $2`, q)
		}
	}
	r.Help(HelpSupplier, partnerHelp(Supplier))
	r.Help(HelpCustomer, partnerHelp(Customer))
	r.Help(HelpMaterial, func(c *txn.Ctx, q string) ([]txn.Option, error) {
		return c.QueryOptions(`SELECT number, description FROM material
			WHERE NOT blocked AND (number ILIKE $1 OR description ILIKE $1) ORDER BY number LIMIT $2`, q)
	})
}

// BlockedOptions liest eine Wertehilfe, die auch gesperrte Einträge zeigt. Die
// Abfrage liefert den Text mit vorangestelltem „X" (gesperrt) oder „-" (frei).
func BlockedOptions(c *txn.Ctx, sql, q string) ([]txn.Option, error) {
	list, err := c.QueryOptions(sql, q)
	for i, o := range list {
		if text, blocked := strings.CutPrefix(o.Text, "X"); blocked {
			list[i].Text = txn.T("%s (gesperrt)", text)
		} else {
			list[i].Text = strings.TrimPrefix(o.Text, "-")
		}
	}
	return list, err
}

func roleText(role string) string {
	if role == Supplier {
		return txn.T("Lieferant")
	}
	return txn.T("Kunde")
}

type Partner struct {
	ID       uuid.UUID
	Number   string
	Name     string
	Currency string
	Blocked  bool
}

// FindPartner sucht einen Partner; unbekannt oder gesperrt ist ein Bedienfehler.
func FindPartner(c *txn.Ctx, field, role, number string) (Partner, error) {
	p := Partner{Number: strings.TrimSpace(number)}
	if err := txn.Required(field, roleText(role), p.Number); err != nil {
		return p, err
	}
	err := c.Tx.QueryRow(c, `SELECT id, name, currency, blocked FROM partner WHERE tenant_id = $1 AND role = $2 AND number = $3`,
		c.TenantID, role, p.Number).Scan(&p.ID, &p.Name, &p.Currency, &p.Blocked)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, txn.FieldErrorf(field, "%s %s ist nicht vorhanden", roleText(role), p.Number)
	}
	if err == nil && p.Blocked {
		err = txn.FieldErrorf(field, "%s %s ist gesperrt", roleText(role), p.Number)
	}
	return p, err
}

type Material struct {
	ID          uuid.UUID
	Number      string
	Description string
	Unit        string
	Price       int64 // Cent
	Currency    string
}

// FindMaterial sucht ein Material (Groß-/Kleinschreibung egal); unbekannt oder
// gesperrt ist ein Bedienfehler.
func FindMaterial(c *txn.Ctx, number string) (Material, error) {
	m := Material{Number: strings.ToUpper(strings.TrimSpace(number))}
	var blocked bool
	err := c.Tx.QueryRow(c, `SELECT id, description, base_unit, (price*100)::bigint, currency, blocked
		FROM material WHERE tenant_id = $1 AND number = $2`, c.TenantID, m.Number).
		Scan(&m.ID, &m.Description, &m.Unit, &m.Price, &m.Currency, &blocked)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, txn.Errorf("Material %s ist nicht vorhanden", m.Number)
	}
	if err == nil && blocked {
		err = txn.Errorf("Material %s ist gesperrt", m.Number)
	}
	return m, err
}

// PartnerForm ist die Anlagemaske; SAVE geht an CreatePartner, BACK an den Aufrufer.
func PartnerForm(role string) *txn.Screen {
	title := "Kunde anlegen"
	if role == Supplier {
		title = "Lieferant anlegen"
	}
	return txn.NewScreen("PARTNER."+role, title).WithBack().Add(
		txn.Field{Name: "name", Label: "Name", Type: txn.Char, Length: 80, Required: true},
		txn.Field{Name: "street", Label: "Straße", Type: txn.Char, Length: 80},
		txn.Field{Name: "postal_code", Label: "Postleitzahl", Type: txn.Char, Length: 10},
		txn.Field{Name: "city", Label: "Ort", Type: txn.Char, Length: 60},
		txn.Field{Name: "country", Label: "Land", Type: txn.Char, Length: 2, Value: "DE", Required: true},
		txn.Field{Name: "email", Label: "E-Mail", Type: txn.Char, Length: 120},
		txn.Field{Name: "currency", Label: "Währung", Type: txn.Select, Options: txn.Currencies, Value: "EUR", Required: true},
	).Fn(txn.OKSave, "Sichern", "💾", "recommended")
}

// CreatePartner legt den Partner aus PartnerForm an.
func CreatePartner(c *txn.Ctx, role string, in txn.Input) (Partner, error) {
	p := Partner{Name: in.Get("name"), Currency: in.Get("currency")}
	country := strings.ToUpper(in.Get("country"))
	if err := txn.Required("name", "Name", p.Name); err != nil {
		return p, err
	}
	if len(country) != 2 || country[0] < 'A' || country[0] > 'Z' || country[1] < 'A' || country[1] > 'Z' {
		return p, txn.FieldErrorf("country", "Land: bitte das zweistellige Kürzel angeben, z. B. DE")
	}
	if e := in.Get("email"); e != "" && !strings.Contains(e, "@") {
		return p, txn.FieldErrorf("email", "E-Mail ist ungültig")
	}
	if err := txn.OneOf("currency", "Währung", p.Currency, txn.Currencies); err != nil {
		return p, err
	}
	first := int64(100001)
	if role == Customer {
		first = 200001
	}
	var err error
	if p.Number, err = c.NextNumber("PARTNER_"+role, first); err != nil {
		return p, err
	}
	if err = c.Tx.QueryRow(c, `INSERT INTO partner (tenant_id, role, number, name, street, postal_code, city, country, email, currency, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`, c.TenantID, role, p.Number, p.Name, in.Get("street"),
		in.Get("postal_code"), in.Get("city"), country, in.Get("email"), p.Currency, c.UserID.String()).Scan(&p.ID); err != nil {
		return p, err
	}
	return p, c.Audit("create", "partner", p.Number, nil, map[string]any{"role": role, "name": p.Name, "currency": p.Currency})
}
