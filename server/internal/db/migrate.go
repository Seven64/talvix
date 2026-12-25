package db

import (
	"context"
	"log"
	"os"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

// MigrationLockID ist die Advisory-Sperre, unter der Migrate läuft.
const MigrationLockID = lock.DefaultLockID

// Migrate führt die goose-Migrationen aus dir bis einschließlich target aus
// (0 = alle). Eine Advisory-Sperre serialisiert gleichzeitig startende
// Instanzen (Replicas, serve + bootstrap).
func Migrate(ctx context.Context, pool *Pool, dir string, target int64) error {
	connCfg := pool.Config().ConnConfig.Copy()
	connCfg.RuntimeParams["statement_timeout"] = "0" // Schemaänderungen dürfen dauern
	sqlDB := stdlib.OpenDB(*connCfg)
	defer sqlDB.Close()
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(dir), goose.WithSessionLocker(locker))
	if err != nil {
		return err
	}
	var results []*goose.MigrationResult
	if target == 0 {
		results, err = provider.Up(ctx)
	} else {
		results, err = provider.UpTo(ctx, target)
	}
	for _, r := range results {
		log.Printf("migration: %s", r)
	}
	return err
}
