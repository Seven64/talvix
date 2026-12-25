// Package gobd schreibt Tabellen als ZIP für die Datenträgerüberlassung (Z3): je
// Tabelle eine CSV-Datei, dazu index.xml nach dem Beschreibungsstandard der
// Finanzverwaltung (GDPdU, Stand 01.09.2004), Prüfsummen und eine Lies-mich-Datei.
//
// Die zugehörige Datei gdpdu-01-09-2004.dtd liegt nicht bei, weil ihre
// Weitergabebedingungen nicht geklärt sind. Das Ergebnis wurde nicht mit der
// Prüfsoftware der Finanzverwaltung eingelesen.
package gobd

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"strings"
	"time"
)

// DTDName ist der Name, unter dem index.xml die Dokumenttypdefinition erwartet.
const DTDName = "gdpdu-01-09-2004.dtd"

// MaxSize begrenzt das ZIP, weil es im Speicher und in der Datenbank liegt.
const MaxSize = 200 << 20

// ErrTooLarge: Der Export überschreitet MaxSize.
var ErrTooLarge = errors.New("export zu groß")

type Type int

const (
	Text Type = iota
	Number
	Date // Werte als TT.MM.JJJJ
)

// Column beschreibt eine Spalte. Schlüsselspalten müssen vorn stehen, weil der
// Beschreibungsstandard sie zuerst nennt und die Reihenfolge der CSV-Datei meint.
type Column struct {
	Name, Description string
	Type              Type
	Decimals          int
	Key               bool
}

// ForeignKey verweist auf den Schlüssel einer anderen Tabelle.
type ForeignKey struct {
	Columns []string
	Table   string
}

type Table struct {
	File, Name, Description string
	Columns                 []Column
	Refs                    []ForeignKey
}

// Info sind die Angaben zum Export.
type Info struct {
	Company, Location, Comment string
	From, To, Created          time.Time
	DTD                        []byte // vom Betreiber bereitgestellt, sonst leer
}

// FileInfo ist eine Zeile des Nachweises.
type FileInfo struct {
	Name    string `json:"name"`
	Records int    `json:"records"`
	Size    int    `json:"size"`
	SHA256  string `json:"sha256"`
}

type Writer struct {
	info    Info
	buf     bytes.Buffer
	zip     *zip.Writer
	tables  []Table
	files   []FileInfo
	Defused int // Texte mit vorangestelltem Apostroph
}

func New(info Info) *Writer {
	w := &Writer{info: info}
	w.zip = zip.NewWriter(&w.buf)
	return w
}

func (w *Writer) add(name string, records int, content []byte) error {
	f, err := w.zip.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: w.info.Created})
	if err != nil {
		return err
	}
	if _, err := f.Write(content); err != nil {
		return err
	}
	if w.buf.Len() > MaxSize {
		return ErrTooLarge
	}
	sum := sha256.Sum256(content)
	w.files = append(w.files, FileInfo{name, records, len(content), hex.EncodeToString(sum[:])})
	return nil
}

// Table schreibt eine Tabelle; rows ruft emit je Zeile mit einem Wert je Spalte auf.
func (w *Writer) Table(t Table, rows func(emit func(values []string) error) error) error {
	keys := true
	names := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		if c.Key && !keys {
			return fmt.Errorf("gobd: %s: Schlüsselspalte %s steht nicht vorn", t.File, c.Name)
		}
		keys = keys && c.Key
		names[i] = quote(c.Name)
	}
	out := &bytes.Buffer{}
	out.WriteString(strings.Join(names, ";") + "\r\n")
	count := 0
	if err := rows(func(values []string) error {
		if len(values) != len(t.Columns) {
			return fmt.Errorf("gobd: %s: %d Werte für %d Spalten", t.File, len(values), len(t.Columns))
		}
		for i, v := range values {
			if i > 0 {
				out.WriteByte(';')
			}
			if t.Columns[i].Type == Text {
				if v = clean(v); v != "" && strings.IndexByte("=+-@", v[0]) >= 0 {
					v = "'" + v
					w.Defused++
				}
				v = quote(v)
			}
			out.WriteString(v)
		}
		out.WriteString("\r\n")
		if count++; out.Len() > MaxSize {
			return ErrTooLarge
		}
		return nil
	}); err != nil {
		return err
	}
	w.tables = append(w.tables, t)
	return w.add(t.File, count, out.Bytes())
}

// clean ersetzt Steuerzeichen: Ein Zeilenumbruch im Text würde den Satz teilen.
func clean(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return ' '
		}
		return r
	}, s))
}

