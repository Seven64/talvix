// Auth-Erweiterungen: TOTP-2FA (Enroll/Enable/Disable/Verify), OIDC-Login,
// SSO-Platzhalter (SAML/Kerberos), LDAP-Login, SCIM-User-Provisionierung.
package api

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/audit"
	"github.com/talvix/server/internal/authn"
	"github.com/talvix/server/internal/authz"
	"github.com/talvix/server/internal/i18n"
)

// ---------- MFA-Challenge (zustandslos, HMAC-signiert) ----------

type mfaChallenge struct {
	TenantID uuid.UUID `json:"t"`
	UserID   uuid.UUID `json:"u"`
	Exp      int64     `json:"e"`
}

func signPayload(secret string, payload any) (string, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return body + "." + hex.EncodeToString(mac.Sum(nil)), nil
}

func parseSignedPayload(secret, token string, out any) error {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return fmt.Errorf("ungültiges Tokenformat")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(parts[0]))
	want := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(want), []byte(parts[1])) {
		return fmt.Errorf("Token-Signatur ungültig")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

func (s *Server) makeMFAChallenge(tenantID, userID uuid.UUID) (string, error) {
	return signPayload(s.cfg.MFAChallengeSecret(), mfaChallenge{
		TenantID: tenantID, UserID: userID, Exp: time.Now().Add(5 * time.Minute).Unix(),
	})
}

func (s *Server) parseMFAChallenge(token string) (mfaChallenge, error) {
	var ch mfaChallenge
	if err := parseSignedPayload(s.cfg.MFAChallengeSecret(), token, &ch); err != nil {
		return ch, err
	}
	if time.Now().Unix() > ch.Exp {
		return ch, fmt.Errorf("Challenge abgelaufen")
	}
	return ch, nil
}

// ---------- MFA-Endpunkte ----------

func (s *Server) registerAuthExtra() {
	s.mux.HandleFunc("POST /api/v1/auth/mfa/verify", s.mfaVerify)
	s.mux.HandleFunc("POST /api/v1/auth/mfa/enroll", RequireSession(s.pool, s.mfaEnroll))
	s.mux.HandleFunc("POST /api/v1/auth/mfa/enable", RequireSession(s.pool, s.mfaEnable))
	s.mux.HandleFunc("POST /api/v1/auth/mfa/disable", RequireSession(s.pool, s.mfaDisable))
	s.mux.HandleFunc("POST /api/v1/auth/password", RequireSession(s.pool, s.changePassword))
	if s.cfg.OIDCEnabled() {
		s.mux.HandleFunc("GET /api/v1/auth/oidc/login", s.oidcLogin)
		s.mux.HandleFunc("GET /api/v1/auth/oidc/callback", s.oidcCallback)
	}
	s.mux.HandleFunc("GET /api/v1/auth/sso/{provider}", s.ssoStub)
	s.mux.HandleFunc("POST /api/v1/auth/ldap", s.ldapLogin)
	s.mux.HandleFunc("POST /scim/v2/Users", RequireAuth(s.pool, s.scimCreateUser))
	s.mux.HandleFunc("GET /scim/v2/Users", RequireAuth(s.pool, s.scimListUsers))
}

type mfaVerifyRequest struct {
	Challenge string `json:"challenge"`
	Code      string `json:"code"`
}

func (s *Server) mfaVerify(w http.ResponseWriter, r *http.Request) {
	var req mfaVerifyRequest
	if err := decodeLimited(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_JSON", "ungültiger JSON-Body")
		return
	}
	ch, err := s.parseMFAChallenge(req.Challenge)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "AUTHN_MFA_CHALLENGE", "MFA-Challenge ungültig oder abgelaufen")
		return
	}
	if !s.mfaTries.allow(req.Challenge, time.Unix(ch.Exp, 0)) {
		writeError(w, http.StatusUnauthorized, "AUTHN_MFA_CHALLENGE", "zu viele Versuche — bitte neu anmelden")
		return
	}
	resp := loginResponse{TenantID: ch.TenantID}
	err = s.pool.WithTenant(r.Context(), ch.TenantID, func(tx pgx.Tx) error {
		var secret *string
		if err := tx.QueryRow(r.Context(),
			`SELECT mfa_secret FROM user_account WHERE id = $1 AND tenant_id = $2 AND status = 'active'`, ch.UserID, ch.TenantID).Scan(&secret); err != nil {
			return err
		}
		if secret == nil || *secret == "" || !authn.VerifyTOTP(*secret, req.Code, time.Now()) {
			return authn.ErrUnauthorized
		}
		raw, sessionID, err := authn.CreateSession(r.Context(), tx, ch.TenantID, ch.UserID, s.cfg.SessionTTL)
		if err != nil {
			return err
		}
		resp.Token, resp.SessionID, resp.UserID = raw, sessionID, ch.UserID
		resp.ExpiresAt = time.Now().Add(s.cfg.SessionTTL).UTC()
		return nil
	})
	if err != nil {
		if errors.Is(err, authn.ErrUnauthorized) || errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusUnauthorized, "AUTHN_MFA_INVALID_CODE", "ungültiger oder abgelaufener Code")
			return
		}
		writeInternalError(w, "mfa-verify", err)
		return
	}
	s.mfaTries.consume(req.Challenge)
	writeJSON(w, http.StatusOK, resp)
}

