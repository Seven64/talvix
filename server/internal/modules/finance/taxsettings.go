package finance

import (
	"regexp"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/txn"
)

// none steht für die bewusste Entscheidung „kein Schlüssel" bzw. „keine Kennzahl".
const none = "-"

// taxSetting ordnet ein Steuerkennzeichen DATEV, Voranmeldung und E-Rechnung zu.
type taxSetting struct {
	Code, Name, Kind string
	Rate             int64  // Hundertstel Prozent
	Account          string // Steuerkonto in TALVIX
	Key              string // BU-Schlüssel, „-" = keiner, leer = nicht zugeordnet
	Box              string // Kennzahl der Voranmeldung, „-" = nicht erklären, leer = nicht zugeordnet
	Category         string // Steuerkategorie der E-Rechnung
	Reason           string // Grund der Steuerbefreiung
}

// Vorgaben für die mitgelieferten Kennzeichen, solange ihr Satz unverändert ist. „Ohne
// Umsatzsteuer" hat bewusst keine: Steuerfrei, nicht steuerbar und Reverse Charge
// gehören in verschiedene Kennzahlen.
var defaultTaxSettings = []taxSetting{
	{Code: "A19", Rate: 1900, Key: "3", Box: "81", Category: "S"},
	{Code: "A07", Rate: 700, Key: "2", Box: "86", Category: "S"},
	{Code: "V19", Rate: 1900, Key: "9", Box: "66", Category: "S"},
	{Code: "V07", Rate: 700, Key: "8", Box: "66", Category: "S"},
	{Code: "V00", Rate: 0, Key: none, Box: none},
}

// vatBox ist eine Kennzahl der Umsatzsteuer-Voranmeldung nach dem Vordruckmuster
// USt 1 A 2026 (BMF vom 29.12.2025). Der Vordruck 2027 hat dieselben Kennzahlen. rate = -1 heißt beliebiger Satz.
type vatBox struct {
	box, name string
	kind      string
	rate      int64
}

var vatBoxes = []vatBox{
	{"81", "Umsätze zu 19 %", OutputTax, 1900},
	{"86", "Umsätze zu 7 %", OutputTax, 700},
	{"87", "Umsätze zu 0 %", OutputTax, 0},
	{"35", "Umsätze zu anderen Steuersätzen", OutputTax, -1},
	{"41", "Innergemeinschaftliche Lieferungen", OutputTax, 0},
	{"43", "Weitere steuerfreie Umsätze mit Vorsteuerabzug", OutputTax, 0},
	{"48", "Steuerfreie Umsätze ohne Vorsteuerabzug", OutputTax, 0},
	{"60", "Umsätze mit Steuerschuld des Empfängers (§ 13b UStG)", OutputTax, 0},
	{"21", "Sonstige Leistungen im übrigen Gemeinschaftsgebiet", OutputTax, 0},
	{"45", "Übrige nicht steuerbare Umsätze", OutputTax, 0},
	{"66", "Vorsteuer aus Rechnungen", InputTax, -1},
	{"62", "Einfuhrumsatzsteuer", InputTax, -1},
}

func findBox(box string) *vatBox {
	if i := slices.IndexFunc(vatBoxes, func(b vatBox) bool { return b.box == box }); i >= 0 {
		return &vatBoxes[i]
	}
	return nil
}

var taxCategories = []txn.Option{{Value: "", Text: txn.T("nicht zugeordnet")}, {Value: "S", Text: txn.T("S Regelbesteuert")}, {Value: "Z", Text: txn.T("Z Nullsatz")},
	{Value: "E", Text: txn.T("E Steuerfrei")}, {Value: "AE", Text: txn.T("AE Steuerschuld des Empfängers")}, {Value: "K", Text: txn.T("K Innergemeinschaftliche Lieferung")},
	{Value: "G", Text: txn.T("G Ausfuhr")}, {Value: "O", Text: txn.T("O Nicht steuerbar")}}

var datevKey = regexp.MustCompile(`^(-|[0-9]{1,4})$`)

// loadTaxSettings liest alle Steuerkennzeichen samt Zuordnung und ergänzt vorher
// fehlende Vorgaben.
func loadTaxSettings(c *txn.Ctx) ([]taxSetting, error) {
	if err := EnsureDefaults(c); err != nil {
		return nil, err
	}
	b := &pgx.Batch{}
	for _, d := range defaultTaxSettings {
		b.Queue(`INSERT INTO tax_code_setting (tenant_id, tax_code, datev_key, vat_box, category, changed_by)
			SELECT tenant_id, code, $3, $4, $5, $6 FROM tax_code WHERE tenant_id = $1 AND code = $2 AND rate = $7::text::numeric ON CONFLICT DO NOTHING`,
			c.TenantID, d.Code, d.Key, d.Box, d.Category, c.UserID.String(), txn.SQLDecimal(d.Rate, 2))
	}
	if err := c.Tx.SendBatch(c, b).Close(); err != nil {
		return nil, err
	}
	rows, err := c.Tx.Query(c, `SELECT t.code, t.name, t.kind, (t.rate*100)::bigint, t.account_number, coalesce(s.datev_key, ''), coalesce(s.vat_box, ''),
			coalesce(s.category, ''), coalesce(s.exemption_reason, '')
		FROM tax_code t LEFT JOIN tax_code_setting s ON s.tenant_id = t.tenant_id AND s.tax_code = t.code
		WHERE t.tenant_id = $1 ORDER BY t.kind DESC, t.rate DESC, t.code`, c.TenantID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[taxSetting])
}

// TaxCategory ist die Steuerkategorie eines Kennzeichens für die E-Rechnung.
type TaxCategory struct{ Category, Reason string }

