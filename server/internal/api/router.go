// Package api implementiert die HTTP-Schnittstelle (REST):
// Healthchecks, Login/Logout, authentifizierte Routen mit Mandanten-Kontext.
package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/authn"
	"github.com/talvix/server/internal/authz"
	"github.com/talvix/server/internal/config"
	"github.com/talvix/server/internal/db"
	"github.com/talvix/server/internal/i18n"
)

// Server hält die Abhängigkeiten des HTTP-Servers.
type Server struct {
	cfg      config.Config
	pool     *db.Pool
	mux      *http.ServeMux
	handler  http.Handler
	wsServer *WSServer
	metrics  *metricsState

	bgCtx     context.Context // endet mit Close: Scheduler, Connector-Läufe
	bgCancel  context.CancelFunc
	bg        sync.WaitGroup // Hintergrundarbeit, auf die Close wartet
	bcrypt    chan struct{}  // begrenzt parallele Passwortprüfungen
	dummyHash func() string
	mfaTries  *attemptLimiter

	passwordTries *attemptLimiter // Wechsel des eigenen Passworts, je Benutzer
}

// New erstellt den Router.
func New(cfg config.Config, pool *db.Pool) *Server {
	s := &Server{cfg: cfg, pool: pool, mux: http.NewServeMux(), metrics: newMetricsState(),
		bcrypt: make(chan struct{}, max(1, runtime.NumCPU()/2)), mfaTries: newAttemptLimiter(), passwordTries: newAttemptLimiter()}
	s.bgCtx, s.bgCancel = context.WithCancel(context.Background())
	// Vergleichs-Hash mit denselben Kosten wie echte Passwörter: Nur so verrät
	// die Antwortzeit nicht, ob ein Benutzer existiert.
	s.dummyHash = sync.OnceValue(func() string {
		h, err := authn.HashPassword(uuid.NewString(), cfg.BcryptCost)
		if err != nil {
			log.Printf("dummy-hash: %v", err)
		}
		return h
	})
	s.wsServer = NewWSServer(cfg, pool)
	s.wsServer.emit = s.emitAsync
	if pool != nil {
		s.goBackground(func() { s.dummyHash() })
		s.goBackground(func() { s.wsServer.locks.refreshLoop(s.bgCtx) })
		s.goBackground(s.connectorScheduler)
	}
	s.routes()
	s.RegisterAdmin()
	// Kette: Metriken (außen) → Rate-Limit → CORS → Mux. Hijack-Delegation
	// im statusRecorder hält WebSocket-Upgrades funktionsfähig.
	s.handler = metricsMiddleware(
		languageMiddleware(rateLimitMiddleware(corsMiddleware(s.mux, cfg.AllowedOrigins), cfg.RateLimitPerMinute, cfg.TrustedProxies...)),
		s.metrics,
	)
	return s
}

func (s *Server) goBackground(fn func()) {
	s.bg.Add(1)
	go func() {
		defer s.bg.Done()
		fn()
	}()
}

// emitAsync stellt ein Webhook-Event im Hintergrund zu; Close wartet darauf.
func (s *Server) emitAsync(tenantID uuid.UUID, event string, payload any) {
	s.goBackground(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		emitWebhook(ctx, s.pool, tenantID, event, payload)
	})
}

// ShutdownWS schließt alle WebSocket-Verbindungen und gibt ihre Sperren frei.
func (s *Server) ShutdownWS(ctx context.Context) error { return s.wsServer.Shutdown(ctx) }

// Close bricht Hintergrundarbeit ab und wartet bis zum Ablauf von ctx auf ihr Ende.
func (s *Server) Close(ctx context.Context) error {
	s.bgCancel()
	done := make(chan struct{})
	go func() { s.bg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("Hintergrundarbeit nicht beendet: %w", ctx.Err())
	}
}

// verifyPassword prüft ein Passwort mit begrenzter Parallelität. Darf nicht
// innerhalb einer Transaktion laufen: bcrypt würde die DB-Verbindung blockieren.
func (s *Server) verifyPassword(ctx context.Context, password, hash string) error {
	select {
	case s.bcrypt <- struct{}{}:
		defer func() { <-s.bcrypt }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := authn.VerifyPassword(password, hash); err != nil {
		return authn.ErrUnauthorized
	}
	return nil
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.healthz)
	s.mux.HandleFunc("GET /readyz", s.readyz)
	s.mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		writeMetrics(w, s.metrics, s.cfg.MetricsToken, r)
	})
	s.mux.HandleFunc("POST /api/v1/auth/login", s.login)
	s.mux.HandleFunc("POST /api/v1/auth/logout", s.logout)
	s.mux.HandleFunc("GET /api/v1/auth/verify", RequireAuth(s.pool, s.verify))
	s.mux.HandleFunc("GET /ws", s.wsServer.HandleWebSocket)
	s.registerAuthExtra()
	s.registerFiles()
	s.registerPOS()
	if s.cfg.WebDir != "" {
		web, err := webHandler(s.cfg.WebDir)
		if err != nil {
			log.Printf("Weboberfläche wird nicht ausgeliefert: %v", err)
			return
		}
		s.mux.Handle("GET /", web)
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	securityHeaders(w)
	s.handler.ServeHTTP(w, r)
}

