package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/talvix/server/internal/authn"
	"github.com/talvix/server/internal/config"
	"github.com/talvix/server/internal/db"
)

// Integrationstests der HTTP-/WebSocket-Schnittstelle gegen eine echte
// PostgreSQL-Datenbank (TALVIX_TEST_DB_DSN, Rolle OHNE Superuser-Rechte, da
// Superuser RLS umgehen). Jeder Test legt eigene Mandanten an.

const testPassword = "Geheim-1234"

type testEnv struct {
	t        *testing.T
	pool     *db.Pool
	url      string
	srv      *Server
	tenant   string
	tenantID uuid.UUID
	adminID  uuid.UUID
}

func dbConfig(t *testing.T) *pgxpool.Config {
	t.Helper()
	dsn := os.Getenv("TALVIX_TEST_DB_DSN")
	if dsn == "" {
		t.Skip("TALVIX_TEST_DB_DSN nicht gesetzt — Integrationstest übersprungen")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("DSN: %v", err)
	}
	cfg.MaxConns = 6
	return cfg
}

func openPool(t *testing.T, cfg *pgxpool.Config) *db.Pool {
	t.Helper()
	p, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Pool: %v", err)
	}
	t.Cleanup(p.Close)
	return &db.Pool{Pool: p}
}

// migrateDB wendet die Migrationen an; die Advisory-Sperre serialisiert dies
// über alle parallel laufenden Test-Pakete.
func migrateDB(t *testing.T, pool *db.Pool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	sqlDB := stdlib.OpenDBFromPool(pool.Pool)
	defer sqlDB.Close()
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		t.Fatalf("Verbindung: %v", err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock(7420260001)`); err != nil {
		t.Fatalf("Migrationssperre: %v", err)
	}
	defer func() { _, _ = conn.ExecContext(ctx, `SELECT pg_advisory_unlock(7420260001)`) }()
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpContext(ctx, sqlDB, "../../db/migrations"); err != nil {
		t.Fatalf("goose up: %v", err)
	}
}

// newEnv startet den Server mit unverändertem Pool — wie in Produktion, also
// unter einer Rolle, für die RLS gilt.
func newEnv(t *testing.T, opts ...func(*config.Config)) *testEnv {
	t.Helper()
	setup := openPool(t, dbConfig(t))
	migrateDB(t, setup)

	e := &testEnv{t: t, tenant: "IT-API-" + uuid.NewString()}
	if err := setup.QueryRow(context.Background(),
		`INSERT INTO tenant (name) VALUES ($1) RETURNING id`, e.tenant).Scan(&e.tenantID); err != nil {
		t.Fatalf("Mandant: %v", err)
	}
	e.pool = openPool(t, dbConfig(t))

	e.adminID = e.addUser("admin")
	e.grant(e.adminID, "ADMIN", map[string][]string{
		"user/*": {"create", "lock", "display"}, "tenant/*": {"create", "display"},
		"role/*": {"create", "display", "change"}, "session/*": {"display", "delete"},
		"audit/*": {"display"}, "apikey/*": {"create", "display", "delete"},
		"transaction/MM.PUR.001": {"execute"},
	})

	cfg := config.Config{SessionTTL: time.Hour, BcryptCost: 10, PasswordMinLength: 8, DBDSN: "it-" + e.tenant}
	for _, opt := range opts {
		opt(&cfg)
	}
	srv := New(cfg, e.pool)
	ts := httptest.NewServer(srv)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := errors.Join(srv.ShutdownWS(ctx), srv.Close(ctx)); err != nil {
			t.Errorf("Server beenden: %v", err)
		}
		ts.Close()
	})
	e.srv = srv
	e.url = ts.URL
	return e
}

func (e *testEnv) tx(fn func(ctx context.Context, tx pgx.Tx) error) {
	e.t.Helper()
	ctx := context.Background()
	if err := e.pool.WithTenant(ctx, e.tenantID, func(tx pgx.Tx) error { return fn(ctx, tx) }); err != nil {
		e.t.Fatalf("Testdaten: %v", err)
	}
}

func (e *testEnv) addUser(name string) uuid.UUID {
	e.t.Helper()
	hash, err := authn.HashPassword(testPassword, 10)
	if err != nil {
		e.t.Fatal(err)
	}
	var id uuid.UUID
	e.tx(func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO user_account (tenant_id, username, password_hash) VALUES ($1,$2,$3) RETURNING id`,
			e.tenantID, name, hash).Scan(&id)
	})
	return id
}

