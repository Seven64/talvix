package api

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/config"
)

func scriptingOn(c *config.Config) { c.UIScripting = true }

func (e *testEnv) scriptAudit() (rows []string) {
	e.t.Helper()
	e.tx(func(ctx context.Context, tx pgx.Tx) error {
		res, err := tx.Query(ctx, `SELECT action || ' ' || COALESCE(new_value::text, '') FROM audit_log
			WHERE tenant_id = $1 AND obj_type = 'script' ORDER BY id`, e.tenantID)
		if err != nil {
			return err
		}
		rows, err = pgx.CollectRows(res, pgx.RowTo[string])
		return err
	})
	return rows
}

func TestIntegrationSkriptAbgelehntOhneSchalter(t *testing.T) {
	e := newEnv(t)
	c := e.dial()
	m := c.request("auth.login", "dialog", map[string]any{"token": e.login("admin", testPassword)})
	if m.Op != "auth.ok" || m.Payload["scripting"] != false {
		t.Fatalf("Anmeldung meldet Scripting: %s", m)
	}
	c.expectError(c.request("script.start", "dialog", map[string]any{"name": "Test", "steps": 1}), "SCRIPT_DISABLED")
	if rows := e.scriptAudit(); len(rows) != 0 {
		t.Fatalf("Audit trotz Ablehnung: %v", rows)
	}
}

func TestIntegrationSkriptLauf(t *testing.T) {
	e := newEnv(t, scriptingOn)
	e.grant(e.adminID, "PFLEGE", map[string][]string{"transaction/SU01": {"execute"}, "transaction/MM01": {"execute"}})
	c := e.dial()
	m := c.request("auth.login", "dialog", map[string]any{"token": e.login("admin", testPassword)})
	if m.Payload["scripting"] != true {
		t.Fatalf("Anmeldung meldet Scripting nicht: %s", m)
	}
	start := func(name string, steps any) wsReply {
		return c.request("script.start", "dialog", map[string]any{"name": name, "steps": steps, "values": "geheim-4711"})
	}
	for _, bad := range []struct {
		name  string
		steps any
	}{{"", 1}, {strings.Repeat("x", 81), 1}, {"a\nb", 1}, {"x", 0}, {"x", 201}} {
		c.expectError(start(bad.name, bad.steps), "VALIDATION_INVALID_VALUE")
	}
	begin := func(code string) wsReply {
		return c.request("txn.start", "dialog", map[string]any{"action_code": code})
	}
	offen := begin("SU01").Payload["txn_id"]

	m = start("Wareneingang", 3)
	run := m.Payload["run_id"]
	if m.Op != "response" || run == nil {
		t.Fatalf("Start: %s", m)
	}
	c.expectError(start("zweites", 1), "SCRIPT_RUNNING")
	// Benutzerpflege ist im Lauf gesperrt, auch über den eigenen Code und einen offenen Tab.
	c.expectError(begin("SU01"), "SCRIPT_FORBIDDEN")
	c.expectError(begin("SY.BEN.010"), "SCRIPT_FORBIDDEN")
	c.expectError(e.input(c, offen, 0, "ENTER", nil), "SCRIPT_FORBIDDEN")
	c.expectError(c.request("admin.create_user", "admin", map[string]any{"username": "x", "password": testPassword}), "SCRIPT_FORBIDDEN")
	screenOf(t, begin("MM01"))

	end := func(id any, result string, done int) wsReply {
		return c.request("script.end", "dialog", map[string]any{"run_id": id, "result": result, "steps_done": done})
	}
	c.expectError(end("fremd", "done", 3), "NOT_FOUND")
	c.expectError(end(run, "erfunden", 3), "VALIDATION_INVALID_VALUE")
	c.expectError(end(run, "done", 4), "VALIDATION_INVALID_VALUE")
	if m := end(run, "done", 3); m.Op != "response" {
		t.Fatalf("Ende: %s", m)
	}
	c.expectError(end(run, "done", 3), "NOT_FOUND")
	screenOf(t, begin("SU01"))

	// Reißt die Verbindung ab, protokolliert der Server das Ende selbst.
	start("Abbruch", 2)
	c.Close()
	var rows []string
	for limit := time.Now().Add(5 * time.Second); len(rows) < 4; time.Sleep(20 * time.Millisecond) {
		if rows = e.scriptAudit(); time.Now().After(limit) {
			t.Fatalf("Audit unvollständig: %v", rows)
		}
	}
	want := []struct{ action, result string }{{"script_start", ""}, {"script_end", "done"}, {"script_start", ""}, {"script_end", "disconnected"}}
	for i, w := range want {
		action, raw, _ := strings.Cut(rows[i], " ")
		var v map[string]any
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			t.Fatal(err)
		}
		if result, _ := v["result"].(string); action != w.action || result != w.result {
			t.Errorf("Eintrag %d: %s", i, rows[i])
		}
		if strings.Contains(raw, "geheim") {
			t.Errorf("Feldwert im Audit: %s", raw)
		}
	}
}
