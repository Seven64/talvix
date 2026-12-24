package api

import (
	"strings"
	"testing"

	"github.com/talvix/server/internal/config"
	"github.com/talvix/server/internal/modules"
)

// screenOf liefert die Maske einer Antwort und ihre erste Meldung ("S: Text").
func screenOf(t *testing.T, m wsReply) (screen map[string]any, msg string) {
	t.Helper()
	screen, ok := m.Payload["screen"].(map[string]any)
	if m.Op != "response" || !ok {
		t.Fatalf("keine Maske: %s", m)
	}
	if list, _ := screen["messages"].([]any); len(list) > 0 {
		first := list[0].(map[string]any)
		msg = first["type"].(string) + ": " + first["text"].(string)
	}
	return screen, msg
}

// Eine Fachtransaktion über das echte Protokoll: Eingabe, Fehler, Sichern,
// Wertehilfe, Zeilenauswahl, Objektsperre und Freigabe.
func TestIntegrationWSFachtransaktion(t *testing.T) {
	e := newEnv(t)
	perms := map[string][]string{"transaction/MM01": {"execute"}, "transaction/MM02": {"execute"}}
	e.grant(e.adminID, "LAGER", perms)
	e.grant(e.addUser("zweiter"), "LAGER2", perms)
	eins, zwei := e.dialAuth("admin"), e.dialAuth("zweiter")

	eins.expectError(eins.request("txn.start", "dialog", map[string]any{"action_code": "MM03"}), "AUTHZ_DENIED")

	start := func(c *wsClient, code string) func(string, map[string]any) wsReply {
		m := c.request("txn.start", "dialog", map[string]any{"action_code": code})
		screenOf(t, m)
		id := m.Payload["txn_id"]
		return func(op string, p map[string]any) wsReply {
			p["txn_id"] = id
			return c.request(op, "dialog", p)
		}
	}

	mm01 := start(eins, "MM01")
	save := func(fields map[string]any) string {
		_, msg := screenOf(t, mm01("screen.input", map[string]any{"ok_code": "SAVE", "field_values": fields}))
		return msg
	}
	if msg := save(map[string]any{"description": nil}); !strings.HasPrefix(msg, "E: Bezeichnung") {
		t.Fatalf("null als leere Eingabe: %q", msg)
	}
	// Zahlen kommen ohne Exponent an.
	if msg := save(map[string]any{"number": 4500000001, "description": "Schraube"}); msg != "S: Material 4500000001 wurde angelegt" {
		t.Fatalf("Sichern: %q", msg)
	}

	mm02, fremd := start(eins, "MM02"), start(zwei, "MM02")
	m := mm02("valuehelp.query", map[string]any{"name": "material_all", "query": "schrau"})
	if v, _ := m.Payload["values"].([]any); len(v) != 1 || v[0].(map[string]any)["value"] != "4500000001" {
		t.Fatalf("Wertehilfe: %s", m)
	}
	eins.expectError(mm02("valuehelp.query", map[string]any{"name": "supplier"}), "TXN_REJECTED")

	screenOf(t, mm02("screen.input", map[string]any{"ok_code": "SEARCH", "field_values": map[string]any{"search": "schraube"}}))
	screen, _ := screenOf(t, mm02("screen.input", map[string]any{"ok_code": "PICK", "pick": map[string]any{"table": "hits", "row": 0}}))
	if screen["screen_id"] != "MM02.2" {
		t.Fatalf("Zeile öffnen: %v", screen["screen_id"])
	}
	oeffnen := map[string]any{"ok_code": "ENTER", "field_values": map[string]any{"number": "4500000001"}}
	if _, msg := screenOf(t, fremd("screen.input", oeffnen)); !strings.Contains(msg, "anderen Benutzer") {
		t.Fatalf("Objektsperre: %q", msg)
	}
	if m := mm02("txn.end", map[string]any{}); m.Op != "response" {
		t.Fatalf("txn.end: %s", m)
	}
	if screen, msg := screenOf(t, fremd("screen.input", oeffnen)); screen["screen_id"] != "MM02.2" {
		t.Fatalf("nach Freigabe: %q", msg)
	}
	// BACK führt zuerst zur Einstiegsmaske, dort beendet es die Transaktion.
	if screen, _ := screenOf(t, fremd("screen.input", map[string]any{"ok_code": "BACK"})); screen["screen_id"] != "MM02.1" {
		t.Fatalf("Zurück: %v", screen["screen_id"])
	}
	if n := e.lockCount(); n != 0 {
		t.Fatalf("Sperre nach Zurück noch vorhanden (%d)", n)
	}
	if m := fremd("screen.input", map[string]any{"ok_code": "BACK"}); m.Payload["navigate"] == nil {
		t.Fatalf("Zurück aus der Einstiegsmaske: %s", m)
	}
	zwei.expectError(fremd("screen.input", oeffnen), "TXN_NOT_ACTIVE")
}