// languageMiddleware wählt die Sprache der Antwort. Sie steht im Antwort-Header,
// damit writeError sie ohne Anfrage kennt.
func languageMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Language", i18n.Match(r.Header.Get("Accept-Language")))
		next.ServeHTTP(w, r)
	})
}

// corsMiddleware erlaubt Browser-/Renderer-Origins (gleiche Allowlist wie
// beim WebSocket-Upgrade, siehe originAllowed). Ohne diese Middleware
// scheitert jeder Cross-Origin-Fetch aus dem Client (Vite :5173 oder
// Electron file://) bereits am Preflight mit "Failed to fetch".
// Auth läuft über Authorization-Header (keine Cookies) — Credentials-Mode
// wird daher nicht freigegeben.
func corsMiddleware(next http.Handler, origins []string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && originAllowed(origin, origins) {
			allowed := origin
			if origin == "null" || origin == "file://" {
				allowed = "*"
			}
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", allowed)
			h.Set("Vary", "Origin, Accept-Language")
			h.Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
			h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Accept-Language")
			h.Set("Access-Control-Max-Age", "86400")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.pool.Ping(ctx); err != nil {
		log.Printf("readyz: DB-Ping fehlgeschlagen: %v", err)
		writeError(w, http.StatusServiceUnavailable, "DB_UNAVAILABLE", "Datenbank nicht erreichbar")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

type loginRequest struct {
	Tenant   string `json:"tenant"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// loginResponse entspricht AuthLoginResponse in server/proto/openapi.yaml und
// client/src/shared/types.ts (Vertrag: eine Quelle, kein Drift).
// Bei aktiver TOTP-2FA enthält die Antwort stattdessen mfa_required+challenge.
type loginResponse struct {
	Token       string    `json:"token,omitempty"`
	SessionID   uuid.UUID `json:"session_id,omitempty"`
	UserID      uuid.UUID `json:"user_id"`
	TenantID    uuid.UUID `json:"tenant_id"`
	ExpiresAt   time.Time `json:"expires_at,omitempty"`
	MFARequired bool      `json:"mfa_required,omitempty"`
	Challenge   string    `json:"challenge,omitempty"`
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10))
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_JSON", "ungültiger JSON-Body")
		return
	}
	if req.Tenant == "" || req.Username == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_REQUIRED", "tenant, username und password sind Pflicht")
		return
	}
	tenantID, err := resolveTenant(r.Context(), s.pool, req.Tenant)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "AUTHN_UNKNOWN_TENANT", "unbekannter Mandant")
		return
	}

	resp, err := s.passwordLogin(r.Context(), tenantID, req.Username, req.Password)
	if err != nil {
		if errors.Is(err, authn.ErrUnauthorized) {
			writeError(w, http.StatusUnauthorized, "AUTHN_INVALID_CREDENTIALS", "ungültige Zugangsdaten")
			return
		}
		writeInternalError(w, "login", err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// passwordLogin prüft die Zugangsdaten und erstellt eine Session bzw. bei
// aktiver TOTP-2FA eine MFA-Challenge. Lesen, bcrypt und Schreiben sind bewusst
// getrennt, damit während bcrypt keine DB-Verbindung belegt ist.
func (s *Server) passwordLogin(ctx context.Context, tenantID uuid.UUID, username, password string) (loginResponse, error) {
	resp := loginResponse{TenantID: tenantID}
	var userID uuid.UUID
	var hash string
	var mfaSecret *string
	err := s.pool.WithTenant(ctx, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT id, password_hash, mfa_secret FROM user_account
			WHERE tenant_id = $1 AND username = $2 AND status = 'active'`, tenantID, username).
			Scan(&userID, &hash, &mfaSecret)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		_ = s.verifyPassword(ctx, password, s.dummyHash()) // Timing-Ausgleich, Ergebnis ignorieren
		return resp, authn.ErrUnauthorized
	}
	if err != nil {
		return resp, err
	}
	if err := s.verifyPassword(ctx, password, hash); err != nil {
		return resp, err
	}
	resp.UserID = userID
	if mfaSecret != nil && *mfaSecret != "" {
		resp.MFARequired = true
		resp.Challenge, err = s.makeMFAChallenge(tenantID, userID) // 5 Min. gültig
		return resp, err
	}
	err = s.pool.WithTenant(ctx, tenantID, func(tx pgx.Tx) error {
		// Passwort/Status können sich während bcrypt geändert haben.
		tag, err := tx.Exec(ctx, `
			UPDATE user_account SET last_login_at = now()
			WHERE id = $1 AND tenant_id = $2 AND status = 'active' AND password_hash = $3`, userID, tenantID, hash)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return authn.ErrUnauthorized
		}
		resp.Token, resp.SessionID, err = authn.CreateSession(ctx, tx, tenantID, userID, s.cfg.SessionTTL)
		return err
	})
	resp.ExpiresAt = time.Now().Add(s.cfg.SessionTTL).UTC()
	return resp, err
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	tok := bearer(r)
	if tok == "" {
		writeError(w, http.StatusUnauthorized, "AUTHN_MISSING_TOKEN", "kein Token")
		return
	}
	// Session-Lookup läuft mandantenlos per Token-Hash — kein WithTenant nötig.
	if _, _, err := authn.ValidateSession(r.Context(), s.pool, tok); err != nil {
		if errors.Is(err, authn.ErrUnauthorized) {
			writeError(w, http.StatusUnauthorized, "AUTHN_INVALID_TOKEN", "Token ungültig oder abgelaufen")
			return
		}
		writeInternalError(w, "logout-validate", err)
		return
	}
	if err := authn.DestroySession(r.Context(), s.pool, tok); err != nil {
		writeInternalError(w, "logout-destroy", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
}

// verify bestätigt eine Session (Client-Restore nach Neustart) und liefert
// die Identität des Tokens zurück. Vertrag: server/proto/openapi.yaml.
func (s *Server) verify(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":   UserFromCtx(r.Context()).String(),
		"tenant_id": TenantFromCtx(r.Context()).String(),
		"valid":     true,
	})
}

