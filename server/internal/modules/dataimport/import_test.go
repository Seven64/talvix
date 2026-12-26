package dataimport_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/audit"
	"github.com/talvix/server/internal/config"
	"github.com/talvix/server/internal/modules"
	"github.com/talvix/server/internal/txn/txntest"
)

type fields = map[string]string

func newEnv(t *testing.T) *txntest.Env {
	t.Helper()
	e := txntest.New(t, modules.Registry(config.Config{}))
	e.Start("FB50").Do("ACCOUNTS_INIT", nil, nil).WantOK("Startkontenplan")
	return e
}

func check(e *txntest.Env, object, existing, content string) *txntest.Dialog {
	e.T.Helper()
	return e.Start("ZIMPORT").Do("EXECUTE", fields{"object": object, "existing": existing, "file": e.Upload("ZIMPORT", "daten.csv", []byte(content))}, nil)
}

func want(e *txntest.Env, what, got, expected string) {
	e.T.Helper()
	if got != expected {
		e.T.Errorf("%s = %q, erwartet %q", what, got, expected)
	}
}

func messages(d *txntest.Dialog) string {
	out := []string{}
	for _, r := range d.Table("report").Rows {
		out = append(out, strings.Join([]string{r[0], r[3], r[4]}, "|"))
	}
	return strings.Join(out, "\n")
}

const materials = "Materialnummer;Bezeichnung;Materialart;Basismengeneinheit;Preis\n"

func TestMaterialien(t *testing.T) {
	e := newEnv(t)
	d := check(e, "MATERIAL", "ERROR", materials+"m1;Schraube;Rohstoff;ST;2,50\nM2;;RAW;ST;1\nM3;x;RAW;XX;1\nM1;doppelt;RAW;ST;1\nM4;=1+1;RAW;ST;abc\n")
	for _, part := range []string{"3|Fehler|Bezeichnung ist Pflicht", "4|Fehler|Basismengeneinheit", "5|Fehler|M1 steht schon in Zeile 2", "6|Fehler|Preis", "2|Neu|"} {
		if !strings.Contains(messages(d), part) {
			t.Errorf("Protokoll ohne %q:\n%s", part, messages(d))
		}
	}
	if d.Msg("E") == "" {
		t.Error("Probelauf mit Fehlern ohne Meldung")
	}
	if report := string(d.File(0).Content); !strings.Contains(report, "\r\n6;M4;") || !strings.HasPrefix(report, "\xEF\xBB\xBF") {
		t.Errorf("Protokolldatei: %q", report)
	}
	d.Do("SAVE", nil, nil).WantError("nicht verfügbar", "Übernahme trotz Fehlern")
	want(e, "nichts geschrieben", e.Scalar(`SELECT count(*) FROM material`), "0")

	d = check(e, "MATERIAL", "ERROR", materials+"m1;Schraube;Rohstoff;ST;2,50\nM2;Mutter;RAW;ST;\n").WantOK("Probelauf")
	want(e, "Probelauf schreibt nicht", e.Scalar(`SELECT count(*) FROM material`), "0")
	d.Do("SAVE", nil, nil).WantOK("übernehmen")
	want(e, "Material", e.Scalar(`SELECT string_agg(concat_ws(' ', number, type, price, currency, weight_unit), ',' ORDER BY number) FROM material`), "M1 RAW 2.50 EUR KG,M2 RAW 0.00 EUR KG")
	want(e, "Audit je Material", e.Scalar(`SELECT count(*) FROM audit_log WHERE obj_type = 'material' AND action = 'create'`), "2")

	// Vorhandene werden nie überschrieben.
	content := materials + "M1;Neu;RAW;ST;9\nM9;Neun;RAW;ST;9\n"
	if d = check(e, "MATERIAL", "ERROR", content); !strings.Contains(messages(d), "bereits vorhanden") {
		t.Errorf("vorhanden: %s", messages(d))
	}
	check(e, "MATERIAL", "SKIP", content).WantOK("überspringen").Do("SAVE", nil, nil).WantOK("übernehmen")
	want(e, "unverändert", e.Scalar(`SELECT description FROM material WHERE number = 'M1'`)+e.Scalar(`SELECT count(*) FROM material`), "Schraube3")

	// Ändert sich der Stand nach dem Probelauf, gilt er nicht mehr.
	a, b := check(e, "MATERIAL", "SKIP", materials+"N1;a;RAW;ST;\n").WantOK("A"), check(e, "MATERIAL", "SKIP", materials+"N1;b;RAW;ST;\nN2;b;RAW;ST;\n").WantOK("B")
	a.Do("SAVE", nil, nil).WantOK("A übernehmen")
	b.Do("SAVE", nil, nil).WantError("seit dem Probelauf geändert", "B")
	want(e, "alles oder nichts", e.Scalar(`SELECT count(*) FROM material WHERE number = 'N2'`), "0")

	for _, tc := range [][2]string{{"Materialnummer;Farbe\n1;rot\n", "Unbekannte Spalte"}, {"Materialnummer\n1\n", "Pflichtspalte"},
		{"Materialnummer;number\n1;2\n", "mehrfach"}, {materials, "mindestens eine Datenzeile"}} {
		check(e, "MATERIAL", "ERROR", tc[0]).WantError(tc[1], tc[1])
	}
	e.Start("ZIMPORT").Do("EXECUTE", nil, nil).WantError("Datei auswählen", "ohne Datei")
}

