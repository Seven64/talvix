package finance

import (
	"fmt"
	"maps"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/txn"
)

// Purpose ist ein Vorgang der Kontenfindung (Tabelle account_determination).
type Purpose string

const (
	Stock      Purpose = "STOCK"
	GRIR       Purpose = "GR_IR" // Wareneingang gebucht, Rechnung noch offen
	Payable    Purpose = "PAYABLE"
	Receivable Purpose = "RECEIVABLE"
	Revenue    Purpose = "REVENUE"
	COGS       Purpose = "COGS"
	Expense    Purpose = "EXPENSE" // Positionen ohne Lagerführung
	PriceDiff  Purpose = "PRICE_DIFF"

	DiscountGranted  Purpose = "DISCOUNT_GRANTED"  // Skonto an Kunden, netto
	DiscountReceived Purpose = "DISCOUNT_RECEIVED" // Skonto von Lieferanten, netto
	CustomerAdvance  Purpose = "CUSTOMER_ADVANCE"  // Zahlung eines Kunden ohne Rechnung
	SupplierAdvance  Purpose = "SUPPLIER_ADVANCE"  // Zahlung an einen Lieferanten ohne Rechnung
	Retained         Purpose = "RETAINED"          // Ergebnisvortrag beim Jahresabschluss

	Opening Purpose = "OPENING" // Gegenkonto übernommener Anfangsbestände
	WIP     Purpose = "WIP"     // Fertigung: entnommene Komponenten bis zum Zugang des Erzeugnisses

	FreeReceipt Purpose = "FREE_RECEIPT" // Gegenkonto für Zugänge ohne Bestellung
	FreeIssue   Purpose = "FREE_ISSUE"   // Gegenkonto für Abgänge ohne Auftrag

	POSCash Purpose = "POS_CASH" // Bareinnahmen des Kassensystems
	POSCard Purpose = "POS_CARD" // Kartenzahlungen, bis die Bank sie gutschreibt
)

type purposeRule struct {
	name    string
	account string   // Vorgabe aus dem Startkontenplan
	kinds   []string // zulässige Kontenarten
}

var (
	balanceSheet = []string{"ASSET", "LIABILITY"}
	profitLoss   = []string{"REVENUE", "EXPENSE"}

	purposes = map[Purpose]purposeRule{
		Stock:      {"Warenbestand", "1310", []string{"ASSET"}},
		GRIR:       {"WE/RE-Verrechnung", "2110", balanceSheet},
		Payable:    {"Verbindlichkeiten", "2010", []string{"LIABILITY"}},
		Receivable: {"Forderungen", "1110", []string{"ASSET"}},
		Revenue:    {"Erlöse", "4010", []string{"REVENUE"}},
		COGS:       {"Wareneinsatz", "5010", []string{"EXPENSE"}},
		Expense:    {"Aufwand ohne Lager", "5910", []string{"EXPENSE"}},
		PriceDiff:  {"Preisdifferenzen", "5020", profitLoss},

		DiscountGranted:  {"Gewährte Skonti", "4020", profitLoss},
		DiscountReceived: {"Erhaltene Skonti", "5030", profitLoss},
		CustomerAdvance:  {"Erhaltene Anzahlungen", "2060", []string{"LIABILITY"}},
		SupplierAdvance:  {"Geleistete Anzahlungen", "1160", []string{"ASSET"}},
		Retained:         {"Ergebnisvortrag", "3020", []string{"EQUITY"}},

		Opening: {"Eröffnungskonto", "3090", []string{"EQUITY"}},
		WIP:     {"Fertigung in Arbeit", "1320", []string{"ASSET"}},

		FreeReceipt: {"Wareneingang ohne Bestellung", "4510", profitLoss},
		FreeIssue:   {"Warenausgang ohne Auftrag", "5910", profitLoss},

		POSCash: {"Bareinnahmen der Kasse", "1010", []string{"ASSET"}},
		POSCard: {"Kartenzahlungen der Kasse", "1030", []string{"ASSET"}},
	}
)

// Arten der Steuerkennzeichen.
const (
	InputTax  = "INPUT"
	OutputTax = "OUTPUT"
)

// TaxCode ist ein Steuerkennzeichen des Mandanten.
type TaxCode struct {
	Code, Name string
	Rate       int64 // Hundertstel Prozent: 1900 = 19 %
	Account    string
}

var defaultTaxCodes = []struct {
	kind string
	TaxCode
}{
	{InputTax, TaxCode{"V19", "Vorsteuer 19 %", 1900, "1150"}},
	{InputTax, TaxCode{"V07", "Vorsteuer 7 %", 700, "1150"}},
	{InputTax, TaxCode{"V00", "Ohne Vorsteuer", 0, "1150"}},
	{OutputTax, TaxCode{"A19", "Umsatzsteuer 19 %", 1900, "2050"}},
	{OutputTax, TaxCode{"A07", "Umsatzsteuer 7 %", 700, "2050"}},
	{OutputTax, TaxCode{"A00", "Ohne Umsatzsteuer", 0, "2050"}},
}

