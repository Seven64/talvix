package users_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/authn"
	"github.com/talvix/server/internal/config"
	"github.com/talvix/server/internal/modules/users"
	"github.com/talvix/server/internal/txn"
	"github.com/talvix/server/internal/txn/txntest"
)

const pw = "Geheim-Wort-1"

type fields = map[string]string
type tables = map[string][][]string

func newEnv(t *testing.T, rights ...string) *txntest.Env {
	r := txn.NewRegistry()
	users.Register(r, config.Config{PasswordMinLength: 10, BcryptCost: 4})
	e := txntest.New(t, r)
	for _, right := range rights {
		obj, act, _ := strings.Cut(right, "/")
		e.Grant(e.User, obj, "*", act)
	}
	return e
}

func fullEnv(t *testing.T) *txntest.Env {
	return newEnv(t, "user/display", "user/create", "user/lock", "user/change", "role/change")
}

func exec(e *txntest.Env, sql string, args ...any) {
	e.T.Helper()
	e.Tx(func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, sql, args...)
		return err
	})
}

func addRole(e *txntest.Env, name string) string {
	e.T.Helper()
	exec(e, `INSERT INTO role (tenant_id, name, description) VALUES ($1,$2,'Text')`, e.Tenant, name)
	return e.Scalar(`SELECT id FROM role WHERE name = $1`, name)
}

func addSession(e *txntest.Env, user uuid.UUID) {
	e.T.Helper()
	if _, _, err := authn.CreateSession(context.Background(), e.Pool, e.Tenant, user, time.Hour); err != nil {
		e.T.Fatal(err)
	}
}

func want(t *testing.T, what, got, expected string) {
	t.Helper()
	if got != expected {
		t.Errorf("%s: %q, erwartet %q", what, got, expected)
	}
}

func offers(d *txntest.Dialog, code string) bool {
	return slices.ContainsFunc(d.S.Status.Functions, func(f txn.Function) bool { return f.Code == code })
}

// open sucht den Benutzer und öffnet sein Detail.
func open(e *txntest.Env, as uuid.UUID, name string) *txntest.Dialog {
	e.T.Helper()
	d := e.StartAs(as, "SU01").Do("SEARCH", fields{"query": name}, nil).Pick("users", 0).WantOK("öffnen")
	want(e.T, "Benutzer", d.Field("username"), name)
	return d
}

func active(e *txntest.Env, user uuid.UUID, role string) string {
	e.T.Helper()
	return e.Scalar(`SELECT count(*) FROM role_assignment ra JOIN role r ON r.id = ra.role_id
		WHERE ra.user_id = $1 AND r.name = $2 AND ra.valid_from <= now() AND (ra.valid_to IS NULL OR ra.valid_to > now())`, user, role)
}

func audits(e *txntest.Env, action, objID string) string {
	e.T.Helper()
	return e.Scalar(`SELECT count(*) FROM audit_log WHERE action = $1 AND obj_id = $2 AND actor = $3`, action, objID, e.User.String())
}

func TestSuche(t *testing.T) {
	e := fullEnv(t)
	anna := e.AddUser("anna_1")
	e.AddUser("annax1")
	addRole(e, "ALT")
	addRole(e, "NEU")
	exec(e, `INSERT INTO role_assignment (tenant_id, user_id, role_id, valid_from, valid_to)
		SELECT tenant_id, $1, id, now() - interval '2 days', CASE name WHEN 'ALT' THEN now() - interval '1 day' END
		FROM role WHERE name IN ('ALT','NEU')`, anna)
	exec(e, `UPDATE user_account SET status = 'locked', mfa_secret = 'S', last_login_at = now() WHERE id = $1`, anna)
	d := e.Start("SU01").Do("ENTER", fields{"query": "NNA_"}, nil).WantOK("suchen")
	rows := d.Table("users").Rows
	if len(rows) != 1 { // „_" ist kein Platzhalter
		t.Fatalf("Treffer: %v", rows)
	}
	if r := rows[0]; r[0] != "anna_1" || r[1] != "Gesperrt" || r[2] != "NEU" || r[3] == "" || r[4] != "Ja" {
		t.Errorf("Zeile: %v", r)
	}
	exec(e, `INSERT INTO user_account (tenant_id, username, password_hash) SELECT $1::uuid, 'm' || g, 'x' FROM generate_series(1,201) g`, e.Tenant)
	d.Do("SEARCH", fields{"query": "m"}, nil)
	if n := len(d.Table("users").Rows); n != 200 || !strings.Contains(d.Msg("W"), "200") {
		t.Errorf("Obergrenze: %d Zeilen, Hinweis %q", n, d.Msg("W"))
	}
	if !strings.Contains(d.Do("SEARCH", fields{"query": "gibtsnicht"}, nil).Msg("I"), "Keine Benutzer") {
		t.Error("Hinweis auf leere Liste fehlt")
	}
}

