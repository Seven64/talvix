package db_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/talvix/server/internal/db"
)

// Integrationstests gegen eine echte PostgreSQL-Datenbank. Aufruf:
//   TALVIX_TEST_DB_DSN=postgres://… go test ./internal/db
// Jeder Test legt eigene, zufällig benannte Mandanten an (wiederholbar).

// migrationLockID serialisiert die Migration über alle parallel laufenden
// Test-Pakete (goose selbst sperrt nicht).
const migrationLockID = 7420260001

func testPool(t *testing.T, maxConns int32) *db.Pool {
	t.Helper()
	dsn := os.Getenv("TALVIX_TEST_DB_DSN")
	if dsn == "" {
		t.Skip("TALVIX_TEST_DB_DSN nicht gesetzt — Integrationstest übersprungen")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("DSN: %v", err)
	}
	migrate(t, cfg.Copy())
	cfg.MaxConns = maxConns
	p, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Pool: %v", err)
	}
	t.Cleanup(p.Close)
	return &db.Pool{Pool: p}
}

// migrate nutzt einen eigenen Pool: Sperre und goose brauchen je eine
// Verbindung, der Test-Pool darf aber auf eine einzige begrenzt sein.
func migrate(t *testing.T, cfg *pgxpool.Config) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cfg.MaxConns = 4
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("Migrations-Pool: %v", err)
	}
	defer p.Close()
	sqlDB := stdlib.OpenDBFromPool(p)
	defer sqlDB.Close()
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		t.Fatalf("Verbindung: %v", err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, int64(migrationLockID)); err != nil {
		t.Fatalf("Migrationssperre: %v", err)
	}
	defer func(c *sql.Conn) {
		_, _ = c.ExecContext(ctx, `SELECT pg_advisory_unlock($1)`, int64(migrationLockID))
	}(conn)
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpContext(ctx, sqlDB, "../../db/migrations"); err != nil {
		t.Fatalf("goose up: %v", err)
	}
}

func newTenant(t *testing.T, p *db.Pool) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := p.QueryRow(context.Background(),
		`INSERT INTO tenant (name) VALUES ($1) RETURNING id`, "IT-DB-"+uuid.NewString()).Scan(&id); err != nil {
		t.Fatalf("Mandant anlegen: %v", err)
	}
	return id
}

func insertRole(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, name string) error {
	_, err := tx.Exec(ctx, `INSERT INTO role (tenant_id, name) VALUES ($1,$2)`, tenant, name)
	return err
}

