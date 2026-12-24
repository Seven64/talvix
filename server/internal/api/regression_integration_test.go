package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/authn"
)

// Regressionstests zu den Befunden des Audits vom 2026-12-23 (docs/TESTING.md).

func (e *testEnv) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	e.tx(func(ctx context.Context, tx pgx.Tx) error { return tx.QueryRow(ctx, sql, args...).Scan(&n) })
	return n
}

func (e *testEnv) exec(sql string, args ...any) {
	e.t.Helper()
	e.tx(func(ctx context.Context, tx pgx.Tx) error { _, err := tx.Exec(ctx, sql, args...); return err })
}

func (e *testEnv) grantConnector() {
	e.grant(e.adminID, "CONN", map[string][]string{
		"connector/*": {"create", "display", "update", "delete", "test", "run"},
		"webhook/*":   {"create", "display", "delete"},
	})
}

// ---------- Mandantentrennung ----------

// Gleicher Benutzername in zwei Mandanten: Es zählt nur das eigene Passwort.
func TestIntegrationLoginGleicherNameZweiMandanten(t *testing.T) {
	a, b := newEnv(t), newEnv(t)
	hash, err := authn.HashPassword("Anderes-Passwort-9", 10)
	if err != nil {
		t.Fatal(err)
	}
	b.exec(`UPDATE user_account SET password_hash = $1 WHERE id = $2`, hash, b.adminID)
	a.login("admin", testPassword)
	b.login("admin", "Anderes-Passwort-9")
	b.want(b.loginRaw("admin", testPassword), 401, "AUTHN_INVALID_CREDENTIALS", "Passwort des anderen Mandanten")
}

// Ein Connector darf Server-Geheimnisse weder beim Anlegen noch (Altbestand
// in der DB) beim Ausführen referenzieren.
func TestIntegrationConnectorKeineServerGeheimnisse(t *testing.T) {
	e := newEnv(t)
	e.grantConnector()
	tok := e.login("admin", testPassword)
	t.Setenv("TALVIX_DB_DSN", os.Getenv("TALVIX_TEST_DB_DSN"))

	var leaked bool
	ziel := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked = true
		_, _ = w.Write([]byte(`[]`))
	}))
	defer ziel.Close()
	for name, cfg := range map[string]string{
		"db_postgres": `{"dsn_env":"TALVIX_DB_DSN","query":"SELECT token_hash FROM session"}`,
		"rest_http":   `{"url":"` + ziel.URL + `","headers":{"X-Leak":{"$env":"TALVIX_DB_DSN"}}}`,
	} {
		body := `{"connector_id":"` + name + `","name":"` + name + `","config":` + cfg + `}`
		e.want(e.call("POST", "/api/v1/admin/connectors", tok, body), 400, "", "Anlegen "+name)

		id := uuid.New()
		e.exec(`INSERT INTO connector_config (id, tenant_id, connector_id, name, config) VALUES ($1,$2,$3,$4,$5::text::jsonb)`,
			id, e.tenantID, name, "alt-"+name, cfg)
		r := e.call("POST", "/api/v1/admin/connectors/"+id.String()+"/run", tok, "{}")
		if r.status == 200 && r.str("status") == "ok" {
			t.Fatalf("%s: Lauf mit Server-Geheimnis war erfolgreich: %s", name, r.raw)
		}
	}
	if leaked {
		t.Fatal("Server-Geheimnis wurde an das Ziel gesendet")
	}
	e.want(e.call("POST", "/api/v1/admin/webhooks", tok,
		`{"name":"w","url":"`+ziel.URL+`","secret_env":"TALVIX_MFA_SECRET"}`), 400, "VALIDATION_SECRET_ENV", "Webhook-Secret")
}

