package db

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// TestWithTenantRejectsNilTenant: eine fehlende Mandanten-ID darf niemals
// still zu einer Transaktion ohne RLS-Kontext führen (früherer Lock-Bug).
// Der Pool ist hier leer — die Prüfung muss vor jedem DB-Zugriff greifen.
func TestWithTenantRejectsNilTenant(t *testing.T) {
	p := &Pool{}
	called := false
	err := p.WithTenant(context.Background(), uuid.Nil, func(tx pgx.Tx) error {
		called = true
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "tenant_id fehlt") {
		t.Fatalf("erwartet tenant_id-Fehler, bekam: %v", err)
	}
	if called {
		t.Fatal("fn darf bei fehlendem Mandanten nicht aufgerufen werden")
	}
}
