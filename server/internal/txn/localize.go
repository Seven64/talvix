package txn

import (
	"strings"

	"github.com/talvix/server/internal/i18n"
)

// T macht einen Maskentext übersetzbar, siehe Paket i18n. Bezeichnungen,
// Überschriften, Masken- und Funktionstexte sowie Msg und Errorf übersetzt die
// Laufzeit selbst; T braucht es für Feldwerte, Zellen, Auswahltexte und für
// zusammengesetzte Titel.
func T(format string, args ...any) string {
	return i18n.T(format, args...)
}

// Label verpackt eine Bezeichnung aus einer Variablen als Argument für T, Msg und Errorf.
func Label(key string) string { return i18n.Text(key) }

// Localize liefert eine Kopie der Maske in der Sprache. Werte, Zellen und
// Auswahltexte werden nur übersetzt, wo das Programm sie mit T markiert hat.
func (s *Screen) Localize(lang string) *Screen {
	v := *s
	v.Title = i18n.Label(lang, s.Title)
	v.Fields = append([]Field{}, s.Fields...)
	for i := range v.Fields {
		f := &v.Fields[i]
		f.Label, f.Value = i18n.Label(lang, f.Label), i18n.Resolve(lang, f.Value)
		f.Options = LocalizeOptions(lang, f.Options)
	}
	v.Tables = append([]Table{}, s.Tables...)
	for i := range v.Tables {
		t := &v.Tables[i]
		t.Title = i18n.Label(lang, t.Title)
		t.Columns = append([]Column{}, t.Columns...)
		for j := range t.Columns {
			c := &t.Columns[j]
			c.Header, c.Options = i18n.Label(lang, c.Header), LocalizeOptions(lang, c.Options)
		}
		rows := make([][]string, len(t.Rows))
		for n, row := range t.Rows {
			rows[n] = make([]string, len(row))
			for j, cell := range row {
				rows[n][j] = i18n.Resolve(lang, cell)
			}
		}
		t.Rows = rows
	}
	v.Status.Functions = append([]Function{}, s.Status.Functions...)
	for i := range v.Status.Functions {
		v.Status.Functions[i].Text = i18n.Label(lang, v.Status.Functions[i].Text)
	}
	v.Messages = append([]Message{}, s.Messages...)
	for i := range v.Messages {
		v.Messages[i].Text = i18n.Resolve(lang, v.Messages[i].Text)
	}
	return &v
}

// LocalizeOptions übersetzt markierte Auswahltexte.
func LocalizeOptions(lang string, options []Option) []Option {
	if options == nil {
		return nil
	}
	out := make([]Option, len(options))
	for i, o := range options {
		out[i] = Option{Value: o.Value, Text: i18n.Resolve(lang, o.Text)}
	}
	return out
}

// restoreMarks macht aus angezeigten Texten schreibgeschützter Spalten wieder
// Marken: Der Client schickt ganze Zeilen in seiner Sprache zurück.
func (t Table) restoreMarks(rows [][]string) [][]string {
	out := rows
	for col, c := range t.Columns {
		if c.Editable {
			continue
		}
		marks := map[string]string{}
		for _, row := range t.Rows {
			if col < len(row) && strings.Contains(row[col], "\x00") {
				marks[i18n.Resolve(i18n.De, row[col])] = row[col]
				marks[i18n.Resolve(i18n.En, row[col])] = row[col]
			}
		}
		if len(marks) == 0 || len(rows) == 0 {
			continue
		}
		if &out[0] == &rows[0] {
			out = make([][]string, len(rows))
			for n := range rows {
				out[n] = append([]string{}, rows[n]...)
			}
		}
		for _, row := range out {
			if col < len(row) && marks[row[col]] != "" {
				row[col] = marks[row[col]]
			}
		}
	}
	return out
}

func (t Table) hasCell(col int, v string) bool {
	for _, row := range t.Rows {
		if col < len(row) && row[col] == v {
			return true
		}
	}
	return false
}
