// Connector-Verwaltung: Katalog, Konfigurationen (CRUD, keine Klartext-Secrets),
// Verbindungstest, Läufe mit Dry-Run + Staging, Zeitplan-Scheduler.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/audit"
	conn "github.com/talvix/server/internal/connector"
	"github.com/talvix/server/internal/i18n"
)

const (
	connectorRunTimeout = 120 * time.Second
	// systemRun kennzeichnet geplante Läufe ohne Benutzer (keine Rechteprüfung).
	systemRun = ""
)

func (s *Server) registerConnectors() {
	s.mux.HandleFunc("GET /api/v1/admin/connectors/catalog", RequireAuth(s.pool, s.connectorCatalog))
	s.mux.HandleFunc("GET /api/v1/admin/connectors", RequireAuth(s.pool, s.listConnectors))
	s.mux.HandleFunc("POST /api/v1/admin/connectors", RequireAuth(s.pool, s.createConnector))
	s.mux.HandleFunc("GET /api/v1/admin/connectors/{id}", RequireAuth(s.pool, s.getConnector))
	s.mux.HandleFunc("PATCH /api/v1/admin/connectors/{id}", RequireAuth(s.pool, s.updateConnector))
	s.mux.HandleFunc("DELETE /api/v1/admin/connectors/{id}", RequireAuth(s.pool, s.deleteConnector))
	s.mux.HandleFunc("POST /api/v1/admin/connectors/{id}/test", RequireAuth(s.pool, s.testConnector))
	s.mux.HandleFunc("POST /api/v1/admin/connectors/{id}/run", RequireAuth(s.pool, s.runConnector))
	s.mux.HandleFunc("GET /api/v1/admin/connectors/{id}/runs", RequireAuth(s.pool, s.listConnectorRuns))
	s.mux.HandleFunc("GET /api/v1/admin/connectors/runs/{runId}/rows", RequireAuth(s.pool, s.connectorRunRows))
}

