package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"

	"github.com/talvix/server/internal/backup"
	"github.com/talvix/server/internal/db"
)

// version setzt der Docker-Build (-ldflags); sie steht nur zur Auskunft im Backup.
var version = "dev"

func parseFlags(fs *flag.FlagSet, args []string, positional int, usage string) error {
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%w (Aufruf: server %s)", err, usage)
	}
	if fs.NArg() != positional {
		return fmt.Errorf("aufruf: server %s", usage)
	}
	return nil
}

func backupCmd(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("backup", flag.ContinueOnError)
	dir := fs.String("dir", "backups", "")
	keep := fs.Int("keep", 0, "")
	if err := parseFlags(fs, args, 0, "backup [--dir ORDNER] [--keep ANZAHL]"); err != nil {
		return err
	}
	dsn := os.Getenv("TALVIX_DB_ADMIN_DSN")
	if dsn == "" {
		dsn = os.Getenv("TALVIX_DB_DSN")
	}
	if dsn == "" {
		return errors.New("TALVIX_DB_ADMIN_DSN fehlt")
	}
	pool, err := db.Open(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	res, err := backup.Create(ctx, pool, backup.Options{Dir: *dir, Keep: *keep, AppVersion: version})
	if res != nil {
		log.Printf("backup erstellt und gegengelesen: %s (%d Bytes)", res.Path, res.Size)
		logArchive(res.Archive)
		for _, w := range res.Warnings {
			log.Printf("WARNUNG: %s", w)
		}
		for _, p := range res.Removed {
			log.Printf("altes Backup gelöscht: %s", p)
		}
	}
	return err
}

func backupVerifyCmd(args []string) error {
	fs := flag.NewFlagSet("backup-verify", flag.ContinueOnError)
	if err := parseFlags(fs, args, 1, "backup-verify DATEI"); err != nil {
		return err
	}
	a, err := backup.Open(fs.Arg(0))
	if err != nil {
		return err
	}
	defer a.Close()
	log.Printf("backup ist vollständig und unverändert: %s", fs.Arg(0))
	logArchive(a)
	return nil
}

func restoreCmd(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	if err := parseFlags(fs, args, 1, "restore DATEI"); err != nil {
		return err
	}
	a, err := backup.Open(fs.Arg(0)) // vollständig prüfen, bevor die Datenbank berührt wird
	if err != nil {
		return err
	}
	defer a.Close()
	logArchive(a)
	cfg, pool, err := load(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := backup.Restore(ctx, pool, a, cfg.MigrationsDir); err != nil {
		return err
	}
	for _, s := range a.Manifest.Audit {
		if s.BrokenID != 0 {
			log.Printf("WARNUNG: mandant %s: Audit-Kette war schon beim Backup bei Eintrag %d unterbrochen", s.Tenant, s.BrokenID)
		}
	}
	log.Printf("restore abgeschlossen: Zeilen, Prüfsummen, Fremdschlüssel und Audit-Ketten stimmen mit dem Backup überein")
	return nil
}

func logArchive(a *backup.Archive) {
	m := a.Manifest
	log.Printf("stand %s, TALVIX %s, Schema %d: %d Tabellen, %d Zeilen, %d Mandanten, %d Dateien; Prüfsumme %s",
		m.CreatedAt.Format("2006-01-02 15:04:05 MST"), m.AppVersion, m.SchemaVersion, len(m.Tables), m.Rows(), len(m.Audit), a.Files, a.Sum)
}
