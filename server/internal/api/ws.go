// Package api implementiert die WebSocket-Schnittstelle für das TALVIX-Protokoll.
//
// Authentifizierung: Das Session-Token wird NICHT in der URL transportiert
// (Logs/Proxies), sondern als erste Nachricht (op "auth.login") direkt nach
// dem Upgrade gesendet. Vor erfolgreicher Authentifizierung sind keine
// anderen Operationen möglich; die Auth-Nachricht hat ein kurzes Zeitfenster.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/audit"
	"github.com/talvix/server/internal/authn"
	"github.com/talvix/server/internal/authz"
	"github.com/talvix/server/internal/config"
	"github.com/talvix/server/internal/db"
	"github.com/talvix/server/internal/i18n"
	"github.com/talvix/server/internal/lock"
	"github.com/talvix/server/internal/modules"
	"github.com/talvix/server/internal/txn"
)

const (
	authTimeout      = 5 * time.Second
	opTimeout        = 30 * time.Second
	cleanupTimeout   = 5 * time.Second
	defaultReadLimit = 1 << 20 // 1 MB
	maxTxnsPerConn   = 50
)

// WSServer verwaltet WebSocket-Verbindungen und Protokoll-Handling.
type WSServer struct {
	cfg      config.Config
	pool     *db.Pool
	upgrader websocket.Upgrader
	conns    map[string]*WSConn
	connMu   sync.RWMutex
	closing  bool // geschützt durch connMu
	locks    *txnLocks
	registry *txn.Registry
	emit     func(tenantID uuid.UUID, event string, payload any)

	txnMu     sync.Mutex
	txns      map[uuid.UUID]*openTxn // alle offenen Transaktionen, auch geparkte
	draining  bool                   // Server fährt herunter: nicht mehr parken
	ending    int                    // ausgetragen, Sperren noch nicht freigegeben
	parkGrace time.Duration
}

// WSConn repräsentiert eine einzelne WebSocket-Verbindung mit Transaktions-Kontext.
type WSConn struct {
	id            string
	conn          *websocket.Conn
	tenantID      uuid.UUID
	userID        uuid.UUID
	token         string // Session-Token dieser Verbindung (nur im Speicher)
	lang          string // Sprache der Texte, nur im Lese-Goroutine
	authenticated bool
	txns          map[uuid.UUID]*openTxn // offene Transaktionen (nur readPump)
	lastTxn       uuid.UUID              // zuletzt gestartet (Clients ohne txn_id)
	script        *scriptRun             // laufendes Skript (nur readPump)
	final         bool                   // bewusst beendet: Transaktionen nicht parken (nur readPump)
	gone          chan struct{}          // geschlossen, sobald die Transaktionen übergeben sind
	sendCh        chan []byte
	writeDone     chan struct{}
	closeOnce     sync.Once
	closed        bool
	mu            sync.Mutex
	ctx           context.Context
	cancel        context.CancelFunc
}

