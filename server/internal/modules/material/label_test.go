package material_test

import (
	"bytes"
	"strings"
	"testing"
)

func TestEtiketten(t *testing.T) {
	e := newEnv(t)
	d := anlegen(e, fields{"number": "M1", "description": "Schraube", "barcode": "4006381333931"})
	d.Do("LABEL", nil, nil).WantOK("nach dem Anlegen")
	want(t, "Material", d.Table("items").Rows[0][0], "M1")
	want(t, "zurück", d.Do("BACK", nil, nil).WantOK("zurück").S.ID, "MM01.1")
	anlegen(e, fields{"number": "TEIL-2", "description": strings.Repeat("Sehr lange Bezeichnung ", 3)})
	anlegen(e, fields{"number": "LANG", "description": "Langer Barcode", "barcode": strings.Repeat("ABCD-", 8)})

	d = e.Start("ZLABEL")
	d.Do("PRINT", nil, nil).WantError("mindestens ein Material", "leer")
	d.Do("ENTER", fields{"scan": "4006381333931"}, nil).WantOK("Barcode")
	d.Do("ENTER", fields{"scan": "M1"}, nil).WantOK("noch einmal")
	d.Do("ENTER", fields{"scan": "teil-2", "size": "99012"}, nil).WantOK("Nummer")
	want(t, "Liste", d.Table("items").Rows[0][3]+d.Table("items").Rows[1][3]+d.Table("items").Rows[1][2], "21TEIL-2")
	d.Do("ENTER", fields{"scan": "gibtesnicht"}, nil).WantError("gibt es kein Material", "unbekannt")
	d.Do("PRINT", fields{"scan": ""}, nil).WantOK("drucken")
	want(t, "Meldung", d.Msg("S"), "3 Etiketten erzeugt. Beim Drucken 100 % und das Etikett DYMO 99012, 89 × 36 mm wählen")
	pdf := d.File(0)
	if pdf.Mime != "application/pdf" || !bytes.Contains(pdf.Content, []byte("/Count 3")) || !bytes.Contains(pdf.Content, []byte("[0 0 252.28 102.05]")) {
		t.Errorf("%s: %s", pdf.Mime, pdf.Content[:min(len(pdf.Content), 900)])
	}
	want(t, "Format bleibt", d.Field("size"), "99012")

	rows := func(count string) map[string][][]string {
		return map[string][][]string{"items": {{"LANG", "", "", count}}}
	}
	d.Do("PRINT", fields{"size": "11355"}, rows("1")).WantError("zu lang für dieses Etikett", "schmales Etikett")
	d.Do("PRINT", fields{"size": "99012"}, rows("501")).WantError("Höchstens 500", "zu viele")
	d.Do("PRINT", fields{"size": "99012"}, rows("0")).WantError("mindestens ein Material", "Anzahl 0")
	d.Do("PRINT", fields{"size": "99012"}, rows("1")).WantOK("langer Code")

	d = e.Start("MM03").Do("ENTER", fields{"number": "M1"}, nil).Do("LABEL", nil, nil).WantOK("aus MM03")
	want(t, "Maske", d.S.ID, "ZLABEL.1")
	want(t, "zurück zum Material", d.Do("BACK", nil, nil).WantOK("zurück").Field("description"), "Schraube")

	user := e.AddUser("ohne")
	e.Grant(user, "transaction", "MM03", "execute")
	d = e.StartAs(user, "MM03").Do("ENTER", fields{"number": "M1"}, nil).WantOK("anzeigen")
	d.Do("LABEL", nil, nil).WantError("nicht verfügbar", "ohne Recht")
}
