package api

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Ein über die Verwaltung angelegter Mandant hat die Vorlagenrollen, der eigene nicht.
func TestIntegrationMandantMitVorlagenrollen(t *testing.T) {
	e := newEnv(t)
	e.grant(e.addUser("betreiber"), "BETREIBER", map[string][]string{"tenant/*": {"create"}})
	r := e.call("POST", "/api/v1/admin/tenants", e.login("betreiber", testPassword), `{"name":"IT-`+uuid.NewString()+`"}`)
	e.want(r, 201, "", "Mandant anlegen")
	created, err := uuid.Parse(r.str("id"))
	if err != nil {
		t.Fatal(err)
	}
	count := func(tenant uuid.UUID, sql string) (n int) {
		if err := e.pool.WithTenant(context.Background(), tenant, func(tx pgx.Tx) error {
			return tx.QueryRow(context.Background(), sql, tenant).Scan(&n)
		}); err != nil {
			t.Fatal(err)
		}
		return
	}
	if n := count(created, `SELECT count(DISTINCT r.id) FROM role r JOIN role_perm p ON p.role_id = r.id WHERE r.tenant_id = $1`); n != 7 {
		t.Errorf("%d Rollen mit Rechten statt 7", n)
	}
	if n := count(e.tenantID, `SELECT count(*) FROM role WHERE tenant_id = $1 AND name = 'ACCOUNTING'`); n != 0 {
		t.Error("Vorlagenrolle im falschen Mandanten")
	}
	if n := count(e.tenantID, `SELECT count(*) FROM audit_log WHERE tenant_id = $1 AND obj_type = 'tenant'`); n != 1 {
		t.Errorf("%d Audit-Einträge zur Anlage im eigenen Mandanten", n)
	}
}