// Eine Datenbank-Quelle darf nur lesen.
func TestIntegrationConnectorQuelleNurLesend(t *testing.T) {
	e := newEnv(t)
	e.grantConnector()
	tok := e.login("admin", testPassword)
	t.Setenv("TALVIX_CONN_IT_DSN", os.Getenv("TALVIX_TEST_DB_DSN"))
	run := func(name, query string) apiResp {
		q, _ := json.Marshal(query)
		r := e.call("POST", "/api/v1/admin/connectors", tok,
			`{"connector_id":"db_postgres","name":"`+name+`","config":{"dsn_env":"TALVIX_CONN_IT_DSN","query":`+string(q)+`}}`)
		e.want(r, 201, "", "Connector "+name)
		return e.call("POST", "/api/v1/admin/connectors/"+r.str("id")+"/run", tok, "{}")
	}
	if r := run("lesen", "SELECT 1 AS n"); r.str("status") != "ok" {
		t.Fatalf("Lesen: %s", r.raw)
	}
	if n := e.count(`SELECT count(*) FROM connector_stage_row`); n != 1 {
		t.Fatalf("Staging-Zeilen: %d", n)
	}
	r := run("schreiben", "UPDATE tenant SET status = 'locked' WHERE id = '"+e.tenantID.String()+"' RETURNING id")
	if r.str("status") != "error" || !strings.Contains(r.raw, "25006") { // read_only_sql_transaction
		t.Fatalf("Schreiben muss scheitern: %s", r.raw)
	}
}

// ---------- Rechte ----------

func TestIntegrationSCIMAnlegenBrauchtCreate(t *testing.T) {
	e := newEnv(t)
	e.grant(e.addUser("leser"), "LESER", map[string][]string{"user/*": {"display"}})
	tok := e.login("leser", testPassword)
	e.want(e.call("GET", "/scim/v2/Users", tok, ""), 200, "", "SCIM lesen")
	e.want(e.call("POST", "/scim/v2/Users", tok, `{"userName":"neu"}`), 403, "AUTHZ_DENIED", "SCIM anlegen")
}

// user/create allein darf keine Rollen (und damit Rechte) vergeben.
func TestIntegrationRollenvergabeBrauchtRoleChange(t *testing.T) {
	e := newEnv(t)
	e.grant(e.addUser("helpdesk"), "HELPDESK", map[string][]string{"user/*": {"create"}})
	tok := e.login("helpdesk", testPassword)
	e.want(e.call("POST", "/api/v1/admin/users", tok, `{"username":"a1","password":"Geheim-1234"}`), 201, "", "ohne Rolle")
	e.want(e.call("POST", "/api/v1/admin/users", tok, `{"username":"a2","password":"Geheim-1234","roles":["ADMIN"]}`),
		403, "AUTHZ_DENIED", "mit Rolle")
	if n := e.count(`SELECT count(*) FROM user_account WHERE username = 'a2'`); n != 0 {
		t.Fatal("abgelehnter Benutzer wurde angelegt")
	}
}

func TestIntegrationPasswortLaenge(t *testing.T) {
	e := newEnv(t)
	tok := e.login("admin", testPassword)
	body := func(name string, n int) string {
		return `{"username":"` + name + `","password":"` + strings.Repeat("x", n) + `"}`
	}
	e.want(e.call("POST", "/api/v1/admin/users", tok, body("p7", 7)), 400, "VALIDATION_PASSWORD_POLICY", "7 Zeichen")
	e.want(e.call("POST", "/api/v1/admin/users", tok, body("p72", 72)), 201, "", "72 Byte")
	e.want(e.call("POST", "/api/v1/admin/users", tok, body("p73", 73)), 400, "VALIDATION_PASSWORD_POLICY", "73 Byte")
}

// ---------- Sperren von Benutzern und Mandanten ----------

func TestIntegrationSperreGiltFuerKeyUndSocket(t *testing.T) {
	e := newEnv(t)
	u := e.addUser("zweiter")
	e.grant(u, "ZWEITER", map[string][]string{
		"apikey/*": {"create"}, "user/*": {"display", "create"}, "transaction/MM.PUR.001": {"execute"},
	})
	r := e.call("POST", "/api/v1/admin/api-keys", e.login("zweiter", testPassword), `{"name":"k","scopes":["*"]}`)
	e.want(r, 201, "", "Key anlegen")
	key := r.str("key")
	e.want(e.call("GET", "/api/v1/admin/users", key, ""), 200, "", "Key vor Sperre")
	// API-Keys dürfen die 2FA ihres Erstellers nicht verändern.
	e.want(e.call("POST", "/api/v1/auth/mfa/enroll", key, "{}"), 403, "AUTHZ_SESSION_REQUIRED", "MFA mit Key")

	c := e.dialAuth("zweiter")
	if m := startTxn(c); m.Op != "response" {
		t.Fatalf("Transaktion: %s", m)
	}
	e.want(e.call("POST", "/api/v1/admin/users/"+u.String()+"/lock", e.login("admin", testPassword), ""), 200, "", "sperren")
	e.want(e.call("GET", "/api/v1/admin/users", key, ""), 401, "AUTHN_INVALID_TOKEN", "Key nach Sperre")
	c.expectError(c.request("admin.create_user", "admin", map[string]any{"username": "x", "password": testPassword}), "AUTHN_INVALID_TOKEN")
}