func TestAnlegen(t *testing.T) {
	e := fullEnv(t)
	addRole(e, "LAGER")
	d := e.Start("SU01").Do("CREATE", nil, nil).WantOK("Maske")
	sel := tables{"roles": {{"X", "LAGER", "gefälscht"}, {"", "FREMD", ""}}}
	d.Do("SAVE", fields{"username": "berta", "password": pw, "password_repeat": pw}, sel).WantOK("sichern")
	want(t, "Meldung", d.Msg("S"), "Benutzer berta wurde angelegt")
	want(t, "Maske", d.S.ID, "SU01.3")
	id := e.Scalar(`SELECT id FROM user_account WHERE username = 'berta'`)
	if err := authn.VerifyPassword(pw, e.Scalar(`SELECT password_hash FROM user_account WHERE id = $1`, id)); err != nil {
		t.Errorf("Anmeldung mit dem Passwort: %v", err)
	}
	want(t, "Rolle", active(e, uuid.MustParse(id), "LAGER"), "1")
	want(t, "Audit", audits(e, "create", id), "1")
	want(t, "Audit-Rollen", e.Scalar(`SELECT new_value->'roles'->>0 FROM audit_log WHERE obj_id = $1`, id), "LAGER")
	d.Do("BACK", nil, nil)
	want(t, "Liste", d.S.ID, "SU01.1")
}

func TestAnlegenPrueft(t *testing.T) {
	e := fullEnv(t)
	d := e.Start("SU01").Do("CREATE", nil, nil)
	for _, c := range []struct{ name, pw, repeat, msg string }{
		{"", pw, pw, "Pflicht"},
		{"ab", pw, pw, "3 bis 64"},
		{strings.Repeat("a", 65), pw, pw, "höchstens 64"},
		{"a b c", pw, pw, "nicht erlaubt"},
		{"abc\tdef", pw, pw, "nicht erlaubt"},
		{"abc\u200bdef", pw, pw, "nicht erlaubt"},
		{"tester", pw, pw, "bereits vorhanden"},
		{"neu", "", "", "Passwort ist Pflicht"},
		{"neu", "kurz", "kurz", "mindestens 10"},
		{"neu", strings.Repeat("ä", 37), strings.Repeat("ä", 37), "höchstens 72 Byte"},
		{"neu", pw, pw + " ", "stimmen nicht überein"},
	} {
		d.Do("SAVE", fields{"username": c.name, "password": c.pw, "password_repeat": c.repeat}, nil).WantError(c.msg, fmt.Sprintf("%q", c.name))
	}
	want(t, "Benutzer", e.Scalar(`SELECT count(*) FROM user_account`), "1")
	grenze := strings.Repeat("ä", 36)
	d.Do("SAVE", fields{"username": "neu", "password": grenze, "password_repeat": grenze}, nil).WantOK("72 Byte")
}

func TestManipulierteRollen(t *testing.T) {
	e := fullEnv(t)
	addRole(e, "LAGER")
	addRole(fullEnv(t), "FREMD") // anderer Mandant
	ziel := e.AddUser("ziel")
	neu := fields{"username": "neu", "password": pw, "password_repeat": pw}
	c := e.Start("SU01").Do("CREATE", nil, nil)
	r := open(e, e.User, "ziel").Do("ROLES", nil, nil).WantOK("Rollenmaske")
	for _, d := range []*txntest.Dialog{c, r} {
		d.Do("SAVE", neu, tables{"roles": {{"X", "FREMD", ""}}}).WantError("FREMD ist nicht vorhanden", "fremder Mandant")
		d.Do("SAVE", neu, tables{"roles": {{"X", "ERFUNDEN", ""}}}).WantError("nicht vorhanden", "erfundene Rolle")
		d.Do("SAVE", neu, tables{"roles": {{"X", "", ""}}}).WantError("Neue Zeilen", "neue Zeile")
		d.Do("SAVE", neu, tables{"roles": {{"ja", "LAGER", ""}}}).WantError("Zugeordnet", "ungültige Auswahl")
		d.Do("SAVE", neu, tables{"roles": {{"X", "LAGER", ""}, {"X", "FREMD", ""}}}).WantError("nicht vorhanden", "gemischt")
	}
	want(t, "Benutzer", e.Scalar(`SELECT count(*) FROM user_account WHERE username = 'neu'`), "0")
	want(t, "Rollen", e.Scalar(`SELECT count(*) FROM role_assignment WHERE user_id = $1`, ziel), "0")
	r.Do("SAVE", nil, tables{"roles": {{"X", "LAGER", ""}, {"X", "LAGER", ""}}}).WantOK("doppelte Zeile")
	want(t, "Rolle", active(e, ziel, "LAGER"), "1")
	if rows := e.Start("SU01").Table("users").Rows; len(rows) != 2 {
		t.Errorf("Liste zeigt fremde Benutzer: %v", rows)
	}
}

