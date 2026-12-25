package pdfa

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sample() []byte {
	d := New(Meta{Title: "Rechnung <1> & Co", Author: "Müller GmbH", Created: time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC), FacturX: "EN 16931"})
	d.Page()
	d.Text(50, 60, 12, true, "Rechnung über 1.234,50 € – Äpfel, Öl, Übergröße")
	d.TextRight(545, 80, 10, false, "99,00")
	d.Line(50, 90, 545, 90)
	d.Page()
	d.TextOn(0, 50, 800, 8, false, "Seite 1 von 2 漢")
	d.Attach("factur-x.xml", "text/xml", "Alternative", "Rechnung als XML", []byte("<a>ä</a>"))
	return d.Bytes()
}

func TestAufbau(t *testing.T) {
	b := sample()
	if !bytes.HasPrefix(b, []byte("%PDF-1.7\n%")) || b[10] < 128 {
		t.Error("Kopf")
	}
	for _, want := range []string{"/GTS_PDFA1", "<pdfaid:part>3</pdfaid:part>", "/AFRelationship /Alternative", "/Subtype /text#2Fxml", "Rechnung &lt;1&gt; &amp; Co", "/ID ["} {
		if !bytes.Contains(b, []byte(want)) {
			t.Errorf("fehlt: %s", want)
		}
	}
	// Jeder Eintrag der Querverweistabelle zeigt auf sein Objekt.
	at := bytes.LastIndex(b, []byte("\nxref\n")) + 1
	lines := strings.Split(string(b[at:]), "\n")
	for i := 1; strings.HasSuffix(lines[i+2], " n "); i++ {
		var o int
		_, _ = fmt.Sscanf(lines[i+2], "%d", &o)
		if !bytes.HasPrefix(b[o:], fmt.Appendf(nil, "%d 0 obj", i)) {
			t.Fatalf("Objekt %d liegt nicht bei %d", i, o)
		}
	}
	// XMP muss wohlgeformt sein.
	from, to := bytes.Index(b, []byte("<x:xmpmeta")), bytes.Index(b, []byte("</x:xmpmeta>"))
	dec := xml.NewDecoder(bytes.NewReader(b[from : to+12]))
	for {
		if _, err := dec.Token(); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
	}
}

func TestICC(t *testing.T) {
	p := srgbProfile()
	if int(binary.BigEndian.Uint32(p)) != len(p) || string(p[36:40]) != "acsp" || string(p[12:24]) != "mntrRGB XYZ " {
		t.Fatal("Kopf")
	}
	for i := range int(binary.BigEndian.Uint32(p[128:])) {
		e := p[132+12*i:]
		at, n := binary.BigEndian.Uint32(e[4:]), binary.BigEndian.Uint32(e[8:])
		if at%4 != 0 || int(at+n) > len(p) {
			t.Errorf("Eintrag %s: %d+%d", e[:4], at, n)
		}
	}
}

func TestUmbruch(t *testing.T) {
	d := New(Meta{})
	for _, l := range d.Wrap("Eine lange Bezeichnung mit Donaudampfschifffahrtsgesellschaftskapitän\nzweite", 9, false, 80) {
		if d.TextWidth(l, 9, false) > 80 {
			t.Errorf("zu breit: %q", l)
		}
	}
}

func TestAnhangLesen(t *testing.T) {
	files, err := EmbeddedFiles(sample())
	if err != nil || len(files) != 1 || files[0].Name != "factur-x.xml" || string(files[0].Content) != "<a>ä</a>" {
		t.Fatalf("%v %+v", err, files)
	}
}

func flate(b []byte) []byte {
	z := &bytes.Buffer{}
	w := zlib.NewWriter(z)
	_, _ = w.Write(b)
	_ = w.Close()
	return z.Bytes()
}

// Andere Programme legen die Verweise in Objektströme.
func TestAnhangImObjektstrom(t *testing.T) {
	spec := `<< /Type /Filespec /F (rechnung\050 1\051.xml) /EF << /F 7 0 R >> >>`
	stm := flate([]byte("5 0 " + spec))
	pdf := fmt.Appendf(nil, "%%PDF-1.7\n3 0 obj\n<< /Type /ObjStm /N 1 /First 4 /Length %d /Filter /FlateDecode >>\nstream\n%s\nendstream\nendobj\n", len(stm), stm)
	pdf = append(pdf, "7 0 obj\n<< /Length 9 0 R >>\nstream\n<x/>endstream\nendobj\n"...)
	files, err := EmbeddedFiles(pdf)
	if err != nil || len(files) != 1 || files[0].Name != "rechnung( 1).xml" || string(files[0].Content) != "<x/>" {
		t.Fatalf("%v %+v", err, files)
	}
}

func TestKaputteDateien(t *testing.T) {
	if _, err := EmbeddedFiles([]byte("<xml/>")); !errors.Is(err, ErrNotPDF) {
		t.Error(err)
	}
	if _, err := EmbeddedFiles([]byte("%PDF-1.4\n1 0 obj <<>> endobj\ntrailer << /Encrypt 5 0 R >>")); !errors.Is(err, ErrEncrypted) {
		t.Error(err)
	}
	bomb := flate(make([]byte, maxInflated+10))
	pdf := fmt.Appendf(nil, "%%PDF-1.4\n1 0 obj << /EF << /F 2 0 R >> >> endobj\n2 0 obj << /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream endobj", len(bomb), bomb)
	if _, err := EmbeddedFiles(pdf); !errors.Is(err, ErrLimit) {
		t.Errorf("Entpackgrenze: %v", err)
	}
	// Abgeschnittene und veränderte Dateien dürfen nie zu einem Absturz führen.
	good := sample()
	for n := 0; n < len(good); n += 997 {
		_, _ = EmbeddedFiles(good[:n])
	}
}

func FuzzEmbeddedFiles(f *testing.F) {
	f.Add([]byte("%PDF-1.4\n1 0 obj << /EF << /F 2 0 R >> /F (a\\) >> endobj\n2 0 obj << /Length 3 >> stream\nabc endstream"))
	f.Fuzz(func(_ *testing.T, b []byte) { _, _ = EmbeddedFiles(b) })
}

// Wo pdftotext vorhanden ist, liest ein fremdes Programm den Text zurück.
func TestTextMitPdftotext(t *testing.T) {
	bin, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext fehlt")
	}
	path := filepath.Join(t.TempDir(), "a.pdf")
	if err := os.WriteFile(path, sample(), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(bin, "-enc", "UTF-8", path, "-").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Rechnung über 1.234,50 € – Äpfel, Öl, Übergröße") || strings.Contains(string(out), "Error") {
		t.Errorf("%v: %s", err, out)
	}
}
