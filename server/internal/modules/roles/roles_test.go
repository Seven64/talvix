package roles_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/config"
	"github.com/talvix/server/internal/i18n"
	"github.com/talvix/server/internal/modules"
	"github.com/talvix/server/internal/modules/roles"
	"github.com/talvix/server/internal/txn/txntest"
)

func ensure(e *txntest.Env) {
	e.T.Helper()
	e.Tx(func(ctx context.Context, tx pgx.Tx) error {
		return roles.Ensure(ctx, tx, e.Tenant, "test", e.Reg.Codes())
	})
}

func assign(e *txntest.Env, user uuid.UUID, role string) {
	e.T.Helper()
	e.Tx(func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO role_assignment (tenant_id, user_id, role_id) SELECT $1, $2, id FROM role WHERE tenant_id = $1 AND name = $3`, e.Tenant, user, role)
		return err
	})
}

func may(e *txntest.Env, user uuid.UUID, code string) bool {
	return e.Scalar(`SELECT EXISTS (SELECT 1 FROM role_assignment a JOIN role_perm rp ON rp.role_id = a.role_id
		JOIN perm_object o ON o.id = rp.object_id WHERE a.user_id = $1 AND o.obj_name = $2)`, user, code) == "true"
}

func TestVorlagenrollen(t *testing.T) {
	e := txntest.New(t, modules.Registry(config.Config{}))
	// Eine eigene Rolle gleichen Namens bleibt, wie sie ist.
	e.Tx(func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO role (tenant_id, name, description) VALUES ($1,'SALES','Unser Vertrieb')`, e.Tenant)
		return err
	})
	ensure(e)
	rights := e.Scalar(`SELECT count(*) FROM role_perm`)
	audits := e.Scalar(`SELECT count(*) FROM audit_log WHERE obj_type = 'role'`)
	ensure(e)
	if e.Scalar(`SELECT count(*) FROM role_perm`) != rights || audits != "7" || e.Scalar(`SELECT count(*) FROM audit_log WHERE obj_type = 'role'`) != audits {
		t.Error("zweiter Lauf hat etwas geändert")
	}
	if got := e.Scalar(`SELECT r.description||count(p.id) FROM role r LEFT JOIN role_perm p ON p.role_id = r.id WHERE r.name = 'SALES' GROUP BY r.description`); got != "Unser Vertrieb0" {
		t.Errorf("eigene Rolle verändert: %s", got)
	}
	if n := e.Scalar(`SELECT count(*) FROM perm_object WHERE obj_type = 'transaction' AND NOT obj_name = ANY($1)`, e.Reg.Codes()); n != "0" {
		t.Errorf("%s Rechte auf nicht registrierte Codes", n)
	}

	for role, tc := range map[string]struct{ yes, no []string }{
		"PURCHASING":      {[]string{"ME21N", "MM01"}, []string{"FB50", "F-53", "MIRO", "SU01"}},
		"WAREHOUSE":       {[]string{"MIGO", "VL01N", "ZSCAN"}, []string{"ME21N", "FBL3N", "SU01", "MB1A", "MB1C"}},
		"WAREHOUSE_LEAD":  {[]string{"MIGO", "ZSCAN", "MB1A", "MB1C"}, []string{"ME21N", "FBL3N", "SU01"}},
		"ACCOUNTING":      {[]string{"FB50", "F-28", "F-53", "FC10"}, []string{"OB52", "FAGLGVTR", "ME21N", "SU01"}},
		"ACCOUNTING_LEAD": {[]string{"FB50", "OB52", "FAGLGVTR"}, []string{"ME21N", "SU01"}},
		"PRODUCTION":      {[]string{"CS01", "CO01", "CO11N"}, []string{"FB50", "ME21N", "VA01", "ZIMPORT", "SU01"}},
		"DISPLAY":         {[]string{"FBL3N", "ME23N", "FC10"}, []string{"FB50", "MM02", "OB52", "FAGLGVTR", "SU01"}},
	} {
		user := e.AddUser("u-" + role)
		assign(e, user, role)
		for _, code := range tc.yes {
			e.StartAs(user, code)
		}
		for _, code := range tc.no {
			if may(e, user, code) {
				t.Errorf("%s darf %s", role, code)
			}
		}
	}

	// Entzug wirkt auf die laufende Transaktion sofort.
	user := e.AddUser("entzug")
	assign(e, user, "ACCOUNTING_LEAD")
	e.StartAs(user, "OB52")
	e.Tx(func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM role_assignment WHERE tenant_id = $1 AND user_id = $2`, e.Tenant, user)
		return err
	})
	if _, err := e.Reg.Start(context.Background(), e.Pool, nil, e.Tenant, user, "OB52"); err == nil {
		t.Error("OB52 startet nach dem Entzug")
	}
}

func TestVorlagenrollenUebersetzt(t *testing.T) {
	for _, r := range roles.Templates {
		if !i18n.Known(r.Description) {
			t.Errorf("%s: ohne Übersetzung %q", r.Name, r.Description)
		}
	}
}
