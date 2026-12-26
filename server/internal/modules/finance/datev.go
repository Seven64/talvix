package finance

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/datev"
	"github.com/talvix/server/internal/files"
	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
)

const (
	okConfig   = "CONFIG"
	okAccounts = "ACCOUNTS"
	okSuggest  = "SUGGEST"
	okNumbers  = "ASSIGN"

	csvMime = "text/csv"
)

// datevSuggestions sind Vorschläge für den Startkontenplan. Konten mit Automatik sind
// ausgelassen, weil DATEV dort die Steuer selbst rechnet und mehrere Sätze nicht gehen.
var datevSuggestions = map[string]map[string]string{
	"SKR03": {"1010": "1000", "1020": "1200", "1030": "1360", "1110": "1410", "1150": "1570", "1160": "1510", "1310": "3980", "1510": "410", "2010": "1610", "2050": "1770",
		"2060": "1710", "2110": "1792", "2510": "630", "3010": "800", "3020": "860", "4010": "8200", "4020": "8730", "4510": "2700", "5010": "3200", "5020": "3960",
		"5030": "3730", "5110": "4100", "5210": "4210", "5910": "4900",
		"3090": "9000", "1320": "7050"},
	"SKR04": {"1010": "1600", "1020": "1800", "1030": "1460", "1110": "1210", "1150": "1400", "1160": "1180", "1310": "1140", "1510": "635", "2010": "3310", "2050": "3800",
		"2060": "3250", "2110": "3630", "2510": "3150", "3010": "2900", "3020": "2970", "4010": "4200", "4020": "4730", "4510": "4830", "5010": "5200", "5020": "5880",
		"5030": "5730", "5110": "6000", "5210": "6310", "5910": "6300",
		"3090": "9000", "1320": "1050"},
}

// datevAutomatic sind bekannte Bereiche von Automatikkonten (erste drei Stellen bei vier).
var datevAutomatic = map[string][]string{
	"SKR03": {"830", "840", "330", "340"},
	"SKR04": {"430", "440", "530", "540"},
}

type datevConfig struct {
	Consultant, Client int
	YearStart          string // MMTT
	Length             int
	Chart              string
	known              bool
}

func loadDatevConfig(c *txn.Ctx) (datevConfig, error) {
	d := datevConfig{YearStart: "0101", Length: 4, Chart: "SKR03"}
	err := c.Tx.QueryRow(c, `SELECT consultant, client, year_start, account_length, chart FROM datev_config WHERE tenant_id = $1`, c.TenantID).
		Scan(&d.Consultant, &d.Client, &d.YearStart, &d.Length, &d.Chart)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, nil
	}
	d.known = true
	return d, err
}

func (d datevConfig) snapshot() any {
	if !d.known {
		return nil
	}
	return map[string]any{"consultant": d.Consultant, "client": d.Client, "year_start": d.YearStart, "account_length": d.Length, "chart": d.Chart}
}

// scale passt vierstellige Konten an die Sachkontenlänge an (8200 → 82000 bei fünf Stellen).
func (d datevConfig) scale() (n int64) {
	n = 1
	for range d.Length - 4 {
		n *= 10
	}
	return n
}

