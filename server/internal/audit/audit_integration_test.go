package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/talvix/server/internal/db"
)

// Integrationstests gegen eine echte PostgreSQL-Datenbank (TALVIX_TEST_DB_DSN).

// testPool öffnet einen Pool und migriert; die Advisory-Sperre serialisiert
// die Migration über alle parallel laufenden Test-Pakete.
func testPool(t *testing.T) *db.Pool {
	t.Helper()
	dsn := os.Getenv("TALVIX_TEST_DB_DSN")
	if dsn == "" {
		t.Skip("TALVIX_TEST_DB_DSN nicht gesetzt — Integrationstest übersprungen")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("DSN: %v", err)
	}
	cfg.MaxConns = 8
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("Pool: %v", err)
	}
	t.Cleanup(p.Close)
	sqlDB := stdlib.OpenDBFromPool(p)
	defer sqlDB.Close()
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		t.Fatalf("Verbindung: %v", err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock(7420260001)`); err != nil {
		t.Fatalf("Migrationssperre: %v", err)
	}
	defer func() { _, _ = conn.ExecContext(ctx, `SELECT pg_advisory_unlock(7420260001)`) }()
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpContext(ctx, sqlDB, "../../db/migrations"); err != nil {
		t.Fatalf("goose up: %v", err)
	}
	return &db.Pool{Pool: p}
}

func newTenant(t *testing.T, p *db.Pool) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := p.QueryRow(context.Background(),
		`INSERT INTO tenant (name) VALUES ($1) RETURNING id`, "IT-audit-"+uuid.NewString()).Scan(&id); err != nil {
		t.Fatalf("Mandant anlegen: %v", err)
	}
	return id
}

type storedRow struct {
	id        int64
	entry     Entry
	oldJSON   string
	newJSON   string
	prevHash  string
	hash      string
	createdAt time.Time
}

func appendEntry(p *db.Pool, e Entry) error {
	ctx := context.Background()
	return p.WithTenant(ctx, e.TenantID, func(tx pgx.Tx) error { return Append(ctx, tx, e) })
}

func loadChain(t *testing.T, p *db.Pool, tenant uuid.UUID) []storedRow {
	t.Helper()
	ctx := context.Background()
	var out []storedRow
	err := p.WithTenant(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, tenant_id, actor, action, obj_type, obj_id,
			       COALESCE(old_value::text,'null'), COALESCE(new_value::text,'null'), prev_hash, hash, created_at
			FROM audit_log ORDER BY id`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r storedRow
			if err := rows.Scan(&r.id, &r.entry.TenantID, &r.entry.Actor, &r.entry.Action, &r.entry.ObjType, &r.entry.ObjID,
				&r.oldJSON, &r.newJSON, &r.prevHash, &r.hash, &r.createdAt); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	if err != nil {
		t.Fatalf("Kette lesen: %v", err)
	}
	return out
}

// Parallele Transaktionen dürfen die Kette nicht gabeln.
func TestIntegrationAppendParallelOhneGabelung(t *testing.T) {
	p := testPool(t)
	a, b := newTenant(t, p), newTenant(t, p)
	const n = 40
	start := make(chan struct{})
	errs := make(chan error, 2*n)
	var wg sync.WaitGroup
	for i := 0; i < 2*n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			errs <- appendEntry(p, Entry{TenantID: []uuid.UUID{a, b}[i%2], Actor: "it", Action: "change", ObjType: "user", ObjID: fmt.Sprint(i)})
		}(i)
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("Append: %v", err)
		}
	}
	for _, tenant := range []uuid.UUID{a, b} {
		rows := loadChain(t, p, tenant)
		if len(rows) != n {
			t.Fatalf("%d Einträge, erwartet %d", len(rows), n)
		}
		prev := ""
		for i, r := range rows {
			if r.prevHash != prev {
				t.Fatalf("Kette gebrochen bei Eintrag %d: prev_hash=%q, erwartet %q", i, r.prevHash, prev)
			}
			prev = r.hash
		}
	}
}

// Ein zurückgerollter Eintrag darf keine Lücke in der Kette hinterlassen.
func TestIntegrationAppendRollback(t *testing.T) {
	ctx := context.Background()
	p := testPool(t)
	a := newTenant(t, p)
	e := Entry{TenantID: a, Actor: "it", Action: "create", ObjType: "user", ObjID: "1"}
	if err := appendEntry(p, e); err != nil {
		t.Fatal(err)
	}
	abbruch := fmt.Errorf("abbruch")
	if err := p.WithTenant(ctx, a, func(tx pgx.Tx) error {
		if err := Append(ctx, tx, e); err != nil {
			return err
		}
		return abbruch
	}); err != abbruch {
		t.Fatalf("erwartet abbruch, bekam %v", err)
	}
	if err := appendEntry(p, e); err != nil {
		t.Fatal(err)
	}
	rows := loadChain(t, p, a)
	if len(rows) != 2 || rows[1].prevHash != rows[0].hash {
		t.Fatalf("Kette nach Rollback falsch: %+v", rows)
	}
}

