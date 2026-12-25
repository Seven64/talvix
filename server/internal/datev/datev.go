// Package datev schreibt Dateien im DATEV-Format (EXTF, Version 700): Buchungsstapel
// (Kategorie 21, Formatversion 13), Debitoren/Kreditoren (16, 5) und
// Sachkontenbeschriftungen (20, 3).
//
// Aufbau und Spalten folgen der öffentlichen Formatbeschreibung; ein Import in ein
// DATEV-Programm wurde nicht geprüft.
package datev

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/encoding/charmap"
)

// Header sind die Angaben der ersten Zeile.
type Header struct {
	Created            time.Time
	Consultant, Client int
	YearStart          time.Time
	AccountLength      int
	From, To           time.Time // nur Buchungsstapel
	Name               string    // Bezeichnung des Stapels
	Lock               bool      // Festschreibung
	Chart              string    // SKR03 oder SKR04
}

const (
	// MaxRows ist die Obergrenze an Buchungen je Stapel.
	MaxRows = 99_999
	// MaxAmount ist der größte Umsatz einer Zeile in Cent (10 Stellen vor dem Komma).
	MaxAmount = 999_999_999_999
)

// Row ist eine Buchungszeile: Konto an Gegenkonto. Bei Amount > 0 steht Konto im Soll.
// Mit Key rechnet DATEV die Steuer aus dem Bruttobetrag und bucht sie selbst; sie
// mindert den Betrag auf dem Gegenkonto.
type Row struct {
	Amount          int64 // Cent
	Account, Contra string
	Key             string // BU-Schlüssel, leer = keiner
	Date            time.Time
	Reference       string // Belegfeld 1
	Text            string
	Document        string // Belegnummer in TALVIX
	DocumentDate    time.Time
}

// Partner ist ein Personenkonto.
type Partner struct {
	Account, Name, Street, PostalCode, City, Country string
	Email, VATID, TaxNumber, Number                  string
	Customer                                         bool
	NetDays, DiscountDays                            int
	DiscountRate                                     int64 // Hundertstel Prozent
}

// Label ist die Beschriftung eines Sachkontos.
type Label struct{ Account, Text string }

type file struct{ bytes.Buffer }

// quote setzt Text in Anführungszeichen. Zeilenumbrüche würden den Satz teilen.
func quote(s string, limit int) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r < ' ' }), " ")
	if r := []rune(s); len(r) > limit {
		s = string(r[:limit])
	}
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

func (f *file) line(cells []string) { f.WriteString(strings.Join(cells, ";") + "\r\n") }

func (f *file) header(h Header, category int, name string, version int) {
	cells := make([]string, 31)
	set := func(n int, v string) { cells[n-1] = v }
	set(1, `"EXTF"`)
	set(2, "700")
	set(3, strconv.Itoa(category))
	set(4, quote(name, 40))
	set(5, strconv.Itoa(version))
	set(6, h.Created.Format("20060102150405")+fmt.Sprintf("%03d", h.Created.Nanosecond()/1_000_000))
	set(8, `"TX"`)
	set(9, `"TALVIX"`)
	set(10, `""`)
	set(11, strconv.Itoa(h.Consultant))
	set(12, strconv.Itoa(h.Client))
	set(13, h.YearStart.Format("20060102"))
	set(14, strconv.Itoa(h.AccountLength))
	if category == 21 {
		set(15, h.From.Format("20060102"))
		set(16, h.To.Format("20060102"))
		set(17, quote(h.Name, 30))
		set(18, `""`)
		set(19, "1") // Finanzbuchführung
		set(20, "0") // unabhängig vom Rechnungslegungszweck
		set(21, flag(h.Lock))
		set(22, `"EUR"`)
	}
	set(24, `""`)
	set(27, quote(strings.TrimPrefix(h.Chart, "SKR"), 4))
	set(30, `""`)
	set(31, `"TALVIX"`)
	f.line(cells)
}