func TestRollenAendern(t *testing.T) {
	e := fullEnv(t)
	ziel := e.AddUser("ziel")
	a, b, zeit := addRole(e, "A"), addRole(e, "B"), addRole(e, "ZEIT")
	exec(e, `INSERT INTO role_assignment (tenant_id, user_id, role_id, valid_from, valid_to) VALUES
		($1,$2,$3, now() - interval '2 days', now() - interval '1 day'), ($1,$2,$4, now(), NULL), ($1,$2,$5, now(), now() + interval '9 days')`,
		e.Tenant, ziel, a, b, zeit)
	stand := e.Scalar(`SELECT changed_at FROM user_account WHERE id = $1`, ziel)
	d := open(e, e.User, "ziel").Do("ROLES", nil, nil)
	marked := map[string]string{}
	for _, r := range d.Table("roles").Rows {
		marked[r[1]] = r[0]
	}
	if marked["A"] != "" || marked["B"] != "X" || marked["ZEIT"] != "X" {
		t.Fatalf("Anzeige: %v", marked)
	}
	// Zwischendurch über die REST-Schnittstelle vergeben: bleibt erhalten.
	c := addRole(e, "C")
	exec(e, `INSERT INTO role_assignment (tenant_id, user_id, role_id) VALUES ($1,$2,$3)`, e.Tenant, ziel, c)
	d.Do("SAVE", nil, tables{"roles": {{"X", "A"}, {"", "B"}, {"X", "ZEIT"}}}).WantOK("sichern")
	want(t, "Meldung", d.Msg("S"), "Rollen von ziel wurden geändert")
	want(t, "A erneuert", active(e, ziel, "A"), "1")
	want(t, "B entzogen", active(e, ziel, "B"), "0")
	want(t, "C ungesehen", active(e, ziel, "C"), "1")
	want(t, "Befristung bleibt", e.Scalar(`SELECT count(*) FROM role_assignment WHERE role_id = $1 AND valid_to IS NOT NULL`, zeit), "1")
	want(t, "Audit Zuordnung", audits(e, "assign_user", a), "1")
	want(t, "Audit Entzug", audits(e, "unassign_user", b), "1")
	want(t, "Audit unverändert", audits(e, "assign_user", zeit), "0")
	if e.Scalar(`SELECT changed_at FROM user_account WHERE id = $1`, ziel) == stand {
		t.Error("changed_at nicht fortgeschrieben")
	}
	want(t, "Sperre frei", e.Scalar(`SELECT count(*) FROM lock_object`), "0")
	d.Do("ROLES", nil, nil).Do("SAVE", nil, nil).WantOK("ohne Änderung")
	want(t, "Hinweis", d.Msg("I"), "Keine Änderung")
	d.Do("ROLES", nil, nil).Do("SAVE", nil, tables{"roles": {{"X", "A"}, {"X", "B"}, {"X", "C"}, {"X", "ZEIT"}}}).WantOK("wieder zuordnen")
	want(t, "B wieder da", active(e, ziel, "B"), "1")
}