// resolveTenant löst den Mandanten anhand seines Namens auf (Tabelle tenant
// hat keine RLS — sie ist die Mandantentabelle selbst).
func resolveTenant(ctx context.Context, pool *db.Pool, name string) (uuid.UUID, error) {
	var id uuid.UUID
	err := pool.QueryRow(ctx, `
		SELECT id FROM tenant WHERE upper(name) = upper($1) AND status = 'active'
		ORDER BY name = $1 DESC, name LIMIT 1`, name).Scan(&id)
	return id, err
}

func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimPrefix(h, "Bearer ")
	}
	return ""
}

// RequireAuth ist Middleware: validiert Session-Token ODER API-Key und setzt
// Mandant/Benutzer (ggf. Scopes) in den Kontext. API-Keys sind im Bearer-Header
// wie Session-Token zu übergeben; Admin-Routen erfordern zusätzlich den Scope
// "admin" (oder "*"), SCIM-Routen den Scope "scim" (Prüfung im Handler), die
// Kassenschnittstelle den Scope "pos" (keyMayCall).
func RequireAuth(pool *db.Pool, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := bearer(r)
		if tok == "" {
			writeError(w, http.StatusUnauthorized, "AUTHN_MISSING_TOKEN", "kein Token")
			return
		}
		tenantID, userID, err := authn.ValidateSession(r.Context(), pool, tok)
		if err == nil {
			ctx := context.WithValue(r.Context(), ctxKeyTenant, tenantID)
			ctx = context.WithValue(ctx, ctxKeyUser, userID)
			next(w, r.WithContext(ctx))
			return
		}
		if !errors.Is(err, authn.ErrUnauthorized) {
			writeInternalError(w, "require-auth", err)
			return
		}
		// Fallback: API-Key (Hash-Lookup, Tabelle bewusst RLS-frei)
		kTenant, kUser, scopes, kerr := authenticateApiKey(r.Context(), pool, tok)
		if kerr != nil {
			if errors.Is(kerr, authn.ErrUnauthorized) {
				writeError(w, http.StatusUnauthorized, "AUTHN_INVALID_TOKEN", "Token ungültig oder abgelaufen")
				return
			}
			writeInternalError(w, "require-auth-apikey", kerr)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/v1/admin/") && !containsString(scopes, "admin") && !containsString(scopes, "*") {
			writeError(w, http.StatusForbidden, "AUTHZ_API_KEY_SCOPE", "API-Key benötigt den Scope admin")
			return
		}
		if !keyMayCall(r.URL.Path, scopes) {
			writeError(w, http.StatusForbidden, "AUTHZ_API_KEY_SCOPE", "Der Scope des API-Keys erlaubt diesen Aufruf nicht")
			return
		}
		ctx := context.WithValue(r.Context(), ctxKeyTenant, kTenant)
		ctx = context.WithValue(ctx, ctxKeyUser, kUser)
		ctx = context.WithValue(ctx, ctxKeyScopes, scopes)
		next(w, r.WithContext(ctx))
	}
}

