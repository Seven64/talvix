package finance

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/elster"
	"github.com/talvix/server/internal/i18n"
	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
)

const (
	okXML      = "XML"
	okPrepare  = "PREPARE"
	okSubmit   = "SUBMIT"
	okArrived  = "ARRIVED"
	okNotThere = "NOT_ARRIVED"
)

type vatView int

const (
	vatSelect vatView = iota
	vatConfirm
	vatClear
)

// vatReturn ist FOTV: Umsatzsteuer-Voranmeldung nach vereinbarten Entgelten.
type vatReturn struct {
	view         vatView
	year, period string
	pending      uuid.UUID // vorbereitete oder zu klärende Übermittlung
	sent         bool      // Senden wurde versucht: in dieser Sitzung nicht wiederholen
}

func (p *vatReturn) Start(c *txn.Ctx) (*txn.Screen, error) {
	last := today().AddDate(0, 0, -today().Day()) // Ende des Vormonats
	p.year, p.period = strconv.Itoa(last.Year()), fmt.Sprintf("%02d", last.Month())
	return p.main(c, nil)
}

// vatYears nennt die Jahre mit hinterlegtem Vordruck.
func vatYears() string {
	var out []string
	for _, y := range elster.Years() {
		out = append(out, strconv.Itoa(y))
	}
	return strings.Join(out, ", ")
}

func vatPeriods() (out []txn.Option) {
	for m := 1; m <= 12; m++ {
		out = append(out, txn.Option{Value: fmt.Sprintf("%02d", m), Text: txn.T("Monat %02d", m)})
	}
	for q := 1; q <= 4; q++ {
		out = append(out, txn.Option{Value: strconv.Itoa(40 + q), Text: txn.T("%d. Quartal", q)})
	}
	return out
}