func TestPartner(t *testing.T) {
	e := newEnv(t)
	d := check(e, "CUSTOMER", "ERROR", "Nummer;Name;Zahlungsziel (Tage);Skontofrist (Tage);Skonto %\n200005;Alpha;30;10;2\nK-7;Beta;5;10;2\n")
	if !strings.Contains(messages(d), "3|Fehler|Die Skontofrist") {
		t.Errorf("Prüfung wie in BP fehlt:\n%s", messages(d))
	}
	check(e, "CUSTOMER", "ERROR", "Nummer;Name\n200005;Alpha\nK-7;Beta\n").WantOK("prüfen").Do("SAVE", nil, nil).WantOK("übernehmen")
	want(e, "Vorbelegung", e.Scalar(`SELECT country||currency||role FROM partner WHERE number = 'K-7'`), "DEEURCUSTOMER")
	want(e, "Nummernkreis", e.Scalar(`SELECT current_nr::text FROM number_range WHERE obj_name = 'PARTNER_CUSTOMER'`), "200005")
	// Dieselbe Nummer als Lieferant ist frei.
	check(e, "SUPPLIER", "ERROR", "Nummer;Name\n200005;Alpha\n").WantOK("Lieferant").Do("SAVE", nil, nil).WantOK("übernehmen")
}

func TestAnfangsbestand(t *testing.T) {
	e := newEnv(t)
	check(e, "MATERIAL", "ERROR", materials+"M1;a;RAW;ST;\nM2;b;RAW;KG;\nS1;c;SERVICE;H;\n").WantOK("prüfen").Do("SAVE", nil, nil).WantOK("Material")
	head := "Materialnummer;Menge;Einheit;Wert;Währung\n"
	d := check(e, "STOCK", "ERROR", head+"M1;0;;1;\nM2;1;ST;1;\nS1;1;;1;\nM8;1;;1;\nM1;1;;1;XXX\n")
	for _, part := range []string{"2|Fehler|Menge muss", "3|Fehler|Material M2: Einheit", "4|Fehler|Material S1 ist eine Dienstleistung", "5|Fehler|Material M8 ist nicht vorhanden"} {
		if !strings.Contains(messages(d), part) {
			t.Errorf("Protokoll ohne %q:\n%s", part, messages(d))
		}
	}
	d = check(e, "STOCK", "ERROR", head+"m1;1.234;;100;\nM2;2;KG;50;USD\n").WantOK("prüfen")
	if !strings.Contains(messages(d), "Dezimalzahl") {
		t.Errorf("keine Warnung bei 1.234:\n%s", messages(d))
	}
	d.Do("SAVE", nil, nil).WantOK("übernehmen")
	want(e, "Bestand", e.Scalar(`SELECT string_agg(quantity||' '||value||' '||currency, ',' ORDER BY value DESC) FROM stock`), "1.234 100.00 EUR,2.000 50.00 USD")
	for _, account := range []string{"1310", "3090"} {
		want(e, "Konto "+account, e.Scalar(`SELECT sum(i.amount)::text FROM gl_item i JOIN gl_account a ON a.id = i.account_id WHERE a.number = $1`, account), "150.00")
	}
	want(e, "ausgeglichen", e.Scalar(`SELECT sum(CASE side WHEN 'DEBIT' THEN amount ELSE -amount END)::text FROM gl_item`), "0.00")
	if d = check(e, "STOCK", "ERROR", head+"M1;5;;5;\n"); !strings.Contains(messages(d), "bereits vorhanden") {
		t.Errorf("zweiter Anfangsbestand:\n%s", messages(d))
	}
}

func TestVorlagen(t *testing.T) {
	e := newEnv(t)
	for _, object := range []string{"MATERIAL", "CUSTOMER", "SUPPLIER", "STOCK"} {
		d := e.Start("ZIMPORT").Do("TEMPLATE", fields{"object": object}, nil).WantOK(object)
		check(e, object, "ERROR", string(d.File(0).Content)).WantOK("Vorlage "+object).Do("SAVE", nil, nil).WantOK("Beispiel " + object)
	}
}

