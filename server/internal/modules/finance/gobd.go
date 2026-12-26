package finance

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/talvix/server/internal/gobd"
	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
)

// gobdExport ist ZGOBD: Datenträgerüberlassung für die Betriebsprüfung.
type gobdExport struct{}

func (gobdExport) Start(*txn.Ctx) (*txn.Screen, error) {
	year := today().Year() - 1
	return gobdScreen(txn.FormatDate(time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)), txn.FormatDate(time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC))), nil
}

func gobdScreen(from, to string) *txn.Screen {
	return txn.NewScreen("ZGOBD.1", "Prüferexport (GoBD)").Add(
		txn.Field{Name: "from", Label: "Zeitraum von", Type: txn.Date, Required: true, Value: from},
		txn.Field{Name: "to", Label: "Zeitraum bis", Type: txn.Date, Required: true, Value: to},
	).Fn(okExecute, "Export erzeugen", "▶", "recommended").
		Msg("I", "Der Export enthält personenbezogene Daten und das Audit-Log. Bitte nur an Berechtigte weitergeben")
}

func (gobdExport) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if in.OK != okExecute {
		return gobdScreen(in.Get("from"), in.Get("to")), nil
	}
	from, to, err := periodInput(in)
	if err != nil {
		return nil, err
	}
	company, err := master.LoadCompany(c)
	if err != nil {
		return nil, err
	}
	name := company.Name
	if name == "" {
		if err := c.Tx.QueryRow(c, `SELECT name FROM tenant WHERE id = $1`, c.TenantID).Scan(&name); err != nil {
			return nil, err
		}
	}
	info := gobd.Info{Company: name, Location: strings.TrimSpace(company.Street + " " + company.PostalCode + " " + company.City), From: from, To: to, Created: time.Now(),
		Comment: "Mandant " + c.TenantID.String() + ". Stammdaten sind der Stand bei Erstellung, Bewegungen nach Buchungsdatum, das Audit-Log reicht vom Beginn des Zeitraums bis zur Erstellung."}
	// Der Betreiber kann die DTD der Finanzverwaltung selbst bereitstellen.
	if path := os.Getenv("TALVIX_GDPDU_DTD"); path != "" {
		if info.DTD, err = os.ReadFile(path); err != nil || len(info.DTD) > 1<<20 {
			return nil, txn.Errorf("Die Datei aus TALVIX_GDPDU_DTD ist nicht lesbar oder zu groß")
		}
	}
	w := gobd.New(info)
	for _, t := range gobdTables {
		args := []any{c.TenantID}
		if strings.Contains(t.sql, "$2") {
			args = append(args, from)
		}
		if strings.Contains(t.sql, "$3") {
			args = append(args, to)
		}
		if err := w.Table(t.Table, func(emit func([]string) error) error {
			rows, err := c.Tx.Query(c, t.query(), args...)
			if err != nil {
				return err
			}
			defer rows.Close()
			values, dest := make([]string, len(t.Columns)), make([]any, len(t.Columns))
			for i := range values {
				dest[i] = &values[i]
			}
			for rows.Next() {
				if err := rows.Scan(dest...); err != nil {
					return err
				}
				if err := emit(values); err != nil {
					return err
				}
			}
			return rows.Err()
		}); err != nil {
			return nil, gobdError(err)
		}
	}
	content, files, err := w.Close()
	if err != nil {
		return nil, gobdError(err)
	}
	period := from.Format("20060102") + "_" + to.Format("20060102")
	ref, err := c.SaveExport("GoBD_Z3_"+period+".zip", "application/zip", content)
	if err != nil {
		return nil, err
	}
	if err := c.Audit("export", "gobd", period, nil, map[string]any{"name": ref.Name, "size": ref.Size, "sha256": ref.SHA256, "files": files}); err != nil {
		return nil, err
	}
	t := txn.Table{Name: "files", Title: "Inhalt des Exports", Rows: [][]string{}, Columns: []txn.Column{
		{Field: "name", Header: "Datei", Type: txn.Char, Width: 260}, {Field: "records", Header: "Datensätze", Type: txn.Dec, Width: 110, Align: "right"},
		{Field: "sha256", Header: "SHA-256", Type: txn.Char, Width: 480}}}
	for _, f := range files {
		t.Rows = append(t.Rows, []string{f.Name, fmt.Sprint(f.Records), f.SHA256})
	}
	return gobdScreen(txn.FormatDate(from), txn.FormatDate(to)).AddTable(t).AddFile(ref).
		Msg("S", "Export mit %d Dateien erzeugt", len(files)), nil
}

