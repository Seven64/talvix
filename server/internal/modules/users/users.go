// Package users enthält SU01: Benutzer suchen, anlegen, sperren, Rollen zuordnen
// und Passwörter zurücksetzen. Rechte und Audit-Aktionen entsprechen der
// REST-Schnittstelle (internal/api/admin*.go). Anwenderdoku: docs/transactions/benutzer.md.
package users

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/authn"
	"github.com/talvix/server/internal/authz"
	"github.com/talvix/server/internal/config"
	templates "github.com/talvix/server/internal/modules/roles"
	"github.com/talvix/server/internal/txn"
)

const (
	maxHits  = 200
	maxRoles = 500 // Obergrenze der Laufzeit für editierbare Tabellen

	okSearch = "SEARCH"
	okCreate = "CREATE"
	okRoles  = "ROLES"
	okLock   = "LOCK"
	okUnlock = "UNLOCK"
	okReset  = "RESET"

	yes = "X"
)

var (
	statusText = map[string]string{"active": txn.T("Aktiv"), "locked": txn.T("Gesperrt"), "deleted": txn.T("Gelöscht")}
	yesNo      = []txn.Option{{Value: "", Text: txn.T("Nein")}, {Value: yes, Text: txn.T("Ja")}}

	// Beschreibungen der mitgelieferten Rollen (bootstrap, server/scripts/seed-demo.sql).
	// Nur sie sind übersetzbar, alle anderen gehören dem Mandanten.
	systemRoles = map[string]string{
		"FULL_ACCESS": "Voller Zugriff (Bootstrap)",
		"CASE_WORKER": "Demo: Sachbearbeiter (Transaktionen + Listen lesen)",
		"VIEWER":      "Demo: Nur Listen anzeigen",
	}

	errChanged = txn.Errorf("Der Benutzer wurde inzwischen geändert. Bitte zurückgehen und den Benutzer erneut öffnen.")
)

// RoleText macht die Beschreibung einer mitgelieferten Rolle übersetzbar.
func RoleText(name, description string) string {
	if description != "" && (description == systemRoles[name] || description == templates.Description(name)) {
		return txn.Label(description)
	}
	return description
}

// Register meldet die Transaktionen des Moduls an.
func Register(r *txn.Registry, cfg config.Config) {
	minLen := cfg.PasswordMinLength
	if minLen <= 0 {
		minLen = 8
	}
	r.Program("SU01", func() txn.Program { return &su01{minLen: minLen, cost: cfg.BcryptCost} })
}

type mode int

const (
	modeList mode = iota
	modeCreate
	modeDetail
	modeRoles
	modePassword
)

type su01 struct {
	minLen, cost int

	mode     mode
	query    string
	user     user
	assigned map[string]uuid.UUID // Rollen, die die Rollenmaske als zugeordnet zeigt
}

type user struct {
	id                             uuid.UUID
	name, status                   string
	mfa                            bool
	lastLogin                      *time.Time
	createdAt, changedAt           time.Time // changedAt dient als Version (Mikrosekunden wie in der Datenbank)
	mayRoles, mayLock, mayPassword bool
}

type role struct {
	id                    uuid.UUID
	name, description     string
	assigned              bool
	validFrom, validUntil string
}

func (p *su01) Start(c *txn.Ctx) (*txn.Screen, error) {
	if err := c.Check("user", "*", "display"); err != nil {
		return nil, err
	}
	return p.list(c, "")
}