func TestFuenftausend(t *testing.T) {
	e := newEnv(t)
	const n = 5000
	var m, s strings.Builder
	m.WriteString(materials)
	s.WriteString("Materialnummer;Menge;Wert\n")
	for i := range n {
		fmt.Fprintf(&m, "M%05d;Teil %d;RAW;ST;1,00\n", i, i)
		fmt.Fprintf(&s, "M%05d;%d;10,00\n", i, i+1)
	}
	for _, step := range [][2]string{{"MATERIAL", m.String()}, {"STOCK", s.String()}} {
		start := time.Now()
		d := check(e, step[0], "ERROR", step[1]).WantOK("prüfen")
		checked := time.Now()
		d.Do("SAVE", nil, nil).WantOK("übernehmen")
		took := time.Since(checked)
		t.Logf("%s: Probelauf %s, Übernahme %s", step[0], checked.Sub(start), took)
		if took > 15*time.Second { // ein Dialogschritt hat 30 s
			t.Errorf("%s dauert zu lange: %s", step[0], took)
		}
	}
	want(e, "Material und Bestand", e.Scalar(`SELECT (SELECT count(*) FROM material)||' '||count(*)||' '||sum(value) FROM stock`), "5000 5000 50000.00")
	e.Tx(func(ctx context.Context, tx pgx.Tx) error {
		res, err := audit.Verify(ctx, tx, e.Tenant)
		if err == nil && res.BrokenID != 0 {
			t.Errorf("Audit-Kette: %+v", res)
		}
		return err
	})
}

func TestPersonenkontenImport(t *testing.T) {
	e := newEnv(t)
	const head = "Nummer;Name;USt-IdNr.;Steuernummer;Leitweg-ID oder Käuferreferenz;Personenkonto (leer = automatisch)\n"
	check(e, "CUSTOMER", "ERROR", head+"A;Alpha;DE123456789;12/3;04011000-12345-03;10001\nB;Beta;;;;\nC;Gamma;;;;\n").WantOK("prüfen").Do("SAVE", nil, nil).WantOK("übernehmen")
	want(e, "alle Felder", e.Scalar(`SELECT concat_ws(' ', vat_id, tax_number, buyer_reference, datev_account) FROM partner WHERE number = 'A'`), "DE123456789 12/3 04011000-12345-03 10001")
	want(e, "automatisch", e.Scalar(`SELECT string_agg(datev_account, ' ' ORDER BY number) FROM partner WHERE number IN ('B','C')`), "10000 10002")
	d := check(e, "CUSTOMER", "ERROR", head+"D;x;;;;10001\nE;x;;;;10050\nF;x;;;;10050\nG;x;;;;70000\n")
	for _, part := range []string{"2|Fehler|Personenkonto 10001 ist schon vergeben", "4|Fehler|Personenkonto 10050 ist schon vergeben", "5|Fehler|Personenkonto: bitte"} {
		if !strings.Contains(messages(d), part) {
			t.Errorf("Protokoll ohne %q:\n%s", part, messages(d))
		}
	}
	// Der Nummernkreis steht nach der Übernahme hinter den vergebenen Konten.
	check(e, "CUSTOMER", "ERROR", "Nummer;Name\nH;Eta\n").WantOK("prüfen").Do("SAVE", nil, nil).WantOK("übernehmen")
	want(e, "fortlaufend", e.Scalar(`SELECT datev_account FROM partner WHERE number = 'H'`), "10003")
}

func TestBarcodes(t *testing.T) {
	e := newEnv(t)
	head := "Materialnummer;Bezeichnung;Materialart;Barcode\n"
	check(e, "MATERIAL", "ERROR", head+"M1;a;RAW;4006381333931\nM2;b;RAW;\nM3;c;RAW;\n").WantOK("prüfen").Do("SAVE", nil, nil).WantOK("übernehmen")
	d := check(e, "MATERIAL", "ERROR", head+"N1;a;RAW;4006381333931\nN2;b;RAW;036000291452\nN3;c;RAW;0036000291452\n")
	for _, part := range []string{"2|Fehler|Barcode 4006381333931 gehört schon", "4|Fehler|Barcode 0036000291452 gehört schon"} {
		if !strings.Contains(messages(d), part) {
			t.Errorf("Protokoll ohne %q:\n%s", part, messages(d))
		}
	}
	check(e, "MATERIAL", "ERROR", head+"N1;a;RAW;M1\n").WantOK("prüfen").Do("SAVE", nil, nil).WantError("zugleich die Nummer von Material M1", "Nummer als Barcode")
	want(e, "nichts übernommen", e.Scalar(`SELECT count(*) FROM material WHERE number LIKE 'N%'`), "0")
}