func (s *Server) connectorCatalog(w http.ResponseWriter, r *http.Request) {
	type catalogEntry struct {
		ID            string `json:"id"`
		Name          string `json:"name"`
		Description   string `json:"description"`
		Source        bool   `json:"source"`
		Sink          bool   `json:"sink"`
		ExampleConfig string `json:"example_config"`
	}
	lang := w.Header().Get("Content-Language")
	var out []catalogEntry
	for _, c := range conn.DefaultRegistry.All() {
		out = append(out, catalogEntry{
			ID: c.ID(), Name: i18n.Label(lang, c.Name()), Description: i18n.Label(lang, c.Description()),
			Source: c.IsSource(), Sink: c.IsSink(), ExampleConfig: c.ExampleConfig(),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"connectors": out})
}

type connectorRow struct {
	ID                   uuid.UUID       `json:"id"`
	ConnectorID          string          `json:"connector_id"`
	Name                 string          `json:"name"`
	Config               json.RawMessage `json:"config"`
	Mapping              json.RawMessage `json:"mapping"`
	ScheduleIntervalMins int             `json:"schedule_interval_minutes"`
	Enabled              bool            `json:"enabled"`
	LastRunAt            *time.Time      `json:"last_run_at"`
	CreatedAt            time.Time       `json:"created_at"`
	UpdatedAt            time.Time       `json:"updated_at"`
}

func scanConnectorRow(row interface{ Scan(...any) error }) (connectorRow, error) {
	var c connectorRow
	err := row.Scan(&c.ID, &c.ConnectorID, &c.Name, &c.Config, &c.Mapping, &c.ScheduleIntervalMins, &c.Enabled, &c.LastRunAt, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

const connectorSelect = `SELECT id, connector_id, name, config, mapping, schedule_interval_minutes, enabled, last_run_at, created_at, updated_at FROM connector_config`

type connectorRequest struct {
	ConnectorID  string          `json:"connector_id"`
	Name         string          `json:"name"`
	Config       json.RawMessage `json:"config"`
	Mapping      json.RawMessage `json:"mapping"`
	ScheduleMins *int            `json:"schedule_interval_minutes"`
	Enabled      *bool           `json:"enabled"`
}

func validateConnectorConfig(raw json.RawMessage) error {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return fmt.Errorf("config ist kein gültiges JSON")
	}
	if conn.ContainsPlaintextSecret(v) {
		return fmt.Errorf("config enthält Klartext-Secrets — bitte {\"$env\":\"VAR\"} oder *_env-Variablen verwenden")
	}
	return conn.ValidateSecretRefs(v)
}

func (s *Server) createConnector(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := TenantFromCtx(r.Context()), UserFromCtx(r.Context())
	var req connectorRequest
	if err := decodeLimited(w, r, &req); err != nil || strings.TrimSpace(req.Name) == "" || req.ConnectorID == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_REQUIRED", "name und connector_id sind Pflicht")
		return
	}
	if _, ok := conn.DefaultRegistry.Get(req.ConnectorID); !ok {
		writeError(w, http.StatusBadRequest, "VALIDATION_UNKNOWN_CONNECTOR", i18n.T("unbekannte connector_id: %s", req.ConnectorID))
		return
	}
	if err := validateConnectorConfig(req.Config); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_SECRET_PLAINTEXT", technical(w, err.Error()))
		return
	}
	cfgRaw := req.Config
	if len(cfgRaw) == 0 {
		cfgRaw = json.RawMessage("{}")
	}
	mapRaw := req.Mapping
	if len(mapRaw) == 0 {
		mapRaw = json.RawMessage("{}")
	}
	schedule := 0
	if req.ScheduleMins != nil {
		schedule = *req.ScheduleMins
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	var newID uuid.UUID
	err := s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "connector", "*", "create"); err != nil {
			return err
		}
		if err := tx.QueryRow(r.Context(), `
			INSERT INTO connector_config (tenant_id, connector_id, name, config, mapping, schedule_interval_minutes, enabled, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
			tenantID, req.ConnectorID, strings.TrimSpace(req.Name), cfgRaw, mapRaw, schedule, enabled, userID.String()).Scan(&newID); err != nil {
			return err
		}
		return audit.Append(r.Context(), tx, audit.Entry{
			TenantID: tenantID, Actor: userID.String(), Action: "create", ObjType: "connector", ObjID: newID.String(),
			NewValue: map[string]any{"connector_id": req.ConnectorID, "name": req.Name},
		})
	})
	if err != nil {
		permErr(w, "create-connector", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": newID.String()})
}

func (s *Server) listConnectors(w http.ResponseWriter, r *http.Request) {
	tenantID := TenantFromCtx(r.Context())
	var out []connectorRow
	err := s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "connector", "*", "display"); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), connectorSelect+` WHERE tenant_id = $1 ORDER BY name`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			c, err := scanConnectorRow(rows)
			if err != nil {
				return err
			}
			out = append(out, c)
		}
		return rows.Err()
	})
	if err != nil {
		permErr(w, "list-connectors", err)
		return
	}
	if out == nil {
		out = []connectorRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"connectors": out})
}

func (s *Server) getConnector(w http.ResponseWriter, r *http.Request) {
	tenantID := TenantFromCtx(r.Context())
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_ID", "ungültige Connector-ID")
		return
	}
	var out connectorRow
	err = s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "connector", "*", "display"); err != nil {
			return err
		}
		c, err := scanConnectorRow(tx.QueryRow(r.Context(), connectorSelect+` WHERE id = $1 AND tenant_id = $2`, id, tenantID))
		out = c
		return err
	})
	if err != nil {
		permErr(w, "get-connector", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) updateConnector(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := TenantFromCtx(r.Context()), UserFromCtx(r.Context())
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_ID", "ungültige Connector-ID")
		return
	}
	var req connectorRequest
	if err := decodeLimited(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_JSON", "ungültiger JSON-Body")
		return
	}
	if err := validateConnectorConfig(req.Config); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_SECRET_PLAINTEXT", technical(w, err.Error()))
		return
	}
	err = s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "connector", "*", "update"); err != nil {
			return err
		}
		res, err := tx.Exec(r.Context(), `
			UPDATE connector_config SET
			  config = COALESCE(NULLIF($3,'null'::jsonb), config),
			  mapping = COALESCE(NULLIF($4,'null'::jsonb), mapping),
			  schedule_interval_minutes = COALESCE($5, schedule_interval_minutes),
			  enabled = COALESCE($6, enabled),
			  name = COALESCE(NULLIF($7,''), name),
			  updated_at = now()
			WHERE id = $1 AND tenant_id = $2`,
			id, tenantID, req.Config, req.Mapping, req.ScheduleMins, req.Enabled, strings.TrimSpace(req.Name))
		if err != nil {
			return err
		}
		if res.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return audit.Append(r.Context(), tx, audit.Entry{
			TenantID: tenantID, Actor: userID.String(), Action: "update", ObjType: "connector", ObjID: id.String(),
		})
	})
	if err != nil {
		permErr(w, "update-connector", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) deleteConnector(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := TenantFromCtx(r.Context()), UserFromCtx(r.Context())
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_ID", "ungültige Connector-ID")
		return
	}
	err = s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "connector", "*", "delete"); err != nil {
			return err
		}
		res, err := tx.Exec(r.Context(), `DELETE FROM connector_config WHERE id = $1 AND tenant_id = $2`, id, tenantID)
		if err != nil {
			return err
		}
		if res.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return audit.Append(r.Context(), tx, audit.Entry{
			TenantID: tenantID, Actor: userID.String(), Action: "delete", ObjType: "connector", ObjID: id.String(),
		})
	})
	if err != nil {
		permErr(w, "delete-connector", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// loadConnector lädt Config+Mapping eines Connectors (in WithTenant-TX mit Perm-Check).
func (s *Server) loadConnector(ctx context.Context, tenantID uuid.UUID, id uuid.UUID, activity string) (connectorRow, conn.Config, map[string]string, error) {
	var row connectorRow
	err := s.pool.WithTenant(ctx, tenantID, func(tx pgx.Tx) error {
		if activity != systemRun {
			if err := CheckPermission(ctx, tx, "connector", "*", activity); err != nil {
				return err
			}
		}
		c, err := scanConnectorRow(tx.QueryRow(ctx, connectorSelect+` WHERE id = $1 AND tenant_id = $2`, id, tenantID))
		row = c
		return err
	})
	if err != nil {
		return row, nil, nil, err
	}
	cfg, err := conn.FromJSON(row.Config)
	if err != nil {
		return row, nil, nil, err
	}
	cfg, err = cfg.ResolveSecrets()
	if err != nil {
		return row, nil, nil, err
	}
	mapping := map[string]string{}
	if len(row.Mapping) > 0 {
		_ = json.Unmarshal(row.Mapping, &mapping)
	}
	return row, cfg, mapping, nil
}

func (s *Server) testConnector(w http.ResponseWriter, r *http.Request) {
	tenantID := TenantFromCtx(r.Context())
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_ID", "ungültige Connector-ID")
		return
	}
	row, cfg, _, err := s.loadConnector(r.Context(), tenantID, id, "test")
	if err != nil {
		permErr(w, "test-connector", err)
		return
	}
	c, ok := conn.DefaultRegistry.Get(row.ConnectorID)
	if !ok {
		writeError(w, http.StatusBadRequest, "VALIDATION_UNKNOWN_CONNECTOR", i18n.T("unbekannte connector_id: %s", row.ConnectorID))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := c.Test(ctx, cfg); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": technical(w, err.Error())})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) runConnector(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := TenantFromCtx(r.Context()), UserFromCtx(r.Context())
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_ID", "ungültige Connector-ID")
		return
	}
	var req struct {
		DryRun bool `json:"dry_run"`
	}
	// Body optional — aber ein fehlerhafter Body darf aus einem Dry-Run keinen
	// echten Lauf machen.
	if err := decodeLimited(w, r, &req); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_JSON", "ungültiger JSON-Body")
		return
	}
	// Läufe dauern länger als das ReadTimeout des Servers.
	_ = http.NewResponseController(w).SetReadDeadline(time.Time{})

	row, cfg, mapping, err := s.loadConnector(r.Context(), tenantID, id, "run")
	if err != nil {
		permErr(w, "run-connector-load", err)
		return
	}
	c, ok := conn.DefaultRegistry.Get(row.ConnectorID)
	if !ok {
		writeError(w, http.StatusBadRequest, "VALIDATION_UNKNOWN_CONNECTOR", i18n.T("unbekannte connector_id: %s", row.ConnectorID))
		return
	}

	// Run-Zeile anlegen
	var runID int64
	err = s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(r.Context(),
			`INSERT INTO connector_run (tenant_id, config_id, dry_run) VALUES ($1,$2,$3) RETURNING id`,
			tenantID, id, req.DryRun).Scan(&runID)
	})
	if err != nil {
		writeInternalError(w, "connector-run-create", err)
		return
	}

	finish := func(status string, seen, written int, runErr error) {
		errText := ""
		if runErr != nil {
			errText = runErr.Error()
		}
		_ = s.pool.WithTenant(context.Background(), tenantID, func(tx pgx.Tx) error {
			_, _ = tx.Exec(context.Background(),
				`UPDATE connector_run SET status=$1, rows_seen=$2, rows_written=$3, error=$4, finished_at=now() WHERE id=$5 AND tenant_id=$6`,
				status, seen, written, nullString(errText), runID, tenantID)
			_, _ = tx.Exec(context.Background(),
				`UPDATE connector_config SET last_run_at=now(), updated_at=now() WHERE id=$1 AND tenant_id=$2`, id, tenantID)
			return nil
		})
	}

	ctx, cancel := context.WithTimeout(r.Context(), connectorRunTimeout)
	defer cancel()
	defer context.AfterFunc(s.bgCtx, cancel)() // Server.Close bricht den Lauf ab

	result := conn.Result{}
	if !c.IsSource() {
		err := fmt.Errorf("connector %s ist keine Quelle", row.ConnectorID)
		finish("error", 0, 0, err)
		writeJSON(w, http.StatusOK, map[string]any{"run_id": runID, "status": "error", "error": technical(w, err.Error())})
		return
	}
	rows, err := c.Extract(ctx, cfg, conn.JobContext{DryRun: req.DryRun, Mapping: mapping})
	if err != nil {
		finish("error", 0, 0, err)
		writeJSON(w, http.StatusOK, map[string]any{"run_id": runID, "status": "error", "error": technical(w, err.Error())})
		return
	}
	rows = conn.ApplyMapping(rows, mapping, 0)
	result.RowsSeen = len(rows)

	// Ziel (optional): config.target = {"connector_id":"sink_csv","config":{...}}
	target := cfg.GetObject("target")
	written := 0
	if len(target) > 0 && !req.DryRun {
		targetID := target.GetString("connector_id", "")
		tc, ok := conn.DefaultRegistry.Get(targetID)
		if !ok || !tc.IsSink() {
			err := fmt.Errorf("unbekanntes/kein Sink-Ziel: %q", targetID)
			finish("error", result.RowsSeen, 0, err)
			writeJSON(w, http.StatusOK, map[string]any{"run_id": runID, "status": "error", "error": technical(w, err.Error())})
			return
		}
		targetCfg := target.GetObject("config")
		targetCfg, err = targetCfg.ResolveSecrets()
		if err != nil {
			finish("error", result.RowsSeen, 0, err)
			writeJSON(w, http.StatusOK, map[string]any{"run_id": runID, "status": "error", "error": technical(w, err.Error())})
			return
		}
		written, err = tc.Push(ctx, targetCfg, rows)
		if err != nil {
			finish("error", result.RowsSeen, written, err)
			writeJSON(w, http.StatusOK, map[string]any{"run_id": runID, "status": "error", "error": technical(w, err.Error()), "rows_seen": result.RowsSeen})
			return
		}
	} else if !req.DryRun {
		// Ohne Ziel: Zeilen in die Staging-Tabelle schreiben (prüfbar/exportierbar).
		if err = s.stageRows(ctx, tenantID, runID, rows); err != nil {
			finish("error", result.RowsSeen, 0, err)
			writeJSON(w, http.StatusOK, map[string]any{"run_id": runID, "status": "error", "error": technical(w, err.Error())})
			return
		}
		written = len(rows)
	}

	result.RowsWritten = written
	var preview []conn.Row
	if len(rows) > 5 {
		preview = rows[:5]
	} else {
		preview = rows
	}
	finish("ok", result.RowsSeen, written, nil)
	_ = s.pool.WithTenant(context.Background(), tenantID, func(tx pgx.Tx) error {
		return audit.Append(context.Background(), tx, audit.Entry{
			TenantID: tenantID, Actor: userID.String(), Action: "connector_run",
			ObjType: "connector", ObjID: id.String(),
			NewValue: map[string]any{"run_id": runID, "dry_run": req.DryRun, "rows_seen": result.RowsSeen, "rows_written": written},
		})
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"run_id": runID, "status": "ok", "dry_run": req.DryRun,
		"rows_seen": result.RowsSeen, "rows_written": written, "preview": preview,
	})
}

// technical übersetzt gespeicherte und durchgereichte Fehlertexte, siehe i18n.Technical.
func technical(w http.ResponseWriter, text string) string {
	return i18n.Technical(w.Header().Get("Content-Language"), text)
}

func (s *Server) listConnectorRuns(w http.ResponseWriter, r *http.Request) {
	tenantID := TenantFromCtx(r.Context())
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_ID", "ungültige Connector-ID")
		return
	}
	type runRow struct {
		ID          int64      `json:"id"`
		DryRun      bool       `json:"dry_run"`
		Status      string     `json:"status"`
		RowsSeen    int        `json:"rows_seen"`
		RowsWritten int        `json:"rows_written"`
		Error       *string    `json:"error"`
		StartedAt   time.Time  `json:"started_at"`
		FinishedAt  *time.Time `json:"finished_at"`
	}
	var runs []runRow
	err = s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "connector", "*", "display"); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), `
			SELECT id, dry_run, status, rows_seen, rows_written, error, started_at, finished_at
			FROM connector_run WHERE config_id = $1 AND tenant_id = $2 ORDER BY id DESC LIMIT 50`, id, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var row runRow
			if err := rows.Scan(&row.ID, &row.DryRun, &row.Status, &row.RowsSeen, &row.RowsWritten, &row.Error, &row.StartedAt, &row.FinishedAt); err != nil {
				return err
			}
			if row.Error != nil {
				*row.Error = technical(w, *row.Error)
			}
			runs = append(runs, row)
		}
		return rows.Err()
	})
	if err != nil {
		permErr(w, "list-connector-runs", err)
		return
	}
	if runs == nil {
		runs = []runRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func (s *Server) connectorRunRows(w http.ResponseWriter, r *http.Request) {
	tenantID := TenantFromCtx(r.Context())
	runID, err := strconv.ParseInt(r.PathValue("runId"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_ID", "ungültige Lauf-ID")
		return
	}
	limit, offset := pageParams(r, 200, 1000)
	type stageRow struct {
		RowNo int             `json:"row_no"`
		Data  json.RawMessage `json:"data"`
	}
	var out []stageRow
	err = s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "connector", "*", "display"); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(),
			`SELECT row_no, data FROM connector_stage_row WHERE run_id = $1 AND tenant_id = $2 ORDER BY row_no LIMIT $3 OFFSET $4`,
			runID, tenantID, limit, offset)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var row stageRow
			if err := rows.Scan(&row.RowNo, &row.Data); err != nil {
				return err
			}
			out = append(out, row)
		}
		return rows.Err()
	})
	if err != nil {
		permErr(w, "connector-run-rows", err)
		return
	}
	if out == nil {
		out = []stageRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": out})
}

// connectorScheduler führt fällige Connectoren periodisch aus (Intervall aus der
// Konfiguration) und räumt Verwaistes auf. Endet mit Server.Close.
func (s *Server) connectorScheduler() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.bgCtx.Done():
			return
		case <-ticker.C:
			s.runDueConnectors()
		}
	}
}

func (s *Server) runDueConnectors() {
	ctx, cancel := context.WithTimeout(s.bgCtx, 25*time.Second)
	defer cancel()
	if _, err := s.pool.Exec(ctx, `DELETE FROM session WHERE expires_at < now()`); err != nil {
		log.Printf("abgelaufene Sessions löschen: %v", err)
	}
	// Mandantenliste (tenant-Tabelle ist RLS-frei)
	rows, err := s.pool.Query(ctx, `SELECT id FROM tenant WHERE status = 'active'`)
	if err != nil {
		log.Printf("connector-scheduler: %v", err)
		return
	}
	tenantIDs, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		log.Printf("connector-scheduler: %v", err)
		return
	}
	for _, tenantID := range tenantIDs {
		due, err := s.claimDueConnectors(ctx, tenantID)
		if err != nil {
			log.Printf("connector-scheduler (Mandant %s): %v", tenantID, err)
			continue
		}
		for _, id := range due {
			s.goBackground(func() {
				runCtx, cancel := context.WithTimeout(s.bgCtx, connectorRunTimeout)
				defer cancel()
				if err := s.executeConnectorRun(runCtx, tenantID, id); err != nil {
					log.Printf("connector %s (Mandant %s): geplanter Lauf fehlgeschlagen: %v", id, tenantID, err)
				}
			})
		}
	}
}

// claimDueConnectors markiert fällige Connectoren atomar als gestartet: Mehrere
// Server-Instanzen führen denselben Lauf nicht doppelt aus, und ein
// fehlschlagender Connector wartet sein Intervall ab.
func (s *Server) claimDueConnectors(ctx context.Context, tenantID uuid.UUID) ([]uuid.UUID, error) {
	var due []uuid.UUID
	err := s.pool.WithTenant(ctx, tenantID, func(tx pgx.Tx) error {
		// Läufe, deren Server abgestürzt ist, bleiben sonst ewig auf "running".
		if _, err := tx.Exec(ctx, `
			UPDATE connector_run SET status = 'error', error = 'abgebrochen (Server beendet)', finished_at = now()
			WHERE tenant_id = $1 AND status = 'running' AND started_at < now() - $2::interval`,
			tenantID, (5 * connectorRunTimeout).String()); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			UPDATE connector_config SET last_run_at = now()
			WHERE tenant_id = $1 AND id IN (
				SELECT c.id FROM connector_config c
				WHERE c.tenant_id = $1 AND c.enabled AND c.schedule_interval_minutes > 0
				  AND (c.last_run_at IS NULL OR c.last_run_at <= now() - make_interval(mins => c.schedule_interval_minutes))
				  AND NOT EXISTS (SELECT 1 FROM connector_run r
				                  WHERE r.config_id = c.id AND r.tenant_id = $1 AND r.status = 'running')
				FOR UPDATE SKIP LOCKED)
			RETURNING id`, tenantID)
		if err != nil {
			return err
		}
		due, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		return err
	})
	return due, err
}