// WSMessage ist das Protokoll-Envelope für WebSocket-Nachrichten.
type WSMessage struct {
	Op      string          `json:"op"`
	ReqID   string          `json:"req_id,omitempty"`
	Channel string          `json:"channel,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
	Error   *WSError        `json:"error,omitempty"`
	Event   bool            `json:"event,omitempty"`
}

type WSError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

// NewWSServer erstellt einen neuen WebSocket-Server.
func NewWSServer(cfg config.Config, pool *db.Pool) *WSServer {
	return &WSServer{
		cfg:  cfg,
		pool: pool,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool {
				return originAllowed(r.Header.Get("Origin"), cfg.AllowedOrigins)
			},
			ReadBufferSize:  4096,
			WriteBufferSize: 4096,
		},
		conns:     make(map[string]*WSConn),
		locks:     newTxnLocks(pool),
		registry:  modules.Registry(cfg),
		txns:      make(map[uuid.UUID]*openTxn),
		parkGrace: txnParkGrace,
		emit: func(tenantID uuid.UUID, event string, payload any) {
			emitWebhook(context.Background(), pool, tenantID, event, payload)
		},
	}
}

// Shutdown schließt alle Verbindungen und wartet, bis ihre Sperren freigegeben
// sind. http.Server.Shutdown kennt übernommene (hijacked) Verbindungen nicht.
func (s *WSServer) Shutdown(ctx context.Context) error {
	s.connMu.Lock()
	s.closing = true
	open := make([]*WSConn, 0, len(s.conns))
	for _, c := range s.conns {
		open = append(open, c)
	}
	s.connMu.Unlock()
	s.drain()
	for _, c := range open {
		c.close()
	}
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		s.connMu.RLock()
		n := len(s.conns)
		s.connMu.RUnlock()
		n += s.pendingEnds()
		if n == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%d WebSocket-Verbindungen nicht beendet: %w", n, ctx.Err())
		case <-ticker.C:
		}
	}
}

// originAllowed prüft die Origin für Browser-/Renderer-WS-Verbindungen.
// Native Clients ohne Origin-Header sind erlaubt (Token ist weiterhin Pflicht).
// Ohne Konfiguration gilt der Dev-Standard (Vite auf localhost:5173).
func originAllowed(origin string, configured []string) bool {
	if origin == "" || origin == "null" || origin == "file://" {
		return true
	}
	allowed := configured
	if len(allowed) == 0 {
		allowed = []string{"http://localhost:5173", "http://127.0.0.1:5173"}
	}
	for _, a := range allowed {
		if origin == a {
			return true
		}
	}
	return false
}

// HandleWebSocket upgraded HTTP zu WebSocket und startet den Handler.
// Die eigentliche Authentifizierung erfolgt in readPump als erste Nachricht.
func (s *WSServer) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("ws upgrade: %v", err)
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	wsConn := &WSConn{
		id:        uuid.NewString(),
		conn:      conn,
		sendCh:    make(chan []byte, 256),
		writeDone: make(chan struct{}),
		txns:      make(map[uuid.UUID]*openTxn),
		gone:      make(chan struct{}),
		ctx:       ctx,
		cancel:    cancel,
	}

	s.connMu.Lock()
	if s.closing {
		s.connMu.Unlock()
		cancel()
		_ = conn.Close()
		return
	}
	s.conns[wsConn.id] = wsConn
	s.connMu.Unlock()

	go wsConn.writePump()
	wsConn.readPump(s)

	// Offene Transaktionen parken oder beenden, erst danach austragen: Shutdown
	// wartet auf die Austragung.
	s.leave(wsConn)
	s.dropScript(wsConn)
	close(wsConn.gone)

	s.connMu.Lock()
	delete(s.conns, wsConn.id)
	s.connMu.Unlock()
}

// authenticate verarbeitet die zwingend erste Nachricht einer Verbindung.
func (s *WSServer) authenticate(c *WSConn, msg *WSMessage) bool {
	if msg.Op != "auth.login" {
		c.sendError(msg.ReqID, "AUTH_REQUIRED", "zuerst auth.login senden", nil)
		return false
	}
	var req struct {
		Token    string `json:"token"`
		Language string `json:"language"` // de (Standard) oder en
	}
	err := json.Unmarshal(msg.Payload, &req)
	c.lang = i18n.Match(req.Language)
	if err != nil || req.Token == "" {
		c.sendError(msg.ReqID, "VALIDATION_INVALID_JSON", "Token fehlt oder ungültiges JSON", nil)
		return false
	}
	ctx, cancel := context.WithTimeout(c.ctx, opTimeout)
	defer cancel()
	tenantID, userID, err := authn.ValidateSession(ctx, s.pool, req.Token)
	if err != nil {
		if errors.Is(err, authn.ErrUnauthorized) {
			c.sendError(msg.ReqID, "AUTHN_INVALID_TOKEN", "Token ungültig oder abgelaufen", nil)
			return false
		}
		c.sendInternal(msg.ReqID, "ws-auth", err)
		return false
	}
	c.tenantID, c.userID, c.token, c.authenticated = tenantID, userID, req.Token, true
	// Bestätigung mit eigener op, damit der Client connect() abschließen kann.
	data, _ := json.Marshal(WSMessage{Op: "auth.ok", ReqID: msg.ReqID, Payload: mustMarshal(map[string]bool{"scripting": s.cfg.UIScripting})})
	c.send(data)
	return true
}

// readPump liest Nachrichten vom Client und dispatched sie.
func (c *WSConn) readPump(s *WSServer) {
	defer c.close()

	c.conn.SetReadLimit(defaultReadLimit)
	c.conn.SetReadDeadline(time.Now().Add(authTimeout))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})

	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			// Fenster geschlossen oder Client getrennt, kein Abbruch.
			if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
				c.final = true
			}
			break
		}
		var msg WSMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			c.sendError("", "PROTOCOL_INVALID_JSON", "ungültiges JSON", nil)
			continue
		}
		if msg.Channel != "" && msg.Channel != "dialog" && msg.Channel != "admin" {
			c.sendError(msg.ReqID, "PROTOCOL_INVALID_CHANNEL", "ungültiger Channel", nil)
			continue
		}

		if !c.authenticated {
			if !s.authenticate(c, &msg) {
				return
			}
			c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
			continue
		}
		s.dispatch(c, &msg)
	}
}

// writePump sendet Nachrichten an den Client.
func (c *WSConn) writePump() {
	ticker := time.NewTicker(30 * time.Second)
	defer func() {
		ticker.Stop()
		if c.writeDone != nil {
			close(c.writeDone)
		}
		if c.conn != nil {
			c.conn.Close()
		}
	}()

	for {
		select {
		case data, ok := <-c.sendCh:
			c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, data); err != nil {
				return
			}
		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// send sendet eine Nachricht asynchron. Bei vollem Buffer wird die
// Verbindung geschlossen — außerhalb der Mutex, um Deadlocks zu vermeiden.
func (c *WSConn) send(data []byte) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	select {
	case c.sendCh <- data:
		c.mu.Unlock()
	default:
		c.mu.Unlock()
		c.close()
	}
}

func (c *WSConn) sendError(reqID, code, message string, details any) {
	errMsg := WSMessage{
		Op:    "error",
		ReqID: reqID,
		Error: &WSError{Code: code, Message: i18n.Label(c.lang, message), Details: details},
	}
	data, _ := json.Marshal(errMsg)
	c.send(data)
}

// sendInternal protokolliert den Fehler serverseitig und antwortet generisch.
func (c *WSConn) sendInternal(reqID, was string, err error) {
	log.Printf("ws %s: %v", was, err)
	c.sendError(reqID, "INTERNAL", "interner Fehler", nil)
}

func (c *WSConn) sendResponse(reqID string, payload any) {
	data, _ := json.Marshal(WSMessage{
		Op:      "response",
		ReqID:   reqID,
		Payload: mustMarshal(payload),
	})
	c.send(data)
}

func (c *WSConn) sendEvent(op string, payload any) {
	data, _ := json.Marshal(WSMessage{
		Op:      op,
		Event:   true,
		Payload: mustMarshal(payload),
	})
	c.send(data)
}

func mustMarshal(v any) json.RawMessage {
	data, _ := json.Marshal(v)
	return data
}

func (c *WSConn) close() {
	c.closeOnce.Do(func() {
		c.mu.Lock()
		c.closed = true
		close(c.sendCh)
		c.mu.Unlock()
		if c.cancel != nil {
			c.cancel()
		}
		// Die Verbindung NICHT sofort schließen: Die writePump soll erst
		// gepufferte Frames (z. B. Logout-Antwort, AUTH_REQUIRED-Fehler)
		// zustellen. Nach dem Drainen (writeDone) schließt die writePump
		// selbst; ein Zeitlimit erzwingt das Schließen bei hängenden Clients.
		if c.conn != nil {
			go func() {
				if c.writeDone != nil {
					select {
					case <-c.writeDone:
					case <-time.After(2 * time.Second):
					}
				}
				_ = c.conn.Close()
			}()
		}
	})
}

// dispatch routed die Operation an den passenden Handler.
func (s *WSServer) dispatch(c *WSConn, msg *WSMessage) {
	ctx, cancel := context.WithTimeout(c.ctx, opTimeout)
	defer cancel()
	ctx = context.WithValue(ctx, ctxKeyTenant, c.tenantID)
	ctx = context.WithValue(ctx, ctxKeyUser, c.userID)

	// Session je Operation neu prüfen: Sperre, Widerruf, Logout und Ablauf
	// müssen auch für bereits offene Verbindungen gelten.
	if _, _, err := authn.ValidateSession(ctx, s.pool, c.token); err != nil {
		if errors.Is(err, authn.ErrUnauthorized) {
			c.final = true
			c.sendError(msg.ReqID, "AUTHN_INVALID_TOKEN", "Session ungültig oder abgelaufen", nil)
			c.close()
			return
		}
		c.sendInternal(msg.ReqID, "ws-session-check", err)
		return
	}

	switch msg.Op {
	case "auth.login":
		// Nur als erste Nachricht erlaubt (siehe authenticate).
		c.sendError(msg.ReqID, "AUTH_ALREADY_AUTHENTICATED", "bereits authentifiziert", nil)
	case "auth.logout":
		s.handleLogout(ctx, c, msg)
	case "session.language":
		// Danach holt der Client offene Masken mit screen.render neu.
		var req struct {
			Language string `json:"language"`
		}
		if err := json.Unmarshal(msg.Payload, &req); err != nil {
			c.sendError(msg.ReqID, "VALIDATION_INVALID_JSON", "ungültiges JSON", nil)
			return
		}
		c.lang = i18n.Match(req.Language)
		c.sendResponse(msg.ReqID, map[string]string{"language": c.lang})
	case "session.resume":
		s.handleSessionResume(ctx, c, msg)
	case "txn.start":
		s.handleTxnStart(ctx, c, msg)
	case "script.start":
		s.handleScriptStart(ctx, c, msg)
	case "script.end":
		s.handleScriptEnd(ctx, c, msg)
	case "txn.catalog":
		s.handleTxnCatalog(ctx, c, msg)
	case "txn.resume":
		s.handleTxnResume(ctx, c, msg)
	case "txn.end":
		s.handleTxnEnd(ctx, c, msg)
	case "screen.render":
		s.handleScreenRender(ctx, c, msg)
	case "screen.input":
		s.handleScreenInput(ctx, c, msg)
	case "valuehelp.query":
		s.handleValueHelp(ctx, c, msg)
	case "list.render":
		s.handleListRender(ctx, c, msg)
	case "list.action":
		s.handleListAction(ctx, c, msg)
	case "admin.create_user":
		if c.scriptBlocks(msg.ReqID, unscriptableCode) {
			return
		}
		s.handleAdminCreateUser(ctx, c, msg)
	case "admin.lock_user":
		if c.scriptBlocks(msg.ReqID, unscriptableCode) {
			return
		}
		s.handleAdminLockUser(ctx, c, msg)
	default:
		c.sendError(msg.ReqID, "PROTOCOL_UNKNOWN_OP", "unbekannte Operation", nil)
	}
}

// passwordMinLen liefert die konfigurierte Mindestlänge (Fallback 8).
func (s *WSServer) passwordMinLen() int {
	if s.cfg.PasswordMinLength > 0 {
		return s.cfg.PasswordMinLength
	}
	return 8
}

func (s *WSServer) handleLogout(ctx context.Context, c *WSConn, msg *WSMessage) {
	if err := authn.DestroySession(ctx, s.pool, c.token); err != nil {
		c.sendInternal(msg.ReqID, "ws-logout", err)
		return
	}
	c.final = true
	c.sendResponse(msg.ReqID, map[string]string{"status": "logged_out"})
	c.close()
}

// handleSessionResume rotiert das Token der eigenen Session (widerruft das alte).
// Ein fremdes Token kann nicht übernommen werden.
func (s *WSServer) handleSessionResume(ctx context.Context, c *WSConn, msg *WSMessage) {
	var req struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(msg.Payload, &req); err != nil {
		c.sendError(msg.ReqID, "VALIDATION_INVALID_JSON", "ungültiges JSON", nil)
		return
	}
	if req.Token == "" || req.Token != c.token {
		c.sendError(msg.ReqID, "AUTHN_INVALID_TOKEN", "nur die eigene Session kann fortgesetzt werden", nil)
		return
	}
	var newToken string
	err := s.pool.WithTenant(ctx, c.tenantID, func(tx pgx.Tx) error {
		if err := authn.DestroySession(ctx, tx, c.token); err != nil {
			return err
		}
		raw, _, err := authn.CreateSession(ctx, tx, c.tenantID, c.userID, s.cfg.SessionTTL)
		newToken = raw
		return err
	})
	if err != nil {
		c.sendInternal(msg.ReqID, "ws-session-resume", err)
		return
	}
	s.rotateToken(c, newToken)
	c.sendResponse(msg.ReqID, map[string]string{"token": newToken})
}

func (s *WSServer) handleTxnStart(ctx context.Context, c *WSConn, msg *WSMessage) {
	var req struct {
		ActionCode   string `json:"action_code"`
		Program      string `json:"program"`
		ScreenNumber int    `json:"screen_number"`
	}
	if err := json.Unmarshal(msg.Payload, &req); err != nil || req.ActionCode == "" {
		c.sendError(msg.ReqID, "VALIDATION_INVALID_JSON", "action_code ist Pflicht", nil)
		return
	}
	// Ab hier gilt der registrierte Code: Rechte und Sperren hängen nie am Alias.
	code, ok := s.registry.Resolve(req.ActionCode, s.cfg.OwnCodesOnly)
	if !ok {
		c.sendError(msg.ReqID, "TXN_UNKNOWN_CODE", "unbekannter Aktionscode", nil)
		return
	}

	if c.scriptBlocks(msg.ReqID, code) {
		return
	}

	known := s.registry.Has(code)
	err := s.pool.WithTenant(ctx, c.tenantID, func(tx pgx.Tx) error {
		if !known {
			// Ohne Programm gibt es den Code nur, wenn ein Recht dafür angelegt ist.
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM perm_object
				WHERE tenant_id = $1 AND obj_type = 'transaction' AND obj_name = $2)`, c.tenantID, code).Scan(&known); err != nil || !known {
				return err
			}
		}
		return authz.Check(ctx, tx, c.tenantID, c.userID, "transaction", code, "execute")
	})
	if err == nil && !known {
		c.sendError(msg.ReqID, "TXN_UNKNOWN_CODE", "unbekannter Aktionscode", nil)
		return
	}
	if errors.Is(err, authz.ErrForbidden) {
		c.sendError(msg.ReqID, "AUTHZ_DENIED", "keine Berechtigung für Transaktion", nil)
		return
	}
	if err != nil {
		c.sendInternal(msg.ReqID, "ws-txn-start-authz", err)
		return
	}

	if len(c.txns) >= maxTxnsPerConn {
		c.sendError(msg.ReqID, "TXN_LIMIT", "zu viele offene Transaktionen", nil)
		return
	}
	txnID := uuid.New()
	if s.registry.Has(code) {
		// Fachtransaktionen sperren einzelne Belege, nicht den ganzen Aktionscode.
		run, err := s.registry.Start(ctx, s.pool, objLocks{s.locks, c.tenantID, c.userID}, c.tenantID, c.userID, code)
		if err != nil {
			s.sendTxnError(c, msg.ReqID, "ws-txn-start", err)
			return
		}
		s.addTxn(c, &openTxn{id: txnID, code: code, run: run})
		c.sendResponse(msg.ReqID, map[string]any{"txn_id": txnID.String(), "screen": s.view(c, run.Screen()), "status": "started", "step": 0})
		return
	}
	if err := s.locks.acquire(ctx, c.lockKey(code)); err != nil {
		if errors.Is(err, lock.ErrLocked) {
			c.sendError(msg.ReqID, "LOCK_CONFLICT", "Transaktion bereits gesperrt", nil)
			return
		}
		c.sendInternal(msg.ReqID, "ws-txn-start-lock", err)
		return
	}
	s.addTxn(c, &openTxn{id: txnID, code: code})

	screen := s.buildInitialScreen(c.lang, req.ActionCode, req.Program, req.ScreenNumber)
	c.sendResponse(msg.ReqID, map[string]any{
		"txn_id": txnID.String(),
		"screen": screen,
		"status": "started",
		"step":   0,
	})
}