func TestIntegrationGesperrterMandant(t *testing.T) {
	e := newEnv(t)
	tok := e.login("admin", testPassword)
	e.want(e.call("GET", "/api/v1/auth/verify", tok, ""), 200, "", "vorher")
	e.exec(`UPDATE tenant SET status = 'locked' WHERE id = $1`, e.tenantID)
	e.want(e.call("GET", "/api/v1/auth/verify", tok, ""), 401, "AUTHN_INVALID_TOKEN", "nach Mandantensperre")
}

// ---------- MFA ----------

func TestIntegrationMFAChallengeEinmaligUndBegrenzt(t *testing.T) {
	e := newEnv(t)
	secret, err := authn.GenerateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	e.exec(`UPDATE user_account SET mfa_secret = $1 WHERE id = $2`, secret, e.adminID)
	verify := func(ch string, at time.Time) apiResp {
		code, err := authn.TOTPCode(secret, at)
		if err != nil {
			t.Fatal(err)
		}
		return e.call("POST", "/api/v1/auth/mfa/verify", "", `{"challenge":"`+ch+`","code":"`+code+`"}`)
	}
	ch := e.loginRaw("admin", testPassword).str("challenge")
	r := verify(ch, time.Now())
	e.want(r, 200, "", "erste Verwendung")
	e.want(verify(ch, time.Now()), 401, "AUTHN_MFA_CHALLENGE", "Wiederverwendung")
	e.want(e.call("POST", "/api/v1/auth/mfa/enroll", r.str("token"), "{}"), 409, "MFA_ALREADY_ENABLED", "Faktor ersetzen")

	// Andere Sekunde: Challenges sind deterministisch signiert (Ablauf in Sekunden).
	time.Sleep(1100 * time.Millisecond)
	ch = e.loginRaw("admin", testPassword).str("challenge")
	for i := 0; i < maxMFAAttempts; i++ {
		e.want(verify(ch, time.Now().Add(-time.Hour)), 401, "AUTHN_MFA_INVALID_CODE", "Fehlversuch")
	}
	e.want(verify(ch, time.Now()), 401, "AUTHN_MFA_CHALLENGE", "richtiger Code nach zu vielen Versuchen")
}

// ---------- Transaktionen und Sperren ----------

func (e *testEnv) lockCount() int { return e.count(`SELECT count(*) FROM lock_object`) }

func TestIntegrationWSTransaktionBeenden(t *testing.T) {
	e := newEnv(t)
	c := e.dialAuth("admin")
	eins, zwei := startTxn(c), startTxn(c) // zwei Tabs, gleiche Transaktion
	if eins.Op != "response" || zwei.Op != "response" {
		t.Fatalf("Start: %s / %s", eins, zwei)
	}
	id := func(m wsReply) map[string]any { return map[string]any{"txn_id": m.Payload["txn_id"]} }
	if m := c.request("txn.end", "dialog", id(eins)); m.Op != "response" {
		t.Fatalf("txn.end: %s", m)
	}
	if n := e.lockCount(); n != 1 {
		t.Fatalf("zweiter Tab hat seine Sperre verloren (%d)", n)
	}
	c.expectError(c.request("screen.input", "dialog", map[string]any{"txn_id": eins.Payload["txn_id"], "ok_code": "SAVE"}), "TXN_NOT_ACTIVE")
	// F3/Zurück beendet die Transaktion serverseitig.
	m := c.request("screen.input", "dialog", map[string]any{"txn_id": zwei.Payload["txn_id"], "ok_code": "/N"})
	if m.Op != "response" || m.Payload["navigate"] == nil {
		t.Fatalf("Zurück: %s", m)
	}
	if n := e.lockCount(); n != 0 {
		t.Fatalf("Sperre nach Zurück noch vorhanden (%d)", n)
	}
}

