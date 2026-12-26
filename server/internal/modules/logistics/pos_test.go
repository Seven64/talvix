package logistics_test

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/talvix/server/internal/txn/txntest"
)

const saleHeader = "Kasse;Bon;Datum;Code;Bezeichnung;Menge;Brutto;Steuersatz;Zahlart\r\n"

// sales liest Umsätze als Datei ein; @ steht für das heutige Datum.
func sales(e *txntest.Env, rows ...string) *txntest.Dialog {
	e.T.Helper()
	content := saleHeader + strings.ReplaceAll(strings.Join(rows, "\r\n"), "@", time.Now().Format("02.01.2006"))
	return e.Start("ZKASSE").Do("FILE", nil, nil).WantOK("Datei").Do("READ", fields{"file": e.Upload("ZKASSE", "kasse.csv", []byte(content))}, nil)
}

func saleStatus(e *txntest.Env, receipt string) string {
	e.T.Helper()
	return e.Scalar(`SELECT status || ' ' || message FROM pos_sale WHERE receipt = $1`, receipt)
}

func TestKassenumsatz(t *testing.T) {
	e := scanEnv(t)
	book(e, "MIGO", po(e, pos{material: "M1", quantity: "10", price: "2"}), nil)

	// Barcode, Materialnummer, Dienstleistung und Position ohne Artikel; zwei Steuersätze, zwei Zahlarten.
	d := sales(e, "K1;1;@;"+ean1+";Schraube;3;11,90;19;BAR", "K1;1;@;m1;;1;5,95;19 %;KARTE", "K1;1;@;SVC;Montage;0,5;10,70;7;KARTE",
		"K1;1;@;;Rabatt;1;-1,19;19;BAR").WantOK("einlesen")
	want(e, "Meldung", d.Msg("S")+d.Msg("W"), "1 Umsätze gebucht")
	stock(e, "M1", "6.000 / 12.00")
	// 19 %: 16,66 brutto = 14,00 + 2,66; 7 %: 10,70 = 10,00 + 0,70.
	posted := map[string]string{"1010": "10.71", "1030": "16.65", "4010": "-24.00", "2050": "-3.36", "5010": "8.00", "1310": "12.00"}
	accounts(e, posted)
	balanced(e)
	m := e.Start("MB51").Table("movements").Rows[0]
	want(e, "MB51", m[1]+" "+m[6]+" "+m[8], "Kassenverkauf -4,000 -8,00")

	// Dieselbe Datei noch einmal ändert nichts, dieselbe Nummer mit anderem Inhalt wird abgewiesen.
	again := []string{"K1;1;@;" + ean1 + ";Schraube;3;11,90;19;BAR", "K1;1;@;m1;;1;5,95;19;KARTE", "K1;1;@;SVC;Montage;0,5;10,70;7;KARTE", "K1;1;@;;Rabatt;1;-1,19;19;BAR"}
	want(e, "Wiederholung", sales(e, again...).WantOK("noch einmal").Msg("I"), "1 Umsätze waren schon vorhanden")
	sales(e, "K1;0;@;;x;1;1;19;BAR", "K1;1;@;;x;1;1;19;BAR").WantError("anderem Inhalt", "Konflikt")
	want(e, "nichts halb übernommen", e.Scalar(`SELECT count(*) FROM pos_sale`), "1")
	accounts(e, posted)

	// Umtausch: Die Rückgabe geht zum Durchschnitt zurück, die Auszahlung mindert den Bestand der Kasse.
	sales(e, "K1;2;@;M1;;-2;-7,14;19;BAR").WantOK("Rückgabe")
	stock(e, "M1", "8.000 / 16.00")
	accounts(e, map[string]string{"1010": "3.57", "4010": "-18.00", "5010": "4.00"})
	balanced(e)

	// Storno über den Umsatz, nicht über den Beleg.
	gl := e.Scalar(`SELECT g.number FROM pos_sale s JOIN gl_document g ON g.id = s.gl_document_id WHERE s.receipt = '1'`)
	want(e, "Herkunft", e.Scalar(`SELECT header_text FROM gl_document WHERE number = $1`, gl), "Kassenumsatz K1 1")
	d = e.Start("ZKASSE").Do("ENTER", fields{"status": "POSTED"}, nil).WantOK("Liste").Pick("sales", 1).WantOK("Umsatz")
	want(e, "Umsatz", d.Field("receipt")+" "+d.Field("cash")+" "+d.Field("card")+" "+d.Field("status"), "1 10,71 16,65 Gebucht")
	d.Do("STORNO", nil, nil).WantOK("Storno").Do("STORNO_OK", fields{"reversal_date": "20200101"}, nil).WantError("nicht vor", "Datum")
	d.Do("STORNO_OK", fields{"reversal_date": time.Now().Format("20060102")}, nil).WantOK("stornieren")
	want(e, "Stand", d.Field("status"), "Storniert")
	stock(e, "M1", "12.000 / 24.00")
	accounts(e, map[string]string{"1010": "-7.14", "1030": "0.00", "4010": "6.00", "2050": "1.14"})
	d.Do("STORNO", nil, nil).WantError("nicht verfügbar", "zweites Storno")
	balanced(e)
}