// Ohne Katalogeintrag wäre eine Transaktion im Menü unsichtbar und mit
// TALVIX_FAMILIAR_CODES=false nicht startbar.
func TestKatalogVollstaendig(t *testing.T) {
	reg := modules.Registry(config.Config{})
	if got, want := len(reg.Catalog()), len(reg.Codes()); got != want {
		t.Errorf("%d von %d Programmen stehen in internal/txn/catalog.go: %v", got, want, reg.Codes())
	}
}

func TestIntegrationWSKatalog(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		ownOnly                 bool
		code, alias, screen     string
		startbar, nichtStartbar string
	}{
		{"vertraute Kürzel", false, "MM01", "MM.MAT.010", "MM01.1", "MM01", ""},
		{"nur eigene Codes", true, "MM.MAT.010", "", "MM.MAT.010.1", "MM.MAT.010", "MM01"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, func(c *config.Config) { c.OwnCodesOnly = tc.ownOnly })
			// Ein Recht auf den Alias darf nichts öffnen.
			e.grant(e.adminID, "LAGER", map[string][]string{"transaction/MM01": {"execute"}, "transaction/MM.MAT.020": {"execute"}})
			c := e.dialAuth("admin")

			m := c.request("txn.catalog", "dialog", nil)
			items, _ := m.Payload["items"].([]any)
			if len(items) != 1 || m.Payload["familiar"] != !tc.ownOnly {
				t.Fatalf("Katalog: %s", m)
			}
			if it := items[0].(map[string]any); it["code"] != tc.code || it["alias"] != tc.alias ||
				it["title"] != "Material anlegen" || it["group"] != "Material" {
				t.Fatalf("Eintrag: %v", it)
			}

			for _, code := range []string{tc.startbar, "MM.MAT.010"} {
				m := c.request("txn.start", "dialog", map[string]any{"action_code": code})
				if s, _ := screenOf(t, m); s["screen_id"] != tc.screen {
					t.Fatalf("%s: Maske %v", code, s["screen_id"])
				}
				if r := c.request("screen.render", "dialog", nil); r.Payload["screen_id"] != tc.screen {
					t.Fatalf("screen.render: %v", r.Payload["screen_id"])
				}
				in := c.request("screen.input", "dialog", map[string]any{"ok_code": "SAVE"})
				if s, _ := screenOf(t, in); s["screen_id"] != tc.screen {
					t.Fatalf("screen.input: %v", s["screen_id"])
				}
			}
			c.expectError(c.request("txn.start", "dialog", map[string]any{"action_code": "MM.MAT.020"}), "AUTHZ_DENIED")
			if tc.nichtStartbar != "" {
				c.expectError(c.request("txn.start", "dialog", map[string]any{"action_code": tc.nichtStartbar}), "TXN_UNKNOWN_CODE")
			}
			if m := startTxn(c); m.Op != "response" {
				t.Fatalf("MM.PUR.001: %s", m)
			}
		})
	}
}

// session.language übersetzt offene Masken, Katalog und Fehler ohne Neustart.
func TestIntegrationWSSprachwechsel(t *testing.T) {
	e := newEnv(t)
	e.grant(e.adminID, "LAGER", map[string][]string{"transaction/MM01": {"execute"}})
	c := e.dialAuth("admin")
	m := c.request("txn.start", "dialog", map[string]any{"action_code": "MM01"})
	screen, _ := screenOf(t, m)
	if screen["title"] != "Material anlegen" {
		t.Fatalf("Vorgabe Deutsch: %v", screen["title"])
	}
	id := m.Payload["txn_id"]
	if m := c.request("session.language", "dialog", map[string]any{"language": "en"}); m.Payload["language"] != "en" {
		t.Fatalf("Sprache: %s", m)
	}
	if m := c.request("screen.render", "dialog", map[string]any{"txn_id": id}); m.Payload["title"] != "Create material" {
		t.Fatalf("offene Maske: %v", m.Payload["title"])
	}
	_, msg := screenOf(t, c.request("screen.input", "dialog", map[string]any{"txn_id": id, "ok_code": "SAVE", "field_values": map[string]any{"description": ""}}))
	if !strings.HasPrefix(msg, "E: Description") {
		t.Errorf("Meldung: %q", msg)
	}
	items, _ := c.request("txn.catalog", "dialog", map[string]any{}).Payload["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["title"] != "Create material" {
		t.Errorf("Katalog: %v", items)
	}
	if m := c.request("gibt.es.nicht", "dialog", map[string]any{}); !strings.Contains(m.String(), "unknown operation") {
		t.Errorf("Fehler: %s", m)
	}
}