// Sperren eines abgestürzten Servers (kein Lebenszeichen) laufen ab.
func TestIntegrationWSVerwaisteSperre(t *testing.T) {
	e := newEnv(t)
	insert := func(age time.Duration) {
		e.exec(`DELETE FROM lock_object`)
		e.exec(`INSERT INTO lock_object (tenant_id, obj_type, obj_key, owner, locked_at)
		        VALUES ($1,'transaction','MM.PUR.001',$2, now() - $3::interval)`, e.tenantID, "user:"+uuid.NewString(), age.String())
	}
	c := e.dialAuth("admin")
	insert(time.Minute)
	c.expectError(startTxn(c), "LOCK_CONFLICT")
	insert(txnLockStaleAfter + time.Minute)
	if m := startTxn(c); m.Op != "response" {
		t.Fatalf("verwaiste Sperre blockiert weiter: %s", m)
	}
}

func TestIntegrationShutdownGibtSperrenFrei(t *testing.T) {
	e := newEnv(t)
	if m := startTxn(e.dialAuth("admin")); m.Op != "response" {
		t.Fatalf("Start: %s", m)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := e.srv.ShutdownWS(ctx); err != nil {
		t.Fatal(err)
	}
	if n := e.lockCount(); n != 0 {
		t.Fatalf("%d Sperren nach Shutdown", n)
	}
}

func TestIntegrationAuditMaskiertGeheimeFelder(t *testing.T) {
	e := newEnv(t)
	c := e.dialAuth("admin")
	m := startTxn(c)
	c.request("screen.input", "dialog", map[string]any{"txn_id": m.Payload["txn_id"], "ok_code": "SAVE",
		"field_values": map[string]any{"NEW_PASSWORD": "streng-geheim", "NAME": "x"}})
	if n := e.count(`SELECT count(*) FROM audit_log WHERE new_value->>'NAME' = 'x' AND new_value->>'NEW_PASSWORD' = '***'`); n != 1 {
		t.Fatalf("maskierter Eintrag fehlt (%d)", n)
	}
}

// ---------- Scheduler ----------

func TestIntegrationSchedulerFuehrtFaelligeAus(t *testing.T) {
	e := newEnv(t)
	add := func(name, cfg string) {
		e.exec(`INSERT INTO connector_config (tenant_id, connector_id, name, config, schedule_interval_minutes)
		        VALUES ($1,'file_csv',$2,$3::text::jsonb,5)`, e.tenantID, name, cfg)
	}
	add("gut", `{"content":"id;name\n1;A\n2;B","delimiter":";"}`)
	add("kaputt", `{}`)
	runs := func(status string) int {
		return e.count(`SELECT count(*) FROM connector_run WHERE status = $1`, status)
	}
	e.srv.runDueConnectors()
	deadline := time.Now().Add(10 * time.Second)
	for runs("ok")+runs("error") < 2 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if runs("ok") != 1 || runs("error") != 1 {
		t.Fatalf("Läufe: ok=%d error=%d", runs("ok"), runs("error"))
	}
	if n := e.count(`SELECT count(*) FROM connector_stage_row`); n != 2 {
		t.Fatalf("Staging-Zeilen: %d", n)
	}
	// Weder der erfolgreiche noch der fehlerhafte darf vor Ablauf erneut starten.
	due, err := e.srv.claimDueConnectors(context.Background(), e.tenantID)
	if err != nil || len(due) != 0 {
		t.Fatalf("sofort wieder fällig: %v %v", due, err)
	}
}

// Kaputter Body darf aus einem gewünschten Dry-Run keinen echten Lauf machen.
func TestIntegrationConnectorLaufKaputterBody(t *testing.T) {
	e := newEnv(t)
	e.grantConnector()
	tok := e.login("admin", testPassword)
	r := e.call("POST", "/api/v1/admin/connectors", tok, `{"connector_id":"file_csv","name":"c","config":{"content":"a\n1"}}`)
	e.want(r, 201, "", "anlegen")
	e.want(e.call("POST", "/api/v1/admin/connectors/"+r.str("id")+"/run", tok, `{"dry_run":tru`), 400, "VALIDATION_INVALID_JSON", "Lauf")
	if n := e.count(`SELECT count(*) FROM connector_run`); n != 0 {
		t.Fatalf("%d Läufe gestartet", n)
	}
}
