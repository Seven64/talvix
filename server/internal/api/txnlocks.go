package api

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/db"
	"github.com/talvix/server/internal/lock"
	"github.com/talvix/server/internal/txn"
)

const (
	txnLockType       = "transaction"
	txnLockRefresh    = time.Minute
	txnLockStaleAfter = txn.LockStaleAfter
)

type txnLockKey struct {
	tenant, user uuid.UUID
	typ          string // txnLockType oder Objektart eines Belegs
	code         string
}

type txnLockEntry struct {
	mu   sync.Mutex // serialisiert Enqueue/Dequeue desselben Schlüssels
	refs int        // geschützt durch txnLocks.mu: Einträge in Benutzung
	held int        // geschützt durch mu: offene Transaktionen
}

// txnLocks zählt, wie viele Transaktionen (Tabs, Fenster) eines Benutzers eine
// Sperre halten. Die DB-Sperre gehört dem Benutzer und wird erst freigegeben,
// wenn die letzte Transaktion endet.
type txnLocks struct {
	pool    *db.Pool
	mu      sync.Mutex
	entries map[txnLockKey]*txnLockEntry
}

func newTxnLocks(pool *db.Pool) *txnLocks {
	return &txnLocks{pool: pool, entries: map[txnLockKey]*txnLockEntry{}}
}

func (l *txnLocks) ref(k txnLockKey) *txnLockEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entries[k]
	if e == nil {
		e = &txnLockEntry{}
		l.entries[k] = e
	}
	e.refs++
	return e
}

func (l *txnLocks) unref(k txnLockKey, e *txnLockEntry, n int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e.refs -= n; e.refs <= 0 {
		delete(l.entries, k)
	}
}

func lockOwner(userID uuid.UUID) string { return txn.LockOwner(userID) }

// objLocks verbindet die Objektsperren der Transaktionslaufzeit mit der Zählung
// je Benutzer und den Lebenszeichen.
type objLocks struct {
	l            *txnLocks
	tenant, user uuid.UUID
}

func (o objLocks) key(k txn.LockKey) txnLockKey {
	return txnLockKey{tenant: o.tenant, user: o.user, typ: k.Type, code: k.Key}
}

// Adopt übernimmt eine Sperre, die im Dialogschritt bereits gesetzt wurde.
func (o objLocks) Adopt(k txn.LockKey) {
	e := o.l.ref(o.key(k))
	e.mu.Lock()
	e.held++
	e.mu.Unlock()
}

func (o objLocks) Release(ctx context.Context, k txn.LockKey) { o.l.release(ctx, o.key(k)) }

// acquire sperrt die Transaktion; jeder Erfolg braucht genau ein release.
func (l *txnLocks) acquire(ctx context.Context, k txnLockKey) error {
	e := l.ref(k)
	e.mu.Lock()
	defer e.mu.Unlock()
	err := l.pool.WithTenant(ctx, k.tenant, func(tx pgx.Tx) error {
		if _, err := lock.SweepStale(ctx, tx, k.tenant, txnLockStaleAfter); err != nil {
			return err
		}
		return lock.Enqueue(ctx, tx, k.tenant, k.typ, k.code, lockOwner(k.user))
	})
	if err != nil {
		l.unref(k, e, 1)
		return err
	}
	e.held++
	return nil
}

func (l *txnLocks) release(ctx context.Context, k txnLockKey) {
	e := l.ref(k)
	e.mu.Lock()
	defer e.mu.Unlock()
	defer l.unref(k, e, 2) // eigene Referenz + die aus acquire
	if e.held--; e.held > 0 {
		return
	}
	err := l.pool.WithTenant(ctx, k.tenant, func(tx pgx.Tx) error {
		return lock.Dequeue(ctx, tx, k.tenant, k.typ, k.code, lockOwner(k.user))
	})
	if err != nil {
		// Bleibt sie stehen, läuft sie nach txnLockStaleAfter ab.
		log.Printf("sperre freigeben (%s): %v", k.code, err)
	}
}

// refreshLoop sendet Lebenszeichen für alle gehaltenen Sperren.
func (l *txnLocks) refreshLoop(ctx context.Context) {
	ticker := time.NewTicker(txnLockRefresh)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			l.mu.Lock()
			keys := make([]txnLockKey, 0, len(l.entries))
			for k := range l.entries {
				keys = append(keys, k)
			}
			l.mu.Unlock()
			for _, k := range keys {
				opCtx, cancel := context.WithTimeout(ctx, cleanupTimeout)
				if err := l.pool.WithTenant(opCtx, k.tenant, func(tx pgx.Tx) error {
					return lock.Refresh(opCtx, tx, k.tenant, k.typ, k.code, lockOwner(k.user))
				}); err != nil {
					log.Printf("sperre verlängern (%s): %v", k.code, err)
				}
				cancel()
			}
		}
	}
}
