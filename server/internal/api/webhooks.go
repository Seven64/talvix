package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	conn "github.com/talvix/server/internal/connector"
	"github.com/talvix/server/internal/db"
)

// webhookConfig ist eine Zeile der webhook-Tabelle (Teilmenge).
type webhookConfig struct {
	ID        uuid.UUID
	URL       string
	SecretEnv string
	Events    []string
}

// signWebhook berechnet die HMAC-SHA256-Signatur des Payloads (Hex).
func signWebhook(secret string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

// deliverWebhook sendet ein Event an eine URL und gibt HTTP-Status zurück.
// secretEnv löst das HMAC-Secret aus der Umgebung auf (Wert nie in der DB).
func deliverWebhook(ctx context.Context, url, secretEnv, event string, payload []byte) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Talvix-Event", event)
	if secretEnv != "" {
		secret, err := conn.LookupSecretEnv(secretEnv)
		if err != nil {
			return 0, err // nie still unsigniert zustellen
		}
		req.Header.Set("X-Talvix-Signature", "sha256="+signWebhook(secret, payload))
	}
	resp, err := conn.HTTPClient(5 * time.Second).Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, nil
}

// emitWebhook versendet ein Event an alle aktivierten Webhooks des Mandanten,
// die das Event abonniert haben (oder alle Events bei leerer Liste).
// Vertrauenswürdige interne Ereignisse: user.created, user.locked,
// user.unlocked, tenant.created, webhook.test. Fire-and-forget im Aufrufer
// per Goroutine ausführen; Zustellung wird in webhook_delivery protokolliert.
func emitWebhook(ctx context.Context, pool *db.Pool, tenantID uuid.UUID, event string, payload any) {
	if tenantID == uuid.Nil {
		return
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return
	}
	var hooks []webhookConfig
	_ = pool.WithTenant(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx,
			`SELECT id, url, COALESCE(secret_env,''), COALESCE(events,'{}') FROM webhook WHERE tenant_id=$1 AND enabled = true`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var h webhookConfig
			if err := rows.Scan(&h.ID, &h.URL, &h.SecretEnv, &h.Events); err == nil {
				hooks = append(hooks, h)
			}
		}
		return rows.Err()
	})
	for _, h := range hooks {
		if len(h.Events) > 0 && !containsString(h.Events, event) {
			continue
		}
		status, derr := deliverWebhook(ctx, h.URL, h.SecretEnv, event, body)
		deliverErr := ""
		if derr != nil {
			deliverErr = derr.Error()
		}
		_ = pool.WithTenant(ctx, tenantID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx,
				`INSERT INTO webhook_delivery (tenant_id, webhook_id, event, payload, status, error)
				 VALUES ($1,$2,$3,$4,$5,$6)`,
				tenantID, h.ID, event, body, status, nilString(deliverErr))
			return err
		})
	}
}

func nilString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func containsString(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
