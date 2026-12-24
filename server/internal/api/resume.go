package api

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/talvix/server/internal/txn"
)

// Offene Transaktionen überstehen einen Verbindungsabbruch: Sie warten kurz auf
// txn.resume derselben Session. Wer die Verbindung ordentlich schließt, sich
// abmeldet oder dessen Session endet, gibt sie sofort frei.
const (
	txnParkGrace     = 2 * time.Minute // kürzer als die Ablaufzeit einer Sperre
	maxParkedPerUser = maxTxnsPerConn
	maxParked        = 2000
)

// sessionKey bezeichnet eine Session; nur ihr gehört eine offene Transaktion.
type sessionKey struct {
	tenant, user uuid.UUID
	token        string
}

// openTxn ist eine offene Transaktion. conn, key und timer schützt
// WSServer.txnMu; run und step gehören der Lese-Goroutine von conn.
type openTxn struct {
	id   uuid.UUID
	code string
	run  *txn.Run // nil: Aktionscode ohne Programm
	step int      // Zahl der ausgeführten Dialogschritte

	key   sessionKey
	conn  *WSConn // nil: geparkt
	timer *time.Timer
	since time.Time
}

func (c *WSConn) session() sessionKey { return sessionKey{c.tenantID, c.userID, c.token} }

// addTxn trägt eine gestartete Transaktion ein.
func (s *WSServer) addTxn(c *WSConn, t *openTxn) {
	t.key, t.conn = c.session(), c
	c.txns[t.id], c.lastTxn = t, t.id
	s.txnMu.Lock()
	s.txns[t.id] = t
	s.txnMu.Unlock()
}

// finish gibt die Sperren einer bereits ausgetragenen Transaktion frei.
func (s *WSServer) finish(ctx context.Context, t *openTxn) {
	if t.run != nil {
		t.run.End(ctx)
		return
	}
	s.locks.release(ctx, txnLockKey{tenant: t.key.tenant, user: t.key.user, typ: txnLockType, code: t.code})
}

// finishDetached beendet geparkte Transaktionen; s.ending wurde unter txnMu erhöht.
func (s *WSServer) finishDetached(list []*openTxn) {
	if len(list) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	for _, t := range list {
		s.finish(ctx, t)
	}
	s.txnMu.Lock()
	s.ending -= len(list)
	s.txnMu.Unlock()
}

// leave räumt nach dem Ende einer Verbindung auf: parken oder beenden.
func (s *WSServer) leave(c *WSConn) {
	var end []*openTxn
	s.txnMu.Lock()
	parked, own := 0, 0
	for _, t := range s.txns {
		if t.conn == nil {
			parked++
			if t.key.tenant == c.tenantID && t.key.user == c.userID {
				own++
			}
		}
	}
	for id, t := range c.txns {
		delete(c.txns, id)
		if c.final || s.draining || parked >= maxParked {
			delete(s.txns, id)
			end = append(end, t)
			continue
		}
		if own >= maxParkedPerUser {
			end = append(end, s.dropOldest(c.tenantID, c.userID))
			own--
			parked--
		}
		t.conn, t.since = nil, time.Now()
		t.timer = time.AfterFunc(s.parkGrace, func() { s.expire(t) })
		own++
		parked++
	}
	s.ending += len(end)
	s.txnMu.Unlock()
	s.finishDetached(end)
}

// dropOldest trägt die am längsten geparkte Transaktion eines Benutzers aus.
// Aufruf unter txnMu und nur, wenn es eine gibt.
func (s *WSServer) dropOldest(tenant, user uuid.UUID) *openTxn {
	var oldest *openTxn
	for _, t := range s.txns {
		if t.conn == nil && t.key.tenant == tenant && t.key.user == user && (oldest == nil || t.since.Before(oldest.since)) {
			oldest = t
		}
	}
	oldest.timer.Stop()
	delete(s.txns, oldest.id)
	return oldest
}

func (s *WSServer) expire(t *openTxn) {
	s.txnMu.Lock()
	// Ein bereits ausgelöster Timer kann eine inzwischen fortgesetzte und
	// erneut geparkte Transaktion treffen: dann zählt die neue Frist.
	if s.txns[t.id] != t || t.conn != nil || time.Since(t.since) < s.parkGrace {
		s.txnMu.Unlock()
		return
	}
	delete(s.txns, t.id)
	s.ending++
	s.txnMu.Unlock()
	s.finishDetached([]*openTxn{t})
}