// view übersetzt die Maske in die Sprache der Verbindung und blendet das vertraute Kürzel in der Masken-ID aus, wenn nur eigene Codes gelten.
func (s *WSServer) view(c *WSConn, screen *txn.Screen) *txn.Screen {
	screen = screen.Localize(c.lang)
	if s.cfg.OwnCodesOnly {
		return screen.WithOwnID()
	}
	return screen
}

// handleTxnCatalog liefert die Transaktionen, die der Benutzer ausführen darf.
func (s *WSServer) handleTxnCatalog(ctx context.Context, c *WSConn, msg *WSMessage) {
	type item struct {
		Code  string `json:"code"`  // anzuzeigender Code
		Alias string `json:"alias"` // der andere startbare Code
		Title string `json:"title"`
		Group string `json:"group"`
	}
	items := []item{}
	err := s.pool.WithTenant(ctx, c.tenantID, func(tx pgx.Tx) error {
		for _, e := range s.registry.Catalog() {
			err := authz.Check(ctx, tx, c.tenantID, c.userID, "transaction", e.Code, "execute")
			if errors.Is(err, authz.ErrForbidden) {
				continue
			}
			if err != nil {
				return err
			}
			it := item{Code: e.Code, Alias: e.Own, Title: i18n.Label(c.lang, e.Title), Group: i18n.Label(c.lang, e.Group)}
			if s.cfg.OwnCodesOnly {
				it.Code, it.Alias = e.Own, ""
			}
			items = append(items, it)
		}
		return nil
	})
	if err != nil {
		c.sendInternal(msg.ReqID, "ws-txn-catalog", err)
		return
	}
	c.sendResponse(msg.ReqID, map[string]any{"items": items, "familiar": !s.cfg.OwnCodesOnly})
}

