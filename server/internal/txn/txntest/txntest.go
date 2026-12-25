// Package txntest startet Transaktionen in Integrationstests gegen PostgreSQL
// (TALVIX_TEST_DB_DSN, Rolle ohne Superuser). Jeder Env hat einen eigenen Mandanten.
package txntest

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/talvix/server/internal/db"
	"github.com/talvix/server/internal/files"
	"github.com/talvix/server/internal/i18n"
	"github.com/talvix/server/internal/lock"
	"github.com/talvix/server/internal/txn"
)

type Env struct {
	T      *testing.T
	Pool   *db.Pool
	Reg    *txn.Registry
	Tenant uuid.UUID
	// Untranslated erlaubt Masken ohne englische Texte, für reine Testprogramme.
	Untranslated bool
	User         uuid.UUID // hat execute auf alle Aktionscodes der Registry
}

// New legt einen Mandanten mit einem berechtigten Benutzer an.
func New(t *testing.T, reg *txn.Registry) *Env {
	t.Helper()
	dsn := os.Getenv("TALVIX_TEST_DB_DSN")
	if dsn == "" {
		t.Skip("TALVIX_TEST_DB_DSN nicht gesetzt — Integrationstest übersprungen")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := db.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	migrate(ctx, t, pool)
	e := &Env{T: t, Pool: pool, Reg: reg}
	if err := pool.QueryRow(ctx, `INSERT INTO tenant (name) VALUES ($1) RETURNING id`, "IT-TXN-"+uuid.NewString()).Scan(&e.Tenant); err != nil {
		t.Fatal(err)
	}
	e.User = e.AddUser("tester")
	for _, code := range reg.Codes() {
		e.Grant(e.User, "transaction", code, "execute")
	}
	return e
}

func migrate(ctx context.Context, t *testing.T, pool *db.Pool) {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	sqlDB := stdlib.OpenDBFromPool(pool.Pool)
	defer sqlDB.Close()
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	// Dieselbe Sperre wie in internal/api: serialisiert parallele Test-Pakete.
	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock(7420260001)`); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = conn.ExecContext(context.Background(), `SELECT pg_advisory_unlock(7420260001)`) }()
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpContext(ctx, sqlDB, filepath.Join(filepath.Dir(file), "../../../db/migrations")); err != nil {
		t.Fatal(err)
	}
}

// Tx führt fn im Mandanten-Kontext aus.
func (e *Env) Tx(fn func(ctx context.Context, tx pgx.Tx) error) {
	e.T.Helper()
	ctx := context.Background()
	if err := e.Pool.WithTenant(ctx, e.Tenant, func(tx pgx.Tx) error { return fn(ctx, tx) }); err != nil {
		e.T.Fatal(err)
	}
}

// Scalar liest einen einzelnen Wert als Text.
func (e *Env) Scalar(sql string, args ...any) (out string) {
	e.T.Helper()
	e.Tx(func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT coalesce((`+sql+`)::text, '')`, args...).Scan(&out)
	})
	return out
}

func (e *Env) AddUser(name string) (id uuid.UUID) {
	e.T.Helper()
	e.Tx(func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO user_account (tenant_id, username, password_hash) VALUES ($1,$2,'x') RETURNING id`, e.Tenant, name).Scan(&id)
	})
	return id
}

// Grant gibt dem Benutzer eine Berechtigung über eine eigene Rolle.
func (e *Env) Grant(user uuid.UUID, objType, objName, activity string) {
	e.T.Helper()
	e.Tx(func(ctx context.Context, tx pgx.Tx) error {
		var role, obj, act uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO role (tenant_id, name) VALUES ($1,$2)
			ON CONFLICT (tenant_id, name) DO UPDATE SET name = EXCLUDED.name RETURNING id`, e.Tenant, "T-"+user.String()).Scan(&role); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO role_assignment (tenant_id, user_id, role_id) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`, e.Tenant, user, role); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO perm_object (tenant_id, obj_type, obj_name) VALUES ($1,$2,$3)
			ON CONFLICT (tenant_id, obj_type, obj_name) DO UPDATE SET obj_name = EXCLUDED.obj_name RETURNING id`, e.Tenant, objType, objName).Scan(&obj); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO perm_activity (object_id, activity) VALUES ($1,$2)
			ON CONFLICT (object_id, activity) DO UPDATE SET activity = EXCLUDED.activity RETURNING id`, obj, activity).Scan(&act); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO role_perm (tenant_id, role_id, object_id, activity_id) VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`, e.Tenant, role, obj, act)
		return err
	})
}

type locks struct {
	e    *Env
	user uuid.UUID
}

func (l locks) Adopt(txn.LockKey) {}
func (l locks) Release(ctx context.Context, k txn.LockKey) {
	_ = l.e.Pool.WithTenant(ctx, l.e.Tenant, func(tx pgx.Tx) error {
		return lock.Dequeue(ctx, tx, l.e.Tenant, k.Type, k.Key, txn.LockOwner(l.user))
	})
}

// missingMu: i18n.OnMissing gilt für den ganzen Prozess, Dialoge laufen auch parallel.
var missingMu sync.Mutex

