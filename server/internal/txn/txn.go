// Package txn ist die Laufzeit der Transaktionen: Registry der Aktionscodes,
// Maskenfluss und Wertehilfen. Fachmodule (internal/modules/*) implementieren
// Program und melden sich in Register an. Anleitung: docs/TRANSACTIONS.md.
package txn

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/audit"
	"github.com/talvix/server/internal/authz"
	"github.com/talvix/server/internal/db"
	"github.com/talvix/server/internal/lock"
)

const (
	maxRows     = 500
	maxFieldLen = 4000 // ohne Angabe am Feld
	maxHelpRows = 100
	maxDecimals = 6 // ohne Angabe am Feld; die genaue Prüfung macht das Programm
)

// Ctx begleitet einen Dialogschritt. Tx ist die Mandanten-Transaktion des
// Schritts: Sie wird bei Erfolg bestätigt, bei jedem Fehler zurückgerollt.
type Ctx struct {
	context.Context
	Tx       pgx.Tx
	TenantID uuid.UUID
	UserID   uuid.UUID
	Code     string

	newLocks    []LockKey
	releaseLock bool
}

// LockKey bezeichnet eine Objektsperre.
type LockKey struct{ Type, Key string }

// RowNo ist der Schlüssel der Zeilennummer in Input.Rows.
const RowNo = "#"

// Input ist eine geprüfte Eingabe. Fields enthält alle Felder der Maske; bei
// schreibgeschützten Feldern steht der Wert des Servers, nicht der des Clients.
// Rows enthält editierbare Tabellen ohne Leerzeilen; Row[RowNo] ist die Nummer
// der Zeile in der Maske (ab 1). Werte schreibgeschützter Spalten kommen vom
// Client und dürfen nur zur Anzeige dienen.
type Input struct {
	OK        string
	Fields    map[string]string
	Rows      map[string][]map[string]string
	PickTable string
	PickRow   map[string]string // Zeile laut Server
}

// Get liefert einen Feldwert ohne Leerraum am Rand.
func (in Input) Get(name string) string { return strings.TrimSpace(in.Fields[name]) }

// Program ist eine laufende Transaktion. Eine Instanz gehört genau einem Tab.
// Der eigene Zustand darf erst geändert werden, wenn kein Fehler mehr folgt.
type Program interface {
	Start(c *Ctx) (*Screen, error)
	Input(c *Ctx, in Input) (*Screen, error)
}

type HelpFunc func(c *Ctx, query string) ([]Option, error)

type Registry struct {
	programs map[string]func() Program
	helps    map[string]HelpFunc
}

func NewRegistry() *Registry {
	return &Registry{programs: map[string]func() Program{}, helps: map[string]HelpFunc{}}
}

func (r *Registry) Program(code string, factory func() Program) {
	if _, dup := r.programs[code]; dup {
		panic("txn: Aktionscode doppelt: " + code)
	}
	r.programs[code] = factory
}

func (r *Registry) Help(name string, fn HelpFunc) {
	if _, dup := r.helps[name]; dup {
		panic("txn: Wertehilfe doppelt: " + name)
	}
	r.helps[name] = fn
}

// Codes liefert alle Aktionscodes sortiert.
func (r *Registry) Codes() []string { return slices.Sorted(maps.Keys(r.programs)) }

func (r *Registry) Has(code string) bool { return r.programs[code] != nil }

// Check prüft eine Berechtigung; fehlt sie, entsteht ein Bedienfehler.
func (c *Ctx) Check(objType, objName, activity string) error {
	err := authz.Check(c, c.Tx, c.TenantID, c.UserID, objType, objName, activity)
	if errors.Is(err, authz.ErrForbidden) {
		return Errorf("Keine Berechtigung (%s, %s)", objType, activity)
	}
	return err
}

// Allowed meldet, ob der Benutzer eine Transaktion ausführen darf, ohne daraus einen Fehler zu machen.
func (c *Ctx) Allowed(code string) (bool, error) {
	err := authz.Check(c, c.Tx, c.TenantID, c.UserID, "transaction", code, "execute")
	if errors.Is(err, authz.ErrForbidden) {
		return false, nil
	}
	return err == nil, err
}