func flag(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// encode wandelt in Windows-1252. Zeichen außerhalb werden zu „?": Betroffen sind nur
// Texte, Konten und Beträge bestehen aus Ziffern.
func (f *file) encode() []byte {
	enc := charmap.Windows1252.NewEncoder()
	out := &bytes.Buffer{}
	for _, r := range f.String() {
		s, err := enc.String(string(r))
		if err != nil {
			enc.Reset()
			s = "?"
		}
		out.WriteString(s)
	}
	return out.Bytes()
}

func money(v int64) string {
	return strings.Replace(fmt.Sprintf("%d.%02d", v/100, v%100), ".", ",", 1)
}

// CleanReference lässt nur Zeichen stehen, die Belegfeld 1 annimmt.
func CleanReference(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', strings.ContainsRune("$&%*+-/_", r):
			return r
		case r == ' ':
			return -1
		}
		return '-'
	}, s)
	return s[:min(len(s), 36)]
}

// Bookings schreibt den Buchungsstapel.
func Bookings(h Header, rows []Row) ([]byte, error) {
	if len(rows) > MaxRows {
		return nil, fmt.Errorf("datev: mehr als %d Buchungen", MaxRows)
	}
	f := &file{}
	f.header(h, 21, "Buchungsstapel", 13)
	f.line(bookingColumns())
	for _, r := range rows {
		amount, side := r.Amount, `"S"`
		if amount < 0 {
			amount, side = -amount, `"H"`
		}
		if amount == 0 || amount > MaxAmount {
			return nil, fmt.Errorf("datev: Umsatz %s außerhalb des Bereichs", money(amount))
		}
		if r.Date.Before(h.From) || r.Date.After(h.To) {
			return nil, fmt.Errorf("datev: Belegdatum außerhalb des Zeitraums")
		}
		cells := make([]string, 125)
		set := func(n int, v string) { cells[n-1] = v }
		set(1, money(amount))
		set(2, side)
		set(7, r.Account)
		set(8, r.Contra)
		if r.Key != "" {
			set(9, quote(r.Key, 4))
		}
		set(10, r.Date.Format("0201"))
		if ref := CleanReference(r.Reference); ref != "" {
			set(11, quote(ref, 36))
		}
		set(14, quote(r.Text, 60))
		if r.Document != "" {
			set(21, `"TALVIX-Beleg"`)
			set(22, quote(r.Document, 210))
		}
		if !r.DocumentDate.IsZero() && !r.DocumentDate.Equal(r.Date) {
			set(23, `"Belegdatum"`)
			set(24, quote(r.DocumentDate.Format("02.01.2006"), 210))
		}
		set(114, flag(h.Lock))
		f.line(cells)
	}
	return f.encode(), nil
}

// Partners schreibt Debitoren und Kreditoren.
func Partners(h Header, list []Partner) []byte {
	f := &file{}
	f.header(h, 16, "Debitoren/Kreditoren", 5)
	columns := partnerColumns()
	at := map[string]int{}
	for i, c := range columns {
		at[c] = i
	}
	f.line(columns)
	for _, p := range list {
		cells := make([]string, len(columns))
		text := func(column, value string, limit int) {
			i, ok := at[column]
			if !ok {
				panic("datev: Spalte " + column)
			}
			if value != "" {
				cells[i] = quote(value, limit)
			}
		}
		number := func(column string, value int) {
			if value > 0 {
				cells[at[column]] = strconv.Itoa(value)
			}
		}
		cells[0] = p.Account
		text("Name (Adressatentyp Unternehmen)", p.Name, 50)
		text("Adressatentyp", "2", 1) // Unternehmen
		text("Kurzbezeichnung", p.Name, 15)
		if len(p.VATID) > 2 {
			text("EU-Land", p.VATID[:2], 2)
			text("EU-USt-IdNr.", p.VATID[2:], 13)
		}
		text("Adressart", "STR", 3)
		text("Straße", p.Street, 36)
		text("Postleitzahl", p.PostalCode, 10)
		text("Ort", p.City, 30)
		text("Land", p.Country, 2)
		cells[at["Kennz. Korrespondenzadresse"]] = "1"
		text("E-Mail", p.Email, 60)
		text("Kundennummer", p.Number, 15)
		text("Steuernummer", p.TaxNumber, 20)
		if p.Customer {
			number("Fälligkeit in Tagen (Debitor)", p.NetDays)
			if p.DiscountRate > 0 {
				cells[at["Skonto in Prozent (Debitor)"]] = money(p.DiscountRate)
			}
		} else {
			if p.DiscountRate > 0 {
				number("Kreditoren-Ziel 1 (Tage)", p.DiscountDays)
				cells[at["Kreditoren-Skonto 1 (%)"]] = money(p.DiscountRate)
			}
			number("Kreditoren-Ziel 3 Brutto (Tage)", p.NetDays)
		}
		f.line(cells)
	}
	return f.encode()
}