// stageRows schreibt Zeilen in die Staging-Tabelle (ein Roundtrip).
func (s *Server) stageRows(ctx context.Context, tenantID uuid.UUID, runID int64, rows []conn.Row) error {
	data := make([]string, len(rows))
	for i, r := range rows {
		raw, err := json.Marshal(r)
		if err != nil {
			return fmt.Errorf("Zeile %d: %w", i+1, err)
		}
		data[i] = string(raw)
	}
	return s.pool.WithTenant(ctx, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO connector_stage_row (tenant_id, run_id, row_no, data)
			SELECT $1, $2, t.ord, t.d::jsonb FROM unnest($3::text[]) WITH ORDINALITY AS t(d, ord)`,
			tenantID, runID, data)
		return err
	})
}

// executeConnectorRun führt einen geplanten Lauf aus (ohne HTTP-Kontext und ohne
// Benutzer: Berechtigt ist die Zeitplanung selbst, geprüft beim Anlegen/Ändern).
func (s *Server) executeConnectorRun(ctx context.Context, tenantID, configID uuid.UUID) error {
	row, cfg, mapping, err := s.loadConnector(ctx, tenantID, configID, systemRun)
	if err != nil {
		return err
	}
	c, ok := conn.DefaultRegistry.Get(row.ConnectorID)
	if !ok || !c.IsSource() {
		return fmt.Errorf("%s ist keine Quelle", row.ConnectorID)
	}
	var runID int64
	if err := s.pool.WithTenant(ctx, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`INSERT INTO connector_run (tenant_id, config_id, dry_run) VALUES ($1,$2,false) RETURNING id`,
			tenantID, configID).Scan(&runID)
	}); err != nil {
		return err
	}
	seen, written, runErr := s.transferRows(ctx, tenantID, runID, c, cfg, mapping)
	status, errText := "ok", ""
	if runErr != nil {
		status, errText = "error", runErr.Error()
	}
	// Abschluss auch dann schreiben, wenn der Lauf abgebrochen wurde.
	doneCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	if err := s.pool.WithTenant(doneCtx, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(doneCtx,
			`UPDATE connector_run SET status=$1, rows_seen=$2, rows_written=$3, error=$4, finished_at=now() WHERE id=$5 AND tenant_id=$6`,
			status, seen, written, nullString(errText), runID, tenantID)
		return err
	}); err != nil {
		log.Printf("connector-lauf %d abschließen: %v", runID, err)
	}
	return runErr
}

func (s *Server) transferRows(ctx context.Context, tenantID uuid.UUID, runID int64, c conn.Connector, cfg conn.Config, mapping map[string]string) (seen, written int, err error) {
	rows, err := c.Extract(ctx, cfg, conn.JobContext{Mapping: mapping})
	if err != nil {
		return 0, 0, err
	}
	rows = conn.ApplyMapping(rows, mapping, 0)
	seen = len(rows)
	target := cfg.GetObject("target")
	if len(target) == 0 {
		if err := s.stageRows(ctx, tenantID, runID, rows); err != nil {
			return seen, 0, err
		}
		return seen, seen, nil
	}
	targetID := target.GetString("connector_id", "")
	tc, ok := conn.DefaultRegistry.Get(targetID)
	if !ok || !tc.IsSink() {
		return seen, 0, fmt.Errorf("unbekanntes/kein Sink-Ziel: %q", targetID)
	}
	targetCfg, err := target.GetObject("config").ResolveSecrets()
	if err != nil {
		return seen, 0, err
	}
	written, err = tc.Push(ctx, targetCfg, rows)
	return seen, written, err
}
