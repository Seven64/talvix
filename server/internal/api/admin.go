// Admin-API: Benutzer und Rollen anlegen (mit serverseitigem Authority-Check
// und Audit-Log). Nur für Benutzer mit entsprechender Aktivität.
// Berechtigungen: Objekttyp "user", Objektname "*", Aktivitäten "create"/"lock"
// (konsistent zu den Seeds in server/db/seeds und den WS-Admin-Operationen).
package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/audit"
	"github.com/talvix/server/internal/authn"
	"github.com/talvix/server/internal/authz"
)

type createUserRequest struct {
	Username string   `json:"username"`
	Password string   `json:"password"`
	Roles    []string `json:"roles"`
}

// (Mindestlänge kommt aus der Config: TALVIX_PASSWORD_MIN_LENGTH, s. passwordMinLen)

// RegisterAdmin hängt die Admin-Routen an den Router (authentifiziert + berechtigt).
func (s *Server) RegisterAdmin() {
	s.mux.HandleFunc("POST /api/v1/admin/users", RequireAuth(s.pool, s.createUser))
	s.mux.HandleFunc("POST /api/v1/admin/users/{id}/lock", RequireAuth(s.pool, s.lockUser))
	s.registerAdmin2()
	s.registerConnectors()
}

// passwordMinLen liefert die konfigurierte Mindestlänge (Fallback 8).
func (s *Server) passwordMinLen() int {
	if s.cfg.PasswordMinLength > 0 {
		return s.cfg.PasswordMinLength
	}
	return 8
}

func decodeLimited(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := TenantFromCtx(r.Context()), UserFromCtx(r.Context())
	var req createUserRequest
	if err := decodeLimited(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_JSON", "ungültiger JSON-Body")
		return
	}
	if req.Username == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_REQUIRED", "username und password sind Pflicht")
		return
	}
	if len(req.Password) < s.passwordMinLen() || len(req.Password) > authn.MaxPasswordBytes {
		writeError(w, http.StatusBadRequest, "VALIDATION_PASSWORD_POLICY", "Passwortlänge außerhalb der Richtlinie")
		return
	}
	hash, err := authn.HashPassword(req.Password, s.cfg.BcryptCost)
	if err != nil {
		writeInternalError(w, "create-user-hash", err)
		return
	}
	var newID uuid.UUID
	err = s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := CheckPermission(r.Context(), tx, "user", "*", "create"); err != nil {
			return err
		}
		if err := tx.QueryRow(r.Context(),
			`INSERT INTO user_account (tenant_id, username, password_hash, created_by)
			 VALUES ($1,$2,$3,$4) RETURNING id`,
			tenantID, req.Username, hash, userID.String()).Scan(&newID); err != nil {
			return err
		}
		if err := assignInitialRoles(r.Context(), tx, tenantID, userID, newID, req.Roles); err != nil {
			return err
		}
		return audit.Append(r.Context(), tx, audit.Entry{
			TenantID: tenantID, Actor: userID.String(), Action: "create",
			ObjType: "user", ObjID: newID.String(), NewValue: map[string]any{"username": req.Username, "roles": req.Roles},
		})
	})
	if err != nil {
		if errors.Is(err, authz.ErrForbidden) {
			writeError(w, http.StatusForbidden, "AUTHZ_DENIED", "keine Berechtigung")
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusBadRequest, "VALIDATION_UNKNOWN_ROLE", "unbekannte Rolle")
			return
		}
		permErr(w, "create-user", err)
		return
	}
	s.emitAsync(tenantID, "user.created", map[string]any{
		"user_id": newID.String(), "username": req.Username, "roles": req.Roles,
		"tenant_id": tenantID.String(), "actor": userID.String(),
	})
	writeJSON(w, http.StatusCreated, map[string]string{"id": newID.String()})
}

// assignInitialRoles ordnet einem neuen Benutzer Rollen zu. Wer Rollen vergibt,
// braucht zusätzlich role/change — sonst könnte user/create allein beliebige
// Rechte (auch FULL_ACCESS) erzeugen.
func assignInitialRoles(ctx context.Context, tx pgx.Tx, tenantID, actorID, newID uuid.UUID, roles []string) error {
	if len(roles) == 0 {
		return nil
	}
	if err := authz.Check(ctx, tx, tenantID, actorID, "role", "*", "change"); err != nil {
		return err
	}
	for _, name := range roles {
		var roleID uuid.UUID
		if err := tx.QueryRow(ctx,
			`SELECT id FROM role WHERE tenant_id = $1 AND name = $2`, tenantID, name).Scan(&roleID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO role_assignment (tenant_id, user_id, role_id) VALUES ($1,$2,$3)
			 ON CONFLICT (tenant_id, user_id, role_id) DO NOTHING`,
			tenantID, newID, roleID); err != nil {
			return err
		}
	}
	return nil
}

// errUserDeleted: Gelöschte Benutzer lassen sich weder sperren noch entsperren,
// sonst wären sie danach wieder aktivierbar (gleiche Regel wie in SU01).
var errUserDeleted = errors.New("Benutzer ist gelöscht")

const codeUserDeleted = "CONFLICT_USER_DELETED"

// setUserLocked sperrt oder entsperrt einen Benutzer samt Audit-Eintrag; Sperren
// beendet seine Sitzungen. Die Berechtigung prüft der Aufrufer.
func setUserLocked(ctx context.Context, tx pgx.Tx, tenantID, actorID, target uuid.UUID, locked bool) error {
	status, action := "active", "unlock"
	if locked {
		status, action = "locked", "lock"
	}
	res, err := tx.Exec(ctx, `
		UPDATE user_account SET status = $1, changed_at = now(), changed_by = $2
		WHERE id = $3 AND tenant_id = $4 AND status <> 'deleted'`,
		status, actorID.String(), target, tenantID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		var one int
		if err := tx.QueryRow(ctx, `SELECT 1 FROM user_account WHERE id = $1 AND tenant_id = $2`,
			target, tenantID).Scan(&one); err != nil {
			return err // pgx.ErrNoRows: unbekannter Benutzer
		}
		return errUserDeleted
	}
	if locked {
		// ValidateSession prüft zusätzlich status='active' als zweite Hürde.
		if _, err := tx.Exec(ctx, `DELETE FROM session WHERE user_id = $1 AND tenant_id = $2`, target, tenantID); err != nil {
			return err
		}
	}
	return audit.Append(ctx, tx, audit.Entry{
		TenantID: tenantID, Actor: actorID.String(), Action: action,
		ObjType: "user", ObjID: target.String(),
	})
}

func (s *Server) lockUser(w http.ResponseWriter, r *http.Request) {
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
		return setUserLocked(r.Context(), tx, tenantID, userID, target, true)
	})
	if err != nil {
		if errors.Is(err, authz.ErrForbidden) {
			writeError(w, http.StatusForbidden, "AUTHZ_DENIED", "keine Berechtigung")
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Benutzer nicht gefunden")
			return
		}
		if errors.Is(err, errUserDeleted) {
			writeError(w, http.StatusConflict, codeUserDeleted, err.Error())
			return
		}
		writeInternalError(w, "lock-user", err)
		return
	}
	s.emitAsync(tenantID, "user.locked", map[string]any{
		"user_id": target.String(), "tenant_id": tenantID.String(), "actor": userID.String(),
	})
	writeJSON(w, http.StatusOK, map[string]string{"status": "locked"})
}