// grant legt eine Rolle mit Berechtigungen ("typ/name" → Aktivitäten) an.
func (e *testEnv) grant(userID uuid.UUID, role string, perms map[string][]string) uuid.UUID {
	e.t.Helper()
	var roleID uuid.UUID
	e.tx(func(ctx context.Context, tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO role (tenant_id, name) VALUES ($1,$2) RETURNING id`, e.tenantID, role).Scan(&roleID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO role_assignment (tenant_id, user_id, role_id) VALUES ($1,$2,$3)`, e.tenantID, userID, roleID); err != nil {
			return err
		}
		for obj, activities := range perms {
			typ, name, _ := strings.Cut(obj, "/")
			var objID uuid.UUID
			if err := tx.QueryRow(ctx, `
				INSERT INTO perm_object (tenant_id, obj_type, obj_name) VALUES ($1,$2,$3)
				ON CONFLICT (tenant_id, obj_type, obj_name) DO UPDATE SET obj_name = EXCLUDED.obj_name RETURNING id`,
				e.tenantID, typ, name).Scan(&objID); err != nil {
				return err
			}
			for _, a := range activities {
				var actID uuid.UUID
				if err := tx.QueryRow(ctx, `
					INSERT INTO perm_activity (object_id, activity) VALUES ($1,$2)
					ON CONFLICT (object_id, activity) DO UPDATE SET activity = EXCLUDED.activity RETURNING id`,
					objID, a).Scan(&actID); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `INSERT INTO role_perm (tenant_id, role_id, object_id, activity_id) VALUES ($1,$2,$3,$4)`,
					e.tenantID, roleID, objID, actID); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return roleID
}

// userStatus liest den Status direkt aus der Datenbank.
func (e *testEnv) userStatus(id uuid.UUID) (status string) {
	e.t.Helper()
	e.tx(func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT status FROM user_account WHERE id = $1`, id).Scan(&status)
	})
	return status
}

type apiResp struct {
	status int
	body   map[string]any
	raw    string
}

func (r apiResp) str(key string) string { s, _ := r.body[key].(string); return s }

func (e *testEnv) call(method, path, token, body string) apiResp {
	e.t.Helper()
	req, err := http.NewRequest(method, e.url+path, bytes.NewBufferString(body))
	if err != nil {
		e.t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{Timeout: 15 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		e.t.Fatal(err)
	}
	out := apiResp{status: res.StatusCode, raw: string(raw)}
	_ = json.Unmarshal(raw, &out.body)
	return out
}

// want prüft Status und (falls angegeben) Fehlercode.
func (e *testEnv) want(r apiResp, status int, code, what string) {
	e.t.Helper()
	if r.status != status || (code != "" && r.str("code") != code) {
		e.t.Fatalf("%s: erwartet %d %s, bekam %d %s", what, status, code, r.status, strings.TrimSpace(r.raw))
	}
}

func (e *testEnv) loginRaw(user, password string) apiResp {
	e.t.Helper()
	b, _ := json.Marshal(map[string]string{"tenant": e.tenant, "username": user, "password": password})
	return e.call("POST", "/api/v1/auth/login", "", string(b))
}

func (e *testEnv) login(user, password string) string {
	e.t.Helper()
	r := e.loginRaw(user, password)
	e.want(r, 200, "", "Login "+user)
	if r.str("token") == "" {
		e.t.Fatalf("Login ohne Token: %s", r.raw)
	}
	return r.str("token")
}

// ---------- Login ----------

func TestIntegrationLogin(t *testing.T) {
	e := newEnv(t)

	r := e.loginRaw("admin", testPassword)
	e.want(r, 200, "", "Login")
	if len(r.str("token")) != 64 || r.str("user_id") != e.adminID.String() || r.str("tenant_id") != e.tenantID.String() {
		t.Fatalf("Login-Antwort unvollständig: %s", r.raw)
	}
	exp, err := time.Parse(time.RFC3339, r.str("expires_at"))
	if err != nil || time.Until(exp) < 55*time.Minute || time.Until(exp) > 65*time.Minute {
		t.Fatalf("expires_at passt nicht zur TTL von 1h: %q", r.str("expires_at"))
	}
	// Das Roh-Token darf nirgends gespeichert sein, nur sein Hash.
	var n int
	if err := e.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM session WHERE tenant_id = $1 AND token_hash <> $2`, e.tenantID, r.str("token")).Scan(&n); err != nil || n != 1 {
		t.Fatalf("erwartet genau eine Session mit gehashtem Token: n=%d err=%v", n, err)
	}

	valid := `{"tenant":"` + e.tenant + `","username":"admin","password":"`
	cases := []struct {
		name, body string
		status     int
		code       string
	}{
		{"falsches Passwort", valid + `falsch-1234"}`, 401, "AUTHN_INVALID_CREDENTIALS"},
		{"unbekannter Benutzer", `{"tenant":"` + e.tenant + `","username":"niemand","password":"x"}`, 401, "AUTHN_INVALID_CREDENTIALS"},
		{"unbekannter Mandant", `{"tenant":"gibt-es-nicht","username":"admin","password":"x"}`, 401, "AUTHN_UNKNOWN_TENANT"},
		{"leerer Body", ``, 400, "VALIDATION_INVALID_JSON"},
		{"leeres Objekt", `{}`, 400, "VALIDATION_REQUIRED"},
		{"kaputtes JSON", `{"tenant":`, 400, "VALIDATION_INVALID_JSON"},
		{"falscher Typ", `{"tenant":1,"username":"a","password":"b"}`, 400, "VALIDATION_INVALID_JSON"},
		{"zu großer Body", valid + strings.Repeat("x", 9<<10) + `"}`, 400, "VALIDATION_INVALID_JSON"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := e.call("POST", "/api/v1/auth/login", "", c.body)
			if r.status != c.status || r.str("code") != c.code {
				t.Errorf("erwartet %d %s, bekam %d %s", c.status, c.code, r.status, r.raw)
			}
			if r.str("token") != "" {
				t.Error("Fehlerantwort enthält ein Token")
			}
		})
	}
}

// ---------- Session ----------

// Ein eben ausgestelltes Token muss gelten — mit unverändertem Pool, d. h. so
// wie der Server unter einer Nicht-Superuser-Rolle betrieben wird (ADR-0009).
func TestIntegrationSessionGueltigHTTP(t *testing.T) {
	e := newEnv(t)
	tok := e.login("admin", testPassword)
	e.want(e.call("GET", "/api/v1/auth/verify", tok, ""), 200, "", "verify direkt nach Login")
}

func TestIntegrationSessionGueltigWS(t *testing.T) {
	e := newEnv(t)
	tok := e.login("admin", testPassword)
	c := e.dial()
	if m := c.request("auth.login", "dialog", map[string]any{"token": tok}); m.Op != "auth.ok" {
		t.Fatalf("WS-Anmeldung direkt nach Login: erwartet auth.ok, bekam %s", m)
	}
}

func TestIntegrationVerifyUndLogout(t *testing.T) {
	e := newEnv(t)
	tok, andere := e.login("admin", testPassword), e.login("admin", testPassword)

	r := e.call("GET", "/api/v1/auth/verify", tok, "")
	e.want(r, 200, "", "verify")
	if r.str("user_id") != e.adminID.String() || r.str("tenant_id") != e.tenantID.String() {
		t.Fatalf("verify liefert falsche Identität: %s", r.raw)
	}
	e.want(e.call("GET", "/api/v1/auth/verify", "", ""), 401, "AUTHN_MISSING_TOKEN", "verify ohne Token")
	e.want(e.call("GET", "/api/v1/auth/verify", strings.Repeat("0", 64), ""), 401, "AUTHN_INVALID_TOKEN", "verify mit erfundenem Token")

	e.want(e.call("POST", "/api/v1/auth/logout", tok, ""), 200, "", "logout")
	e.want(e.call("GET", "/api/v1/auth/verify", tok, ""), 401, "AUTHN_INVALID_TOKEN", "verify nach Logout")
	e.want(e.call("POST", "/api/v1/auth/logout", tok, ""), 401, "AUTHN_INVALID_TOKEN", "zweiter Logout")
	e.want(e.call("GET", "/api/v1/auth/verify", andere, ""), 200, "", "andere Session bleibt gültig")
}

func TestIntegrationSessionAbgelaufen(t *testing.T) {
	e := newEnv(t)
	tok := e.login("admin", testPassword)
	e.want(e.call("GET", "/api/v1/auth/verify", tok, ""), 200, "", "verify vor Ablauf")
	if _, err := e.pool.Exec(context.Background(),
		`UPDATE session SET expires_at = now() - interval '1 minute' WHERE tenant_id = $1`, e.tenantID); err != nil {
		t.Fatal(err)
	}
	e.want(e.call("GET", "/api/v1/auth/verify", tok, ""), 401, "AUTHN_INVALID_TOKEN", "verify nach Ablauf")
	e.want(e.call("GET", "/api/v1/admin/users", tok, ""), 401, "AUTHN_INVALID_TOKEN", "Admin-Route nach Ablauf")
	c := e.dial()
	c.expectError(c.request("auth.login", "dialog", map[string]any{"token": tok}), "AUTHN_INVALID_TOKEN")
}

// ---------- Mandantentrennung ----------

func TestIntegrationMandantentrennung(t *testing.T) {
	a, b := newEnv(t), newEnv(t)
	bUser := b.addUser("nur-in-b")
	tokA := a.login("admin", testPassword)

	// Benutzer aus B existiert für A nicht.
	a.want(a.loginRaw("nur-in-b", testPassword), 401, "AUTHN_INVALID_CREDENTIALS", "B-Benutzer in A")
	r := a.call("GET", "/api/v1/admin/users", tokA, "")
	a.want(r, 200, "", "Benutzerliste A")
	if strings.Contains(r.raw, "nur-in-b") || strings.Contains(r.raw, b.adminID.String()) {
		t.Fatalf("Benutzerliste A enthält Daten aus B: %s", r.raw)
	}

	// Sperren über die Mandantengrenze: 404 und keine Wirkung.
	a.want(a.call("POST", "/api/v1/admin/users/"+bUser.String()+"/lock", tokA, "{}"), 404, "NOT_FOUND", "B-Benutzer aus A sperren")
	if s := b.userStatus(bUser); s != "active" {
		t.Fatalf("Benutzer in B hat Status %q", s)
	}

	// Sessions und API-Keys sind RLS-frei (G-09): Filter muss im Code greifen.
	tokB := b.login("admin", testPassword)
	r = a.call("GET", "/api/v1/admin/sessions", tokA, "")
	a.want(r, 200, "", "Sitzungsliste A")
	if strings.Contains(r.raw, b.adminID.String()) {
		t.Fatalf("Sitzungsliste A enthält Sitzungen aus B: %s", r.raw)
	}
	r = b.call("POST", "/api/v1/admin/api-keys", tokB, `{"name":"b-key","scopes":["admin"]}`)
	b.want(r, 201, "", "Key in B")
	keyID, key := r.str("id"), r.str("key")
	a.want(a.call("DELETE", "/api/v1/admin/api-keys/"+keyID, tokA, ""), 404, "NOT_FOUND", "B-Key aus A widerrufen")
	b.want(b.call("GET", "/api/v1/admin/users", key, ""), 200, "", "B-Key gilt weiterhin")
}

// Eine Rollen-ID aus Mandant B ist für A „nicht gefunden". Fremdschlüssel
// prüfen ohne RLS — ohne eigene Prüfung entsteht eine mandantenübergreifende Zeile.
func TestIntegrationFremdeRolleNichtZuweisbar(t *testing.T) {
	a, b := newEnv(t), newEnv(t)
	fremd := b.grant(b.adminID, "NUR_B", nil)
	tok := a.login("admin", testPassword)
	for path, body := range map[string]string{
		"/users": `{"username":"admin"}`,
		"/perms": `{"obj_type":"user","obj_name":"*","activity":"display"}`,
	} {
		t.Run(path, func(t *testing.T) {
			r := a.call("POST", "/api/v1/admin/roles/"+fremd.String()+path, tok, body)
			if r.status != 404 {
				t.Errorf("Rolle aus Mandant B: erwartet 404, bekam %d %s", r.status, r.raw)
			}
		})
	}
}

// ---------- Berechtigungen ----------

func TestIntegrationAdminOhneBerechtigung(t *testing.T) {
	e := newEnv(t)
	opfer := e.addUser("opfer")
	e.addUser("ohne-rechte")
	tok := e.login("ohne-rechte", testPassword)
	id := opfer.String()
	routes := []struct{ method, path, body string }{
		{"GET", "/api/v1/admin/users", ""},
		{"POST", "/api/v1/admin/users", `{"username":"neu","password":"Geheim-1234"}`},
		{"POST", "/api/v1/admin/users/" + id + "/lock", "{}"},
		{"POST", "/api/v1/admin/users/" + id + "/unlock", "{}"},
		{"GET", "/api/v1/admin/tenants", ""},
		{"POST", "/api/v1/admin/tenants", `{"name":"x"}`},
		{"GET", "/api/v1/admin/roles", ""},
		{"POST", "/api/v1/admin/roles", `{"name":"x"}`},
		{"POST", "/api/v1/admin/roles/" + id + "/perms", `{"obj_type":"user","obj_name":"*","activity":"create"}`},
		{"POST", "/api/v1/admin/roles/" + id + "/users", `{"username":"ohne-rechte"}`},
		{"GET", "/api/v1/admin/sessions", ""},
		{"DELETE", "/api/v1/admin/sessions/" + id, ""},
		{"GET", "/api/v1/admin/audit", ""},
		{"GET", "/api/v1/admin/audit/export?format=csv", ""},
		{"GET", "/api/v1/admin/messages", ""},
		{"POST", "/api/v1/admin/messages", `{"title":"x"}`},
		{"GET", "/api/v1/admin/api-keys", ""},
		{"POST", "/api/v1/admin/api-keys", `{"name":"x","scopes":["*"]}`},
		{"DELETE", "/api/v1/admin/api-keys/" + id, ""},
		{"GET", "/api/v1/admin/webhooks", ""},
		{"POST", "/api/v1/admin/webhooks", `{"name":"x","url":"http://127.0.0.1:1/"}`},
		{"DELETE", "/api/v1/admin/webhooks/" + id, ""},
		{"POST", "/api/v1/admin/webhooks/" + id + "/test", "{}"},
		{"GET", "/api/v1/admin/connectors", ""},
		{"GET", "/scim/v2/Users", ""},
	}
	for _, rt := range routes {
		t.Run(rt.method+" "+strings.ReplaceAll(rt.path, id, "{id}"), func(t *testing.T) {
			if r := e.call(rt.method, rt.path, tok, rt.body); r.status != 403 || r.str("code") != "AUTHZ_DENIED" {
				t.Errorf("ohne Berechtigung: erwartet 403 AUTHZ_DENIED, bekam %d %s", r.status, r.raw)
			}
			if r := e.call(rt.method, rt.path, "", rt.body); r.status != 401 {
				t.Errorf("ohne Token: erwartet 401, bekam %d %s", r.status, r.raw)
			}
		})
	}
	if s := e.userStatus(opfer); s != "active" {
		t.Fatalf("Benutzer wurde trotz 403 verändert: %q", s)
	}
}

// Abgelaufene Rollenzuordnung (valid_to) darf keine Rechte mehr geben.
func TestIntegrationRolleAbgelaufen(t *testing.T) {
	e := newEnv(t)
	tok := e.login("admin", testPassword)
	e.want(e.call("GET", "/api/v1/admin/users", tok, ""), 200, "", "vor Ablauf")
	e.tx(func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE role_assignment SET valid_to = now() - interval '1 minute' WHERE user_id = $1`, e.adminID)
		return err
	})
	e.want(e.call("GET", "/api/v1/admin/users", tok, ""), 403, "AUTHZ_DENIED", "nach Ablauf")
}

func TestIntegrationBenutzerAnlegenUndSperren(t *testing.T) {
	e := newEnv(t)
	tok := e.login("admin", testPassword)

	r := e.call("POST", "/api/v1/admin/users", tok, `{"username":"neu","password":"Start-12345","roles":["ADMIN"]}`)
	e.want(r, 201, "", "Benutzer anlegen")
	id := r.str("id")
	userTok := e.login("neu", "Start-12345")
	e.want(e.call("GET", "/api/v1/admin/users", userTok, ""), 200, "", "zugewiesene Rolle wirkt")

	e.want(e.call("POST", "/api/v1/admin/users", tok, `{"username":"kurz","password":"1234567"}`), 400, "VALIDATION_PASSWORD_POLICY", "zu kurzes Passwort")
	e.want(e.call("POST", "/api/v1/admin/users", tok, `{"username":"halb","password":"Start-12345","roles":["GIBTSNICHT"]}`), 400, "VALIDATION_UNKNOWN_ROLE", "unbekannte Rolle")
	e.want(e.loginRaw("halb", "Start-12345"), 401, "AUTHN_INVALID_CREDENTIALS", "Anlage muss zurückgerollt sein")
	e.want(e.call("POST", "/api/v1/admin/users", tok, `{"username":"x","password":"Start-12345","is_admin":true}`), 400, "VALIDATION_INVALID_JSON", "unbekanntes Feld")
	e.want(e.call("POST", "/api/v1/admin/users", tok, `{"username":"x","password":"`+strings.Repeat("a", 70<<10)+`"}`), 400, "VALIDATION_INVALID_JSON", "zu großer Body")

	e.want(e.call("POST", "/api/v1/admin/users/"+id+"/lock", tok, "{}"), 200, "", "sperren")
	e.want(e.call("GET", "/api/v1/auth/verify", userTok, ""), 401, "AUTHN_INVALID_TOKEN", "Token nach Sperre")
	e.want(e.loginRaw("neu", "Start-12345"), 401, "AUTHN_INVALID_CREDENTIALS", "Login nach Sperre")
	e.want(e.call("POST", "/api/v1/admin/users/"+id+"/unlock", tok, "{}"), 200, "", "entsperren")
	e.want(e.call("GET", "/api/v1/auth/verify", userTok, ""), 401, "AUTHN_INVALID_TOKEN", "altes Token bleibt nach Entsperren ungültig")
	e.login("neu", "Start-12345")
	e.want(e.call("POST", "/api/v1/admin/users/"+uuid.NewString()+"/lock", tok, "{}"), 404, "NOT_FOUND", "unbekannter Benutzer")

	// Jede Änderung ist auditiert, Passwörter stehen nicht im Log.
	r = e.call("GET", "/api/v1/admin/audit?obj_id="+id, tok, "")
	e.want(r, 200, "", "Audit")
	var got []string
	entries, _ := r.body["entries"].([]any)
	for _, x := range entries {
		got = append(got, x.(map[string]any)["action"].(string))
	}
	if strings.Join(got, ",") != "unlock,lock,create" {
		t.Fatalf("Audit-Aktionen: %v", got)
	}
	if strings.Contains(r.raw, "Start-12345") {
		t.Fatal("Passwort steht im Audit-Log")
	}
}

// Doppelter Benutzername ist ein Eingabefehler (4xx), kein interner Fehler.
func TestIntegrationBenutzerDoppelt(t *testing.T) {
	e := newEnv(t)
	tok := e.login("admin", testPassword)
	r := e.call("POST", "/api/v1/admin/users", tok, `{"username":"admin","password":"Start-12345"}`)
	if r.status < 400 || r.status > 499 {
		t.Fatalf("doppelter Benutzername: erwartet 4xx, bekam %d %s", r.status, r.raw)
	}
}

// ---------- API-Keys ----------

func TestIntegrationAPIKey(t *testing.T) {
	e := newEnv(t)
	tok := e.login("admin", testPassword)
	create := func(scopes string) (id, key string) {
		r := e.call("POST", "/api/v1/admin/api-keys", tok, `{"name":"k","scopes":`+scopes+`}`)
		e.want(r, 201, "", "Key anlegen")
		return r.str("id"), r.str("key")
	}
	adminKeyID, adminKey := create(`["admin"]`)
	_, scimKey := create(`["scim"]`)
	_, leerKey := create(`[]`)

	e.want(e.call("GET", "/api/v1/admin/users", adminKey, ""), 200, "", "Scope admin")
	e.want(e.call("GET", "/api/v1/admin/users", scimKey, ""), 403, "AUTHZ_API_KEY_SCOPE", "Scope scim auf Admin-Route")
	e.want(e.call("GET", "/api/v1/admin/users", leerKey, ""), 403, "AUTHZ_API_KEY_SCOPE", "ohne Scope auf Admin-Route")
	e.want(e.call("GET", "/scim/v2/Users", scimKey, ""), 200, "", "Scope scim auf SCIM-Route")
	e.want(e.call("GET", "/scim/v2/Users", leerKey, ""), 403, "AUTHZ_DENIED", "ohne Scope auf SCIM-Route")

	// Der Roh-Key erscheint nur bei der Anlage.
	for _, path := range []string{"/api/v1/admin/api-keys", "/api/v1/admin/audit"} {
		if r := e.call("GET", path, tok, ""); r.status != 200 || strings.Contains(r.raw, adminKey) {
			t.Fatalf("%s: Status %d oder Roh-Key enthalten", path, r.status)
		}
	}

	e.want(e.call("DELETE", "/api/v1/admin/api-keys/"+adminKeyID, tok, ""), 200, "", "widerrufen")
	e.want(e.call("GET", "/api/v1/admin/users", adminKey, ""), 401, "AUTHN_INVALID_TOKEN", "nach Widerruf")
	e.want(e.call("DELETE", "/api/v1/admin/api-keys/"+adminKeyID, tok, ""), 404, "NOT_FOUND", "zweiter Widerruf")

	if _, err := e.pool.Exec(context.Background(),
		`UPDATE api_key SET expires_at = now() - interval '1 minute' WHERE tenant_id = $1`, e.tenantID); err != nil {
		t.Fatal(err)
	}
	e.want(e.call("GET", "/scim/v2/Users", scimKey, ""), 401, "AUTHN_INVALID_TOKEN", "abgelaufener Key")
}

// ---------- MFA ----------

func TestIntegrationMFA(t *testing.T) {
	e := newEnv(t)
	tok := e.login("admin", testPassword)
	r := e.call("POST", "/api/v1/auth/mfa/enroll", tok, "{}")
	e.want(r, 200, "", "enroll")
	secret := r.str("secret")
	code := func(at time.Time) string {
		c, err := authn.TOTPCode(secret, at)
		if err != nil {
			t.Fatal(err)
		}
		return `"` + c + `"`
	}
	alt := code(time.Now().Add(-time.Hour)) // sicher außerhalb der ±1-Schritt-Toleranz

	e.want(e.call("POST", "/api/v1/auth/mfa/enable", tok, `{"code":`+alt+`}`), 401, "AUTHN_MFA_INVALID_CODE", "enable mit altem Code")
	e.login("admin", testPassword) // vor der Aktivierung kein zweiter Faktor
	e.want(e.call("POST", "/api/v1/auth/mfa/enable", tok, `{"code":`+code(time.Now())+`}`), 200, "", "enable")

	r = e.loginRaw("admin", testPassword)
	e.want(r, 200, "", "Login mit MFA")
	if r.str("token") != "" || r.body["mfa_required"] != true || r.str("challenge") == "" {
		t.Fatalf("erwartet Challenge ohne Token: %s", r.raw)
	}
	ch := r.str("challenge")
	verify := func(challenge, code string) apiResp {
		return e.call("POST", "/api/v1/auth/mfa/verify", "", `{"challenge":"`+challenge+`","code":`+code+`}`)
	}
	e.want(verify(ch, alt), 401, "AUTHN_MFA_INVALID_CODE", "alter Code")
	e.want(verify("x"+ch, code(time.Now())), 401, "AUTHN_MFA_CHALLENGE", "manipulierte Challenge")
	r = verify(ch, code(time.Now()))
	e.want(r, 200, "", "MFA-Verifikation")
	mfaTok := r.str("token")
	e.want(e.call("GET", "/api/v1/auth/verify", mfaTok, ""), 200, "", "Token nach MFA")

	e.want(e.call("POST", "/api/v1/auth/mfa/disable", mfaTok, `{"password":"falsch"}`), 401, "AUTHN_INVALID_CREDENTIALS", "disable mit falschem Passwort")
	e.want(e.call("POST", "/api/v1/auth/mfa/disable", mfaTok, `{"password":"`+testPassword+`"}`), 200, "", "disable")
	e.login("admin", testPassword)
}

// ---------- CORS ----------

// Der Client (AdminPanel) ruft DELETE-Routen von einer anderen Origin auf;
// ohne DELETE im Preflight blockiert der Browser die Anfrage.
func TestIntegrationCORSPreflightMethoden(t *testing.T) {
	e := newEnv(t)
	for _, m := range []string{"GET", "POST", "DELETE"} {
		req, err := http.NewRequest(http.MethodOptions, e.url+"/api/v1/admin/api-keys/x", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", "http://localhost:5173")
		req.Header.Set("Access-Control-Request-Method", m)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if got := res.Header.Get("Access-Control-Allow-Methods"); !strings.Contains(got, m) {
			t.Errorf("Preflight für %s: Access-Control-Allow-Methods = %q", m, got)
		}
	}
}

// ---------- WebSocket ----------

type wsReply struct {
	Op      string         `json:"op"`
	ReqID   string         `json:"req_id"`
	Payload map[string]any `json:"payload"`
	Error   *WSError       `json:"error"`
}

func (m wsReply) String() string { b, _ := json.Marshal(m); return string(b) }

type wsClient struct {
	t *testing.T
	*websocket.Conn
}

func (e *testEnv) dial() *wsClient {
	e.t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(e.url, "http")+"/ws", nil)
	if err != nil {
		e.t.Fatalf("WS-Verbindung: %v", err)
	}
	e.t.Cleanup(func() { conn.Close() })
	return &wsClient{e.t, conn}
}

// dialAuth verbindet und meldet den Benutzer an.
func (e *testEnv) dialAuth(user string) *wsClient {
	e.t.Helper()
	c := e.dial()
	if m := c.request("auth.login", "dialog", map[string]any{"token": e.login(user, testPassword)}); m.Op != "auth.ok" {
		e.t.Fatalf("WS-Anmeldung: %s", m)
	}
	return c
}

// closeCleanly schließt wie ein Browserfenster, Close allein wie ein Netzabbruch.
func (c *wsClient) closeCleanly() {
	c.t.Helper()
	msg := websocket.FormatCloseMessage(websocket.CloseGoingAway, "")
	if err := c.WriteControl(websocket.CloseMessage, msg, time.Now().Add(time.Second)); err != nil {
		c.t.Fatal(err)
	}
	c.Close()
}

func (c *wsClient) read() wsReply {
	c.t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	var m wsReply
	if err := c.ReadJSON(&m); err != nil {
		c.t.Fatalf("WS lesen: %v", err)
	}
	return m
}

func (c *wsClient) request(op, channel string, payload map[string]any) wsReply {
	c.t.Helper()
	id := uuid.NewString()
	if err := c.WriteJSON(map[string]any{"op": op, "req_id": id, "channel": channel, "payload": payload}); err != nil {
		c.t.Fatalf("WS senden: %v", err)
	}
	m := c.read()
	if m.ReqID != id {
		c.t.Fatalf("Antwort auf %s hat falsche req_id: %s", op, m)
	}
	return m
}

func (c *wsClient) expectError(m wsReply, code string) {
	c.t.Helper()
	if m.Op != "error" || m.Error == nil || m.Error.Code != code {
		c.t.Fatalf("erwartet Fehler %s, bekam %s", code, m)
	}
}

func (c *wsClient) expectClosed() {
	c.t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	_, data, err := c.ReadMessage()
	if err == nil {
		c.t.Fatalf("Verbindung müsste geschlossen sein, bekam %s", data)
	}
	if ne, ok := err.(interface{ Timeout() bool }); ok && ne.Timeout() {
		c.t.Fatal("Server hat die Verbindung nicht geschlossen")
	}
}

func TestIntegrationWSAuth(t *testing.T) {
	e := newEnv(t)

	t.Run("Operation vor Anmeldung", func(t *testing.T) {
		c := e.dial()
		c.expectError(c.request("txn.start", "dialog", map[string]any{"action_code": "MM.PUR.001"}), "AUTH_REQUIRED")
		c.expectClosed()
	})
	t.Run("ungültiges Token", func(t *testing.T) {
		c := e.dial()
		c.expectError(c.request("auth.login", "dialog", map[string]any{"token": "falsch"}), "AUTHN_INVALID_TOKEN")
		c.expectClosed()
	})
	t.Run("fehlendes Token", func(t *testing.T) {
		c := e.dial()
		c.expectError(c.request("auth.login", "dialog", map[string]any{}), "VALIDATION_INVALID_JSON")
		c.expectClosed()
	})
	t.Run("fremde Origin", func(t *testing.T) {
		_, res, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(e.url, "http")+"/ws", http.Header{"Origin": {"http://evil.example"}})
		if err == nil || res == nil || res.StatusCode != 403 {
			t.Fatalf("erwartet 403 beim Upgrade, bekam %v", err)
		}
	})
	t.Run("gültiges Token", func(t *testing.T) {
		c := e.dialAuth("admin")
		c.expectError(c.request("auth.login", "dialog", map[string]any{"token": "x"}), "AUTH_ALREADY_AUTHENTICATED")
		c.expectError(c.request("gibt.es.nicht", "dialog", nil), "PROTOCOL_UNKNOWN_OP")
		c.expectError(c.request("screen.render", "fremd", nil), "PROTOCOL_INVALID_CHANNEL")
		if err := c.WriteMessage(websocket.TextMessage, []byte("{kaputt")); err != nil {
			t.Fatal(err)
		}
		c.expectError(c.read(), "PROTOCOL_INVALID_JSON")
		// Verbindung überlebt Protokollfehler.
		c.expectError(c.request("screen.render", "dialog", nil), "TXN_NOT_ACTIVE")
	})
	t.Run("Logout beendet Session und Verbindung", func(t *testing.T) {
		tok := e.login("admin", testPassword)
		c := e.dial()
		c.request("auth.login", "dialog", map[string]any{"token": tok})
		if m := c.request("auth.logout", "dialog", nil); m.Op != "response" {
			t.Fatalf("Logout: %s", m)
		}
		c.expectClosed()
		if r := e.call("GET", "/api/v1/auth/verify", tok, ""); r.status != 401 {
			t.Fatalf("Token nach WS-Logout: erwartet 401, bekam %d", r.status)
		}
	})
}

func startTxn(c *wsClient) wsReply {
	c.t.Helper()
	return c.request("txn.start", "dialog", map[string]any{"action_code": "MM.PUR.001"})
}

func TestIntegrationWSTransaktion(t *testing.T) {
	e := newEnv(t)
	c := e.dialAuth("admin")
	c.expectError(c.request("txn.start", "dialog", map[string]any{"action_code": "ME21N"}), "AUTHZ_DENIED")
	c.expectError(c.request("txn.start", "dialog", map[string]any{"action_code": "FI.GEHEIM.001"}), "TXN_UNKNOWN_CODE")

	m := startTxn(c)
	if m.Op != "response" || m.Payload["txn_id"] == nil || m.Payload["screen"] == nil {
		t.Fatalf("txn.start: %s", m)
	}
	m = c.request("screen.input", "dialog", map[string]any{
		"txn_id": m.Payload["txn_id"], "ok_code": "SAVE", "field_values": map[string]any{"MENGE": 5, "LIFNR": "100"},
	})
	if m.Op != "response" || m.Payload["screen"] == nil || m.Payload["navigate"] != nil {
		t.Fatalf("screen.input: %s", m)
	}
	var neu string
	e.tx(func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT new_value->>'MENGE' FROM audit_log WHERE obj_type = 'screen' AND action = 'SAVE'`).Scan(&neu)
	})
	if neu != "5" {
		t.Fatalf("Eingabe nicht auditiert: MENGE=%q", neu)
	}
}

