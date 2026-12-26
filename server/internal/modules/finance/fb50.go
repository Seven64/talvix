package finance

import (
	"regexp"
	"slices"
	"strconv"

	"github.com/talvix/server/internal/txn"
)

const (
	okAccountNew   = "ACCOUNT_NEW"
	okAccountsInit = "ACCOUNTS_INIT"
	okAccountsAdd  = "ACCOUNTS_ADD"

	maxItems = 500 // Obergrenze der Laufzeit je Tabelle
)

var accountNumber = regexp.MustCompile(`^[0-9]{4,10}$`)

// Eigener, neutraler Startkontenplan (keinem veröffentlichten Kontenrahmen entnommen).
var starterAccounts = []struct{ number, name, kind string }{
	{"1010", "Kasse", "ASSET"},
	{"1020", "Bank", "ASSET"},
	{"1030", "Kartenzahlungen unterwegs", "ASSET"},
	{"1110", "Forderungen an Kunden", "ASSET"},
	{"1150", "Vorsteuer", "ASSET"},
	{"1160", "Geleistete Anzahlungen", "ASSET"},
	{"1310", "Warenbestand", "ASSET"},
	{"1320", "Fertigung in Arbeit", "ASSET"},
	{"1510", "Betriebsausstattung", "ASSET"},
	{"2010", "Verbindlichkeiten an Lieferanten", "LIABILITY"},
	{"2050", "Umsatzsteuer", "LIABILITY"},
	{"2060", "Erhaltene Anzahlungen", "LIABILITY"},
	{"2110", "WE/RE-Verrechnung", "LIABILITY"},
	{"2510", "Darlehen", "LIABILITY"},
	{"3010", "Eigenkapital", "EQUITY"},
	{"3020", "Ergebnisvortrag", "EQUITY"},
	{"3090", "Eröffnungskonto", "EQUITY"},
	{"4010", "Umsatzerlöse", "REVENUE"},
	{"4020", "Gewährte Skonti", "REVENUE"},
	{"4510", "Sonstige Erträge", "REVENUE"},
	{"5010", "Materialaufwand", "EXPENSE"},
	{"5020", "Preisdifferenzen", "EXPENSE"},
	{"5030", "Erhaltene Skonti", "EXPENSE"},
	{"5110", "Personalaufwand", "EXPENSE"},
	{"5210", "Miete", "EXPENSE"},
	{"5910", "Sonstiger Aufwand", "EXPENSE"},
}

// draft sind die Eingaben der Belegmaske, wie sie angezeigt werden.
type draft struct {
	fields map[string]string
	rows   []map[string]string
}

func emptyDraft() draft {
	d := txn.FormatDate(today())
	return draft{fields: map[string]string{"document_date": d, "posting_date": d, "currency": "EUR",
		"sum_debit": money(0), "sum_credit": money(0), "difference": money(0)}}
}

// entry ist FB50.
type entry struct {
	inAccount bool  // Maske „Konto anlegen" ist offen
	saved     draft // Belegeingaben währenddessen
}

func (p *entry) Start(c *txn.Ctx) (*txn.Screen, error) { return entryForm(c, emptyDraft()) }

func (p *entry) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if p.inAccount {
		return p.accountInput(c, in)
	}
	d := draft{in.Fields, in.Rows["items"]}
	switch in.OK {
	case okAccountNew:
		p.saved, p.inAccount = d, true
		return accountForm(map[string]string{}), nil
	case okAccountsInit:
		created, err := createStarterAccounts(c)
		if err != nil {
			return nil, err
		}
		s, err := entryForm(c, d)
		if err != nil {
			return nil, err
		}
		if !created {
			return s.Msg("I", "Es sind bereits Konten vorhanden, es wurde nichts angelegt"), nil
		}
		return s.Msg("S", "Startkontenplan mit %d Konten angelegt", len(starterAccounts)), nil
	}

	if in.OK == okAccountsAdd {
		n, err := addPostingAccounts(c)
		if err != nil {
			return nil, err
		}
		s, err := entryForm(c, d)
		if err != nil {
			return nil, err
		}
		return s.Msg("S", "%d Standardkonten ergänzt", n), nil
	}

	doc, err := checkEntry(c, in)
	if err != nil {
		return nil, err
	}
	debit, credit := doc.sums()
	if in.OK == txn.OKSave {
		if len(doc.Lines) < 2 {
			return nil, txn.Errorf("Ein Beleg braucht mindestens zwei Positionen")
		}
		if debit != credit {
			return nil, txn.Errorf("Soll und Haben sind nicht ausgeglichen: Differenz %s %s", money(debit-credit), doc.Currency)
		}
		if err := post(c, &doc); err != nil {
			return nil, err
		}
		s, err := entryForm(c, emptyDraft())
		if err != nil {
			return nil, err
		}
		return s.Msg("S", "Beleg %s wurde gebucht", doc.key()), nil
	}

	d.fields["document_date"], d.fields["posting_date"] = txn.FormatDate(doc.DocumentDate), txn.FormatDate(doc.PostingDate)
	d.fields["sum_debit"], d.fields["sum_credit"], d.fields["difference"] = money(debit), money(credit), money(debit-credit)
	for i, l := range doc.Lines {
		d.rows[i] = map[string]string{"account": l.Account, "name": l.Name, "debit": amountOrEmpty(l.Debit),
			"credit": amountOrEmpty(l.Credit), "text": l.Text}
	}
	s, err := entryForm(c, d)
	if err != nil {
		return nil, err
	}
	switch {
	case debit != credit:
		s.Msg("W", "Soll und Haben sind nicht ausgeglichen: Differenz %s %s", money(debit-credit), doc.Currency)
	case len(doc.Lines) >= 2:
		s.Msg("I", "Beleg ist ausgeglichen, aber noch nicht gebucht")
	}
	return s, nil
}