func (p *su01) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if err := c.Check("user", "*", "display"); err != nil {
		return nil, err
	}
	switch p.mode {
	case modeCreate:
		switch in.OK {
		case txn.OKBack:
			return p.list(c, p.query)
		case txn.OKSave:
			return p.create(c, in)
		}
		return p.createScreen(c, in)
	case modeDetail:
		switch in.OK {
		case txn.OKBack:
			c.ReleaseLocks()
			return p.list(c, p.query)
		case okRoles:
			return p.openRoles(c)
		case okReset:
			return p.openPassword(c)
		case okLock, okUnlock:
			return p.setLocked(c, in.OK == okLock)
		}
		return p.detail(c, p.user.id)
	case modeRoles, modePassword:
		switch {
		case in.OK == txn.OKBack:
			c.ReleaseLocks()
			return p.detail(c, p.user.id)
		case in.OK == txn.OKSave && p.mode == modeRoles:
			return p.saveRoles(c, in)
		case in.OK == txn.OKSave:
			return p.savePassword(c, in)
		case p.mode == modeRoles:
			return p.checkRoles(c, in)
		}
		return p.passwordScreen().Msg("I", "Zum Speichern beide Felder ausfüllen und „Sichern“ wählen"), nil
	}
	switch in.OK {
	case okCreate:
		return p.createScreen(c, txn.Input{})
	case txn.OKPick:
		var id uuid.UUID
		if err := c.Tx.QueryRow(c, `SELECT id FROM user_account WHERE tenant_id = $1 AND username = $2`,
			c.TenantID, in.PickRow["username"]).Scan(&id); err != nil {
			return nil, err
		}
		return p.detail(c, id)
	}
	return p.list(c, in.Get("query"))
}

// can fragt ein Recht ab, ohne dass sein Fehlen ein Fehler ist.
func can(c *txn.Ctx, objType, activity string) (bool, error) {
	err := authz.Check(c, c.Tx, c.TenantID, c.UserID, objType, "*", activity)
	if errors.Is(err, authz.ErrForbidden) {
		return false, nil
	}
	return err == nil, err
}

func formatTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Local().Format("02.01.2006 15:04")
}

func yesText(b bool) string {
	if b {
		return txn.T("Ja")
	}
	return txn.T("Nein")
}

// ---------- Liste ----------

func (p *su01) list(c *txn.Ctx, query string) (*txn.Screen, error) {
	mayCreate, err := can(c, "user", "create")
	if err != nil {
		return nil, err
	}
	pattern := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(query) + "%"
	rows, err := c.Tx.Query(c, `
		SELECT u.username, u.status, u.last_login_at, coalesce(u.mfa_secret, '') <> '',
		       coalesce(a.names, '{}'), coalesce(a.starts, '{}')
		FROM user_account u LEFT JOIN LATERAL (
			SELECT array_agg(r.name ORDER BY r.name) AS names,
			       array_agg(CASE WHEN ra.valid_from > now() THEN to_char(ra.valid_from, 'DD.MM.YYYY') ELSE '' END ORDER BY r.name) AS starts
			FROM role_assignment ra JOIN role r ON r.id = ra.role_id AND r.tenant_id = ra.tenant_id
			WHERE ra.tenant_id = u.tenant_id AND ra.user_id = u.id AND (ra.valid_to IS NULL OR ra.valid_to > now())
		) a ON true WHERE u.tenant_id = $1 AND u.username ILIKE $2
		ORDER BY u.username LIMIT $3`, c.TenantID, pattern, maxHits+1)
	if err != nil {
		return nil, err
	}
	hits, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) ([]string, error) {
		var name, status string
		var roles, starts []string // starts: Beginn künftiger Zuordnungen, sonst leer
		var last *time.Time
		var mfa bool
		err := row.Scan(&name, &status, &last, &mfa, &roles, &starts)
		for i, from := range starts {
			if from != "" {
				roles[i] = txn.T("%s (ab %s)", roles[i], from)
			}
		}
		return []string{name, statusText[status], strings.Join(roles, ", "), formatTime(last), yesText(mfa)}, err
	})
	if err != nil {
		return nil, err
	}
	s := txn.NewScreen("SU01.1", "Benutzer pflegen").Add(
		txn.Field{Name: "query", Label: "Benutzername", Type: txn.Char, Length: 64, Value: query})
	if len(hits) > maxHits {
		hits = hits[:maxHits]
		s.Msg("W", "Es werden nur die ersten %d Benutzer angezeigt. Bitte die Suche eingrenzen.", maxHits)
	} else if len(hits) == 0 {
		s.Msg("I", "Keine Benutzer gefunden")
	}
	s.AddTable(txn.Table{Name: "users", Title: "Benutzer", Pickable: true, Rows: hits, Columns: []txn.Column{
		{Field: "username", Header: "Benutzername", Type: txn.Char, Sortable: true},
		{Field: "status", Header: "Status", Type: txn.Char, Sortable: true},
		{Field: "roles", Header: "Rollen", Type: txn.Char},
		{Field: "last_login", Header: "Letzte Anmeldung", Type: txn.Char},
		{Field: "mfa", Header: "2FA", Type: txn.Char},
	}}).Fn(okSearch, "Suchen", "🔍", "")
	if mayCreate {
		s.Fn(okCreate, "Anlegen", "➕", "")
	}
	p.mode, p.query = modeList, query
	return s, nil
}

