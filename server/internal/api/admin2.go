// Admin-API Teil 2: Mandanten, Rollen, Benutzerliste/-entsperren, Sitzungen,
// Audit-Log (Filter/Export), Systemmeldungen, API-Keys, Webhooks.
// Alle Handler: RequireAuth + serverseitiger Authority-Check in WithTenant-TX.
package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/talvix/server/internal/audit"
	"github.com/talvix/server/internal/authz"
	conn "github.com/talvix/server/internal/connector"
	"github.com/talvix/server/internal/i18n"
	"github.com/talvix/server/internal/modules"
	"github.com/talvix/server/internal/modules/roles"
	"github.com/talvix/server/internal/modules/users"
)

func (s *Server) registerAdmin2() {
	s.mux.HandleFunc("GET /api/v1/admin/users", RequireAuth(s.pool, s.listUsers))
	s.mux.HandleFunc("POST /api/v1/admin/users/{id}/unlock", RequireAuth(s.pool, s.unlockUser))
	s.mux.HandleFunc("GET /api/v1/admin/tenants", RequireAuth(s.pool, s.listTenants))
	s.mux.HandleFunc("POST /api/v1/admin/tenants", RequireAuth(s.pool, s.createTenant))
	s.mux.HandleFunc("GET /api/v1/admin/roles", RequireAuth(s.pool, s.listRoles))
	s.mux.HandleFunc("POST /api/v1/admin/roles", RequireAuth(s.pool, s.createRole))
	s.mux.HandleFunc("POST /api/v1/admin/roles/{id}/perms", RequireAuth(s.pool, s.assignPerm))
	s.mux.HandleFunc("POST /api/v1/admin/roles/{id}/users", RequireAuth(s.pool, s.assignUserRole))
	s.mux.HandleFunc("GET /api/v1/admin/sessions", RequireAuth(s.pool, s.listSessions))
	s.mux.HandleFunc("DELETE /api/v1/admin/sessions/{id}", RequireAuth(s.pool, s.revokeSession))
	s.mux.HandleFunc("GET /api/v1/admin/audit", RequireAuth(s.pool, s.listAudit))
	s.mux.HandleFunc("GET /api/v1/admin/audit/export", RequireAuth(s.pool, s.exportAudit))
	s.mux.HandleFunc("GET /api/v1/admin/messages", RequireAuth(s.pool, s.listAdminMessages))
	s.mux.HandleFunc("POST /api/v1/admin/messages", RequireAuth(s.pool, s.createMessage))
	s.mux.HandleFunc("GET /api/v1/messages", RequireAuth(s.pool, s.listMessages))
	s.mux.HandleFunc("GET /api/v1/admin/api-keys", RequireAuth(s.pool, s.listApiKeys))
	s.mux.HandleFunc("POST /api/v1/admin/api-keys", RequireAuth(s.pool, s.createApiKey))
	s.mux.HandleFunc("DELETE /api/v1/admin/api-keys/{id}", RequireAuth(s.pool, s.revokeApiKey))
	s.mux.HandleFunc("GET /api/v1/admin/webhooks", RequireAuth(s.pool, s.listWebhooks))
	s.mux.HandleFunc("POST /api/v1/admin/webhooks", RequireAuth(s.pool, s.createWebhook))
	s.mux.HandleFunc("DELETE /api/v1/admin/webhooks/{id}", RequireAuth(s.pool, s.deleteWebhook))
	s.mux.HandleFunc("POST /api/v1/admin/webhooks/{id}/test", RequireAuth(s.pool, s.testWebhook))
}

// permErr übersetzt AuthZ-Fehler in Antworten (403) bzw. interne Fehler.
func permErr(w http.ResponseWriter, was string, err error) {
	if errors.Is(err, authz.ErrForbidden) {
		writeError(w, http.StatusForbidden, "AUTHZ_DENIED", "keine Berechtigung")
		return
	}
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "nicht gefunden")
		return
	}
	if ce, ok := clientDBError(err); ok {
		writeError(w, ce.status, ce.code, ce.msg)
		return
	}
	writeInternalError(w, was, err)
}

type clientError struct {
	status    int
	code, msg string
}

// clientDBError übersetzt DB-Fehler, die auf die Eingabe zurückgehen, in
// 4xx-Antworten (ohne DB-Details).
func clientDBError(err error) (clientError, bool) {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return clientError{}, false
	}
	switch pgErr.Code {
	case "23505": // unique_violation
		return clientError{http.StatusConflict, "CONFLICT_DUPLICATE", "existiert bereits"}, true
	case "23503", "23514", "22P02", "22003", "22P05": // FK, CHECK, Format, Wertebereich, NUL-Zeichen
		return clientError{http.StatusBadRequest, "VALIDATION_INVALID_VALUE", "ungültiger Wert"}, true
	}
	return clientError{}, false
}