// drain beendet alle geparkten Transaktionen; danach wird nicht mehr geparkt.
func (s *WSServer) drain() {
	var end []*openTxn
	s.txnMu.Lock()
	s.draining = true
	for id, t := range s.txns {
		if t.conn == nil {
			t.timer.Stop()
			delete(s.txns, id)
			end = append(end, t)
		}
	}
	s.ending += len(end)
	s.txnMu.Unlock()
	s.finishDetached(end)
}

func (s *WSServer) pendingEnds() int {
	s.txnMu.Lock()
	defer s.txnMu.Unlock()
	return s.ending
}

// claim holt eine Transaktion derselben Session auf diese Verbindung. Hält sie
// noch eine alte Verbindung, deren Abbruch der Server nicht bemerkt hat, wird
// diese getrennt; ein laufender Dialogschritt wird vorher zu Ende geführt.
// nil ohne Fehler: unbekannt, abgelaufen oder fremd.
func (s *WSServer) claim(ctx context.Context, c *WSConn, id uuid.UUID) (*openTxn, error) {
	for {
		s.txnMu.Lock()
		t := s.txns[id]
		if t == nil || t.key != c.session() {
			s.txnMu.Unlock()
			return nil, nil
		}
		old := t.conn
		if old == nil {
			t.timer.Stop()
			t.conn, c.txns[id] = c, t
			s.txnMu.Unlock()
			return t, nil
		}
		s.txnMu.Unlock()
		if old == c {
			return t, nil
		}
		_ = old.conn.Close()
		select {
		case <-old.gone:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// rotateToken hält offene Transaktionen nach session.resume an der Session.
func (s *WSServer) rotateToken(c *WSConn, token string) {
	s.txnMu.Lock()
	defer s.txnMu.Unlock()
	c.token = token
	for _, t := range c.txns {
		t.key.token = token
	}
}

var errTooManyTxns = errors.New("zu viele offene Transaktionen")

// handleTxnResume setzt Transaktionen nach einem Verbindungsabbruch fort. Es
// wird nichts wiederholt: Der Client vergleicht step mit seinem Stand und
// erkennt daran, ob eine Aktion ohne Antwort ausgeführt wurde.
func (s *WSServer) handleTxnResume(ctx context.Context, c *WSConn, msg *WSMessage) {
	var req struct {
		TxnIDs []uuid.UUID `json:"txn_ids"`
	}
	if err := json.Unmarshal(msg.Payload, &req); err != nil {
		c.sendError(msg.ReqID, "VALIDATION_INVALID_JSON", "ungültiges JSON", nil)
		return
	}
	resumed, missing, err := s.resume(ctx, c, req.TxnIDs)
	if errors.Is(err, errTooManyTxns) {
		c.sendError(msg.ReqID, "TXN_LIMIT", "zu viele offene Transaktionen", nil)
		return
	}
	if err != nil {
		c.sendInternal(msg.ReqID, "ws-txn-resume", err)
		return
	}
	c.sendResponse(msg.ReqID, map[string]any{"txns": resumed, "missing": missing})
}

func (s *WSServer) resume(ctx context.Context, c *WSConn, ids []uuid.UUID) (resumed []map[string]any, missing []string, err error) {
	resumed, missing = []map[string]any{}, []string{}
	extra := 0
	for _, id := range ids {
		if c.txns[id] == nil {
			extra++
		}
	}
	if len(c.txns)+extra > maxTxnsPerConn {
		return nil, nil, errTooManyTxns
	}
	for _, id := range ids {
		t, err := s.claim(ctx, c, id)
		if err != nil {
			return nil, nil, err
		}
		if t == nil {
			missing = append(missing, id.String())
			continue
		}
		var screen any = s.getCurrentScreen(c.lang)
		if t.run != nil {
			screen = s.view(c, t.run.Screen())
		}
		resumed = append(resumed, map[string]any{"txn_id": id.String(), "screen": screen, "step": t.step})
	}
	return resumed, missing, nil
}