// ---------- Rollen lesen und prüfen ----------

// roles liefert die Rollen des Mandanten, zugeordnete zuerst. Abgelaufene
// Zuordnungen gelten als nicht vorhanden, künftige als vorhanden.
func roles(c *txn.Ctx, userID uuid.UUID, onlyAssigned bool) ([]role, error) {
	rows, err := c.Tx.Query(c, `
		SELECT r.id, r.name, coalesce(r.description, ''), ra.id IS NOT NULL,
		       coalesce(to_char(ra.valid_from, 'DD.MM.YYYY'), ''), coalesce(to_char(ra.valid_to, 'DD.MM.YYYY'), '')
		FROM role r LEFT JOIN role_assignment ra ON ra.tenant_id = r.tenant_id AND ra.role_id = r.id
			AND ra.user_id = $2 AND (ra.valid_to IS NULL OR ra.valid_to > now())
		WHERE r.tenant_id = $1 AND (ra.id IS NOT NULL OR NOT $3)
		ORDER BY ra.id IS NULL, r.name LIMIT $4`, c.TenantID, userID, onlyAssigned, maxRoles+1)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (r role, err error) {
		err = row.Scan(&r.id, &r.name, &r.description, &r.assigned, &r.validFrom, &r.validUntil)
		r.description = RoleText(r.name, r.description)
		return
	})
}

// addRoleTable ergänzt die Auswahltabelle; marked sagt, welche Rollen „Ja" tragen.
func addRoleTable(s *txn.Screen, list []role, validity bool, marked func(role) bool) {
	if len(list) > maxRoles {
		list = list[:maxRoles]
		s.Msg("W", "Es werden nur die ersten %d Rollen angezeigt.", maxRoles)
	}
	rows := make([][]string, 0, len(list))
	for _, r := range list {
		sel := ""
		if marked(r) {
			sel = yes
		}
		rows = append(rows, []string{sel, r.name, r.description, r.validFrom, r.validUntil})
	}
	cols := []txn.Column{
		{Field: "assigned", Header: "Zugeordnet", Type: txn.Select, Options: yesNo, Editable: true},
		{Field: "name", Header: "Rolle", Type: txn.Char},
		{Field: "description", Header: "Beschreibung", Type: txn.Char},
		{Field: "valid_from", Header: "Gültig ab", Type: txn.Char},
		{Field: "valid_to", Header: "Gültig bis", Type: txn.Char},
	}
	if !validity {
		cols = cols[:3]
		for i := range rows {
			rows[i] = rows[i][:3]
		}
	}
	s.AddTable(txn.Table{Name: "roles", Title: "Rollen", Editable: true, FixedRows: true, Rows: rows, Columns: cols})
}

// selection liest die mit „Ja" markierten Rollen. Die Namen stammen vom Client,
// deshalb zählt nur, was im Mandanten wirklich existiert.
func selection(c *txn.Ctx, in txn.Input) ([]string, map[string]uuid.UUID, error) {
	var names []string
	for _, row := range in.Rows["roles"] {
		if row["assigned"] != yes {
			return nil, nil, txn.Errorf("Zugeordnet: bitte „Ja“ oder leer wählen")
		}
		if row["name"] == "" {
			return nil, nil, txn.Errorf("Neue Zeilen sind nicht möglich: bitte nur vorhandene Rollen markieren")
		}
		if !slices.Contains(names, row["name"]) {
			names = append(names, row["name"])
		}
	}
	ids := map[string]uuid.UUID{}
	for _, name := range names {
		var id uuid.UUID
		err := c.Tx.QueryRow(c, `SELECT id FROM role WHERE tenant_id = $1 AND name = $2`, c.TenantID, name).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, txn.Errorf("Rolle %s ist nicht vorhanden", name)
		}
		if err != nil {
			return nil, nil, err
		}
		ids[name] = id
	}
	return names, ids, nil
}

