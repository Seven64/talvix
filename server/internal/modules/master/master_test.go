package master_test

import (
	"testing"

	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
	"github.com/talvix/server/internal/txn/txntest"
)

// form zeigt die Partnermaske für eine Rolle und meldet die angelegte Nummer.
type form struct{ role string }

func (f form) Start(*txn.Ctx) (*txn.Screen, error) {
	s := master.PartnerForm(f.role)
	s.Fields[1].Help = master.HelpSupplier
	return s, nil
}

func (f form) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	p, err := master.CreatePartner(c, f.role, in)
	if err != nil {
		return nil, err
	}
	if _, err := master.FindPartner(c, "x", f.role, p.Number); err != nil {
		return nil, err
	}
	other := master.Customer
	if f.role == master.Customer {
		other = master.Supplier
	}
	if _, err := master.FindPartner(c, "x", other, p.Number); err == nil {
		return nil, txn.Errorf("Partner mit falscher Rolle gefunden")
	}
	s, _ := f.Start(c)
	return s.Msg("S", "%s", p.Number), nil
}

func TestPartnerAnlegen(t *testing.T) {
	r := txn.NewRegistry()
	master.Register(r)
	r.Program("LIEF", func() txn.Program { return form{master.Supplier} })
	r.Program("KUND", func() txn.Program { return form{master.Customer} })
	e := txntest.New(t, r)

	d := e.Start("LIEF")
	d.Do("SAVE", map[string]string{"name": " "}, nil).WantError("Name ist Pflicht", "ohne Name")
	d.Do("SAVE", map[string]string{"name": "Muster", "country": "D1"}, nil).WantError("Land", "falsches Land")
	d.Do("SAVE", map[string]string{"name": "Muster", "country": "de", "email": "x"}, nil).WantError("E-Mail", "falsche E-Mail")
	d.Do("SAVE", map[string]string{"name": "Muster", "country": "de", "email": "", "currency": "XXX"}, nil).WantError("Währung", "falsche Währung")
	if got := d.Do("SAVE", map[string]string{"name": "Muster", "country": "de", "currency": "EUR", "city": "Ulm"}, nil).WantOK("anlegen").Msg("S"); got != "100001" {
		t.Errorf("erste Nummer: %s", got)
	}
	if got := e.Start("KUND").Do("SAVE", map[string]string{"name": "Kunde"}, nil).WantOK("Kunde").Msg("S"); got != "200001" {
		t.Errorf("erste Kundennummer: %s", got)
	}
	if v, err := d.Help(master.HelpSupplier, "ulm"); err != nil || len(v) != 1 || v[0].Value != "100001" {
		t.Errorf("Wertehilfe: %v %v", v, err)
	}
	if n := e.Scalar(`SELECT count(*) FROM audit_log WHERE obj_type = 'partner'`); n != "2" {
		t.Errorf("Audit-Einträge: %s", n)
	}

	// Ein anderer Mandant sieht nichts.
	if v, _ := txntest.New(t, r).Start("LIEF").Help(master.HelpSupplier, ""); len(v) != 0 {
		t.Errorf("fremde Lieferanten sichtbar: %v", v)
	}
}