// Text ist die Bezeichnung für die Anzeige: übersetzbar, solange der Mandant die
// mitgelieferte nicht geändert hat.
func (t TaxCode) Text() string {
	for _, d := range defaultTaxCodes {
		if d.Code == t.Code && d.Name == t.Name {
			return txn.Label(t.Name)
		}
	}
	return t.Name
}

// postingAccounts sind alle Kontonummern, die Kontenfindung und Steuer vorgeben.
func postingAccounts() []string {
	set := map[string]bool{}
	for _, r := range purposes {
		set[r.account] = true
	}
	for _, t := range defaultTaxCodes {
		set[t.Account] = true
	}
	return slices.Sorted(maps.Keys(set))
}

// EnsureDefaults ergänzt fehlende Vorgaben für Kontenfindung und Steuerkennzeichen.
// Das geschieht beim ersten Gebrauch, damit auch später angelegte Mandanten sie haben.
// Vorhandene, vom Mandanten angepasste Zeilen bleiben unverändert.
func EnsureDefaults(c *txn.Ctx) error {
	var n int
	if err := c.Tx.QueryRow(c, `SELECT (SELECT count(*) FROM account_determination WHERE tenant_id = $1)
		+ (SELECT count(*) FROM tax_code WHERE tenant_id = $1 AND code = ANY($2))`, c.TenantID, taxCodeNames()).Scan(&n); err != nil {
		return err
	}
	if n == len(purposes)+len(defaultTaxCodes) {
		return nil
	}
	b := &pgx.Batch{}
	for _, p := range slices.Sorted(maps.Keys(purposes)) {
		b.Queue(`INSERT INTO account_determination (tenant_id, purpose, account_number) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`,
			c.TenantID, string(p), purposes[p].account)
	}
	for _, t := range defaultTaxCodes {
		b.Queue(`INSERT INTO tax_code (tenant_id, code, kind, name, rate, account_number) VALUES ($1,$2,$3,$4,$5::text::numeric,$6)
			ON CONFLICT DO NOTHING`, c.TenantID, t.Code, t.kind, t.Name, txn.SQLDecimal(t.Rate, 2), t.Account)
	}
	return c.Tx.SendBatch(c, b).Close()
}

func taxCodeNames() (out []string) {
	for _, t := range defaultTaxCodes {
		out = append(out, t.Code)
	}
	return
}

// TaxCodes liefert die Steuerkennzeichen einer Art, höchster Satz zuerst.
func TaxCodes(c *txn.Ctx, kind string) ([]TaxCode, error) {
	rows, err := c.Tx.Query(c, `SELECT code, name, (rate*100)::bigint, account_number FROM tax_code
		WHERE tenant_id = $1 AND kind = $2 ORDER BY rate DESC, code`, c.TenantID, kind)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[TaxCode])
}

type account struct {
	id      uuid.UUID
	name    string
	kind    string
	blocked bool
}

func findAccounts(c *txn.Ctx, numbers []string) (map[string]account, error) {
	rows, err := c.Tx.Query(c, `SELECT id, number, name, kind, blocked FROM gl_account WHERE tenant_id = $1 AND number = ANY($2)`, c.TenantID, numbers)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]account{}
	for rows.Next() {
		var a account
		var number string
		if err := rows.Scan(&a.id, &number, &a.name, &a.kind, &a.blocked); err != nil {
			return nil, err
		}
		out[number] = a
	}
	return out, rows.Err()
}

// resolve ermittelt das Konto eines Vorgangs und prüft, ob es bebuchbar ist.
func resolve(p Purpose, determination map[string]string, accounts map[string]account) (string, account, error) {
	rule, ok := purposes[p]
	if !ok {
		return "", account{}, fmt.Errorf("finance: unbekannter Vorgang %q", p)
	}
	number := determination[string(p)]
	a, err := usable(txn.Label(rule.name), number, accounts, rule.kinds)
	return number, a, err
}

// usable prüft ein vorgegebenes Konto; name ist die Bezeichnung für Meldungen.
func usable(name, number string, accounts map[string]account, kinds []string) (account, error) {
	a, ok := accounts[number]
	switch {
	case number == "":
		return a, txn.Errorf("Für „%s“ ist kein Konto hinterlegt (Kontenfindung)", name)
	case !ok:
		return a, txn.Errorf("Konto %s für „%s“ fehlt. Bitte in FB50 „Standardkonten ergänzen“ wählen oder das Konto anlegen", number, name)
	case a.blocked:
		return a, txn.Errorf("Konto %s für „%s“ ist gesperrt", number, name)
	case !slices.Contains(kinds, a.kind):
		return a, txn.Errorf("Konto %s passt nicht zu „%s“: Kontenart ist %s", number, name, kindText(a.kind))
	}
	return a, nil
}
