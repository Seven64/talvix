package txn_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/authz"
	"github.com/talvix/server/internal/txn"
	"github.com/talvix/server/internal/txn/txntest"
)

type probe struct{ got txn.Input }

func (p *probe) screen() *txn.Screen {
	return txn.NewScreen("P.1", "Probe").Add(
		txn.Field{Name: "a", Label: "A", Type: txn.Char, Length: 5, Help: "h"},
		txn.Field{Name: "fest", Label: "Fest", Type: txn.Char, ReadOnly: true, Value: "server"},
		txn.Field{Name: "geheim", Label: "Geheim", Type: txn.Char, Secret: true},
		txn.Field{Name: "zahl", Label: "Menge", Type: txn.Dec, Decimals: 3},
		txn.Field{Name: "nr", Label: "Nummer", Type: txn.Numc, Length: 10},
	).AddTable(txn.Table{Name: "t", Title: "T", Editable: true, Columns: []txn.Column{{Field: "x", Header: "X", Editable: true, Length: 3}, {Field: "y", Header: "Y"}, {Field: "z", Header: "Z", Type: txn.Dec, Editable: true}},
		Rows: [][]string{{"1", txn.T("Stück"), ""}, {"2", "Stück", ""}}}).
		AddTable(txn.Table{Name: "liste", Pickable: true, Columns: []txn.Column{{Field: "nr"}}, Rows: [][]string{{"1"}, {"2"}}}).
		Fn(txn.OKSave, "Sichern", "", "")
}
func (p *probe) Start(*txn.Ctx) (*txn.Screen, error) { return p.screen(), nil }
func (p *probe) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if err := c.Lock("probe", "1"); err != nil {
		return nil, err
	}
	n, err := c.NextNumber("probe", 10)
	if err != nil {
		return nil, err
	}
	if in.Get("a") == "err" {
		return nil, txn.FieldErrorf("a", "falsch")
	}
	p.got = in
	if in.OK == "ENTER" {
		return p.screen().WithBack().Msg("S", "%s", n), nil
	}
	return p.screen().Msg("S", "%s", n), nil
}

func newEnv(t *testing.T) (*txntest.Env, *probe) {
	p := &probe{}
	r := txn.NewRegistry()
	r.Program("X.1", func() txn.Program { return p })
	r.Help("h", func(c *txn.Ctx, q string) ([]txn.Option, error) {
		return c.QueryOptions(`SELECT v, v FROM (VALUES ('a%b'),('axb')) x(v) WHERE v ILIKE $1 LIMIT $2`, q)
	})
	r.Help("fremd", func(*txn.Ctx, string) ([]txn.Option, error) { return nil, nil })
	e := txntest.New(t, r)
	e.Untranslated = true
	return e, p
}

func TestEingabeWirdGeprueft(t *testing.T) {
	e, p := newEnv(t)
	d := e.Start("X.1")
	d.Do("SAVE", map[string]string{"a": "ok", "fest": "client", "fremd": "x"}, map[string][][]string{"t": {{"1", ""}, {"", "nur anzeige"}, {" 2 "}}}).WantOK("sichern")
	if p.got.Get("fest") != "server" || p.got.Fields["fremd"] != "" {
		t.Errorf("Feldschutz umgangen: %v", p.got.Fields)
	}
	if rows := p.got.Rows["t"]; len(rows) != 2 || rows[1]["x"] != "2" {
		t.Errorf("Zeilen: %v", rows)
	}
	d.Do("DELETE", nil, nil).WantError("nicht verfügbar", "nicht angebotene Funktion")
	d.Do("SAVE", map[string]string{"a": "zu lang"}, nil).WantError("höchstens 5", "Länge")
	if d.Field("a") != "zu lang" {
		t.Error("Eingabe ging bei Fehler verloren")
	}
	d.Do("SAVE", map[string]string{"a": "a\x00"}, nil).WantError("ungültige Zeichen", "NUL")
	d.Pick("liste", 1).WantOK("wählen")
	if p.got.PickRow["nr"] != "2" {
		t.Errorf("Auswahl: %v", p.got.PickRow)
	}
	d.Pick("liste", 5).WantError("nicht gefunden", "Zeile außerhalb")
	d.Pick("t", 0).WantError("nicht gefunden", "nicht wählbare Tabelle")
}

func TestFehlerRolltZurueck(t *testing.T) {
	e, _ := newEnv(t)
	d := e.Start("X.1")
	d.Do("SAVE", map[string]string{"a": "err", "geheim": "pw"}, nil).WantError("falsch", "Bedienfehler")
	if d.Field("geheim") != "" {
		t.Error("geheimes Feld wurde zurückgegeben")
	}
	if n := e.Scalar(`SELECT count(*) FROM lock_object`); n != "0" {
		t.Errorf("Sperre trotz Fehler: %s", n)
	}
	if got := d.Do("SAVE", map[string]string{"a": "ok"}, nil).WantOK("sichern").Msg("S"); got != "10" {
		t.Errorf("Nummernkreis hat eine Lücke: %s", got)
	}
}