func entryForm(c *txn.Ctx, d draft) (*txn.Screen, error) {
	f := d.fields
	s := txn.NewScreen("FB50.1", "Sachkontenbeleg erfassen").Add(
		txn.Field{Name: "document_date", Label: "Belegdatum", Type: txn.Date, Required: true, Value: f["document_date"]},
		txn.Field{Name: "posting_date", Label: "Buchungsdatum", Type: txn.Date, Required: true, Value: f["posting_date"]},
		txn.Field{Name: "reference", Label: "Referenz", Type: txn.Char, Length: 30, Value: f["reference"]},
		txn.Field{Name: "header_text", Label: "Kopftext", Type: txn.Char, Length: 80, Value: f["header_text"]},
		txn.Field{Name: "currency", Label: "Währung", Type: txn.Select, Options: txn.Currencies, Required: true, Value: f["currency"]},
		show("sum_debit", "Summe Soll", txn.Dec, f["sum_debit"]),
		show("sum_credit", "Summe Haben", txn.Dec, f["sum_credit"]),
		show("difference", "Differenz", txn.Dec, f["difference"]),
	)
	debit, credit := amountCol("debit", "Soll"), amountCol("credit", "Haben")
	debit.Editable, debit.Length, credit.Editable, credit.Length = true, 17, true, 17
	t := txn.Table{Name: "items", Title: "Positionen", Editable: true, Columns: []txn.Column{
		{Field: "pos", Header: "Pos.", Type: txn.Char, Width: 50, Length: 3},
		{Field: "account", Header: "Konto", Type: txn.Numc, Width: 110, Length: 10, Editable: true, Help: helpAccount},
		{Field: "name", Header: "Kontobezeichnung", Type: txn.Char, Width: 220},
		debit, credit,
		{Field: "text", Header: "Text", Type: txn.Char, Width: 260, Length: 80, Editable: true},
	}}
	for i := range min(max(8, len(d.rows)+3), maxItems) {
		r := map[string]string{}
		if i < len(d.rows) {
			r = d.rows[i]
		}
		t.Rows = append(t.Rows, []string{strconv.Itoa(i + 1), r["account"], r["name"], r["debit"], r["credit"], r["text"]})
	}
	s.AddTable(t).Fn(txn.OKSave, "Buchen", "💾", "recommended").Fn(okAccountNew, "Konto anlegen", "➕", "")

	required := postingAccounts()
	var total, present int
	if err := c.Tx.QueryRow(c, `SELECT count(*), count(*) FILTER (WHERE number = ANY($2)) FROM gl_account WHERE tenant_id = $1`,
		c.TenantID, required).Scan(&total, &present); err != nil {
		return nil, err
	}
	switch {
	case total == 0:
		s.Fn(okAccountsInit, "Startkontenplan anlegen", "📋", "")
		s.Msg("I", "Es sind noch keine Konten vorhanden. Legen Sie Konten einzeln oder den Startkontenplan an.")
	case present < len(required):
		s.Fn(okAccountsAdd, "Standardkonten ergänzen", "📋", "")
	}
	return s, nil
}

// checkEntry prüft Kopf und Positionen, aber nicht die Ausgeglichenheit.
func checkEntry(c *txn.Ctx, in txn.Input) (document, error) {
	d := document{Reference: in.Get("reference"), HeaderText: in.Get("header_text"), Currency: in.Get("currency")}
	var err error
	if d.DocumentDate, err = parseDate(in, "document_date", "Belegdatum"); err != nil {
		return d, err
	}
	if d.PostingDate, err = parseDate(in, "posting_date", "Buchungsdatum"); err != nil {
		return d, err
	}
	if err = txn.OneOf("currency", "Währung", d.Currency, txn.Currencies); err != nil {
		return d, err
	}

	numbers := []string{}
	for _, r := range in.Rows["items"] {
		numbers = append(numbers, r["account"])
	}
	accounts, err := findAccounts(c, numbers)
	if err != nil {
		return d, err
	}

	for _, r := range in.Rows["items"] {
		where := txn.T("Position %s", r[txn.RowNo])
		l := line{Account: r["account"], Text: r["text"]}
		if l.Account == "" {
			return d, txn.Errorf("%s: Konto fehlt", where)
		}
		a, ok := accounts[l.Account]
		if !ok {
			return d, txn.Errorf("%s: Konto %s ist nicht vorhanden", where, l.Account)
		}
		if a.blocked {
			return d, txn.Errorf("%s: Konto %s ist gesperrt", where, l.Account)
		}
		l.AccountID, l.Name = a.id, a.name
		if l.Debit, err = txn.ParseDecimal(txn.T("%s, %s", where, txn.T("Soll")), r["debit"], 2); err != nil {
			return d, err
		}
		if l.Credit, err = txn.ParseDecimal(txn.T("%s, %s", where, txn.T("Haben")), r["credit"], 2); err != nil {
			return d, err
		}
		if (l.Debit > 0) == (l.Credit > 0) {
			return d, txn.Errorf("%s: bitte entweder Soll oder Haben mit einem Betrag größer 0 füllen", where)
		}
		d.Lines = append(d.Lines, l)
	}
	return d, nil
}