// Audit schreibt in das unveränderliche Protokoll. Keine Passwörter übergeben.
func (c *Ctx) Audit(action, objType, objID string, oldValue, newValue any) error {
	return audit.Append(c, c.Tx, audit.Entry{TenantID: c.TenantID, Actor: c.UserID.String(),
		Action: action, ObjType: objType, ObjID: objID, OldValue: oldValue, NewValue: newValue})
}

// NextNumber zieht die nächste Nummer eines Nummernkreises. Die Zeile bleibt bis
// zum Ende des Schritts gesperrt; ein Abbruch gibt die Nummer zurück (lückenlos).
func (c *Ctx) NextNumber(object string, first int64) (string, error) {
	var n int64
	err := c.Tx.QueryRow(c, `
		INSERT INTO number_range (tenant_id, obj_name, current_nr) VALUES ($1,$2,$3)
		ON CONFLICT (tenant_id, obj_name) DO UPDATE SET current_nr = number_range.current_nr + 1
		RETURNING current_nr`, c.TenantID, object, first).Scan(&n)
	return fmt.Sprint(n), err
}

// Lock sperrt ein Objekt bis zum Ende der Transaktion oder bis ReleaseLocks.
// Die Sperre gehört dem Benutzer, nicht dem Tab: Änderungen brauchen zusätzlich
// die Prüfung der Spalte version.
func (c *Ctx) Lock(objType, key string) error {
	if _, err := lock.SweepStale(c, c.Tx, c.TenantID, LockStaleAfter); err != nil {
		return err
	}
	err := lock.Enqueue(c, c.Tx, c.TenantID, objType, key, LockOwner(c.UserID))
	if errors.Is(err, lock.ErrLocked) {
		return Errorf("%s wird gerade von einem anderen Benutzer bearbeitet", key)
	}
	if err != nil {
		return err
	}
	c.newLocks = append(c.newLocks, LockKey{objType, key})
	return nil
}

// ReleaseLocks gibt nach erfolgreichem Schritt alle vorher gehaltenen Sperren frei.
func (c *Ctx) ReleaseLocks() { c.releaseLock = true }

// Locks verwaltet gehaltene Sperren (Lebenszeichen, Zählung je Benutzer).
type Locks interface {
	Adopt(k LockKey)
	Release(ctx context.Context, k LockKey)
}

// Run ist eine offene Transaktion samt zuletzt gesendeter Maske.
type Run struct {
	reg      *Registry
	pool     *db.Pool
	locks    Locks
	prog     Program
	last     *Screen
	held     []LockKey
	tenantID uuid.UUID
	userID   uuid.UUID
	code     string
}

// Start prüft die Berechtigung und startet die Transaktion.
func (r *Registry) Start(ctx context.Context, pool *db.Pool, locks Locks, tenantID, userID uuid.UUID, code string) (*Run, error) {
	factory := r.programs[code]
	if factory == nil {
		return nil, fmt.Errorf("txn: unbekannter Aktionscode %q", code)
	}
	run := &Run{reg: r, pool: pool, locks: locks, prog: factory(), tenantID: tenantID, userID: userID, code: code}
	s, err := run.step(ctx, run.prog.Start)
	if err != nil {
		return nil, err
	}
	run.last = s
	return run, nil
}

func (r *Run) Screen() *Screen { return r.last }