// Labels schreibt die Sachkontenbeschriftungen.
func Labels(h Header, list []Label) []byte {
	f := &file{}
	f.header(h, 20, "Kontenbeschriftungen", 3)
	f.line([]string{"Konto", "Kontenbeschriftung", "SprachId", "Kontenbeschriftung lang"})
	for _, l := range list {
		f.line([]string{l.Account, quote(l.Text, 40), `"de-DE"`, quote(l.Text, 300)})
	}
	return f.encode()
}

func bookingColumns() []string {
	out := strings.Split("Umsatz (ohne Soll/Haben-Kz);Soll/Haben-Kennzeichen;WKZ Umsatz;Kurs;Basisumsatz;WKZ Basisumsatz;Konto;"+
		"Gegenkonto (ohne BU-Schlüssel);BU-Schlüssel;Belegdatum;Belegfeld 1;Belegfeld 2;Skonto;Buchungstext;Postensperre;Diverse Adressnummer;"+
		"Geschäftspartnerbank;Sachverhalt;Zinssperre;Beleglink", ";")
	pairs := func(prefix string, n int) {
		for i := 1; i <= n; i++ {
			out = append(out, fmt.Sprintf("%s – Art %d", prefix, i), fmt.Sprintf("%s – Inhalt %d", prefix, i))
		}
	}
	pairs("Beleginfo", 8)
	out = append(out, strings.Split("KOST1 – Kostenstelle;KOST2 – Kostenstelle;Kost Menge;EU-Land u. USt-IdNr.;EU-Steuersatz;Abw. Versteuerungsart;"+
		"Sachverhalt L+L;Funktionsergänzung L+L;BU 49 Hauptfunktionstyp;BU 49 Hauptfunktionsnummer;BU 49 Funktionsergänzung", ";")...)
	pairs("Zusatzinformation", 20)
	return append(out, strings.Split("Stück;Gewicht;Zahlweise;Forderungsart;Veranlagungsjahr;Zugeordnete Fälligkeit;Skontotyp;Auftragsnummer;Buchungstyp;"+
		"USt-Schlüssel (Anzahlungen);EU-Mitgliedstaat (Anzahlungen);Sachverhalt L+L (Anzahlungen);EU-Steuersatz (Anzahlungen);Erlöskonto (Anzahlungen);"+
		"Herkunft-Kz;Leerfeld;KOST-Datum;SEPA-Mandatsreferenz;Skontosperre;Gesellschaftername;Beteiligtennummer;Identifikationsnummer;Zeichnernummer;"+
		"Postensperre bis;Bezeichnung;Kennzeichen;Festschreibung;Leistungsdatum;Datum Zuord.;Fälligkeit;Generalumkehr;Steuersatz;Land;Abrechnungsreferent;"+
		"BVV-Position;EU-Mitgliedstaat u. UStID (Ursprung);EU-Steuersatz (Ursprung);Abw. Skontokonto", ";")...)
}

