package authz

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type fakeRow struct {
	allowed bool
	err     error
}

func (r fakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if p, ok := dest[0].(*bool); ok {
		*p = r.allowed
	}
	return nil
}

type fakeQuerier struct {
	row      fakeRow
	lastSQL  string
	lastArgs []any
}

func (q *fakeQuerier) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	q.lastSQL, q.lastArgs = sql, args
	return q.row
}

func (q *fakeQuerier) Exec(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func TestCheckAllowedAndDenied(t *testing.T) {
	tenant, user := uuid.New(), uuid.New()

	q := &fakeQuerier{row: fakeRow{allowed: true}}
	if err := Check(context.Background(), q, tenant, user, "user", "*", "create"); err != nil {
		t.Fatalf("erlaubte Prüfung fehlgeschlagen: %v", err)
	}
	if !strings.Contains(q.lastSQL, "valid_from") {
		t.Fatal("Check muss auch valid_from auswerten (offene Zuordnungen zählen nicht)")
	}
	if len(q.lastArgs) != 5 || q.lastArgs[0] != user || q.lastArgs[4] != tenant {
		t.Fatalf("Argumente falsch: %v", q.lastArgs)
	}

	q = &fakeQuerier{row: fakeRow{allowed: false}}
	if err := Check(context.Background(), q, tenant, user, "user", "*", "create"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("erwartet ErrForbidden, bekam: %v", err)
	}
}

func TestCheckPropagatesDBError(t *testing.T) {
	q := &fakeQuerier{row: fakeRow{err: errors.New("db down")}}
	if err := Check(context.Background(), q, uuid.New(), uuid.New(), "user", "*", "create"); err == nil || errors.Is(err, ErrForbidden) {
		t.Fatalf("DB-Fehler muss durchgereicht werden, bekam: %v", err)
	}
}
