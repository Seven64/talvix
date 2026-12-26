package api

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestIntegrationKasse(t *testing.T) {
	e := newEnv(t)
	e.grant(e.adminID, "POS", map[string][]string{"transaction/ZKASSE": {"execute"}, "transaction/FB50": {"execute"}})
	tok := e.login("admin", testPassword)
	key := func(scopes string) string {
		r := e.call("POST", "/api/v1/admin/api-keys", tok, `{"name":"kasse","scopes":`+scopes+`}`)
		e.want(r, 201, "", "Key anlegen")
		return r.str("key")
	}
	till := key(`["pos"]`)
	e.exec(`INSERT INTO material (tenant_id, number, barcode, description, type, base_unit, price, currency, created_by, changed_by) VALUES
		($1,'M1','4006381333931','Stift','TRADE','ST',2.50,'EUR','t','t'), ($1,'M2','','Fremd','TRADE','ST',9,'USD','t','t'), ($1,'S1','','Dienst','SERVICE','H',80,'EUR','t','t')`, e.tenantID)

	today := time.Now().Format(time.DateOnly)
	sale := func(receipt, line, payment string) string {
		return `{"register":"K1","receipt":"` + receipt + `","date":"` + today + `","currency":"EUR","lines":[` + line + `],"payments":[` + payment + `]}`
	}
	line, cash := `{"code":"S1","description":"Beratung","quantity":1.5,"gross":"119.00","tax_rate":19}`, `{"method":"cash","amount":119}`

	// Ohne Kontenplan bleibt der Umsatz mit Grund offen; dieselbe Meldung bucht ihn später.
	r := e.call("POST", "/api/v1/pos/sales", till, sale("1", line, cash))
	e.want(r, 201, "", "melden")
	if r.str("status") != "OPEN" || r.str("message") == "" {
		t.Fatalf("ohne Kontenplan: %s", r.raw)
	}
	c := e.dialAuth("admin")
	m := c.request("txn.start", "dialog", map[string]any{"action_code": "FB50"})
	if m = e.input(c, m.Payload["txn_id"], 0, "ACCOUNTS_INIT", nil); m.Op == "error" {
		t.Fatalf("Startkontenplan: %s", m)
	}
	r = e.call("POST", "/api/v1/pos/sales", till, sale("1", line, cash))
	e.want(r, 200, "", "wiederholen")
	if r.str("status") != "POSTED" || !strings.HasSuffix(r.str("gl_document"), today[:4]) || r.str("message") != "" {
		t.Fatalf("Wiederholung: %s", r.raw)
	}
	document := r.str("gl_document")
	if r = e.call("GET", "/api/v1/pos/sales?register=K1&receipt=1", till, ""); r.status != 200 || r.str("gl_document") != document {
		t.Errorf("abfragen: %s", r.raw)
	}
	e.want(e.call("GET", "/api/v1/pos/sales?register=K1&receipt=2", till, ""), 404, "NOT_FOUND", "unbekannter Bon")
	e.want(e.call("POST", "/api/v1/pos/sales", till, sale("1", strings.Replace(line, "1.5", "2", 1), cash)), 409, "POS_RECEIPT_CONFLICT", "anderer Inhalt")

	for what, body := range map[string]string{
		"Summe":      sale("5", line, `{"method":"card","amount":"118.99"}`),
		"Zahlart":    sale("5", line, `{"method":"cheque","amount":119}`),
		"Komma":      sale("5", strings.Replace(line, "119.00", "119,00", 1), cash),
		"Exponent":   sale("5", strings.Replace(line, `"119.00"`, "1.19e2", 1), cash),
		"ohne Menge": sale("5", strings.Replace(line, `"quantity":1.5,`, "", 1), cash),
		"Datum":      strings.Replace(sale("5", line, cash), today, "24.12.2025", 1),
		"Währung":    strings.Replace(sale("5", line, cash), "EUR", "USD", 1),
		"leer":       sale("5", "", ""),
		"Bon":        sale(" ", line, cash),
	} {
		if r := e.call("POST", "/api/v1/pos/sales", till, body); r.status != 422 || r.str("code") != "POS_INVALID_SALE" || r.str("message") == "" {
			t.Errorf("%s: %d %s", what, r.status, r.raw)
		}
	}
	e.want(e.call("POST", "/api/v1/pos/sales", till, `{"bon":1}`), 400, "VALIDATION_INVALID_JSON", "unbekanntes Feld")
	if n := e.count(`SELECT count(*) FROM pos_sale`); n != 1 {
		t.Errorf("%d Umsätze gespeichert", n)
	}

	// Artikelstamm in Seiten.
	r = e.call("GET", "/api/v1/pos/products?limit=2", till, "")
	e.want(r, 200, "", "Artikel")
	if r.str("next") != "M2" || !strings.Contains(r.raw, `{"number":"M1","barcode":"4006381333931","description":"Stift","unit":"ST","net_price":"2.50","stock":"0.000"}`) ||
		!strings.Contains(r.raw, `"net_price":null`) {
		t.Errorf("Artikel: %s", r.raw)
	}
	if r = e.call("GET", "/api/v1/pos/products?limit=2&after=M2", till, ""); r.str("next") != "" || !strings.Contains(r.raw, `"stock":null`) {
		t.Errorf("zweite Seite: %s", r.raw)
	}

	// Rechte: Der Schlüssel einer Kasse öffnet nur diese Schnittstelle und handelt mit den Rechten seines Erstellers.
	e.want(e.call("GET", "/api/v1/auth/verify", till, ""), 403, "AUTHZ_API_KEY_SCOPE", "Kassenschlüssel anderswo")
	e.want(e.call("GET", "/api/v1/admin/users", till, ""), 403, "AUTHZ_API_KEY_SCOPE", "Kassenschlüssel in der Verwaltung")
	e.want(e.call("GET", "/api/v1/pos/products", key(`["scim"]`), ""), 403, "AUTHZ_API_KEY_SCOPE", "falscher Scope")
	e.want(e.call("GET", "/api/v1/pos/products", "", ""), 401, "", "ohne Schlüssel")
	e.addUser("nobody")
	e.want(e.call("GET", "/api/v1/pos/products", e.login("nobody", testPassword), ""), 403, "AUTHZ_DENIED", "ohne Recht")
	other := newEnv(t)
	other.grant(other.adminID, "POS", map[string][]string{"transaction/ZKASSE": {"execute"}})
	other.want(other.call("GET", "/api/v1/pos/sales?register=K1&receipt=1", other.login("admin", testPassword), ""), 404, "NOT_FOUND", "fremder Mandant")
	if err := e.pool.WithTenant(t.Context(), e.tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `UPDATE pos_sale SET gross = 1`)
		return err
	}); err == nil || !strings.Contains(err.Error(), "unveraenderlich") {
		t.Errorf("gebuchter Umsatz änderbar: %v", err)
	}
}
