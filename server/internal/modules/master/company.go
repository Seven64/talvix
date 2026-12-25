package master

import (
	"errors"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/einvoice"
	"github.com/talvix/server/internal/txn"
)

// Company ist das Firmenprofil des Mandanten: Aussteller der Rechnungen und
// Steuerpflichtiger der Voranmeldung.
type Company struct {
	Name, Street, PostalCode, City, Country string
	VATID, TaxNumber                        string
	ElsterNumber                            string // bundeseinheitliche Steuernummer, 13 Stellen
	IBAN, BIC                               string
	ContactName, ContactPhone, ContactEmail string
	Address                                 string // elektronische Adresse, leer = E-Mail des Kontakts
	LegalNote                               string
	Version                                 int // 0 = noch nicht angelegt
}

// ElectronicAddress ist die Adresse für den Empfang elektronischer Dokumente.
func (d Company) ElectronicAddress() string {
	if d.Address != "" {
		return d.Address
	}
	return d.ContactEmail
}

// LoadCompany liest das Firmenprofil. Fehlt es, ist Version 0.
func LoadCompany(c *txn.Ctx) (Company, error) {
	d := Company{Country: "DE"}
	err := c.Tx.QueryRow(c, `SELECT name, street, postal_code, city, country, vat_id, tax_number, elster_number, iban, bic, contact_name, contact_phone,
			contact_email, electronic_address, legal_note, version FROM company_profile WHERE tenant_id = $1`, c.TenantID).
		Scan(&d.Name, &d.Street, &d.PostalCode, &d.City, &d.Country, &d.VATID, &d.TaxNumber, &d.ElsterNumber, &d.IBAN, &d.BIC, &d.ContactName, &d.ContactPhone,
			&d.ContactEmail, &d.Address, &d.LegalNote, &d.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, nil
	}
	return d, err
}

func (d Company) snapshot() map[string]any {
	return map[string]any{"name": d.Name, "street": d.Street, "postal_code": d.PostalCode, "city": d.City, "country": d.Country, "vat_id": d.VATID,
		"tax_number": d.TaxNumber, "elster_number": d.ElsterNumber, "iban": d.IBAN, "bic": d.BIC, "contact_name": d.ContactName, "contact_phone": d.ContactPhone,
		"contact_email": d.ContactEmail, "electronic_address": d.Address, "legal_note": d.LegalNote}
}

var (
	vatID        = regexp.MustCompile(`^[A-Z]{2}[0-9A-Z+*]{2,12}$`)
	germanVATID  = regexp.MustCompile(`^DE[0-9]{9}$`)
	elsterNumber = regexp.MustCompile(`^[0-9]{4}0[0-9]{8}$`)
	bicCode      = regexp.MustCompile(`^[A-Z0-9]{8}([A-Z0-9]{3})?$`)
)

// compact entfernt Leerzeichen und schreibt groß, etwa bei IBAN und USt-IdNr.
func compact(s string) string { return strings.ToUpper(strings.ReplaceAll(s, " ", "")) }

// readVATID prüft nur den Aufbau; ob die Nummer gültig ist, weiß das BZSt.
func readVATID(in txn.Input) (string, error) {
	id := compact(in.Get("vat_id"))
	if id != "" && (!vatID.MatchString(id) || strings.HasPrefix(id, "DE") && !germanVATID.MatchString(id)) {
		return id, txn.FieldErrorf("vat_id", "USt-IdNr. ist ungültig. Bitte mit Länderkürzel angeben, z. B. DE123456789")
	}
	return id, nil
}

func readEmail(in txn.Input, field, label string) (string, error) {
	v := in.Get(field)
	if v != "" && !strings.Contains(v, "@") {
		return v, txn.FieldErrorf(field, "%s: bitte eine E-Mail-Adresse angeben", txn.Label(label))
	}
	return v, nil
}

func readCountry(in txn.Input) (string, error) {
	v := strings.ToUpper(in.Get("country"))
	if len(v) != 2 || v[0] < 'A' || v[0] > 'Z' || v[1] < 'A' || v[1] > 'Z' {
		return v, txn.FieldErrorf("country", "Land: bitte das zweistellige Kürzel angeben, z. B. DE")
	}
	return v, nil
}

// company ist OBY6: Firmenprofil pflegen.
type company struct{ shown Company }

func (p *company) Start(c *txn.Ctx) (*txn.Screen, error) {
	d, err := LoadCompany(c)
	if err != nil {
		return nil, err
	}
	p.shown = d
	s := companyScreen(d)
	if d.Version == 0 {
		s.Msg("I", "Das Firmenprofil ist noch leer. Rechnungen, DATEV und Voranmeldung brauchen diese Angaben")
	}
	return s, nil
}