func (c *WSConn) lockKey(actionCode string) txnLockKey {
	return txnLockKey{tenant: c.tenantID, user: c.userID, typ: txnLockType, code: actionCode}
}

// activeTxn löst die txn_id einer Nachricht auf. Nur offene Transaktionen
// dieser Verbindung gelten; ohne txn_id die zuletzt gestartete.
func (c *WSConn) activeTxn(raw string) (uuid.UUID, bool) {
	id := c.lastTxn
	if raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			return uuid.Nil, false
		}
		id = parsed
	}
	_, ok := c.txns[id]
	return id, ok
}

// endTxn beendet eine offene Transaktion und gibt ihre Sperre frei.
func (s *WSServer) endTxn(ctx context.Context, c *WSConn, id uuid.UUID) {
	t := c.txns[id]
	if t == nil {
		return
	}
	delete(c.txns, id)
	s.txnMu.Lock()
	delete(s.txns, id)
	s.txnMu.Unlock()
	s.finish(ctx, t)
}

// handleTxnEnd beendet eine Transaktion auf Wunsch des Clients (Tab
// geschlossen, F12). Idempotent: unbekannte IDs sind kein Fehler.
func (s *WSServer) handleTxnEnd(ctx context.Context, c *WSConn, msg *WSMessage) {
	var req struct {
		TxnID string `json:"txn_id"`
	}
	if err := json.Unmarshal(msg.Payload, &req); err != nil || req.TxnID == "" {
		c.sendError(msg.ReqID, "VALIDATION_INVALID_JSON", "txn_id ist Pflicht", nil)
		return
	}
	if id, err := uuid.Parse(req.TxnID); err == nil {
		// Auch geparkte: Der Tab kann ohne Verbindung geschlossen worden sein.
		if _, err := s.claim(ctx, c, id); err != nil {
			c.sendInternal(msg.ReqID, "ws-txn-end", err)
			return
		}
		s.endTxn(ctx, c, id)
	}
	c.sendResponse(msg.ReqID, map[string]string{"status": "ended"})
}