// vatRange liefert ersten und letzten Tag des Zeitraums.
func vatRange(year int, period string) (from, to time.Time) {
	n, _ := strconv.Atoi(period)
	months := 1
	if n > 40 {
		n, months = (n-41)*3+1, 3
	}
	from = time.Date(year, time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	return from, from.AddDate(0, months, -1)
}

// provider liest die Einrichtung bei jedem Aufruf, damit Fehler im Dialog sichtbar sind.
func provider() (elster.Provider, error) {
	p, err := elster.FromEnv(os.Getenv)
	if err != nil {
		var missing *elster.NotConfiguredError
		if errors.As(err, &missing) {
			return nil, txn.Errorf("%s", err)
		}
		return nil, txn.Errorf("TALVIX_ELSTER_PROVIDER ist ungültig, erlaubt sind mock und eric")
	}
	return p, nil
}

func (p *vatReturn) main(c *txn.Ctx, f *vatFigures) (*txn.Screen, error) {
	s := txn.NewScreen("FOTV.1", "Umsatzsteuer-Voranmeldung").Add(
		txn.Field{Name: "year", Label: "Jahr", Type: txn.Numc, Length: 4, Required: true, Value: p.year},
		txn.Field{Name: "period", Label: "Zeitraum", Type: txn.Select, Required: true, Value: p.period, Options: vatPeriods()},
	).Fn(okExecute, "Werte ermitteln", "▶", "recommended")
	if f != nil {
		t := txn.Table{Name: "boxes", Title: "Kennzahlen", Rows: [][]string{}, Columns: []txn.Column{
			{Field: "box", Header: "Kennzahl", Type: txn.Char, Width: 90}, {Field: "name", Header: "Bezeichnung", Type: txn.Char, Width: 380},
			{Field: "amount", Header: "Betrag", Type: txn.Dec, Width: 130, Align: "right"}}}
		for _, v := range f.values {
			amount := money(v.Amount)
			if v.Euro {
				amount = txn.FormatDecimal(v.Amount/100, 0)
			}
			t.Rows = append(t.Rows, []string{v.Box, boxName(v.Box), amount})
		}
		s.AddTable(t).Fn(okXML, "XML erzeugen", "📄", "").Fn(okPrepare, "Übermittlung vorbereiten", "📤", "")
		for _, w := range f.warnings {
			s.Msg("W", "%s", w)
		}
		if f.corrected {
			s.Msg("I", "Für diesen Zeitraum wurde schon eine Voranmeldung abgegeben. Diese gilt als berichtigte Anmeldung")
		}
	}
	history, err := vatHistory(c)
	if err != nil {
		return nil, err
	}
	s.AddTable(history)
	if prov, err := provider(); err != nil {
		s.Msg("W", "%s", err)
	} else if prov.Test() {
		s.Msg("W", "TESTBETRIEB (%s): Übermittlungen gelten nicht als abgegeben", prov.Name())
	}
	p.view = vatSelect
	return s, nil
}

func boxName(box string) string {
	if b := findBox(box); b != nil {
		return txn.Label(b.name)
	}
	if box == "36" {
		return txn.Label("Steuer zu anderen Steuersätzen")
	}
	return txn.Label("Vorauszahlung (+) oder Überschuss (-)")
}

func vatStatus(status string) string {
	return map[string]string{"PENDING": txn.T("Ausgang offen"), "SUBMITTED": txn.T("Übermittelt"), "TEST": txn.T("TEST, nicht abgegeben"), "REJECTED": txn.T("Nicht übermittelt")}[status]
}

func vatHistory(c *txn.Ctx) (txn.Table, error) {
	t := txn.Table{Name: "returns", Title: "Übermittlungen (neueste zuerst)", Pickable: true, Rows: [][]string{}, Columns: []txn.Column{
		{Field: "number", Header: "Nummer", Type: txn.Char, Width: 80}, {Field: "year", Header: "Jahr", Type: txn.Char, Width: 60}, {Field: "period", Header: "Zeitraum", Type: txn.Char, Width: 80},
		{Field: "kz83", Header: "Kennzahl 83", Type: txn.Dec, Width: 120, Align: "right"}, {Field: "status", Header: "Status", Type: txn.Char, Width: 180},
		{Field: "provider", Header: "Übermittler", Type: txn.Char, Width: 100}, {Field: "ticket", Header: "Transferticket", Type: txn.Char, Width: 220},
		{Field: "date", Header: "Datum", Type: txn.Date, Width: 100}, {Field: "message", Header: "Meldung", Type: txn.Char, Width: 320}}}
	rows, err := c.Tx.Query(c, `SELECT row_number() OVER (ORDER BY seq)::text, year::text, period, (boxes->>'83')::bigint, status, provider, ticket, to_char(created_at, 'YYYYMMDD'), message
		FROM vat_return WHERE tenant_id = $1 ORDER BY seq DESC LIMIT 50`, c.TenantID)
	if err != nil {
		return t, err
	}
	var number, year, period, status, prov, ticket, date, message string
	var kz83 int64
	_, err = pgx.ForEachRow(rows, []any{&number, &year, &period, &kz83, &status, &prov, &ticket, &date, &message}, func() error {
		t.Rows = append(t.Rows, []string{number, year, period, money(kz83), vatStatus(status), prov, ticket, date, message})
		return nil
	})
	return t, err
}

// vatFigures sind die ermittelten Kennzahlen.
type vatFigures struct {
	values    []elster.Value
	warnings  []string
	corrected bool
}

// calculateVAT ermittelt die Kennzahlen aus gebuchten Steuern nach Buchungsdatum.
// Skonto, Storno und Rechnungskorrektur mindern die Entgelte (Anleitung USt 1 E).
func calculateVAT(c *txn.Ctx, year int, period string) (*vatFigures, error) {
	from, to := vatRange(year, period)
	settings, err := loadTaxSettings(c)
	if err != nil {
		return nil, err
	}
	codes := map[string]taxSetting{}
	taxAccounts := map[string]bool{}
	for _, t := range settings {
		codes[t.Code] = t
		taxAccounts[t.Account] = taxAccounts[t.Account] || t.Rate > 0
	}
	docs, err := loadLedger(c, from, to, "EUR")
	if err != nil {
		return nil, err
	}
	f := &vatFigures{}
	warn := func(text string) { f.warnings = append(f.warnings, text) }
	type sum struct{ base, tax int64 }
	sums := map[string]sum{}
	missing := map[string]bool{}
	ignored := map[string]bool{}
	var manual, unresolved []string
	for _, d := range docs {
		if d.unresolved {
			unresolved = append(unresolved, d.key())
		}
		rest := map[string]int64{}
		for _, l := range d.lines {
			if taxAccounts[l.Number] {
				rest[l.Number] += l.Amount
			}
		}
		for _, t := range d.taxes {
			rest[t.TaxAccount] -= t.Tax
			s := codes[t.Code]
			switch {
			case t.Base == 0 && t.Tax == 0:
				continue
			case s.Box == "":
				missing[s.text()] = true
				continue
			case s.Box == none:
				if t.Tax != 0 || s.Kind == OutputTax {
					ignored[s.text()] = true
				}
				continue
			}
			sign := int64(1)
			if s.Kind == OutputTax { // Haben zählt positiv
				sign = -1
			}
			x := sums[s.Box]
			sums[s.Box] = sum{x.base + sign*t.Base, x.tax + sign*t.Tax}
		}
		if !d.Closing && !d.unresolved && slices.ContainsFunc(slices.Collect(maps.Values(rest)), func(v int64) bool { return v != 0 }) {
			manual = append(manual, d.key())
		}
	}
	if len(missing) > 0 {
		return nil, txn.Errorf("Diesen Steuerkennzeichen fehlt die Kennzahl, bitte in FTXP zuordnen: %s", listed(slices.Sorted(maps.Keys(missing))))
	}

	var kz83, posted int64
	add := func(box string, amount int64, euro bool) {
		if amount != 0 || box == "83" {
			f.values = append(f.values, elster.Value{Box: box, Amount: amount, Euro: euro})
		}
	}
	for _, b := range vatBoxes {
		x, ok := sums[b.box]
		if !ok {
			continue
		}
		euros := x.base / 100 * 100 // volle Euro, Cent entfallen in Richtung 0
		switch {
		case b.kind == InputTax:
			add(b.box, x.tax, false)
			kz83 -= x.tax
			posted -= x.tax
		case b.rate < 0: // andere Sätze: Steuer als eigene Kennzahl 36
			add(b.box, euros, true)
			add("36", x.tax, false)
			kz83 += x.tax
			posted += x.tax
		default:
			add(b.box, euros, true)
			kz83 += Share(euros, b.rate, 10000)
			posted += x.tax
		}
	}
	add("83", kz83, false)
	slices.SortFunc(f.values, func(a, b elster.Value) int { return cmp.Compare(a.Box, b.Box) })

	// Je Beleg entsteht höchstens ein halber Cent Rundung, dazu die abgeschnittenen Cent.
	if diff := kz83 - posted; max(diff, -diff) > 100+int64(len(docs)) {
		warn(txn.T("Die Vorauszahlung %s weicht um %s von der gebuchten Steuer ab. Bitte Belege mit abweichender Steuer prüfen", money(kz83), money(diff)))
	}
	if len(manual) > 0 {
		warn(txn.T("Auf Steuerkonten ist ohne Rechnung oder Skonto gebucht. Diese Belege sind nicht berücksichtigt: %s", listed(manual)))
	}
	if len(unresolved) > 0 {
		warn(txn.T("Skonto ohne gespeicherte Aufteilung nach Steuersätzen ist nicht berücksichtigt: %s", listed(unresolved)))
	}
	if len(ignored) > 0 {
		warn(txn.T("Diese Steuerkennzeichen sind auf „nicht erklären“ gestellt und fehlen: %s", listed(slices.Sorted(maps.Keys(ignored)))))
	}
	var foreign int
	if err := c.Tx.QueryRow(c, `SELECT count(*), (SELECT EXISTS (SELECT 1 FROM vat_return WHERE tenant_id = $1 AND year = $4 AND period = $5 AND status = 'SUBMITTED'))
		FROM gl_document d WHERE d.tenant_id = $1 AND d.posting_date BETWEEN $2 AND $3 AND d.currency <> 'EUR' AND EXISTS (SELECT 1 FROM invoice v
			WHERE v.tenant_id = d.tenant_id AND v.gl_document_id = d.id)`, c.TenantID, from, to, year, period).Scan(&foreign, &f.corrected); err != nil {
		return nil, err
	}
	if foreign > 0 {
		warn(txn.T("%d Rechnungen in Fremdwährung sind nicht berücksichtigt, weil TALVIX keine Umrechnungskurse führt", foreign))
	}
	if !to.Before(today()) {
		warn(txn.T("Der Zeitraum ist noch nicht abgelaufen"))
	}
	return f, nil
}

func (p *vatReturn) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	switch p.view {
	case vatConfirm:
		return p.confirmInput(c, in)
	case vatClear:
		return p.clearInput(c, in)
	}
	if in.OK == txn.OKPick {
		return p.pick(c, in)
	}
	year, err := strconv.Atoi(in.Get("year"))
	if err != nil || year < 2000 || year > 2199 {
		return nil, txn.FieldErrorf("year", "Bitte ein gültiges Jahr angeben")
	}
	period := in.Get("period")
	if !slices.ContainsFunc(vatPeriods(), func(o txn.Option) bool { return o.Value == period }) {
		return nil, txn.FieldErrorf("period", "Bitte einen Zeitraum aus der Liste wählen")
	}
	p.year, p.period = strconv.Itoa(year), period
	if in.OK != okExecute && in.OK != okXML && in.OK != okPrepare {
		return p.main(c, nil)
	}
	f, err := calculateVAT(c, year, period)
	if err != nil {
		return nil, err
	}
	if in.OK == okExecute {
		s, err := p.main(c, f)
		if err == nil && !elster.Supported(year) {
			s.Msg("W", "Hinterlegt sind die Vordrucke für %s. Für %d sind XML und Übermittlung nicht möglich", vatYears(), year)
		}
		return s, err
	}
	if !elster.Supported(year) {
		return nil, txn.Errorf("Hinterlegt sind die Vordrucke für %s. Für %d sind XML und Übermittlung nicht möglich", vatYears(), year)
	}
	prov, err := provider()
	if err != nil {
		return nil, err
	}
	payload, err := vatPayload(c, prov, year, period, f)
	if err != nil {
		return nil, err
	}
	if in.OK == okXML {
		ref, err := c.SaveExport(fmt.Sprintf("UStVA_%d_%s.xml", year, period), "application/xml", payload)
		if err != nil {
			return nil, err
		}
		if err := c.Audit("export", "vat_return", fmt.Sprintf("%d/%s", year, period), nil, map[string]any{"name": ref.Name, "sha256": ref.SHA256}); err != nil {
			return nil, err
		}
		s, err := p.main(c, f)
		if err != nil {
			return nil, err
		}
		return s.AddFile(ref).Msg("I", "Das XML ist nicht gegen das amtliche Schema geprüft und noch nicht abgegeben"), nil
	}
	return p.prepare(c, prov, year, period, f, payload)
}