// errMFAActive: Ein aktiver Faktor darf nicht allein mit dem Token ersetzt
// werden; mfaDisable verlangt das Passwort.
var errMFAActive = errors.New("mfa bereits aktiv")

func (s *Server) mfaEnroll(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := TenantFromCtx(r.Context()), UserFromCtx(r.Context())
	secret, err := authn.GenerateTOTPSecret()
	if err != nil {
		writeInternalError(w, "mfa-enroll-gen", err)
		return
	}
	var username string
	err = s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		var active bool
		if err := tx.QueryRow(r.Context(), `
			SELECT username, COALESCE(mfa_secret,'') <> '' FROM user_account WHERE id = $1 AND tenant_id = $2`,
			userID, tenantID).Scan(&username, &active); err != nil {
			return err
		}
		if active {
			return errMFAActive
		}
		_, err := tx.Exec(r.Context(),
			`UPDATE user_account SET mfa_pending_secret = $1 WHERE id = $2 AND tenant_id = $3`, secret, userID, tenantID)
		return err
	})
	if errors.Is(err, errMFAActive) {
		writeError(w, http.StatusConflict, "MFA_ALREADY_ENABLED", "2FA ist bereits aktiv — zuerst deaktivieren")
		return
	}
	if err != nil {
		writeInternalError(w, "mfa-enroll", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"secret":       secret,
		"otpauth_uri":  authn.ProvisioningURI(secret, "TALVIX", username),
		"confirm_with": "POST /api/v1/auth/mfa/enable {code}",
	})
}

func (s *Server) mfaEnable(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := TenantFromCtx(r.Context()), UserFromCtx(r.Context())
	var req struct {
		Code string `json:"code"`
	}
	if err := decodeLimited(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_JSON", "ungültiger JSON-Body")
		return
	}
	err := s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		var pending *string
		if err := tx.QueryRow(r.Context(), `SELECT mfa_pending_secret FROM user_account WHERE id = $1 AND tenant_id = $2`, userID, tenantID).Scan(&pending); err != nil {
			return err
		}
		if pending == nil || *pending == "" || !authn.VerifyTOTP(*pending, req.Code, time.Now()) {
			return authn.ErrUnauthorized
		}
		_, err := tx.Exec(r.Context(),
			`UPDATE user_account SET mfa_secret = mfa_pending_secret, mfa_pending_secret = NULL WHERE id = $1 AND tenant_id = $2`, userID, tenantID)
		if err != nil {
			return err
		}
		return audit.Append(r.Context(), tx, audit.Entry{
			TenantID: tenantID, Actor: userID.String(), Action: "mfa_enable", ObjType: "user", ObjID: userID.String(),
		})
	})
	if err != nil {
		if errors.Is(err, authn.ErrUnauthorized) || errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusUnauthorized, "AUTHN_MFA_INVALID_CODE", "ungültiger Bestätigungscode")
			return
		}
		writeInternalError(w, "mfa-enable", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "mfa_enabled"})
}