func (s *WSServer) handleScreenRender(ctx context.Context, c *WSConn, msg *WSMessage) {
	var req struct {
		TxnID string `json:"txn_id"`
	}
	if len(msg.Payload) > 0 {
		if err := json.Unmarshal(msg.Payload, &req); err != nil {
			c.sendError(msg.ReqID, "VALIDATION_INVALID_JSON", "ungültiges JSON", nil)
			return
		}
	}
	txnID, ok := c.activeTxn(req.TxnID)
	if !ok {
		c.sendError(msg.ReqID, "TXN_NOT_ACTIVE", "keine aktive Transaktion", nil)
		return
	}
	if run := c.txns[txnID].run; run != nil {
		c.sendResponse(msg.ReqID, s.view(c, run.Screen()))
		return
	}
	screen := s.getCurrentScreen(c.lang)
	c.sendResponse(msg.ReqID, screen)
}

func (s *WSServer) handleScreenInput(ctx context.Context, c *WSConn, msg *WSMessage) {
	// Client-Vertrag (shared/types.ts: ScreenInputRequest): ok_code +
	// field_values mit beliebigen Werten. Server akzeptiert zusätzlich die
	// älteren Feldnamen action_code/function_key/screen_id.
	var req struct {
		TxnID       string             `json:"txn_id"`
		ScreenID    string             `json:"screen_id"`
		FieldValues map[string]any     `json:"field_values"`
		OKCode      string             `json:"ok_code"`
		ActionCode  string             `json:"action_code"`
		FunctionKey string             `json:"function_key,omitempty"`
		Tables      map[string][][]any `json:"table_control_data"`
		Pick        *txn.Pick          `json:"pick"`
		Step        *int               `json:"step"` // Stand des Clients, siehe openTxn.step
	}
	if err := json.Unmarshal(msg.Payload, &req); err != nil {
		c.sendError(msg.ReqID, "VALIDATION_INVALID_JSON", "ungültiges JSON", nil)
		return
	}
	txnID, ok := c.activeTxn(req.TxnID)
	if !ok {
		c.sendError(msg.ReqID, "TXN_NOT_ACTIVE", "keine aktive Transaktion", nil)
		return
	}
	t := c.txns[txnID]
	if c.scriptBlocks(msg.ReqID, t.code) {
		return
	}
	if req.Step != nil && *req.Step != t.step {
		// Der Client kennt die Antwort auf eine frühere Aktion nicht: nichts doppelt buchen.
		c.sendError(msg.ReqID, "TXN_OUT_OF_SYNC", "Maske ist nicht mehr aktuell", nil)
		return
	}
	okCode := req.OKCode
	if okCode == "" {
		okCode = req.ActionCode
	}
	if okCode == "" {
		okCode = req.FunctionKey
	}
	fieldValues := make(map[string]string, len(req.FieldValues))
	for k, v := range req.FieldValues {
		fieldValues[k] = inputText(v)
	}
	if run := t.run; run != nil {
		raw := txn.RawInput{OK: okCode, Fields: fieldValues, Tables: make(map[string][][]string, len(req.Tables)), Pick: req.Pick}
		for name, rows := range req.Tables {
			out := make([][]string, len(rows))
			for i, row := range rows {
				out[i] = make([]string, len(row))
				for j, v := range row {
					out[i][j] = inputText(v)
				}
			}
			raw.Tables[name] = out
		}
		screen, closed, err := run.Input(ctx, raw)
		if err != nil {
			s.sendTxnError(c, msg.ReqID, "ws-screen-input", err)
			return
		}
		if closed {
			s.endTxn(ctx, c, txnID)
			c.sendResponse(msg.ReqID, map[string]any{
				"screen": emptyScreenModel(c.lang, "previous.screen", ""), "navigate": map[string]any{"action": "back"},
			})
			return
		}
		t.step++
		c.sendResponse(msg.ReqID, map[string]any{"screen": s.view(c, screen), "step": t.step})
		return
	}
	result := s.processScreenInput(c.lang, req.ScreenID, fieldValues, okCode, req.FunctionKey)
	if okCode != "" {
		s.auditInput(ctx, c.tenantID, c.userID, req.ScreenID, fieldValues, okCode)
	}
	if _, leaving := result["navigate"]; leaving {
		s.endTxn(ctx, c, txnID)
	}
	t.step++
	result["step"] = t.step
	c.sendResponse(msg.ReqID, result)
}