// german liefert die Maske auf Deutsch und verlangt, dass jeder feste Text auch
// eine englische Übersetzung hat.
func (e *Env) german(s *txn.Screen) *txn.Screen {
	e.T.Helper()
	missingMu.Lock()
	defer missingMu.Unlock()
	i18n.OnMissing = func(key string) {
		if e.Untranslated {
			return
		}
		e.T.Errorf("Maske %s: ohne Übersetzung: %q", s.ID, key)
	}
	defer func() { i18n.OnMissing = nil }()
	return s.Localize(i18n.De)
}

// Dialog ist eine laufende Transaktion im Test.
type Dialog struct {
	e      *Env
	run    *txn.Run
	S      *txn.Screen // aktuelle Maske
	Closed bool
}

func (e *Env) Start(code string) *Dialog { e.T.Helper(); return e.StartAs(e.User, code) }

func (e *Env) StartAs(user uuid.UUID, code string) *Dialog {
	e.T.Helper()
	run, err := e.Reg.Start(context.Background(), e.Pool, locks{e, user}, e.Tenant, user, code)
	if err != nil {
		e.T.Fatalf("%s starten: %v", code, err)
	}
	d := &Dialog{e: e, run: run, S: e.german(run.Screen())}
	e.T.Cleanup(func() { run.End(context.Background()) })
	return d
}

// Send schickt eine Maskenaktion; interne Fehler brechen den Test ab.
func (d *Dialog) Send(raw txn.RawInput) *Dialog {
	d.e.T.Helper()
	s, closed, err := d.run.Input(context.Background(), raw)
	if err != nil {
		d.e.T.Fatalf("Aktion %s: %v", raw.OK, err)
	}
	d.Closed = closed
	if !closed {
		d.S = d.e.german(s)
	}
	return d
}

func (d *Dialog) Do(ok string, fields map[string]string, tables map[string][][]string) *Dialog {
	d.e.T.Helper()
	return d.Send(txn.RawInput{OK: ok, Fields: fields, Tables: tables})
}

func (d *Dialog) Pick(table string, row int) *Dialog {
	d.e.T.Helper()
	return d.Send(txn.RawInput{OK: txn.OKPick, Pick: &txn.Pick{Table: table, Row: row}})
}

func (d *Dialog) Help(name, query string) ([]txn.Option, error) {
	options, err := d.run.Help(context.Background(), name, query)
	return txn.LocalizeOptions(i18n.De, options), err
}

func (d *Dialog) End() { d.run.End(context.Background()) }

// Msg liefert die Texte aller Meldungen eines Typs.
func (d *Dialog) Msg(typ string) string {
	var out []string
	for _, m := range d.S.Messages {
		if m.Type == typ {
			out = append(out, m.Text)
		}
	}
	return strings.Join(out, "; ")
}

// WantOK bricht ab, wenn die Maske eine Fehlermeldung zeigt.
func (d *Dialog) WantOK(what string) *Dialog {
	d.e.T.Helper()
	if m := d.Msg("E"); m != "" {
		d.e.T.Fatalf("%s: unerwartete Fehlermeldung %q", what, m)
	}
	return d
}

// WantError verlangt eine Fehlermeldung, die part enthält.
func (d *Dialog) WantError(part, what string) *Dialog {
	d.e.T.Helper()
	if m := d.Msg("E"); m == "" || !strings.Contains(m, part) {
		d.e.T.Fatalf("%s: Fehlermeldung mit %q erwartet, bekam %q", what, part, m)
	}
	return d
}

func (d *Dialog) Field(name string) string {
	d.e.T.Helper()
	for _, f := range d.S.Fields {
		if f.Name == name {
			return f.Value
		}
	}
	d.e.T.Fatalf("Feld %s fehlt in Maske %s", name, d.S.ID)
	return ""
}

func (d *Dialog) Table(name string) txn.Table {
	d.e.T.Helper()
	for _, t := range d.S.Tables {
		if t.Name == name {
			return t
		}
	}
	d.e.T.Fatalf("Tabelle %s fehlt in Maske %s", name, d.S.ID)
	return txn.Table{}
}

// Upload legt eine hochgeladene Datei des Testbenutzers für die Transaktion an und
// liefert den Wert für ein Feld vom Typ txn.File.
func (e *Env) Upload(code, name string, content []byte) string {
	e.T.Helper()
	var ref files.Ref
	e.Tx(func(ctx context.Context, tx pgx.Tx) (err error) {
		ref, err = files.Save(ctx, tx, e.Tenant, e.User, files.Upload, []string{code}, name, "application/octet-stream", content)
		return err
	})
	return ref.ID.String()
}

// File liest eine Datei, die die aktuelle Maske zum Herunterladen anbietet.
func (d *Dialog) File(n int) *files.File {
	d.e.T.Helper()
	if n >= len(d.S.Files) {
		d.e.T.Fatalf("Maske %s bietet %d Dateien an, nicht %d", d.S.ID, len(d.S.Files), n+1)
	}
	var f *files.File
	d.e.Tx(func(ctx context.Context, tx pgx.Tx) (err error) {
		f, err = files.Load(ctx, tx, d.e.Tenant, d.e.User, d.S.Files[n].ID)
		return err
	})
	return f
}
