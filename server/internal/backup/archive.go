package backup

import (
	"archive/zip"
	"bufio"
	"bytes"
	"compress/flate"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"slices"
	"time"
)

// Aufbau: ZIP mit data/NNNN.copy je Tabelle (COPY-Textformat) und manifest.json als
// letztem Eintrag. Der ZIP-Kommentar am Dateiende trägt die Prüfsumme über alle
// Bytes davor; so fällt auch eine Änderung an ZIP-Strukturen auf.
//
// Die Prüfsummen erkennen Übertragungsfehler, abgeschnittene und unbedacht
// geänderte Dateien. Wer die Datei gezielt fälscht, kann sie neu berechnen.
const (
	formatVersion = 1
	product       = "talvix"
	manifestName  = "manifest.json"
	maxManifest   = 16 << 20
	trailerPrefix = "talvix-backup-sha256:"
	sumLen        = sha256.Size * 2
)

type Manifest struct {
	Format          int          `json:"format"`
	Product         string       `json:"product"`
	CreatedAt       time.Time    `json:"created_at"`
	AppVersion      string       `json:"app_version"`
	SchemaVersion   int64        `json:"schema_version"`
	Migrations      []int64      `json:"migrations"`
	PostgresVersion string       `json:"postgres_version"`
	Database        string       `json:"database"`
	Tables          []Table      `json:"tables"`
	Sequences       []Sequence   `json:"sequences"`
	Audit           []AuditState `json:"audit"`
}

func (m *Manifest) Rows() (n int64) {
	for _, t := range m.Tables {
		n += t.Rows
	}
	return n
}

type archiveWriter struct {
	f   *os.File
	buf *bufio.Writer
	zip *zip.Writer
	now time.Time
}

func newArchiveWriter(f *os.File, now time.Time) *archiveWriter {
	w := &archiveWriter{f: f, buf: bufio.NewWriterSize(f, 1<<20), now: now}
	w.zip = zip.NewWriter(w.buf)
	w.zip.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(out, flate.BestSpeed)
	})
	return w
}

func (w *archiveWriter) entry(name string) (io.Writer, error) {
	return w.zip.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: w.now})
}

// finish schreibt Manifest und Gesamtprüfsumme und erzwingt das Schreiben auf den Datenträger.
func (w *archiveWriter) finish(m *Manifest) error {
	e, err := w.entry(manifestName)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(e)
	enc.SetIndent("", " ")
	if err := enc.Encode(m); err != nil {
		return err
	}
	// Platzhalter in endgültiger Länge, die Summe ersetzt ihn unten.
	if err := w.zip.SetComment(trailerPrefix + string(bytes.Repeat([]byte("0"), sumLen))); err != nil {
		return err
	}
	if err := errors.Join(w.zip.Close(), w.buf.Flush()); err != nil {
		return err
	}
	st, err := w.f.Stat()
	if err != nil {
		return err
	}
	sum, err := sumFile(w.f, st.Size()-sumLen)
	if err != nil {
		return err
	}
	if _, err := w.f.WriteAt([]byte(sum), st.Size()-sumLen); err != nil {
		return err
	}
	return w.f.Sync()
}