func (s *Server) mfaDisable(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := TenantFromCtx(r.Context()), UserFromCtx(r.Context())
	var req struct {
		Password string `json:"password"`
	}
	if err := decodeLimited(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_JSON", "ungültiger JSON-Body")
		return
	}
	err := s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		var hash string
		if err := tx.QueryRow(r.Context(), `SELECT password_hash FROM user_account WHERE id = $1 AND tenant_id = $2`, userID, tenantID).Scan(&hash); err != nil {
			return err
		}
		if err := authn.VerifyPassword(req.Password, hash); err != nil {
			return authn.ErrUnauthorized
		}
		_, err := tx.Exec(r.Context(),
			`UPDATE user_account SET mfa_secret = NULL, mfa_pending_secret = NULL WHERE id = $1 AND tenant_id = $2`, userID, tenantID)
		if err != nil {
			return err
		}
		return audit.Append(r.Context(), tx, audit.Entry{
			TenantID: tenantID, Actor: userID.String(), Action: "mfa_disable", ObjType: "user", ObjID: userID.String(),
		})
	})
	if err != nil {
		if errors.Is(err, authn.ErrUnauthorized) || errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusUnauthorized, "AUTHN_INVALID_CREDENTIALS", "ungültige Zugangsdaten")
			return
		}
		writeInternalError(w, "mfa-disable", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "mfa_disabled"})
}

// ---------- OIDC ----------

type oidcState struct {
	TenantID uuid.UUID `json:"t"`
	Nonce    string    `json:"n"`
	ReturnTo string    `json:"r"`
	Exp      int64     `json:"e"`
}

// oidcBrowser liegt als HttpOnly-Cookie im Browser, der die Anmeldung begonnen
// hat. Ohne passendes Cookie ist ein State wertlos (Schutz vor Login-CSRF), und
// der PKCE-Verifier steht nicht in der URL.
type oidcBrowser struct {
	Nonce    string `json:"n"`
	Verifier string `json:"v"`
	Exp      int64  `json:"e"`
}

const oidcCookie = "talvix_oidc"

func (s *Server) setOIDCCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: oidcCookie, Value: value, Path: "/api/v1/auth/oidc", MaxAge: maxAge, HttpOnly: true,
		Secure: strings.HasPrefix(s.cfg.OIDCRedirectURI, "https://"), SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) oidcClient() *authn.OIDCClient {
	return authn.NewOIDCClient(authn.OIDCConfig{
		Issuer:       s.cfg.OIDCIssuer,
		ClientID:     s.cfg.OIDCClientID,
		ClientSecret: s.cfg.OIDCClientSecret(),
		RedirectURI:  s.cfg.OIDCRedirectURI,
	})
}

func (s *Server) oidcLogin(w http.ResponseWriter, r *http.Request) {
	tenantName := r.URL.Query().Get("tenant")
	returnTo := r.URL.Query().Get("return_to")
	if returnTo == "" {
		returnTo = "/"
	}
	if !strings.HasPrefix(returnTo, "/") || strings.HasPrefix(returnTo, "//") {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_RETURN", "return_to muss ein lokaler Pfad sein")
		return
	}
	tenantID, err := resolveTenant(r.Context(), s.pool, tenantName)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "AUTHN_UNKNOWN_TENANT", "unbekannter Mandant")
		return
	}
	verifier, challenge, err := authn.NewPKCEPair()
	if err != nil {
		writeInternalError(w, "oidc-pkce", err)
		return
	}
	nonce, err := authn.NewNonce()
	if err != nil {
		writeInternalError(w, "oidc-nonce", err)
		return
	}
	exp := time.Now().Add(10 * time.Minute).Unix()
	state, err := signPayload(s.cfg.MFAChallengeSecret(), oidcState{
		TenantID: tenantID, Nonce: nonce, ReturnTo: returnTo, Exp: exp,
	})
	if err != nil {
		writeInternalError(w, "oidc-state", err)
		return
	}
	cookie, err := signPayload(s.cfg.MFAChallengeSecret(), oidcBrowser{Nonce: nonce, Verifier: verifier, Exp: exp})
	if err != nil {
		writeInternalError(w, "oidc-cookie", err)
		return
	}
	client := s.oidcClient()
	disc, err := client.Discover()
	if err != nil {
		writeInternalError(w, "oidc-discovery", err)
		return
	}
	q := url.Values{}
	q.Set("client_id", s.cfg.OIDCClientID)
	q.Set("response_type", "code")
	q.Set("scope", "openid profile email")
	q.Set("redirect_uri", s.cfg.OIDCRedirectURI) // Pflicht, siehe config.Load
	q.Set("state", state)
	q.Set("nonce", nonce)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	s.setOIDCCookie(w, cookie, 600)
	http.Redirect(w, r, disc.AuthorizationEndpoint+"?"+q.Encode(), http.StatusFound)
}

