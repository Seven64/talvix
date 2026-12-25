package master

import "testing"

// Die Übernahme schreibt mit eigenem INSERT. Kommt ein Feld zu partnerData hinzu, muss es
// auch in InsertImport stehen, sonst ginge der Wert aus der Datei still verloren.
func TestImportKenntAlleFelder(t *testing.T) {
	if n := len(partnerData{}.snapshot()); n != 15 {
		t.Errorf("partnerData hat %d Felder: InsertImport in import.go anpassen, dann diese Zahl", n)
	}
}
