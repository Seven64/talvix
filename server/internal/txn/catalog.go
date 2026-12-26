package txn

import "strings"

// CatalogEntry beschreibt eine Transaktion für Menü und Command Bar.
type CatalogEntry struct {
	Code  string // registrierter Code; Berechtigungen und Sperren laufen immer darauf
	Own   string // eigener Code (DOMÄNE.OBJEKT.LFD)
	Title string
	Group string
}

// catalog ist die einzige Stelle mit der Zuordnung der Codes. Einträge ohne
// registriertes Programm erscheinen nicht. MM.PUR.001 ist in Seeds und bootstrap
// als eigenständiger Code vergeben, deshalb beginnen Bestellungen bei 010.
var catalog = []CatalogEntry{
	{"ME21N", "MM.PUR.010", "Bestellung anlegen", "Einkauf"},
	{"ME22N", "MM.PUR.020", "Bestellung ändern", "Einkauf"},
	{"ME23N", "MM.PUR.030", "Bestellung anzeigen", "Einkauf"},
	{"MM01", "MM.MAT.010", "Material anlegen", "Material"},
	{"MM02", "MM.MAT.020", "Material ändern", "Material"},
	{"MM03", "MM.MAT.030", "Material anzeigen", "Material"},
	{"ZLABEL", "MM.MAT.040", "Etiketten drucken", "Material"},
	{"MIGO", "MM.BEW.010", "Wareneingang", "Bestand"},
	{"MMBE", "MM.BST.010", "Bestandsübersicht", "Bestand"},
	{"MB51", "MM.BEW.020", "Materialbewegungen", "Bestand"},
	{"ZSCAN", "MM.BEW.030", "Ware scannen", "Bestand"},
	{"MB1C", "MM.BEW.040", "Wareneingang ohne Bestellung", "Bestand"},
	{"MB1A", "MM.BEW.050", "Warenausgang ohne Auftrag", "Bestand"},
	{"VA01", "SD.AUF.010", "Kundenauftrag anlegen", "Vertrieb"},
	{"VA02", "SD.AUF.020", "Kundenauftrag ändern", "Vertrieb"},
	{"VA03", "SD.AUF.030", "Kundenauftrag anzeigen", "Vertrieb"},
	{"VL01N", "SD.LIE.010", "Warenausgang", "Vertrieb"},
	{"VF01", "SD.FAK.010", "Faktura", "Vertrieb"},
	{"ZKASSE", "SD.KAS.010", "Kassenumsätze", "Vertrieb"},
	{"FB50", "FI.BEL.010", "Sachkontenbeleg erfassen", "Buchhaltung"},
	{"FBL3N", "FI.KTO.010", "Kontensalden", "Buchhaltung"},
	{"MIRO", "FI.REC.010", "Eingangsrechnung", "Buchhaltung"},
	{"FBL5N", "FI.OPS.010", "Offene Posten Kunden", "Buchhaltung"},
	{"FBL1N", "FI.OPS.020", "Offene Posten Lieferanten", "Buchhaltung"},
	{"F-28", "FI.ZAH.010", "Zahlungseingang buchen", "Buchhaltung"},
	{"F150", "FI.MAH.010", "Mahnlauf", "Buchhaltung"},
	{"FF_5", "FI.BNK.010", "Kontoauszug einlesen", "Buchhaltung"},
	{"F-53", "FI.ZAH.020", "Zahlungsausgang buchen", "Buchhaltung"},
	{"OB52", "FI.PER.010", "Buchungsperioden pflegen", "Buchhaltung"},
	{"BP", "MD.PAR.010", "Geschäftspartner pflegen", "Verwaltung"},
	{"FC10", "FI.BIL.010", "Bilanz und GuV", "Buchhaltung"},
	{"FAGLGVTR", "FI.ABS.010", "Jahresabschluss", "Buchhaltung"},
	{"OBY6", "MD.FIR.010", "Firmenprofil pflegen", "Verwaltung"},
	{"FTXP", "FI.STK.010", "Steuerkennzeichen zuordnen", "Buchhaltung"},
	{"ZDATEV", "FI.DAT.010", "DATEV-Export", "Buchhaltung"},
	{"ZGOBD", "FI.PRF.010", "Prüferexport (GoBD)", "Buchhaltung"},
	{"FOTV", "FI.UST.010", "Umsatzsteuer-Voranmeldung", "Buchhaltung"},
	{"SU01", "SY.BEN.010", "Benutzer pflegen", "Verwaltung"},
	{"ME11", "MM.PRS.010", "Einkaufspreise pflegen", "Einkauf"},
	{"ME13", "MM.PRS.030", "Einkaufspreise anzeigen", "Einkauf"},
	{"VK11", "SD.PRS.010", "Verkaufspreise pflegen", "Vertrieb"},
	{"VK13", "SD.PRS.030", "Verkaufspreise anzeigen", "Vertrieb"},
	{"ZRET", "SD.RET.010", "Retoureneingang", "Vertrieb"},
	{"CS01", "PP.STL.010", "Stückliste anlegen", "Fertigung"},
	{"CS02", "PP.STL.020", "Stückliste ändern", "Fertigung"},
	{"CS03", "PP.STL.030", "Stückliste anzeigen", "Fertigung"},
	{"CO01", "PP.AUF.010", "Fertigungsauftrag anlegen", "Fertigung"},
	{"CO02", "PP.AUF.020", "Fertigungsauftrag ändern", "Fertigung"},
	{"CO03", "PP.AUF.030", "Fertigungsauftrag anzeigen", "Fertigung"},
	{"CO11N", "PP.RUE.010", "Fertigungsauftrag rückmelden", "Fertigung"},
	{"ZIMPORT", "SY.IMP.010", "Datenübernahme", "Verwaltung"},
}

func lookup(code string) (CatalogEntry, bool) {
	for _, e := range catalog {
		if e.Code == code || e.Own == code {
			return e, true
		}
	}
	return CatalogEntry{}, false
}

// Catalog liefert die Einträge aller registrierten Programme in Menüreihenfolge.
func (r *Registry) Catalog() []CatalogEntry {
	var out []CatalogEntry
	for _, e := range catalog {
		if r.Has(e.Code) {
			out = append(out, e)
		}
	}
	return out
}

// Resolve übersetzt einen eingegebenen Code in den registrierten. Mit ownOnly
// gelten die vertrauten Kürzel als unbekannt (ok = false). Codes außerhalb von
// Katalog und Registry bleiben unverändert.
func (r *Registry) Resolve(code string, ownOnly bool) (resolved string, ok bool) {
	e, found := lookup(code)
	if ownOnly && code != e.Own && (found || r.Has(code)) {
		return "", false
	}
	if found {
		return e.Code, true
	}
	return code, true
}

// WithOwnID liefert die Maske mit eigenem Code in der Masken-ID (MM02.1 →
// MM.MAT.020.1). Das Original bleibt unverändert, es gehört dem Programm.
func (s *Screen) WithOwnID() *Screen {
	code, rest, _ := strings.Cut(s.ID, ".")
	e, found := lookup(code)
	if !found {
		return s
	}
	view := *s
	view.ID = e.Own + "." + rest
	return &view
}
