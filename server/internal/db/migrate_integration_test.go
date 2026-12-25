package db_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/talvix/server/internal/audit"
	"github.com/talvix/server/internal/db"
	"github.com/talvix/server/internal/db/dbtest"
)

// baseVersion ist der Stand der Version 0.4.1, von dem Installationen kommen.
const baseVersion = 11

func freshDB(t *testing.T) *db.Pool {
	t.Helper()
	return dbtest.Open(t, "TALVIX_TEST_DB_DSN", dbtest.Create(t))
}

func up(t *testing.T, p *db.Pool, target int64) {
	t.Helper()
	if err := db.Migrate(context.Background(), p, dbtest.Migrations(), target); err != nil {
		t.Fatalf("Up bis %d: %v", target, err)
	}
}

func down(t *testing.T, p *db.Pool, target int64) {
	t.Helper()
	sqlDB := stdlib.OpenDBFromPool(p.Pool)
	defer sqlDB.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(dbtest.Migrations()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(context.Background(), target); err != nil {
		t.Fatalf("Down bis %d: %v", target, err)
	}
}

// schema beschreibt alles, was Migrationen anlegen, als sortierte Zeilen.
func schema(t *testing.T, p *db.Pool) string {
	t.Helper()
	type line struct{ Text string }
	var b strings.Builder
	for _, l := range collect[line](t, p, `
		SELECT x COLLATE "C" FROM (
			SELECT format('spalte %s.%s %s %s %s', c.relname, a.attname, format_type(a.atttypid, a.atttypmod), a.attnotnull,
			              pg_get_expr(d.adbin, d.adrelid)) AS x
			  FROM pg_class c JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped
			  LEFT JOIN pg_attrdef d ON d.adrelid = c.oid AND d.adnum = a.attnum
			  WHERE c.relkind = 'r' AND c.relnamespace = 'public'::regnamespace
			UNION ALL SELECT format('bedingung %s %s %s', conrelid::regclass, conname, pg_get_constraintdef(oid))
			  FROM pg_constraint WHERE connamespace = 'public'::regnamespace
			UNION ALL SELECT format('index %s', indexdef) FROM pg_indexes WHERE schemaname = 'public'
			UNION ALL SELECT format('policy %s %s %s %s', tablename, policyname, qual, with_check) FROM pg_policies WHERE schemaname = 'public'
			UNION ALL SELECT format('trigger %s', pg_get_triggerdef(t.oid)) FROM pg_trigger t WHERE NOT tgisinternal
			UNION ALL SELECT format('funktion %s', pg_get_functiondef(oid)) FROM pg_proc WHERE pronamespace = 'public'::regnamespace
			UNION ALL SELECT format('objekt %s %s %s %s', relname, relkind, relrowsecurity, relforcerowsecurity)
			  FROM pg_class WHERE relnamespace = 'public'::regnamespace AND relkind <> 'i'
		) s ORDER BY 1`) {
		b.WriteString(l.Text)
		b.WriteByte('\n')
	}
	return b.String()
}

func sameSchema(t *testing.T, what, want, got string) {
	t.Helper()
	if want == got {
		return
	}
	has := func(s string) map[string]bool {
		m := map[string]bool{}
		for _, l := range strings.Split(s, "\n") {
			m[l] = true
		}
		return m
	}
	w, g := has(want), has(got)
	for l := range w {
		if !g[l] {
			t.Errorf("%s: fehlt: %s", what, l)
		}
	}
	for l := range g {
		if !w[l] {
			t.Errorf("%s: zu viel: %s", what, l)
		}
	}
}

func TestIntegrationMigrationUpDownUp(t *testing.T) {
	p := freshDB(t)
	up(t, p, baseVersion)
	base := schema(t, p)
	up(t, p, 0)
	latest := schema(t, p)
	down(t, p, baseVersion)
	sameSchema(t, "nach Down", base, schema(t, p))
	up(t, p, 0)
	sameSchema(t, "nach erneutem Up", latest, schema(t, p))
}

// Upgrade einer benutzten Datenbank, zurück und wieder vor: Belege, Mandanten
// und Audit-Ketten bleiben erhalten.
func TestIntegrationMigrationMitDaten(t *testing.T) {
	ctx := context.Background()
	p := freshDB(t)
	up(t, p, baseVersion)
	tenants := []uuid.UUID{dbtest.Seed(t, p, "Eins"), dbtest.Seed(t, p, "Zwei")}
	check := func(what string) {
		t.Helper()
		for _, id := range tenants {
			if err := p.WithTenant(ctx, id, func(tx pgx.Tx) error {
				for table, want := range map[string]int{"material": 1, "partner": 1, "sales_order_item": 1, "gl_document": 2, "gl_item": 4,
					"goods_movement": 1, "payment": 1, "bank_line": 1, "account_determination": 1, "audit_log": 3} {
					var n int
					if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil {
						return err
					}
					if n != want {
						t.Errorf("%s: %s hat %d Zeilen, erwartet %d", what, table, n, want)
					}
				}
				res, err := audit.Verify(ctx, tx, id)
				if err == nil && (res.BrokenID != 0 || res.Checked != 3) {
					t.Errorf("%s: Audit-Kette %+v", what, res)
				}
				return err
			}); err != nil {
				t.Fatalf("%s: %v", what, err)
			}
		}
	}
	up(t, p, 0)
	check("nach Up")
	down(t, p, baseVersion)
	check("nach Down")
	up(t, p, 0)
	check("nach erneutem Up")
}
