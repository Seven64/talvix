package lock

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type fakeRow struct {
	owner string
	err   error
}

func (r fakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if p, ok := dest[0].(*string); ok {
		*p = r.owner
	}
	return nil
}

type fakeQuerier struct {
	row       fakeRow
	execErr   error
	execCalls int
}

func (q *fakeQuerier) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row { return q.row }

func (q *fakeQuerier) Exec(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	q.execCalls++
	return pgconn.NewCommandTag("INSERT 0 1"), q.execErr
}

func TestEnqueueScenarios(t *testing.T) {
	ctx := context.Background()
	tenant := uuid.New()

	// Gleiche Owner-Sperre erneut: idempotent ok, kein Insert.
	q := &fakeQuerier{row: fakeRow{owner: "user:a"}}
	if err := Enqueue(ctx, q, tenant, "transaction", "T1", "user:a"); err != nil {
		t.Fatalf("gleicher Owner: %v", err)
	}
	if q.execCalls != 0 {
		t.Fatal("gleicher Owner darf kein INSERT auslösen")
	}

	// Fremde Sperre: ErrLocked, kein Leak des Owners.
	q = &fakeQuerier{row: fakeRow{owner: "user:geheim"}}
	err := Enqueue(ctx, q, tenant, "transaction", "T1", "user:a")
	if !errors.Is(err, ErrLocked) {
		t.Fatalf("fremder Owner: erwartet ErrLocked, bekam %v", err)
	}
	if err.Error() != ErrLocked.Error() {
		t.Fatalf("Owner darf nicht im Fehler stehen: %v", err)
	}

	// Frei + Insert ok.
	q = &fakeQuerier{row: fakeRow{err: pgx.ErrNoRows}}
	if err := Enqueue(ctx, q, tenant, "transaction", "T1", "user:a"); err != nil {
		t.Fatalf("freies Objekt: %v", err)
	}

	// Race beim Insert (Unique-Verletzung 23505) → ErrLocked.
	q = &fakeQuerier{row: fakeRow{err: pgx.ErrNoRows}, execErr: &pgconn.PgError{Code: "23505"}}
	if err := Enqueue(ctx, q, tenant, "transaction", "T1", "user:a"); !errors.Is(err, ErrLocked) {
		t.Fatalf("Unique-Race muss ErrLocked sein, bekam %v", err)
	}

	// Echter DB-Fehler darf NICHT als ErrLocked getarnt werden.
	q = &fakeQuerier{row: fakeRow{err: pgx.ErrNoRows}, execErr: errors.New("verbindung weg")}
	err = Enqueue(ctx, q, tenant, "transaction", "T1", "user:a")
	if err == nil || errors.Is(err, ErrLocked) {
		t.Fatalf("DB-Fehler muss sichtbar bleiben, bekam %v", err)
	}
}