// assign ordnet eine Rolle zu; eine abgelaufene Zuordnung wird erneuert.
func assign(c *txn.Ctx, userID, roleID uuid.UUID) (bool, error) {
	tag, err := c.Tx.Exec(c, `
		INSERT INTO role_assignment (tenant_id, user_id, role_id) VALUES ($1,$2,$3)
		ON CONFLICT (tenant_id, user_id, role_id) DO UPDATE SET valid_from = now(), valid_to = NULL
		WHERE role_assignment.valid_to <= now()`, c.TenantID, userID, roleID)
	return tag.RowsAffected() > 0, err
}

// ---------- Passwort ----------

// passwordFields haben bewusst keine Length: Der Client würde längere Eingaben
// sonst stillschweigend abschneiden.
func passwordFields() []txn.Field {
	return []txn.Field{
		{Name: "password", Label: "Passwort", Type: txn.Char, Required: true, Secret: true},
		{Name: "password_repeat", Label: "Passwort wiederholen", Type: txn.Char, Required: true, Secret: true},
	}
}

// hashPassword prüft die beiden Eingaben und liefert den Hash. Leerzeichen am
// Rand gehören zum Passwort, deshalb nicht in.Get.
func (p *su01) hashPassword(in txn.Input) (string, error) {
	pw := in.Fields["password"]
	switch {
	case pw == "":
		return "", txn.FieldErrorf("password", "Passwort ist Pflicht")
	case utf8.RuneCountInString(pw) < p.minLen:
		return "", txn.FieldErrorf("password", "Passwort: mindestens %d Zeichen", p.minLen)
	case len(pw) > authn.MaxPasswordBytes:
		return "", txn.FieldErrorf("password", "Passwort ist zu lang: höchstens %d Byte (Umlaute und Sonderzeichen zählen mehrfach)", authn.MaxPasswordBytes)
	case pw != in.Fields["password_repeat"]:
		return "", txn.FieldErrorf("password_repeat", "Die Passwörter stimmen nicht überein")
	}
	return authn.HashPassword(pw, p.cost)
}

// ---------- Anlegen ----------

func (p *su01) createScreen(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if err := c.Check("user", "*", "create"); err != nil {
		return nil, err
	}
	mayRoles, err := can(c, "role", "change")
	if err != nil {
		return nil, err
	}
	s := txn.NewScreen("SU01.2", "Benutzer anlegen").WithBack().Add(
		txn.Field{Name: "username", Label: "Benutzername", Type: txn.Char, Length: 64, Required: true, Value: in.Get("username")}).
		Add(passwordFields()...).Fn(txn.OKSave, "Sichern", "💾", "recommended")
	if mayRoles {
		list, err := roles(c, uuid.Nil, false)
		if err != nil {
			return nil, err
		}
		names, _, err := selection(c, in)
		if err != nil {
			return nil, err
		}
		addRoleTable(s, list, false, func(r role) bool { return slices.Contains(names, r.name) })
	} else {
		s.Msg("I", "Ohne das Recht „Rollen ändern“ wird der Benutzer ohne Rollen angelegt")
	}
	p.mode = modeCreate
	return s, nil
}

func checkUsername(name string) error {
	if err := txn.Required("username", "Benutzername", name); err != nil {
		return err
	}
	if n := utf8.RuneCountInString(name); n < 3 || n > 64 {
		return txn.FieldErrorf("username", "Benutzername: 3 bis 64 Zeichen")
	}
	// IsGraphic schließt neben Steuerzeichen auch unsichtbare Formatzeichen aus.
	if strings.ContainsFunc(name, func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsGraphic(r) }) {
		return txn.FieldErrorf("username", "Benutzername: Leerzeichen und Steuerzeichen sind nicht erlaubt")
	}
	return nil
}