func vatPayload(c *txn.Ctx, prov elster.Provider, year int, period string, f *vatFigures) ([]byte, error) {
	d, err := master.LoadCompany(c)
	if err != nil {
		return nil, err
	}
	if d.Name == "" || d.ElsterNumber == "" || d.Street == "" || d.PostalCode == "" || d.City == "" {
		return nil, txn.Errorf("Im Firmenprofil (OBY6) fehlen Firma, Anschrift oder die 13-stellige Steuernummer für ELSTER")
	}
	return elster.Return{Year: year, Period: period, Corrected: f.corrected, Created: today(), Name: d.Name, Street: d.Street, PostalCode: d.PostalCode, City: d.City,
		Phone: d.ContactPhone, Email: d.ContactEmail, TaxNumber: d.ElsterNumber, Values: f.values}.Payload(prov.Manufacturer())
}

// prepare hält die Voranmeldung als offen fest, bevor irgendetwas gesendet wird. Bricht
// der Server beim Senden ab, bleibt der Satz mit „Ausgang offen" stehen.
func (p *vatReturn) prepare(c *txn.Ctx, prov elster.Provider, year int, period string, f *vatFigures, payload []byte) (*txn.Screen, error) {
	// Die Sperre verhindert zwei gleichzeitige Übermittlungen desselben Zeitraums.
	if err := c.Lock("vat_return", fmt.Sprintf("%d/%s", year, period)); err != nil {
		return nil, err
	}
	var open bool
	if err := c.Tx.QueryRow(c, `SELECT EXISTS (SELECT 1 FROM vat_return WHERE tenant_id = $1 AND year = $2 AND period = $3 AND status = 'PENDING')`,
		c.TenantID, year, period).Scan(&open); err != nil {
		return nil, err
	}
	if open {
		return nil, txn.Errorf("Für diesen Zeitraum ist der Ausgang einer Übermittlung offen. Bitte zuerst in der Liste auswählen und klären")
	}
	if err := prov.Validate(c, elster.Submission{Year: year, Payload: payload}); err != nil {
		return nil, txn.Errorf("Die Prüfung lehnt den Datensatz ab: %s", elsterText(err))
	}
	boxes := map[string]int64{}
	for _, v := range f.values {
		boxes[v.Box] = v.Amount
	}
	raw, err := json.Marshal(boxes)
	if err != nil {
		return nil, err
	}
	var id uuid.UUID
	if err := c.Tx.QueryRow(c, `INSERT INTO vat_return (tenant_id, year, period, corrected, provider, test, boxes, payload, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7::text::jsonb,$8,$9) RETURNING id`, c.TenantID, year, period, f.corrected, prov.Name(), prov.Test(), string(raw), payload, c.UserID.String()).Scan(&id); err != nil {
		return nil, err
	}
	if err := c.Audit("prepare", "vat_return", id.String(), nil, map[string]any{"year": year, "period": period, "provider": prov.Name(), "test": prov.Test(), "boxes": boxes}); err != nil {
		return nil, err
	}
	s := txn.NewScreen("FOTV.2", "Voranmeldung übermitteln").WithBack().Add(
		readOnly("year", "Jahr", txn.Char, strconv.Itoa(year)), readOnly("period", "Zeitraum", txn.Char, period),
		readOnly("kz83", "Vorauszahlung (+) oder Überschuss (-)", txn.Dec, money(boxes["83"])), readOnly("provider", "Übermittler", txn.Char, prov.Name()))
	if prov.Test() {
		s.Fn(okSubmit, "Testversand starten", "🧪", "recommended").Msg("W", "TESTBETRIEB (%s): Übermittlungen gelten nicht als abgegeben", prov.Name())
	} else {
		s.Fn(okSubmit, "Jetzt an das Finanzamt senden", "📤", "critical").Msg("W", "Die Voranmeldung wird verbindlich abgegeben. Zurück bricht ab")
	}
	p.view, p.pending, p.sent = vatConfirm, id, false
	return s, nil
}

