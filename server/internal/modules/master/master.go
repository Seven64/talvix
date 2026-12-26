// Package master enthält gemeinsam genutzte Stammdaten: Geschäftspartner
// (Lieferanten, Kunden) samt Anlagemaske sowie das Nachschlagen von Materialien.
package master

import (
	"errors"
	"strconv"
	"strings"
	"time"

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

	// Mit gesperrten Partnern: für Buchhaltung und Pflege.
	HelpSupplierAll = "supplier_all"
	HelpCustomerAll = "customer_all"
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
	allHelp := func(role string) txn.HelpFunc {
		return func(c *txn.Ctx, q string) ([]txn.Option, error) {
			return BlockedOptions(c, `SELECT number, CASE WHEN blocked THEN 'X' ELSE '-' END || name || CASE WHEN city <> '' THEN ', ' || city ELSE '' END
				FROM partner WHERE role = '`+role+`' AND (number ILIKE $1 OR name ILIKE $1 OR city ILIKE $1) ORDER BY number LIMIT $2`, q)
		}
	}
	r.Help(HelpSupplierAll, allHelp(Supplier))
	r.Help(HelpCustomerAll, allHelp(Customer))
	r.Program("BP", func() txn.Program { return &partners{} })
	r.Program("OBY6", func() txn.Program { return &company{} })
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
	p, err := FindPartnerAny(c, field, role, number)
	if err == nil && p.Blocked {
		err = txn.FieldErrorf(field, "%s %s ist gesperrt", roleText(role), p.Number)
	}
	return p, err
}

// FindPartnerAny findet auch gesperrte Partner: Ihre offenen Rechnungen müssen
// sich weiter ausgleichen lassen.
func FindPartnerAny(c *txn.Ctx, field, role, number string) (Partner, error) {
	p := Partner{Number: strings.TrimSpace(number)}
	if err := txn.Required(field, roleText(role), p.Number); err != nil {
		return p, err
	}
	err := c.Tx.QueryRow(c, `SELECT id, name, currency, blocked FROM partner WHERE tenant_id = $1 AND role = $2 AND number = $3`,
		c.TenantID, role, p.Number).Scan(&p.ID, &p.Name, &p.Currency, &p.Blocked)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, txn.FieldErrorf(field, "%s %s ist nicht vorhanden", roleText(role), p.Number)
	}
	return p, err
}

// Terms sind die Zahlungsbedingungen eines Partners.
type Terms struct {
	NetDays, DiscountDays int
	DiscountRate          int64 // Hundertstel Prozent
}

// Due ist die Fälligkeit zum Rechnungsdatum.
func (t Terms) Due(document time.Time) time.Time { return document.AddDate(0, 0, t.NetDays) }

// DiscountUntil ist der letzte Tag mit Skonto, nil ohne Skonto.
func (t Terms) DiscountUntil(document time.Time) *time.Time {
	if t.DiscountRate == 0 {
		return nil
	}
	d := document.AddDate(0, 0, t.DiscountDays)
	return &d
}