func (p *su01) create(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if err := c.Check("user", "*", "create"); err != nil {
		return nil, err
	}
	name := in.Get("username")
	if err := checkUsername(name); err != nil {
		return nil, err
	}
	names, ids, err := selection(c, in)
	if err != nil {
		return nil, err
	}
	if len(names) > 0 {
		if err := c.Check("role", "*", "change"); err != nil {
			return nil, err
		}
	}
	hash, err := p.hashPassword(in)
	if err != nil {
		return nil, err
	}
	var id uuid.UUID
	err = c.Tx.QueryRow(c, `INSERT INTO user_account (tenant_id, username, password_hash, created_by, changed_by)
		VALUES ($1,$2,$3,$4,$4) ON CONFLICT (tenant_id, username) DO NOTHING RETURNING id`,
		c.TenantID, name, hash, c.UserID.String()).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, txn.FieldErrorf("username", "Benutzer %s ist bereits vorhanden", name)
	}
	if err != nil {
		return nil, err
	}
	for _, n := range names {
		if _, err := assign(c, id, ids[n]); err != nil {
			return nil, err
		}
	}
	if err := c.Audit("create", "user", id.String(), nil, map[string]any{"username": name, "roles": names}); err != nil {
		return nil, err
	}
	s, err := p.detail(c, id)
	if err != nil {
		return nil, err
	}
	return s.Msg("S", "Benutzer %s wurde angelegt", name), nil
}

// ---------- Detail ----------

func load(c *txn.Ctx, id uuid.UUID) (u user, err error) {
	u.id = id
	err = c.Tx.QueryRow(c, `SELECT username, status, coalesce(mfa_secret, '') <> '', last_login_at, created_at, changed_at
		FROM user_account WHERE tenant_id = $1 AND id = $2`, c.TenantID, id).
		Scan(&u.name, &u.status, &u.mfa, &u.lastLogin, &u.createdAt, &u.changedAt)
	if err != nil {
		return u, err
	}
	if u.mayRoles, err = can(c, "role", "change"); err != nil {
		return u, err
	}
	if u.mayLock, err = can(c, "user", "lock"); err != nil {
		return u, err
	}
	u.mayPassword, err = can(c, "user", "change")
	return u, err
}

func (p *su01) detail(c *txn.Ctx, id uuid.UUID) (*txn.Screen, error) {
	u, err := load(c, id)
	if err != nil {
		return nil, err
	}
	list, err := roles(c, id, true)
	if err != nil {
		return nil, err
	}
	rows := make([][]string, 0, len(list))
	for _, r := range list {
		rows = append(rows, []string{r.name, r.description, r.validFrom, r.validUntil})
	}
	s := txn.NewScreen("SU01.3", txn.T("Benutzer %s", u.name)).WithBack().Add(
		txn.Field{Name: "username", Label: "Benutzername", Type: txn.Char, Value: u.name},
		txn.Field{Name: "status", Label: "Status", Type: txn.Char, Value: statusText[u.status]},
		txn.Field{Name: "last_login", Label: "Letzte Anmeldung", Type: txn.Char, Value: formatTime(u.lastLogin)},
		txn.Field{Name: "mfa", Label: "2FA", Type: txn.Char, Value: yesText(u.mfa)},
		txn.Field{Name: "created_at", Label: "Angelegt am", Type: txn.Char, Value: formatTime(&u.createdAt)},
		txn.Field{Name: "changed_at", Label: "Geändert am", Type: txn.Char, Value: formatTime(&u.changedAt)},
	).AddTable(txn.Table{Name: "roles", Title: "Zugeordnete Rollen", Rows: rows, Columns: []txn.Column{
		{Field: "name", Header: "Rolle", Type: txn.Char},
		{Field: "description", Header: "Beschreibung", Type: txn.Char},
		{Field: "valid_from", Header: "Gültig ab", Type: txn.Char},
		{Field: "valid_to", Header: "Gültig bis", Type: txn.Char},
	}}).ReadOnly()
	self := id == c.UserID
	if u.status == "deleted" {
		s.Msg("I", "Der Benutzer ist gelöscht und kann nicht geändert werden")
	} else {
		if u.mayRoles {
			s.Fn(okRoles, "Rollen ändern", "👥", "")
		}
		if u.mayLock && !self {
			if u.status == "locked" {
				s.Fn(okUnlock, "Entsperren", "🔓", "")
			} else {
				s.Fn(okLock, "Sperren", "🔒", "critical")
			}
		}
		if u.mayPassword && !self {
			s.Fn(okReset, "Passwort zurücksetzen", "🔑", "critical")
		}
		if self {
			s.Msg("I", "Eigener Benutzer: Sperren, Rollenentzug und Passwort zurücksetzen sind hier nicht möglich")
		}
	}
	p.mode, p.user = modeDetail, u
	return s, nil
}

