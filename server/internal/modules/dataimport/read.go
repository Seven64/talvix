package dataimport

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"io"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/talvix/server/internal/txn"
)

// Grenzen: Eingabedateien sind nicht vertrauenswürdig. Der Upload selbst ist auf
// files.MaxUpload begrenzt.
const (
	maxRows     = 10000
	maxColumns  = 60
	maxCell     = 5000     // Zeichen
	maxPart     = 64 << 20 // entpackte Bytes je Teil einer XLSX-Datei
	maxText     = 32 << 20 // Bytes aller Zelltexte
	maxEntries  = 1000     // Dateien im ZIP
	maxXMLDepth = 32
)

// sheet ist der Inhalt einer Datei als Text; Line ist die Zeilennummer in der Datei.
type sheet struct {
	rows []sheetRow
	csv  bool
}

type sheetRow struct {
	Line  int
	Cells []string
}

// Row ist eine Zeile einer Tabelle, die Kopfzeile eingeschlossen.
type Row = sheetRow

// Read liest CSV oder XLSX mit denselben Grenzen wie die Datenübernahme.
func Read(content []byte) ([]Row, error) {
	s, err := read(content)
	if err != nil {
		return nil, err
	}
	return s.rows, nil
}

func (s *sheet) add(line int, cells []string, text *int) error {
	empty := true
	for i, v := range cells {
		cells[i] = strings.TrimSpace(v)
		empty = empty && cells[i] == ""
		*text += len(v)
		if utf8.RuneCountInString(cells[i]) > maxCell {
			return txn.Errorf("Zeile %d: Ein Feld hat mehr als %d Zeichen", line, maxCell)
		}
	}
	switch {
	case empty:
		return nil
	case len(cells) > maxColumns:
		return txn.Errorf("Zeile %d: höchstens %d Spalten", line, maxColumns)
	case len(s.rows) > maxRows: // die Kopfzeile zählt nicht mit
		return txn.Errorf("Die Datei hat mehr als %d Datenzeilen. Bitte aufteilen", maxRows)
	case *text > maxText:
		return errTooBig()
	}
	s.rows = append(s.rows, sheetRow{line, cells})
	return nil
}

func errTooBig() error { return txn.Errorf("Die Datei ist entpackt zu groß") }

// read erkennt das Format am Inhalt, nicht am Dateinamen.
func read(content []byte) (*sheet, error) {
	switch {
	case bytes.HasPrefix(content, []byte("PK\x03\x04")):
		return readXLSX(content)
	case bytes.HasPrefix(content, []byte{0xD0, 0xCF, 0x11, 0xE0}):
		return nil, txn.Errorf("Das alte Excel-Format XLS wird nicht gelesen. Bitte als XLSX oder CSV speichern")
	case bytes.HasPrefix(content, []byte{0xFF, 0xFE}), bytes.HasPrefix(content, []byte{0xFE, 0xFF}):
		return nil, txn.Errorf("Die Datei ist in UTF-16 gespeichert. Bitte als CSV UTF-8 speichern")
	}
	return readCSV(content)
}

// windows1252 sind die Zeichen 0x80 bis 0x9F; alle übrigen entsprechen Unicode.
var windows1252 = [32]rune{'€', 0xFFFD, '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', 0xFFFD, 'Ž', 0xFFFD,
	0xFFFD, '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', 0xFFFD, 'ž', 'Ÿ'}

func decode(b []byte) string {
	b = bytes.TrimPrefix(b, []byte("\xEF\xBB\xBF"))
	if utf8.Valid(b) {
		return string(b)
	}
	var s strings.Builder
	s.Grow(len(b) + len(b)/8)
	for _, x := range b {
		if x >= 0x80 && x < 0xA0 {
			s.WriteRune(windows1252[x-0x80])
		} else {
			s.WriteRune(rune(x))
		}
	}
	return s.String()
}