// Voraussetzung aller RLS-Aussagen: Superuser und BYPASSRLS umgehen Policies.
func TestIntegrationTestrolleUnterliegtRLS(t *testing.T) {
	p := testPool(t, 2)
	var super, bypass bool
	if err := p.QueryRow(context.Background(),
		`SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&super, &bypass); err != nil {
		t.Fatal(err)
	}
	if super || bypass {
		t.Fatalf("Testrolle umgeht RLS (super=%v, bypassrls=%v) — Isolationstests wären wertlos", super, bypass)
	}
}

func TestIntegrationWithTenantIsolation(t *testing.T) {
	ctx := context.Background()
	p := testPool(t, 4)
	a, b := newTenant(t, p), newTenant(t, p)
	for id, name := range map[uuid.UUID]string{a: "ROLLE_A", b: "ROLLE_B"} {
		if err := p.WithTenant(ctx, id, func(tx pgx.Tx) error { return insertRole(ctx, tx, id, name) }); err != nil {
			t.Fatalf("Rolle anlegen: %v", err)
		}
	}

	// Bewusst OHNE WHERE tenant_id: allein RLS muss filtern.
	err := p.WithTenant(ctx, a, func(tx pgx.Tx) error {
		var n int
		var name string
		if err := tx.QueryRow(ctx, `SELECT count(*), min(name) FROM role`).Scan(&n, &name); err != nil {
			return err
		}
		if n != 1 || name != "ROLLE_A" {
			t.Errorf("Mandant A sieht %d Rollen (min=%q), erwartet nur ROLLE_A", n, name)
		}
		tag, err := tx.Exec(ctx, `UPDATE role SET description = 'fremd' WHERE tenant_id = $1`, b)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 0 {
			t.Errorf("Mandant A hat %d Zeilen von B geändert", tag.RowsAffected())
		}
		tag, err = tx.Exec(ctx, `DELETE FROM role WHERE tenant_id = $1`, b)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 0 {
			t.Errorf("Mandant A hat %d Zeilen von B gelöscht", tag.RowsAffected())
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// WITH CHECK: Schreiben in fremden Mandanten → 42501.
	err = p.WithTenant(ctx, a, func(tx pgx.Tx) error { return insertRole(ctx, tx, b, "EINGESCHLEUST") })
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Fatalf("Insert in fremden Mandanten: erwartet SQLSTATE 42501, bekam %v", err)
	}
}

func TestIntegrationOhneMandantFailClosed(t *testing.T) {
	ctx := context.Background()
	p := testPool(t, 1) // eine Verbindung: Kontext-Leck nach Transaktion fiele auf
	a := newTenant(t, p)
	if err := p.WithTenant(ctx, a, func(tx pgx.Tx) error { return insertRole(ctx, tx, a, "R") }); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := p.QueryRow(ctx, `SELECT count(*) FROM role`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("ohne Mandanten-Kontext sichtbar: %d Zeilen, erwartet 0", n)
	}
	if err := p.WithTenant(ctx, uuid.Nil, func(pgx.Tx) error { t.Error("fn darf nicht laufen"); return nil }); err == nil {
		t.Fatal("uuid.Nil muss abgelehnt werden")
	}
}

func TestIntegrationWithTenantRollback(t *testing.T) {
	ctx := context.Background()
	p := testPool(t, 2)
	a := newTenant(t, p)
	want := errors.New("fachlicher Fehler")
	err := p.WithTenant(ctx, a, func(tx pgx.Tx) error {
		if err := insertRole(ctx, tx, a, "VERWORFEN"); err != nil {
			return err
		}
		return want
	})
	if !errors.Is(err, want) {
		t.Fatalf("Fehler muss durchgereicht werden, bekam %v", err)
	}
	_ = p.WithTenant(ctx, a, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM role`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Fatalf("Rollback unvollständig: %d Zeilen", n)
		}
		return nil
	})
}

// Zwei Mandanten teilen sich wenige Verbindungen: Kontexte dürfen sich nie mischen.
func TestIntegrationParalleleMandanten(t *testing.T) {
	ctx := context.Background()
	p := testPool(t, 2)
	tenants := []uuid.UUID{newTenant(t, p), newTenant(t, p)}
	var wg sync.WaitGroup
	errs := make(chan error, 40)
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := tenants[i%2]
			errs <- p.WithTenant(ctx, id, func(tx pgx.Tx) error {
				if err := insertRole(ctx, tx, id, fmt.Sprintf("R%d", i)); err != nil {
					return err
				}
				var fremd int
				if err := tx.QueryRow(ctx, `SELECT count(*) FROM role WHERE tenant_id <> $1`, id).Scan(&fremd); err != nil {
					return err
				}
				if fremd != 0 {
					return fmt.Errorf("%d fremde Zeilen sichtbar", fremd)
				}
				return nil
			})
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
}

// Jede Tabelle mit tenant_id braucht FORCE RLS; dokumentierte Ausnahmen:
// session und api_key (GAPS G-09, Migration 00004).
func TestIntegrationForceRLSVollstaendig(t *testing.T) {
	ctx := context.Background()
	p := testPool(t, 2)
	rows, err := p.Query(ctx, `
		SELECT c.relname FROM pg_class c
		JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped
		WHERE c.relkind = 'r' AND c.relnamespace = 'public'::regnamespace
		  AND NOT (c.relrowsecurity AND c.relforcerowsecurity)
		ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names, ","); got != "api_key,session" {
		t.Fatalf("Tabellen ohne FORCE RLS: %q, erlaubt nur api_key,session", got)
	}
}

func TestIntegrationOpen(t *testing.T) {
	testPool(t, 1) // Skip ohne DSN
	p, err := db.Open(context.Background(), os.Getenv("TALVIX_TEST_DB_DSN"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	p.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Port 1 ist unbelegt: Open muss den Fehler melden statt einen toten Pool zu liefern.
	if p, err := db.Open(ctx, "postgres://x@127.0.0.1:1/x?sslmode=disable"); err == nil {
		p.Close()
		t.Fatal("Open auf totem Port muss fehlschlagen")
	}
}
