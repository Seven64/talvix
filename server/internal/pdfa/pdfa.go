// Package pdfa schreibt einfache Textdokumente als PDF/A-3b (ISO 19005-3): Schriften
// eingebettet, XMP-Metadaten, sRGB als Ausgabeprofil, Dateien als Anhang. Außerdem
// liest es Anhänge aus fremden PDF-Dateien (read.go).
//
// Schrift ist „Go" (golang.org/x/image/font/gofont, BSD-3-Clause). Zeichen, die sie
// nicht kennt, erscheinen als „?".
package pdfa

import (
	"bytes"
	"compress/zlib"
	"crypto/md5" //nolint:gosec // von PDF für die Prüfsumme der Anhänge vorgegeben
	"encoding/xml"
	"fmt"
	"strings"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// A4 in Punkt; der Ursprung für alle Koordinaten ist hier links oben.
const (
	Width  = 595.28
	Height = 841.89
)

// Meta sind die Angaben in den XMP-Metadaten.
type Meta struct {
	Title, Author string
	Created       time.Time
	// FacturX ergänzt die Metadaten für ZUGFeRD: Profilname wie „EN 16931".
	FacturX string
}

type attachment struct {
	name, mime, relation, description string
	content                           []byte
}

// Doc ist ein entstehendes Dokument.
type Doc struct {
	meta  Meta
	fonts [2]*face
	width, height float64
	pages []*bytes.Buffer
	files []attachment
}

type face struct {
	name string
	ttf  []byte
	font *sfnt.Font
	buf  sfnt.Buffer
	em   int
	used map[sfnt.GlyphIndex]rune
}

func newFace(name string, ttf []byte) *face {
	f, err := sfnt.Parse(ttf)
	if err != nil {
		panic("pdfa: eingebaute Schrift: " + err.Error())
	}
	return &face{name: name, ttf: ttf, font: f, em: int(f.UnitsPerEm()), used: map[sfnt.GlyphIndex]rune{}}
}

// glyph liefert das Schriftzeichen; unbekannte werden zu „?".
func (f *face) glyph(r rune) sfnt.GlyphIndex {
	g, err := f.font.GlyphIndex(&f.buf, r)
	if err != nil || g == 0 {
		r = '?'
		g, _ = f.font.GlyphIndex(&f.buf, r)
	}
	if _, ok := f.used[g]; !ok {
		f.used[g] = r
	}
	return g
}

// advance ist die Breite in Tausendstel der Schriftgröße.
func (f *face) advance(g sfnt.GlyphIndex) float64 {
	a, err := f.font.GlyphAdvance(&f.buf, g, fixed.I(f.em), font.HintingNone)
	if err != nil {
		return 0
	}
	return float64(a) / 64 * 1000 / float64(f.em)
}

func New(m Meta) *Doc {
	return &Doc{meta: m, width: Width, height: Height, fonts: [2]*face{newFace("GoRegular", goregular.TTF), newFace("GoBold", gobold.TTF)}}
}

// NewSize legt ein Dokument an, dessen Seiten width × height Punkt groß sind, etwa Etiketten.
func NewSize(m Meta, width, height float64) *Doc {
	d := New(m)
	d.width, d.height = width, height
	return d
}

// Page beginnt eine neue Seite.
func (d *Doc) Page() { d.pages = append(d.pages, &bytes.Buffer{}) }

// Pages ist die Zahl der Seiten; SetPage wählt eine zum Nachtragen (Fußzeile).
func (d *Doc) Pages() int { return len(d.pages) }

func (d *Doc) face(bold bool) (*face, int) {
	if bold {
		return d.fonts[1], 1
	}
	return d.fonts[0], 0
}

// TextWidth misst eine Zeile in Punkt.
func (d *Doc) TextWidth(s string, size float64, bold bool) (w float64) {
	f, _ := d.face(bold)
	for _, r := range s {
		w += f.advance(f.glyph(r))
	}
	return w * size / 1000
}

// TextOn schreibt eine Zeile auf Seite n (ab 0); y ist die Grundlinie.
func (d *Doc) TextOn(n int, x, y, size float64, bold bool, s string) {
	f, i := d.face(bold)
	hex := &strings.Builder{}
	for _, r := range s {
		fmt.Fprintf(hex, "%04X", f.glyph(r))
	}
	if hex.Len() > 0 {
		fmt.Fprintf(d.pages[n], "BT /F%d %.2f Tf %.2f %.2f Td <%s> Tj ET\n", i, size, x, d.height-y, hex)
	}
}

func (d *Doc) Text(x, y, size float64, bold bool, s string) {
	d.TextOn(len(d.pages)-1, x, y, size, bold, s)
}

// TextRight schreibt rechtsbündig bis x.
func (d *Doc) TextRight(x, y, size float64, bold bool, s string) {
	d.Text(x-d.TextWidth(s, size, bold), y, size, bold, s)
}

func (d *Doc) Line(x1, y1, x2, y2 float64) {
	fmt.Fprintf(d.pages[len(d.pages)-1], "0.5 w %.2f %.2f m %.2f %.2f l S\n", x1, d.height-y1, x2, d.height-y2)
}

// Rect füllt ein Rechteck schwarz; x und y sind seine Ecke links oben.
func (d *Doc) Rect(x, y, width, height float64) {
	fmt.Fprintf(d.pages[len(d.pages)-1], "%.3f %.3f %.3f %.3f re f\n", x, d.height-y-height, width, height)
}

// Wrap bricht Text auf die Breite um; zu lange Wörter werden getrennt.
func (d *Doc) Wrap(s string, size float64, bold bool, width float64) (out []string) {
	for _, para := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			next := strings.TrimSpace(line + " " + word)
			if d.TextWidth(next, size, bold) <= width {
				line = next
				continue
			}
			if line != "" {
				out = append(out, line)
			}
			line = ""
			for _, r := range word {
				if line != "" && d.TextWidth(line+string(r), size, bold) > width {
					out = append(out, line)
					line = ""
				}
				line += string(r)
			}
		}
		out = append(out, line)
	}
	return out
}