// requireOwnRole stellt sicher, dass die Rolle zum Mandanten gehört. Der
// Fremdschlüssel allein genügt nicht: FK-Prüfungen umgehen RLS.
func requireOwnRole(ctx context.Context, tx pgx.Tx, tenantID, roleID uuid.UUID) error {
	var one int
	return tx.QueryRow(ctx, `SELECT 1 FROM role WHERE id = $1 AND tenant_id = $2`, roleID, tenantID).Scan(&one)
}

func pageParams(r *http.Request, defLimit, maxLimit int) (limit, offset int) {
	limit = defLimit
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			offset = n
		}
	}
	return limit, offset
}

// ---------- Benutzer ----------

type userInfo struct {
	ID          uuid.UUID  `json:"id"`
	Username    string     `json:"username"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	LastLoginAt *time.Time `json:"last_login_at"`
	Roles       []string   `json:"roles"`
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	tenantID := TenantFromCtx(r.Context())
	limit, offset := pageParams(r, 100, 500)
	var users []userInfo
	err := s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "user", "*", "display"); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), `
			SELECT u.id, u.username, u.status, u.created_at, u.last_login_at,
			       COALESCE(string_agg(r.name, ',' ORDER BY r.name),'')
			FROM user_account u
			LEFT JOIN role_assignment ra ON ra.tenant_id = u.tenant_id AND ra.user_id = u.id
			LEFT JOIN role r ON r.id = ra.role_id
			WHERE u.tenant_id = $1
			GROUP BY u.id ORDER BY u.username LIMIT $2 OFFSET $3`, tenantID, limit, offset)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var u userInfo
			var roleStr string
			if err := rows.Scan(&u.ID, &u.Username, &u.Status, &u.CreatedAt, &u.LastLoginAt, &roleStr); err != nil {
				return err
			}
			if roleStr != "" {
				u.Roles = strings.Split(roleStr, ",")
			} else {
				u.Roles = []string{}
			}
			users = append(users, u)
		}
		return rows.Err()
	})
	if err != nil {
		permErr(w, "list-users", err)
		return
	}
	if users == nil {
		users = []userInfo{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (s *Server) unlockUser(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := TenantFromCtx(r.Context()), UserFromCtx(r.Context())
	target, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_ID", "ungültige Benutzer-ID")
		return
	}
	err = s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "user", "*", "lock"); err != nil {
			return err
		}
		return setUserLocked(r.Context(), tx, tenantID, userID, target, false)
	})
	if errors.Is(err, errUserDeleted) {
		writeError(w, http.StatusConflict, codeUserDeleted, err.Error())
		return
	}
	if err != nil {
		permErr(w, "unlock-user", err)
		return
	}
	s.emitAsync(tenantID, "user.unlocked", map[string]any{
		"user_id": target.String(), "tenant_id": tenantID.String(), "actor": userID.String(),
	})
	writeJSON(w, http.StatusOK, map[string]string{"status": "active"})
}

// ---------- Mandanten ----------

func (s *Server) listTenants(w http.ResponseWriter, r *http.Request) {
	tenantID := TenantFromCtx(r.Context())
	type tenantRow struct {
		ID        uuid.UUID `json:"id"`
		Name      string    `json:"name"`
		Status    string    `json:"status"`
		CreatedAt time.Time `json:"created_at"`
	}
	var tenants []tenantRow
	err := s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "tenant", "*", "display"); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), `SELECT id, name, status, created_at FROM tenant ORDER BY name`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var t tenantRow
			if err := rows.Scan(&t.ID, &t.Name, &t.Status, &t.CreatedAt); err != nil {
				return err
			}
			tenants = append(tenants, t)
		}
		return rows.Err()
	})
	if err != nil {
		permErr(w, "list-tenants", err)
		return
	}
	if tenants == nil {
		tenants = []tenantRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenants": tenants})
}

func setTenant(ctx context.Context, tx pgx.Tx, tenant uuid.UUID) error {
	_, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenant.String())
	return err
}

func (s *Server) createTenant(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := TenantFromCtx(r.Context()), UserFromCtx(r.Context())
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeLimited(w, r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_REQUIRED", "name ist Pflicht")
		return
	}
	var newID uuid.UUID
	err := s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "tenant", "*", "create"); err != nil {
			return err
		}
		if err := tx.QueryRow(r.Context(),
			`INSERT INTO tenant (name, created_by) VALUES ($1,$2) RETURNING id`,
			strings.TrimSpace(req.Name), userID.String()).Scan(&newID); err != nil {
			return err
		}
		// Vorlagenrollen entstehen im Kontext des neuen Mandanten, sonst weist RLS sie ab.
		if err := setTenant(r.Context(), tx, newID); err != nil {
			return err
		}
		if err := roles.Ensure(r.Context(), tx, newID, userID.String(), modules.Registry(s.cfg).Codes()); err != nil {
			return err
		}
		if err := setTenant(r.Context(), tx, tenantID); err != nil {
			return err
		}
		return audit.Append(r.Context(), tx, audit.Entry{
			TenantID: tenantID, Actor: userID.String(), Action: "create",
			ObjType: "tenant", ObjID: newID.String(), NewValue: map[string]any{"name": req.Name},
		})
	})
	if err != nil {
		permErr(w, "create-tenant", err)
		return
	}
	s.emitAsync(tenantID, "tenant.created", map[string]any{
		"tenant_id": newID.String(), "name": req.Name, "actor": userID.String(),
	})
	writeJSON(w, http.StatusCreated, map[string]any{"id": newID.String(), "name": req.Name})
}

// ---------- Rollen & Berechtigungen ----------

func (s *Server) listRoles(w http.ResponseWriter, r *http.Request) {
	tenantID := TenantFromCtx(r.Context())
	type roleRow struct {
		ID          uuid.UUID `json:"id"`
		Name        string    `json:"name"`
		Description *string   `json:"description"`
		Perms       int64     `json:"perms"`
		Users       int64     `json:"users"`
	}
	var roles []roleRow
	err := s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "role", "*", "display"); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), `
			SELECT r.id, r.name, r.description,
			       (SELECT count(*) FROM role_perm rp WHERE rp.role_id = r.id AND rp.tenant_id = r.tenant_id),
			       (SELECT count(*) FROM role_assignment ra WHERE ra.role_id = r.id AND ra.tenant_id = r.tenant_id)
			FROM role r WHERE r.tenant_id = $1 ORDER BY r.name`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var row roleRow
			if err := rows.Scan(&row.ID, &row.Name, &row.Description, &row.Perms, &row.Users); err != nil {
				return err
			}
			if row.Description != nil {
				*row.Description = i18n.Resolve(w.Header().Get("Content-Language"), users.RoleText(row.Name, *row.Description))
			}
			roles = append(roles, row)
		}
		return rows.Err()
	})
	if err != nil {
		permErr(w, "list-roles", err)
		return
	}
	if roles == nil {
		roles = []roleRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"roles": roles})
}

func (s *Server) createRole(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := TenantFromCtx(r.Context()), UserFromCtx(r.Context())
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := decodeLimited(w, r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_REQUIRED", "name ist Pflicht")
		return
	}
	var newID uuid.UUID
	err := s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "role", "*", "create"); err != nil {
			return err
		}
		if err := tx.QueryRow(r.Context(),
			`INSERT INTO role (tenant_id, name, description) VALUES ($1,$2,$3) RETURNING id`,
			tenantID, strings.TrimSpace(req.Name), nullString(req.Description)).Scan(&newID); err != nil {
			return err
		}
		return audit.Append(r.Context(), tx, audit.Entry{
			TenantID: tenantID, Actor: userID.String(), Action: "create",
			ObjType: "role", ObjID: newID.String(), NewValue: map[string]any{"name": req.Name},
		})
	})
	if err != nil {
		permErr(w, "create-role", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": newID.String(), "name": req.Name})
}

func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (s *Server) assignPerm(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := TenantFromCtx(r.Context()), UserFromCtx(r.Context())
	roleID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_ID", "ungültige Rollen-ID")
		return
	}
	var req struct {
		ObjType  string `json:"obj_type"`
		ObjName  string `json:"obj_name"`
		Activity string `json:"activity"`
	}
	if err := decodeLimited(w, r, &req); err != nil || req.ObjType == "" || req.ObjName == "" || req.Activity == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_REQUIRED", "obj_type, obj_name und activity sind Pflicht")
		return
	}
	err = s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "role", "*", "change"); err != nil {
			return err
		}
		if err := requireOwnRole(r.Context(), tx, tenantID, roleID); err != nil {
			return err
		}
		var objID uuid.UUID
		if err := tx.QueryRow(r.Context(), `
			INSERT INTO perm_object (tenant_id, obj_type, obj_name) VALUES ($1,$2,$3)
			ON CONFLICT (tenant_id, obj_type, obj_name) DO UPDATE SET obj_name = EXCLUDED.obj_name
			RETURNING id`, tenantID, req.ObjType, req.ObjName).Scan(&objID); err != nil {
			return err
		}
		var actID uuid.UUID
		if err := tx.QueryRow(r.Context(), `
			INSERT INTO perm_activity (object_id, activity) VALUES ($1,$2)
			ON CONFLICT (object_id, activity) DO UPDATE SET activity = EXCLUDED.activity
			RETURNING id`, objID, req.Activity).Scan(&actID); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO role_perm (tenant_id, role_id, object_id, activity_id) VALUES ($1,$2,$3,$4)
			ON CONFLICT (tenant_id, role_id, object_id, activity_id) DO NOTHING`,
			tenantID, roleID, objID, actID); err != nil {
			return err
		}
		return audit.Append(r.Context(), tx, audit.Entry{
			TenantID: tenantID, Actor: userID.String(), Action: "grant", ObjType: "role", ObjID: roleID.String(),
			NewValue: map[string]any{"obj_type": req.ObjType, "obj_name": req.ObjName, "activity": req.Activity},
		})
	})
	if err != nil {
		permErr(w, "assign-perm", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "granted"})
}

