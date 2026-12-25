package dataimport

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"
)

type part struct{ name, body string }

const relNS = `xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`

func workbook(sheetXML, shared string, extra ...part) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	parts := append([]part{
		{"xl/workbook.xml", `<workbook ` + relNS + `><sheets><sheet name="A" sheetId="1" r:id="rId7"/><sheet name="B" sheetId="2" r:id="rId8"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<Relationships><Relationship Id="rId8" Target="worksheets/x.xml"/><Relationship Id="rId7" Target="worksheets/sheet1.xml"/></Relationships>`},
		{"xl/worksheets/sheet1.xml", sheetXML}, {"xl/sharedStrings.xml", shared}}, extra...)
	for _, p := range parts {
		w, _ := z.Create(p.name)
		_, _ = w.Write([]byte(p.body))
	}
	_ = z.Close()
	return b.Bytes()
}

func flat(s *sheet) string {
	var b strings.Builder
	for _, r := range s.rows {
		fmt.Fprintf(&b, "%d:%s\n", r.Line, strings.Join(r.Cells, "|"))
	}
	return b.String()
}

func TestCSVLesen(t *testing.T) {
	for name, tc := range map[string]struct{ in, want string }{
		"UTF-8 mit BOM":     {"\xEF\xBB\xBFNr;Name\r\n1;Größe\r\n", "1:Nr|Name\n2:1|Größe\n"},
		"UTF-8 ohne BOM":    {"Nr,Name\n1,Größe\n", "1:Nr|Name\n2:1|Größe\n"},
		"Windows-1252":      {"Nr\tName\n1\tGr\xF6\xDFe \x80\n", "1:Nr|Name\n2:1|Größe €\n"},
		"Anführungszeichen": {"Nr;\"a,b,c,d\"\n1;\"x;\ny\"\n\n;;\n3;z", "1:Nr|a,b,c,d\n2:1|x;\ny\n6:3|z\n"},
		"Pipe":              {"a|b\n1|2", "1:a|b\n2:1|2\n"},
	} {
		s, err := read([]byte(tc.in))
		if err != nil {
			t.Errorf("%s: %v", name, err)
		} else if got := flat(s); got != tc.want {
			t.Errorf("%s: %q, erwartet %q", name, got, tc.want)
		}
	}
	for name, in := range map[string]string{
		"offenes Anführungszeichen": "a;b\n1;\"x", "UTF-16": "\xFF\xFEa\x00", "XLS": "\xD0\xCF\x11\xE0", "Binär": "a;b\n\x00;1",
		"zu viele Zeilen": strings.Repeat("a;b\n", maxRows+2), "zu viele Spalten": strings.Repeat("a;", maxColumns+1), "langes Feld": "a;" + strings.Repeat("x", maxCell+1),
	} {
		if _, err := read([]byte(in)); err == nil {
			t.Errorf("%s angenommen", name)
		}
	}
	if s, err := read([]byte(strings.Repeat("a;b\n", maxRows+1))); err != nil || len(s.rows) != maxRows+1 {
		t.Error("Höchstzahl abgelehnt", err)
	}
}

func TestXLSXLesen(t *testing.T) {
	sheetXML := `<worksheet><sheetData><row r="1"><c r="A1" t="s"><v>0</v></c><c r="C1" t="inlineStr"><is><t>Wert</t></is></c></row>
		<row r="4"><c r="A4"><v>100001</v></c><c r="C4"><v>1.1000000000000001</v></c></row><row r="5"/>
		<row r="6"><c r="A6" t="str"><f>A1</f><v>x</v></c><c r="B6"><v>1E-3</v></c></row></sheetData></worksheet>`
	shared := `<sst><si><r><t>Num</t></r><r><t>mer</t></r><rPh><t>falsch</t></rPh></si></sst>`
	s, err := read(workbook(sheetXML, shared))
	if err != nil {
		t.Fatal(err)
	}
	if got := flat(s); got != "1:Nummer||Wert\n4:100001||1.1\n6:x|0.001\n" {
		t.Errorf("%q", got)
	}
}

func TestXLSXAblehnen(t *testing.T) {
	cellXML := func(c string) string { return `<worksheet><sheetData><row>` + c + `</row></sheetData></worksheet>` }
	bomb := workbook(cellXML(`<c><v>`+strings.Repeat("0", maxPart+10)+`</v></c>`), `<sst/>`)
	if len(bomb) > 1<<20 {
		t.Fatalf("Testdatei zu groß: %d", len(bomb))
	}
	many := []part{}
	for i := range maxEntries {
		many = append(many, part{fmt.Sprint("x", i), ""})
	}
	for name, in := range map[string][]byte{
		"ZIP-Bombe":       bomb,
		"viele Einträge":  workbook(cellXML(""), "<sst/>", many...),
		"DTD":             workbook(`<!DOCTYPE x [<!ENTITY a "b">]>`+cellXML(`<c t="str"><v>&a;</v></c>`), "<sst/>"),
		"Fehlerwert":      workbook(cellXML(`<c t="e"><v>#REF!</v></c>`), "<sst/>"),
		"falscher Index":  workbook(cellXML(`<c t="s"><v>9</v></c>`), "<sst/>"),
		"negativer Index": workbook(cellXML(`<c t="s"><v>-1</v></c>`), "<sst/>"),
		"Spalte zu weit":  workbook(cellXML(`<c r="ZZZ1"><v>1</v></c>`), "<sst/>"),
		"tiefes XML":      workbook(strings.Repeat("<a>", 100), "<sst/>"),
		"kaputtes ZIP":    []byte("PK\x03\x04kaputt"),
	} {
		if _, err := read(in); err == nil {
			t.Errorf("%s angenommen", name)
		}
	}
}

func FuzzRead(f *testing.F) {
	f.Add([]byte("a;b\n1;2"))
	f.Add(workbook(`<worksheet><sheetData><row><c t="s"><v>0</v></c></row></sheetData></worksheet>`, `<sst><si><t>x</t></si></sst>`))
	f.Fuzz(func(t *testing.T, in []byte) { _, _ = read(in) })
}

func TestNeutral(t *testing.T) {
	for in, want := range map[string]string{"=1+1": "'=1+1", "@x": "'@x", "-1": "'-1", "+1": "'+1", "a=b": "a=b", "": ""} {
		if got := neutral(in); got != want {
			t.Errorf("%q → %q", in, got)
		}
	}
}