func LoadTerms(c *txn.Ctx, partner uuid.UUID) (t Terms, err error) {
	err = c.Tx.QueryRow(c, `SELECT net_days, discount_days, (discount_rate*100)::bigint FROM partner WHERE tenant_id = $1 AND id = $2`,
		c.TenantID, partner).Scan(&t.NetDays, &t.DiscountDays, &t.DiscountRate)
	return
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

// Barcode vereinheitlicht einen gelesenen Code: Scanner liefern einen UPC-A je nach
// Einstellung mit 12 Ziffern oder als EAN-13 mit führender Null.
func Barcode(code string) string {
	code = strings.TrimSpace(code)
	if len(code) == 12 && strings.Trim(code, "0123456789") == "" {
		return "0" + code
	}
	return code
}

// LookupScanned liefert die Nummer des Materials zu einem Barcode, sonst zu einer
// Materialnummer; leer, wenn es keines gibt.
func LookupScanned(c *txn.Ctx, code string) (number string, err error) {
	err = c.Tx.QueryRow(c, `SELECT number FROM material WHERE tenant_id = $1 AND (barcode = $2 OR number = $3)
		ORDER BY barcode = $2 DESC LIMIT 1`, c.TenantID, Barcode(code), strings.ToUpper(strings.TrimSpace(code))).Scan(&number)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return number, err
}

// UnknownCode ist die Meldung zu einem Code ohne Material; field ist das Eingabefeld.
func UnknownCode(field, code string) error {
	return txn.FieldErrorf(field, "Zu „%s“ gibt es kein Material", strings.TrimSpace(code))
}

// FindScanned ist LookupScanned, bei dem ein unbekannter Code ein Bedienfehler ist.
func FindScanned(c *txn.Ctx, field, code string) (string, error) {
	number, err := LookupScanned(c, code)
	if err == nil && number == "" {
		err = UnknownCode(field, code)
	}
	return number, err
}

// partnerData sind die pflegbaren Angaben eines Partners.
type partnerData struct {
	Name, Street, PostalCode, City, Country, Email, Currency string
	Terms
	VATID, TaxNumber string
	BuyerReference   string // Leitweg-ID oder Käuferreferenz
	Address          string // elektronische Adresse, leer = E-Mail
	Account          string // Personenkonto, leer = aus dem Nummernkreis
}

func (d partnerData) snapshot() map[string]any {
	return map[string]any{"name": d.Name, "street": d.Street, "postal_code": d.PostalCode, "city": d.City, "country": d.Country,
		"email": d.Email, "currency": d.Currency, "net_days": d.NetDays, "discount_days": d.DiscountDays, "discount_rate": txn.SQLDecimal(d.DiscountRate, 2),
		"vat_id": d.VATID, "tax_number": d.TaxNumber, "buyer_reference": d.BuyerReference, "electronic_address": d.Address, "datev_account": d.Account}
}

func partnerFields(d partnerData) []txn.Field {
	return []txn.Field{
		{Name: "name", Label: "Name", Type: txn.Char, Length: 80, Required: true, Value: d.Name},
		{Name: "street", Label: "Straße", Type: txn.Char, Length: 80, Value: d.Street},
		{Name: "postal_code", Label: "Postleitzahl", Type: txn.Char, Length: 10, Value: d.PostalCode},
		{Name: "city", Label: "Ort", Type: txn.Char, Length: 60, Value: d.City},
		{Name: "country", Label: "Land", Type: txn.Char, Length: 2, Value: d.Country, Required: true},
		{Name: "email", Label: "E-Mail", Type: txn.Char, Length: 120, Value: d.Email},
		{Name: "currency", Label: "Währung", Type: txn.Select, Options: txn.Currencies, Value: d.Currency, Required: true},
		{Name: "net_days", Label: "Zahlungsziel (Tage)", Type: txn.Numc, Length: 3, Value: strconv.Itoa(d.NetDays)},
		{Name: "discount_days", Label: "Skontofrist (Tage)", Type: txn.Numc, Length: 3, Value: strconv.Itoa(d.DiscountDays)},
		{Name: "discount_rate", Label: "Skonto %", Type: txn.Dec, Length: 5, Decimals: 2, Value: txn.FormatDecimal(d.DiscountRate, 2)},
		{Name: "vat_id", Label: "USt-IdNr.", Type: txn.Char, Length: 20, Value: d.VATID},
		{Name: "tax_number", Label: "Steuernummer", Type: txn.Char, Length: 20, Value: d.TaxNumber},
		{Name: "buyer_reference", Label: "Leitweg-ID oder Käuferreferenz", Type: txn.Char, Length: 60, Value: d.BuyerReference},
		{Name: "electronic_address", Label: "Elektronische Adresse (leer = E-Mail)", Type: txn.Char, Length: 120, Value: d.Address},
		{Name: "datev_account", Label: "Personenkonto (leer = automatisch)", Type: txn.Numc, Length: 5, Value: d.Account},
	}
}

func readPartner(in txn.Input) (partnerData, error) {
	d := partnerData{Name: in.Get("name"), Street: in.Get("street"), PostalCode: in.Get("postal_code"), City: in.Get("city"),
		Email: in.Get("email"), Currency: in.Get("currency"), TaxNumber: in.Get("tax_number"), BuyerReference: in.Get("buyer_reference"),
		Account: in.Get("datev_account")}
	if err := txn.Required("name", "Name", d.Name); err != nil {
		return d, err
	}
	var err error
	if d.Country, err = readCountry(in); err != nil {
		return d, err
	}
	if d.VATID, err = readVATID(in); err != nil {
		return d, err
	}
	if d.Address, err = readEmail(in, "electronic_address", "Elektronische Adresse"); err != nil {
		return d, err
	}
	if d.Email != "" && !strings.Contains(d.Email, "@") {
		return d, txn.FieldErrorf("email", "E-Mail ist ungültig")
	}
	if err := txn.OneOf("currency", "Währung", d.Currency, txn.Currencies); err != nil {
		return d, err
	}
	for _, f := range []struct {
		name, label string
		to          *int
	}{{"net_days", "Zahlungsziel (Tage)", &d.NetDays}, {"discount_days", "Skontofrist (Tage)", &d.DiscountDays}} {
		if v := in.Get(f.name); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > 365 {
				return d, txn.FieldErrorf(f.name, "%s: höchstens 365 Tage", txn.Label(f.label))
			}
			*f.to = n
		}
	}
	if d.DiscountRate, err = txn.ParseDecimal("Skonto %", in.Get("discount_rate"), 2); err != nil {
		return d, txn.FieldErrorf("discount_rate", "%s", err)
	}
	if d.DiscountRate >= 10000 {
		return d, txn.FieldErrorf("discount_rate", "Skonto muss kleiner als 100 %% sein")
	}
	if d.DiscountDays > d.NetDays {
		return d, txn.FieldErrorf("discount_days", "Die Skontofrist darf nicht länger als das Zahlungsziel sein")
	}
	return d, nil
}

