// Package lock implementiert Sperrobjekte (Enqueue/Dequeue, A7/2.5):
// pessimistische Sperren in der Tabelle lock_object, mandantengebunden (RLS).
package lock

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrLocked wird geworfen, wenn das Objekt bereits gesperrt ist.
var ErrLocked = errors.New("lock: objekt bereits gesperrt")

// Querier is a generic interface for query execution (pgx.Tx, pgxpool.Pool, pgx.Conn, etc.)
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Enqueue sperrt ein Objekt. owner ist z. B. "user:<uuid>".
// Idempotent: erneutes Enqueue durch denselben Owner ist ok.
func Enqueue(ctx context.Context, q Querier, tenantID uuid.UUID, objType, objKey, owner string) error {
	var existing string
	err := q.QueryRow(ctx,
		`SELECT owner FROM lock_object WHERE tenant_id = $1 AND obj_type = $2 AND obj_key = $3`,
		tenantID, objType, objKey).Scan(&existing)
	if err == nil {
		if existing == owner {
			return nil
		}
		return ErrLocked
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	// DO UPDATE greift nur bei gleichem Owner: So bleibt das Sperren auch im
	// Rennen idempotent. 0 betroffene Zeilen = ein anderer Owner war schneller.
	res, err := q.Exec(ctx,
		`INSERT INTO lock_object (tenant_id, obj_type, obj_key, owner) VALUES ($1,$2,$3,$4)
		 ON CONFLICT (tenant_id, obj_type, obj_key) DO UPDATE SET locked_at = now()
		 WHERE lock_object.owner = EXCLUDED.owner`,
		tenantID, objType, objKey, owner)
	if err != nil {
		// Nur eine Unique-Verletzung bedeutet "bereits gesperrt" (Race);
		// andere DB-Fehler dürfen nicht als Lock-Konflikt getarnt werden.
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			raceErr := fmt.Errorf("%w: rennen beim Sperren verloren", ErrLocked)
			return raceErr
		}
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrLocked
	}
	return nil
}

// Refresh verlängert eine gehaltene Sperre (Lebenszeichen des Servers, damit
// SweepStale nur Sperren abgestürzter Prozesse entfernt).
func Refresh(ctx context.Context, q Querier, tenantID uuid.UUID, objType, objKey, owner string) error {
	_, err := q.Exec(ctx,
		`UPDATE lock_object SET locked_at = now() WHERE tenant_id = $1 AND obj_type = $2 AND obj_key = $3 AND owner = $4`,
		tenantID, objType, objKey, owner)
	return err
}

// Dequeue gibt die Sperre frei, sofern sie dem Owner gehört.
func Dequeue(ctx context.Context, q Querier, tenantID uuid.UUID, objType, objKey, owner string) error {
	res, err := q.Exec(ctx,
		`DELETE FROM lock_object WHERE tenant_id = $1 AND obj_type = $2 AND obj_key = $3 AND owner = $4`,
		tenantID, objType, objKey, owner)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return fmt.Errorf("dequeue: keine Sperre von diesem Owner")
	}
	return nil
}

// DequeueAll gibt alle Sperren einer Session frei (z. B. bei Logout/Timeout).
func DequeueAll(ctx context.Context, q Querier, tenantID uuid.UUID, owner string) (int64, error) {
	res, err := q.Exec(ctx,
		`DELETE FROM lock_object WHERE tenant_id = $1 AND owner = $2`, tenantID, owner)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected(), nil
}

// IsLocked prüft, ob ein Objekt gesperrt ist (für UI-Hinweise).
func IsLocked(ctx context.Context, q Querier, tenantID uuid.UUID, objType, objKey string) (bool, string, error) {
	var owner string
	err := q.QueryRow(ctx,
		`SELECT owner FROM lock_object WHERE tenant_id = $1 AND obj_type = $2 AND obj_key = $3`,
		tenantID, objType, objKey).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, "", nil
	}
	if err != nil {
		return false, "", err
	}
	return true, owner, nil
}

// SweepStale entfernt abgelaufene Sperren (z. B. nach Worker-Crash), älter als maxAge.
func SweepStale(ctx context.Context, q Querier, tenantID uuid.UUID, maxAge time.Duration) (int64, error) {
	res, err := q.Exec(ctx,
		`DELETE FROM lock_object WHERE tenant_id = $1 AND locked_at < now() - $2::interval`,
		tenantID, maxAge.String())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected(), nil
}