func readOnly(name, label, typ, value string) txn.Field {
	return txn.Field{Name: name, Label: label, Type: typ, ReadOnly: true, Value: value}
}

func elsterText(err error) string {
	var rejected *elster.RejectedError
	if errors.As(err, &rejected) {
		return rejected.Message
	}
	return txn.T("Das ERiC-Hilfsprogramm antwortet nicht wie erwartet")
}

// finish trägt den Ausgang einmalig nach.
func (p *vatReturn) finish(c *txn.Ctx, status, ticket, message string) error {
	tag, err := c.Tx.Exec(c, `UPDATE vat_return SET status = $3, ticket = $4, message = $5, finished_at = now() WHERE tenant_id = $1 AND id = $2 AND status = 'PENDING'`,
		c.TenantID, p.pending, status, ticket, message)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return txn.Errorf("Der Ausgang dieser Übermittlung ist schon festgehalten")
	}
	return c.Audit("finish", "vat_return", p.pending.String(), map[string]any{"status": "PENDING"},
		map[string]any{"status": status, "ticket": ticket, "message": message, "test": status == "TEST"})
}

func (p *vatReturn) done(c *txn.Ctx) (*txn.Screen, error) {
	s, err := p.main(c, nil)
	if err == nil {
		c.ReleaseLocks()
		p.pending, p.sent = uuid.Nil, false
	}
	return s, err
}