// fiscalYear liefert den Beginn des Wirtschaftsjahres, in dem day liegt.
func (d datevConfig) fiscalYear(day time.Time) time.Time {
	month, _ := strconv.Atoi(d.YearStart[:2])
	start := time.Date(day.Year(), time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	if start.After(day) {
		start = start.AddDate(-1, 0, 0)
	}
	return start
}

// checkAccount prüft ein Sachkonto gegen Länge und Automatik.
func (d datevConfig) checkAccount(number, account string) error {
	if !datevAccount.MatchString(account) || len(account) > d.Length {
		return txn.Errorf("Konto %s: Das DATEV-Konto hat höchstens %d Ziffern und beginnt nicht mit 0", number, d.Length)
	}
	if len(account) == d.Length && slices.Contains(datevAutomatic[d.Chart], account[:3]) {
		return txn.Errorf("Konto %s: %s ist in %s ein Automatikkonto. Bitte ein Konto ohne Automatik wählen, die Steuer steuert der BU-Schlüssel", number, account, d.Chart)
	}
	return nil
}

var datevAccount = regexp.MustCompile(`^[1-9][0-9]{0,7}$`)

type accountMapping struct {
	ID                  uuid.UUID
	Number, Name, Datev string
}

func loadAccountMap(c *txn.Ctx) ([]accountMapping, error) {
	rows, err := c.Tx.Query(c, `SELECT a.id, a.number, a.name, coalesce(m.datev_account, '') FROM gl_account a
		LEFT JOIN datev_account_map m ON m.tenant_id = a.tenant_id AND m.account_id = a.id WHERE a.tenant_id = $1 ORDER BY a.number`, c.TenantID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[accountMapping])
}

type datevView int

const (
	datevMain datevView = iota
	datevSettings
	datevAccounts
)

// datevExport ist ZDATEV.
type datevExport struct {
	view     datevView
	fields   map[string]string // Auswahl der Hauptmaske
	config   datevConfig
	accounts []accountMapping // angezeigte Kontenzuordnung
}

func (p *datevExport) Start(c *txn.Ctx) (*txn.Screen, error) {
	if _, err := loadTaxSettings(c); err != nil { // legt die Vorgaben der BU-Schlüssel an
		return nil, err
	}
	// Vorgabe ist der letzte abgeschlossene Monat.
	first := today().AddDate(0, 0, 1-today().Day())
	p.fields = map[string]string{"from": txn.FormatDate(first.AddDate(0, -1, 0)), "to": txn.FormatDate(first.AddDate(0, 0, -1)), "closing": "N", "lock": "N"}
	return p.main(c)
}

func (p *datevExport) main(c *txn.Ctx) (*txn.Screen, error) {
	d, err := loadDatevConfig(c)
	if err != nil {
		return nil, err
	}
	choice := func(name, label string) txn.Field {
		return txn.Field{Name: name, Label: label, Type: txn.Select, Required: true, Value: p.fields[name], Options: []txn.Option{{Value: "N", Text: txn.T("Nein")}, {Value: "J", Text: txn.T("Ja")}}}
	}
	s := txn.NewScreen("ZDATEV.1", "DATEV-Export").Add(
		txn.Field{Name: "from", Label: "Zeitraum von", Type: txn.Date, Required: true, Value: p.fields["from"]},
		txn.Field{Name: "to", Label: "Zeitraum bis", Type: txn.Date, Required: true, Value: p.fields["to"]},
		choice("closing", "Abschlussbuchungen einschließen"), choice("lock", "Festschreiben"),
	).Fn(okExecute, "Export erzeugen", "▶", "recommended").Fn(okConfig, "Einstellungen", "⚙", "").Fn(okAccounts, "Konten zuordnen", "🔀", "").
		Fn(okNumbers, "Personenkonten vergeben", "🔢", "")
	if d.known {
		s.Add(show("consultant", "Beraternummer", txn.Char, strconv.Itoa(d.Consultant)), show("client", "Mandantennummer", txn.Char, strconv.Itoa(d.Client)),
			show("chart", "Kontenrahmen", txn.Char, d.Chart))
	} else {
		s.Msg("I", "Bitte zuerst unter „Einstellungen“ Berater- und Mandantennummer eintragen")
	}
	p.view, p.config = datevMain, d
	return s, nil
}

func (p *datevExport) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	switch {
	case in.OK == txn.OKBack:
		return p.main(c)
	case p.view == datevSettings:
		return p.configInput(c, in)
	case p.view == datevAccounts:
		return p.accountInput(c, in)
	}
	p.fields = map[string]string{"from": in.Get("from"), "to": in.Get("to"), "closing": in.Get("closing"), "lock": in.Get("lock")}
	switch in.OK {
	case okConfig:
		p.view = datevSettings
		return configScreen(p.config), nil
	case okAccounts:
		if !p.config.known {
			return nil, txn.Errorf("Bitte zuerst unter „Einstellungen“ Berater- und Mandantennummer eintragen")
		}
		list, err := loadAccountMap(c)
		if err != nil {
			return nil, err
		}
		// Zeilen ohne Zuordnung zuerst: Mehr als maxItems zeigt die Laufzeit nicht an.
		slices.SortStableFunc(list, func(a, b accountMapping) int { return cmp.Compare(min(len(a.Datev), 1), min(len(b.Datev), 1)) })
		p.view, p.accounts = datevAccounts, list[:min(len(list), maxItems)]
		return p.accountScreen(p.accounts, len(list)), nil
	case okNumbers:
		n, err := master.AssignAccounts(c)
		if err != nil {
			return nil, err
		}
		s, err := p.main(c)
		if err != nil {
			return nil, err
		}
		return s.Msg("S", "%d Personenkonten vergeben", n), nil
	case okExecute:
		return p.export(c, in)
	}
	return p.main(c)
}

