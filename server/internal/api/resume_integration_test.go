package api

import (
	"testing"
	"time"

	"github.com/talvix/server/internal/authn"
)

func (e *testEnv) dialToken(token string) *wsClient {
	e.t.Helper()
	c := e.dial()
	if m := c.request("auth.login", "dialog", map[string]any{"token": token}); m.Op != "auth.ok" {
		e.t.Fatalf("WS-Anmeldung: %s", m)
	}
	return c
}

func (c *wsClient) resume(ids ...any) (txns, missing []any) {
	c.t.Helper()
	m := c.request("txn.resume", "dialog", map[string]any{"txn_ids": ids})
	if m.Op != "response" {
		c.t.Fatalf("txn.resume: %s", m)
	}
	return m.Payload["txns"].([]any), m.Payload["missing"].([]any)
}

func (e *testEnv) waitLocks(n int, what string) {
	e.t.Helper()
	for end := time.Now().Add(5 * time.Second); e.lockCount() != n; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			e.t.Fatalf("%s: %d Sperren, erwartet %d", what, e.lockCount(), n)
		}
	}
}

func (e *testEnv) input(c *wsClient, id any, step int, ok string, fields map[string]any) wsReply {
	return c.request("screen.input", "dialog", map[string]any{"txn_id": id, "step": step, "ok_code": ok, "field_values": fields})
}

// Nach einem Abbruch geht dieselbe Transaktion weiter; eine Aktion, deren
// Antwort verloren ging, ist am Stand (step) erkennbar und läuft nie zweimal.
func TestIntegrationWSFortsetzen(t *testing.T) {
	e := newEnv(t)
	e.grant(e.adminID, "LAGER", map[string][]string{"transaction/MM01": {"execute"}, "transaction/MM02": {"execute"}})
	e.grant(e.addUser("zweiter"), "LAGER2", map[string][]string{"transaction/MM02": {"execute"}})
	token := e.login("admin", testPassword)
	c := e.dialToken(token)
	start := func(code string) any {
		m := c.request("txn.start", "dialog", map[string]any{"action_code": code})
		screenOf(t, m)
		return m.Payload["txn_id"]
	}
	neu := start("MM01")
	save := map[string]any{"number": "4711", "description": "Schraube"}

	// SAVE wird gesendet, die Antwort nie gelesen.
	if err := c.WriteJSON(map[string]any{"op": "screen.input", "req_id": "x", "payload": map[string]any{
		"txn_id": neu, "step": 0, "ok_code": "SAVE", "field_values": save}}); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(5 * time.Second); e.count(`SELECT count(*) FROM material`) == 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("nicht gesichert")
		}
	}
	c.Close()

	c = e.dialToken(token)
	txns, missing := c.resume(neu)
	if len(txns) != 1 || len(missing) != 0 {
		t.Fatalf("Fortsetzen: %v / %v", txns, missing)
	}
	got := txns[0].(map[string]any)
	msgs := got["screen"].(map[string]any)["messages"].([]any)
	if got["step"] != 1.0 || len(msgs) != 1 || msgs[0].(map[string]any)["type"] != "S" {
		t.Fatalf("Stand nach verlorener Antwort: %v", got)
	}
	// Wer den alten Stand kennt, kann nicht noch einmal buchen.
	c.expectError(e.input(c, neu, 0, "SAVE", map[string]any{"number": "", "description": "Schraube"}), "TXN_OUT_OF_SYNC")
	if n := e.count(`SELECT count(*) FROM material`); n != 1 {
		t.Fatalf("%d Materialien, erwartet 1", n)
	}

	// Die Objektsperre übersteht den Abbruch.
	bearb := start("MM02")
	if s, msg := screenOf(t, e.input(c, bearb, 0, "ENTER", map[string]any{"number": "4711"})); s["screen_id"] != "MM02.2" {
		t.Fatal(msg)
	}
	c.Close()
	fremd := e.dialAuth("zweiter")
	f := fremd.request("txn.start", "dialog", map[string]any{"action_code": "MM02"}).Payload["txn_id"]
	if s, _ := screenOf(t, e.input(fremd, f, 0, "ENTER", map[string]any{"number": "4711"})); s["screen_id"] != "MM02.1" {
		t.Fatal("Sperre während des Abbruchs verloren")
	}

	// Fremde Benutzer und andere Sitzungen desselben Benutzers bekommen nichts.
	if txns, missing := fremd.resume(bearb); len(txns) != 0 || len(missing) != 1 {
		t.Fatalf("fremder Benutzer: %v", txns)
	}
	andere := e.dialAuth("admin")
	if txns, _ := andere.resume(bearb, neu); len(txns) != 0 {
		t.Fatalf("andere Sitzung: %v", txns)
	}
	andere.request("txn.end", "dialog", map[string]any{"txn_id": bearb})
	if n := e.lockCount(); n != 1 {
		t.Fatalf("andere Sitzung hat beendet (%d Sperren)", n)
	}

	// Halboffene Verbindung: Der Server hat den Abbruch nicht bemerkt.
	alt := e.dialToken(token)
	if txns, _ := alt.resume(bearb); len(txns) != 1 {
		t.Fatal("nicht fortgesetzt")
	}
	c = e.dialToken(token)
	if txns, _ := c.resume(bearb); len(txns) != 1 || txns[0].(map[string]any)["step"] != 1.0 {
		t.Fatalf("Übernahme: %v", txns)
	}
	if _, msg := screenOf(t, e.input(c, bearb, 1, "SAVE", map[string]any{"description": "Mutter"})); msg[:1] != "S" {
		t.Fatalf("Sichern nach Übernahme: %s", msg)
	}
	alt.expectClosed()

	// Ohne Verbindung geschlossener Tab: txn.end wirkt auch auf geparkte.
	c.Close()
	c = e.dialToken(token)
	c.request("txn.end", "dialog", map[string]any{"txn_id": bearb})
	e.waitLocks(0, "txn.end nach Abbruch")
}

