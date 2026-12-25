package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/db"
)

// Restore spielt ein geprüftes Archiv in eine leere Datenbank ein und hebt sie
// danach auf den aktuellen Schemastand. pool gehört der normalen Anwendungsrolle:
// Sie legt das Schema an und ist damit Eigentümerin, ein Superuser ist nicht
// nötig. migrationsDir enthält mindestens die Migrationen des Backups.
//
// Die Daten kommen in einer Transaktion: Weicht etwas vom Manifest ab, bleibt nur
// das leere Schema zurück.
func Restore(ctx context.Context, pool *db.Pool, a *Archive, migrationsDir string) error {
	bypass, err := pool.BypassesRLS(ctx)
	if err != nil {
		return err
	}
	if bypass {
		return errors.New("TALVIX_DB_DSN zeigt auf eine Rolle mit SUPERUSER oder BYPASSRLS; der Restore braucht die normale Anwendungsrolle, der die Datenbank gehört (docs/BACKUP.md)")
	}
	if err := checkEmpty(ctx, pool); err != nil {
		return err
	}
	m := a.Manifest
	if err := db.Migrate(ctx, pool, migrationsDir, m.SchemaVersion); err != nil {
		return fmt.Errorf("schema auf Stand %d anlegen: %w", m.SchemaVersion, err)
	}
	if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return load(ctx, tx, a) }); err != nil {
		return fmt.Errorf("daten einspielen (nichts übernommen, Datenbank vor dem nächsten Versuch neu anlegen): %w", err)
	}
	if err := db.Migrate(ctx, pool, migrationsDir, 0); err != nil {
		return fmt.Errorf("die Daten sind vollständig eingespielt, aber die Migration auf den aktuellen Stand scheiterte: %w", err)
	}
	// Ohne Statistik plant PostgreSQL die ersten Abfragen schlecht.
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `SET LOCAL statement_timeout = 0; SET LOCAL client_min_messages = error; ANALYZE`)
		return err
	})
}

// checkEmpty verlangt eine Datenbank ohne eigene Tabellen, Sichten, Sequenzen,
// Typen und Funktionen.
func checkEmpty(ctx context.Context, pool *db.Pool) error {
	var name string
	var n int
	if err := pool.QueryRow(ctx, `
		WITH own AS (SELECT oid FROM pg_namespace WHERE nspname <> 'information_schema' AND nspname !~ '^pg_'),
		     obj AS (SELECT 'pg_class'::regclass AS class, oid FROM pg_class WHERE relnamespace IN (SELECT oid FROM own)
		             UNION ALL SELECT 'pg_proc'::regclass, oid FROM pg_proc WHERE pronamespace IN (SELECT oid FROM own)
		             UNION ALL SELECT 'pg_type'::regclass, oid FROM pg_type WHERE typnamespace IN (SELECT oid FROM own))
		SELECT current_database(), count(*) FROM obj
		WHERE NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = obj.class AND d.objid = obj.oid AND d.deptype = 'e')`).
		Scan(&name, &n); err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("datenbank %q ist nicht leer; der Restore überschreibt nie und braucht eine neu angelegte Datenbank (docs/BACKUP.md)", name)
	}
	return nil
}

// guard ist eine Schutzvorrichtung des Schemas, die das Laden zeitweise löst.
type guard struct{ open, restore string }