// change schreibt den Benutzer fort. changed_at ersetzt die fehlende Spalte
// version; clock_timestamp statt now(), damit jeder Stand einen eigenen Wert hat.
func (p *su01) change(c *txn.Ctx, set string, args ...any) error {
	args = append([]any{c.TenantID, p.user.id, p.user.changedAt, c.UserID.String()}, args...)
	tag, err := c.Tx.Exec(c, `UPDATE user_account SET changed_at = clock_timestamp(), changed_by = $4`+set+`
		WHERE tenant_id = $1 AND id = $2 AND changed_at = $3 AND status <> 'deleted'`, args...)
	if err == nil && tag.RowsAffected() == 0 {
		return errChanged
	}
	return err
}

func (p *su01) endSessions(c *txn.Ctx) error {
	_, err := c.Tx.Exec(c, `DELETE FROM session WHERE user_id = $1 AND tenant_id = $2`, p.user.id, c.TenantID)
	return err
}

func (p *su01) setLocked(c *txn.Ctx, locked bool) (*txn.Screen, error) {
	if err := c.Check("user", "*", "lock"); err != nil {
		return nil, err
	}
	if p.user.id == c.UserID {
		return nil, txn.Errorf("Der eigene Benutzer kann nicht gesperrt werden")
	}
	if err := c.Lock("user", p.user.name); err != nil {
		return nil, err
	}
	action, status, text := "unlock", "active", txn.T("Benutzer %s wurde entsperrt", p.user.name)
	if locked {
		action, status, text = "lock", "locked", txn.T("Benutzer %s wurde gesperrt", p.user.name)
	}
	if err := p.change(c, `, status = $5`, status); err != nil {
		return nil, err
	}
	if locked {
		if err := p.endSessions(c); err != nil {
			return nil, err
		}
	}
	if err := c.Audit(action, "user", p.user.id.String(), map[string]any{"status": p.user.status}, map[string]any{"status": status}); err != nil {
		return nil, err
	}
	s, err := p.detail(c, p.user.id)
	if err != nil {
		return nil, err
	}
	return s.Msg("S", "%s", text), nil
}

// ---------- Rollen ändern ----------

// open sperrt den Benutzer für eine Änderungsmaske und liest den aktuellen Stand.
func (p *su01) open(c *txn.Ctx) (user, error) {
	if err := c.Lock("user", p.user.name); err != nil {
		return user{}, err
	}
	u, err := load(c, p.user.id)
	if err == nil && u.status == "deleted" {
		err = errChanged
	}
	return u, err
}

func (p *su01) openRoles(c *txn.Ctx) (*txn.Screen, error) {
	if err := c.Check("role", "*", "change"); err != nil {
		return nil, err
	}
	u, err := p.open(c)
	if err != nil {
		return nil, err
	}
	list, err := roles(c, u.id, false)
	if err != nil {
		return nil, err
	}
	s := rolesScreen(u.name, list, func(r role) bool { return r.assigned })
	assigned := map[string]uuid.UUID{}
	for _, r := range list[:min(len(list), maxRoles)] {
		if r.assigned {
			assigned[r.name] = r.id
		}
	}
	p.mode, p.user, p.assigned = modeRoles, u, assigned
	return s, nil
}

func rolesScreen(name string, list []role, marked func(role) bool) *txn.Screen {
	s := txn.NewScreen("SU01.4", txn.T("Rollen von %s", name)).WithBack().Fn(txn.OKSave, "Sichern", "💾", "recommended")
	addRoleTable(s, list, true, marked)
	return s
}

