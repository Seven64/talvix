package material

import (
	"cmp"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/barcode"
	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/pdfa"
	"github.com/talvix/server/internal/txn"
)

const (
	codeLabels = "ZLABEL"
	okPrint    = "PRINT"
	maxLabels  = 500 // je Datei
	labelMime  = "application/pdf"

	// OKLabel ist die Funktion „Etikett drucken" anderer Masken, siehe Labels.
	OKLabel = "LABEL"
)

// labelSize ist ein Etikett quer: width ist die lange Seite, beides in mm.
type labelSize struct {
	code, name    string
	width, height float64
}

// labelSizes sind Rollen für DYMO LabelWriter.
var labelSizes = []labelSize{
	{"11354", "DYMO 11354, 57 × 32 mm", 57, 32},
	{"99012", "DYMO 99012, 89 × 36 mm", 89, 36},
	{"99010", "DYMO 99010, 89 × 28 mm", 89, 28},
	{"11352", "DYMO 11352, 54 × 25 mm", 54, 25},
	{"11355", "DYMO 11355, 51 × 19 mm", 51, 19},
	{"99015", "DYMO 99015, 70 × 54 mm", 70, 54},
	{"99014", "DYMO 99014, 101 × 54 mm", 101, 54},
}

func findSize(code string) *labelSize {
	for i := range labelSizes {
		if labelSizes[i].code == code {
			return &labelSizes[i]
		}
	}
	return nil
}

func sizeOptions() []txn.Option {
	out := make([]txn.Option, len(labelSizes))
	for i, s := range labelSizes {
		out[i] = txn.Option{Value: s.code, Text: s.name}
	}
	return out
}

type labelLine struct {
	number, description string
	code                string // Inhalt des Strichcodes: der Barcode, sonst die Materialnummer
	count               int
}

// Labels ist die Etikettenmaske: als Transaktion ZLABEL oder eingebettet in ein Programm,
// das Open aufruft und bei „Zurück" (Input liefert nil) seine eigene Maske zeigt.
type Labels struct {
	size   string
	active bool
}

func (p *Labels) Active() bool { return p.active }

// Close verlässt die Maske; das gewählte Format bleibt für das nächste Mal.
func (p *Labels) Close() { p.active = false }

// Offer ergänzt „Etikett drucken", wenn der Benutzer Etiketten drucken darf.
func (p *Labels) Offer(c *txn.Ctx, s *txn.Screen) error {
	ok, err := c.Allowed(codeLabels)
	if ok {
		s.Fn(OKLabel, "Etikett drucken", "🏷", "")
	}
	return err
}

// Open zeigt die Maske mit einem Etikett für das Material.
func (p *Labels) Open(c *txn.Ctx, number string) (*txn.Screen, error) {
	if err := c.Check("transaction", codeLabels, "execute"); err != nil {
		return nil, err
	}
	lines, err := findLabels(c, []labelLine{{number: number, count: 1}})
	if err != nil {
		return nil, err
	}
	p.active = true
	return p.screen(lines).WithBack(), nil
}

func (p *Labels) screen(lines []labelLine) *txn.Screen {
	t := txn.Table{Name: "items", Title: "Etiketten", Editable: true, FixedRows: true, Rows: [][]string{}, Columns: []txn.Column{
		{Field: "material", Header: "Material", Type: txn.Char, Width: 130}, {Field: "description", Header: "Bezeichnung", Type: txn.Char, Width: 280},
		{Field: "code", Header: "Barcode", Type: txn.Char, Width: 160},
		{Field: "count", Header: "Anzahl", Type: txn.Numc, Width: 90, Align: "right", Editable: true, Length: 3}}}
	for _, l := range lines {
		t.Rows = append(t.Rows, []string{l.number, l.description, l.code, strconv.Itoa(l.count)})
	}
	return txn.NewScreen("ZLABEL.1", "Etiketten drucken").Add(
		txn.Field{Name: "scan", Label: "Barcode oder Materialnummer", Type: txn.Char, Length: maxBarcode, Help: master.HelpMaterial, Scan: txn.ScanSeries},
		txn.Field{Name: "size", Label: "Etikett", Type: txn.Select, Options: sizeOptions(), Required: true, Value: cmp.Or(p.size, labelSizes[0].code)},
	).AddTable(t).Fn(txn.OKEnter, "Hinzufügen", "✓", "").Fn(okPrint, "Etiketten erzeugen", "🏷", "recommended")
}

// findLabels ergänzt die Angaben aus der Datenbank; count 0 entfernt eine Zeile.
func findLabels(c *txn.Ctx, lines []labelLine) (out []labelLine, err error) {
	numbers := make([]string, len(lines))
	for i, l := range lines {
		numbers[i] = l.number
	}
	rows, err := c.Tx.Query(c, `SELECT number, description, CASE WHEN barcode <> '' THEN barcode ELSE number END FROM material
		WHERE tenant_id = $1 AND number = ANY($2)`, c.TenantID, numbers)
	if err != nil {
		return nil, err
	}
	known := map[string]labelLine{}
	var l labelLine
	if _, err = pgx.ForEachRow(rows, []any{&l.number, &l.description, &l.code}, func() error { known[l.number] = l; return nil }); err != nil {
		return nil, err
	}
	total := 0
	for _, l := range lines {
		m, ok := known[l.number]
		if !ok {
			return nil, txn.Errorf("Material %s ist nicht vorhanden", l.number)
		}
		if m.count = l.count; m.count > 0 {
			out = append(out, m)
		}
		if total += l.count; total > maxLabels {
			return nil, txn.Errorf("Höchstens %d Etiketten auf einmal", maxLabels)
		}
	}
	return out, nil
}

