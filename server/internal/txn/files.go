package txn

import (
	"errors"

	"github.com/google/uuid"

	"github.com/talvix/server/internal/files"
)

// File ist der Feldtyp für einen Upload: Der Client lädt die Datei über
// POST /api/v1/files hoch und schickt die Datei-ID als Feldwert.
const File = "FILE"

// SaveExport speichert eine erzeugte Datei zum Herunterladen. Anbieten über
// Screen.AddFile; lesen darf sie, wer die laufende Transaktion ausführen darf.
func (c *Ctx) SaveExport(name, mime string, content []byte) (files.Ref, error) {
	return files.Save(c, c.Tx, c.TenantID, c.UserID, files.Export, []string{c.Code}, name, mime, content)
}

// SaveArchive speichert eine unveränderliche Belegdatei; jede Transaktion in
// codes berechtigt zum Lesen.
func (c *Ctx) SaveArchive(codes []string, name, mime string, content []byte) (files.Ref, error) {
	return files.Save(c, c.Tx, c.TenantID, c.UserID, files.Archive, codes, name, mime, content)
}

// Upload liest die in einem Feld vom Typ File hochgeladene Datei.
func (c *Ctx) Upload(in Input, field string) (*files.File, error) {
	v := in.Get(field)
	if v == "" {
		return nil, FieldErrorf(field, "Bitte eine Datei auswählen")
	}
	id, err := uuid.Parse(v)
	if err != nil {
		return nil, FieldErrorf(field, "Datei nicht gefunden. Bitte erneut auswählen")
	}
	f, err := files.Load(c, c.Tx, c.TenantID, c.UserID, id)
	if errors.Is(err, files.ErrNotFound) || err == nil && f.Kind != files.Upload {
		return nil, FieldErrorf(field, "Datei nicht gefunden. Bitte erneut auswählen")
	}
	return f, err
}

// AddFile bietet Dateien zum Herunterladen an.
func (s *Screen) AddFile(f ...files.Ref) *Screen { s.Files = append(s.Files, f...); return s }