func (s *Server) assignUserRole(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := TenantFromCtx(r.Context()), UserFromCtx(r.Context())
	roleID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_ID", "ungültige Rollen-ID")
		return
	}
	var req struct {
		Username string `json:"username"`
	}
	if err := decodeLimited(w, r, &req); err != nil || req.Username == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_REQUIRED", "username ist Pflicht")
		return
	}
	err = s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "role", "*", "change"); err != nil {
			return err
		}
		if err := requireOwnRole(r.Context(), tx, tenantID, roleID); err != nil {
			return err
		}
		var targetUser uuid.UUID
		if err := tx.QueryRow(r.Context(),
			`SELECT id FROM user_account WHERE tenant_id = $1 AND username = $2`,
			tenantID, req.Username).Scan(&targetUser); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO role_assignment (tenant_id, user_id, role_id) VALUES ($1,$2,$3)
			ON CONFLICT (tenant_id, user_id, role_id) DO NOTHING`,
			tenantID, targetUser, roleID); err != nil {
			return err
		}
		return audit.Append(r.Context(), tx, audit.Entry{
			TenantID: tenantID, Actor: userID.String(), Action: "assign_user", ObjType: "role", ObjID: roleID.String(),
			NewValue: map[string]any{"username": req.Username},
		})
	})
	if err != nil {
		permErr(w, "assign-user-role", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "assigned"})
}

// ---------- Sitzungen ----------

func (s *Server) listSessions(w http.ResponseWriter, r *http.Request) {
	tenantID := TenantFromCtx(r.Context())
	type sessionRow struct {
		ID           uuid.UUID `json:"id"`
		UserID       uuid.UUID `json:"user_id"`
		Username     string    `json:"username"`
		CreatedAt    time.Time `json:"created_at"`
		LastActivity time.Time `json:"last_activity"`
		ExpiresAt    time.Time `json:"expires_at"`
	}
	var sessions []sessionRow
	err := s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "session", "*", "display"); err != nil {
			return err
		}
		// session-Tabelle ist RLS-frei (GAPS G-09) — Mandant explizit filtern.
		rows, err := tx.Query(r.Context(), `
			SELECT s.id, s.user_id, u.username, s.created_at, s.last_activity, s.expires_at
			FROM session s JOIN user_account u ON u.id = s.user_id
			WHERE s.tenant_id = $1 ORDER BY s.last_activity DESC LIMIT 200`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var row sessionRow
			if err := rows.Scan(&row.ID, &row.UserID, &row.Username, &row.CreatedAt, &row.LastActivity, &row.ExpiresAt); err != nil {
				return err
			}
			sessions = append(sessions, row)
		}
		return rows.Err()
	})
	if err != nil {
		permErr(w, "list-sessions", err)
		return
	}
	if sessions == nil {
		sessions = []sessionRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": sessions})
}

func (s *Server) revokeSession(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := TenantFromCtx(r.Context()), UserFromCtx(r.Context())
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_ID", "ungültige Session-ID")
		return
	}
	err = s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "session", "*", "delete"); err != nil {
			return err
		}
		res, err := tx.Exec(r.Context(), `DELETE FROM session WHERE id = $1 AND tenant_id = $2`, id, tenantID)
		if err != nil {
			return err
		}
		if res.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return audit.Append(r.Context(), tx, audit.Entry{
			TenantID: tenantID, Actor: userID.String(), Action: "revoke", ObjType: "session", ObjID: id.String(),
		})
	})
	if err != nil {
		permErr(w, "revoke-session", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

// ---------- Audit-Log ----------

type auditRow struct {
	ID        int64           `json:"id"`
	TenantID  uuid.UUID       `json:"tenant_id"`
	Actor     string          `json:"actor"`
	ActorName string          `json:"actor_name"` // Benutzername, sonst wie actor
	Action    string          `json:"action"`
	ObjType   string          `json:"obj_type"`
	ObjID     string          `json:"obj_id"`
	OldValue  json.RawMessage `json:"old_value"`
	NewValue  json.RawMessage `json:"new_value"`
	PrevHash  *string         `json:"prev_hash"`
	Hash      string          `json:"hash"`
	CreatedAt time.Time       `json:"created_at"`
}

func auditFilterQuery(r *http.Request, tenantID uuid.UUID) (string, []any) {
	q := r.URL.Query()
	conditions := []string{"a.tenant_id = $1"}
	args := []any{tenantID}
	add := func(param, column string) {
		if v := q.Get(param); v != "" {
			args = append(args, v)
			conditions = append(conditions, column+" = $"+strconv.Itoa(len(args)))
		}
	}
	if v := strings.TrimSpace(q.Get("actor")); v != "" { // Benutzername oder gespeicherter Akteur
		args = append(args, v)
		n := strconv.Itoa(len(args))
		conditions = append(conditions, "(a.actor = $"+n+` OR a.actor IN (SELECT id::text FROM user_account
			WHERE tenant_id = $1 AND lower(username) = lower($`+n+")))")
	}
	add("action", "a.action")
	add("obj_type", "a.obj_type")
	add("obj_id", "a.obj_id")
	if v := q.Get("from"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			args = append(args, t)
			conditions = append(conditions, "a.created_at >= $"+strconv.Itoa(len(args)))
		}
	}
	if v := q.Get("to"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			args = append(args, t)
			conditions = append(conditions, "a.created_at <= $"+strconv.Itoa(len(args)))
		}
	}
	return strings.Join(conditions, " AND "), args
}

// eachAudit liest die neuesten Einträge zuerst; limit 0 heißt alle.
func eachAudit(ctx context.Context, tx pgx.Tx, where string, args []any, limit, offset int, fn func(auditRow) error) error {
	query := `
		SELECT a.id, a.tenant_id, a.actor, COALESCE(u.username, a.actor), a.action, a.obj_type, a.obj_id,
		       a.old_value, a.new_value, a.prev_hash, a.hash, a.created_at
		FROM audit_log a LEFT JOIN user_account u ON u.tenant_id = a.tenant_id AND u.id::text = a.actor
		WHERE ` + where + ` ORDER BY a.id DESC`
	if limit > 0 {
		args = append(args, limit, offset)
		query += ` LIMIT $` + strconv.Itoa(len(args)-1) + ` OFFSET $` + strconv.Itoa(len(args))
	}
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var row auditRow
		if err := rows.Scan(&row.ID, &row.TenantID, &row.Actor, &row.ActorName, &row.Action, &row.ObjType, &row.ObjID,
			&row.OldValue, &row.NewValue, &row.PrevHash, &row.Hash, &row.CreatedAt); err != nil {
			return err
		}
		if err := fn(row); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (s *Server) listAudit(w http.ResponseWriter, r *http.Request) {
	tenantID := TenantFromCtx(r.Context())
	limit, offset := pageParams(r, 100, 500)
	where, args := auditFilterQuery(r, tenantID)
	entries := []auditRow{}
	err := s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "audit", "*", "display"); err != nil {
			return err
		}
		return eachAudit(r.Context(), tx, where, args, limit, offset, func(row auditRow) error {
			entries = append(entries, row)
			return nil
		})
	})
	if err != nil {
		permErr(w, "list-audit", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

// exportAudit schreibt alle passenden Einträge fortlaufend, ohne Obergrenze.
func (s *Server) exportAudit(w http.ResponseWriter, r *http.Request) {
	tenantID := TenantFromCtx(r.Context())
	format := strings.ToLower(r.URL.Query().Get("format"))
	if format != "json" && format != "csv" {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_FORMAT", "format muss json oder csv sein")
		return
	}
	where, args := auditFilterQuery(r, tenantID)
	cw := csv.NewWriter(w)
	started := false
	start := func() error {
		if started {
			return nil
		}
		started = true
		w.Header().Set("Content-Disposition", "attachment; filename=audit-log."+format)
		if format == "json" {
			w.Header().Set("Content-Type", "application/json")
			_, err := io.WriteString(w, `{"entries":[`)
			return err
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		return cw.Write([]string{"id", "created_at", "tenant_id", "actor", "action", "obj_type", "obj_id", "prev_hash", "hash", "old_value", "new_value", "actor_name"})
	}
	n := 0
	write := func(e auditRow) error {
		if err := start(); err != nil {
			return err
		}
		if n++; format == "json" {
			if n > 1 {
				if _, err := io.WriteString(w, ","); err != nil {
					return err
				}
			}
			return json.NewEncoder(w).Encode(e)
		}
		prev := ""
		if e.PrevHash != nil {
			prev = *e.PrevHash
		}
		return cw.Write([]string{
			strconv.FormatInt(e.ID, 10), e.CreatedAt.Format(time.RFC3339), e.TenantID.String(),
			e.Actor, e.Action, e.ObjType, e.ObjID, prev, e.Hash, string(e.OldValue), string(e.NewValue), e.ActorName,
		})
	}
	err := s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "audit", "*", "display"); err != nil {
			return err
		}
		return eachAudit(r.Context(), tx, where, args, 0, 0, write)
	})
	if err != nil {
		if started {
			// Status und Anfang sind schon gesendet: Verbindung abbrechen, damit
			// niemand eine unvollständige Datei für vollständig hält.
			log.Printf("export-audit: nach %d Einträgen abgebrochen: %v", n, err)
			panic(http.ErrAbortHandler)
		}
		permErr(w, "export-audit", err)
		return
	}
	_ = start() // auch ohne Treffer eine gültige Datei
	if format == "json" {
		_, _ = io.WriteString(w, "]}\n")
		return
	}
	cw.Flush()
}

// ---------- Systemmeldungen ----------

type messageRow struct {
	ID        uuid.UUID  `json:"id"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	Severity  string     `json:"severity"`
	Global    bool       `json:"global"`
	StartsAt  time.Time  `json:"starts_at"`
	EndsAt    *time.Time `json:"ends_at"`
	CreatedBy string     `json:"created_by"`
	CreatedAt time.Time  `json:"created_at"`
}

func (s *Server) listMessages(w http.ResponseWriter, r *http.Request) {
	tenantID := TenantFromCtx(r.Context())
	var msgs []messageRow
	err := s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `
			SELECT id, title, body, severity, tenant_id IS NULL, starts_at, ends_at, created_by, created_at
			FROM system_message
			WHERE (tenant_id IS NULL OR tenant_id = $1)
			  AND starts_at <= now() AND (ends_at IS NULL OR ends_at > now())
			ORDER BY created_at DESC LIMIT 20`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var m messageRow
			if err := rows.Scan(&m.ID, &m.Title, &m.Body, &m.Severity, &m.Global, &m.StartsAt, &m.EndsAt, &m.CreatedBy, &m.CreatedAt); err != nil {
				return err
			}
			msgs = append(msgs, m)
		}
		return rows.Err()
	})
	if err != nil {
		writeInternalError(w, "list-messages", err)
		return
	}
	if msgs == nil {
		msgs = []messageRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": msgs})
}

func (s *Server) listAdminMessages(w http.ResponseWriter, r *http.Request) {
	tenantID := TenantFromCtx(r.Context())
	var msgs []messageRow
	err := s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "message", "*", "display"); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), `
			SELECT id, title, body, severity, tenant_id IS NULL, starts_at, ends_at, created_by, created_at
			FROM system_message
			WHERE tenant_id IS NULL OR tenant_id = $1
			ORDER BY created_at DESC LIMIT 100`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var m messageRow
			if err := rows.Scan(&m.ID, &m.Title, &m.Body, &m.Severity, &m.Global, &m.StartsAt, &m.EndsAt, &m.CreatedBy, &m.CreatedAt); err != nil {
				return err
			}
			msgs = append(msgs, m)
		}
		return rows.Err()
	})
	if err != nil {
		permErr(w, "list-admin-messages", err)
		return
	}
	if msgs == nil {
		msgs = []messageRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": msgs})
}