// loadGuards liefert FORCE RLS, Trigger und Fremdschlüssel samt ihrem
// Ausgangszustand. Trigger ruhen, damit gesicherte Zeilen unverändert ankommen.
// Fremdschlüssel bleiben aktiv, prüfen aber erst am Ende: So sind Reihenfolge,
// Selbstbezüge und Zyklen egal.
func loadGuards(ctx context.Context, tx pgx.Tx) ([]guard, error) {
	rows, err := tx.Query(ctx, `
		SELECT format('ALTER TABLE %s NO FORCE ROW LEVEL SECURITY', c.oid::regclass),
		       format('ALTER TABLE %s FORCE ROW LEVEL SECURITY', c.oid::regclass)
		FROM pg_class c WHERE c.relkind IN ('r','p') AND c.relnamespace = 'public'::regnamespace AND c.relforcerowsecurity
		UNION ALL
		SELECT format('ALTER TABLE %s DISABLE TRIGGER %I', c.oid::regclass, t.tgname),
		       format('ALTER TABLE %s ENABLE %s TRIGGER %I', c.oid::regclass, CASE t.tgenabled WHEN 'A' THEN 'ALWAYS' WHEN 'R' THEN 'REPLICA' ELSE '' END, t.tgname)
		FROM pg_trigger t JOIN pg_class c ON c.oid = t.tgrelid
		WHERE NOT t.tgisinternal AND t.tgenabled <> 'D' AND t.tgparentid = 0 AND c.relnamespace = 'public'::regnamespace
		UNION ALL
		SELECT format('ALTER TABLE %s ALTER CONSTRAINT %I DEFERRABLE INITIALLY DEFERRED', c.oid::regclass, k.conname),
		       format('ALTER TABLE %s ALTER CONSTRAINT %I %s', c.oid::regclass, k.conname, CASE
		           WHEN NOT k.condeferrable THEN 'NOT DEFERRABLE' WHEN k.condeferred THEN 'DEFERRABLE INITIALLY DEFERRED'
		           ELSE 'DEFERRABLE INITIALLY IMMEDIATE' END)
		FROM pg_constraint k JOIN pg_class c ON c.oid = k.conrelid
		WHERE k.contype = 'f' AND k.conparentid = 0 AND c.relnamespace = 'public'::regnamespace`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (g guard, err error) {
		err = row.Scan(&g.open, &g.restore)
		return g, err
	})
}