// delimiter ist das häufigste Trennzeichen der ersten Zeile außerhalb von Anführungszeichen.
func delimiter(s string) rune {
	counts, quoted := map[rune]int{}, false
	for _, r := range strings.TrimLeft(s, "\r\n") {
		if r == '"' {
			quoted = !quoted
		}
		if quoted {
			continue
		}
		if r == '\n' || r == '\r' {
			break
		}
		counts[r]++
	}
	best := ';'
	for _, r := range []rune{',', '\t', '|'} {
		if counts[r] > counts[best] {
			best = r
		}
	}
	return best
}

func readCSV(content []byte) (*sheet, error) {
	text := decode(content)
	if strings.ContainsRune(text, 0) {
		return nil, txn.Errorf("Die Datei ist weder CSV noch XLSX")
	}
	r := csv.NewReader(strings.NewReader(text))
	r.Comma, r.FieldsPerRecord = delimiter(text), -1
	out, size := &sheet{csv: true}, 0
	for {
		cells, err := r.Read()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		var pe *csv.ParseError
		if errors.As(err, &pe) {
			return nil, txn.Errorf("Zeile %d: Anführungszeichen sind nicht richtig geschlossen", pe.Line)
		}
		if err != nil {
			return nil, err
		}
		line, _ := r.FieldPos(0)
		if err := out.add(line, cells, &size); err != nil {
			return nil, err
		}
	}
}

// --- XLSX ---

var errXLSX = errors.New("xlsx")

func badXLSX() error {
	return txn.Errorf("Die XLSX-Datei ist beschädigt oder hat einen nicht unterstützten Aufbau")
}

func readXLSX(content []byte) (*sheet, error) {
	out, err := parseXLSX(content)
	var ue *txn.UserError
	if err != nil && !errors.As(err, &ue) {
		return nil, badXLSX()
	}
	return out, err
}

func parseXLSX(content []byte) (*sheet, error) {
	z, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return nil, err
	}
	if len(z.File) > maxEntries {
		return nil, errTooBig()
	}
	parts := map[string]*zip.File{}
	for _, f := range z.File {
		parts[strings.TrimPrefix(f.Name, "/")] = f
	}
	name, err := firstSheet(parts)
	if err != nil {
		return nil, err
	}
	shared, err := sharedStrings(parts["xl/sharedStrings.xml"])
	if err != nil {
		return nil, err
	}
	if parts[name] == nil {
		return nil, errXLSX
	}
	return readSheet(parts[name], shared)
}

// limited meldet einen Fehler, statt wie io.LimitReader still zu enden.
type limited struct {
	r    io.Reader
	left int64
}

func (l *limited) Read(p []byte) (int, error) {
	n, err := l.r.Read(p)
	if l.left -= int64(n); l.left < 0 {
		return 0, errTooBig()
	}
	return n, err
}

// walk liest einen XML-Teil als Folge von Token. encoding/xml löst weder externe noch
// selbst definierte Entitäten auf; eine DTD wird trotzdem abgelehnt.
func walk(f *zip.File, fn func(t xml.Token) error) error {
	if f.UncompressedSize64 > maxPart {
		return errTooBig()
	}
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	d, depth := xml.NewDecoder(&limited{r, maxPart}), 0
	for {
		t, err := d.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		switch t.(type) {
		case xml.StartElement:
			if depth++; depth > maxXMLDepth {
				return errXLSX
			}
		case xml.EndElement:
			depth--
		case xml.Directive:
			return errXLSX
		}
		if err := fn(t); err != nil {
			return err
		}
	}
}