func (s *Server) createMessage(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := TenantFromCtx(r.Context()), UserFromCtx(r.Context())
	var req struct {
		Title    string     `json:"title"`
		Body     string     `json:"body"`
		Severity string     `json:"severity"`
		Global   bool       `json:"global"`
		EndsAt   *time.Time `json:"ends_at"`
	}
	if err := decodeLimited(w, r, &req); err != nil || strings.TrimSpace(req.Title) == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_REQUIRED", "title ist Pflicht")
		return
	}
	severity := req.Severity
	if severity == "" {
		severity = "info"
	}
	switch severity {
	case "info", "warning", "critical", "maintenance":
	default:
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_SEVERITY", "severity muss info|warning|critical|maintenance sein")
		return
	}
	var tenantParam any = tenantID
	if req.Global {
		tenantParam = nil
	}
	var newID uuid.UUID
	err := s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "message", "*", "create"); err != nil {
			return err
		}
		if err := tx.QueryRow(r.Context(), `
			INSERT INTO system_message (tenant_id, title, body, severity, ends_at, created_by)
			VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
			tenantParam, strings.TrimSpace(req.Title), req.Body, severity, req.EndsAt, userID.String()).Scan(&newID); err != nil {
			return err
		}
		return audit.Append(r.Context(), tx, audit.Entry{
			TenantID: tenantID, Actor: userID.String(), Action: "create",
			ObjType: "message", ObjID: newID.String(),
			NewValue: map[string]any{"title": req.Title, "severity": severity, "global": req.Global},
		})
	})
	if err != nil {
		permErr(w, "create-message", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": newID.String()})
}

// ---------- API-Keys ----------

func newRawKey() (string, string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	raw := hex.EncodeToString(b)
	sum := sha256.Sum256([]byte(raw))
	return raw, hex.EncodeToString(sum[:]), nil
}

func (s *Server) createApiKey(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := TenantFromCtx(r.Context()), UserFromCtx(r.Context())
	var req struct {
		Name        string   `json:"name"`
		Scopes      []string `json:"scopes"`
		ExpiresDays int      `json:"expires_days"`
	}
	if err := decodeLimited(w, r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_REQUIRED", "name ist Pflicht")
		return
	}
	raw, hash, err := newRawKey()
	if err != nil {
		writeInternalError(w, "api-key-gen", err)
		return
	}
	var expiresAt any
	if req.ExpiresDays > 0 {
		expiresAt = time.Now().Add(time.Duration(req.ExpiresDays) * 24 * time.Hour).UTC()
	}
	if req.Scopes == nil {
		req.Scopes = []string{}
	}
	var newID uuid.UUID
	// api_key ist RLS-frei (Lookup vor Mandanten-Kontext, G-09): Mandant explizit setzen.
	err = s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "apikey", "*", "create"); err != nil {
			return err
		}
		if err := tx.QueryRow(r.Context(), `
			INSERT INTO api_key (tenant_id, name, key_hash, scopes, expires_at, created_by)
			VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
			tenantID, strings.TrimSpace(req.Name), hash, req.Scopes, expiresAt, userID).Scan(&newID); err != nil {
			return err
		}
		return audit.Append(r.Context(), tx, audit.Entry{
			TenantID: tenantID, Actor: userID.String(), Action: "create",
			ObjType: "api_key", ObjID: newID.String(),
			NewValue: map[string]any{"name": req.Name, "scopes": req.Scopes}, // niemals Roh-Key/Hash auditieren
		})
	})
	if err != nil {
		permErr(w, "create-api-key", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": newID.String(), "key": raw, "name": req.Name, "scopes": req.Scopes})
}

func (s *Server) listApiKeys(w http.ResponseWriter, r *http.Request) {
	tenantID := TenantFromCtx(r.Context())
	type keyRow struct {
		ID          uuid.UUID  `json:"id"`
		Name        string     `json:"name"`
		Scopes      []string   `json:"scopes"`
		Description *string    `json:"description"`
		CreatedAt   time.Time  `json:"created_at"`
		LastUsedAt  *time.Time `json:"last_used_at"`
		ExpiresAt   *time.Time `json:"expires_at"`
		RevokedAt   *time.Time `json:"revoked_at"`
	}
	var keys []keyRow
	err := s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "apikey", "*", "display"); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), `
			SELECT id, name, COALESCE(scopes,'{}'), description, created_at, last_used_at, expires_at, revoked_at
			FROM api_key WHERE tenant_id = $1 ORDER BY created_at DESC`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var row keyRow
			if err := rows.Scan(&row.ID, &row.Name, &row.Scopes, &row.Description, &row.CreatedAt, &row.LastUsedAt, &row.ExpiresAt, &row.RevokedAt); err != nil {
				return err
			}
			keys = append(keys, row)
		}
		return rows.Err()
	})
	if err != nil {
		permErr(w, "list-api-keys", err)
		return
	}
	if keys == nil {
		keys = []keyRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"api_keys": keys})
}

