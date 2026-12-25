package backup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/db"
)

const (
	Ext        = ".tvxbak"
	nameLayout = "20060102T150405Z"
	// minSchema: Erst Migration 00005 macht die Audit-Kette nachrechenbar.
	minSchema = 5
)

var namePattern = regexp.MustCompile(`^talvix-\d{8}T\d{6}Z\.tvxbak$`)

type Options struct {
	Dir        string
	Keep       int // so viele Backups im Ordner behalten, 0 = alle
	AppVersion string
	now        func() time.Time
}

// Result beschreibt ein fertiges, bereits vollständig gegengelesenes Backup.
type Result struct {
	Path     string
	Size     int64
	Archive  *Archive // geschlossen, nur Manifest und Summen
	Removed  []string
	Warnings []string
}

// Create sichert die Datenbank nach dir/talvix-<UTC-Zeit>.tvxbak. Die Rolle des
// Pools muss alle Mandanten sehen (SUPERUSER oder BYPASSRLS).
func Create(ctx context.Context, pool *db.Pool, opt Options) (*Result, error) {
	bypass, err := pool.BypassesRLS(ctx)
	if err != nil {
		return nil, err
	}
	if !bypass {
		return nil, errors.New("die DB-Rolle sieht wegen Row-Level Security nicht alle Mandanten, das Backup wäre leer: TALVIX_DB_ADMIN_DSN auf eine Rolle mit BYPASSRLS oder SUPERUSER setzen (docs/BACKUP.md)")
	}
	if opt.Keep < 0 {
		return nil, errors.New("--keep darf nicht negativ sein")
	}
	if opt.now == nil {
		opt.now = time.Now
	}
	if err := os.MkdirAll(opt.Dir, 0o700); err != nil {
		return nil, err
	}
	now := opt.now().UTC().Truncate(time.Second)
	path := filepath.Join(opt.Dir, "talvix-"+now.Format(nameLayout)+Ext)
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s ist schon vorhanden und wird nicht überschrieben", path)
	}
	part := path + ".part"
	f, err := os.OpenFile(part, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	keepPart := false
	defer func() {
		f.Close()
		if !keepPart {
			os.Remove(part)
		}
	}()
	m, err := dump(ctx, pool, f, now)
	if err != nil {
		return nil, err
	}
	m.AppVersion = opt.AppVersion
	w := m.writer
	if err := w.finish(&m.Manifest); err != nil {
		return nil, fmt.Errorf("backup schreiben: %w", err)
	}
	// Gegenlesen, bevor die Datei ihren endgültigen Namen bekommt.
	a, err := verify(f)
	if err != nil {
		return nil, fmt.Errorf("gegenlesen: %w", err)
	}
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	if err := publish(part, path); err != nil {
		return nil, err
	}
	keepPart = true // umbenannt
	res := &Result{Path: path, Size: st.Size(), Archive: a}
	for _, s := range m.Audit {
		if s.BrokenID != 0 {
			res.Warnings = append(res.Warnings, fmt.Sprintf("mandant %s: Audit-Kette ist bereits in der Datenbank bei Eintrag %d unterbrochen", s.Tenant, s.BrokenID))
		}
	}
	if opt.Keep > 0 {
		removed, err := prune(opt.Dir, opt.Keep)
		res.Removed = removed
		if err != nil {
			return res, fmt.Errorf("backup ist fertig (%s), aber alte Backups ließen sich nicht löschen: %w", path, err)
		}
	}
	return res, nil
}

// publish gibt der fertigen Datei ihren Namen, ohne eine vorhandene zu ersetzen.
func publish(part, path string) error {
	err := os.Link(part, path)
	switch {
	case err == nil:
		err = os.Remove(part)
	case errors.Is(err, fs.ErrExist):
		return fmt.Errorf("%s ist schon vorhanden und wird nicht überschrieben", path)
	default: // Dateisystem ohne Hardlinks
		if _, statErr := os.Lstat(path); !errors.Is(statErr, fs.ErrNotExist) {
			return fmt.Errorf("%s ist schon vorhanden und wird nicht überschrieben", path)
		}
		err = os.Rename(part, path)
	}
	if err != nil {
		return err
	}
	// Auch den Verzeichniseintrag sichern; Windows kann Ordner nicht synchronisieren.
	if d, err := os.Open(filepath.Dir(path)); err == nil {
		_ = d.Sync()
		d.Close()
	}
	return nil
}