func companyScreen(d Company) *txn.Screen {
	text := func(name, label string, length int, value string) txn.Field {
		return txn.Field{Name: name, Label: label, Type: txn.Char, Length: length, Value: value}
	}
	name, land := text("name", "Firma", 120, d.Name), text("country", "Land", 2, d.Country)
	name.Required, land.Required = true, true
	return txn.NewScreen("OBY6.1", "Firmenprofil pflegen").Add(name,
		text("street", "Straße", 80, d.Street), text("postal_code", "Postleitzahl", 10, d.PostalCode), text("city", "Ort", 60, d.City), land,
		text("vat_id", "USt-IdNr.", 20, d.VATID), text("tax_number", "Steuernummer", 20, d.TaxNumber),
		text("elster_number", "Steuernummer für ELSTER (13 Stellen)", 13, d.ElsterNumber),
		text("iban", "IBAN", 42, d.IBAN), text("bic", "BIC", 11, d.BIC),
		text("contact_name", "Ansprechpartner", 80, d.ContactName), text("contact_phone", "Telefon", 40, d.ContactPhone), text("contact_email", "E-Mail", 120, d.ContactEmail),
		text("electronic_address", "Elektronische Adresse (leer = E-Mail)", 120, d.Address),
		txn.Field{Name: "legal_note", Label: "Angaben zur Gesellschaft (Fußzeile)", Type: txn.Text, Length: 400, Value: d.LegalNote},
	).Fn(txn.OKSave, "Sichern", "💾", "recommended")
}

func (p *company) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	d := Company{Name: in.Get("name"), Street: in.Get("street"), PostalCode: in.Get("postal_code"), City: in.Get("city"), TaxNumber: in.Get("tax_number"),
		ElsterNumber: in.Get("elster_number"), IBAN: compact(in.Get("iban")), BIC: compact(in.Get("bic")), ContactName: in.Get("contact_name"),
		ContactPhone: in.Get("contact_phone"), LegalNote: in.Get("legal_note"), Version: p.shown.Version}
	err := txn.Required("name", "Firma", d.Name)
	if err == nil {
		d.Country, err = readCountry(in)
	}
	if err == nil {
		d.VATID, err = readVATID(in)
	}
	if err == nil {
		d.ContactEmail, err = readEmail(in, "contact_email", "E-Mail")
	}
	if err == nil {
		d.Address, err = readEmail(in, "electronic_address", "Elektronische Adresse")
	}
	switch {
	case err != nil:
		return nil, err
	case d.ElsterNumber != "" && !elsterNumber.MatchString(d.ElsterNumber):
		return nil, txn.FieldErrorf("elster_number", "Steuernummer für ELSTER: bitte 13 Ziffern angeben, die fünfte ist immer 0")
	case d.IBAN != "" && !einvoice.ValidIBAN(d.IBAN):
		return nil, txn.FieldErrorf("iban", "IBAN ist ungültig")
	case d.BIC != "" && !bicCode.MatchString(d.BIC):
		return nil, txn.FieldErrorf("bic", "BIC ist ungültig")
	}
	if in.OK != txn.OKSave {
		return companyScreen(d).Msg("I", "Änderungen sind noch nicht gesichert"), nil
	}
	tag, err := c.Tx.Exec(c, `INSERT INTO company_profile (tenant_id, name, street, postal_code, city, country, vat_id, tax_number, elster_number, iban, bic,
			contact_name, contact_phone, contact_email, electronic_address, legal_note, changed_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
		ON CONFLICT (tenant_id) DO UPDATE SET name = EXCLUDED.name, street = EXCLUDED.street, postal_code = EXCLUDED.postal_code, city = EXCLUDED.city,
			country = EXCLUDED.country, vat_id = EXCLUDED.vat_id, tax_number = EXCLUDED.tax_number, elster_number = EXCLUDED.elster_number, iban = EXCLUDED.iban,
			bic = EXCLUDED.bic, contact_name = EXCLUDED.contact_name, contact_phone = EXCLUDED.contact_phone, contact_email = EXCLUDED.contact_email,
			electronic_address = EXCLUDED.electronic_address, legal_note = EXCLUDED.legal_note, version = company_profile.version + 1, changed_at = now(),
			changed_by = EXCLUDED.changed_by
		WHERE company_profile.version = $18`, c.TenantID, d.Name, d.Street, d.PostalCode, d.City, d.Country, d.VATID, d.TaxNumber, d.ElsterNumber, d.IBAN, d.BIC,
		d.ContactName, d.ContactPhone, d.ContactEmail, d.Address, d.LegalNote, c.UserID.String(), d.Version)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, txn.Errorf("Das Firmenprofil wurde inzwischen geändert. Bitte neu öffnen")
	}
	var before any
	action := "create"
	if d.Version > 0 {
		before, action = p.shown.snapshot(), "update"
	}
	if err := c.Audit(action, "company_profile", c.TenantID.String(), before, d.snapshot()); err != nil {
		return nil, err
	}
	if d, err = LoadCompany(c); err != nil {
		return nil, err
	}
	p.shown = d
	return companyScreen(d).Msg("S", "Firmenprofil gesichert"), nil
}