func (s *Server) oidcCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	code, stateToken := q.Get("code"), q.Get("state")
	if code == "" || stateToken == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_REQUIRED", "code und state sind Pflicht")
		return
	}
	var st oidcState
	if err := parseSignedPayload(s.cfg.MFAChallengeSecret(), stateToken, &st); err != nil || time.Now().Unix() > st.Exp {
		writeError(w, http.StatusUnauthorized, "AUTHN_OIDC_STATE", "State ungültig oder abgelaufen")
		return
	}
	var br oidcBrowser
	ck, err := r.Cookie(oidcCookie)
	if err != nil || parseSignedPayload(s.cfg.MFAChallengeSecret(), ck.Value, &br) != nil ||
		time.Now().Unix() > br.Exp || br.Nonce == "" || br.Nonce != st.Nonce {
		writeError(w, http.StatusUnauthorized, "AUTHN_OIDC_STATE", "Anmeldung wurde nicht in diesem Browser begonnen")
		return
	}
	s.setOIDCCookie(w, "", -1)
	client := s.oidcClient()
	idToken, err := client.ExchangeCode(code, br.Verifier)
	if err != nil {
		writeInternalError(w, "oidc-exchange", err)
		return
	}
	claims, err := client.VerifyIDToken(idToken)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "AUTHN_OIDC_TOKEN", technical(w, err.Error()))
		return
	}
	if claims.Nonce != st.Nonce {
		writeError(w, http.StatusUnauthorized, "AUTHN_OIDC_NONCE", "Nonce stimmt nicht überein")
		return
	}
	username := claims.Username()
	resp, err := s.sessionForExternalUser(r.Context(), st.TenantID, username, s.cfg.OIDCJITProvisioning, "oidc:"+claims.Subject)
	if err != nil {
		if errors.Is(err, authn.ErrUnauthorized) {
			writeError(w, http.StatusForbidden, "AUTHZ_USER_UNKNOWN", "Benutzer existiert nicht (JIT-Provisionierung deaktiviert)")
			return
		}
		writeInternalError(w, "oidc-session", err)
		return
	}
	target := s.cfg.OIDCClientOrigin + st.ReturnTo
	// Token im Fragment: wird nicht an Server/Proxies geloggt.
	target += "#token=" + resp.Token + "&session_id=" + resp.SessionID.String()
	http.Redirect(w, r, target, http.StatusFound)
}

// sessionForExternalUser findet (oder provisioniert per JIT) einen lokalen
// Benutzer und erstellt eine Session. Für OIDC/LDAP gemeinsam genutzt.
// JIT-Anlage erhält (falls vorhanden) die Rolle VIEWER — keine stillen
// Zusatzrechte; höhere Rollen vergibt ein Admin explizit.
func (s *Server) sessionForExternalUser(ctx context.Context, tenantID uuid.UUID, username string, jit bool, source string) (loginResponse, error) {
	resp := loginResponse{TenantID: tenantID}
	err := s.pool.WithTenant(ctx, tenantID, func(tx pgx.Tx) error {
		var userID uuid.UUID
		err := tx.QueryRow(ctx,
			`SELECT id FROM user_account WHERE tenant_id = $1 AND username = $2 AND status = 'active'`, tenantID, username).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			if !jit {
				return authn.ErrUnauthorized
			}
			randomPw := make([]byte, 16)
			_, _ = rand.Read(randomPw)
			hash, herr := authn.HashPassword(hex.EncodeToString(randomPw), s.cfg.BcryptCost)
			if herr != nil {
				return herr
			}
			if err := tx.QueryRow(ctx, `
				INSERT INTO user_account (tenant_id, username, password_hash, created_by)
				VALUES ($1,$2,$3,$4) RETURNING id`,
				tenantID, username, hash, source).Scan(&userID); err != nil {
				return err
			}
			_, _ = tx.Exec(ctx, `
				INSERT INTO role_assignment (tenant_id, user_id, role_id)
				SELECT $1, $2, id FROM role WHERE tenant_id = $1 AND name = 'VIEWER'
				ON CONFLICT (tenant_id, user_id, role_id) DO NOTHING`, tenantID, userID)
		} else if err != nil {
			return err
		}
		raw, sessionID, err := authn.CreateSession(ctx, tx, tenantID, userID, s.cfg.SessionTTL)
		if err != nil {
			return err
		}
		resp.Token, resp.SessionID, resp.UserID = raw, sessionID, userID
		resp.ExpiresAt = time.Now().Add(s.cfg.SessionTTL).UTC()
		return audit.Append(ctx, tx, audit.Entry{
			TenantID: tenantID, Actor: userID.String(), Action: "external_login",
			ObjType: "user", ObjID: userID.String(), NewValue: map[string]any{"source": source, "username": username},
		})
	})
	return resp, err
}