func TestKassenumsatzBleibtOffen(t *testing.T) {
	e := scanEnv(t)
	d := sales(e, "K1;1;@;M1;;2;4,00;19;BAR", "K1;2;@;UNBEKANNT;;1;1,00;19;BAR", "K1;3;@;;frei;1;1,00;5;BAR", "K1;4;@;;frei;1;1,00;19;BAR").WantOK("einlesen")
	want(e, "Meldung", d.Msg("S")+" | "+strings.SplitN(d.Msg("W"), ".", 2)[0], "1 Umsätze gebucht | 3 Umsätze ließen sich nicht buchen")
	for receipt, reason := range map[string]string{"1": "Bestand reicht nicht", "2": "UNBEKANNT", "3": "5,00 % gibt es kein"} {
		if got := saleStatus(e, receipt); !strings.HasPrefix(got, "OPEN ") || !strings.Contains(got, reason) {
			t.Errorf("Bon %s: %q", receipt, got)
		}
	}
	want(e, "keine halben Buchungen", e.Scalar(`SELECT (SELECT count(*) FROM goods_movement) || ' ' || (SELECT count(*) FROM gl_document) || ' ' || (SELECT count(*) FROM pos_sale_tax)`), "0 1 1")

	// Grund behoben: Alle offenen buchen.
	book(e, "MIGO", po(e, pos{material: "M1", quantity: "5", price: "1"}), nil)
	d = e.Start("ZKASSE")
	want(e, "offene", d.Table("sales").Rows[0][1]+d.Table("sales").Rows[1][1]+d.Table("sales").Rows[2][1], "321")
	d.Do("POST_ALL", nil, nil).WantOK("alle buchen")
	want(e, "Bon 1", saleStatus(e, "1"), "POSTED ")
	stock(e, "M1", "3.000 / 3.00")

	d.Pick("sales", 0).WantOK("Umsatz").Do("POST", nil, nil).WantOK("buchen")
	if !strings.Contains(d.Msg("W"), "ließ sich nicht buchen") {
		t.Errorf("Meldung %q", d.Msg("W"))
	}
	d.Do("DISCARD", nil, nil).WantOK("verwerfen").Do("DISCARD_OK", nil, nil).WantError("Pflicht", "ohne Grund")
	d.Do("DISCARD_OK", fields{"reason": "Testbon"}, nil).WantOK("verwerfen")
	want(e, "verworfen", saleStatus(e, "3"), "DISCARDED Testbon")
	want(e, "Audit", e.Scalar(`SELECT string_agg(action, ',' ORDER BY id) FROM audit_log WHERE obj_type = 'pos_sale' AND obj_id = 'K1/3'`), "create,discard")
	balanced(e)
}

