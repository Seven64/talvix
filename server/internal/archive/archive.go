// Package archive ist die Belegablage: Es verbindet Buchungsbelege und Rechnungen mit
// unveränderlichen Dateien (Tabelle document_attachment). Der SHA-256 jeder Datei steht
// im Audit-Log-Eintrag „attach" des Belegs und ist so Teil der Hash-Kette; Verify
// rechnet ihn aus den gespeicherten Dateien nach.
package archive

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/files"
	"github.com/talvix/server/internal/txn"
)

// Kind ist die Art einer Anlage.
type Kind string

const (
	InvoicePDF Kind = "INVOICE_PDF" // eigene Rechnung als PDF/A-3
	XRechnung  Kind = "XRECHNUNG"
	ZUGFeRD    Kind = "ZUGFERD"
	Original   Kind = "ORIGINAL" // eingegangene Rechnung, unverändert
	Other      Kind = "OTHER"    // von Hand hinzugefügt, unverändert
)

// OKAttach öffnet die Maske zum Hinzufügen einer Anlage.
const OKAttach = "ATTACH"

// Target ist der Beleg, zu dem eine Datei gehört. Mindestens eine der IDs ist gesetzt.
type Target struct {
	GLDocument, Invoice *uuid.UUID
	// ObjType und ObjID bezeichnen den Beleg im Audit-Log.
	ObjType, ObjID string
	// Codes sind die Transaktionen, deren Recht zum Lesen genügt.
	Codes []string
}

// Attach legt eine Datei unveränderlich am Beleg ab.
func Attach(c *txn.Ctx, t Target, kind Kind, name, mime string, content []byte) (files.Ref, error) {
	ref, err := c.SaveArchive(t.Codes, name, mime, content)
	if err != nil {
		return ref, err
	}
	var id uuid.UUID
	if err := c.Tx.QueryRow(c, `INSERT INTO document_attachment (tenant_id, gl_document_id, invoice_id, file_id, kind, sha256, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`, c.TenantID, t.GLDocument, t.Invoice, ref.ID, string(kind), ref.SHA256, c.UserID.String()).Scan(&id); err != nil {
		return ref, err
	}
	return ref, c.Audit("attach", t.ObjType, t.ObjID, nil, map[string]any{"attachment": id.String(), "file": ref.ID.String(), "kind": string(kind), "name": ref.Name,
		"size": ref.Size, "sha256": ref.SHA256})
}

// List liefert die Anlagen eines Belegs, älteste zuerst.
func List(c *txn.Ctx, glDocument, invoice *uuid.UUID) ([]files.Ref, error) {
	rows, err := c.Tx.Query(c, `SELECT f.id, f.name, f.mime, f.size, f.sha256 FROM document_attachment a
		JOIN stored_file f ON f.tenant_id = a.tenant_id AND f.id = a.file_id
		WHERE a.tenant_id = $1 AND (a.gl_document_id = $2 OR a.invoice_id = $3) ORDER BY a.created_at, f.name, a.id`, c.TenantID, glDocument, invoice)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[files.Ref])
}

// Form ist die Maske zum Hinzufügen; OKSave geht an Add.
func Form(code, document string) *txn.Screen {
	return txn.NewScreen(code+".ATTACH", txn.T("Anlage zu %s hinzufügen", document)).WithBack().Add(
		txn.Field{Name: "attachment", Label: "Datei", Type: txn.File, Required: true},
	).Fn(txn.OKSave, "Ablegen", "📎", "recommended").
		Msg("I", "Die Datei wird unverändert archiviert und lässt sich nicht mehr löschen")
}

// Add legt die in Form gewählte Datei ab.
func Add(c *txn.Ctx, in txn.Input, t Target) (files.Ref, error) {
	f, err := c.Upload(in, "attachment")
	if err != nil {
		return files.Ref{}, err
	}
	return Attach(c, t, Other, f.Name, f.Mime, f.Content)
}

// Problem ist eine Abweichung der Belegablage.
type Problem struct {
	Attachment uuid.UUID
	Reason     string
}

// Result ist das Ergebnis der Prüfung.
type Result struct {
	Checked  int
	Problems []Problem
}

// Verify vergleicht jede Anlage eines Mandanten mit dem Audit-Log: Der aus dem Inhalt
// neu berechnete SHA-256 muss dem protokollierten entsprechen, und zu jedem Eintrag
// „attach" muss die Anlage noch vorhanden sein. Dass das Audit-Log selbst unverändert
// ist, prüft audit.Verify; erst beides zusammen ist aussagekräftig.
func Verify(ctx context.Context, tx pgx.Tx, tenant uuid.UUID) (res Result, err error) {
	rows, err := tx.Query(ctx, `SELECT coalesce(a.id, l.attachment), a.file_id, coalesce(a.sha256, ''), coalesce(l.sha256, '')
		FROM (SELECT id, file_id, sha256 FROM document_attachment WHERE tenant_id = $1) a
		FULL JOIN (SELECT (new_value->>'attachment')::uuid AS attachment, new_value->>'sha256' AS sha256 FROM audit_log
			WHERE tenant_id = $1 AND action = 'attach') l ON l.attachment = a.id
		ORDER BY 1`, tenant)
	if err != nil {
		return res, err
	}
	type entry struct {
		ID             uuid.UUID
		File           *uuid.UUID
		Stored, Logged string
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[entry])
	if err != nil {
		return res, err
	}
	for _, e := range list {
		res.Checked++
		reason := ""
		switch {
		case e.File == nil:
			reason = "Anlage aus dem Audit-Log fehlt"
		case e.Logged == "":
			reason = "Anlage ohne Eintrag im Audit-Log"
		default:
			var content []byte
			if err := tx.QueryRow(ctx, `SELECT content FROM stored_file WHERE tenant_id = $1 AND id = $2`, tenant, *e.File).Scan(&content); err != nil {
				return res, fmt.Errorf("anlage %s: %w", e.ID, err)
			}
			sum := sha256.Sum256(content)
			if got := hex.EncodeToString(sum[:]); got != e.Logged || e.Stored != e.Logged {
				reason = "Datei passt nicht zum Hash im Audit-Log"
			}
		}
		if reason != "" {
			res.Problems = append(res.Problems, Problem{e.ID, reason})
		}
	}
	return res, nil
}