// Attach bettet eine Datei ein. relation ist der Wert von AFRelationship, etwa
// „Alternative" (dieselbe Rechnung) oder „Supplement".
func (d *Doc) Attach(name, mime, relation, description string, content []byte) {
	d.files = append(d.files, attachment{name, mime, relation, description, content})
}

// writer nummeriert Objekte und merkt sich ihre Lage für die Querverweistabelle.
type writer struct {
	bytes.Buffer
	offsets []int
}

func (w *writer) reserve() int { w.offsets = append(w.offsets, 0); return len(w.offsets) }

func (w *writer) object(n int, format string, args ...any) {
	w.offsets[n-1] = w.Len()
	fmt.Fprintf(w, "%d 0 obj\n", n)
	fmt.Fprintf(w, format, args...)
	w.WriteString("\nendobj\n")
}

func (w *writer) stream(n int, dict string, data []byte, compress bool) {
	if compress {
		z := &bytes.Buffer{}
		zw := zlib.NewWriter(z)
		_, _ = zw.Write(data)
		_ = zw.Close()
		data, dict = z.Bytes(), dict+" /Filter /FlateDecode"
	}
	w.offsets[n-1] = w.Len()
	fmt.Fprintf(w, "%d 0 obj\n<< %s /Length %d >>\nstream\n", n, dict, len(data))
	w.Write(data)
	w.WriteString("\nendstream\nendobj\n")
}

// textString schreibt Text als UTF-16BE-Hexfolge und ist damit immer sicher maskiert.
func textString(s string) string {
	b := &strings.Builder{}
	b.WriteString("<FEFF")
	for _, r := range s {
		if r > 0xFFFF {
			r -= 0x10000
			fmt.Fprintf(b, "%04X%04X", 0xD800+(r>>10), 0xDC00+(r&0x3FF))
			continue
		}
		fmt.Fprintf(b, "%04X", r)
	}
	return b.String() + ">"
}

// nameToken maskiert einen PDF-Namen, etwa „text/xml" als „text#2Fxml".
func nameToken(s string) string {
	b := &strings.Builder{}
	for _, c := range []byte(s) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("-_.+", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(b, "#%02X", c)
		}
	}
	return b.String()
}

func pdfDate(t time.Time) string { return t.UTC().Format("(D:20060102150405Z)") }

