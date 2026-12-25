package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// AppendAll hängt viele Einträge eines Mandanten in fester Reihenfolge an die Hash-Kette
// an. Das Ergebnis ist dasselbe wie mit Append je Eintrag, braucht aber nur wenige Anweisungen.
func AppendAll(ctx context.Context, tx pgx.Tx, entries []Entry) error {
	if len(entries) == 0 {
		return nil
	}
	tenant := entries[0].TenantID
	olds, news := make([]string, len(entries)), make([]string, len(entries))
	for i, e := range entries {
		if e.TenantID != tenant {
			return fmt.Errorf("audit: Einträge verschiedener Mandanten")
		}
		o, err := json.Marshal(e.OldValue)
		if err != nil {
			return fmt.Errorf("audit old_value: %w", err)
		}
		n, err := json.Marshal(e.NewValue)
		if err != nil {
			return fmt.Errorf("audit new_value: %w", err)
		}
		olds[i], news[i] = string(o), string(n)
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "audit:"+tenant.String()); err != nil {
		return err
	}
	var prev string
	if err := tx.QueryRow(ctx, `SELECT hash FROM audit_log WHERE tenant_id = $1 ORDER BY id DESC LIMIT 1`, tenant).Scan(&prev); err != nil && err != pgx.ErrNoRows {
		return err
	}
	// Wie in Append: gehasht wird der von jsonb normalisierte Text.
	rows, err := tx.Query(ctx, `SELECT o::jsonb::text, n::jsonb::text FROM unnest($1::text[], $2::text[]) WITH ORDINALITY AS t(o, n, i) ORDER BY i`, olds, news)
	if err != nil {
		return fmt.Errorf("audit normalisieren: %w", err)
	}
	var oldText, newText string
	i := 0
	if _, err := pgx.ForEachRow(rows, []any{&oldText, &newText}, func() error {
		olds[i], news[i] = oldText, newText
		i++
		return nil
	}); err != nil {
		return fmt.Errorf("audit normalisieren: %w", err)
	}
	b := &pgx.Batch{}
	for i, e := range entries {
		createdAt := time.Now().UTC().Truncate(time.Microsecond)
		hash := computeHash(prev, e, []byte(olds[i]), []byte(news[i]), createdAt)
		b.Queue(`INSERT INTO audit_log (tenant_id, actor, action, obj_type, obj_id, old_value, new_value, prev_hash, hash, created_at, hash_version)
			VALUES ($1,$2,$3,$4,$5,$6::text::jsonb,$7::text::jsonb,$8,$9,$10,2)`,
			e.TenantID, e.Actor, e.Action, e.ObjType, e.ObjID, olds[i], news[i], prev, hash, createdAt)
		prev = hash
	}
	return tx.SendBatch(ctx, b).Close()
}