func TestSperrenUndEntsperren(t *testing.T) {
	e := fullEnv(t)
	ziel := e.AddUser("ziel")
	addSession(e, ziel)
	addSession(e, ziel)
	addSession(e, e.User)
	d := open(e, e.User, "ziel").Do("LOCK", nil, nil).WantOK("sperren")
	want(t, "Anzeige", d.Field("status"), "Gesperrt")
	want(t, "Status", e.Scalar(`SELECT status FROM user_account WHERE id = $1`, ziel), "locked")
	want(t, "Sitzungen", e.Scalar(`SELECT count(*) FROM session WHERE user_id = $1`, ziel), "0")
	want(t, "andere Sitzungen", e.Scalar(`SELECT count(*) FROM session WHERE user_id = $1`, e.User), "1")
	want(t, "Audit", audits(e, "lock", ziel.String()), "1")
	d.Do("LOCK", nil, nil).WantError("nicht verfügbar", "doppelt sperren")
	d.Do("UNLOCK", nil, nil).WantOK("entsperren")
	want(t, "Status", e.Scalar(`SELECT status FROM user_account WHERE id = $1`, ziel), "active")
	want(t, "Audit", audits(e, "unlock", ziel.String()), "1")
}

func TestPasswortZuruecksetzen(t *testing.T) {
	e := fullEnv(t)
	ziel := e.AddUser("ziel")
	addSession(e, ziel)
	d := open(e, e.User, "ziel").Do("RESET", nil, nil).WantOK("Maske")
	d.Do("SAVE", fields{"password": pw, "password_repeat": "anders"}, nil).WantError("stimmen nicht", "Wiederholung")
	d.Do("SAVE", fields{"password": "kurz", "password_repeat": "kurz"}, nil).WantError("mindestens", "Richtlinie")
	want(t, "Sitzung vor Erfolg", e.Scalar(`SELECT count(*) FROM session WHERE user_id = $1`, ziel), "1")
	d.Do("SAVE", fields{"password": pw, "password_repeat": pw}, nil).WantOK("sichern")
	want(t, "Maske", d.S.ID, "SU01.3")
	if err := authn.VerifyPassword(pw, e.Scalar(`SELECT password_hash FROM user_account WHERE id = $1`, ziel)); err != nil {
		t.Errorf("neues Passwort: %v", err)
	}
	want(t, "Sitzungen", e.Scalar(`SELECT count(*) FROM session WHERE user_id = $1`, ziel), "0")
	want(t, "Audit", audits(e, "reset_password", ziel.String()), "1")
	want(t, "Sperre frei", e.Scalar(`SELECT count(*) FROM lock_object`), "0")
}

// Passwörter dürfen weder in Masken noch in Meldungen noch im Audit-Log stehen.
func TestPasswortBleibtGeheim(t *testing.T) {
	e := fullEnv(t)
	const geheim = "Kiebitz"
	try := func(d *txntest.Dialog, name string) {
		t.Helper()
		for _, f := range [][3]string{
			{"SAVE", geheim, geheim},                             // zu kurz
			{"SAVE", geheim + "-12345", geheim + "-67890"},       // ungleich
			{"SAVE", geheim + strings.Repeat("x", 80), geheim},   // zu lang
			{"SAVE", geheim + strings.Repeat("x", 5000), geheim}, // über der Feldgrenze
			{"SAVE", geheim + "\x00", geheim},                    // ungültiges Zeichen
			{"ENTER", geheim + "-12345", geheim + "-12345"},      // nur prüfen
			{"UNSINN", geheim + "-12345", geheim + "-12345"},     // Funktion nicht verfügbar
			{"SAVE", geheim + "-12345", geheim + "-12345"},       // Erfolg
		} {
			d.Do(f[0], fields{"username": name, "password": f[1], "password_repeat": f[2]}, nil)
			if b, _ := json.Marshal(d.S); strings.Contains(string(b), geheim) {
				t.Errorf("%s %s: Passwort in der Maske: %s", name, f[0], b)
			}
		}
		d.WantOK("sichern")
	}
	try(e.Start("SU01").Do("CREATE", nil, nil), "neu")
	e.AddUser("ziel")
	try(open(e, e.User, "ziel").Do("RESET", nil, nil), "ziel")
	want(t, "Audit-Einträge", e.Scalar(`SELECT count(*) FROM audit_log WHERE action IN ('create','reset_password')`), "2")
	want(t, "Audit mit Passwort oder Hash", e.Scalar(`SELECT count(*) FROM audit_log a WHERE strpos(a::text, $1) > 0
		OR EXISTS (SELECT 1 FROM user_account u WHERE length(u.password_hash) > 20 AND strpos(a::text, u.password_hash) > 0)`, geheim), "0")
}

