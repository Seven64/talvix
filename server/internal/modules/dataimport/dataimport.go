// Package dataimport übernimmt Materialien, Geschäftspartner und Anfangsbestände aus CSV
// und XLSX (ZIMPORT): immer erst ein Probelauf, dann alles oder nichts. Doku: docs/IMPORT.md.
package dataimport

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/talvix/server/internal/i18n"
	"github.com/talvix/server/internal/modules/finance"
	"github.com/talvix/server/internal/txn"
)

const (
	code       = "ZIMPORT"
	okTemplate = "TEMPLATE"
	okCheck    = "EXECUTE"
	maxShown   = 500 // Protokollzeilen auf dem Bildschirm

	onError = "ERROR"
	onSkip  = "SKIP"
)

var existingOptions = []txn.Option{{Value: onError, Text: txn.T("Als Fehler melden")}, {Value: onSkip, Text: txn.T("Überspringen")}}

// Register meldet die Transaktion des Moduls an.
func Register(r *txn.Registry) { r.Program(code, func() txn.Program { return &program{} }) }

func errChanged() error {
	return txn.Errorf("Die Daten im System haben sich seit dem Probelauf geändert. Bitte erneut prüfen")
}

// today ist das Ortsdatum als Mitternacht UTC, passend zu txn.ParseDate.
func today() time.Time {
	y, m, d := time.Now().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func upper(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

// result ist ein ausgewerteter Lauf.
type result struct {
	entries                          []entry
	total, fresh, skipped, bad, warn int
	apply                            func() error
}

// entry ist eine Zeile des Protokolls.
type entry struct {
	line                       int
	key, text, status, message string
	rank                       int // Fehler zuerst
}

func (r *result) digest() string {
	h := sha256.New()
	for _, e := range r.entries {
		fmt.Fprintf(h, "%d|%q|%q|%q\n", e.line, e.key, e.status, e.message)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// selection sind die Eingaben eines Probelaufs.
type selection struct {
	object   *object
	upload   string // Datei-ID
	name     string
	sha      string
	existing string
	date     time.Time
	digest   string
}

type program struct{ done *selection }

func (p *program) Start(*txn.Ctx) (*txn.Screen, error) {
	return entryScreen(map[string]string{"object": objects[0].name, "existing": onError, "posting_date": txn.FormatDate(today())}), nil
}

func objectOptions() []txn.Option {
	out := make([]txn.Option, len(objects))
	for i, o := range objects {
		out[i] = txn.Option{Value: o.name, Text: o.title}
	}
	return out
}

func entryScreen(f map[string]string) *txn.Screen {
	return txn.NewScreen(code+".1", "Datenübernahme").Add(
		txn.Field{Name: "object", Label: "Datenart", Type: txn.Select, Options: objectOptions(), Required: true, Value: f["object"]},
		txn.Field{Name: "file", Label: "Datei (CSV oder XLSX)", Type: txn.File, Value: f["file"]},
		txn.Field{Name: "existing", Label: "Schon vorhandene Schlüssel", Type: txn.Select, Options: existingOptions, Required: true, Value: f["existing"]},
		txn.Field{Name: "posting_date", Label: "Buchungsdatum (nur Anfangsbestände)", Type: txn.Date, Length: 10, Value: f["posting_date"]},
	).Fn(okCheck, "Prüfen (Probelauf)", "▶", "recommended").Fn(okTemplate, "Vorlage herunterladen", "⬇", "")
}

func (p *program) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if p.done != nil {
		switch in.OK {
		case txn.OKSave:
			return p.takeOver(c)
		case txn.OKBack:
			d := p.done
			p.done = nil
			return entryScreen(map[string]string{"object": d.object.name, "existing": d.existing, "posting_date": txn.FormatDate(d.date)}), nil
		}
		s, _, err := p.run(c, *p.done)
		return s, err
	}
	sel := selection{existing: in.Get("existing"), upload: in.Get("file")}
	if err := txn.OneOf("object", "Datenart", in.Get("object"), objectOptions()); err != nil {
		return nil, err
	}
	sel.object = objects[slices.IndexFunc(objects, func(o *object) bool { return o.name == in.Get("object") })]
	if in.OK == okTemplate {
		ref, err := c.SaveExport(sel.object.file, "text/csv", sel.object.template())
		if err != nil {
			return nil, err
		}
		return entryScreen(in.Fields).AddFile(ref).Msg("S", "Vorlage %s erstellt. Die Beispielzeile bitte vor dem Import ersetzen", ref.Name), nil
	}
	if in.OK == txn.OKEnter && sel.upload == "" {
		return entryScreen(in.Fields), nil
	}
	if err := txn.OneOf("existing", "Schon vorhandene Schlüssel", sel.existing, existingOptions); err != nil {
		return nil, err
	}
	var err error
	if sel.date, err = txn.ParseDate("Buchungsdatum", in.Get("posting_date")); err != nil {
		return nil, txn.FieldErrorf("posting_date", "%s", err)
	}
	if sel.date.After(today()) {
		return nil, txn.FieldErrorf("posting_date", "Buchungsdatum darf nicht in der Zukunft liegen")
	}
	s, next, err := p.run(c, sel)
	if err == nil {
		p.done = next
	}
	return s, err
}

// evaluate liest die Datei und prüft sie, ohne zu schreiben.
func evaluate(c *txn.Ctx, sel *selection) (*result, error) {
	f, err := c.Upload(txn.Input{Fields: map[string]string{"file": sel.upload}}, "file")
	if err != nil {
		return nil, err
	}
	if sel.sha != "" && sel.sha != f.SHA256 {
		return nil, txn.Errorf("Die Datei stimmt nicht mit dem Probelauf überein. Bitte erneut prüfen")
	}
	sel.name, sel.sha = f.Name, f.SHA256
	data, err := read(f.Content)
	if err != nil {
		return nil, err
	}
	list, err := sel.object.records(data)
	if err != nil {
		return nil, err
	}
	check, apply := sel.object.prepare(c, sel.date)
	if err := check(list); err != nil {
		return nil, err
	}
	r := &result{total: len(list), apply: apply}
	seen := map[string]int{}
	for _, x := range list {
		if x.key != "" {
			if first, dup := seen[x.key]; dup && x.err == nil {
				x.err = txn.Errorf("%s steht schon in Zeile %d dieser Datei", x.key, first)
			} else if !dup {
				seen[x.key] = x.line
			}
		}
		if x.err == nil && x.exists && sel.existing == onError {
			x.err = txn.Errorf("%s ist bereits vorhanden", x.key)
		}
		e := entry{line: x.line, key: x.key, text: x.text}
		switch {
		case x.err != nil:
			ue, ok := x.err.(*txn.UserError)
			if !ok {
				return nil, x.err
			}
			e.status, e.message = txn.T("Fehler"), ue.Text
			r.entries = append(r.entries, e)
			r.bad++
			continue
		case x.exists:
			e.status, e.rank = txn.T("Vorhanden, wird übersprungen"), 2
			r.skipped++
		default:
			e.status, e.rank = txn.T("Neu"), 3
			r.fresh++
			x.write()
		}
		r.entries = append(r.entries, e)
		for _, w := range x.warnings {
			r.entries = append(r.entries, entry{line: x.line, key: x.key, text: x.text, status: txn.T("Warnung"), message: w, rank: 1})
			r.warn++
		}
	}
	return r, nil
}

// run ist der Probelauf: Er schreibt nur das Protokoll als Datei zum Herunterladen.
func (p *program) run(c *txn.Ctx, sel selection) (*txn.Screen, *selection, error) {
	r, err := evaluate(c, &sel)
	if err != nil {
		return nil, nil, err
	}
	sel.digest = r.digest()
	ref, err := c.SaveExport("protokoll-"+strings.ToLower(sel.object.name)+".csv", "text/csv", r.report())
	if err != nil {
		return nil, nil, err
	}
	show := func(name, label, value string) txn.Field {
		return txn.Field{Name: name, Label: label, Type: txn.Char, ReadOnly: true, Value: value}
	}
	s := txn.NewScreen(code+".2", "Datenübernahme: Probelauf").WithBack().Add(
		show("object", "Datenart", sel.object.title), show("file_name", "Datei", sel.name), show("sha256", "Prüfsumme (SHA-256)", sel.sha),
		show("total", "Datenzeilen", strconv.Itoa(r.total)), show("fresh", "Neu", strconv.Itoa(r.fresh)), show("skipped", "Übersprungen", strconv.Itoa(r.skipped)),
		show("bad", "Fehler", strconv.Itoa(r.bad)), show("warnings", "Warnungen", strconv.Itoa(r.warn)))
	shown := slices.Clone(r.entries)
	slices.SortStableFunc(shown, func(a, b entry) int { return a.rank - b.rank })
	t := txn.Table{Name: "report", Title: "Protokoll (Fehler zuerst)", Rows: [][]string{}, Columns: []txn.Column{
		{Field: "line", Header: "Zeile", Type: txn.Char, Width: 70, Align: "right"}, {Field: "key", Header: "Nummer", Type: txn.Char, Width: 150},
		{Field: "text", Header: "Bezeichnung", Type: txn.Char, Width: 260}, {Field: "status", Header: "Ergebnis", Type: txn.Char, Width: 200},
		{Field: "message", Header: "Meldung", Type: txn.Char, Width: 520}}}
	for _, e := range shown[:min(len(shown), maxShown)] {
		t.Rows = append(t.Rows, []string{strconv.Itoa(e.line), e.key, e.text, e.status, e.message})
	}
	s.AddTable(t).AddFile(ref)
	if len(shown) > maxShown {
		s.Msg("I", "Es werden nur die ersten %d Protokollzeilen gezeigt. Das vollständige Protokoll steht in der Datei", maxShown)
	}
	switch {
	case r.bad > 0:
		s.Msg("E", "%d Zeilen sind fehlerhaft. Übernommen wird erst eine Datei ohne Fehler", r.bad)
	case r.fresh == 0:
		s.Msg("I", "Es gibt nichts zu übernehmen")
	default:
		s.Fn(txn.OKSave, "Übernehmen", "💾", "recommended").Msg("I", "Probelauf ohne Fehler. Es wurde noch nichts gespeichert")
	}
	return s, &sel, nil
}

// takeOver wertet dieselbe Datei noch einmal aus und schreibt nur, wenn das Ergebnis Zeile
// für Zeile dem Probelauf entspricht.
func (p *program) takeOver(c *txn.Ctx) (*txn.Screen, error) {
	sel := *p.done
	if err := finance.EnsureDefaults(c); err != nil {
		return nil, err
	}
	r, err := evaluate(c, &sel)
	if err != nil {
		return nil, err
	}
	if r.bad > 0 || r.fresh == 0 || r.digest() != sel.digest {
		return nil, errChanged()
	}
	if err := r.apply(); err != nil {
		return nil, err
	}
	if err := c.Audit("import", "data_import", sel.sha, nil, map[string]any{"object": sel.object.name, "file": sel.name, "rows": r.total,
		"created": r.fresh, "skipped": r.skipped, "existing": sel.existing}); err != nil {
		return nil, err
	}
	s, err := p.Start(c)
	if err != nil {
		return nil, err
	}
	p.done = nil
	return s.Msg("S", "%d Datensätze übernommen, %d übersprungen", r.fresh, r.skipped), nil
}

// ambiguous sind Zahlen wie „1.234": Der Punkt gilt als Dezimalzeichen, gemeint sein
// können auch Tausender.
var ambiguous = regexp.MustCompile(`^[0-9]{1,3}\.[0-9]{3}$`)

// records ordnet die Spalten über die Kopfzeile zu: deutsche Bezeichnung oder technischer Name.
func (o *object) records(data *sheet) ([]*record, error) {
	if len(data.rows) < 2 {
		return nil, txn.Errorf("Die Datei braucht eine Kopfzeile und mindestens eine Datenzeile")
	}
	fields := o.fields()
	columns, used := make([]*txn.Field, len(data.rows[0].Cells)), map[string]bool{}
	for i, header := range data.rows[0].Cells {
		if header == "" {
			continue
		}
		n := slices.IndexFunc(fields, func(f txn.Field) bool {
			return strings.EqualFold(header, f.Name) || strings.EqualFold(strings.TrimSuffix(header, "*"), f.Label)
		})
		if n < 0 {
			return nil, txn.Errorf("Unbekannte Spalte „%s“. Die erlaubten Spalten stehen in der Vorlage", header)
		}
		if used[fields[n].Name] {
			return nil, txn.Errorf("Spalte „%s“ steht mehrfach in der Kopfzeile", header)
		}
		columns[i], used[fields[n].Name] = &fields[n], true
	}
	for _, f := range fields {
		if f.Required && !used[f.Name] && f.Value == "" {
			return nil, txn.Errorf("Pflichtspalte „%s“ fehlt in der Kopfzeile", txn.Label(f.Label))
		}
	}
	out := make([]*record, 0, len(data.rows)-1)
	for _, row := range data.rows[1:] {
		r := &record{line: row.Line, in: txn.Input{OK: txn.OKSave, Fields: map[string]string{}}}
		for _, f := range fields {
			r.in.Fields[f.Name] = f.Value
		}
		for i, v := range row.Cells {
			if v == "" {
				continue
			}
			if i >= len(columns) || columns[i] == nil {
				r.err = firstErr(r.err, txn.Errorf("Spalte %d hat einen Wert, aber keine Überschrift", i+1))
				continue
			}
			f := *columns[i]
			if f.Type == txn.Select {
				v = optionValue(f.Options, v)
			}
			r.err = firstErr(r.err, txn.CheckField(f, v))
			if f.Type == txn.Dec && data.csv && ambiguous.MatchString(v) {
				r.warn("%s: „%s“ wird als Dezimalzahl gelesen, nicht als Tausender", txn.Label(f.Label), v)
			}
			r.in.Fields[f.Name] = v
		}
		if len(fields) > 0 {
			r.key = r.in.Get(fields[0].Name)
		}
		out = append(out, r)
	}
	return out, nil
}

func firstErr(a, b error) error {
	if a != nil {
		return a
	}
	return b
}

// optionValue erlaubt statt des Schlüssels auch den deutschen Text einer Auswahl.
func optionValue(options []txn.Option, v string) string {
	for _, o := range options {
		if strings.EqualFold(v, o.Value) || strings.EqualFold(v, i18n.Resolve(i18n.De, o.Text)) {
			return o.Value
		}
	}
	return v
}

func (o *object) template() []byte {
	head, row := []string{}, []string{}
	for _, f := range o.fields() {
		head, row = append(head, f.Label), append(row, o.example[f.Name])
	}
	return writeCSV([][]string{head, row})
}

// report ist das vollständige Protokoll in Reihenfolge der Datei, immer deutsch.
func (r *result) report() []byte {
	rows := [][]string{{"Zeile", "Nummer", "Bezeichnung", "Ergebnis", "Meldung"}}
	for _, e := range r.entries {
		rows = append(rows, []string{strconv.Itoa(e.line), neutral(e.key), neutral(e.text), i18n.Resolve(i18n.De, e.status), neutral(i18n.Resolve(i18n.De, e.message))})
	}
	return writeCSV(rows)
}

// neutral verhindert, dass eine Tabellenkalkulation fremden Text als Formel ausführt.
func neutral(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func writeCSV(rows [][]string) []byte {
	var b bytes.Buffer
	b.WriteString("\xEF\xBB\xBF") // damit Tabellenkalkulationen UTF-8 erkennen
	w := csv.NewWriter(&b)
	w.Comma, w.UseCRLF = ';', true
	_ = w.WriteAll(rows) // bytes.Buffer meldet keine Fehler
	return b.Bytes()
}