func sumFile(r io.ReaderAt, size int64) (string, error) {
	h := sha256.New()
	n, err := io.CopyBuffer(h, io.NewSectionReader(r, 0, size), make([]byte, 1<<20))
	if err != nil {
		return "", err
	}
	if n != size {
		return "", io.ErrUnexpectedEOF
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Archive ist eine vollständig geprüfte Backup-Datei.
type Archive struct {
	Manifest *Manifest
	Sum      string // Gesamtprüfsumme
	Files    int64  // gegen ihren Hash geprüfte Dateien in Tabellen
	f        *os.File
	entries  map[string]*zip.File
}

func (a *Archive) Close() error { return a.f.Close() }

// hasTrailer erkennt eine Datei am Kommentar als TALVIX-Backup, ohne sie zu prüfen.
func hasTrailer(r io.ReaderAt, size int64) (sum string, ok bool) {
	buf := make([]byte, len(trailerPrefix)+sumLen)
	if size < int64(len(buf)) {
		return "", false
	}
	if _, err := r.ReadAt(buf, size-int64(len(buf))); err != nil && !errors.Is(err, io.EOF) {
		return "", false
	}
	rest, ok := bytes.CutPrefix(buf, []byte(trailerPrefix))
	return string(rest), ok
}

// Open prüft die ganze Datei: Gesamtprüfsumme, Manifest, je Tabelle Zeilen, Bytes
// und SHA-256 sowie jede gespeicherte Datei gegen ihren eigenen Hash.
func Open(path string) (*Archive, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	a, err := verify(f)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return a, nil
}

func verify(f *os.File) (*Archive, error) {
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New("keine normale Datei")
	}
	want, ok := hasTrailer(f, st.Size())
	if !ok {
		return nil, errors.New("kein vollständiges TALVIX-Backup (Prüfsumme am Dateiende fehlt)")
	}
	got, err := sumFile(f, st.Size()-sumLen)
	if err != nil {
		return nil, err
	}
	if got != want {
		return nil, errors.New("Gesamtprüfsumme stimmt nicht, die Datei ist beschädigt oder verändert")
	}
	zr, err := zip.NewReader(f, st.Size())
	if err != nil {
		return nil, fmt.Errorf("archiv: %w", err)
	}
	a := &Archive{Sum: got, f: f, entries: map[string]*zip.File{}}
	if a.Manifest, err = readManifest(zr); err != nil {
		return nil, err
	}
	// Genau die Einträge des Manifests, in dessen Reihenfolge, nichts daneben.
	if len(zr.File) != len(a.Manifest.Tables)+1 {
		return nil, errors.New("archiv und Manifest nennen verschiedene Tabellen")
	}
	for i, t := range a.Manifest.Tables {
		if zr.File[i].Name != t.File || a.entries[t.File] != nil {
			return nil, fmt.Errorf("tabelle %s: Eintrag %q fehlt oder ist doppelt", t.Name, t.File)
		}
		a.entries[t.File] = zr.File[i]
		if err := a.verifyTable(t); err != nil {
			return nil, fmt.Errorf("tabelle %s: %w", t.Name, err)
		}
	}
	return a, nil
}

func readManifest(zr *zip.Reader) (*Manifest, error) {
	if len(zr.File) == 0 || zr.File[len(zr.File)-1].Name != manifestName {
		return nil, errors.New("manifest fehlt")
	}
	r, err := zr.File[len(zr.File)-1].Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	raw, err := io.ReadAll(io.LimitReader(r, maxManifest+1))
	if err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	if len(raw) > maxManifest {
		return nil, errors.New("manifest ist zu groß")
	}
	// Erst nur Produkt und Format: Ein neueres Format hat womöglich andere Felder.
	var head struct {
		Format  int    `json:"format"`
		Product string `json:"product"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	if head.Product != product {
		return nil, errors.New("kein TALVIX-Backup")
	}
	if head.Format != formatVersion {
		return nil, fmt.Errorf("format %d wird nicht unterstützt (erwartet %d)", head.Format, formatVersion)
	}
	m := &Manifest{}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(m); err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	if len(m.Tables) == 0 || len(m.Migrations) == 0 || m.SchemaVersion != slices.Max(m.Migrations) {
		return nil, errors.New("manifest ist unvollständig")
	}
	return m, nil
}

func (a *Archive) verifyTable(t Table) error {
	r, err := a.entries[t.File].Open()
	if err != nil {
		return err
	}
	defer r.Close()
	h := sha256.New()
	rows := &rowScanner{contentCol: -1, sumCol: -1}
	for i, c := range t.Columns {
		switch {
		case c.Name == "content" && c.Type == "bytea":
			rows.contentCol = i
		case c.Name == "sha256" && c.Type == "text":
			rows.sumCol = i
		}
	}
	// Mehr als angekündigt wird nicht entpackt.
	n, err := io.CopyBuffer(io.MultiWriter(h, rows), io.LimitReader(r, t.Bytes+1), make([]byte, 1<<18))
	if err != nil {
		return err
	}
	switch {
	case n != t.Bytes || rows.rows != t.Rows:
		return fmt.Errorf("%d Zeilen, %d Bytes statt %d Zeilen, %d Bytes", rows.rows, n, t.Rows, t.Bytes)
	case hex.EncodeToString(h.Sum(nil)) != t.SHA256:
		return errors.New("Prüfsumme stimmt nicht")
	}
	a.Files += rows.files
	return nil
}

// rowScanner zählt die Zeilen eines COPY-Texts und vergleicht in Tabellen mit den
// Spalten content (bytea) und sha256 jeden Inhalt mit seinem Hash. Er arbeitet im
// Strom: Eine Belegdatei liegt nie ganz im Speicher.
type rowScanner struct {
	contentCol, sumCol int
	rows, files        int64

	col     int
	hash    hash.Hash
	prefix  int  // gelesene Zeichen des Vorsatzes \\x
	half    byte // erste Hexziffer eines noch offenen Bytes
	hasHalf bool
	null    bool // Inhalt ist NULL (\N), nichts zu vergleichen
	sum     []byte
	bin     [32 << 10]byte
}

func (s *rowScanner) Write(p []byte) (int, error) {
	total := len(p)
	for len(p) > 0 {
		end := bytes.IndexAny(p, "\t\n")
		field := p
		if end >= 0 {
			field = p[:end]
		}
		if err := s.field(field); err != nil {
			return 0, err
		}
		if end < 0 {
			break
		}
		if p[end] == '\t' {
			s.col++
		} else if err := s.endRow(); err != nil {
			return 0, err
		}
		p = p[end+1:]
	}
	return total, nil
}

func (s *rowScanner) field(p []byte) error {
	if s.contentCol < 0 || s.sumCol < 0 {
		return nil
	}
	switch s.col {
	case s.sumCol:
		if len(s.sum)+len(p) > sumLen {
			return fmt.Errorf("Zeile %d: ungültiger Datei-Hash", s.rows+1)
		}
		s.sum = append(s.sum, p...)
	case s.contentCol:
		return s.content(p)
	}
	return nil
}

func (s *rowScanner) content(p []byte) error {
	const lead = `\\x` // so maskiert COPY das \x der bytea-Ausgabe
	if s.hash == nil {
		s.hash = sha256.New()
	}
	for len(p) > 0 && s.prefix < len(lead) {
		if s.prefix == 1 && string(p) == "N" {
			s.null = true
			return nil
		}
		if p[0] != lead[s.prefix] {
			return fmt.Errorf("Zeile %d: Dateiinhalt fehlt oder ist unlesbar", s.rows+1)
		}
		s.prefix++
		p = p[1:]
	}
	if s.hasHalf && len(p) > 0 {
		var b [1]byte
		if _, err := hex.Decode(b[:], []byte{s.half, p[0]}); err != nil {
			return err
		}
		s.hash.Write(b[:])
		s.hasHalf, p = false, p[1:]
	}
	if len(p)%2 == 1 {
		s.half, s.hasHalf = p[len(p)-1], true
		p = p[:len(p)-1]
	}
	for len(p) > 0 {
		part := p[:min(len(p), 2*len(s.bin))]
		n, err := hex.Decode(s.bin[:], part)
		if err != nil {
			return err
		}
		s.hash.Write(s.bin[:n])
		p = p[len(part):]
	}
	return nil
}

func (s *rowScanner) endRow() error {
	s.rows++
	if s.contentCol >= 0 && s.sumCol >= 0 {
		if s.null {
			s.files--
		} else if s.hash == nil || s.prefix != 3 || s.hasHalf || hex.EncodeToString(s.hash.Sum(nil)) != string(s.sum) {
			return fmt.Errorf("Zeile %d: Dateiinhalt passt nicht zu seinem Hash", s.rows)
		}
		s.files++
		s.hash, s.prefix, s.null, s.sum = nil, 0, false, s.sum[:0]
	}
	s.col = 0
	return nil
}