func TestIntegrationWSParkenEndet(t *testing.T) {
	e := newEnv(t)
	setGrace := func(d time.Duration) {
		e.srv.wsServer.txnMu.Lock()
		defer e.srv.wsServer.txnMu.Unlock()
		e.srv.wsServer.parkGrace = d
	}
	token := e.login("admin", testPassword)
	open := func() (*wsClient, any) {
		c := e.dialToken(token)
		m := startTxn(c)
		if m.Op != "response" {
			t.Fatalf("Start: %s", m)
		}
		return c, m.Payload["txn_id"]
	}

	c, _ := open()
	c.closeCleanly()
	e.waitLocks(0, "Fenster geschlossen")

	c, id := open()
	setGrace(100 * time.Millisecond)
	c.Close()
	e.waitLocks(0, "Frist abgelaufen")
	if _, missing := e.dialToken(token).resume(id); len(missing) != 1 {
		t.Fatal("abgelaufene Transaktion fortgesetzt")
	}
	setGrace(time.Minute)

	// Höchstmenge je Benutzer: Die älteste weicht, ihre Sperre wird mitgezählt.
	for range 2 {
		c := e.dialToken(token)
		for range maxTxnsPerConn {
			startTxn(c)
		}
		c.Close()
	}
	parked := func() (n int) {
		e.srv.wsServer.txnMu.Lock()
		defer e.srv.wsServer.txnMu.Unlock()
		for _, x := range e.srv.wsServer.txns {
			if x.conn == nil {
				n++
			}
		}
		return n
	}
	for end := time.Now().Add(5 * time.Second); parked() != maxParkedPerUser || e.srv.wsServer.pendingEnds() > 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%d geparkt, erwartet %d", parked(), maxParkedPerUser)
		}
	}
	if n := e.lockCount(); n != 1 {
		t.Fatalf("%d Sperren, erwartet 1", n)
	}

	c, _ = open()
	c.request("auth.logout", "dialog", nil)
	if err := e.srv.ShutdownWS(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := e.lockCount(); n != 0 {
		t.Fatalf("%d Sperren nach Shutdown mit geparkten Transaktionen", n)
	}
}