func gobdError(err error) error {
	if errors.Is(err, gobd.ErrTooLarge) {
		return txn.FieldErrorf("to", "Der Export ist größer als %d MB. Bitte den Zeitraum verkleinern", gobd.MaxSize>>20)
	}
	return err
}

// gobdTable ist eine Tabelle mit Abfrage: sql liefert nach „SELECT … " den Rest ab FROM,
// expr die Ausdrücke in der Reihenfolge der Spalten.
type gobdTable struct {
	gobd.Table
	expr []string
	sql  string
}

func (t gobdTable) query() string {
	out := make([]string, len(t.expr))
	for i, e := range t.expr {
		switch c := t.Columns[i]; c.Type {
		case gobd.Number:
			e = fmt.Sprintf("replace(round((%s)::numeric, %d)::text, '.', ',')", e, c.Decimals)
		case gobd.Date:
			e = "to_char(" + e + ", 'DD.MM.YYYY')"
		default:
			e = "(" + e + ")::text"
		}
		out[i] = "coalesce(" + e + ", '')"
	}
	return "SELECT " + strings.Join(out, ", ") + " " + t.sql
}

// spec ist eine Spalte in Kurzform: „*" am Anfang heißt Schlüssel, die Endung „:n" Zahl
// mit n Nachkommastellen, „:d" Datum.
type spec struct{ name, expr, description string }

func gobdDefine(file, name, description, sql string, refs []gobd.ForeignKey, columns ...spec) gobdTable {
	t := gobdTable{Table: gobd.Table{File: file, Description: description, Refs: refs}, sql: sql}
	t.Name = name
	for _, s := range columns {
		c := gobd.Column{Description: s.description}
		n, kind, _ := strings.Cut(s.name, ":")
		c.Name, c.Key = strings.CutPrefix(n, "*")
		switch kind {
		case "":
		case "d":
			c.Type = gobd.Date
		default:
			c.Type, c.Decimals = gobd.Number, int(kind[0]-'0')
		}
		t.Columns = append(t.Columns, c)
		t.expr = append(t.expr, s.expr)
	}
	return t
}

func ref(table string, columns ...string) gobd.ForeignKey {
	return gobd.ForeignKey{Columns: columns, Table: table}
}

const gobdTime = `to_char(%s AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')`

func stamp(column string) string { return fmt.Sprintf(gobdTime, column) }

