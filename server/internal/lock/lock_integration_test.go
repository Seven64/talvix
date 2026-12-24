package lock

import (
	"context"
	"errors"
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
		`INSERT INTO tenant (name) VALUES ($1) RETURNING id`, "IT-lock-"+uuid.NewString()).Scan(&id); err != nil {
		t.Fatalf("Mandant anlegen: %v", err)
	}
	return id
}

// enq/deq laufen wie im Server jeweils in einer eigenen WithTenant-Transaktion.
func enq(p *db.Pool, tenant uuid.UUID, key, owner string) error {
	ctx := context.Background()
	return p.WithTenant(ctx, tenant, func(tx pgx.Tx) error {
		return Enqueue(ctx, tx, tenant, "transaction", key, owner)
	})
}

func deq(p *db.Pool, tenant uuid.UUID, key, owner string) error {
	ctx := context.Background()
	return p.WithTenant(ctx, tenant, func(tx pgx.Tx) error {
		return Dequeue(ctx, tx, tenant, "transaction", key, owner)
	})
}

func TestIntegrationSperrkonflikt(t *testing.T) {
	p := testPool(t)
	a, b := newTenant(t, p), newTenant(t, p)

	if err := enq(p, a, "T1", "user:a"); err != nil {
		t.Fatalf("freies Objekt: %v", err)
	}
	if err := enq(p, a, "T1", "user:a"); err != nil {
		t.Fatalf("gleicher Owner muss idempotent sein: %v", err)
	}
	if err := enq(p, a, "T1", "user:b"); !errors.Is(err, ErrLocked) {
		t.Fatalf("zweiter Owner: erwartet ErrLocked, bekam %v", err)
	}
	// Gleicher Schlüssel in anderem Mandanten ist unabhängig.
	if err := enq(p, b, "T1", "user:b"); err != nil {
		t.Fatalf("anderer Mandant: %v", err)
	}
	if err := deq(p, a, "T1", "user:b"); err == nil {
		t.Fatal("fremder Owner darf Sperre nicht lösen")
	}
	ctx := context.Background()
	_ = p.WithTenant(ctx, a, func(tx pgx.Tx) error {
		locked, owner, err := IsLocked(ctx, tx, a, "transaction", "T1")
		if err != nil || !locked || owner != "user:a" {
			t.Errorf("IsLocked = %v,%q,%v; erwartet true,user:a,nil", locked, owner, err)
		}
		return nil
	})
	if err := deq(p, a, "T1", "user:a"); err != nil {
		t.Fatalf("Dequeue: %v", err)
	}
	if err := enq(p, a, "T1", "user:b"); err != nil {
		t.Fatalf("nach Freigabe: %v", err)
	}
}

func TestIntegrationDequeueAllUndSweep(t *testing.T) {
	ctx := context.Background()
	p := testPool(t)
	a := newTenant(t, p)
	for key, owner := range map[string]string{"T1": "user:a", "T2": "user:a", "T3": "user:b"} {
		if err := enq(p, a, key, owner); err != nil {
			t.Fatal(err)
		}
	}
	err := p.WithTenant(ctx, a, func(tx pgx.Tx) error {
		if n, err := DequeueAll(ctx, tx, a, "user:a"); err != nil || n != 2 {
			t.Errorf("DequeueAll = %d,%v; erwartet 2,nil", n, err)
		}
		// Frische Sperre bleibt, künstlich gealterte verschwindet.
		if n, err := SweepStale(ctx, tx, a, time.Hour); err != nil || n != 0 {
			t.Errorf("SweepStale (frisch) = %d,%v; erwartet 0,nil", n, err)
		}
		if _, err := tx.Exec(ctx, `UPDATE lock_object SET locked_at = now() - interval '2 hours'`); err != nil {
			return err
		}
		if n, err := SweepStale(ctx, tx, a, time.Hour); err != nil || n != 1 {
			t.Errorf("SweepStale (alt) = %d,%v; erwartet 1,nil", n, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Rennen um ein freies Objekt: genau ein Owner gewinnt, alle anderen
// bekommen ErrLocked (kein roher DB-Fehler).
func TestIntegrationEnqueueRennen(t *testing.T) {
	p := testPool(t)
	a := newTenant(t, p)
	const n = 24
	start := make(chan struct{})
	results := make(chan error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results <- enq(p, a, "RACE", "user:"+uuid.NewString())
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	won := 0
	for err := range results {
		switch {
		case err == nil:
			won++
		case !errors.Is(err, ErrLocked):
			t.Errorf("Verlierer muss ErrLocked bekommen, bekam %v", err)
		}
	}
	if won != 1 {
		t.Fatalf("%d Gewinner, erwartet genau 1", won)
	}
}

// Vertrag laut Enqueue-Kommentar: erneutes Enqueue durch denselben Owner ist
// ok — auch wenn beide Aufrufe gleichzeitig laufen (zwei Fenster eines Benutzers).
// Der Ablauf ist erzwungen: TX2 blockiert am Unique-Index, bis TX1 committet.
func TestIntegrationEnqueueRennenGleicherOwner(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	p := testPool(t)
	a := newTenant(t, p)
	second := make(chan error, 1)
	err := p.WithTenant(ctx, a, func(tx pgx.Tx) error {
		if err := Enqueue(ctx, tx, a, "transaction", "SAME", "user:a"); err != nil {
			return err
		}
		pid := make(chan int32, 1)
		go func() {
			second <- p.WithTenant(ctx, a, func(tx2 pgx.Tx) error {
				var id int32
				if err := tx2.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&id); err != nil {
					return err
				}
				pid <- id
				return Enqueue(ctx, tx2, a, "transaction", "SAME", "user:a")
			})
		}()
		id := <-pid
		for { // warten, bis TX2 wirklich auf TX1 wartet
			var waiting bool
			if err := p.QueryRow(ctx, `SELECT cardinality(pg_blocking_pids($1)) > 0`, id).Scan(&waiting); err != nil {
				return err
			}
			if waiting {
				return nil
			}
			time.Sleep(5 * time.Millisecond)
		}
	})
	if err != nil {
		t.Fatalf("TX1: %v", err)
	}
	if err := <-second; err != nil {
		t.Fatalf("gleicher Owner muss idempotent sein, bekam %v", err)
	}
}