func (p *vatReturn) confirmInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if p.sent { // Ausgang des Versuchs unbekannt: nur noch klären, nie erneut senden
		s, err := p.done(c)
		if err != nil {
			return nil, err
		}
		return s.Msg("W", "Der Ausgang der Übermittlung ist offen. Bitte im ELSTER-Portal prüfen und den Eintrag in der Liste klären"), nil
	}
	if in.OK != okSubmit {
		if err := p.finish(c, "REJECTED", "", "Vor dem Senden abgebrochen"); err != nil {
			return nil, err
		}
		s, err := p.done(c)
		if err != nil {
			return nil, err
		}
		return s.Msg("I", "Abgebrochen, es wurde nichts gesendet"), nil
	}
	prov, err := provider()
	if err != nil {
		return nil, err
	}
	var payload []byte
	var year int
	var name string
	var test bool
	err = c.Tx.QueryRow(c, `SELECT payload, year, provider, test FROM vat_return WHERE tenant_id = $1 AND id = $2 AND status = 'PENDING' FOR UPDATE`,
		c.TenantID, p.pending).Scan(&payload, &year, &name, &test)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, txn.Errorf("Der Ausgang dieser Übermittlung ist schon festgehalten")
	}
	if err != nil {
		return nil, err
	}
	if name != prov.Name() || test != prov.Test() {
		return nil, txn.Errorf("Die Einrichtung des Übermittlers wurde geändert. Bitte zurückgehen und neu vorbereiten")
	}
	// Absichtlich vor dem Senden: Auch wenn dieser Schritt scheitert, darf er nicht wiederholt werden.
	p.sent = true
	// Bricht der Benutzer die Verbindung ab, soll das laufende Senden zu Ende kommen.
	receipt, err := prov.Submit(context.WithoutCancel(c), elster.Submission{Year: year, Payload: payload})
	var rejected *elster.RejectedError
	switch {
	case errors.As(err, &rejected):
		if err := p.finish(c, "REJECTED", "", i18n.Resolve(i18n.De, rejected.Message)); err != nil {
			return nil, err
		}
		s, err := p.done(c)
		if err != nil {
			return nil, err
		}
		return s.Msg("W", "Nicht angenommen: %s", rejected.Message), nil
	case err != nil: // der Satz bleibt mit offenem Ausgang stehen
		s, mainErr := p.done(c)
		if mainErr != nil {
			return nil, mainErr
		}
		return s.Msg("W", "Der Ausgang der Übermittlung ist offen. Bitte im ELSTER-Portal prüfen und den Eintrag in der Liste klären"), nil
	}
	status := "SUBMITTED"
	if prov.Test() {
		status = "TEST"
	}
	if err := p.finish(c, status, receipt.Ticket, receipt.Message); err != nil {
		return nil, err
	}
	s, err := p.done(c)
	if err != nil {
		return nil, err
	}
	if prov.Test() {
		return s.Msg("W", "TEST abgeschlossen, Kennung %s. Die Voranmeldung ist NICHT abgegeben", receipt.Ticket), nil
	}
	return s.Msg("S", "Voranmeldung übermittelt, Transferticket %s", receipt.Ticket), nil
}