// gobdTables in der Reihenfolge des Exports.
var gobdTables = []gobdTable{
	gobdDefine("konten.csv", "Konten", "Sachkonten mit DATEV-Zuordnung",
		`FROM gl_account a LEFT JOIN datev_account_map m ON m.tenant_id = a.tenant_id AND m.account_id = a.id WHERE a.tenant_id = $1 ORDER BY a.number`, nil,
		spec{"*Konto", "a.number", ""}, spec{"Bezeichnung", "a.name", ""}, spec{"Art", "a.kind", "ASSET Aktiva, LIABILITY Schulden, EQUITY Eigenkapital, REVENUE Ertrag, EXPENSE Aufwand"},
		spec{"Gesperrt", "a.blocked", ""}, spec{"DATEV_Konto", "m.datev_account", ""}, spec{"Angelegt_am", stamp("a.created_at"), "UTC"}, spec{"Angelegt_von", "a.created_by", ""}),
	gobdDefine("steuerkennzeichen.csv", "Steuerkennzeichen", "Steuerkennzeichen mit Zuordnung zu Voranmeldung und DATEV",
		`FROM tax_code t LEFT JOIN tax_code_setting s ON s.tenant_id = t.tenant_id AND s.tax_code = t.code WHERE t.tenant_id = $1 ORDER BY t.code`,
		[]gobd.ForeignKey{ref("Konten", "Steuerkonto")},
		spec{"*Kennzeichen", "t.code", ""}, spec{"Bezeichnung", "t.name", ""}, spec{"Art", "t.kind", ""}, spec{"Satz:2", "t.rate", "Prozent"}, spec{"Steuerkonto", "t.account_number", ""},
		spec{"BU_Schluessel", "s.datev_key", ""}, spec{"Kennzahl", "s.vat_box", "Umsatzsteuer-Voranmeldung"}, spec{"Kategorie", "s.category", "EN 16931"}),
	gobdDefine("partner.csv", "Partner", "Kunden und Lieferanten, aktueller Stand",
		`FROM partner p WHERE p.tenant_id = $1 ORDER BY p.role, p.number`, nil,
		spec{"*Rolle", "p.role", "CUSTOMER Kunde, SUPPLIER Lieferant"}, spec{"*Nummer", "p.number", ""}, spec{"Name", "p.name", ""}, spec{"Strasse", "p.street", ""}, spec{"PLZ", "p.postal_code", ""},
		spec{"Ort", "p.city", ""}, spec{"Land", "p.country", ""}, spec{"USt_IdNr", "p.vat_id", ""}, spec{"Steuernummer", "p.tax_number", ""}, spec{"Personenkonto", "p.datev_account", ""},
		spec{"Waehrung", "p.currency", ""}, spec{"Zahlungsziel_Tage:0", "p.net_days", ""}, spec{"Skonto_Tage:0", "p.discount_days", ""}, spec{"Skonto_Prozent:2", "p.discount_rate", ""}, spec{"Gesperrt", "p.blocked", ""}),
	gobdDefine("material.csv", "Material", "Materialstamm, aktueller Stand", `FROM material m WHERE m.tenant_id = $1 ORDER BY m.number`, nil,
		spec{"*Material", "m.number", ""}, spec{"Bezeichnung", "m.description", ""}, spec{"Art", "m.type", ""}, spec{"Einheit", "m.base_unit", ""}, spec{"Preis:2", "m.price", ""}, spec{"Waehrung", "m.currency", ""}),
	gobdDefine("preise.csv", "Preise", "Preislisten mit Staffeln, aktueller Stand",
		`FROM price_condition c JOIN material m ON m.tenant_id = c.tenant_id AND m.id = c.material_id LEFT JOIN partner p ON p.tenant_id = c.tenant_id AND p.id = c.partner_id
			WHERE c.tenant_id = $1 ORDER BY c.side, m.number, p.number, c.currency, c.valid_from, c.min_quantity`,
		[]gobd.ForeignKey{ref("Material", "Material"), ref("Partner", "Rolle", "Partner")},
		spec{"*Preis", "c.id", ""}, spec{"Seite", "c.side", "SALES Verkauf, PURCHASE Einkauf"}, spec{"Material", "m.number", ""}, spec{"Rolle", "p.role", ""}, spec{"Partner", "p.number", "leer = allgemein"},
		spec{"Waehrung", "c.currency", ""}, spec{"Gueltig_ab:d", "c.valid_from", ""}, spec{"Gueltig_bis:d", "c.valid_to", ""}, spec{"Ab_Menge:3", "c.min_quantity", ""},
		spec{"Preis_je_Einheit:2", "c.price", ""}, spec{"Angelegt_am", stamp("c.created_at"), "UTC"}, spec{"Angelegt_von", "c.created_by", ""}),
	gobdDefine("stuecklisten.csv", "Stuecklisten", "Stücklistenpositionen, aktueller Stand",
		`FROM bom_item i JOIN bom b ON b.tenant_id = i.tenant_id AND b.id = i.bom_id JOIN material e ON e.tenant_id = b.tenant_id AND e.id = b.material_id
			JOIN material m ON m.tenant_id = i.tenant_id AND m.id = i.material_id WHERE i.tenant_id = $1 ORDER BY e.number, i.pos`,
		[]gobd.ForeignKey{ref("Material", "Erzeugnis"), ref("Material", "Komponente")},
		spec{"*Erzeugnis", "e.number", ""}, spec{"*Position:0", "i.pos", ""}, spec{"Basismenge:3", "b.base_quantity", "Menge des Erzeugnisses"}, spec{"Komponente", "m.number", ""}, spec{"Menge:3", "i.quantity", "je Basismenge"},
		spec{"Ausschuss:2", "i.scrap", "Zuschlag in Prozent"}, spec{"Gueltig_ab:d", "i.valid_from", ""}, spec{"Gueltig_bis:d", "i.valid_to", ""}),
	gobdDefine("fertigungsauftraege.csv", "Fertigungsauftraege", "Fertigungsaufträge mit Bewegung im Zeitraum",
		`FROM production_order o JOIN material m ON m.tenant_id = o.tenant_id AND m.id = o.material_id WHERE o.tenant_id = $1 AND EXISTS (SELECT 1 FROM goods_movement g
			WHERE g.tenant_id = o.tenant_id AND g.production_order_id = o.id AND g.posting_date BETWEEN $2 AND $3) ORDER BY o.number`,
		[]gobd.ForeignKey{ref("Material", "Material")},
		spec{"*Fertigungsauftrag", "o.number", ""}, spec{"Material", "m.number", ""}, spec{"Menge:3", "o.quantity", ""}, spec{"Einheit", "o.unit", ""}, spec{"Start:d", "o.start_date", ""}, spec{"Ende:d", "o.due_date", ""},
		spec{"Status", "o.status", "OPEN offen, CLOSED abgeschlossen, CANCELLED storniert"}, spec{"Angelegt_am", stamp("o.created_at"), "UTC"}, spec{"Angelegt_von", "o.created_by", ""}),
	gobdDefine("belege.csv", "Belege", "Buchungsbelege nach Buchungsdatum",
		`FROM gl_document d LEFT JOIN gl_document o ON o.tenant_id = d.tenant_id AND o.id = d.reversal_of
			WHERE d.tenant_id = $1 AND d.posting_date BETWEEN $2 AND $3 ORDER BY d.fiscal_year, d.number::bigint`, nil,
		spec{"*Jahr:0", "d.fiscal_year", ""}, spec{"*Belegnummer", "d.number", ""}, spec{"Belegdatum:d", "d.document_date", ""}, spec{"Buchungsdatum:d", "d.posting_date", ""}, spec{"Referenz", "d.reference", ""},
		spec{"Text", "d.header_text", ""}, spec{"Waehrung", "d.currency", ""}, spec{"Storno_zu", "o.number || '/' || o.fiscal_year", "Belegnummer/Jahr"}, spec{"Erfasst_am", stamp("d.created_at"), "UTC"}, spec{"Erfasst_von", "d.created_by", ""}),
	gobdDefine("positionen.csv", "Positionen", "Zeilen der Buchungsbelege",
		`FROM gl_item i JOIN gl_document d ON d.tenant_id = i.tenant_id AND d.id = i.document_id JOIN gl_account a ON a.tenant_id = i.tenant_id AND a.id = i.account_id
			WHERE i.tenant_id = $1 AND d.posting_date BETWEEN $2 AND $3 ORDER BY d.fiscal_year, d.number::bigint, i.pos`,
		[]gobd.ForeignKey{ref("Belege", "Jahr", "Belegnummer"), ref("Konten", "Konto")},
		spec{"*Jahr:0", "d.fiscal_year", ""}, spec{"*Belegnummer", "d.number", ""}, spec{"*Position:0", "i.pos", ""}, spec{"Konto", "a.number", ""}, spec{"Soll_Haben", "CASE i.side WHEN 'DEBIT' THEN 'S' ELSE 'H' END", ""},
		spec{"Betrag:2", "i.amount", "immer positiv, Seite in Soll_Haben"}, spec{"Text", "i.text", ""}),
	gobdDefine("rechnungen.csv", "Rechnungen", "Ausgangs- und Eingangsrechnungen; Storno und Korrektur mit negativen Beträgen",
		`FROM invoice v JOIN partner p ON p.tenant_id = v.tenant_id AND p.id = v.partner_id LEFT JOIN gl_document g ON g.tenant_id = v.tenant_id AND g.id = v.gl_document_id
			LEFT JOIN invoice o ON o.tenant_id = v.tenant_id AND o.id = v.reversal_of
			LEFT JOIN sales_order a ON a.tenant_id = v.tenant_id AND a.id = v.sales_order_id LEFT JOIN invoice k ON k.tenant_id = a.tenant_id AND k.id = a.base_invoice_id
			WHERE v.tenant_id = $1 AND v.posting_date BETWEEN $2 AND $3 ORDER BY v.seq`,
		[]gobd.ForeignKey{ref("Partner", "Rolle", "Partner"), ref("Belege", "Jahr", "Belegnummer")},
		spec{"*Art", "v.kind", "CUSTOMER Ausgang, SUPPLIER Eingang"}, spec{"*Rechnung", "v.number", ""}, spec{"Rolle", "p.role", ""}, spec{"Partner", "p.number", ""}, spec{"Rechnungsdatum:d", "v.document_date", ""},
		spec{"Buchungsdatum:d", "v.posting_date", ""}, spec{"Referenz", "v.reference", "Rechnungsnummer des Lieferanten"}, spec{"Waehrung", "v.currency", ""}, spec{"Netto:2", "v.net", ""}, spec{"Steuer:2", "v.tax", ""},
		spec{"Brutto:2", "v.gross", ""}, spec{"Faellig:d", "v.due_date", ""}, spec{"Storno_zu", "o.number", ""}, spec{"Jahr:0", "g.fiscal_year", ""}, spec{"Belegnummer", "g.number", ""},
		spec{"Rechnungskorrektur", "v.credit_note", "true bei Gutschrift oder Retoure"}, spec{"Korrigierte_Rechnung", "k.number", ""}, spec{"Erfasst_am", stamp("v.created_at"), "UTC"}, spec{"Erfasst_von", "v.created_by", ""}),
	gobdDefine("rechnungspositionen.csv", "Rechnungspositionen", "Positionen der Rechnungen",
		`FROM invoice_item i JOIN invoice v ON v.tenant_id = i.tenant_id AND v.id = i.invoice_id LEFT JOIN material m ON m.tenant_id = i.tenant_id AND m.id = i.material_id
			WHERE i.tenant_id = $1 AND v.posting_date BETWEEN $2 AND $3 ORDER BY v.seq, i.pos`,
		[]gobd.ForeignKey{ref("Rechnungen", "Art", "Rechnung"), ref("Material", "Material"), ref("Steuerkennzeichen", "Kennzeichen")},
		spec{"*Art", "v.kind", ""}, spec{"*Rechnung", "v.number", ""}, spec{"*Position:0", "i.pos", ""}, spec{"Material", "m.number", ""}, spec{"Bezeichnung", "i.description", ""}, spec{"Menge:3", "i.quantity", ""},
		spec{"Einheit", "i.unit", ""}, spec{"Netto:2", "i.net", ""}, spec{"Kennzeichen", "i.tax_code", ""}),
	gobdDefine("rechnungssteuern.csv", "Rechnungssteuern", "Steuer je Rechnung und Kennzeichen",
		`FROM invoice_tax x JOIN invoice v ON v.tenant_id = x.tenant_id AND v.id = x.invoice_id WHERE x.tenant_id = $1 AND v.posting_date BETWEEN $2 AND $3 ORDER BY v.seq, x.tax_code`,
		[]gobd.ForeignKey{ref("Rechnungen", "Art", "Rechnung"), ref("Steuerkennzeichen", "Kennzeichen")},
		spec{"*Art", "v.kind", ""}, spec{"*Rechnung", "v.number", ""}, spec{"*Kennzeichen", "x.tax_code", ""}, spec{"Satz:2", "x.rate", "Prozent bei Buchung"}, spec{"Entgelt:2", "x.base", ""}, spec{"Steuer:2", "x.tax", ""}),
	gobdDefine("warenbewegungen.csv", "Warenbewegungen", "Wareneingänge, Warenausgänge, Retouren, Fertigung, Anfangsbestände und Bewegungen ohne Auftrag",
		`FROM goods_movement m LEFT JOIN purchase_order b ON b.tenant_id = m.tenant_id AND b.id = m.purchase_order_id LEFT JOIN sales_order s ON s.tenant_id = m.tenant_id AND s.id = m.sales_order_id
			LEFT JOIN production_order f ON f.tenant_id = m.tenant_id AND f.id = m.production_order_id
			LEFT JOIN gl_document g ON g.tenant_id = m.tenant_id AND g.id = m.gl_document_id LEFT JOIN goods_movement o ON o.tenant_id = m.tenant_id AND o.id = m.reversal_of
			WHERE m.tenant_id = $1 AND m.posting_date BETWEEN $2 AND $3 ORDER BY m.seq`, []gobd.ForeignKey{ref("Belege", "Jahr", "Belegnummer")},
		spec{"*Art", "m.kind", "RECEIPT Wareneingang, ISSUE Warenausgang, RETURN Retoure, CONSUME Entnahme und PRODUCE Zugang der Fertigung, OPENING Anfangsbestand, FREE_IN Eingang ohne Bestellung, FREE_OUT Ausgang ohne Auftrag, POS_OUT Kassenverkauf, POS_IN Kassenrückgabe"}, spec{"*Bewegung", "m.number", ""},
		spec{"Auftrag", "coalesce(b.number, s.number, f.number)", "Bestellung, Kundenauftrag oder Fertigungsauftrag"}, spec{"Buchungsdatum:d", "m.posting_date", ""},
		spec{"Referenz", "m.reference", ""}, spec{"Notiz", "m.note", "Ohne Auftrag der Grund der Buchung"}, spec{"Waehrung", "m.currency", ""}, spec{"Storno_zu", "o.number", ""}, spec{"Jahr:0", "g.fiscal_year", ""}, spec{"Belegnummer", "g.number", ""},
		spec{"Erfasst_am", stamp("m.created_at"), "UTC"}, spec{"Erfasst_von", "m.created_by", ""}),
	gobdDefine("warenbewegungspositionen.csv", "Warenbewegungspositionen", "Positionen der Warenbewegungen",
		`FROM goods_movement_item i JOIN goods_movement m ON m.tenant_id = i.tenant_id AND m.id = i.movement_id LEFT JOIN material a ON a.tenant_id = i.tenant_id AND a.id = i.material_id
			WHERE i.tenant_id = $1 AND m.posting_date BETWEEN $2 AND $3 ORDER BY m.seq, i.pos`,
		[]gobd.ForeignKey{ref("Warenbewegungen", "Art", "Bewegung"), ref("Material", "Material")},
		spec{"*Art", "m.kind", ""}, spec{"*Bewegung", "m.number", ""}, spec{"*Position:0", "i.pos", ""}, spec{"Material", "a.number", ""}, spec{"Bezeichnung", "i.description", ""}, spec{"Menge:3", "i.quantity", ""},
		spec{"Einheit", "i.unit", ""}, spec{"Wert:2", "i.value", ""}, spec{"Bestandsmenge:3", "i.stock_quantity", ""}, spec{"Bestandswert:2", "i.stock_value", ""}),
	gobdDefine("zahlungen.csv", "Zahlungen", "Ausgeglichene Rechnungen je Zahlungsbeleg",
		`FROM payment y JOIN gl_document g ON g.tenant_id = y.tenant_id AND g.id = y.gl_document_id JOIN partner p ON p.tenant_id = y.tenant_id AND p.id = y.partner_id
			WHERE y.tenant_id = $1 AND g.posting_date BETWEEN $2 AND $3 ORDER BY g.fiscal_year, g.number::bigint`,
		[]gobd.ForeignKey{ref("Belege", "Jahr", "Belegnummer"), ref("Partner", "Rolle", "Partner")},
		spec{"*Jahr:0", "g.fiscal_year", ""}, spec{"*Belegnummer", "g.number", ""}, spec{"Art", "y.kind", ""}, spec{"Rolle", "p.role", ""}, spec{"Partner", "p.number", ""}, spec{"Buchungsdatum:d", "g.posting_date", ""},
		spec{"Waehrung", "g.currency", ""}, spec{"Anzahlung:2", "y.advance", "nicht zugeordneter Teil"}, spec{"Erfasst_von", "y.created_by", ""}),
	gobdDefine("zahlungspositionen.csv", "Zahlungspositionen", "Zuordnung der Zahlungen zu Rechnungen",
		`FROM payment_item i JOIN payment y ON y.tenant_id = i.tenant_id AND y.id = i.payment_id JOIN gl_document g ON g.tenant_id = y.tenant_id AND g.id = y.gl_document_id
			JOIN invoice v ON v.tenant_id = i.tenant_id AND v.id = i.invoice_id WHERE i.tenant_id = $1 AND g.posting_date BETWEEN $2 AND $3 ORDER BY g.fiscal_year, g.number::bigint, v.seq`,
		[]gobd.ForeignKey{ref("Zahlungen", "Jahr", "Belegnummer"), ref("Rechnungen", "Art", "Rechnung")},
		spec{"*Jahr:0", "g.fiscal_year", ""}, spec{"*Belegnummer", "g.number", ""}, spec{"*Art", "v.kind", ""}, spec{"*Rechnung", "v.number", ""}, spec{"Ausgeglichen:2", "i.amount", "einschließlich Skonto"}, spec{"Skonto:2", "i.discount", ""}),
	gobdDefine("kassenumsaetze.csv", "Kassenumsaetze", "Vom Kassensystem gemeldete Umsätze nach Verkaufsdatum; die Einzelaufzeichnungen führt die Kasse",
		`FROM pos_sale s LEFT JOIN gl_document g ON g.tenant_id = s.tenant_id AND g.id = s.gl_document_id LEFT JOIN goods_movement a ON a.tenant_id = s.tenant_id AND a.id = s.issue_id
			LEFT JOIN goods_movement r ON r.tenant_id = s.tenant_id AND r.id = s.return_id WHERE s.tenant_id = $1 AND s.sold_on BETWEEN $2 AND $3 ORDER BY s.seq`,
		[]gobd.ForeignKey{ref("Belege", "Jahr", "Belegnummer")},
		spec{"*Kasse", "s.register", ""}, spec{"*Bon", "s.receipt", "Bon- oder Abschlussnummer der Kasse"}, spec{"Verkauft_am:d", "s.sold_on", ""}, spec{"Brutto:2", "s.gross", ""},
		spec{"Status", "s.status", "OPEN offen, POSTED gebucht, REVERSED storniert, DISCARDED verworfen"}, spec{"Hinweis", "s.message", "Hinderungsgrund oder Grund des Verwerfens"}, spec{"Quelle", "s.source", "API oder FILE"},
		spec{"Jahr:0", "g.fiscal_year", ""}, spec{"Belegnummer", "g.number", ""}, spec{"Warenausgang", "a.number", ""}, spec{"Ruecknahme", "r.number", ""},
		spec{"Erfasst_am", stamp("s.created_at"), "UTC"}, spec{"Erfasst_von", "s.created_by", ""}),
	gobdDefine("kassenpositionen.csv", "Kassenpositionen", "Positionen der Kassenumsätze",
		`FROM pos_sale_item i JOIN pos_sale s ON s.tenant_id = i.tenant_id AND s.id = i.sale_id WHERE i.tenant_id = $1 AND s.sold_on BETWEEN $2 AND $3 ORDER BY s.seq, i.pos`,
		[]gobd.ForeignKey{ref("Kassenumsaetze", "Kasse", "Bon")},
		spec{"*Kasse", "s.register", ""}, spec{"*Bon", "s.receipt", ""}, spec{"*Position:0", "i.pos", ""}, spec{"Code", "i.code", "Barcode oder Materialnummer"}, spec{"Bezeichnung", "i.description", ""},
		spec{"Menge:3", "i.quantity", "Rückgabe negativ"}, spec{"Brutto:2", "i.gross", ""}, spec{"Steuersatz:2", "i.tax_rate", "Prozent"}),
	gobdDefine("kassenzahlungen.csv", "Kassenzahlungen", "Zahlarten der Kassenumsätze",
		`FROM pos_sale_payment y JOIN pos_sale s ON s.tenant_id = y.tenant_id AND s.id = y.sale_id WHERE y.tenant_id = $1 AND s.sold_on BETWEEN $2 AND $3 ORDER BY s.seq, y.method`,
		[]gobd.ForeignKey{ref("Kassenumsaetze", "Kasse", "Bon")},
		spec{"*Kasse", "s.register", ""}, spec{"*Bon", "s.receipt", ""}, spec{"*Zahlart", "y.method", "CASH bar, CARD Karte"}, spec{"Betrag:2", "y.amount", ""}),
	gobdDefine("kassensteuern.csv", "Kassensteuern", "Steuer je gebuchtem Kassenumsatz und Kennzeichen",
		`FROM pos_sale_tax x JOIN pos_sale s ON s.tenant_id = x.tenant_id AND s.id = x.sale_id WHERE x.tenant_id = $1 AND s.sold_on BETWEEN $2 AND $3 ORDER BY s.seq, x.tax_code`,
		[]gobd.ForeignKey{ref("Kassenumsaetze", "Kasse", "Bon"), ref("Steuerkennzeichen", "Kennzeichen")},
		spec{"*Kasse", "s.register", ""}, spec{"*Bon", "s.receipt", ""}, spec{"*Kennzeichen", "x.tax_code", ""}, spec{"Satz:2", "x.rate", "Prozent bei Buchung"}, spec{"Entgelt:2", "x.base", ""}, spec{"Steuer:2", "x.tax", ""}),
	gobdDefine("anlagen.csv", "Anlagen", "Archivierte Dateien zu Belegen; die Dateien selbst sind in TALVIX am Beleg abrufbar",
		`FROM document_attachment a JOIN stored_file f ON f.tenant_id = a.tenant_id AND f.id = a.file_id LEFT JOIN invoice v ON v.tenant_id = a.tenant_id AND v.id = a.invoice_id
			LEFT JOIN gl_document g ON g.tenant_id = a.tenant_id AND g.id = a.gl_document_id
			WHERE a.tenant_id = $1 AND coalesce(g.posting_date, v.posting_date) BETWEEN $2 AND $3 ORDER BY a.created_at, a.id`,
		[]gobd.ForeignKey{ref("Belege", "Jahr", "Belegnummer")},
		spec{"*Anlage", "a.id", ""}, spec{"Jahr:0", "g.fiscal_year", ""}, spec{"Belegnummer", "g.number", ""}, spec{"Rechnung", "v.number", ""}, spec{"Art", "a.kind", ""}, spec{"Dateiname", "f.name", ""},
		spec{"Bytes:0", "f.size", ""}, spec{"SHA256", "a.sha256", ""}, spec{"Abgelegt_am", stamp("a.created_at"), "UTC"}, spec{"Abgelegt_von", "a.created_by", ""}),
	gobdDefine("auditlog.csv", "Auditlog", "Änderungsprotokoll mit Hash-Kette",
		`FROM audit_log l WHERE l.tenant_id = $1 AND l.created_at >= $2 ORDER BY l.id`, nil,
		spec{"*Eintrag:0", "l.id", ""}, spec{"Zeitpunkt", stamp("l.created_at"), "UTC"}, spec{"Benutzer", "l.actor", ""}, spec{"Aktion", "l.action", ""}, spec{"Objektart", "l.obj_type", ""}, spec{"Objekt", "l.obj_id", ""},
		spec{"Alt", "l.old_value", "JSON"}, spec{"Neu", "l.new_value", "JSON"}, spec{"Hash_vorher", "l.prev_hash", ""}, spec{"Hash", "l.hash", "SHA-256"}, spec{"Hash_Version:0", "l.hash_version", ""}),
}