func (s *Server) ssoStub(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	hint := i18n.Text("siehe docs/CONNECTOR_API.md")
	if provider == "ldap" {
		hint = "LDAP-Login: POST /api/v1/auth/ldap"
	}
	writeError(w, http.StatusNotImplemented, "SSO_NOT_IMPLEMENTED", i18n.T("SSO-Provider %q ist in diesem Build nicht aktiviert (%s)", provider, hint))
}

// ---------- SCIM 2.0 (Minimal-Provisionierung) ----------

func (s *Server) scimCreateUser(w http.ResponseWriter, r *http.Request) {
	tenantID := TenantFromCtx(r.Context())
	var req struct {
		UserName string `json:"userName"`
		Active   *bool  `json:"active"`
	}
	if err := decodeLimited(w, r, &req); err != nil || strings.TrimSpace(req.UserName) == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_REQUIRED", "userName ist Pflicht")
		return
	}
	status := "active"
	if req.Active != nil && !*req.Active {
		status = "locked"
	}
	actor := UserFromCtx(r.Context()).String()
	var newID uuid.UUID
	err := s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := s.scimAuthorize(r.Context(), tx, "create"); err != nil {
			return err
		}
		randomPw := make([]byte, 16)
		_, _ = rand.Read(randomPw)
		hash, err := authn.HashPassword(hex.EncodeToString(randomPw), s.cfg.BcryptCost)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(r.Context(), `
			INSERT INTO user_account (tenant_id, username, password_hash, status, created_by)
			VALUES ($1,$2,$3,$4,$5) RETURNING id`,
			tenantID, strings.TrimSpace(req.UserName), hash, status, actor).Scan(&newID); err != nil {
			return err
		}
		return audit.Append(r.Context(), tx, audit.Entry{
			TenantID: tenantID, Actor: actor, Action: "scim_create", ObjType: "user", ObjID: newID.String(),
			NewValue: map[string]any{"username": req.UserName},
		})
	})
	if err != nil {
		if errors.Is(err, authz.ErrForbidden) {
			writeError(w, http.StatusForbidden, "AUTHZ_DENIED", "keine Berechtigung")
			return
		}
		permErr(w, "scim-create", err)
		return
	}
	w.Header().Set("Content-Type", "application/scim+json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"schemas":  []string{"urn:ietf:params:scim:schemas:core:2.0"},
		"id":       newID.String(),
		"userName": req.UserName,
		"active":   status == "active",
	})
}

func (s *Server) scimListUsers(w http.ResponseWriter, r *http.Request) {
	tenantID := TenantFromCtx(r.Context())
	type scimUser struct {
		ID       string `json:"id"`
		UserName string `json:"userName"`
		Active   bool   `json:"active"`
	}
	var users []scimUser
	err := s.pool.WithTenant(r.Context(), tenantID, func(tx pgx.Tx) error {
		if err := s.scimAuthorize(r.Context(), tx, "display"); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(),
			`SELECT id, username, status FROM user_account WHERE tenant_id = $1 ORDER BY username`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var u struct {
				ID       uuid.UUID
				UserName string
				Status   string
			}
			var active bool
			if err := rows.Scan(&u.ID, &u.UserName, &u.Status); err != nil {
				return err
			}
			active = u.Status == "active"
			users = append(users, scimUser{ID: u.ID.String(), UserName: u.UserName, Active: active})
		}
		return rows.Err()
	})
	if err != nil {
		if errors.Is(err, authz.ErrForbidden) {
			writeError(w, http.StatusForbidden, "AUTHZ_DENIED", "keine Berechtigung")
			return
		}
		writeInternalError(w, "scim-list", err)
		return
	}
	if users == nil {
		users = []scimUser{}
	}
	w.Header().Set("Content-Type", "application/scim+json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"schemas":      []string{"urn:ietf:params:scim:schemas:core:2.0"},
		"totalResults": len(users),
		"Resources":    users,
	})
}

// scimAuthorize verlangt user/<activity> — auch bei API-Keys, denn der Key
// handelt im Namen seines Erstellers. Keys brauchen zusätzlich den Scope "scim".
func (s *Server) scimAuthorize(ctx context.Context, tx pgx.Tx, activity string) error {
	if scopes := scopesFromCtx(ctx); scopes != nil && !containsString(scopes, "scim") && !containsString(scopes, "*") {
		return authz.ErrForbidden
	}
	return CheckPermission(ctx, tx, "user", "*", activity)
}
