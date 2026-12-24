// Package db kapselt den PostgreSQL-Zugriff: Connection-Pool, Mandanten-Kontext
// (Row-Level Security, ADR-0003) und Transaktions-Helfer.
package db

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Pool ist der gemeinsame Connection-Pool.
type Pool struct {
	*pgxpool.Pool
}

// QueryRow executes a query that returns at most one row.
func (p *Pool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return p.Pool.QueryRow(ctx, sql, args...)
}

// Exec executes a query without returning any rows.
func (p *Pool) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return p.Pool.Exec(ctx, sql, args...)
}

// Querier is a generic interface for query execution (pgx.Tx, pgxpool.Pool, pgx.Conn, etc.)
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Open erstellt den Pool.
func Open(ctx context.Context, dsn string) (*Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("pgxpool: %w", err)
	}
	// Vorgaben gegen hängende Datenbanken; Werte in der DSN haben Vorrang.
	if cfg.ConnConfig.ConnectTimeout == 0 {
		cfg.ConnConfig.ConnectTimeout = 5 * time.Second
	}
	if _, ok := cfg.ConnConfig.RuntimeParams["statement_timeout"]; !ok {
		cfg.ConnConfig.RuntimeParams["statement_timeout"] = "30000"
	}
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("pgxpool: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := p.Ping(pingCtx); err != nil {
		p.Close()
		return nil, fmt.Errorf("db ping: %w", err)
	}
	return &Pool{p}, nil
}

// BypassesRLS meldet, ob die verbundene Rolle Row-Level Security umgeht
// (Superuser oder BYPASSRLS). Dann ist die Mandantentrennung in der DB wirkungslos.
func (p *Pool) BypassesRLS(ctx context.Context) (bool, error) {
	var bypass bool
	err := p.QueryRow(ctx, `SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&bypass)
	return bypass, err
}

// WithTenant führt fn in einer Transaktion aus, in der app.tenant_id gesetzt ist.
// RLS-Policies greifen damit auf allen Anwendungs-Tabellen (ADR-0003).
// Der Mandantenwert wird parametrisiert per set_config gesetzt (kein String-Interpolieren)
// und muss gesetzt sein — eine Nil-UUID würde sonst still zu leeren Ergebnissen führen.
func (p *Pool) WithTenant(ctx context.Context, tenantID uuid.UUID, fn func(pgx.Tx) error) error {
	if tenantID == uuid.Nil {
		return fmt.Errorf("WithTenant: tenant_id fehlt")
	}
	return pgx.BeginTxFunc(ctx, p.Pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenantID.String()); err != nil {
			return fmt.Errorf("set tenant: %w", err)
		}
		return fn(tx)
	})
}
