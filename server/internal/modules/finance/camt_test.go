package finance

import (
	"strings"
	"testing"
	"unicode/utf8"
)

const camtHead = `<?xml version="1.0" encoding="ISO-8859-1"?><Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.08"><BkToCstmrStmt><Stmt><Acct><Id><IBAN>DE02 1203 0000 0000 2020 51</IBAN></Id></Acct>`
const camtTail = `</Stmt></BkToCstmrStmt></Document>`

func camtNtry(amount, side, inner string) string {
	return `<Ntry><Amt Ccy="EUR">` + amount + `</Amt><CdtDbtInd>` + side + `</CdtDbtInd><Sts><Cd>BOOK</Cd></Sts><BookgDt><Dt>2026-12-01</Dt></BookgDt>` + inner + `</Ntry>`
}

func TestCAMTLesen(t *testing.T) {
	tx := func(amount, name string) string {
		return `<TxDtls><Refs><EndToEndId>NOTPROVIDED</EndToEndId></Refs><Amt Ccy="EUR">` + amount + `</Amt><RltdPties><Dbtr><Pty><Nm>` + name + `</Nm></Pty></Dbtr></RltdPties></TxDtls>`
	}
	st, err := parseStatement("\ufeff " + camtHead +
		camtNtry("119.00", "CRDT", `<NtryDtls><TxDtls><Refs><EndToEndId>E-1</EndToEndId></Refs><RltdPties><Dbtr><Nm>Müller &amp; Söhne</Nm></Dbtr></RltdPties><RmtInf><Ustrd>Rechnung 90000</Ustrd><Ustrd>00001</Ustrd></RmtInf></TxDtls></NtryDtls>`) +
		camtNtry("12.5", "DBIT", `<AddtlNtryInf>Kontoführung`+"\n\u202e"+`Dezember</AddtlNtryInf>`) +
		camtNtry("30.00", "CRDT", `<NtryDtls>`+tx("10.00", "A")+tx("20.00", "B")+`</NtryDtls>`) +
		camtNtry("31.00", "CRDT", `<NtryDtls>`+tx("10.00", "A")+tx("20.00", "B")+`</NtryDtls>`) +
		camtNtry("5.00", "CRDT", "") + camtNtry("5.00", "CRDT", "") +
		strings.Replace(camtNtry("7.00", "CRDT", ""), "<Cd>BOOK</Cd>", "PDNG", 1) +
		strings.Replace(camtNtry("8.00000", "CRDT", ""), "<Cd>BOOK</Cd>", "BOOK", 1) + camtTail + "\n")
	if err != nil {
		t.Fatal(err)
	}
	if st.IBAN != "DE02120300000000202051" || st.Skipped != 1 || len(st.Lines) != 8 {
		t.Fatalf("IBAN %s, übersprungen %d, %d Umsätze", st.IBAN, st.Skipped, len(st.Lines))
	}
	for i, want := range []int64{11900, -1250, 1000, 2000, 3100, 500, 500, 800} {
		if st.Lines[i].Amount != want {
			t.Errorf("Umsatz %d: %d statt %d", i, st.Lines[i].Amount, want)
		}
	}
	if l := st.Lines[0]; l.Party != "Müller & Söhne" || l.Purpose != "Rechnung 90000 00001" || l.Reference != "E-1" {
		t.Errorf("Einzelheiten: %+v", l)
	}
	if st.Lines[1].Purpose != "Kontoführung Dezember" || st.Lines[2].Party != "A" || st.Lines[2].Reference != "" {
		t.Errorf("Texte: %+v %+v", st.Lines[1], st.Lines[2])
	}
	keys := map[string]bool{}
	for _, l := range st.Lines {
		keys[l.Key] = true
	}
	if len(keys) != 8 {
		t.Errorf("%d verschiedene Schlüssel", len(keys))
	}
}

func TestCAMTAblehnen(t *testing.T) {
	ok := camtNtry("1.00", "CRDT", "")
	for name, text := range map[string]string{
		"leer": "", "kein XML": "hallo", "anderes Dokument": `<html/>`, "abgeschnitten": camtHead + ok,
		"DTD":                `<!DOCTYPE Document [<!ENTITY x SYSTEM "file:///etc/passwd">]>` + camtHead[strings.Index(camtHead, "<Document"):] + ok + camtTail,
		"unbekannte Entität": camtHead + camtNtry("1.00", "CRDT", `<AddtlNtryInf>&x;</AddtlNtryInf>`) + camtTail,
		"zweites Dokument":   camtHead + ok + camtTail + `<Document/>`,
		"ohne IBAN":          strings.Replace(camtHead, "DE02 1203 0000 0000 2020 51", "", 1) + ok + camtTail,
		"zwei Konten":        camtHead + ok + `</Stmt><Stmt><Acct><Id><IBAN>DE02120300000000202052</IBAN></Id></Acct>` + camtTail,
		"negativer Betrag":   camtHead + camtNtry("-1.00", "CRDT", "") + camtTail,
		"halbe Cent":         camtHead + camtNtry("1.005", "CRDT", "") + camtTail,
		"zu groß":            camtHead + camtNtry("99999999999999999999", "CRDT", "") + camtTail,
		"ohne Richtung":      camtHead + camtNtry("1.00", "", "") + camtTail,
		"ungültiges Datum":   camtHead + strings.Replace(ok, "2026-12-01", "2026-13-01", 1) + camtTail,
		"ungültige Währung":  camtHead + strings.Replace(ok, `"EUR"`, `"E'R"`, 1) + camtTail,
	} {
		if st, err := parseStatement(text); err == nil {
			t.Errorf("%s: angenommen, %+v", name, st)
		}
	}
}

func TestMentions(t *testing.T) {
	for _, tc := range []struct {
		text, key string
		want      bool
	}{
		{"Rechnung 9000000001 vom 1.12.", "9000000001", true}, {"RG9000000001", "9000000001", true}, {"90000 00001 danke", "9000000001", true},
		{"9000000001,9000000002", "9000000002", true}, {"9000000001 9000000002", "9000000002", true}, {"19000000001", "9000000001", false},
		{"90000000012", "9000000001", false}, {"re-2026/17", "RE-2026/17", true}, {"RE-2026/170", "RE-2026/17", false}, {"x", "", false},
	} {
		if got := mentions(tc.text, tc.key); got != tc.want {
			t.Errorf("%q in %q: %v", tc.key, tc.text, got)
		}
	}
}

func FuzzCAMT(f *testing.F) {
	f.Add(camtHead + camtNtry("1.00", "CRDT", "") + camtTail)
	f.Fuzz(func(t *testing.T, text string) {
		st, err := parseStatement(text)
		if err != nil {
			return
		}
		for _, l := range st.Lines {
			if s := l.Party + l.Purpose + l.Reference + l.PartyIBAN + l.Currency; l.Amount == 0 || strings.ContainsRune(s, 0) || !utf8.ValidString(s) {
				t.Errorf("Umsatz %+v", l)
			}
		}
	})
}
