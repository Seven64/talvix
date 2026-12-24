package master_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
	"github.com/talvix/server/internal/txn/txntest"
)

func TestPartnerPflegen(t *testing.T) {
	r := txn.NewRegistry()
	master.Register(r)
	r.Program("LIEF", func() txn.Program { return form{master.Supplier} })
	e := txntest.New(t, r)
	e.Start("LIEF").Do("SAVE", map[string]string{"name": "Muster", "net_days": "30", "discount_days": "10", "discount_rate": "2,5"}, nil).WantOK("anlegen")

	d := e.Start("BP")
	if len(d.Table("partners").Rows) != 0 {
		t.Error("Lieferant erscheint bei den Kunden")
	}
	d.Do("EXECUTE", map[string]string{"role": "SUPPLIER", "search": "must"}, nil).WantOK("suchen").Pick("partners", 0)
	if d.Field("net_days") != "30" || d.Field("discount_rate") != "2,50" || d.Field("blocked") != "N" {
		t.Fatalf("Maske: %+v", d.S.Fields)
	}
	other := e.Start("BP").Do("EXECUTE", map[string]string{"role": "SUPPLIER"}, nil).Pick("partners", 0)
	valid := map[string]string{"name": "Muster", "net_days": "30", "discount_days": "10", "discount_rate": "2,5", "blocked": "N"}
	for field, tc := range map[string][2]string{"net_days": {"366", "höchstens 365"}, "discount_days": {"31", "nicht länger"},
		"discount_rate": {"100", "kleiner als 100"}, "blocked": {"X", "aus der Liste"}, "name": {"", "Pflicht"}} {
		in := maps.Clone(valid) // die Maske behält abgelehnte Werte
		in[field] = tc[0]
		d.Do("SAVE", in, nil).WantError(tc[1], field)
	}
	valid["blocked"] = "J"
	d.Do("ENTER", valid, nil).WantOK("prüfen")
	if e.Scalar(`SELECT blocked FROM partner`) != "false" {
		t.Error("ENTER hat gesichert")
	}
	d.Do("SAVE", map[string]string{"blocked": "J", "city": "Ulm"}, nil).WantOK("sichern")
	if !strings.Contains(d.Msg("S"), "100001 gesichert") || !strings.Contains(d.Field("changed"), "tester") {
		t.Errorf("Meldung %q, geändert %q", d.Msg("S"), d.Field("changed"))
	}
	other.Do("SAVE", map[string]string{"city": "Bonn"}, nil).WantError("inzwischen geändert", "veralteter Stand")
	if got := e.Scalar(`SELECT city || version FROM partner`); got != "Ulm2" {
		t.Errorf("Stand %s", got)
	}
	d.Do("SAVE", map[string]string{"blocked": "N"}, nil).WantOK("zweites Sichern")
	if n := e.Scalar(`SELECT count(*) FROM audit_log WHERE obj_type = 'partner' AND action = 'update'`); n != "2" {
		t.Errorf("Audit: %s", n)
	}
	d.Do("BACK", nil, nil).WantOK("zurück")
	if d.S.ID != "BP.1" || len(d.Table("partners").Rows) != 1 {
		t.Errorf("Maske %s", d.S.ID)
	}
}