func configScreen(d datevConfig) *txn.Screen {
	number := func(v int) string {
		if v == 0 {
			return ""
		}
		return strconv.Itoa(v)
	}
	return txn.NewScreen("ZDATEV.2", "DATEV-Einstellungen").WithBack().Add(
		txn.Field{Name: "consultant", Label: "Beraternummer", Type: txn.Numc, Length: 7, Required: true, Value: number(d.Consultant)},
		txn.Field{Name: "client", Label: "Mandantennummer", Type: txn.Numc, Length: 5, Required: true, Value: number(d.Client)},
		txn.Field{Name: "chart", Label: "Kontenrahmen", Type: txn.Select, Required: true, Value: d.Chart, Options: []txn.Option{{Value: "SKR03", Text: "SKR03"}, {Value: "SKR04", Text: "SKR04"}}},
		txn.Field{Name: "year_month", Label: "Wirtschaftsjahr beginnt im Monat", Type: txn.Numc, Length: 2, Required: true, Value: d.YearStart[:2]},
		txn.Field{Name: "account_length", Label: "Sachkontenlänge", Type: txn.Numc, Length: 1, Required: true, Value: strconv.Itoa(d.Length)},
	).Fn(txn.OKSave, "Sichern", "💾", "recommended")
}

func (p *datevExport) configInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	d := datevConfig{Chart: in.Get("chart"), known: true}
	month := 0
	for _, f := range []struct {
		name, label string
		from, to    int
		target      *int
	}{{"consultant", "Beraternummer", 1001, 9999999, &d.Consultant}, {"client", "Mandantennummer", 1, 99999, &d.Client},
		{"year_month", "Wirtschaftsjahr beginnt im Monat", 1, 12, &month}, {"account_length", "Sachkontenlänge", 4, 8, &d.Length}} {
		n, err := strconv.Atoi(in.Get(f.name))
		if err != nil || n < f.from || n > f.to {
			return nil, txn.FieldErrorf(f.name, "%s: bitte eine Zahl von %d bis %d angeben", txn.Label(f.label), f.from, f.to)
		}
		*f.target = n
	}
	d.YearStart = fmt.Sprintf("%02d01", month)
	if datevSuggestions[d.Chart] == nil {
		return nil, txn.FieldErrorf("chart", "%s: bitte einen Wert aus der Liste wählen", txn.Label("Kontenrahmen"))
	}
	if in.OK != txn.OKSave {
		return configScreen(d).Msg("I", "Änderungen sind noch nicht gesichert"), nil
	}
	before, err := loadDatevConfig(c)
	if err != nil {
		return nil, err
	}
	if _, err := c.Tx.Exec(c, `INSERT INTO datev_config (tenant_id, consultant, client, year_start, account_length, chart, changed_by) VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (tenant_id) DO UPDATE SET consultant = EXCLUDED.consultant, client = EXCLUDED.client, year_start = EXCLUDED.year_start,
			account_length = EXCLUDED.account_length, chart = EXCLUDED.chart, changed_at = now(), changed_by = EXCLUDED.changed_by`,
		c.TenantID, d.Consultant, d.Client, d.YearStart, d.Length, d.Chart, c.UserID.String()); err != nil {
		return nil, err
	}
	if err := c.Audit("update", "datev_config", c.TenantID.String(), before.snapshot(), d.snapshot()); err != nil {
		return nil, err
	}
	s, err := p.main(c)
	if err != nil {
		return nil, err
	}
	if before.known && (before.Chart != d.Chart || before.Length != d.Length) {
		s.Msg("W", "Kontenrahmen oder Sachkontenlänge wurde geändert. Bitte die Kontenzuordnung prüfen")
	}
	return s.Msg("S", "Einstellungen gesichert"), nil
}

