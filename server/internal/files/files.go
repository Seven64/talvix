// Package files speichert Dateien von Transaktionen in der Datenbank (Tabelle
// stored_file). Alle Funktionen brauchen eine Mandanten-Transaktion (db.WithTenant).
package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/authz"
)

type Kind string

const (
	Upload  Kind = "UPLOAD"  // vom Benutzer hochgeladen, läuft ab
	Export  Kind = "EXPORT"  // erzeugt zum Herunterladen, läuft ab
	Archive Kind = "ARCHIVE" // Belegdatei, bleibt unverändert erhalten
)

const (
	MaxUpload = 20 << 20 // Bytes
	maxName   = 200
	retention = "7 days" // Uploads und Exporte
)

// ErrNotFound: Datei fehlt, ist abgelaufen oder für den Benutzer nicht sichtbar.
var ErrNotFound = errors.New("datei nicht gefunden")

// Ref bezeichnet eine gespeicherte Datei gegenüber dem Client.
type Ref struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Mime   string    `json:"mime"`
	Size   int64     `json:"size"`
	SHA256 string    `json:"sha256"`
}

type File struct {
	Ref
	Kind      Kind
	Codes     []string
	CreatedBy uuid.UUID
	Content   []byte
}

// CleanName macht aus einem Dateinamen des Clients einen sicheren ohne Pfad.
func CleanName(name string) string {
	name = strings.ToValidUTF8(name, "_")
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Trim(strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) || strings.ContainsRune(`<>:"|?*`, r) {
			return '_'
		}
		return r
	}, name), " .")
	for utf8.RuneCountInString(name) > maxName {
		_, n := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-n]
	}
	if name == "" {
		return "datei"
	}
	return name
}

// Save speichert eine Datei. Jede der Transaktionen in codes berechtigt zum
// Herunterladen; Uploads liest nur, wer sie hochgeladen hat.
func Save(ctx context.Context, tx pgx.Tx, tenant, user uuid.UUID, kind Kind, codes []string, name, mime string, content []byte) (Ref, error) {
	if len(codes) == 0 {
		return Ref{}, fmt.Errorf("files: keine Transaktion angegeben")
	}
	if content == nil {
		content = []byte{}
	}
	if kind != Archive {
		if _, err := tx.Exec(ctx, `DELETE FROM stored_file WHERE tenant_id = $1 AND kind <> 'ARCHIVE'
			AND created_at < now() - interval '`+retention+`'`, tenant); err != nil {
			return Ref{}, err
		}
	}
	sum := sha256.Sum256(content)
	r := Ref{Name: CleanName(name), Mime: mime, Size: int64(len(content)), SHA256: hex.EncodeToString(sum[:])}
	err := tx.QueryRow(ctx, `INSERT INTO stored_file (tenant_id, kind, codes, name, mime, size, sha256, content, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
		tenant, string(kind), codes, r.Name, r.Mime, r.Size, r.SHA256, content, user).Scan(&r.ID)
	return r, err
}

// Load liest eine Datei, wenn der Benutzer sie sehen darf, sonst ErrNotFound.
func Load(ctx context.Context, tx pgx.Tx, tenant, user, id uuid.UUID) (*File, error) {
	f := &File{}
	err := tx.QueryRow(ctx, `SELECT id, name, mime, size, sha256, kind, codes, created_by, content FROM stored_file
		WHERE tenant_id = $1 AND id = $2 AND (kind = 'ARCHIVE' OR created_at >= now() - interval '`+retention+`')`, tenant, id).
		Scan(&f.ID, &f.Name, &f.Mime, &f.Size, &f.SHA256, &f.Kind, &f.Codes, &f.CreatedBy, &f.Content)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if f.Kind == Upload && f.CreatedBy != user {
		return nil, ErrNotFound
	}
	for _, code := range f.Codes {
		err := authz.Check(ctx, tx, tenant, user, "transaction", code, "execute")
		if err == nil {
			return f, nil
		}
		if !errors.Is(err, authz.ErrForbidden) {
			return nil, err
		}
	}
	return nil, ErrNotFound
}