// inputText macht aus einem JSON-Wert den Eingabetext; null ist leer.
func inputText(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64: // ohne Exponent, sonst wird 4500000001 zu 4.500000001e+09
		return strconv.FormatFloat(t, 'f', -1, 64)
	}
	return fmt.Sprintf("%v", v)
}

// sendTxnError übersetzt Fehler der Transaktionslaufzeit.
func (s *WSServer) sendTxnError(c *WSConn, reqID, was string, err error) {
	var ue *txn.UserError
	switch {
	case errors.Is(err, authz.ErrForbidden):
		c.sendError(reqID, "AUTHZ_DENIED", "keine Berechtigung für Transaktion", nil)
	case errors.As(err, &ue):
		c.sendError(reqID, "TXN_REJECTED", ue.Text, nil)
	default:
		c.sendInternal(reqID, was, err)
	}
}

// handleValueHelp beantwortet die Wertehilfe (F4) der aktuellen Maske.
func (s *WSServer) handleValueHelp(ctx context.Context, c *WSConn, msg *WSMessage) {
	var req struct {
		TxnID string `json:"txn_id"`
		Name  string `json:"name"`
		Query string `json:"query"`
	}
	if err := json.Unmarshal(msg.Payload, &req); err != nil {
		c.sendError(msg.ReqID, "VALIDATION_INVALID_JSON", "ungültiges JSON", nil)
		return
	}
	txnID, ok := c.activeTxn(req.TxnID)
	if !ok || c.txns[txnID].run == nil {
		c.sendError(msg.ReqID, "TXN_NOT_ACTIVE", "keine aktive Transaktion", nil)
		return
	}
	values, err := c.txns[txnID].run.Help(ctx, req.Name, req.Query)
	if err != nil {
		s.sendTxnError(c, msg.ReqID, "ws-valuehelp", err)
		return
	}
	c.sendResponse(msg.ReqID, map[string]any{"values": txn.LocalizeOptions(c.lang, values)})
}

func (s *WSServer) handleListRender(ctx context.Context, c *WSConn, msg *WSMessage) {
	var req struct {
		ListID       string            `json:"list_id"`
		Transaction  string            `json:"transaction"`
		Variant      string            `json:"variant,omitempty"`
		Page         int               `json:"page,omitempty"`
		PageSize     int               `json:"page_size,omitempty"`
		SortField    string            `json:"sort_field,omitempty"`
		SortDir      string            `json:"sort_dir,omitempty"`
		FilterValues map[string]string `json:"filter_values,omitempty"`
	}
	if err := json.Unmarshal(msg.Payload, &req); err != nil {
		c.sendError(msg.ReqID, "VALIDATION_INVALID_JSON", "ungültiges JSON", nil)
		return
	}
	err := s.pool.WithTenant(ctx, c.tenantID, func(tx pgx.Tx) error {
		return authz.Check(ctx, tx, c.tenantID, c.userID, "list", req.ListID, "display")
	})
	if errors.Is(err, authz.ErrForbidden) {
		c.sendError(msg.ReqID, "AUTHZ_DENIED", "keine Berechtigung für Liste", nil)
		return
	}
	if err != nil {
		c.sendInternal(msg.ReqID, "ws-list-render-authz", err)
		return
	}
	data := s.fetchListData(ctx, c.tenantID, req.ListID, req.Variant, req.Page, req.PageSize, req.SortField, req.SortDir, req.FilterValues)
	c.sendResponse(msg.ReqID, data)
}