func TestSperreZurueckUndRechte(t *testing.T) {
	e, _ := newEnv(t)
	d := e.Start("X.1")
	d.Do("ENTER", nil, nil).WantOK("enter")
	other := e.AddUser("zwei")
	if _, err := e.Reg.Start(context.Background(), e.Pool, nil, e.Tenant, other, "X.1"); !errors.Is(err, authz.ErrForbidden) {
		t.Fatalf("Start ohne Recht: %v", err)
	}
	e.Grant(other, "transaction", "X.1", "execute")
	z := e.StartAs(other, "X.1")
	z.Do("SAVE", nil, nil).WantError("anderen Benutzer", "Sperre")
	if d.Do("BACK", nil, nil); d.Closed {
		t.Error("BACK ging nicht an das Programm")
	}
	if d.Do("BACK", nil, nil); !d.Closed {
		t.Error("BACK beendet die erste Maske nicht")
	}
	d.End()
	z.Do("SAVE", nil, nil).WantOK("nach Freigabe")
	e.Tx(func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM role_perm`)
		return err
	})
	if _, err := z.Help("h", ""); !errors.Is(err, authz.ErrForbidden) {
		t.Errorf("Rechteentzug wirkt nicht sofort: %v", err)
	}
}

func TestWertehilfe(t *testing.T) {
	e, _ := newEnv(t)
	d := e.Start("X.1")
	if v, err := d.Help("h", "%"); err != nil || len(v) != 1 || v[0].Value != "a%b" {
		t.Errorf("Suche: %v %v", v, err)
	}
	if _, err := d.Help("fremd", ""); err == nil {
		t.Error("Hilfe ohne Bezug zur Maske erlaubt")
	}
}

func TestZahlenfelderNehmenNurZahlen(t *testing.T) {
	e, _ := newEnv(t)
	d := e.Start("X.1")
	for _, v := range []string{"12a", "abc", "-1", "1,2,3", "1 2"} {
		d.Do("SAVE", map[string]string{"zahl": v}, nil).WantError("Menge: ", "Dezimalfeld "+v)
	}
	d.Do("SAVE", map[string]string{"zahl": "1,2345"}, nil).WantError("höchstens 3 Nachkommastellen", "Nachkommastellen")
	d.Do("SAVE", map[string]string{"zahl": "1", "nr": "47-11"}, nil).WantError("Nummer: nur Ziffern erlaubt", "Ziffernfeld")
	d.Do("SAVE", map[string]string{"nr": ""}, map[string][][]string{"t": {{"1", "Stück", "x"}}}).WantError("Zeile 1, Z: ", "Tabellenzelle")
	d.Do("SAVE", map[string]string{"zahl": " 1.234,5 ", "nr": "4711"}, map[string][][]string{"t": {{"1", "Stück", "2,5"}}}).WantOK("gültige Zahlen")
}

func TestSpracheWechseltInOffenerMaske(t *testing.T) {
	e, p := newEnv(t)
	run, err := e.Reg.Start(context.Background(), e.Pool, nil, e.Tenant, e.User, "X.1")
	if err != nil {
		t.Fatal(err)
	}
	en := run.Screen().Localize("en")
	if en.Fields[3].Label != "Quantity" || en.Tables[0].Rows[0][1] != "Piece" || en.Tables[0].Rows[1][1] != "Stück" {
		t.Errorf("Englisch: %q %q", en.Fields[3].Label, en.Tables[0].Rows)
	}
	// Der Client schickt den englischen Text der Anzeigespalte zurück.
	s, _, err := run.Input(context.Background(), txn.RawInput{OK: "SAVE", Fields: map[string]string{"zahl": "x"},
		Tables: map[string][][]string{"t": {{"1", "Piece", ""}}}})
	if err != nil {
		t.Fatal(err)
	}
	if de := s.Localize("de"); de.Tables[0].Rows[0][1] != "Stück" || de.Messages[0].Text != "Menge: „x“ ist keine gültige Zahl" {
		t.Errorf("Deutsch: %q %q", de.Tables[0].Rows, de.Messages)
	}
	if got := s.Localize("en").Messages[0].Text; got != "Quantity: “x” is not a valid number" {
		t.Error(got)
	}
	if p.got.OK != "" {
		t.Error("ungültige Zahl erreichte das Programm")
	}
}