func TestKassendateiPruefen(t *testing.T) {
	e := scanEnv(t)
	for row, message := range map[string]string{
		"K1;1;@;;x;1;1,00;19;SCHECK":                       "BAR oder KARTE",
		"K1;1;@;;x;0;1,00;19;BAR":                          "nicht 0",
		"K1;1;@;M1;x;-1;1,00;19;BAR":                       "Vorzeichen",
		"K1;1;01.01.2199;;x;1;1,00;19;BAR":                 "Zukunft",
		"K1;1;gestern;;x;1;1,00;19;BAR":                    "Zeile 2",
		"K1;1;@;;x;1;1,005;19;BAR":                         "Nachkommastellen",
		";1;@;;x;1;1,00;19;BAR":                            "Kasse ist Pflicht",
		"K1;1;@;;x;1;1;19;BAR\r\nK1;1;1.1.2026;;x;1;1;19;": "Zeile 3",
	} {
		sales(e, row).WantError(message, row)
	}
	want(e, "nichts gespeichert", e.Scalar(`SELECT count(*) FROM pos_sale`), "0")
	d := e.Start("ZKASSE").Do("FILE", nil, nil).Do("TEMPLATE", nil, nil).WantOK("Vorlage")
	content := string(d.File(0).Content)
	if !strings.HasPrefix(content, "\uFEFF"+saleHeader) {
		t.Errorf("Vorlage: %q", content)
	}
	// Die Vorlage selbst ist eine gültige Datei, sofern ihr Datum nicht in der Zukunft liegt.
	d.Do("READ", fields{"file": e.Upload("ZKASSE", "v.csv", []byte(strings.ReplaceAll(content, "24.12.2026", "01.12.2025")))}, nil).WantOK("Vorlage einlesen")
}

// Derselbe Bon gleichzeitig von zwei Seiten wird einmal gebucht.
func TestKassenumsatzGleichzeitig(t *testing.T) {
	e := scanEnv(t)
	book(e, "MIGO", po(e, pos{material: "M1", quantity: "10", price: "1"}), nil)
	var wg sync.WaitGroup
	for range 4 {
		d := e.Start("ZKASSE").Do("FILE", nil, nil)
		file := e.Upload("ZKASSE", "k.csv", []byte(saleHeader+"K1;9;01.12.2025;M1;;1;2,38;19;BAR"))
		wg.Go(func() { d.Do("READ", fields{"file": file}, nil) })
	}
	wg.Wait()
	stock(e, "M1", "9.000 / 9.00")
	accounts(e, map[string]string{"1010": "2.38"})
	balanced(e)
}

// Kassenumsätze gehen vollständig an Steuerberater, Finanzamt und Prüfer.
func TestKassenumsatzImExport(t *testing.T) {
	for _, chart := range []string{"SKR03", "SKR04"} {
		t.Run(chart, func(t *testing.T) {
			e := scanEnv(t)
			book(e, "MIGO", po(e, pos{material: "M1", quantity: "100", price: "1"}), nil)
			sales(e, "K1;1;@;M1;;10;119,00;19;BAR", "K1;1;@;;Buch;1;107,00;7;KARTE", "K1;2;@;M1;;-1;-11,90;19;BAR", "K1;3;@;M1;;1;0,05;19;KARTE", "K1;4;@;M1;;1;50,00;19;BAR").WantOK("einlesen")
			e.Start("ZKASSE").Do("ENTER", fields{"status": "POSTED"}, nil).Pick("sales", 0).Do("STORNO", nil, nil).Do("STORNO_OK", nil, nil).WantOK("Storno")
			balanced(e)

			d := e.Start("ZDATEV").Do("CONFIG", nil, nil).Do("SAVE", fields{"consultant": "1001", "client": "77", "chart": chart, "year_month": "1", "account_length": "4"}, nil).WantOK("Einstellungen")
			a := e.Start("ZDATEV").Do("ACCOUNTS", nil, nil).WantOK("Konten")
			a.Do("SUGGEST", nil, nil).WantOK("Vorschläge").Do("SAVE", nil, nil).WantOK("sichern")
			d.Do("EXECUTE", month(), nil).WantOK("Export")
			if strings.Contains(d.Msg("W"), "BU-Schlüssel") {
				t.Errorf("DATEV: %q", d.Msg("W"))
			}
			datevProbe(e, d.File(0).Content, 6)

			g := e.Start("ZGOBD").Do("EXECUTE", month(), nil).WantOK("Prüferexport").File(0).Content
			if n := len(exportiert(e, g, "kassenumsaetze.csv")); n != 4 {
				t.Errorf("%d Kassenumsätze im Prüferexport", n)
			}
			if now := time.Now(); now.Year() == 2026 {
				f := e.Start("FOTV").Do("EXECUTE", fields{"year": "2026", "period": now.Format("01")}, nil).WantOK("Voranmeldung")
				want(e, "Kz 81", box(f, "81"), "90")
				want(e, "Kz 86", box(f, "86"), "100")
				if w := f.Msg("W"); strings.Contains(w, "ohne Rechnung oder Skonto") || strings.Contains(w, "weicht um") {
					t.Errorf("Warnungen: %q", w)
				}
			}
		})
	}
}