func (p *datevExport) accountScreen(list []accountMapping, total int) *txn.Screen {
	t := txn.Table{Name: "accounts", Title: "Kontenzuordnung", Editable: true, FixedRows: true, Rows: [][]string{}, Columns: []txn.Column{
		{Field: "number", Header: "Konto", Type: txn.Char, Width: 110}, {Field: "name", Header: "Bezeichnung", Type: txn.Char, Width: 280},
		{Field: "datev", Header: "DATEV-Konto", Type: txn.Numc, Width: 130, Editable: true, Length: 8}}}
	for _, a := range list {
		t.Rows = append(t.Rows, []string{a.Number, a.Name, a.Datev})
	}
	s := txn.NewScreen("ZDATEV.3", "Konten zuordnen").WithBack().AddTable(t).Fn(txn.OKSave, "Sichern", "💾", "recommended").Fn(okSuggest, "Vorschläge eintragen", "✎", "")
	if total > len(list) {
		s.Msg("I", "Es werden %d von %d Konten gezeigt, nicht zugeordnete zuerst", len(list), total)
	}
	return s
}

func (p *datevExport) accountInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	next := slices.Clone(p.accounts)
	for i := range next {
		next[i].Datev = ""
	}
	for _, r := range in.Rows["accounts"] {
		n, err := strconv.Atoi(r[txn.RowNo])
		if err != nil || n < 1 || n > len(next) {
			return nil, txn.Errorf("Zeile nicht gefunden")
		}
		if next[n-1].Datev = r["datev"]; r["datev"] != "" {
			if err := p.config.checkAccount(next[n-1].Number, r["datev"]); err != nil {
				return nil, err
			}
		}
	}
	if in.OK == okSuggest {
		count := 0
		for i, a := range next {
			if v := datevSuggestions[p.config.Chart][a.Number]; v != "" && a.Datev == "" {
				n, _ := strconv.ParseInt(v, 10, 64)
				next[i].Datev = strconv.FormatInt(n*p.config.scale(), 10)
				count++
			}
		}
		return p.accountScreen(next, len(next)).Msg("I", "%d Vorschläge für %s eingetragen, noch nicht gesichert. Bitte mit dem Steuerberater abstimmen", count, p.config.Chart), nil
	}
	if in.OK != txn.OKSave {
		return p.accountScreen(next, len(next)).Msg("I", "Änderungen sind noch nicht gesichert"), nil
	}
	before, after := map[string]string{}, map[string]string{}
	for i, a := range next {
		if a.Datev == p.accounts[i].Datev {
			continue
		}
		before[a.Number], after[a.Number] = p.accounts[i].Datev, a.Datev
		var err error
		if a.Datev == "" {
			_, err = c.Tx.Exec(c, `DELETE FROM datev_account_map WHERE tenant_id = $1 AND account_id = $2`, c.TenantID, a.ID)
		} else {
			_, err = c.Tx.Exec(c, `INSERT INTO datev_account_map (tenant_id, account_id, datev_account, changed_by) VALUES ($1,$2,$3,$4)
				ON CONFLICT (tenant_id, account_id) DO UPDATE SET datev_account = EXCLUDED.datev_account, changed_at = now(), changed_by = EXCLUDED.changed_by`,
				c.TenantID, a.ID, a.Datev, c.UserID.String())
		}
		if err != nil {
			return nil, err
		}
	}
	if len(after) > 0 {
		if err := c.Audit("update", "datev_account_map", c.TenantID.String(), before, after); err != nil {
			return nil, err
		}
	}
	p.accounts = next
	return p.accountScreen(next, len(next)).Msg("S", "%d Zuordnungen gesichert", len(after)), nil
}

// periodInput liest und prüft einen Zeitraum aus den Feldern from und to.
func periodInput(in txn.Input) (from, to time.Time, err error) {
	if from, err = parseDate(in, "from", "Zeitraum von"); err != nil {
		return
	}
	if to, err = parseDate(in, "to", "Zeitraum bis"); err != nil {
		return
	}
	if to.Before(from) {
		err = txn.FieldErrorf("to", "Das Ende des Zeitraums liegt vor dem Anfang")
	}
	return
}