// prune löscht die ältesten Backups. Angefasst werden nur normale Dateien, die
// nach Name und Inhalt von diesem Befehl stammen.
func prune(dir string, keep int) (removed []string, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var own []string
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		if e.Type().IsRegular() && namePattern.MatchString(e.Name()) && isBackup(path) {
			own = append(own, path)
		}
	}
	slices.Sort(own) // der Name enthält die Zeit
	for len(own) > keep {
		if err := os.Remove(own[0]); err != nil {
			return removed, err
		}
		removed = append(removed, own[0])
		own = own[1:]
	}
	return removed, nil
}

func isBackup(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return false
	}
	_, ok := hasTrailer(f, st.Size())
	return ok
}

type dumped struct {
	Manifest
	writer *archiveWriter
}

// dump schreibt alle Tabellen aus einem einzigen Schnappschuss.
func dump(ctx context.Context, pool *db.Pool, f *os.File, now time.Time) (*dumped, error) {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Release()
	// Keine Migration zwischen Schnappschuss und Tabellensperren; danach hält
	// ACCESS SHARE nur Schemaänderungen auf, der Betrieb läuft weiter.
	var free bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock_shared($1)`, db.MigrationLockID).Scan(&free); err != nil {
		return nil, err
	}
	if !free {
		return nil, errors.New("gerade läuft eine Migration, bitte danach erneut versuchen")
	}
	unlock := func() error {
		_, err := conn.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock_shared($1)`, db.MigrationLockID)
		return err
	}
	locked := true
	defer func() {
		if locked {
			_ = unlock()
		}
	}()
	d := &dumped{writer: newArchiveWriter(f, now)}
	d.Format, d.Product, d.CreatedAt = formatVersion, product, now
	err = pgx.BeginTxFunc(ctx, conn, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, sessionSettings); err != nil {
			return err
		}
		var isTalvix bool
		if err := tx.QueryRow(ctx, `SELECT current_database(), current_setting('server_version'),
			to_regclass('public.`+gooseTable+`') IS NOT NULL AND to_regclass('public.tenant') IS NOT NULL`).
			Scan(&d.Database, &d.PostgresVersion, &isTalvix); err != nil {
			return err
		}
		if !isTalvix {
			return fmt.Errorf("datenbank %q enthält kein TALVIX-Schema", d.Database)
		}
		tables, err := loadTables(ctx, tx)
		if err != nil {
			return err
		}
		names := make([]string, len(tables))
		for i, t := range tables {
			names[i] = ident(t.Name)
		}
		if _, err := tx.Exec(ctx, `LOCK TABLE `+strings.Join(names, ", ")+` IN ACCESS SHARE MODE`); err != nil {
			return fmt.Errorf("tabellen sperren: %w", err)
		}
		locked = false
		if err := unlock(); err != nil {
			return err
		}
		if d.Migrations, err = appliedMigrations(ctx, tx); err != nil {
			return err
		}
		if len(d.Migrations) == 0 || slices.Max(d.Migrations) < minSchema {
			return fmt.Errorf("schemastand ist älter als %d, bitte zuerst 'migrate' ausführen", minSchema)
		}
		d.SchemaVersion = slices.Max(d.Migrations)
		if err := warnForeign(ctx, tx); err != nil {
			return err
		}
		if d.Audit, err = verifyAudit(ctx, tx); err != nil {
			return err
		}
		for i := range tables {
			t := &tables[i]
			t.File = fmt.Sprintf("data/%04d.copy", i+1)
			e, err := d.writer.entry(t.File)
			if err != nil {
				return err
			}
			if t.Rows, t.Bytes, t.SHA256, err = t.copyOut(ctx, tx, e); err != nil {
				return err
			}
		}
		d.Tables = tables
		// Sequenzen kennen keinen Schnappschuss. Zuletzt gelesen, liegen sie nie
		// hinter den gesicherten Zeilen.
		d.Sequences, err = loadSequences(ctx, tx)
		return err
	})
	if err != nil {
		return nil, err
	}
	return d, nil
}

// warnForeign meldet Daten, die das Backup nicht enthält.
func warnForeign(ctx context.Context, tx pgx.Tx) error {
	var n int
	var names string
	if err := tx.QueryRow(ctx, `SELECT count(*), coalesce(string_agg(c.oid::regclass::text, ', '), '') FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE (c.relkind = 'r' AND n.nspname <> 'public' OR c.relkind = 'm')
		  AND n.nspname <> 'information_schema' AND n.nspname !~ '^pg_' AND `+notExtension).Scan(&n, &names); err != nil {
		return err
	}
	if n > 0 {
		log.Printf("WARNUNG: nicht im Backup, da nicht Teil von TALVIX: %s", names)
	}
	return nil
}