// diagnose sucht den ursprünglichen Zeitstempel im Bereich ±1 µs um den
// gespeicherten Wert. Nur Diagnose für die Fehlermeldung, keine Assertion.
func diagnose(r storedRow, oldJSON, newJSON string) string {
	for d := -1000; d <= 1000; d++ {
		if computeHash(r.prevHash, r.entry, []byte(oldJSON), []byte(newJSON), r.createdAt.Add(time.Duration(d))) == r.hash {
			return fmt.Sprintf("Hash passt bei Zeitstempel-Versatz %d ns", d)
		}
	}
	return "Hash passt bei keinem Versatz innerhalb ±1 µs"
}

// Kernanforderung GoBD: Die Kette muss sich allein aus den gespeicherten
// Zeilen nachrechnen lassen, sonst ist Manipulation nicht nachweisbar.
func TestIntegrationKetteNachrechenbar(t *testing.T) {
	p := testPool(t)
	cases := []struct {
		name     string
		old, new any
	}{
		{"ohne Werte", nil, nil},
		{"mit Vor-/Nachwert", map[string]any{"status": "active"}, map[string]any{"username": "müller", "roles": []string{"A", "B"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tenant := newTenant(t, p)
			// Mehrere Einträge: ein Zeitstempel kann zufällig glatt auf µs liegen.
			for i := 0; i < 20; i++ {
				if err := appendEntry(p, Entry{TenantID: tenant, Actor: "it", Action: "change",
					ObjType: "user", ObjID: fmt.Sprint(i), OldValue: c.old, NewValue: c.new}); err != nil {
					t.Fatal(err)
				}
			}
			rows := loadChain(t, p, tenant)
			bad := 0
			for _, r := range rows {
				if computeHash(r.prevHash, r.entry, []byte(r.oldJSON), []byte(r.newJSON), r.createdAt) != r.hash {
					bad++
				}
			}
			if bad > 0 {
				r := rows[0]
				kompakt := func(s string) string { // wie json.Marshal in Append
					var v any
					if err := json.Unmarshal([]byte(s), &v); err != nil {
						t.Fatal(err)
					}
					out, _ := json.Marshal(v)
					return string(out)
				}
				t.Errorf("%d von %d gespeicherten Einträgen nicht nachrechenbar", bad, len(rows))
				t.Logf("Diagnose Zeile 1: created_at=%s new_value=%s", r.createdAt.UTC().Format(time.RFC3339Nano), r.newJSON)
				t.Logf("  mit jsonb-Text aus der DB:   %s", diagnose(r, r.oldJSON, r.newJSON))
				t.Logf("  mit kompaktem JSON (Go):     %s", diagnose(r, kompakt(r.oldJSON), kompakt(r.newJSON)))
			}
		})
	}
}

// Verify erkennt nachträgliche Änderungen an Inhalt, Verkettung und Version.
func TestIntegrationVerifyErkenntManipulation(t *testing.T) {
	ctx := context.Background()
	p := testPool(t)
	verify := func(tenant uuid.UUID, manipulation string) (res VerifyResult) {
		t.Helper()
		if err := p.WithTenant(ctx, tenant, func(tx pgx.Tx) error {
			if manipulation != "" {
				if _, err := tx.Exec(ctx, manipulation); err != nil {
					return err
				}
			}
			var err error
			res, err = Verify(ctx, tx, tenant)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return res
	}
	for name, sql := range map[string]string{
		"Inhalt":  `UPDATE audit_log SET new_value = '{"n": 99}' WHERE obj_id = '2'`,
		"Löschen": `DELETE FROM audit_log WHERE obj_id = '1'`,
		"Version": `UPDATE audit_log SET hash_version = 1 WHERE obj_id = '2'`,
	} {
		tenant := newTenant(t, p)
		for i := 0; i < 4; i++ {
			if err := appendEntry(p, Entry{TenantID: tenant, Actor: "it", Action: "change", ObjType: "x",
				ObjID: fmt.Sprint(i), NewValue: map[string]any{"n": 1e21, "z": "ü<&>", "a": []int{i}}}); err != nil {
				t.Fatal(err)
			}
		}
		if res := verify(tenant, ""); res.BrokenID != 0 || res.Checked != 4 || res.Legacy != 0 {
			t.Fatalf("unveränderte Kette: %+v", res)
		}
		if res := verify(tenant, sql); res.BrokenID == 0 {
			t.Errorf("%s: Manipulation nicht erkannt: %+v", name, res)
		}
	}
}