// TaxCategories liefert die Steuerkategorien je Kennzeichen. Ein Satz über 0 ist ohne
// Zuordnung regelbesteuert, sonst bleibt die Kategorie leer.
func TaxCategories(c *txn.Ctx) (map[string]TaxCategory, error) {
	list, err := loadTaxSettings(c)
	out := map[string]TaxCategory{}
	for _, t := range list {
		if t.Category == "" && t.Rate > 0 {
			t.Category = "S"
		}
		out[t.Code] = TaxCategory{t.Category, t.Reason}
	}
	return out, err
}

func (t taxSetting) text() string { return TaxCode{Code: t.Code, Name: t.Name}.Text() }

// taxSettings ist FTXP: Steuerkennzeichen zuordnen.
type taxSettings struct{ shown []taxSetting }

func (p *taxSettings) Start(c *txn.Ctx) (*txn.Screen, error) {
	list, err := loadTaxSettings(c)
	if err != nil {
		return nil, err
	}
	p.shown = list
	return taxSettingsScreen(list), nil
}

func taxSettingsScreen(list []taxSetting) *txn.Screen {
	boxes := []txn.Option{{Value: "", Text: txn.T("nicht zugeordnet")}, {Value: none, Text: txn.T("nicht erklären")}}
	for _, b := range vatBoxes {
		boxes = append(boxes, txn.Option{Value: b.box, Text: txn.T("%s %s", b.box, txn.Label(b.name))})
	}
	t := txn.Table{Name: "codes", Title: "Steuerkennzeichen", Editable: true, FixedRows: true, Rows: [][]string{}, Columns: []txn.Column{
		{Field: "code", Header: "Kennzeichen", Type: txn.Char, Width: 90},
		{Field: "name", Header: "Bezeichnung", Type: txn.Char, Width: 170},
		{Field: "rate", Header: "Satz %", Type: txn.Dec, Width: 70, Align: "right"},
		{Field: "key", Header: "DATEV BU-Schlüssel", Type: txn.Char, Width: 130, Editable: true, Length: 4},
		{Field: "box", Header: "Kennzahl UStVA", Type: txn.Select, Width: 260, Editable: true, Options: boxes},
		{Field: "category", Header: "Kategorie E-Rechnung", Type: txn.Select, Width: 220, Editable: true, Options: taxCategories},
		{Field: "reason", Header: "Grund der Steuerbefreiung", Type: txn.Char, Width: 280, Editable: true, Length: 200},
	}}
	for _, x := range list {
		t.Rows = append(t.Rows, []string{x.Code, x.text(), money(x.Rate), x.Key, x.Box, x.Category, x.Reason})
	}
	return txn.NewScreen("FTXP.1", "Steuerkennzeichen zuordnen").AddTable(t).Fn(txn.OKSave, "Sichern", "💾", "recommended").
		Msg("I", "BU-Schlüssel „-“ bedeutet: ohne Schlüssel buchen. Leer bedeutet: noch nicht zugeordnet")
}

func (p *taxSettings) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	next := slices.Clone(p.shown)
	for _, r := range in.Rows["codes"] {
		n, err := strconv.Atoi(r[txn.RowNo])
		if err != nil || n < 1 || n > len(next) {
			return nil, txn.Errorf("Zeile nicht gefunden")
		}
		t := &next[n-1]
		t.Key, t.Box, t.Category, t.Reason = r["key"], r["box"], r["category"], r["reason"]
		if t.Key != "" && !datevKey.MatchString(t.Key) {
			return nil, txn.Errorf("%s: Der BU-Schlüssel hat höchstens 4 Ziffern; „-“ bedeutet ohne Schlüssel", t.Code)
		}
		if b := findBox(t.Box); t.Box != "" && t.Box != none && (b == nil || b.kind != t.Kind || b.rate >= 0 && b.rate != t.Rate) {
			return nil, txn.Errorf("%s: Kennzahl %s passt nicht zu Art und Satz des Kennzeichens", t.Code, t.Box)
		}
		if !slices.ContainsFunc(taxCategories, func(o txn.Option) bool { return o.Value == t.Category }) || t.Category != "" && (t.Category == "S") != (t.Rate > 0) {
			return nil, txn.Errorf("%s: Die Kategorie passt nicht zum Steuersatz", t.Code)
		}
	}
	if in.OK != txn.OKSave {
		return taxSettingsScreen(next).Msg("I", "Änderungen sind noch nicht gesichert"), nil
	}
	changed := 0
	for i, t := range next {
		if t == p.shown[i] {
			continue
		}
		changed++
		if _, err := c.Tx.Exec(c, `INSERT INTO tax_code_setting (tenant_id, tax_code, datev_key, vat_box, category, exemption_reason, changed_by)
			VALUES ($1,$2,nullif($3,''),nullif($4,''),$5,$6,$7)
			ON CONFLICT (tenant_id, tax_code) DO UPDATE SET datev_key = EXCLUDED.datev_key, vat_box = EXCLUDED.vat_box, category = EXCLUDED.category,
				exemption_reason = EXCLUDED.exemption_reason, changed_at = now(), changed_by = EXCLUDED.changed_by`,
			c.TenantID, t.Code, t.Key, t.Box, t.Category, t.Reason, c.UserID.String()); err != nil {
			return nil, err
		}
		if err := c.Audit("update", "tax_code_setting", t.Code, p.shown[i].snapshot(), t.snapshot()); err != nil {
			return nil, err
		}
	}
	p.shown = next
	return taxSettingsScreen(next).Msg("S", "%d Zuordnungen gesichert", changed), nil
}

func (t taxSetting) snapshot() map[string]any {
	return map[string]any{"datev_key": t.Key, "vat_box": t.Box, "category": t.Category, "exemption_reason": t.Reason}
}
