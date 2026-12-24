// TALVIX-Server (Arbeitsname). Befehle: serve (Default), migrate, healthcheck, bootstrap, audit-verify.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/talvix/server/internal/api"
	"github.com/talvix/server/internal/audit"
	"github.com/talvix/server/internal/authn"
	"github.com/talvix/server/internal/config"
	"github.com/talvix/server/internal/db"
	"github.com/talvix/server/internal/modules"
	"github.com/talvix/server/internal/modules/roles"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		log.Fatalf("server: %v", err)
	}
}

func run(ctx context.Context) error {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "healthcheck":
		return healthcheck(ctx)
	case "migrate":
		return migrateCmd(ctx)
	case "bootstrap":
		return bootstrap(ctx)
	case "audit-verify":
		return auditVerify(ctx)
	case "serve":
		return serve(ctx)
	default:
		return fmt.Errorf("unbekannter Befehl: %s", cmd)
	}
}

func load(ctx context.Context) (config.Config, *db.Pool, error) {
	cfg, err := config.Load()
	if err != nil {
		return cfg, nil, err
	}
	pool, err := db.Open(ctx, cfg.DBDSN)
	if err != nil {
		return cfg, nil, err
	}
	return cfg, pool, nil
}

// runMigrations führt die goose-Migrationen aus. Eine Advisory-Sperre
// serialisiert gleichzeitig startende Instanzen (Replicas, serve + bootstrap).
func runMigrations(ctx context.Context, cfg config.Config, pool *db.Pool) error {
	connCfg := pool.Config().ConnConfig.Copy()
	connCfg.RuntimeParams["statement_timeout"] = "0" // Schemaänderungen dürfen dauern
	sqlDB := stdlib.OpenDB(*connCfg)
	defer sqlDB.Close()
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(cfg.MigrationsDir),
		goose.WithSessionLocker(locker))
	if err != nil {
		return err
	}
	results, err := provider.Up(ctx)
	for _, r := range results {
		log.Printf("migration: %s", r)
	}
	return err
}

// checkRLS warnt (oder verweigert bei TALVIX_REQUIRE_RLS den Start), wenn die
// DB-Rolle Row-Level Security umgeht: Dann trennt nur noch der Anwendungscode
// die Mandanten.
func checkRLS(ctx context.Context, cfg config.Config, pool *db.Pool) error {
	bypass, err := pool.BypassesRLS(ctx)
	if err != nil {
		return fmt.Errorf("RLS-Prüfung: %w", err)
	}
	if !bypass {
		return nil
	}
	const msg = "die DB-Rolle umgeht Row-Level Security (SUPERUSER/BYPASSRLS), die Mandantentrennung in der Datenbank ist wirkungslos — siehe docs/RUNBOOK.md, Abschnitt Datenbankrolle"
	if cfg.RequireRLS {
		return errors.New(msg)
	}
	log.Printf("WARNUNG: %s", msg)
	return nil
}

