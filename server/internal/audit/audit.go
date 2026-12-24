// Package audit schreibt das unveränderliche Audit-Log (Hash-Kette, GoBD-tauglich).
// Jede Änderung trägt Vor-/Nach-Wert, Benutzer, Mandant, Zeitstempel.
package audit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Entry ist ein Audit-Eintrag.
type Entry struct {
	TenantID uuid.UUID
	Actor    string
	Action   string
	ObjType  string
	ObjID    string
	OldValue any
	NewValue any
}

// computeHash berechnet den Ketten-Hash eines Eintrags.
// hash = SHA256(prev_hash | actor | action | obj | old | new | tenant | created_at)
func computeHash(prevHash string, e Entry, oldJSON, newJSON []byte, createdAt time.Time) string {
	payload := fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%s", prevHash, e.Actor, e.Action, e.ObjType+":"+e.ObjID, oldJSON, newJSON, e.TenantID, createdAt.UTC().Format(time.RFC3339Nano))
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}

// Append hängt einen Eintrag an die Hash-Kette an.
// Ein transaktionslokaler Advisory-Lock pro Mandant serialisiert das
// Lesen des vorherigen Hashes, damit parallele Transaktionen die Kette
// nicht gabeln (zwei Einträge mit gleichem prev_hash).
func Append(ctx context.Context, tx pgx.Tx, e Entry) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "audit:"+e.TenantID.String()); err != nil {
		return err
	}
	var prevHash string
	err := tx.QueryRow(ctx, `SELECT hash FROM audit_log WHERE tenant_id = $1 ORDER BY id DESC LIMIT 1`, e.TenantID).Scan(&prevHash)
	if err != nil && err != pgx.ErrNoRows {
		return err
	}
	if err == pgx.ErrNoRows {
		prevHash = ""
	}
	oldJSON, err := json.Marshal(e.OldValue)
	if err != nil {
		return fmt.Errorf("audit old_value: %w", err)
	}
	newJSON, err := json.Marshal(e.NewValue)
	if err != nil {
		return fmt.Errorf("audit new_value: %w", err)
	}
	// Gehasht wird exakt, was die Datenbank speichert — sonst ist die Kette aus
	// den Zeilen nicht nachrechenbar: jsonb normalisiert den JSON-Text, und
	// timestamptz hat nur Mikrosekunden-Auflösung.
	var oldText, newText string
	if err := tx.QueryRow(ctx, `SELECT $1::text::jsonb::text, $2::text::jsonb::text`,
		string(oldJSON), string(newJSON)).Scan(&oldText, &newText); err != nil {
		return fmt.Errorf("audit normalisieren: %w", err)
	}
	createdAt := time.Now().UTC().Truncate(time.Microsecond)
	hash := computeHash(prevHash, e, []byte(oldText), []byte(newText), createdAt)
	_, err = tx.Exec(ctx, `
		INSERT INTO audit_log (tenant_id, actor, action, obj_type, obj_id, old_value, new_value, prev_hash, hash, created_at, hash_version)
		VALUES ($1,$2,$3,$4,$5,$6::text::jsonb,$7::text::jsonb,$8,$9,$10,2)`,
		e.TenantID, e.Actor, e.Action, e.ObjType, e.ObjID,
		oldText, newText, prevHash, hash, createdAt)
	return err
}

// VerifyResult ist das Ergebnis einer Kettenprüfung.
type VerifyResult struct {
	Checked  int64 // geprüfte Einträge (inkl. Altbestand)
	Legacy   int64 // hash_version 1: nur Verkettung prüfbar, Inhalt nicht
	BrokenID int64 // erste fehlerhafte Zeile (0 = keine)
	Reason   string
}

// Verify rechnet die Hash-Kette eines Mandanten aus den gespeicherten Zeilen
// nach. Einträge mit hash_version 1 (vor Migration 00005) wurden über nicht
// gespeicherte Nanosekunden gebildet; bei ihnen ist nur prev_hash prüfbar.
func Verify(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID) (VerifyResult, error) {
	var res VerifyResult
	rows, err := tx.Query(ctx, `
		SELECT id, actor, action, obj_type, obj_id, COALESCE(old_value::text,'null'), COALESCE(new_value::text,'null'),
		       COALESCE(prev_hash,''), hash, created_at, hash_version
		FROM audit_log WHERE tenant_id = $1 ORDER BY id`, tenantID)
	if err != nil {
		return res, err
	}
	defer rows.Close()
	prev, sawV2 := "", false
	for rows.Next() {
		var (
			id               int64
			oldText, newText string
			prevHash, hash   string
			createdAt        time.Time
			version          int
			e                = Entry{TenantID: tenantID}
		)
		if err := rows.Scan(&id, &e.Actor, &e.Action, &e.ObjType, &e.ObjID, &oldText, &newText,
			&prevHash, &hash, &createdAt, &version); err != nil {
			return res, err
		}
		res.Checked++
		reason := ""
		switch {
		case prevHash != prev:
			reason = "Verkettung unterbrochen (prev_hash)"
		case version == 1 && sawV2:
			// Rückstufung auf die nicht prüfbare Version ist selbst Manipulation.
			reason = "Altversion nach neuer Version"
		case version >= 2 && computeHash(prevHash, e, []byte(oldText), []byte(newText), createdAt) != hash:
			reason = "Inhalt passt nicht zum Hash"
		}
		if reason != "" {
			res.BrokenID, res.Reason = id, reason
			return res, nil
		}
		if version == 1 {
			res.Legacy++
		} else {
			sawV2 = true
		}
		prev = hash
	}
	return res, rows.Err()
}
