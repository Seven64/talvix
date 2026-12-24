package api

import (
	"context"
	"encoding/json"
	"log"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/audit"
)

// UI-Scripting: Der Client spielt Eingaben über txn.start und screen.input ab, also
// mit den Rechten, Sperren und Prüfungen des Benutzers. Der Server gibt einen Lauf
// nur frei (TALVIX_UI_SCRIPTING) und protokolliert Beginn und Ende, nie Feldwerte.
const (
	maxScriptSteps = 200
	maxScriptName  = 80
	scriptDropped  = "disconnected" // vom Server, wenn die Verbindung im Lauf endet
)

// Die Benutzerpflege vergibt Passwörter und Rechte: nur von Hand.
const unscriptableCode = "SU01"

var scriptResults = map[string]bool{"done": true, "stopped": true, "failed": true}

// scriptRun ist der laufende Skriptlauf einer Verbindung (nur Lese-Goroutine).
type scriptRun struct {
	id    uuid.UUID
	name  string
	steps int
}

func validScriptName(name string) bool {
	n := utf8.RuneCountInString(name)
	if n == 0 || n > maxScriptName || !utf8.ValidString(name) {
		return false
	}
	for _, r := range name {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

func (s *WSServer) handleScriptStart(ctx context.Context, c *WSConn, msg *WSMessage) {
	if !s.cfg.UIScripting {
		c.sendError(msg.ReqID, "SCRIPT_DISABLED", "UI-Scripting ist auf diesem Server ausgeschaltet", nil)
		return
	}
	var req struct {
		Name  string `json:"name"`
		Steps int    `json:"steps"`
	}
	if err := json.Unmarshal(msg.Payload, &req); err != nil {
		c.sendError(msg.ReqID, "VALIDATION_INVALID_JSON", "ungültiges JSON", nil)
		return
	}
	if !validScriptName(req.Name) || req.Steps < 1 || req.Steps > maxScriptSteps {
		c.sendError(msg.ReqID, "VALIDATION_INVALID_VALUE", "Name oder Schrittzahl des Skripts ist ungültig", nil)
		return
	}
	if c.script != nil {
		c.sendError(msg.ReqID, "SCRIPT_RUNNING", "Es läuft bereits ein Skript", nil)
		return
	}
	run := &scriptRun{id: uuid.New(), name: req.Name, steps: req.Steps}
	if err := s.auditScript(ctx, c, run, "script_start", map[string]any{"name": run.name, "steps": run.steps}); err != nil {
		c.sendInternal(msg.ReqID, "ws-script-start", err) // ohne Protokoll kein Lauf
		return
	}
	c.script = run
	c.sendResponse(msg.ReqID, map[string]string{"run_id": run.id.String()})
}

func (s *WSServer) handleScriptEnd(ctx context.Context, c *WSConn, msg *WSMessage) {
	var req struct {
		RunID     string `json:"run_id"`
		Result    string `json:"result"`
		StepsDone int    `json:"steps_done"`
	}
	if err := json.Unmarshal(msg.Payload, &req); err != nil {
		c.sendError(msg.ReqID, "VALIDATION_INVALID_JSON", "ungültiges JSON", nil)
		return
	}
	run := c.script
	if run == nil || req.RunID != run.id.String() {
		c.sendError(msg.ReqID, "NOT_FOUND", "Skriptlauf nicht gefunden", nil)
		return
	}
	if !scriptResults[req.Result] || req.StepsDone < 0 || req.StepsDone > run.steps {
		c.sendError(msg.ReqID, "VALIDATION_INVALID_VALUE", "Ergebnis des Skripts ist ungültig", nil)
		return
	}
	err := s.auditScript(ctx, c, run, "script_end", map[string]any{
		"name": run.name, "steps": run.steps, "steps_done": req.StepsDone, "result": req.Result,
	})
	if err != nil {
		c.sendInternal(msg.ReqID, "ws-script-end", err)
		return
	}
	c.script = nil
	c.sendResponse(msg.ReqID, map[string]string{"status": "ended"})
}

// dropScript protokolliert das Ende eines Laufs, dessen Verbindung weg ist.
func (s *WSServer) dropScript(c *WSConn) {
	if c.script == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	run := c.script
	c.script = nil
	err := s.auditScript(ctx, c, run, "script_end", map[string]any{"name": run.name, "steps": run.steps, "result": scriptDropped})
	if err != nil {
		log.Printf("ws script-drop: %v", err)
	}
}

// scriptBlocks meldet und verweigert Aktionen, die während eines Laufs verboten sind.
func (c *WSConn) scriptBlocks(reqID, code string) bool {
	if c.script == nil || code != unscriptableCode {
		return false
	}
	c.sendError(reqID, "SCRIPT_FORBIDDEN", "Die Verwaltung lässt sich nicht per Skript bedienen", nil)
	return true
}

func (s *WSServer) auditScript(ctx context.Context, c *WSConn, run *scriptRun, action string, value map[string]any) error {
	return s.pool.WithTenant(ctx, c.tenantID, func(tx pgx.Tx) error {
		return audit.Append(ctx, tx, audit.Entry{
			TenantID: c.tenantID, Actor: c.userID.String(), Action: action,
			ObjType: "script", ObjID: run.id.String(), NewValue: value,
		})
	})
}