func migrateCmd(ctx context.Context) error {
	cfg, pool, err := load(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()
	return runMigrations(ctx, cfg, pool)
}

func serve(ctx context.Context) error {
	cfg, pool, err := load(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := runMigrations(ctx, cfg, pool); err != nil {
		return fmt.Errorf("migration: %w", err)
	}
	if err := checkRLS(ctx, cfg, pool); err != nil {
		return err
	}
	if os.Getenv("TALVIX_MFA_SECRET") == "" {
		log.Printf("WARNUNG: TALVIX_MFA_SECRET fehlt — 2FA-/OIDC-Anmeldungen überleben keinen Neustart und keinen Instanzwechsel")
	}

	handler := api.New(cfg, pool)
	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second, // Connector-Läufe heben es für sich auf
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("server lauscht auf %s", cfg.HTTPAddr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		log.Printf("shutdown-signal empfangen, fahre herunter …")
		return shutdown(srv, handler)
	}
}

// shutdown beendet den Server geordnet: WebSockets schließen (Sperren frei),
// laufende Requests abwarten, danach Hintergrundarbeit abbrechen.
func shutdown(srv *http.Server, handler *api.Server) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	wsErr := handler.ShutdownWS(ctx)

	graceCtx, graceCancel := context.WithTimeout(ctx, 8*time.Second)
	defer graceCancel()
	httpErr := srv.Shutdown(graceCtx)

	bgErr := handler.Close(ctx) // bricht auch noch laufende Connector-Requests ab
	if httpErr != nil {
		httpErr = srv.Shutdown(ctx)
	}
	return errors.Join(wsErr, httpErr, bgErr)
}

// auditVerify rechnet die Audit-Ketten aller Mandanten nach; Exit-Code 1 bei
// einer unterbrochenen Kette.
func auditVerify(ctx context.Context) error {
	_, pool, err := load(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()
	rows, err := pool.Query(ctx, `SELECT id FROM tenant ORDER BY name`)
	if err != nil {
		return err
	}
	tenants, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	broken := 0
	for _, id := range tenants {
		var res audit.VerifyResult
		if err := pool.WithTenant(ctx, id, func(tx pgx.Tx) error {
			var err error
			res, err = audit.Verify(ctx, tx, id)
			return err
		}); err != nil {
			return fmt.Errorf("mandant %s: %w", id, err)
		}
		if res.BrokenID != 0 {
			broken++
			log.Printf("mandant %s: FEHLER bei Eintrag %d: %s", id, res.BrokenID, res.Reason)
			continue
		}
		log.Printf("mandant %s: ok, %d Einträge (%d Altbestand, nur Verkettung geprüft)", id, res.Checked, res.Legacy)
	}
	if broken > 0 {
		return fmt.Errorf("audit-kette bei %d Mandant(en) unterbrochen", broken)
	}
	return nil
}

func healthcheck(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	addr := cfg.HTTPAddr
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	url := "http://" + addr + "/healthz"
	client := &http.Client{Timeout: 3 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New("healthcheck: Status " + resp.Status)
	}
	return nil
}

// bootstrap legt (idempotent) Mandant, ersten Admin-Benutzer, die Vorlagenrollen und die Rolle
// FULL_ACCESS mit den user/*-Berechtigungen (create/lock) an — sonst ist ein
// frisch installiertes System nicht nutzbar (Henne-Ei-Problem).
// Umgebungsvariablen: TALVIX_BOOTSTRAP_TENANT (Default DEMO),
// TALVIX_BOOTSTRAP_USERNAME (Default admin), TALVIX_BOOTSTRAP_PASSWORD (Pflicht, ≥ 8 Zeichen).
func bootstrap(ctx context.Context) error {
	cfg, pool, err := load(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := runMigrations(ctx, cfg, pool); err != nil {
		return fmt.Errorf("migration: %w", err)
	}

	tenantName := envOr("TALVIX_BOOTSTRAP_TENANT", "DEMO")
	username := envOr("TALVIX_BOOTSTRAP_USERNAME", "admin")
	password := os.Getenv("TALVIX_BOOTSTRAP_PASSWORD")
	if len(password) < 8 {
		return fmt.Errorf("TALVIX_BOOTSTRAP_PASSWORD ist Pflicht (mindestens 8 Zeichen)")
	}
	hash, err := authn.HashPassword(password, cfg.BcryptCost)
	if err != nil {
		return err
	}

	var tenantID, userID uuid.UUID
	err = pool.QueryRow(ctx, `
		INSERT INTO tenant (name) VALUES ($1)
		ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
		RETURNING id`, tenantName).Scan(&tenantID)
	if err != nil {
		return fmt.Errorf("bootstrap tenant: %w", err)
	}

	err = pool.WithTenant(ctx, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			INSERT INTO user_account (tenant_id, username, password_hash, created_by)
			VALUES ($1, $2, $3, 'bootstrap')
			ON CONFLICT (tenant_id, username) DO NOTHING
			RETURNING id`, tenantID, username, hash).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			err = tx.QueryRow(ctx,
				`SELECT id FROM user_account WHERE tenant_id = $1 AND username = $2`,
				tenantID, username).Scan(&userID)
		}
		if err != nil {
			return fmt.Errorf("bootstrap user: %w", err)
		}

		var roleID uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO role (tenant_id, name, description) VALUES ($1, 'FULL_ACCESS', 'Voller Zugriff (Bootstrap)')
			ON CONFLICT (tenant_id, name) DO UPDATE SET description = EXCLUDED.description
			RETURNING id`, tenantID).Scan(&roleID); err != nil {
			return fmt.Errorf("bootstrap role: %w", err)
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO role_assignment (tenant_id, user_id, role_id) VALUES ($1,$2,$3)
			 ON CONFLICT (tenant_id, user_id, role_id) DO NOTHING`,
			tenantID, userID, roleID); err != nil {
			return err
		}

		// Vollständiges Admin-Berechtigungsset für FULL_ACCESS
		// (User immer, Transaktionen/Modelle per Seed erweiterbar).
		type permSpec struct {
			objType, objName string
			activities       []string
		}
		specs := []permSpec{
			{"user", "*", []string{"create", "lock", "display", "change"}},
			{"tenant", "*", []string{"create", "display"}},
			{"role", "*", []string{"create", "display", "change"}},
			{"session", "*", []string{"display", "delete"}},
			{"audit", "*", []string{"display"}},
			{"message", "*", []string{"create", "display"}},
			{"apikey", "*", []string{"create", "display", "delete"}},
			{"webhook", "*", []string{"create", "display", "delete"}},
			{"connector", "*", []string{"create", "display", "update", "delete", "test", "run"}},
			{"transaction", "MM.PUR.001", []string{"execute"}},
			{"list", "EKPO", []string{"display"}},
		}
		for _, code := range modules.Registry(cfg).Codes() {
			specs = append(specs, permSpec{"transaction", code, []string{"execute"}})
		}
		for _, spec := range specs {
			var objID uuid.UUID
			if err := tx.QueryRow(ctx, `
				INSERT INTO perm_object (tenant_id, obj_type, obj_name) VALUES ($1, $2, $3)
				ON CONFLICT (tenant_id, obj_type, obj_name) DO UPDATE SET obj_name = EXCLUDED.obj_name
				RETURNING id`, tenantID, spec.objType, spec.objName).Scan(&objID); err != nil {
				return fmt.Errorf("bootstrap perm_object: %w", err)
			}
			for _, activity := range spec.activities {
				var actID uuid.UUID
				if err := tx.QueryRow(ctx, `
					INSERT INTO perm_activity (object_id, activity) VALUES ($1, $2)
					ON CONFLICT (object_id, activity) DO UPDATE SET activity = EXCLUDED.activity
					RETURNING id`, objID, activity).Scan(&actID); err != nil {
					return fmt.Errorf("bootstrap perm_activity: %w", err)
				}
				if _, err := tx.Exec(ctx, `
					INSERT INTO role_perm (tenant_id, role_id, object_id, activity_id) VALUES ($1,$2,$3,$4)
					ON CONFLICT (tenant_id, role_id, object_id, activity_id) DO NOTHING`,
					tenantID, roleID, objID, actID); err != nil {
					return err
				}
			}
		}
		return roles.Ensure(ctx, tx, tenantID, "bootstrap", modules.Registry(cfg).Codes())
	})
	if err != nil {
		return err
	}
	log.Printf("bootstrap ok: tenant=%s (%s) user=%s (%s)", tenantName, tenantID, username, userID)
	return nil
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