func partnerColumns() []string {
	out := strings.Split("Konto;Name (Adressatentyp Unternehmen);Unternehmensgegenstand;Name (Adressatentyp natürl. Person);Vorname (Adressatentyp natürl. Person);"+
		"Name (Adressatentyp keine Angabe);Adressatentyp;Kurzbezeichnung;EU-Land;EU-USt-IdNr.;Anrede;Titel/Akad. Grad;Adelstitel;Namensvorsatz;Adressart;"+
		"Straße;Postfach;Postleitzahl;Ort;Land;Versandzusatz;Adresszusatz;Abweichende Anrede;Abw. Zustellbezeichnung 1;Abw. Zustellbezeichnung 2;"+
		"Kennz. Korrespondenzadresse;Adresse Gültig von;Adresse Gültig bis;Telefon;Bemerkung (Telefon);Telefon Geschäftsleitung;Bemerkung (Telefon GL);E-Mail;"+
		"Bemerkung (E-Mail);Internet;Bemerkung (Internet);Fax;Bemerkung (Fax);Sonstige;Bemerkung (Sonstige)", ";")
	bank := func(from, to int) {
		for i := from; i <= to; i++ {
			for _, c := range []string{"Bankleitzahl %d", "Bankbezeichnung %d", "Bankkonto-Nummer %d", "Länderkennzeichen %d", "IBAN %d", "Leerfeld %d", "SWIFT-Code %d",
				"Abw. Kontoinhaber %d", "Kennz. Haupt-Bankverb. %d", "Bankverb. %d Gültig von", "Bankverb. %d Gültig bis"} {
				out = append(out, fmt.Sprintf(c, i))
			}
		}
	}
	series := func(format string, n int) {
		for i := 1; i <= n; i++ {
			out = append(out, fmt.Sprintf(format, i))
		}
	}
	bank(1, 5)
	out = append(out, strings.Split("Leerfeld 11;Briefanrede;Grußformel;Kundennummer;Steuernummer;Sprache;Ansprechpartner;Vertreter;Sachbearbeiter;Diverse-Konto;"+
		"Ausgabeziel;Währungssteuerung;Kreditlimit (Debitor);Zahlungsbedingung;Fälligkeit in Tagen (Debitor);Skonto in Prozent (Debitor);Kreditoren-Ziel 1 (Tage);"+
		"Kreditoren-Skonto 1 (%);Kreditoren-Ziel 2 (Tage);Kreditoren-Skonto 2 (%);Kreditoren-Ziel 3 Brutto (Tage);Kreditoren-Ziel 4 (Tage);Kreditoren-Skonto 4 (%);"+
		"Kreditoren-Ziel 5 (Tage);Kreditoren-Skonto 5 (%);Mahnung;Kontoauszug;Mahntext;Mahntext 2;Mahntext 3;Kontoauszugstext;Mahnlimit Betrag;Mahnlimit %;"+
		"Zinsberechnung;Mahnzinssatz 1;Mahnzinssatz 2;Mahnzinssatz 3;Lastschrift;Verfahren;Mandantenbank;Zahlungsträger", ";")...)
	series("Indiv. Feld %d", 15)
	out = append(out, strings.Split("Abweichende Anrede (Rechnungsadresse);Adressart (Rechnungsadresse);Straße (Rechnungsadresse);Postfach (Rechnungsadresse);"+
		"Postleitzahl (Rechnungsadresse);Ort (Rechnungsadresse);Land (Rechnungsadresse);Versandzusatz (Rechnungsadresse);Adresszusatz (Rechnungsadresse);"+
		"Abw. Zustellbezeichnung 1 (Rechnungsadresse);Abw. Zustellbezeichnung 2 (Rechnungsadresse);Adresse Gültig von (Rechnungsadresse);"+
		"Adresse Gültig bis (Rechnungsadresse)", ";")...)
	bank(6, 10)
	out = append(out, "Nummer Fremdsystem", "Insolvent")
	series("SEPA-Mandatsreferenz %d", 10)
	return append(out, strings.Split("Verknüpftes OPOS-Konto;Mahnsperre bis;Lastschriftsperre bis;Zahlungssperre bis;Gebührenberechnung;Mahngebühr 1;Mahngebühr 2;"+
		"Mahngebühr 3;Pauschalberechnung;Verzugspauschale 1;Verzugspauschale 2;Verzugspauschale 3;Alternativer Suchname;Status;"+
		"Anschrift manuell geändert (Korrespondenzadresse);Anschrift individuell (Korrespondenzadresse);Anschrift manuell geändert (Rechnungsadresse);"+
		"Anschrift individuell (Rechnungsadresse);Fristberechnung bei Debitor;Mahnfrist 1;Mahnfrist 2;Mahnfrist 3;Letzte Frist", ";")...)
}