// Input verarbeitet eine Eingabe. Maske nil ohne Fehler: „Zurück" zum einbettenden Programm.
func (p *Labels) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if in.OK == txn.OKBack {
		return nil, nil
	}
	size := findSize(in.Get("size"))
	if size == nil {
		return nil, txn.FieldErrorf("size", "%s: bitte einen Wert aus der Liste wählen", txn.Label("Etikett"))
	}
	var lines []labelLine
	index := map[string]int{}
	add := func(number string, count int) {
		i, ok := index[number]
		if !ok {
			i, index[number] = len(lines), len(lines)
			lines = append(lines, labelLine{number: number})
		}
		lines[i].count += count
	}
	for _, r := range in.Rows["items"] {
		n, _ := strconv.Atoi(r["count"]) // die Laufzeit lässt nur Ziffern durch, leer ist 0
		add(strings.ToUpper(r["material"]), n)
	}
	scanned := ""
	if code := in.Get("scan"); code != "" {
		var err error
		if scanned, err = master.FindScanned(c, "scan", code); err != nil {
			return nil, err
		}
		add(scanned, 1)
	}
	lines, err := findLabels(c, lines)
	if err != nil {
		return nil, err
	}
	if in.OK != okPrint {
		p.size = size.code
		s := p.finish(lines)
		for _, l := range lines {
			if l.number == scanned {
				s.Msg("S", "%s %s: %d Etiketten", l.number, l.description, l.count)
			}
		}
		return s, nil
	}
	if len(lines) == 0 {
		return nil, txn.FieldErrorf("scan", "Bitte mindestens ein Material angeben")
	}
	pdf, count, err := labelPDF(size, lines)
	if err != nil {
		return nil, err
	}
	name := "Etiketten.pdf"
	if len(lines) == 1 {
		name = "Etikett-" + strings.ReplaceAll(lines[0].number, "/", "-") + ".pdf"
	}
	ref, err := c.SaveExport(name, labelMime, pdf)
	if err != nil {
		return nil, err
	}
	p.size = size.code
	s := p.finish(lines).AddFile(ref)
	if count == 1 {
		return s.Msg("S", "1 Etikett erzeugt. Beim Drucken 100 %% und das Etikett %s wählen", size.name), nil
	}
	return s.Msg("S", "%d Etiketten erzeugt. Beim Drucken 100 %% und das Etikett %s wählen", count, size.name), nil
}

func (p *Labels) finish(lines []labelLine) *txn.Screen {
	s := p.screen(lines)
	if p.active {
		s.WithBack()
	}
	return s
}

const (
	mm  = 72 / 25.4
	dot = 72.0 / 300 // ein Druckpunkt des LabelWriter; Striche müssen ganze Punkte breit sein
)

// labelPDF erzeugt eine Seite je Etikett, genau so groß wie das Etikett.
func labelPDF(size *labelSize, lines []labelLine) ([]byte, int, error) {
	d := pdfa.NewSize(pdfa.Meta{Title: "Etiketten", Author: "TALVIX", Created: time.Now()}, size.width*mm, size.height*mm)
	for _, l := range lines {
		bars, err := barcode.Encode(l.code)
		if errors.Is(err, barcode.ErrInvalid) {
			return nil, 0, txn.Errorf("Material %s: Der Barcode %s lässt sich nicht drucken", l.number, l.code)
		}
		if err != nil {
			return nil, 0, err
		}
		module := min(5, math.Floor(size.width*mm/dot/float64(bars.Modules()+2*barcode.Quiet)))
		if module < 2 {
			return nil, 0, txn.Errorf("Material %s: Der Barcode %s ist zu lang für dieses Etikett. Bitte ein breiteres wählen", l.number, l.code)
		}
		for range l.count {
			d.Page()
			drawLabel(d, size, l, bars, module*dot)
		}
	}
	return d.Bytes(), d.Pages(), nil
}

// drawLabel setzt die Bezeichnung nach oben, den Strichcode in die Mitte und die Nummern darunter.
func drawLabel(d *pdfa.Doc, size *labelSize, l labelLine, bars barcode.Bars, module float64) {
	width, height, margin := size.width*mm, size.height*mm, 2*mm
	font, rows := 9.0, 2
	switch {
	case size.height < 25:
		font, rows = 7, 1
	case size.height < 32:
		font = 8
	case size.height > 50:
		font = 14
	}
	center := func(y, size float64, bold bool, s string) {
		d.Text((width-d.TextWidth(s, size, bold))/2, y, size, bold, s)
	}

	y := margin
	text := d.Wrap(l.description, font, true, width-2*margin)
	if len(text) > rows {
		text = text[:rows]
		last := []rune(text[rows-1])
		for len(last) > 0 && d.TextWidth(string(last)+"…", font, true) > width-2*margin {
			last = last[:len(last)-1]
		}
		text[rows-1] = strings.TrimSpace(string(last)) + "…"
	}
	for _, s := range text {
		y += font
		center(y, font, true, s)
	}

	caption := l.code
	if l.code != l.number {
		caption += "  ·  " + l.number
	}
	small := font - 1
	for small > 4 && d.TextWidth(caption, small, false) > width-2*margin {
		small -= 0.5
	}
	center(height-margin, small, false, caption)

	top, bottom := y+font*0.5, height-margin-small*1.2
	// Auf ganze Druckpunkte legen, sonst werden gleich breite Striche verschieden dick.
	x := math.Round((width-float64(bars.Modules())*module)/2/dot) * dot
	for i, w := range bars {
		if i%2 == 0 {
			d.Rect(x, top, float64(w)*module, bottom-top)
		}
		x += float64(w) * module
	}
}

// labelProgram ist ZLABEL.
type labelProgram struct{ Labels }

func (p *labelProgram) Start(*txn.Ctx) (*txn.Screen, error) { return p.screen(nil), nil }