func (s *WSServer) handleListAction(ctx context.Context, c *WSConn, msg *WSMessage) {
	var req struct {
		ListID string         `json:"list_id"`
		Action string         `json:"action"`
		Params map[string]any `json:"params,omitempty"`
	}
	if err := json.Unmarshal(msg.Payload, &req); err != nil {
		c.sendError(msg.ReqID, "VALIDATION_INVALID_JSON", "ungültiges JSON", nil)
		return
	}
	result := s.executeListAction(ctx, c.tenantID, req.ListID, req.Action, req.Params)
	c.sendResponse(msg.ReqID, result)
}

// handleAdminCreateUser: gleiche Semantik wie REST POST /api/v1/admin/users
// (Passwort-Hash, Rollen-Zuordnung, Audit) — Mandant kommt aus der Verbindung,
// nicht aus der Nachricht.
func (s *WSServer) handleAdminCreateUser(ctx context.Context, c *WSConn, msg *WSMessage) {
	if msg.Channel != "admin" {
		c.sendError(msg.ReqID, "AUTHZ_DENIED", "Admin-Channel erforderlich", nil)
		return
	}
	var req struct {
		Username string   `json:"username"`
		Password string   `json:"password"`
		Roles    []string `json:"roles"`
	}
	if err := json.Unmarshal(msg.Payload, &req); err != nil || req.Username == "" || req.Password == "" {
		c.sendError(msg.ReqID, "VALIDATION_REQUIRED", "username und password sind Pflicht", nil)
		return
	}
	if len(req.Password) < s.passwordMinLen() || len(req.Password) > authn.MaxPasswordBytes {
		c.sendError(msg.ReqID, "VALIDATION_PASSWORD_POLICY", "Passwortlänge außerhalb der Richtlinie", nil)
		return
	}
	hash, err := authn.HashPassword(req.Password, s.cfg.BcryptCost)
	if err != nil {
		c.sendInternal(msg.ReqID, "ws-admin-create-hash", err)
		return
	}
	var newID uuid.UUID
	err = s.pool.WithTenant(ctx, c.tenantID, func(tx pgx.Tx) error {
		if err := authz.Check(ctx, tx, c.tenantID, c.userID, "user", "*", "create"); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx,
			`INSERT INTO user_account (tenant_id, username, password_hash, created_by)
			 VALUES ($1,$2,$3,$4) RETURNING id`,
			c.tenantID, req.Username, hash, c.userID.String()).Scan(&newID); err != nil {
			return err
		}
		if err := assignInitialRoles(ctx, tx, c.tenantID, c.userID, newID, req.Roles); err != nil {
			return err
		}
		return audit.Append(ctx, tx, audit.Entry{
			TenantID: c.tenantID, Actor: c.userID.String(), Action: "create",
			ObjType: "user", ObjID: newID.String(), NewValue: map[string]any{"username": req.Username, "roles": req.Roles},
		})
	})
	if errors.Is(err, authz.ErrForbidden) {
		c.sendError(msg.ReqID, "AUTHZ_DENIED", "keine Admin-Berechtigung", nil)
		return
	}
	if errors.Is(err, pgx.ErrNoRows) {
		c.sendError(msg.ReqID, "VALIDATION_UNKNOWN_ROLE", "unbekannte Rolle", nil)
		return
	}
	if ce, ok := clientDBError(err); ok {
		c.sendError(msg.ReqID, ce.code, ce.msg, nil)
		return
	}
	if err != nil {
		c.sendInternal(msg.ReqID, "ws-admin-create-user", err)
		return
	}
	s.emit(c.tenantID, "user.created", map[string]any{
		"user_id": newID.String(), "username": req.Username, "roles": req.Roles,
		"tenant_id": c.tenantID.String(), "actor": c.userID.String(),
	})
	c.sendResponse(msg.ReqID, map[string]string{"id": newID.String(), "status": "created"})
}

func (s *WSServer) handleAdminLockUser(ctx context.Context, c *WSConn, msg *WSMessage) {
	if msg.Channel != "admin" {
		c.sendError(msg.ReqID, "AUTHZ_DENIED", "Admin-Channel erforderlich", nil)
		return
	}
	var lockReq struct {
		UserID string `json:"user_id"`
		Lock   *bool  `json:"lock"` // optional; der Vertrag kennt nur user_id = sperren
	}
	if err := json.Unmarshal(msg.Payload, &lockReq); err != nil {
		c.sendError(msg.ReqID, "VALIDATION_INVALID_JSON", "ungültiges JSON", nil)
		return
	}
	target, err := uuid.Parse(lockReq.UserID)
	if err != nil {
		c.sendError(msg.ReqID, "VALIDATION_INVALID_ID", "ungültige Benutzer-ID", nil)
		return
	}
	doLock := lockReq.Lock == nil || *lockReq.Lock
	err = s.pool.WithTenant(ctx, c.tenantID, func(tx pgx.Tx) error {
		if err := authz.Check(ctx, tx, c.tenantID, c.userID, "user", "*", "lock"); err != nil {
			return err
		}
		return setUserLocked(ctx, tx, c.tenantID, c.userID, target, doLock)
	})
	if errors.Is(err, authz.ErrForbidden) {
		c.sendError(msg.ReqID, "AUTHZ_DENIED", "keine Admin-Berechtigung", nil)
		return
	}
	if errors.Is(err, pgx.ErrNoRows) {
		c.sendError(msg.ReqID, "NOT_FOUND", "Benutzer nicht gefunden", nil)
		return
	}
	if errors.Is(err, errUserDeleted) {
		c.sendError(msg.ReqID, codeUserDeleted, err.Error(), nil)
		return
	}
	if err != nil {
		c.sendInternal(msg.ReqID, "ws-admin-lock-user", err)
		return
	}
	evt := "user.unlocked"
	if doLock {
		evt = "user.locked"
	}
	s.emit(c.tenantID, evt, map[string]any{
		"user_id": target.String(), "tenant_id": c.tenantID.String(), "actor": c.userID.String(),
	})
	c.sendResponse(msg.ReqID, map[string]string{"status": "updated"})
}

