// Package authn implementiert Passwort-Hashing (bcrypt) und serverseitige Sessions.
package authn

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

// ErrUnauthorized wird bei ungültigen Credentials oder abgelaufener Session geworfen.
var ErrUnauthorized = errors.New("unauthorized")

// Querier is a generic interface for query execution (pgx.Tx, pgxpool.Pool, pgx.Conn, etc.)
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// MaxPasswordBytes ist die harte Obergrenze von bcrypt.
const MaxPasswordBytes = 72

// HashPassword erzeugt einen bcrypt-Hash.
func HashPassword(password string, cost int) (string, error) {
	if cost < bcrypt.MinCost {
		cost = bcrypt.DefaultCost
	}
	h, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return "", fmt.Errorf("bcrypt: %w", err)
	}
	return string(h), nil
}

// VerifyPassword prüft Passwort gegen Hash (konstante Laufzeit durch bcrypt).
func VerifyPassword(password, hash string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
}

// newToken erzeugt ein kryptografisch sicheres Session-Token.
func newToken() (raw, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	raw = hex.EncodeToString(b)
	sum := sha256.Sum256([]byte(raw))
	return raw, hex.EncodeToString(sum[:]), nil
}

// CreateSession legt eine Session in der DB an und gibt Roh-Token und Session-ID zurück.
func CreateSession(ctx context.Context, q Querier, tenantID, userID uuid.UUID, ttl time.Duration) (string, uuid.UUID, error) {
	raw, hash, err := newToken()
	if err != nil {
		return "", uuid.Nil, err
	}
	var id uuid.UUID
	err = q.QueryRow(ctx, `
		INSERT INTO session (tenant_id, user_id, token_hash, expires_at)
		VALUES ($1, $2, $3, now() + $4::interval) RETURNING id`,
		tenantID, userID, hash, ttl.String()).Scan(&id)
	if err != nil {
		return "", uuid.Nil, fmt.Errorf("session insert: %w", err)
	}
	return raw, id, nil
}

// Store ist ein Querier, der zusätzlich Transaktionen im Mandanten-Kontext
// ausführen kann (*db.Pool). Tabellen mit FORCE RLS sind nur darin lesbar.
type Store interface {
	Querier
	WithTenant(ctx context.Context, tenantID uuid.UUID, fn func(pgx.Tx) error) error
}

// CheckActive prüft, ob Mandant und Benutzer aktiv sind (sonst ErrUnauthorized).
// user_account steht unter FORCE RLS und ist ohne Mandanten-Kontext leer —
// die Abfrage muss deshalb in WithTenant laufen.
func CheckActive(ctx context.Context, s Store, tenantID, userID uuid.UUID) error {
	var active bool
	err := s.WithTenant(ctx, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM user_account u JOIN tenant t ON t.id = u.tenant_id
				WHERE u.id = $1 AND u.tenant_id = $2 AND u.status = 'active' AND t.status = 'active'
			)`, userID, tenantID).Scan(&active)
	})
	if err != nil {
		return err
	}
	if !active {
		return ErrUnauthorized
	}
	return nil
}

// ValidateSession prüft ein Roh-Token und gibt tenant_id/user_id zurück.
// Zweistufig: Der erste Lookup läuft bewusst ohne Mandanten-Kontext (er ermittelt
// den Mandanten erst). Die session-Tabelle ist daher von RLS ausgenommen
// (Migration 00003, GAPS G-09) — der Lookup erfolgt nur über den SHA-256-Hash
// des zufälligen 256-Bit-Tokens. Danach wird im Mandanten-Kontext geprüft, ob
// Benutzer und Mandant aktiv sind. Ein JOIN auf user_account im ersten Schritt
// liefert unter FORCE RLS nie Zeilen.
func ValidateSession(ctx context.Context, q Store, rawToken string) (tenantID, userID uuid.UUID, err error) {
	if rawToken == "" {
		return uuid.Nil, uuid.Nil, ErrUnauthorized
	}
	sum := sha256.Sum256([]byte(rawToken))
	hash := hex.EncodeToString(sum[:])
	var expires time.Time
	err = q.QueryRow(ctx, `
		SELECT tenant_id, user_id, expires_at FROM session WHERE token_hash = $1`, hash).
		Scan(&tenantID, &userID, &expires)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, uuid.Nil, ErrUnauthorized
		}
		return uuid.Nil, uuid.Nil, err
	}
	if time.Now().After(expires) {
		return uuid.Nil, uuid.Nil, ErrUnauthorized
	}
	if err := CheckActive(ctx, q, tenantID, userID); err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	// Höchstens einmal pro Minute schreiben: Die Prüfung läuft je Request und
	// je WebSocket-Operation.
	_, err = q.Exec(ctx, `
		UPDATE session SET last_activity = now()
		WHERE token_hash = $1 AND last_activity < now() - interval '1 minute'`, hash)
	return tenantID, userID, err
}

// DestroySession invalidiert eine Session.
func DestroySession(ctx context.Context, q Querier, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	sum := sha256.Sum256([]byte(rawToken))
	_, err := q.Exec(ctx, `DELETE FROM session WHERE token_hash = $1`, hex.EncodeToString(sum[:]))
	return err
}

// DestroyOtherSessions beendet alle Sessions eines Benutzers außer der mit keepToken.
func DestroyOtherSessions(ctx context.Context, q Querier, tenantID, userID uuid.UUID, keepToken string) error {
	sum := sha256.Sum256([]byte(keepToken))
	_, err := q.Exec(ctx, `DELETE FROM session WHERE tenant_id = $1 AND user_id = $2 AND token_hash <> $3`,
		tenantID, userID, hex.EncodeToString(sum[:]))
	return err
}
