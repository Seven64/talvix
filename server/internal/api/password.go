package api

import (
	"errors"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/audit"
	"github.com/talvix/server/internal/authn"
	"github.com/talvix/server/internal/i18n"
)

const passwordTryWindow = 15 * time.Minute

// changePassword: POST /api/v1/auth/password {current_password, new_password}.
// Ändert das eigene Passwort und beendet alle anderen Sitzungen des Benutzers.
func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	tenantID, userID := TenantFromCtx(ctx), UserFromCtx(ctx)
	var req struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if err := decodeLimited(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_JSON", "ungültiger JSON-Body")
		return
	}
	if req.Current == "" || req.New == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_REQUIRED", "aktuelles und neues Passwort sind Pflicht")
		return
	}
	switch minLen := s.wsServer.passwordMinLen(); {
	case utf8.RuneCountInString(req.New) < minLen:
		writeError(w, http.StatusBadRequest, "VALIDATION_PASSWORD_POLICY", i18n.T("Passwort: mindestens %d Zeichen", minLen))
		return
	case len(req.New) > authn.MaxPasswordBytes:
		writeError(w, http.StatusBadRequest, "VALIDATION_PASSWORD_POLICY",
			i18n.T("Passwort ist zu lang: höchstens %d Byte (Umlaute und Sonderzeichen zählen mehrfach)", authn.MaxPasswordBytes))
		return
	case req.New == req.Current:
		writeError(w, http.StatusBadRequest, "VALIDATION_PASSWORD_POLICY", "Das neue Passwort muss sich vom aktuellen unterscheiden")
		return
	}
	if !s.passwordTries.allow(userID.String(), time.Now().Add(passwordTryWindow)) {
		w.Header().Set("Retry-After", "900")
		writeError(w, http.StatusTooManyRequests, "RATE_LIMITED", "zu viele Versuche — bitte in 15 Minuten erneut versuchen")
		return
	}

	var username, hash string
	var external bool
	err := s.pool.WithTenant(ctx, tenantID, func(tx pgx.Tx) error {
		// Per OIDC, LDAP oder SCIM angelegte Konten haben ein zufälliges Passwort,
		// bis eine Administration eines setzt.
		return tx.QueryRow(ctx, `
			SELECT u.username, u.password_hash, u.created_by = 'ldap' OR u.created_by LIKE 'oidc:%' OR EXISTS (
				SELECT 1 FROM audit_log a WHERE a.tenant_id = u.tenant_id AND a.obj_type = 'user'
					AND a.obj_id = u.id::text AND a.action = 'scim_create')
			FROM user_account u WHERE u.id = $1 AND u.tenant_id = $2 AND u.status = 'active'`, userID, tenantID).
			Scan(&username, &hash, &external)
	})
	if err != nil {
		permErr(w, "change-password-read", err)
		return
	}
	// bcrypt läuft außerhalb der Transaktion, siehe passwordLogin.
	if err := s.verifyPassword(ctx, req.Current, hash); err != nil {
		switch {
		case !errors.Is(err, authn.ErrUnauthorized):
			writeInternalError(w, "change-password-verify", err)
		case external:
			writeError(w, http.StatusForbidden, "AUTHZ_EXTERNAL_USER", "Ihr Passwort verwaltet der Anmeldedienst Ihres Unternehmens. Bitte ändern Sie es dort")
		default:
			writeError(w, http.StatusUnauthorized, "AUTHN_INVALID_CREDENTIALS", "Das aktuelle Passwort ist nicht richtig")
		}
		return
	}
	newHash, err := authn.HashPassword(req.New, s.cfg.BcryptCost)
	if err != nil {
		writeInternalError(w, "change-password-hash", err)
		return
	}
	err = s.pool.WithTenant(ctx, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE user_account SET password_hash = $3, changed_at = clock_timestamp(), changed_by = $1::text
			WHERE id = $1::uuid AND tenant_id = $2 AND status = 'active' AND password_hash = $4`, userID.String(), tenantID, newHash, hash)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 { // während bcrypt geändert oder gesperrt
			return authn.ErrUnauthorized
		}
		if err := authn.DestroyOtherSessions(ctx, tx, tenantID, userID, bearer(r)); err != nil {
			return err
		}
		return audit.Append(ctx, tx, audit.Entry{
			TenantID: tenantID, Actor: userID.String(), Action: "change_password", ObjType: "user", ObjID: userID.String(),
			NewValue: map[string]any{"username": username},
		})
	})
	if errors.Is(err, authn.ErrUnauthorized) {
		writeError(w, http.StatusUnauthorized, "AUTHN_INVALID_CREDENTIALS", "Das aktuelle Passwort ist nicht richtig")
		return
	}
	if err != nil {
		writeInternalError(w, "change-password", err)
		return
	}
	s.passwordTries.reset(userID.String())
	writeJSON(w, http.StatusOK, map[string]string{"status": "password_changed"})
}