// --- Hilfsfunktionen ---

// Die folgenden Screen-/Listen-Helfer sind Phase-3-Stubs (Screen-Engine folgt,
// siehe MASTERPLAN Phase 3 und GAPS G-10). Sie liefern leere Modelle, damit
// der Protokollfluss end-to-end getestet werden kann.

// emptyScreenModel liefert ein leeres ScreenModel im Client-Vertrag
// (shared/types.ts: ScreenModel).
func emptyScreenModel(lang, screenID, title string) map[string]any {
	return map[string]any{
		"screen_id":      screenID,
		"title":          title,
		"fields":         []any{},
		"table_controls": []any{},
		"gui_status": map[string]any{
			"functions": []map[string]any{
				{"code": "F3", "text": i18n.Label(lang, "Zurück"), "enabled": true},
				{"code": "F12", "text": i18n.Label(lang, "Abbrechen"), "enabled": true},
				{"code": "F8", "text": i18n.Label(lang, "Ausführen"), "enabled": true},
			},
		},
		"messages": []any{},
	}
}

func (s *WSServer) buildInitialScreen(lang string, txnCode, program string, screenNumber int) map[string]any {
	m := emptyScreenModel(lang, fmt.Sprintf("%s.%d", program, screenNumber), txnCode)
	m["messages"] = []any{map[string]any{"type": "W", "text": i18n.Resolve(lang, i18n.T("Für %s ist noch keine Funktion hinterlegt", txnCode))}}
	return m
}

func (s *WSServer) getCurrentScreen(lang string) map[string]any {
	return emptyScreenModel(lang, "current", "")
}

// processScreenInput antwortet im Client-Vertrag: {screen, navigate?}.
// "navigate" wird nur bei echter Navigation gesetzt (Client wertet das
// Vorhandensein als Steuerungs-Signal aus und ersetzt sonst den Screen).
func (s *WSServer) processScreenInput(lang string, screenID string, fieldValues map[string]string, actionCode, functionKey string) map[string]any {
	nextID := screenID
	navigate := false
	switch actionCode {
	case "BACK", "F3", "CANCEL", "F12", "EXIT", "/N", "/NEX":
		navigate = true
	}
	if navigate || functionKey == "F3" {
		navigate = true
		nextID = "previous.screen"
	} else if screenID != "" {
		nextID = "next.screen"
	}
	resp := map[string]any{
		"screen": emptyScreenModel(lang, nextID, ""),
	}
	if navigate {
		resp["navigate"] = map[string]any{"action": "back"}
	}
	return resp
}

func (s *WSServer) auditInput(ctx context.Context, tenantID, userID uuid.UUID, screenID string, fieldValues map[string]string, actionCode string) {
	masked := make(map[string]string, len(fieldValues))
	for k, v := range fieldValues {
		if isSensitiveField(k) {
			v = "***"
		}
		masked[k] = v
	}
	err := s.pool.WithTenant(ctx, tenantID, func(tx pgx.Tx) error {
		return audit.Append(ctx, tx, audit.Entry{
			TenantID: tenantID, Actor: userID.String(), Action: actionCode,
			ObjType: "screen", ObjID: screenID, NewValue: masked,
		})
	})
	if err != nil {
		log.Printf("ws audit-input: %v", err)
	}
}

// isSensitiveField erkennt Felder, deren Werte nicht ins Audit-Log gehören.
func isSensitiveField(name string) bool {
	n := strings.ToLower(name)
	for _, frag := range []string{"password", "passwort", "kennwort", "secret", "token", "bcode", "pin_"} {
		if strings.Contains(n, frag) {
			return true
		}
	}
	return false
}

func (s *WSServer) fetchListData(ctx context.Context, tenantID uuid.UUID, listID, variant string, page, pageSize int, sortField, sortDir string, filterValues map[string]string) map[string]any {
	var result map[string]any
	_ = s.pool.WithTenant(ctx, tenantID, func(tx pgx.Tx) error {
		result = map[string]any{
			"list_id":     listID,
			"columns":     []any{},
			"rows":        []any{},
			"total":       0,
			"total_count": 0,
			"page":        page,
			"page_size":   pageSize,
		}
		return nil
	})
	return result
}

func (s *WSServer) executeListAction(ctx context.Context, tenantID uuid.UUID, listID, action string, params map[string]any) map[string]any {
	var result map[string]any
	_ = s.pool.WithTenant(ctx, tenantID, func(tx pgx.Tx) error {
		result = map[string]any{"status": "ok"}
		return nil
	})
	return result
}