// datevBatch ist der umgesetzte Zeitraum.
type datevBatch struct {
	rows              []datev.Row
	missing           []missing
	documents, direct int
	neutral           []string // Belege
	unresolved        []string
	foreign, closings int
}

// buildDatev setzt alle Belege des Zeitraums um, ohne etwas zu speichern.
func buildDatev(c *txn.Ctx, d datevConfig, from, to time.Time, closing bool) (out datevBatch, err error) {
	settings, err := loadTaxSettings(c)
	if err != nil {
		return out, err
	}
	accounts, err := loadAccountMap(c)
	if err != nil {
		return out, err
	}
	m := &datevMap{accounts: map[string]string{}, names: map[string]string{}, taxes: map[string]taxSetting{}, scale: d.scale(), missing: map[missing]bool{}}
	for _, a := range accounts {
		m.names[a.Number] = a.Name
		if a.Datev != "" && d.checkAccount(a.Number, a.Datev) == nil { // nach geänderter Einstellung ungültig: wie fehlend
			m.accounts[a.Number] = a.Datev
		}
	}
	for _, t := range settings {
		m.taxes[t.Code] = t
	}
	docs, err := loadLedger(c, from, to, "EUR")
	if err != nil {
		return out, err
	}
	for _, doc := range docs {
		if doc.Closing && !closing {
			out.closings++
			continue
		}
		out.documents++
		r := datev.Convert(m.document(doc))
		for _, x := range r.Rows {
			if max(x.Amount, -x.Amount) > datev.MaxAmount {
				return out, txn.Errorf("Beleg %s: Der Betrag ist für eine DATEV-Buchung zu groß", doc.key())
			}
		}
		out.rows = append(out.rows, r.Rows...)
		out.direct += r.Direct
		if r.Neutral > 0 {
			out.neutral = append(out.neutral, doc.key())
		}
		if doc.unresolved {
			out.unresolved = append(out.unresolved, doc.key())
		}
	}
	out.missing = slices.SortedFunc(maps.Keys(m.missing), func(a, b missing) int {
		return cmp.Or(cmp.Compare(a.kind, b.kind), cmp.Compare(a.number, b.number))
	})
	return out, c.Tx.QueryRow(c, `SELECT count(*) FROM gl_document WHERE tenant_id = $1 AND posting_date BETWEEN $2 AND $3 AND currency <> 'EUR'`,
		c.TenantID, from, to).Scan(&out.foreign)
}

// listed kürzt eine Aufzählung für Meldungen.
func listed(keys []string) string {
	if len(keys) > 10 {
		return strings.Join(keys[:10], ", ") + " …"
	}
	return strings.Join(keys, ", ")
}

