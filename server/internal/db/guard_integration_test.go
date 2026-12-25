package db_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/db"
	"github.com/talvix/server/internal/db/dbtest"
)

// tenantPolicy ist der einzige zulässige Ausdruck für USING und WITH CHECK.
const tenantPolicy = `(tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)`

// Ausnahmen vom Mandantenschutz, jede mit Grund. Neue Tabellen gehören nicht hierher.
var (
	// Tabellen mit tenant_id ohne Row-Level Security.
	noRLS = map[string]string{
		"session": "00003: Anmeldung findet den Mandanten erst über den Token-Hash",
		"api_key": "00004: Aufruf findet den Mandanten erst über den Schlüssel-Hash",
	}
	// Tabellen mit anderem Policy-Ausdruck.
	otherPolicy = map[string]string{
		"system_message": "(tenant_id IS NULL) OR ", // 00004: Zeilen ohne Mandant sind Meldungen an alle
	}
	// Tabellen ohne tenant_id.
	noTenant = map[string]string{
		"tenant":           "die Mandanten selbst",
		"goose_db_version": "Stand der Migrationen",
		"perm_activity":    "00001: hängt an perm_object, enthält nur den Namen der Aktivität",
		"dd_field":         "00002: hängt an dd_table, wird vom Server nicht benutzt",
	}
	// Fremdschlüssel zwischen Mandantentabellen ohne tenant_id. Sie stammen aus der
	// Zeit vor 00006; der Code prüft dort den Mandanten selbst.
	plainFK = map[string]string{
		"connector_run":       "config_id",
		"connector_stage_row": "run_id",
		"dd_element":          "domain_id",
		"role_assignment":     "role_id,user_id",
		"role_perm":           "object_id,role_id",
		"session":             "user_id",
		"sod_rule":            "role_a_id,role_b_id",
		"webhook_delivery":    "webhook_id",
	}
)

func collect[T any](t *testing.T, p *db.Pool, sql string) []T {
	t.Helper()
	rows, err := p.Query(context.Background(), sql)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[T])
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Jede Tabelle ist entweder vollständig nach Mandanten getrennt oder steht mit
// Grund in einer der Listen oben.
func TestIntegrationMandantenschutzVollstaendig(t *testing.T) {
	dbtest.Env(t, "TALVIX_TEST_DB_DSN")
	p := testPool(t, 2)

	type table struct {
		Name                     string
		HasTenant, Enable, Force bool
		Policies                 int
		Using, Check             string
	}
	seen := map[string]bool{}
	for _, c := range collect[table](t, p, `
		SELECT c.relname, a.attnum IS NOT NULL, c.relrowsecurity, c.relforcerowsecurity,
		       (SELECT count(*)::int FROM pg_policy WHERE polrelid = c.oid),
		       coalesce(pg_get_expr(pol.polqual, c.oid), ''), coalesce(pg_get_expr(pol.polwithcheck, c.oid), '')
		FROM pg_class c
		LEFT JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped
		LEFT JOIN pg_policy pol ON pol.polrelid = c.oid AND pol.polname = 'tenant_isolation'
		     AND pol.polcmd = '*' AND pol.polpermissive AND pol.polroles = '{0}'
		WHERE c.relkind IN ('r','p') AND c.relnamespace = 'public'::regnamespace ORDER BY 1`) {
		seen[c.Name] = true
		if !c.HasTenant {
			if noTenant[c.Name] == "" {
				t.Errorf("%s: Spalte tenant_id fehlt", c.Name)
			}
			continue
		}
		if noRLS[c.Name] != "" {
			continue
		}
		if !c.Enable || !c.Force {
			t.Errorf("%s: ENABLE=%v und FORCE=%v ROW LEVEL SECURITY, beides ist nötig", c.Name, c.Enable, c.Force)
		}
		want := tenantPolicy
		if prefix := otherPolicy[c.Name]; prefix != "" {
			want = "(" + prefix + tenantPolicy + ")"
		}
		// Eine zweite Policy würde mit ODER verknüpft und die Trennung aufweichen.
		if c.Policies != 1 || c.Using != want || c.Check != want {
			t.Errorf("%s: %d Policies, USING %q, WITH CHECK %q, erwartet genau tenant_isolation mit %q", c.Name, c.Policies, c.Using, c.Check, want)
		}
	}

	type fk struct {
		Table, Name, Columns string
		TenantToTenant       bool
	}
	plain := map[string][]string{}
	for _, k := range collect[fk](t, p, `
		SELECT c.relname, k.conname,
		       (SELECT string_agg(a.attname, '+' ORDER BY x.ord) FROM unnest(k.conkey) WITH ORDINALITY x(num, ord)
		          JOIN pg_attribute a ON a.attrelid = k.conrelid AND a.attnum = x.num),
		       EXISTS (SELECT 1 FROM unnest(k.conkey, k.confkey) x(num, fnum)
		          JOIN pg_attribute a ON a.attrelid = k.conrelid AND a.attnum = x.num AND a.attname = 'tenant_id'
		          JOIN pg_attribute f ON f.attrelid = k.confrelid AND f.attnum = x.fnum AND f.attname = 'tenant_id')
		FROM pg_constraint k JOIN pg_class c ON c.oid = k.conrelid
		WHERE k.contype = 'f' AND c.relnamespace = 'public'::regnamespace
		  AND EXISTS (SELECT 1 FROM pg_attribute WHERE attrelid = k.conrelid AND attname = 'tenant_id' AND NOT attisdropped)
		  AND EXISTS (SELECT 1 FROM pg_attribute WHERE attrelid = k.confrelid AND attname = 'tenant_id' AND NOT attisdropped)
		ORDER BY 1, 3`) {
		if k.TenantToTenant {
			continue
		}
		plain[k.Table] = append(plain[k.Table], k.Columns)
		if !slices.Contains(strings.Split(plainFK[k.Table], ","), k.Columns) {
			t.Errorf("%s: Fremdschlüssel %s (%s) läuft nicht über tenant_id und könnte auf fremde Mandanten zeigen", k.Table, k.Name, k.Columns)
		}
	}

	// Überholte Ausnahmen müssen aus den Listen verschwinden.
	for name := range noRLS {
		if !seen[name] {
			t.Errorf("Ausnahme für unbekannte Tabelle %s", name)
		}
	}
	for name := range noTenant {
		if !seen[name] {
			t.Errorf("Ausnahme für unbekannte Tabelle %s", name)
		}
	}
	for name, want := range plainFK {
		if got := strings.Join(plain[name], ","); got != want {
			t.Errorf("Ausnahmen für Fremdschlüssel von %s: Liste %q, Datenbank %q", name, want, got)
		}
	}
}