// Bytes schließt das Dokument ab.
func (d *Doc) Bytes() []byte {
	w := &writer{}
	// Vier Bytes über 127 kennzeichnen die Datei als binär.
	w.WriteString("%PDF-1.7\n%\xE2\xE3\xCF\xD3\n")
	catalog, pages, meta, icc := w.reserve(), w.reserve(), w.reserve(), w.reserve()

	fontRefs := ""
	for i, f := range d.fonts {
		n := w.reserve()
		fontRefs += fmt.Sprintf("/F%d %d 0 R ", i, n)
		f.write(w, n)
	}
	kids := ""
	for _, p := range d.pages {
		page, content := w.reserve(), w.reserve()
		kids += fmt.Sprintf("%d 0 R ", page)
		w.object(page, "<< /Type /Page /Parent %d 0 R /MediaBox [0 0 %.2f %.2f] /Resources << /Font << %s>> >> /Contents %d 0 R >>",
			pages, d.width, d.height, fontRefs, content)
		w.stream(content, "", p.Bytes(), true)
	}
	w.object(pages, "<< /Type /Pages /Count %d /Kids [ %s] >>", len(d.pages), kids)
	w.stream(icc, "/N 3", srgbProfile(), true)
	w.stream(meta, "/Type /Metadata /Subtype /XML", d.xmp(), false)

	extra := ""
	if len(d.files) > 0 {
		names, refs := "", ""
		for _, f := range d.files {
			spec, file := w.reserve(), w.reserve()
			w.stream(file, fmt.Sprintf("/Type /EmbeddedFile /Subtype /%s /Params << /Size %d /ModDate %s /CheckSum <%X> >>", nameToken(f.mime),
				len(f.content), pdfDate(d.meta.Created), md5.Sum(f.content)), f.content, true) //nolint:gosec // siehe Import
			w.object(spec, "<< /Type /Filespec /F %s /UF %s /Desc %s /AFRelationship /%s /EF << /F %d 0 R /UF %d 0 R >> >>",
				textString(f.name), textString(f.name), textString(f.description), nameToken(f.relation), file, file)
			names += fmt.Sprintf("%s %d 0 R ", textString(f.name), spec)
			refs += fmt.Sprintf("%d 0 R ", spec)
		}
		extra = fmt.Sprintf(" /Names << /EmbeddedFiles << /Names [ %s] >> >> /AF [ %s]", names, refs)
	}
	w.object(catalog, "<< /Type /Catalog /Pages %d 0 R /Metadata %d 0 R /Lang (de-DE) /OutputIntents [ << /Type /OutputIntent /S /GTS_PDFA1 "+
		"/OutputConditionIdentifier (sRGB) /Info (sRGB IEC61966-2.1) /DestOutputProfile %d 0 R >> ]%s >>", pages, meta, icc, extra)

	start := w.Len()
	fmt.Fprintf(w, "xref\n0 %d\n0000000000 65535 f \n", len(w.offsets)+1)
	for _, o := range w.offsets {
		fmt.Fprintf(w, "%010d 00000 n \n", o)
	}
	id := md5.Sum(w.Buffer.Bytes()) //nolint:gosec // nur Kennung der Datei
	fmt.Fprintf(w, "trailer\n<< /Size %d /Root %d 0 R /ID [ <%X> <%X> ] >>\nstartxref\n%d\n%%%%EOF\n", len(w.offsets)+1, catalog, id, id, start)
	return w.Buffer.Bytes()
}

func (f *face) write(w *writer, n int) {
	descendant, descriptor, file, unicode := w.reserve(), w.reserve(), w.reserve(), w.reserve()
	scale := func(v fixed.Int26_6) float64 { return float64(v) / 64 * 1000 / float64(f.em) }
	ppem := fixed.I(f.em)
	metrics, _ := f.font.Metrics(&f.buf, ppem, font.HintingNone)
	box, _ := f.font.Bounds(&f.buf, ppem, font.HintingNone)
	widths, cmap := &strings.Builder{}, &strings.Builder{}
	lines := []string{}
	for g := range sfnt.GlyphIndex(f.font.NumGlyphs()) {
		r, ok := f.used[g]
		if !ok {
			continue
		}
		fmt.Fprintf(widths, "%d [%.3f] ", g, f.advance(g))
		lines = append(lines, fmt.Sprintf("<%04X> <%04X>", g, r))
	}
	cmap.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n" +
		"/CMapName /Adobe-Identity-UCS def\n/CMapType 2 def\n1 begincodespacerange\n<0000> <FFFF>\nendcodespacerange\n")
	for len(lines) > 0 {
		k := min(len(lines), 100)
		fmt.Fprintf(cmap, "%d beginbfchar\n%s\nendbfchar\n", k, strings.Join(lines[:k], "\n"))
		lines = lines[k:]
	}
	cmap.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend\n")

	w.object(n, "<< /Type /Font /Subtype /Type0 /BaseFont /%s /Encoding /Identity-H /DescendantFonts [ %d 0 R ] /ToUnicode %d 0 R >>", f.name, descendant, unicode)
	w.object(descendant, "<< /Type /Font /Subtype /CIDFontType2 /BaseFont /%s /CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> "+
		"/CIDToGIDMap /Identity /DW 0 /W [ %s] /FontDescriptor %d 0 R >>", f.name, widths, descriptor)
	w.object(descriptor, "<< /Type /FontDescriptor /FontName /%s /Flags 32 /FontBBox [%.0f %.0f %.0f %.0f] /ItalicAngle 0 /Ascent %.0f /Descent %.0f "+
		"/CapHeight %.0f /StemV 80 /FontFile2 %d 0 R >>", f.name, scale(box.Min.X), -scale(box.Max.Y), scale(box.Max.X), -scale(box.Min.Y),
		scale(metrics.Ascent), -scale(metrics.Descent), scale(metrics.CapHeight), file)
	w.stream(file, fmt.Sprintf("/Length1 %d", len(f.ttf)), f.ttf, true)
	w.stream(unicode, "", []byte(cmap.String()), true)
}