// step führt einen Dialogschritt in einer Datenbanktransaktion aus. Die
// Berechtigung wird jedes Mal geprüft, damit ein Entzug sofort wirkt.
func (r *Run) step(ctx context.Context, fn func(*Ctx) (*Screen, error)) (*Screen, error) {
	c := &Ctx{Context: ctx, TenantID: r.tenantID, UserID: r.userID, Code: r.code}
	var s *Screen
	err := r.pool.WithTenant(ctx, r.tenantID, func(tx pgx.Tx) error {
		c.Tx = tx
		if err := authz.Check(ctx, tx, r.tenantID, r.userID, "transaction", r.code, "execute"); err != nil {
			return err
		}
		var err error
		if s, err = fn(c); err == nil && s == nil {
			err = fmt.Errorf("txn %s: Programm lieferte keine Maske", r.code)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	for _, k := range c.newLocks {
		r.locks.Adopt(k)
	}
	if c.releaseLock {
		for _, k := range r.held {
			r.locks.Release(ctx, k)
		}
		r.held = nil
	}
	r.held = append(r.held, c.newLocks...)
	return s, nil
}

// End gibt alle Sperren der Transaktion frei.
func (r *Run) End(ctx context.Context) {
	for _, k := range r.held {
		r.locks.Release(ctx, k)
	}
	r.held = nil
}

// RawInput ist die ungeprüfte Eingabe des Clients.
type RawInput struct {
	OK     string
	Fields map[string]string
	Tables map[string][][]string // je Tabelle Zeilen in Spaltenreihenfolge
	Pick   *Pick
}

type Pick struct {
	Table string `json:"table"`
	Row   int    `json:"row"`
}

// Input verarbeitet eine Maskenaktion. closed = true: Transaktion verlassen.
func (r *Run) Input(ctx context.Context, raw RawInput) (s *Screen, closed bool, err error) {
	ok := strings.ToUpper(strings.TrimSpace(raw.OK))
	switch ok {
	case "":
		ok = OKEnter
	case "F3":
		ok = OKBack
	case "/N", "/NEX", "/EXIT", "EXIT", "CANCEL", "F12":
		return nil, true, nil
	}
	if ok == OKBack && !r.last.HasBack {
		return nil, true, nil
	}
	in, err := r.check(ok, raw)
	if err == nil {
		s, err = r.step(ctx, func(c *Ctx) (*Screen, error) { return r.prog.Input(c, in) })
	}
	var ue *UserError
	if errors.As(err, &ue) {
		s = r.echo(raw, ue)
		r.last = s
		return s, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	r.last = s
	return s, false, nil
}

// validValue prüft einen Eingabewert gegen Typ und Länge des Feldes: Zahlenfelder
// nehmen nur Zahlen an, auch wenn ein fremder Client etwas anderes schickt.
func validValue(label, v, typ string, maxLen, decimals int) error {
	if err := validText(label, v, maxLen); err != nil {
		return err
	}
	switch v = strings.TrimSpace(v); typ {
	case Numc:
		if strings.ContainsFunc(v, func(r rune) bool { return r < '0' || r > '9' }) {
			return Errorf("%s: nur Ziffern erlaubt", Label(label))
		}
	case Dec:
		if decimals == 0 {
			decimals = maxDecimals
		}
		_, err := ParseDecimal(label, v, decimals)
		return err
	}
	return nil
}

func validText(label, v string, maxLen int) error {
	if maxLen <= 0 {
		maxLen = maxFieldLen
	}
	if !utf8.ValidString(v) || strings.ContainsRune(v, 0) {
		return Errorf("%s enthält ungültige Zeichen", Label(label))
	}
	if utf8.RuneCountInString(v) > maxLen {
		return Errorf("%s: höchstens %d Zeichen", Label(label), maxLen)
	}
	return nil
}

func (r *Run) check(ok string, raw RawInput) (Input, error) {
	in := Input{OK: ok, Fields: map[string]string{}, Rows: map[string][]map[string]string{}}
	if !r.last.offers(ok) {
		return in, Errorf("Funktion %s ist in dieser Maske nicht verfügbar", ok)
	}
	// Zurück und Zeilenauswahl speichern nichts: Ungültige Eingaben zählen dort
	// als leer, statt den Weg aus der Maske zu versperren.
	lenient := ok == OKBack || ok == OKPick
	for _, f := range r.last.Fields {
		v, sent := raw.Fields[f.Name]
		if f.ReadOnly || !sent {
			v = f.Value
		}
		if err := validValue(f.Label, v, f.Type, f.Length, f.Decimals); err != nil && !f.ReadOnly {
			if !lenient {
				return in, FieldErrorf(f.Name, "%s", err)
			}
			v = ""
		}
		in.Fields[f.Name] = v
	}
	for _, t := range r.last.Tables {
		if !t.Editable {
			continue
		}
		rows, sent := raw.Tables[t.Name]
		if !sent {
			rows = t.Rows
		}
		if lenient {
			rows = t.Rows
		}
		if len(rows) > maxRows {
			return in, Errorf("%s: höchstens %d Zeilen", Label(t.Title), maxRows)
		}
		rows = t.restoreMarks(rows)
		out := make([]map[string]string, 0, len(rows))
		for n, row := range rows {
			m, empty := map[string]string{RowNo: strconv.Itoa(n + 1)}, true
			for i, col := range t.Columns {
				v := ""
				if i < len(row) {
					v = strings.TrimSpace(row[i])
				}
				typ := col.Type
				if !col.Editable {
					if t.hasCell(i, v) { // unverändert vom Server, auch mit Marke
						m[col.Field] = v
						continue
					}
					typ = Char // nur Anzeige
				}
				if err := validValue(T("Zeile %d, %s", n+1, Label(col.Header)), v, typ, col.Length, col.Decimals); err != nil {
					return in, err
				}
				if v != "" && col.Editable {
					empty = false
				}
				m[col.Field] = v
			}
			if !empty { // komplett leere Zeilen zählen nicht
				out = append(out, m)
			}
		}
		in.Rows[t.Name] = out
	}
	if ok == OKPick {
		if raw.Pick == nil {
			return in, Errorf("Keine Zeile gewählt")
		}
		for _, t := range r.last.Tables {
			if t.Name != raw.Pick.Table || !t.Pickable || raw.Pick.Row < 0 || raw.Pick.Row >= len(t.Rows) {
				continue
			}
			in.PickTable, in.PickRow = t.Name, map[string]string{}
			for i, col := range t.Columns {
				in.PickRow[col.Field] = t.Rows[raw.Pick.Row][i]
			}
			return in, nil
		}
		return in, Errorf("Zeile nicht gefunden")
	}
	return in, nil
}

// echo wiederholt die letzte Maske mit den Eingaben und der Fehlermeldung.
func (r *Run) echo(raw RawInput, ue *UserError) *Screen {
	s := *r.last
	s.Fields = append([]Field{}, r.last.Fields...)
	for i, f := range s.Fields {
		if v, sent := raw.Fields[f.Name]; sent && !f.ReadOnly && validText("", v, max(f.Length, maxFieldLen)) == nil {
			s.Fields[i].Value = v
		}
		if f.Secret {
			s.Fields[i].Value = ""
		}
	}
	s.Tables = append([]Table{}, r.last.Tables...)
	for i, t := range s.Tables {
		rows, sent := raw.Tables[t.Name]
		if !t.Editable || !sent || len(rows) > maxRows {
			continue
		}
		rows = t.restoreMarks(rows)
		s.Tables[i].Rows = make([][]string, len(rows))
		for n, row := range rows {
			full := make([]string, len(t.Columns))
			copy(full, row)
			s.Tables[i].Rows[n] = full
		}
	}
	s.Messages = []Message{{Type: "E", Text: ue.Text, Field: ue.Field}}
	return &s
}

// Help liefert die Werte einer Wertehilfe. Erlaubt sind nur Hilfen, die die
// aktuelle Maske an einem Eingabefeld anbietet.
func (r *Run) Help(ctx context.Context, name, query string) ([]Option, error) {
	fn := r.reg.helps[name]
	if fn == nil || !r.last.usesHelp(name) {
		return nil, Errorf("Wertehilfe nicht verfügbar")
	}
	if err := validText("Suche", query, 100); err != nil {
		return nil, err
	}
	var out []Option
	_, err := r.step(ctx, func(c *Ctx) (*Screen, error) {
		var err error
		out, err = fn(c, strings.TrimSpace(query))
		return r.last, err
	})
	if out == nil {
		out = []Option{}
	}
	return out, err
}

// QueryOptions liest Wert/Text-Paare. Die Abfrage erhält den Suchbegriff als $1
// (LIKE-Muster, Sonderzeichen maskiert) und die Obergrenze als $2.
func (c *Ctx) QueryOptions(sql, query string) ([]Option, error) {
	pattern := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(query) + "%"
	rows, err := c.Tx.Query(c, sql, pattern, maxHelpRows)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (o Option, err error) {
		err = row.Scan(&o.Value, &o.Text)
		return
	})
}