func (s *Server) revokeApiKey(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := TenantFromCtx(r.Context()), UserFromCtx(r.Context())
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_ID", "ungültige Key-ID")
		return
	}
	err = s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "apikey", "*", "delete"); err != nil {
			return err
		}
		res, err := tx.Exec(r.Context(),
			`UPDATE api_key SET revoked_at = now() WHERE id = $1 AND tenant_id = $2 AND revoked_at IS NULL`, id, tenantID)
		if err != nil {
			return err
		}
		if res.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return audit.Append(r.Context(), tx, audit.Entry{
			TenantID: tenantID, Actor: userID.String(), Action: "revoke", ObjType: "api_key", ObjID: id.String(),
		})
	})
	if err != nil {
		permErr(w, "revoke-api-key", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

// ---------- Webhooks ----------

func (s *Server) createWebhook(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := TenantFromCtx(r.Context()), UserFromCtx(r.Context())
	var req struct {
		Name      string   `json:"name"`
		URL       string   `json:"url"`
		SecretEnv string   `json:"secret_env"`
		Events    []string `json:"events"`
		Enabled   *bool    `json:"enabled"`
	}
	if err := decodeLimited(w, r, &req); err != nil || strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.URL) == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_REQUIRED", "name und url sind Pflicht")
		return
	}
	if u, err := url.Parse(req.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_URL", "url muss http(s) sein")
		return
	}
	if req.SecretEnv != "" {
		if err := conn.CheckSecretEnvName(req.SecretEnv); err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_SECRET_ENV", technical(w, err.Error()))
			return
		}
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	if req.Events == nil {
		req.Events = []string{}
	}
	var newID uuid.UUID
	err := s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "webhook", "*", "create"); err != nil {
			return err
		}
		if err := tx.QueryRow(r.Context(), `
			INSERT INTO webhook (tenant_id, name, url, secret_env, events, enabled)
			VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
			tenantID, strings.TrimSpace(req.Name), req.URL, nullString(req.SecretEnv), req.Events, enabled).Scan(&newID); err != nil {
			return err
		}
		return audit.Append(r.Context(), tx, audit.Entry{
			TenantID: tenantID, Actor: userID.String(), Action: "create",
			ObjType: "webhook", ObjID: newID.String(),
			NewValue: map[string]any{"name": req.Name, "url": req.URL, "events": req.Events},
		})
	})
	if err != nil {
		permErr(w, "create-webhook", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": newID.String()})
}

func (s *Server) listWebhooks(w http.ResponseWriter, r *http.Request) {
	tenantID := TenantFromCtx(r.Context())
	type hookRow struct {
		ID        uuid.UUID `json:"id"`
		Name      string    `json:"name"`
		URL       string    `json:"url"`
		SecretEnv *string   `json:"secret_env"`
		Events    []string  `json:"events"`
		Enabled   bool      `json:"enabled"`
		CreatedAt time.Time `json:"created_at"`
	}
	var hooks []hookRow
	err := s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "webhook", "*", "display"); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), `
			SELECT id, name, url, secret_env, COALESCE(events,'{}'), enabled, created_at
			FROM webhook WHERE tenant_id = $1 ORDER BY name`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var row hookRow
			if err := rows.Scan(&row.ID, &row.Name, &row.URL, &row.SecretEnv, &row.Events, &row.Enabled, &row.CreatedAt); err != nil {
				return err
			}
			hooks = append(hooks, row)
		}
		return rows.Err()
	})
	if err != nil {
		permErr(w, "list-webhooks", err)
		return
	}
	if hooks == nil {
		hooks = []hookRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"webhooks": hooks})
}

func (s *Server) deleteWebhook(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := TenantFromCtx(r.Context()), UserFromCtx(r.Context())
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_ID", "ungültige Webhook-ID")
		return
	}
	err = s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "webhook", "*", "delete"); err != nil {
			return err
		}
		res, err := tx.Exec(r.Context(), `DELETE FROM webhook WHERE id = $1 AND tenant_id = $2`, id, tenantID)
		if err != nil {
			return err
		}
		if res.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return audit.Append(r.Context(), tx, audit.Entry{
			TenantID: tenantID, Actor: userID.String(), Action: "delete", ObjType: "webhook", ObjID: id.String(),
		})
	})
	if err != nil {
		permErr(w, "delete-webhook", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) testWebhook(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := TenantFromCtx(r.Context()), UserFromCtx(r.Context())
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_ID", "ungültige Webhook-ID")
		return
	}
	var hook webhookConfig
	found := false
	err = s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "webhook", "*", "create"); err != nil {
			return err
		}
		err := tx.QueryRow(r.Context(),
			`SELECT id, url, COALESCE(secret_env,''), COALESCE(events,'{}') FROM webhook WHERE id = $1 AND tenant_id = $2`,
			id, tenantID).Scan(&hook.ID, &hook.URL, &hook.SecretEnv, &hook.Events)
		if err == nil {
			found = true
		}
		return err
	})
	if err != nil || !found {
		permErr(w, "test-webhook", err)
		return
	}
	payload, _ := json.Marshal(map[string]any{
		"event": "webhook.test", "tenant_id": tenantID.String(),
		"webhook_id": id.String(), "actor": userID.String(), "test": true,
	})
	status, derr := deliverWebhook(r.Context(), hook.URL, hook.SecretEnv, "webhook.test", payload)
	_ = s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(r.Context(),
			`INSERT INTO webhook_delivery (tenant_id, webhook_id, event, payload, status, error) VALUES ($1,$2,'webhook.test',$3,$4,$5)`,
			tenantID, id, payload, status, nilString(errText(derr)))
		return err
	})
	if derr != nil {
		writeJSON(w, http.StatusOK, map[string]any{"status": 0, "error": technical(w, derr.Error())})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": status})
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