func attr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// firstSheet liefert den Pfad des ersten Tabellenblatts der Mappe.
func firstSheet(parts map[string]*zip.File) (string, error) {
	book, rels := parts["xl/workbook.xml"], parts["xl/_rels/workbook.xml.rels"]
	if book == nil || rels == nil {
		return "", errXLSX
	}
	id, target := "", ""
	if err := walk(book, func(t xml.Token) error {
		if e, ok := t.(xml.StartElement); ok && e.Name.Local == "sheet" && id == "" {
			for _, a := range e.Attr {
				if a.Name.Local == "id" && a.Name.Space != "" {
					id = a.Value
				}
			}
		}
		return nil
	}); err != nil {
		return "", err
	}
	if err := walk(rels, func(t xml.Token) error {
		if e, ok := t.(xml.StartElement); ok && e.Name.Local == "Relationship" && attr(e, "Id") == id {
			target = attr(e, "Target")
		}
		return nil
	}); err != nil {
		return "", err
	}
	if id == "" || target == "" {
		return "", errXLSX
	}
	if strings.HasPrefix(target, "/") {
		return target[1:], nil
	}
	return path.Join("xl", target), nil
}

func sharedStrings(f *zip.File) (out []string, err error) {
	if f == nil {
		return nil, nil
	}
	var b strings.Builder
	inText, phonetic, size := false, false, 0
	err = walk(f, func(t xml.Token) error {
		switch e := t.(type) {
		case xml.StartElement:
			switch e.Name.Local {
			case "si":
				b.Reset()
			case "rPh":
				phonetic = true
			case "t":
				inText = !phonetic
			}
		case xml.EndElement:
			switch e.Name.Local {
			case "si":
				if size += b.Len() + 16; size > maxText {
					return errTooBig()
				}
				out = append(out, b.String())
			case "rPh":
				phonetic = false
			case "t":
				inText = false
			}
		case xml.CharData:
			if inText {
				b.Write(e)
			}
		}
		return nil
	})
	return out, err
}

// column liest die Spalte aus einem Bezug wie „AB12" (ab 0), -1 ohne Buchstaben.
func column(ref string) int {
	n := 0
	for i := 0; i < len(ref) && ref[i] >= 'A' && ref[i] <= 'Z' && i < 4; i++ {
		n = n*26 + int(ref[i]-'A') + 1
	}
	return n - 1
}

// number gibt eine Zahl so aus, wie die Tabellenkalkulation sie zeigt: Sie speichert
// 1,1 zum Beispiel als 1.1000000000000001, gültig sind nur 15 Stellen.
func number(v string) string {
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return v
	}
	if f, err = strconv.ParseFloat(strconv.FormatFloat(f, 'g', 15, 64), 64); err != nil {
		return v
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func readSheet(f *zip.File, shared []string) (*sheet, error) {
	out, size := &sheet{}, 0
	var cells []string
	var value strings.Builder
	var kind string
	line, col, inValue := 0, -1, false
	err := walk(f, func(t xml.Token) error {
		switch e := t.(type) {
		case xml.StartElement:
			switch e.Name.Local {
			case "row":
				line++
				if n, err := strconv.Atoi(attr(e, "r")); err == nil && n > 0 {
					line = n
				}
				cells, col = nil, -1
			case "c":
				col++
				if n := column(attr(e, "r")); n >= 0 {
					col = n
				}
				kind = attr(e, "t")
				value.Reset()
			case "v", "t":
				inValue = true
			}
		case xml.EndElement:
			switch e.Name.Local {
			case "v", "t":
				inValue = false
			case "c":
				v := value.String()
				switch kind {
				case "s":
					n, err := strconv.Atoi(strings.TrimSpace(v))
					if err != nil || n < 0 || n >= len(shared) {
						return errXLSX
					}
					v = shared[n]
				case "e":
					return txn.Errorf("Zeile %d, Spalte %d enthält einen Fehlerwert (%s)", line, col+1, v)
				case "", "n":
					v = number(v)
				}
				if v == "" {
					return nil
				}
				if col >= maxColumns {
					return txn.Errorf("Zeile %d: höchstens %d Spalten", line, maxColumns)
				}
				for len(cells) <= col {
					cells = append(cells, "")
				}
				cells[col] = v
			case "row":
				return out.add(line, cells, &size)
			}
		case xml.CharData:
			if inValue {
				value.Write(e)
			}
		}
		return nil
	})
	return out, err
}
