package master_test

import (
	"testing"

	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
	"github.com/talvix/server/internal/txn/txntest"
)

func TestFirmenprofil(t *testing.T) {
	r := txn.NewRegistry()
	master.Register(r)
	e := txntest.New(t, r)
	first, second := e.Start("OBY6"), e.Start("OBY6")
	for field, bad := range map[string]string{"name": "", "country": "D1", "vat_id": "DE12", "iban": "DE03120300000000202051", "bic": "X", "elster_number": "2888112345678", "contact_email": "x"} {
		in := map[string]string{"name": "Firma", "country": "DE", field: bad}
		e.Start("OBY6").Do("SAVE", in, nil).WantError("", field)
	}
	first.Do("ENTER", map[string]string{"name": "Firma"}, nil).WantOK("prüfen")
	if e.Scalar(`SELECT count(*) FROM company_profile`) != "0" {
		t.Error("ENTER hat gesichert")
	}
	first.Do("SAVE", map[string]string{"name": "Firma", "iban": "de02 1203 0000 0000 2020 51"}, nil).WantOK("anlegen")
	if first.Field("iban") != "DE02120300000000202051" {
		t.Errorf("IBAN %s", first.Field("iban"))
	}
	second.Do("SAVE", map[string]string{"name": "Andere"}, nil).WantError("inzwischen geändert", "gleichzeitig")
	first.Do("SAVE", map[string]string{"name": "Firma 2"}, nil).WantOK("ändern")
	if got := e.Scalar(`SELECT string_agg(action || ' ' || (new_value->>'name'), ', ' ORDER BY id) FROM audit_log WHERE obj_type = 'company_profile'`); got != "create Firma, update Firma 2" {
		t.Errorf("Audit: %s", got)
	}
}

func TestPersonenkonto(t *testing.T) {
	r := txn.NewRegistry()
	master.Register(r)
	r.Program("LIEF", func() txn.Program { return form{master.Supplier} })
	e := txntest.New(t, r)
	create := func(in map[string]string) *txntest.Dialog {
		t.Helper()
		in["name"] = "Muster"
		return e.Start("LIEF").Do("SAVE", in, nil)
	}
	account := func() string { return e.Scalar(`SELECT datev_account FROM partner ORDER BY created_at DESC LIMIT 1`) }
	create(map[string]string{}).WantOK("automatisch")
	if account() != "70000" {
		t.Errorf("Konto %s", account())
	}
	create(map[string]string{"datev_account": "70001"}).WantOK("von Hand")
	create(map[string]string{}).WantOK("überspringt vergebene")
	if account() != "70002" {
		t.Errorf("Konto %s", account())
	}
	create(map[string]string{"datev_account": "70001"}).WantError("schon vergeben", "doppelt")
	create(map[string]string{"datev_account": "10000"}).WantError("70000 bis 99999", "falscher Kreis")
	create(map[string]string{"vat_id": "DE1"}).WantError("USt-IdNr.", "USt-IdNr.")
	d := e.Start("BP").Do("EXECUTE", map[string]string{"role": "SUPPLIER"}, nil).Pick("partners", 0)
	d.Do("SAVE", map[string]string{"datev_account": "80000", "vat_id": "at u12345678", "buyer_reference": "R"}, nil).WantOK("ändern")
	if got := e.Scalar(`SELECT vat_id || buyer_reference FROM partner WHERE datev_account = '80000'`); got != "ATU12345678R" {
		t.Errorf("Stand %s", got)
	}
}