// pick öffnet einen Eintrag mit offenem Ausgang zum Klären.
func (p *vatReturn) pick(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	var id uuid.UUID
	var year int
	var period, status string
	err := c.Tx.QueryRow(c, `SELECT id, year, period, status FROM (SELECT row_number() OVER (ORDER BY seq)::text AS n, * FROM vat_return WHERE tenant_id = $1) x WHERE n = $2`,
		c.TenantID, in.PickRow["number"]).Scan(&id, &year, &period, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, txn.Errorf("Zeile nicht gefunden")
	}
	if err != nil {
		return nil, err
	}
	if status != "PENDING" {
		return nil, txn.Errorf("Der Ausgang dieser Übermittlung ist schon festgehalten")
	}
	if err := c.Lock("vat_return", fmt.Sprintf("%d/%s", year, period)); err != nil { // läuft gerade ein Versand?
		return nil, err
	}
	p.view, p.pending = vatClear, id
	return clearScreen(year, period, ""), nil
}

func clearScreen(year int, period, ticket string) *txn.Screen {
	return txn.NewScreen("FOTV.3", "Ausgang der Übermittlung klären").WithBack().Add(
		readOnly("year", "Jahr", txn.Char, strconv.Itoa(year)), readOnly("period", "Zeitraum", txn.Char, period),
		txn.Field{Name: "ticket", Label: "Transferticket", Type: txn.Char, Length: 100, Value: ticket},
	).Fn(okArrived, "Ist angekommen", "✔", "").Fn(okNotThere, "Ist nicht angekommen", "✖", "").
		Msg("I", "Bitte im ELSTER-Portal prüfen, ob die Voranmeldung eingegangen ist")
}

func (p *vatReturn) clearInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	var year int
	var period string
	var test bool
	if err := c.Tx.QueryRow(c, `SELECT year, period, test FROM vat_return WHERE tenant_id = $1 AND id = $2`, c.TenantID, p.pending).Scan(&year, &period, &test); err != nil {
		return nil, err
	}
	switch in.OK {
	case txn.OKBack:
		return p.done(c)
	case okArrived:
		if err := txn.Required("ticket", "Transferticket", in.Get("ticket")); err != nil {
			return nil, err
		}
		status := "SUBMITTED"
		if test {
			status = "TEST"
		}
		if err := p.finish(c, status, in.Get("ticket"), "Von Hand geklärt"); err != nil {
			return nil, err
		}
	case okNotThere:
		if err := p.finish(c, "REJECTED", "", "Von Hand geklärt: nicht angekommen"); err != nil {
			return nil, err
		}
	default:
		return clearScreen(year, period, in.Get("ticket")), nil
	}
	s, err := p.done(c)
	if err != nil {
		return nil, err
	}
	return s.Msg("S", "Ausgang festgehalten"), nil
}