func (p *datevExport) export(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	d := p.config
	if !d.known {
		return nil, txn.Errorf("Bitte zuerst unter „Einstellungen“ Berater- und Mandantennummer eintragen")
	}
	from, to, err := periodInput(in)
	if err != nil {
		return nil, err
	}
	year := d.fiscalYear(from)
	if !to.Before(year.AddDate(1, 0, 0)) {
		return nil, txn.FieldErrorf("to", "Ein Buchungsstapel muss innerhalb eines Wirtschaftsjahres liegen")
	}
	b, err := buildDatev(c, d, from, to, in.Get("closing") == "J")
	if err != nil {
		return nil, err
	}
	s, err := p.main(c)
	if err != nil {
		return nil, err
	}
	if len(b.missing) > 0 {
		t := txn.Table{Name: "missing", Title: "Fehlende Zuordnungen", Rows: [][]string{}, Columns: []txn.Column{
			{Field: "kind", Header: "Art", Type: txn.Char, Width: 150}, {Field: "number", Header: "Nummer", Type: txn.Char, Width: 120}, {Field: "name", Header: "Bezeichnung", Type: txn.Char, Width: 280}}}
		for _, m := range b.missing {
			t.Rows = append(t.Rows, []string{m.kind, m.number, m.name})
		}
		return s.AddTable(t).Msg("E", "Es wurde nichts exportiert: %d Zuordnungen fehlen. Konten und Personenkonten hier zuordnen, Steuerkennzeichen in FTXP", len(b.missing)), nil
	}
	if len(b.rows) == 0 {
		return s.Msg("I", "In diesem Zeitraum gibt es keine Buchungen in EUR"), nil
	}
	if len(b.rows) > datev.MaxRows {
		return nil, txn.FieldErrorf("to", "Der Zeitraum hat mehr als %d Buchungszeilen. Bitte verkleinern", datev.MaxRows)
	}
	period := from.Format("20060102") + "_" + to.Format("20060102")
	h := datev.Header{Created: time.Now(), Consultant: d.Consultant, Client: d.Client, YearStart: year, AccountLength: d.Length, From: from, To: to,
		Name: "TALVIX " + from.Format("02.01.06") + "-" + to.Format("02.01.06"), Lock: in.Get("lock") == "J", Chart: d.Chart}
	bookings, err := datev.Bookings(h, b.rows)
	if err != nil {
		return nil, err
	}
	partners, err := datevPartners(c, d)
	if err != nil {
		return nil, err
	}
	labels, err := datevLabels(c)
	if err != nil {
		return nil, err
	}
	var refs []files.Ref
	audit := []map[string]any{}
	for _, f := range []struct {
		name    string
		content []byte
	}{{"EXTF_Buchungsstapel_" + period + ".csv", bookings}, {"EXTF_Debitoren_Kreditoren.csv", datev.Partners(h, partners)}, {"EXTF_Kontenbeschriftungen.csv", datev.Labels(h, labels)}} {
		ref, err := c.SaveExport(f.name, csvMime, f.content)
		if err != nil {
			return nil, err
		}
		refs = append(refs, ref)
		audit = append(audit, map[string]any{"name": ref.Name, "size": ref.Size, "sha256": ref.SHA256})
	}
	if err := c.Audit("export", "datev", period, nil, map[string]any{"documents": b.documents, "rows": len(b.rows), "locked": h.Lock, "closings_skipped": b.closings,
		"foreign_currency_skipped": b.foreign, "files": audit}); err != nil {
		return nil, err
	}
	s.AddFile(refs...).Msg("S", "%d Belege in %d Buchungszeilen exportiert", b.documents, len(b.rows))
	if b.foreign > 0 {
		s.Msg("W", "%d Belege in Fremdwährung sind nicht enthalten, weil TALVIX keine Umrechnungskurse führt", b.foreign)
	}
	if b.closings > 0 {
		s.Msg("I", "%d Abschlussbuchungen sind nicht enthalten. DATEV trägt Salden selbst vor", b.closings)
	}
	if b.direct > 0 {
		s.Msg("W", "%d Steuerbeträge sind ohne BU-Schlüssel direkt auf das Steuerkonto gebucht, weil sie sich nicht centgenau aus dem Bruttobetrag ergeben oder kein Schlüssel zugeordnet ist", b.direct)
	}
	if len(b.unresolved) > 0 {
		s.Msg("W", "Skonto ohne gespeicherte Aufteilung nach Steuersätzen, direkt gebucht: %s", listed(b.unresolved))
	}
	if len(b.neutral) > 0 {
		s.Msg("W", "Beträge, die sich auf demselben DATEV-Konto aufheben, sind nicht enthalten: %s", listed(b.neutral))
	}
	return s, nil
}

func datevPartners(c *txn.Ctx, d datevConfig) ([]datev.Partner, error) {
	rows, err := c.Tx.Query(c, `SELECT datev_account, name, street, postal_code, city, country, email, vat_id, tax_number, number, role = 'CUSTOMER',
			net_days, discount_days, (discount_rate*100)::bigint
		FROM partner WHERE tenant_id = $1 AND datev_account <> '' ORDER BY datev_account`, c.TenantID)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[datev.Partner])
	m := datevMap{scale: d.scale()}
	for i := range list {
		list[i].Account = m.personal(list[i].Account)
	}
	return list, err
}

func datevLabels(c *txn.Ctx) ([]datev.Label, error) {
	rows, err := c.Tx.Query(c, `SELECT DISTINCT ON (length(m.datev_account), m.datev_account) m.datev_account, a.name FROM datev_account_map m
		JOIN gl_account a ON a.tenant_id = m.tenant_id AND a.id = m.account_id WHERE m.tenant_id = $1
		ORDER BY length(m.datev_account), m.datev_account, a.number`, c.TenantID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[datev.Label])
}