// RequireSession lässt nur interaktive Sessions zu, keine API-Keys
// (z. B. 2FA-Verwaltung des eigenen Kontos).
func RequireSession(pool *db.Pool, next http.HandlerFunc) http.HandlerFunc {
	return RequireAuth(pool, func(w http.ResponseWriter, r *http.Request) {
		if scopesFromCtx(r.Context()) != nil {
			writeError(w, http.StatusForbidden, "AUTHZ_SESSION_REQUIRED", "mit API-Key nicht möglich")
			return
		}
		next(w, r)
	})
}

// authenticateApiKey löst einen Roh-Key per SHA-256-Hash in Mandant/Scopes auf.
func authenticateApiKey(ctx context.Context, pool *db.Pool, raw string) (tenantID, userID uuid.UUID, scopes []string, err error) {
	if raw == "" {
		return uuid.Nil, uuid.Nil, nil, authn.ErrUnauthorized
	}
	sum := sha256.Sum256([]byte(raw))
	hash := hex.EncodeToString(sum[:])
	var expiresAt, revokedAt *time.Time
	var createdBy *uuid.UUID
	err = pool.QueryRow(ctx, `
		SELECT tenant_id, COALESCE(scopes,'{}'), expires_at, revoked_at, created_by
		FROM api_key WHERE key_hash = $1`, hash).
		Scan(&tenantID, &scopes, &expiresAt, &revokedAt, &createdBy)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, uuid.Nil, nil, authn.ErrUnauthorized
		}
		return uuid.Nil, uuid.Nil, nil, err
	}
	if revokedAt != nil || (expiresAt != nil && time.Now().After(*expiresAt)) {
		return uuid.Nil, uuid.Nil, nil, authn.ErrUnauthorized
	}
	// Ein Key handelt im Namen seines Erstellers und endet mit ihm: gesperrte
	// Benutzer/Mandanten und Keys ohne Ersteller werden abgewiesen.
	if createdBy == nil {
		return uuid.Nil, uuid.Nil, nil, authn.ErrUnauthorized
	}
	if err := authn.CheckActive(ctx, pool, tenantID, *createdBy); err != nil {
		return uuid.Nil, uuid.Nil, nil, err
	}
	if _, err := pool.Exec(ctx, `
		UPDATE api_key SET last_used_at = now()
		WHERE key_hash = $1 AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute')`, hash); err != nil {
		log.Printf("api-key last_used_at: %v", err)
	}
	if scopes == nil {
		scopes = []string{} // nil bedeutet Session-Auth, siehe scopesFromCtx
	}
	return tenantID, *createdBy, scopes, nil
}

// scopesFromCtx liefert die API-Key-Scopes aus dem Kontext (nil = Session-Auth).
func scopesFromCtx(ctx context.Context) []string {
	if v, ok := ctx.Value(ctxKeyScopes).([]string); ok {
		return v
	}
	return nil
}

type ctxKey string

const (
	ctxKeyTenant ctxKey = "tenant"
	ctxKeyUser   ctxKey = "user"
	ctxKeyScopes ctxKey = "scopes"
)

// TenantFromCtx / UserFromCtx lesen Mandant/Benutzer aus dem Request-Kontext.
func TenantFromCtx(ctx context.Context) uuid.UUID {
	if v, ok := ctx.Value(ctxKeyTenant).(uuid.UUID); ok {
		return v
	}
	return uuid.Nil
}

func UserFromCtx(ctx context.Context) uuid.UUID {
	if v, ok := ctx.Value(ctxKeyUser).(uuid.UUID); ok {
		return v
	}
	return uuid.Nil
}

// CheckPermission ist Hilfsfunktion für Handler: serverseitiger Authority-Check (A2).
// Der Querier muss aus einer WithTenant-Transaktion stammen (RLS aktiv).
func CheckPermission(ctx context.Context, q authz.Querier, objType, objName, activity string) error {
	return authz.Check(ctx, q, TenantFromCtx(ctx), UserFromCtx(ctx), objType, objName, activity)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"type": "error", "code": code, "message": i18n.Label(w.Header().Get("Content-Language"), msg)})
}

// writeInternalError protokolliert den echten Fehler nur serverseitig und
// antwortet generisch — keine DB-/Stack-Details an den Client.
func writeInternalError(w http.ResponseWriter, was string, err error) {
	log.Printf("%s: %v", was, err)
	writeError(w, http.StatusInternalServerError, "INTERNAL", "interner Fehler")
}
