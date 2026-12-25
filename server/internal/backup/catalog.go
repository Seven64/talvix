// Package backup sichert die ganze Datenbank mandantenübergreifend in eine Datei
// und stellt sie in einer leeren Datenbank wieder her. Tabellen und Sequenzen
// kommen aus dem Katalog: Neue Migrationen brauchen hier keine Änderung.
package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/audit"
)

// gooseTable füllt beim Restore die Migration selbst; gesichert wird nur ihr Stand.
const gooseTable = "goose_db_version"

// sessionSettings legt die Textdarstellung der Werte fest. Ohne sie hinge die
// Prüfsumme einer Tabelle von den Einstellungen des Servers ab.
const sessionSettings = `SET LOCAL TimeZone = 'UTC'; SET LOCAL DateStyle = 'ISO, YMD'; SET LOCAL IntervalStyle = 'postgres';
	SET LOCAL extra_float_digits = 1; SET LOCAL bytea_output = 'hex'; SET LOCAL client_encoding = 'UTF8';
	SET LOCAL statement_timeout = 0; SET LOCAL idle_in_transaction_session_timeout = 0; SET LOCAL row_security = off`

// notExtension blendet Objekte aus, die zu einer Erweiterung gehören.
const notExtension = `NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid AND d.deptype = 'e')`

type Column struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type Table struct {
	Name    string   `json:"name"`
	File    string   `json:"file"`
	Columns []Column `json:"columns"` // ohne generierte Spalten, die rechnet die Datenbank
	Rows    int64    `json:"rows"`
	Bytes   int64    `json:"bytes"`
	SHA256  string   `json:"sha256"`

	orderBy string
}

type Sequence struct {
	Name      string `json:"name"`
	LastValue int64  `json:"last_value"`
	IsCalled  bool   `json:"is_called"`
}

// AuditState ist das Ergebnis der Kettenprüfung eines Mandanten. Eine schon in
// der Quelle unterbrochene Kette wird festgehalten, nicht verschwiegen.
type AuditState struct {
	Tenant   uuid.UUID `json:"tenant"`
	Checked  int64     `json:"checked"`
	BrokenID int64     `json:"broken_id,omitempty"`
}

func ident(name string) string { return pgx.Identifier{"public", name}.Sanitize() }

// loadTables liest alle Tabellen mit Spalten und einer Sortierung, die in jeder
// Datenbank dieselbe Reihenfolge ergibt (Texte deshalb nach Bytes, "C").
func loadTables(ctx context.Context, tx pgx.Tx) ([]Table, error) {
	rows, err := tx.Query(ctx, `
		SELECT c.relname,
		       array_agg(a.attname::text ORDER BY a.attnum),
		       array_agg(format_type(a.atttypid, a.atttypmod) ORDER BY a.attnum),
		       coalesce((SELECT string_agg(quote_ident(k.attname) || CASE WHEN k.attcollation <> 0 THEN ' COLLATE "C"' ELSE '' END, ', ' ORDER BY p.ord)
		          FROM pg_index i CROSS JOIN LATERAL unnest(i.indkey::int2[]) WITH ORDINALITY AS p(attnum, ord)
		          JOIN pg_attribute k ON k.attrelid = c.oid AND k.attnum = p.attnum
		          WHERE i.indrelid = c.oid AND i.indisprimary), '')
		FROM pg_class c JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped AND a.attgenerated = ''
		WHERE c.relkind = 'r' AND c.relnamespace = 'public'::regnamespace AND c.relname <> $1 AND `+notExtension+`
		GROUP BY c.oid, c.relname ORDER BY c.relname COLLATE "C"`, gooseTable)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Table, error) {
		var t Table
		var names, types []string
		if err := row.Scan(&t.Name, &names, &types, &t.orderBy); err != nil {
			return t, err
		}
		for i := range names {
			t.Columns = append(t.Columns, Column{names[i], types[i]})
		}
		if t.orderBy == "" { // kein Primärschlüssel
			t.orderBy = `t::text COLLATE "C"`
		}
		return t, nil
	})
}

func (t Table) columnList() string {
	names := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		names[i] = pgx.Identifier{c.Name}.Sanitize()
	}
	return strings.Join(names, ", ")
}

// sameColumns vergleicht den Aufbau ohne Spaltenreihenfolge.
func (t Table) sameColumns(o Table) bool {
	if len(t.Columns) != len(o.Columns) {
		return false
	}
	types := map[string]string{}
	for _, c := range t.Columns {
		types[c.Name] = c.Type
	}
	for _, c := range o.Columns {
		if types[c.Name] != c.Type {
			return false
		}
	}
	return true
}

// copyOut schreibt die Tabelle im COPY-Textformat nach w und liefert Zeilen,
// Bytes und Prüfsumme dieses Texts.
func (t Table) copyOut(ctx context.Context, tx pgx.Tx, w io.Writer) (rows, size int64, sum string, err error) {
	h := sha256.New()
	n := &counter{}
	tag, err := tx.Conn().PgConn().CopyTo(ctx, io.MultiWriter(w, h, n),
		fmt.Sprintf(`COPY (SELECT %s FROM ONLY %s t ORDER BY %s) TO STDOUT`, t.columnList(), ident(t.Name), t.orderBy))
	if err != nil {
		return 0, 0, "", fmt.Errorf("tabelle %s lesen: %w", t.Name, err)
	}
	return tag.RowsAffected(), n.n, hex.EncodeToString(h.Sum(nil)), nil
}

type counter struct{ n int64 }

func (c *counter) Write(p []byte) (int, error) { c.n += int64(len(p)); return len(p), nil }

func loadSequences(ctx context.Context, tx pgx.Tx) ([]Sequence, error) {
	rows, err := tx.Query(ctx, `SELECT c.relname FROM pg_class c
		WHERE c.relkind = 'S' AND c.relnamespace = 'public'::regnamespace AND c.relname <> $1 AND `+notExtension+`
		ORDER BY c.relname COLLATE "C"`, gooseTable+"_id_seq")
	if err != nil {
		return nil, err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	out := make([]Sequence, len(names))
	for i, name := range names {
		out[i].Name = name
		if err := tx.QueryRow(ctx, `SELECT last_value, is_called FROM `+ident(name)).Scan(&out[i].LastValue, &out[i].IsCalled); err != nil {
			return nil, fmt.Errorf("sequenz %s: %w", name, err)
		}
	}
	return out, nil
}

// appliedMigrations liefert die eingespielten Versionen aufsteigend, ohne die
// Startzeile 0 von goose.
func appliedMigrations(ctx context.Context, tx pgx.Tx) ([]int64, error) {
	rows, err := tx.Query(ctx, `SELECT DISTINCT version_id FROM `+ident(gooseTable)+` WHERE is_applied AND version_id > 0 ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

func verifyAudit(ctx context.Context, tx pgx.Tx) ([]AuditState, error) {
	rows, err := tx.Query(ctx, `SELECT id FROM public.tenant ORDER BY id`)
	if err != nil {
		return nil, err
	}
	tenants, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, err
	}
	out := make([]AuditState, len(tenants))
	for i, id := range tenants {
		res, err := audit.Verify(ctx, tx, id)
		if err != nil {
			return nil, fmt.Errorf("audit-kette %s: %w", id, err)
		}
		out[i] = AuditState{Tenant: id, Checked: res.Checked, BrokenID: res.BrokenID}
	}
	return out, nil
}
