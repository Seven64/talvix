// Package authz implementiert das serverseitige Berechtigungsmodell:
// Berechtigungsobjekte mit Aktivitäten (A2), geprüft auf JEDER Aktion —
// auch bei manipuliertem Client (Release-Gate, Negativtests).
package authz

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrForbidden wird bei fehlender Berechtigung geworfen.
var ErrForbidden = errors.New("forbidden: missing permission")

// Querier is a generic interface for query execution (pgx.Tx, pgxpool.Pool, pgx.Conn, etc.)
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Check prüft, ob der Benutzer (über seine Rollen) die Aktivität an einem
// Berechtigungsobjekt ausführen darf. Muss serverseitig vor jeder Aktion laufen.
func Check(ctx context.Context, q Querier, tenantID, userID uuid.UUID, objType, objName, activity string) error {
	var exists bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM role_perm rp
			JOIN role_assignment ra ON ra.role_id = rp.role_id
				AND ra.tenant_id = rp.tenant_id
				AND ra.user_id = $1
				AND (ra.valid_from IS NULL OR ra.valid_from <= now())
				AND (ra.valid_to IS NULL OR ra.valid_to > now())
			JOIN perm_object po ON po.id = rp.object_id AND po.tenant_id = rp.tenant_id
				AND po.obj_type = $2 AND po.obj_name = $3
			JOIN perm_activity pa ON pa.id = rp.activity_id AND pa.activity = $4
			WHERE rp.tenant_id = $5
		)`, userID, objType, objName, activity, tenantID).Scan(&exists)
	if err != nil {
		return err
	}
	if !exists {
		return ErrForbidden
	}
	return nil
}