func TestEigenerBenutzer(t *testing.T) {
	e := fullEnv(t)
	addRole(e, "ZUSATZ")
	d := open(e, e.User, "tester")
	d.Do("LOCK", nil, nil).WantError("nicht verfügbar", "sich selbst sperren")
	d.Do("RESET", nil, nil).WantError("nicht verfügbar", "eigenes Passwort")
	own := "T-" + e.User.String()
	d.Do("ROLES", nil, nil).WantOK("Rollenmaske").Do("SAVE", nil, tables{"roles": {{"", own}}}).WantError("Eigene Rollen", "Entzug")
	want(t, "Rolle", active(e, e.User, own), "1")
	// Wie in der REST-Schnittstelle: Zuordnen darf man auch sich selbst.
	d.Do("SAVE", nil, tables{"roles": {{"X", own}, {"X", "ZUSATZ"}}}).WantOK("zuordnen")
	want(t, "Zusatzrolle", active(e, e.User, "ZUSATZ"), "1")
}

func TestGeloeschterBenutzer(t *testing.T) {
	e := fullEnv(t)
	ziel := e.AddUser("ziel")
	d := open(e, e.User, "ziel")
	m := open(e, e.User, "ziel").Do("RESET", nil, nil)
	exec(e, `UPDATE user_account SET status = 'deleted' WHERE id = $1`, ziel)
	for _, code := range []string{"LOCK", "ROLES", "RESET"} {
		d.Do(code, nil, nil).WantError("inzwischen geändert", code)
	}
	m.Do("SAVE", fields{"password": pw, "password_repeat": pw}, nil).WantError("inzwischen geändert", "Passwort")
	d = open(e, e.User, "ziel")
	want(t, "Status", d.Field("status"), "Gelöscht")
	for _, code := range []string{"LOCK", "UNLOCK", "ROLES", "RESET"} {
		if offers(d, code) {
			t.Errorf("%s bei gelöschtem Benutzer angeboten", code)
		}
	}
}

func TestKonflikte(t *testing.T) {
	e := fullEnv(t)
	ziel := e.AddUser("ziel")
	addRole(e, "A")
	alt := open(e, e.User, "ziel")
	rollen := open(e, e.User, "ziel").Do("ROLES", nil, nil)
	// Zweiter Tab desselben Benutzers: Die Objektsperre greift nicht, changed_at schon.
	open(e, e.User, "ziel").Do("ROLES", nil, nil).Do("SAVE", nil, tables{"roles": {{"X", "A"}}}).WantOK("zuordnen")
	alt.Do("LOCK", nil, nil).WantError("inzwischen geändert", "veralteter Stand")
	rollen.Do("SAVE", nil, tables{"roles": {{"X", "T-" + e.User.String()}}}).WantError("inzwischen geändert", "veraltete Rollenmaske")
	want(t, "Status", e.Scalar(`SELECT status FROM user_account WHERE id = $1`, ziel), "active")

	andere := e.AddUser("zweite")
	e.Grant(andere, "transaction", "SU01", "execute")
	e.Grant(andere, "role", "*", "change")
	for _, act := range []string{"display", "lock", "change"} {
		e.Grant(andere, "user", "*", act)
	}
	halter := open(e, e.User, "ziel").Do("RESET", nil, nil).WantOK("Maske")
	d := open(e, andere, "ziel")
	for _, code := range []string{"LOCK", "ROLES", "RESET"} {
		d.Do(code, nil, nil).WantError("anderen Benutzer", code)
	}
	halter.Do("BACK", nil, nil)
	d.Do("LOCK", nil, nil).WantOK("nach Freigabe")
}

func TestEinzelrechte(t *testing.T) {
	for _, c := range []struct{ right, code string }{
		{"", ""}, {"user/create", "CREATE"}, {"user/lock", "LOCK"}, {"user/change", "RESET"}, {"role/change", "ROLES"},
	} {
		e := newEnv(t, "user/display")
		if obj, act, ok := strings.Cut(c.right, "/"); ok {
			e.Grant(e.User, obj, "*", act)
		}
		e.AddUser("ziel")
		liste, detail := e.Start("SU01"), open(e, e.User, "ziel")
		for _, code := range []string{"CREATE", "LOCK", "RESET", "ROLES"} {
			d := detail
			if code == "CREATE" {
				d = liste
			}
			if offers(d, code) != (code == c.code) {
				t.Errorf("Recht %q: Funktion %s falsch angeboten", c.right, code)
			}
			if code != c.code {
				d.Do(code, nil, nil).WantError("nicht verfügbar", c.right+" "+code)
			}
		}
	}
	e := newEnv(t)
	if _, err := e.Reg.Start(context.Background(), e.Pool, nil, e.Tenant, e.User, "SU01"); err == nil || !strings.Contains(err.Error(), "Keine Berechtigung") {
		t.Errorf("Start ohne user/display: %v", err)
	}
}