func accountForm(f map[string]string) *txn.Screen {
	return txn.NewScreen("FB50.2", "Konto anlegen").WithBack().Add(
		txn.Field{Name: "number", Label: "Kontonummer", Type: txn.Numc, Length: 10, Required: true, Value: f["number"]},
		txn.Field{Name: "name", Label: "Bezeichnung", Type: txn.Char, Length: 80, Required: true, Value: f["name"]},
		txn.Field{Name: "kind", Label: "Kontenart", Type: txn.Select, Options: kinds, Required: true, Value: f["kind"]},
	).Fn(txn.OKSave, "Sichern", "💾", "recommended")
}

func (p *entry) accountInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	number, name, kind := in.Get("number"), in.Get("name"), in.Get("kind")
	if in.OK != txn.OKBack {
		if !accountNumber.MatchString(number) {
			return nil, txn.FieldErrorf("number", "Kontonummer: bitte 4 bis 10 Ziffern angeben")
		}
		if err := txn.Required("name", "Bezeichnung", name); err != nil {
			return nil, err
		}
		if err := txn.OneOf("kind", "Kontenart", kind, kinds); err != nil {
			return nil, err
		}
		if in.OK != txn.OKSave {
			return accountForm(in.Fields), nil
		}
		if err := lockAccounts(c); err != nil {
			return nil, err
		}
		created, err := insertAccount(c, number, name, kind)
		if err != nil {
			return nil, err
		}
		if !created {
			return nil, txn.FieldErrorf("number", "Konto %s ist bereits vorhanden", number)
		}
	}
	s, err := entryForm(c, p.saved)
	if err != nil {
		return nil, err
	}
	if in.OK == txn.OKSave {
		s.Msg("S", "Konto %s wurde angelegt", number)
	}
	p.inAccount, p.saved = false, draft{}
	return s, nil
}

// insertAccount meldet false, wenn die Nummer schon vergeben ist. Vorher lockAccounts aufrufen.
func insertAccount(c *txn.Ctx, number, name, kind string) (bool, error) {
	tag, err := c.Tx.Exec(c, `INSERT INTO gl_account (tenant_id, number, name, kind, created_by)
		VALUES ($1,$2,$3,$4,$5) ON CONFLICT (tenant_id, number) DO NOTHING`, c.TenantID, number, name, kind, c.UserID.String())
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	return true, c.Audit("create", "gl_account", number, nil, map[string]any{"name": name, "kind": kind})
}

// lockAccounts reiht Kontoanlagen eines Mandanten hintereinander. Ohne sie
// könnten sich Einzelanlage und Startkontenplan über Kontonummer und
// Audit-Sperre gegenseitig blockieren.
func lockAccounts(c *txn.Ctx) error {
	_, err := c.Tx.Exec(c, `SELECT pg_advisory_xact_lock(hashtext($1))`, "gl_account:"+c.TenantID.String())
	return err
}

// createStarterAccounts legt den Startkontenplan nur in einem Mandanten ohne Konten an.
func createStarterAccounts(c *txn.Ctx) (bool, error) {
	if err := lockAccounts(c); err != nil {
		return false, err
	}
	var exists bool
	if err := c.Tx.QueryRow(c, `SELECT EXISTS (SELECT 1 FROM gl_account WHERE tenant_id = $1)`, c.TenantID).Scan(&exists); err != nil || exists {
		return false, err
	}
	for _, a := range starterAccounts {
		if _, err := insertAccount(c, a.number, a.name, a.kind); err != nil {
			return false, err
		}
	}
	return true, nil
}

// addPostingAccounts ergänzt die Konten der Vorgabe-Kontenfindung. Vorhandene
// Nummern bleiben unverändert.
func addPostingAccounts(c *txn.Ctx) (n int, err error) {
	if err := lockAccounts(c); err != nil {
		return 0, err
	}
	required := postingAccounts()
	for _, a := range starterAccounts {
		if !slices.Contains(required, a.number) {
			continue
		}
		created, err := insertAccount(c, a.number, a.name, a.kind)
		if err != nil {
			return n, err
		}
		if created {
			n++
		}
	}
	return n, nil
}