func load(ctx context.Context, tx pgx.Tx, a *Archive) error {
	m := a.Manifest
	if _, err := tx.Exec(ctx, sessionSettings); err != nil {
		return err
	}
	tables, err := checkSchema(ctx, tx, m)
	if err != nil {
		return err
	}
	guards, err := loadGuards(ctx, tx)
	if err != nil {
		return err
	}
	for _, g := range guards {
		if _, err := tx.Exec(ctx, g.open); err != nil {
			return fmt.Errorf("%s: %w", g.open, err)
		}
	}
	names := make([]string, len(tables))
	for i, t := range tables {
		names[i] = ident(t.Name)
	}
	list := strings.Join(names, ", ")
	if _, err := tx.Exec(ctx, `LOCK TABLE `+list+` IN ACCESS EXCLUSIVE MODE`); err != nil {
		return err
	}
	// Startet nebenher ein Server, könnte er schon einen Mandanten angelegt haben.
	var used bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.tenant)`).Scan(&used); err != nil {
		return err
	}
	if used {
		return errors.New("in der Datenbank arbeitet schon ein Server, bitte zuerst stoppen")
	}
	// Vorgabezeilen, die eine Migration selbst einträgt, stehen auch im Backup.
	if _, err := tx.Exec(ctx, `TRUNCATE `+list); err != nil {
		return err
	}
	for _, t := range m.Tables {
		if err := a.copyIn(ctx, tx, t); err != nil {
			return err
		}
	}
	// Prüft alle Fremdschlüssel; danach lassen sich die Tabellen wieder ändern.
	if _, err := tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
		return fmt.Errorf("fremdschlüssel: %w", err)
	}
	for _, s := range m.Sequences {
		if _, err := tx.Exec(ctx, `SELECT setval($1::text::regclass, $2, $3)`, ident(s.Name), s.LastValue, s.IsCalled); err != nil {
			return fmt.Errorf("sequenz %s: %w", s.Name, err)
		}
	}
	if err := compare(ctx, tx, m); err != nil {
		return err
	}
	for _, g := range guards {
		if _, err := tx.Exec(ctx, g.restore); err != nil {
			return fmt.Errorf("%s: %w", g.restore, err)
		}
	}
	after, err := loadGuards(ctx, tx)
	if err != nil {
		return err
	}
	if !sameGuards(guards, after) {
		return errors.New("trigger, Fremdschlüssel oder Row-Level Security sind nicht wieder im Ausgangszustand")
	}
	return nil
}

func sameGuards(a, b []guard) bool {
	key := func(gs []guard) []string {
		out := make([]string, len(gs))
		for i, g := range gs {
			out[i] = g.restore
		}
		slices.Sort(out)
		return out
	}
	return slices.Equal(key(a), key(b))
}

// checkSchema vergleicht das frisch angelegte Schema mit dem gesicherten.
func checkSchema(ctx context.Context, tx pgx.Tx, m *Manifest) ([]Table, error) {
	applied, err := appliedMigrations(ctx, tx)
	if err != nil {
		return nil, err
	}
	if !slices.Equal(applied, m.Migrations) {
		return nil, fmt.Errorf("migrationen passen nicht: im Backup %v, hier %v", m.Migrations, applied)
	}
	tables, err := loadTables(ctx, tx)
	if err != nil {
		return nil, err
	}
	if len(tables) != len(m.Tables) {
		return nil, fmt.Errorf("backup hat %d Tabellen, das Schema %d", len(m.Tables), len(tables))
	}
	for i, t := range tables {
		if t.Name != m.Tables[i].Name || !t.sameColumns(m.Tables[i]) {
			return nil, fmt.Errorf("tabelle %s ist im Backup anders aufgebaut", t.Name)
		}
	}
	seqs, err := loadSequences(ctx, tx)
	if err != nil {
		return nil, err
	}
	if !slices.EqualFunc(seqs, m.Sequences, func(a, b Sequence) bool { return a.Name == b.Name }) {
		return nil, errors.New("backup und Schema haben verschiedene Sequenzen")
	}
	return tables, nil
}

func (a *Archive) copyIn(ctx context.Context, tx pgx.Tx, t Table) error {
	r, err := a.entries[t.File].Open()
	if err != nil {
		return err
	}
	defer r.Close()
	// COPY übernimmt auch Werte für GENERATED ALWAYS AS IDENTITY.
	tag, err := tx.Conn().PgConn().CopyFrom(ctx, r, fmt.Sprintf(`COPY %s (%s) FROM STDIN`, ident(t.Name), t.columnList()))
	if err != nil {
		return fmt.Errorf("tabelle %s: %w", t.Name, err)
	}
	if tag.RowsAffected() != t.Rows {
		return fmt.Errorf("tabelle %s: %d Zeilen geladen, erwartet %d", t.Name, tag.RowsAffected(), t.Rows)
	}
	return nil
}

// compare liest die geladenen Daten zurück und vergleicht sie mit dem Manifest.
func compare(ctx context.Context, tx pgx.Tx, m *Manifest) error {
	tables, err := loadTables(ctx, tx)
	if err != nil {
		return err
	}
	for i, t := range tables {
		want := m.Tables[i]
		t.Columns = want.Columns // Reihenfolge des Backups
		rows, size, sum, err := t.copyOut(ctx, tx, io.Discard)
		if err != nil {
			return err
		}
		if rows != want.Rows || size != want.Bytes || sum != want.SHA256 {
			return fmt.Errorf("tabelle %s: geladene Daten weichen vom Backup ab", t.Name)
		}
	}
	seqs, err := loadSequences(ctx, tx)
	if err != nil {
		return err
	}
	if !slices.Equal(seqs, m.Sequences) {
		return errors.New("sequenzstände weichen vom Backup ab")
	}
	got, err := verifyAudit(ctx, tx)
	if err != nil {
		return err
	}
	if !slices.Equal(got, m.Audit) {
		return errors.New("prüfung der Audit-Ketten ergibt etwas anderes als beim Backup")
	}
	return nil
}