// Anlegen ohne role/change: keine Rollentabelle, mitgeschickte Zeilen wirken nicht.
func TestAnlegenOhneRollenrecht(t *testing.T) {
	e := newEnv(t, "user/display", "user/create")
	addRole(e, "A")
	d := e.Start("SU01").Do("CREATE", nil, nil)
	if len(d.S.Tables) != 0 {
		t.Error("Rollentabelle ohne Recht angeboten")
	}
	d.Do("SAVE", fields{"username": "neu", "password": pw, "password_repeat": pw}, tables{"roles": {{"X", "A"}}}).WantOK("sichern")
	want(t, "Rollen", e.Scalar(`SELECT count(*) FROM role_assignment ra JOIN user_account u ON u.id = ra.user_id WHERE u.username = 'neu'`), "0")
}

// Ein Entzug des Rechts wirkt auch in bereits geöffneten Masken.
func TestRechteentzugWirktSofort(t *testing.T) {
	e := fullEnv(t)
	ziel := e.AddUser("ziel")
	addRole(e, "A")
	neu := fields{"username": "neu", "password": pw, "password_repeat": pw}
	mitRolle, ohneRolle := e.Start("SU01").Do("CREATE", nil, nil), e.Start("SU01").Do("CREATE", nil, nil)
	rollen, reset := open(e, e.User, "ziel").Do("ROLES", nil, nil), open(e, e.User, "ziel").Do("RESET", nil, nil)
	sperren := open(e, e.User, "ziel")
	revoke := func(obj, act string) {
		exec(e, `DELETE FROM role_perm rp USING perm_object o, perm_activity a
			WHERE o.id = rp.object_id AND a.id = rp.activity_id AND o.obj_type = $1 AND a.activity = $2`, obj, act)
	}
	revoke("role", "change")
	mitRolle.Do("SAVE", neu, tables{"roles": {{"X", "A"}}}).WantError("role, change", "Anlegen mit Rolle")
	rollen.Do("SAVE", nil, tables{"roles": {{"X", "A"}}}).WantError("role, change", "Rollen")
	revoke("user", "change")
	reset.Do("SAVE", neu, nil).WantError("user, change", "Passwort")
	revoke("user", "lock")
	sperren.Do("LOCK", nil, nil).WantError("user, lock", "Sperren")
	revoke("user", "create")
	ohneRolle.Do("SAVE", neu, nil).WantError("user, create", "Anlegen")
	revoke("user", "display")
	sperren.Do("ENTER", nil, nil).WantError("user, display", "Anzeigen")
	want(t, "Benutzer", e.Scalar(`SELECT count(*) FROM user_account`), "2")
	want(t, "Stand", e.Scalar(`SELECT status || password_hash FROM user_account WHERE id = $1`, ziel), "activex")
}

// Künftige Zuordnungen und mitgelieferte Beschreibungen sind übersetzbar,
// Namen und eigene Beschreibungen des Mandanten nicht.
func TestRollenanzeige(t *testing.T) {
	e := fullEnv(t)
	ziel := e.AddUser("ziel")
	addRole(e, "A")
	exec(e, `INSERT INTO role (tenant_id, name, description) VALUES ($1,'VIEWER','Demo: Nur Listen anzeigen')`, e.Tenant)
	exec(e, `INSERT INTO role_assignment (tenant_id, user_id, role_id, valid_from)
		SELECT tenant_id, $1, id, CASE name WHEN 'A' THEN '2099-02-01 12:00'::timestamptz ELSE now() END FROM role WHERE name IN ('A','VIEWER')`, ziel)
	d := e.Start("SU01").Do("SEARCH", fields{"query": "ziel"}, nil).WantOK("suchen")
	want(t, "Rollen", d.Table("users").Rows[0][2], "A (ab 01.02.2099), VIEWER")
	d.Pick("users", 0).WantOK("öffnen")
	rows := d.Table("roles").Rows
	want(t, "eigene Beschreibung", rows[0][1], "Text")
	want(t, "mitgelieferte Beschreibung", rows[1][1], "Demo: Nur Listen anzeigen")
}