func escape(s string) string {
	b := &strings.Builder{}
	_ = xml.EscapeText(b, []byte(s))
	return b.String()
}

func (d *Doc) xmp() []byte {
	date := d.meta.Created.UTC().Format("2006-01-02T15:04:05Z")
	facturx := ""
	if d.meta.FacturX != "" {
		property := func(name, description string) string {
			return `<rdf:li rdf:parseType="Resource"><pdfaProperty:name>` + name + `</pdfaProperty:name><pdfaProperty:valueType>Text</pdfaProperty:valueType>` +
				`<pdfaProperty:category>external</pdfaProperty:category><pdfaProperty:description>` + description + `</pdfaProperty:description></rdf:li>`
		}
		// PDF/A verlangt für eigene Metadatenfelder ein beschreibendes Erweiterungsschema.
		facturx = `<rdf:Description rdf:about="" xmlns:pdfaExtension="http://www.aiim.org/pdfa/ns/extension/" xmlns:pdfaSchema="http://www.aiim.org/pdfa/ns/schema#" xmlns:pdfaProperty="http://www.aiim.org/pdfa/ns/property#">
<pdfaExtension:schemas><rdf:Bag><rdf:li rdf:parseType="Resource"><pdfaSchema:schema>Factur-X PDFA Extension Schema</pdfaSchema:schema>
<pdfaSchema:namespaceURI>` + facturxNS + `</pdfaSchema:namespaceURI><pdfaSchema:prefix>fx</pdfaSchema:prefix>
<pdfaSchema:property><rdf:Seq>` + property("DocumentFileName", "name of the embedded XML invoice file") + property("DocumentType", "INVOICE") +
			property("Version", "version of the Factur-X XML schema") + property("ConformanceLevel", "conformance level of the embedded XML invoice data") + `</rdf:Seq></pdfaSchema:property>
</rdf:li></rdf:Bag></pdfaExtension:schemas></rdf:Description>
<rdf:Description rdf:about="" xmlns:fx="` + facturxNS + `"><fx:DocumentType>INVOICE</fx:DocumentType><fx:DocumentFileName>factur-x.xml</fx:DocumentFileName>
<fx:Version>1.0</fx:Version><fx:ConformanceLevel>` + escape(d.meta.FacturX) + `</fx:ConformanceLevel></rdf:Description>
`
	}
	return []byte("<?xpacket begin=\"\uFEFF\" id=\"W5M0MpCehiHzreSzNTczkc9d\"?>\n" + `<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
<rdf:Description rdf:about="" xmlns:pdfaid="http://www.aiim.org/pdfa/ns/id/"><pdfaid:part>3</pdfaid:part><pdfaid:conformance>B</pdfaid:conformance></rdf:Description>
<rdf:Description rdf:about="" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title><rdf:Alt><rdf:li xml:lang="x-default">` + escape(d.meta.Title) + `</rdf:li></rdf:Alt></dc:title>
<dc:creator><rdf:Seq><rdf:li>` + escape(d.meta.Author) + `</rdf:li></rdf:Seq></dc:creator></rdf:Description>
<rdf:Description rdf:about="" xmlns:xmp="http://ns.adobe.com/xap/1.0/" xmlns:pdf="http://ns.adobe.com/pdf/1.3/"><xmp:CreatorTool>TALVIX</xmp:CreatorTool>
<xmp:CreateDate>` + date + `</xmp:CreateDate><xmp:ModifyDate>` + date + `</xmp:ModifyDate><pdf:Producer>TALVIX</pdf:Producer></rdf:Description>
` + facturx + "</rdf:RDF></x:xmpmeta>\n<?xpacket end=\"w\"?>")
}

const facturxNS = "urn:factur-x:pdfa:CrossIndustryDocument:invoice:1p0#"
