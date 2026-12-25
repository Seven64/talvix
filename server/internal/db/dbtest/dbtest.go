// Package dbtest legt für Integrationstests eigene, leere Datenbanken neben der
// aus TALVIX_TEST_DB_DSN an und füllt sie mit Beispieldaten.
package dbtest

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/talvix/server/internal/audit"
	"github.com/talvix/server/internal/db"
)

// Env liest eine DSN. In der CI ist eine fehlende Variable ein Fehler: Diese
// Tests sollen dort laufen und nicht unbemerkt ausfallen.
func Env(t *testing.T, key string) string {
	t.Helper()
	dsn := os.Getenv(key)
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("%s fehlt in der CI", key)
		}
		t.Skipf("%s nicht gesetzt — Integrationstest übersprungen", key)
	}
	return dsn
}

// Migrations ist der Ordner der Migrationen dieses Quellstands.
func Migrations() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "../../../db/migrations")
}

// Create legt eine leere Datenbank an, die der Testrolle gehört, und löscht sie
// nach dem Test. Die Rolle braucht CREATEDB.
func Create(t *testing.T) (name string) {
	t.Helper()
	ctx := context.Background()
	dsn := Env(t, "TALVIX_TEST_DB_DSN")
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	name = conn.Config().Database + "_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	quoted := pgx.Identifier{name}.Sanitize()
	if _, err := conn.Exec(ctx, `CREATE DATABASE `+quoted+` TEMPLATE template0`); err != nil {
		t.Fatalf("Datenbank anlegen: %v", err)
	}
	t.Cleanup(func() {
		conn, err := pgx.Connect(ctx, dsn)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close(ctx)
		// Prozesse eines Superusers (Autovacuum, eine gerade schließende Admin-Verbindung)
		// darf die Testrolle nicht beenden. Sie enden von selbst.
		for try := 0; ; try++ {
			_, err := conn.Exec(ctx, `DROP DATABASE `+quoted+` WITH (FORCE)`)
			var pgErr *pgconn.PgError
			if err == nil {
				return
			}
			if try == 100 || !errors.As(err, &pgErr) || pgErr.Code != "42501" {
				t.Error(err)
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	})
	return name
}

// Open verbindet sich mit den Zugangsdaten aus der Variablen key mit database.
func Open(t *testing.T, key, database string) *db.Pool {
	t.Helper()
	u, err := url.Parse(Env(t, key))
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + database
	pool, err := db.Open(context.Background(), u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// Seed legt einen Mandanten mit Belegen, Zahlung, Storno, Bankumsatz und
// Audit-Kette an. Es nutzt nur Spalten bis Migration 00011.
func Seed(t *testing.T, pool *db.Pool, name string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var tenant uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO tenant (name) VALUES ($1) RETURNING id`, name).Scan(&tenant); err != nil {
		t.Fatal(err)
	}
	if err := pool.WithTenant(ctx, tenant, func(tx pgx.Tx) error {
		// $1 ist überall der Mandant, damit die Anweisungen lesbar bleiben.
		for _, sql := range []string{
			`INSERT INTO user_account (tenant_id, username, password_hash) VALUES ($1, 'müller', 'x')`,
			`INSERT INTO session (tenant_id, user_id, token_hash, expires_at) SELECT $1, id, gen_random_uuid()::text, now() + interval '1 hour' FROM user_account`,
			`INSERT INTO api_key (tenant_id, name, key_hash, scopes) VALUES ($1, 'k', gen_random_uuid()::text, ARRAY['a,b', 'c"d', 'NULL'])`,
			`INSERT INTO number_range (tenant_id, obj_name, current_nr) VALUES ($1, 'X', 42)`,
			`INSERT INTO material (tenant_id, number, description, type, base_unit, price, created_by, changed_by)
				VALUES ($1, 'M1', E'Schraube\tM8 \\ "Größe"\nzweite Zeile', 'TRADE', 'ST', 1.50, 't', 't')`,
			`INSERT INTO partner (tenant_id, role, number, name, created_by) VALUES ($1, 'CUSTOMER', 'K1', 'Kunde', 't')`,
			`INSERT INTO sales_order (tenant_id, number, customer_id, order_date, currency, total, created_by, changed_by)
				SELECT $1, 'A1', id, '2026-01-02', 'EUR', 15, 't', 't' FROM partner`,
			`INSERT INTO sales_order_item (tenant_id, order_id, pos, material_id, description, quantity, unit, price, amount, delivery_date)
				SELECT $1, o.id, 10, m.id, 'x', 10, 'ST', 1.50, 15, '2026-01-10' FROM sales_order o, material m`,
			`INSERT INTO gl_account (tenant_id, number, name, kind, created_by) VALUES ($1, '1200', 'Bank', 'ASSET', 't'), ($1, '8400', 'Erlöse', 'REVENUE', 't')`,
			`INSERT INTO gl_document (tenant_id, fiscal_year, number, document_date, posting_date, currency, created_by)
				VALUES ($1, 2026, 'B1', '2026-01-03', '2026-01-03', 'EUR', 't')`,
			`INSERT INTO gl_document (tenant_id, fiscal_year, number, document_date, posting_date, currency, reversal_of, created_by)
				SELECT $1, 2026, 'B2', '2026-01-04', '2026-01-04', 'EUR', id, 't' FROM gl_document`,
			`INSERT INTO gl_item (tenant_id, document_id, pos, account_id, side, amount)
				SELECT $1, d.id, CASE a.number WHEN '1200' THEN 1 ELSE 2 END, a.id,
				       CASE WHEN (a.number = '1200') = (d.number = 'B1') THEN 'DEBIT' ELSE 'CREDIT' END, 15 FROM gl_document d, gl_account a`,
			`INSERT INTO goods_movement (tenant_id, number, kind, sales_order_id, posting_date, currency, created_by)
				SELECT $1, 'W1', 'ISSUE', id, '2026-01-03', 'EUR', 't' FROM sales_order`,
			`INSERT INTO payment (tenant_id, kind, partner_id, gl_document_id, created_by)
				SELECT $1, 'IN', p.id, d.id, 't' FROM partner p, gl_document d WHERE d.number = 'B1'`,
			`INSERT INTO account_determination (tenant_id, purpose, account_number) VALUES ($1, 'RETAINED', '2970')`,
			`INSERT INTO bank_account (tenant_id, iban, account_id, created_by) SELECT $1, 'DE02120300000000202051', id, 't' FROM gl_account WHERE number = '1200'`,
			`INSERT INTO bank_line (tenant_id, iban, dedup_key, booking_date, amount, currency, party_name, party_iban, purpose, reference, payment_id, created_by)
				SELECT $1, 'DE02120300000000202051', 'd1', '2026-01-03', 15, 'EUR', 'Kunde', '', '', '', id, 't' FROM payment`,
		} {
			if _, err := tx.Exec(ctx, sql, tenant); err != nil {
				return fmt.Errorf("%s: %w", sql, err)
			}
		}
		for i := range 3 {
			if err := audit.Append(ctx, tx, audit.Entry{TenantID: tenant, Actor: "t", Action: "create", ObjType: "x", ObjID: fmt.Sprint(i),
				NewValue: map[string]any{"text": "Straße | \\ \"", "n": i}}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("Beispieldaten: %v", err)
	}
	return tenant
}