// waitTxn versucht den Start, bis die Sperre frei ist (Freigabe läuft
// asynchron nach dem Verbindungsende).
func waitTxn(c *wsClient) wsReply {
	c.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		m := startTxn(c)
		if m.Op == "response" || time.Now().After(deadline) {
			return m
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestIntegrationWSSperrkonflikt(t *testing.T) {
	e := newEnv(t)
	e.grant(e.addUser("zweiter"), "EINKAUF", map[string][]string{"transaction/MM.PUR.001": {"execute"}})
	eins, zwei := e.dialAuth("admin"), e.dialAuth("zweiter")
	if m := startTxn(eins); m.Op != "response" {
		t.Fatalf("erste Transaktion: %s", m)
	}
	zwei.expectError(startTxn(zwei), "LOCK_CONFLICT")
	eins.closeCleanly()
	if m := waitTxn(zwei); m.Op != "response" {
		t.Fatalf("Sperre nach Verbindungsende nicht freigegeben: %s", m)
	}
}

// Zwei Fenster desselben Benutzers: Das Schließen des einen darf die Sperre des
// noch offenen anderen nicht mitlöschen.
func TestIntegrationWSSperreZweiFenster(t *testing.T) {
	e := newEnv(t)
	e.grant(e.addUser("zweiter"), "EINKAUF", map[string][]string{"transaction/MM.PUR.001": {"execute"}})
	fensterA, fensterB, zwei := e.dialAuth("admin"), e.dialAuth("admin"), e.dialAuth("zweiter")
	for _, c := range []*wsClient{fensterA, fensterB} {
		if m := startTxn(c); m.Op != "response" {
			t.Fatalf("Transaktion starten: %s", m)
		}
	}
	fensterA.closeCleanly()
	// Beobachtungsfenster für die asynchrone Freigabe.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if m := startTxn(zwei); m.Op == "response" {
			t.Fatal("fremder Benutzer erhält die Sperre, obwohl Fenster B die Transaktion noch offen hat")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if m := fensterB.request("screen.render", "dialog", nil); m.Op != "response" {
		t.Fatalf("Fenster B: %s", m)
	}
}

// Vertrag (server/proto/messages.json, AdminLockUserRequest): nur user_id, die
// Operation heißt lock_user — ohne weitere Felder muss sie also sperren.
func TestIntegrationWSAdminLockUser(t *testing.T) {
	e := newEnv(t)
	ziel := e.addUser("ziel")
	c := e.dialAuth("admin")
	c.expectError(c.request("admin.lock_user", "dialog", map[string]any{"user_id": ziel.String()}), "AUTHZ_DENIED")
	if m := c.request("admin.lock_user", "admin", map[string]any{"user_id": ziel.String()}); m.Op != "response" {
		t.Fatalf("admin.lock_user: %s", m)
	}
	if s := e.userStatus(ziel); s != "locked" {
		t.Fatalf("Status nach admin.lock_user {user_id}: %q, erwartet locked", s)
	}
}

// Gelöschte Benutzer bleiben gelöscht, über REST wie über WebSocket.
func TestIntegrationGeloeschterBenutzerBleibtGeloescht(t *testing.T) {
	e := newEnv(t)
	ziel := e.addUser("ziel")
	e.tx(func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE user_account SET status = 'deleted' WHERE id = $1`, ziel)
		return err
	})
	tok, c := e.login("admin", testPassword), e.dialAuth("admin")
	for _, lock := range []bool{true, false} {
		path := map[bool]string{true: "/lock", false: "/unlock"}[lock]
		e.want(e.call("POST", "/api/v1/admin/users/"+ziel.String()+path, tok, "{}"), 409, "CONFLICT_USER_DELETED", path)
		e.want(e.call("POST", "/api/v1/admin/users/"+uuid.NewString()+path, tok, "{}"), 404, "NOT_FOUND", path+" unbekannt")
		c.expectError(c.request("admin.lock_user", "admin", map[string]any{"user_id": ziel.String(), "lock": lock}), "CONFLICT_USER_DELETED")
		if s := e.userStatus(ziel); s != "deleted" {
			t.Fatalf("lock=%v: Status %q, erwartet deleted", lock, s)
		}
	}
	e.tx(func(ctx context.Context, tx pgx.Tx) error {
		var n int
		err := tx.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE obj_id = $1`, ziel.String()).Scan(&n)
		if err == nil && n != 0 {
			t.Errorf("%d Audit-Einträge für abgelehnte Änderungen", n)
		}
		return err
	})
}

func TestIntegrationWSAdminOhneBerechtigung(t *testing.T) {
	e := newEnv(t)
	e.addUser("ohne-rechte")
	c := e.dialAuth("ohne-rechte")
	c.expectError(c.request("admin.create_user", "admin", map[string]any{"username": "neu", "password": testPassword}), "AUTHZ_DENIED")
	c.expectError(c.request("admin.lock_user", "admin", map[string]any{"user_id": e.adminID.String(), "lock": true}), "AUTHZ_DENIED")
	c.expectError(startTxn(c), "AUTHZ_DENIED")
	if s := e.userStatus(e.adminID); s != "active" {
		t.Fatalf("Admin wurde trotz fehlender Berechtigung gesperrt: %q", s)
	}
}