// checkRoles prüft die Auswahl, ohne zu speichern.
func (p *su01) checkRoles(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if err := c.Check("role", "*", "change"); err != nil {
		return nil, err
	}
	names, _, err := selection(c, in)
	if err != nil {
		return nil, err
	}
	list, err := roles(c, p.user.id, false)
	if err != nil {
		return nil, err
	}
	return rolesScreen(p.user.name, list, func(r role) bool { return slices.Contains(names, r.name) }), nil
}

func (p *su01) saveRoles(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if err := c.Check("role", "*", "change"); err != nil {
		return nil, err
	}
	names, ids, err := selection(c, in)
	if err != nil {
		return nil, err
	}
	// Verglichen wird mit der angezeigten Zuordnung: So entzieht das Sichern nie
	// eine Rolle, die der Bearbeiter nicht gesehen hat.
	var add, remove []string
	for _, n := range names {
		if _, has := p.assigned[n]; !has {
			add = append(add, n)
		}
	}
	for n := range p.assigned {
		if !slices.Contains(names, n) {
			remove = append(remove, n)
		}
	}
	slices.Sort(remove)
	if len(remove) > 0 && p.user.id == c.UserID {
		return nil, txn.Errorf("Eigene Rollen können nicht entzogen werden")
	}
	typ, text := "I", txn.T("Keine Änderung")
	if len(add)+len(remove) > 0 {
		typ, text = "S", txn.T("Rollen von %s wurden geändert", p.user.name)
		if err := p.change(c, ""); err != nil {
			return nil, err
		}
	}
	info := map[string]any{"username": p.user.name}
	for _, n := range add {
		done, err := assign(c, p.user.id, ids[n])
		if err == nil && done {
			err = c.Audit("assign_user", "role", ids[n].String(), nil, info)
		}
		if err != nil {
			return nil, err
		}
	}
	for _, n := range remove {
		tag, err := c.Tx.Exec(c, `DELETE FROM role_assignment WHERE tenant_id = $1 AND user_id = $2 AND role_id = $3`,
			c.TenantID, p.user.id, p.assigned[n])
		if err == nil && tag.RowsAffected() > 0 {
			err = c.Audit("unassign_user", "role", p.assigned[n].String(), info, nil)
		}
		if err != nil {
			return nil, err
		}
	}
	c.ReleaseLocks()
	s, err := p.detail(c, p.user.id)
	if err != nil {
		return nil, err
	}
	return s.Msg(typ, "%s", text), nil
}

// ---------- Passwort zurücksetzen ----------

func (p *su01) mayReset(c *txn.Ctx) error {
	if err := c.Check("user", "*", "change"); err != nil {
		return err
	}
	if p.user.id == c.UserID {
		return txn.Errorf("Das eigene Passwort kann hier nicht zurückgesetzt werden")
	}
	return nil
}

func (p *su01) openPassword(c *txn.Ctx) (*txn.Screen, error) {
	if err := p.mayReset(c); err != nil {
		return nil, err
	}
	u, err := p.open(c)
	if err != nil {
		return nil, err
	}
	p.mode, p.user = modePassword, u
	return p.passwordScreen(), nil
}

func (p *su01) passwordScreen() *txn.Screen {
	return txn.NewScreen("SU01.5", txn.T("Passwort zurücksetzen: %s", p.user.name)).WithBack().
		Add(passwordFields()...).Fn(txn.OKSave, "Sichern", "💾", "recommended")
}

func (p *su01) savePassword(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if err := p.mayReset(c); err != nil {
		return nil, err
	}
	hash, err := p.hashPassword(in)
	if err != nil {
		return nil, err
	}
	if err := p.change(c, `, password_hash = $5`, hash); err != nil {
		return nil, err
	}
	if err := p.endSessions(c); err != nil {
		return nil, err
	}
	if err := c.Audit("reset_password", "user", p.user.id.String(), nil, map[string]any{"username": p.user.name}); err != nil {
		return nil, err
	}
	c.ReleaseLocks()
	s, err := p.detail(c, p.user.id)
	if err != nil {
		return nil, err
	}
	return s.Msg("S", "Passwort von %s wurde zurückgesetzt, alle Sitzungen sind beendet", p.user.name), nil
}