// PartnerForm ist die Anlagemaske; SAVE geht an CreatePartner, BACK an den Aufrufer.
func PartnerForm(role string) *txn.Screen {
	title := "Kunde anlegen"
	if role == Supplier {
		title = "Lieferant anlegen"
	}
	return txn.NewScreen("PARTNER."+role, title).WithBack().
		Add(partnerFields(partnerData{Country: "DE", Currency: "EUR"})...).Fn(txn.OKSave, "Sichern", "💾", "recommended")
}

// CreatePartner legt den Partner aus PartnerForm an.
func CreatePartner(c *txn.Ctx, role string, in txn.Input) (Partner, error) {
	d, err := readPartner(in)
	p := Partner{Name: d.Name, Currency: d.Currency}
	if err != nil {
		return p, err
	}
	if d.Account == "" {
		d.Account, err = nextAccount(c, role)
	} else {
		err = checkAccount(c, role, d.Account, uuid.Nil)
	}
	if err != nil {
		return p, err
	}
	first := int64(100001)
	if role == Customer {
		first = 200001
	}
	if p.Number, err = c.NextNumber("PARTNER_"+role, first); err != nil {
		return p, err
	}
	if err = c.Tx.QueryRow(c, `INSERT INTO partner (tenant_id, role, number, name, street, postal_code, city, country, email, currency,
			net_days, discount_days, discount_rate, created_by, changed_by, vat_id, tax_number, buyer_reference, electronic_address, datev_account)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::text::numeric,$14,$14,$15,$16,$17,$18,$19) RETURNING id`, c.TenantID, role, p.Number, d.Name, d.Street,
		d.PostalCode, d.City, d.Country, d.Email, d.Currency, d.NetDays, d.DiscountDays, txn.SQLDecimal(d.DiscountRate, 2), c.UserID.String(),
		d.VATID, d.TaxNumber, d.BuyerReference, d.Address, d.Account).Scan(&p.ID); err != nil {
		return p, err
	}
	after := d.snapshot()
	after["role"] = role
	return p, c.Audit("create", "partner", p.Number, nil, after)
}