func TestIntegrationPasswortAendern(t *testing.T) {
	e := newEnv(t)
	const path, neu = "/api/v1/auth/password", "Neu-Geheim-5678"
	body := func(old, new string) string {
		return `{"current_password":"` + old + `","new_password":"` + new + `"}`
	}
	e.addUser("zweiter")
	tok, andere, fremd := e.login("admin", testPassword), e.login("admin", testPassword), e.login("zweiter", testPassword)

	e.want(e.call("POST", path, "", body(testPassword, neu)), 401, "AUTHN_MISSING_TOKEN", "ohne Anmeldung")
	e.want(e.call("POST", path, tok, body("", neu)), 400, "VALIDATION_REQUIRED", "ohne altes Passwort")
	e.want(e.call("POST", path, tok, body(testPassword, "kurz")), 400, "VALIDATION_PASSWORD_POLICY", "zu kurz")
	e.want(e.call("POST", path, tok, body(testPassword, testPassword)), 400, "VALIDATION_PASSWORD_POLICY", "unverändert")
	e.want(e.call("POST", path, tok, body("falsch", neu)), 401, "AUTHN_INVALID_CREDENTIALS", "altes Passwort falsch")
	e.want(e.call("POST", path, tok, body(testPassword, neu)), 200, "", "ändern")

	e.want(e.call("GET", "/api/v1/auth/verify", tok, ""), 200, "", "eigene Sitzung bleibt")
	e.want(e.call("GET", "/api/v1/auth/verify", andere, ""), 401, "AUTHN_INVALID_TOKEN", "andere Sitzung endet")
	e.want(e.call("GET", "/api/v1/auth/verify", fremd, ""), 200, "", "fremder Benutzer bleibt")
	e.want(e.loginRaw("admin", testPassword), 401, "AUTHN_INVALID_CREDENTIALS", "altes Passwort")
	e.login("admin", neu)
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'change_password' AND actor = $1`, e.adminID.String()); n != 1 {
		t.Fatalf("%d Audit-Einträge", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE concat(old_value, new_value) LIKE '%Geheim%' OR concat(old_value, new_value) LIKE '%$2a$%'`); n != 0 {
		t.Fatal("Passwort oder Hash im Audit-Log")
	}

	for range maxMFAAttempts {
		e.want(e.call("POST", path, tok, body("falsch", testPassword)), 401, "AUTHN_INVALID_CREDENTIALS", "Fehlversuch")
	}
	e.want(e.call("POST", path, tok, body(neu, testPassword)), 429, "RATE_LIMITED", "nach zu vielen Versuchen")

	// Per OIDC angelegt: Das zufällige Passwort kennt niemand.
	hash, err := authn.HashPassword("unbekannt-zufall", 4)
	if err != nil {
		t.Fatal(err)
	}
	extern := e.addUser("extern")
	e.exec(`UPDATE user_account SET created_by = 'oidc:abc' WHERE id = $1`, extern)
	extTok := e.login("extern", testPassword)
	e.exec(`UPDATE user_account SET password_hash = $2 WHERE id = $1`, extern, hash)
	e.want(e.call("POST", path, extTok, body(testPassword, neu)), 403, "AUTHZ_EXTERNAL_USER", "externes Konto")
}

func TestIntegrationAuditNamenUndExport(t *testing.T) {
	e := newEnv(t)
	tok := e.login("admin", testPassword)
	e.want(e.call("POST", "/api/v1/admin/roles", tok, `{"name":"NEU"}`), 201, "", "Rolle")
	const many = 1205
	e.exec(`INSERT INTO audit_log (tenant_id, actor, action, obj_type, obj_id, hash)
		SELECT $1, 'system', 'massen', 'test', n::text, 'h' FROM generate_series(1, $2::int) n`, e.tenantID, many)

	for _, actor := range []string{"ADMIN", e.adminID.String()} {
		r := e.call("GET", "/api/v1/admin/audit?actor="+actor, tok, "")
		list, _ := r.body["entries"].([]any)
		if len(list) == 0 {
			t.Fatalf("Filter %s: %s", actor, r.raw)
		}
		for _, x := range list {
			if row := x.(map[string]any); row["actor_name"] != "admin" || row["actor"] != e.adminID.String() {
				t.Fatalf("Akteur: %v", row)
			}
		}
	}
	list, _ := e.call("GET", "/api/v1/admin/audit?actor=niemand", tok, "").body["entries"].([]any)
	if len(list) != 0 {
		t.Fatal("unbekannter Akteur liefert Einträge")
	}
	r := e.call("GET", "/api/v1/admin/audit/export?format=json&action=massen", tok, "")
	if list, _ := r.body["entries"].([]any); len(list) != many || list[0].(map[string]any)["actor_name"] != "system" {
		t.Fatalf("JSON-Export: %d von %d", len(list), many)
	}
	r = e.call("GET", "/api/v1/admin/audit/export?format=json&action=nichts", tok, "")
	if list, ok := r.body["entries"].([]any); !ok || len(list) != 0 {
		t.Fatalf("leerer Export: %s", r.raw)
	}
	lines := 0
	for _, b := range e.call("GET", "/api/v1/admin/audit/export?format=csv&action=massen", tok, "").raw {
		if b == '\n' {
			lines++
		}
	}
	if lines != many+1 {
		t.Fatalf("CSV-Export: %d Zeilen, erwartet %d", lines, many+1)
	}
}