func quote(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

// Close schreibt index.xml, Prüfsummen und Lies-mich-Datei und liefert das ZIP.
func (w *Writer) Close() ([]byte, []FileInfo, error) {
	tables := len(w.files)
	if err := w.add("index.xml", 0, w.index()); err != nil {
		return nil, nil, err
	}
	if len(w.info.DTD) > 0 {
		if err := w.add(DTDName, 0, w.info.DTD); err != nil {
			return nil, nil, err
		}
	}
	if err := w.add("LIESMICH.txt", 0, w.readme(w.files[:tables])); err != nil {
		return nil, nil, err
	}
	sums := &strings.Builder{}
	for _, f := range w.files {
		fmt.Fprintf(sums, "%s  %s\n", f.SHA256, f.Name)
	}
	list := w.files
	if err := w.add("SHA256SUMS.txt", 0, []byte(sums.String())); err != nil {
		return nil, nil, err
	}
	if err := w.zip.Close(); err != nil {
		return nil, nil, err
	}
	return w.buf.Bytes(), list, nil
}

func (w *Writer) readme(files []FileInfo) []byte {
	b := &strings.Builder{}
	line := func(format string, args ...any) { fmt.Fprintf(b, format+"\r\n", args...) }
	line("Datenträgerüberlassung aus TALVIX")
	line("")
	line("Firma: %s", clean(w.info.Company))
	line("Zeitraum: %s bis %s", w.info.From.Format("02.01.2006"), w.info.To.Format("02.01.2006"))
	line("Erstellt: %s", w.info.Created.UTC().Format("02.01.2006 15:04:05 UTC"))
	line("%s", w.info.Comment)
	line("")
	line("Format: UTF-8, Trennzeichen Semikolon, Texte in Anführungszeichen, Dezimalkomma, Datum TT.MM.JJJJ,")
	line("Zeilenende CR LF. Die erste Zeile jeder Datei enthält die Spaltennamen; index.xml beschreibt die")
	line("Daten ab Zeile 2.")
	if len(w.info.DTD) == 0 {
		line("Die Datei %s der Finanzverwaltung liegt nicht bei. Verlangt die Prüfsoftware sie,", DTDName)
		line("ist sie neben index.xml zu legen.")
	}
	line("Zeilenumbrüche und andere Steuerzeichen in Texten sind durch Leerzeichen ersetzt.")
	line("Texte, die mit = + - @ beginnen, tragen ein vorangestelltes Hochkomma, damit Tabellenprogramme sie")
	line("nicht als Formel ausführen. Betroffene Werte in diesem Export: %d.", w.Defused)
	line("")
	line("Datei; Datensätze; Bytes; SHA-256")
	for _, f := range files {
		line("%s; %d; %d; %s", f.Name, f.Records, f.Size, f.SHA256)
	}
	return []byte(b.String())
}

func (w *Writer) index() []byte {
	b := &bytes.Buffer{}
	b.WriteString(xml.Header + "<!DOCTYPE DataSet SYSTEM \"" + DTDName + "\">\n<DataSet>\n")
	el := func(indent, name, value string) {
		b.WriteString(indent + "<" + name + ">")
		_ = xml.EscapeText(b, []byte(clean(value)))
		b.WriteString("</" + name + ">\n")
	}
	el("  ", "Version", "1.0")
	b.WriteString("  <DataSupplier>\n")
	el("    ", "Name", w.info.Company)
	el("    ", "Location", w.info.Location)
	el("    ", "Comment", w.info.Comment)
	b.WriteString("  </DataSupplier>\n  <Media>\n")
	el("    ", "Name", "TALVIX-Export")
	for _, t := range w.tables {
		b.WriteString("    <Table>\n")
		el("      ", "URL", t.File)
		el("      ", "Name", t.Name)
		el("      ", "Description", t.Description)
		b.WriteString("      <Validity>\n        <Range>\n")
		el("          ", "From", w.info.From.Format("02.01.2006"))
		el("          ", "To", w.info.To.Format("02.01.2006"))
		b.WriteString("        </Range>\n")
		el("        ", "Format", "DD.MM.YYYY")
		b.WriteString("      </Validity>\n      <UTF8/>\n")
		el("      ", "DecimalSymbol", ",")
		el("      ", "DigitGroupingSymbol", ".")
		b.WriteString("      <Range>\n        <From>2</From>\n      </Range>\n      <VariableLength>\n")
		el("        ", "ColumnDelimiter", ";")
		// Zeilentrenner als Zeichenverweis; der Vorgabewert CR LF steht zur Klarheit dabei.
		b.WriteString("        <RecordDelimiter>&#13;&#10;</RecordDelimiter>\n        <TextEncapsulator>&#34;</TextEncapsulator>\n")
		for _, c := range t.Columns {
			name := "VariableColumn"
			if c.Key {
				name = "VariablePrimaryKey"
			}
			b.WriteString("        <" + name + ">\n")
			el("          ", "Name", c.Name)
			if c.Description != "" {
				el("          ", "Description", c.Description)
			}
			switch c.Type {
			case Number:
				b.WriteString("          <Numeric>\n")
				el("            ", "Accuracy", fmt.Sprint(c.Decimals))
				b.WriteString("          </Numeric>\n")
			case Date:
				b.WriteString("          <Date>\n")
				el("            ", "Format", "DD.MM.YYYY")
				b.WriteString("          </Date>\n")
			default:
				b.WriteString("          <AlphaNumeric/>\n")
			}
			b.WriteString("        </" + name + ">\n")
		}
		for _, r := range t.Refs {
			b.WriteString("        <ForeignKey>\n")
			for _, c := range r.Columns {
				el("          ", "Name", c)
			}
			el("          ", "References", r.Table)
			b.WriteString("        </ForeignKey>\n")
		}
		b.WriteString("      </VariableLength>\n    </Table>\n")
	}
	b.WriteString("  </Media>\n</DataSet>\n")
	return b.Bytes()
}
