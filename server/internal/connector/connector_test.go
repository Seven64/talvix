package connector

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestParseCSV(t *testing.T) {
	rows, err := parseCSV([]byte("id;name\n1;Alpha\n2;Beta\n"), ";", true)
	if err != nil || len(rows) != 2 || rows[0]["name"] != "Alpha" || rows[1]["id"] != "2" {
		t.Fatalf("csv: %v %v", rows, err)
	}
	rows, _ = parseCSV([]byte("a,b\n"), ",", false)
	if len(rows) != 1 || rows[0]["col1"] != "a" {
		t.Fatalf("csv ohne Header: %v", rows)
	}
}

func TestParseJSONRowsVariants(t *testing.T) {
	for _, doc := range []string{
		`[{"id":1},{"id":2}]`,
		`{"rows":[{"id":1},{"id":2}]}`,
		`{"items":[{"id":1},{"id":2}]}`,
		`{"value":[{"id":1},{"id":2}]}`,
	} {
		rows, err := parseJSONRows([]byte(doc))
		if err != nil || len(rows) != 2 {
			t.Fatalf("%s → %v %v", doc, rows, err)
		}
	}
}

func TestParseXMLRows(t *testing.T) {
	doc := `<root><row><id>1</id><name>Alpha</name></row><row id="2"><name>Beta</name></row></root>`
	rows, err := parseXMLRows([]byte(doc), "row")
	if err != nil || len(rows) != 2 || rows[0]["name"] != "Alpha" || rows[1]["id"] != "2" {
		t.Fatalf("xml: %v %v", rows, err)
	}
}

func TestParseLDIF(t *testing.T) {
	doc := "dn: cn=demo,ou=users\ncn: demo\nmail: demo@example.com\nmail: d2@example.com\n\ndn: cn=viewer,ou=users\ncn: viewer\n"
	rows, err := parseLDIF([]byte(doc))
	if err != nil || len(rows) != 2 || rows[0]["cn"] != "demo" || rows[1]["dn"] != "cn=viewer,ou=users" {
		t.Fatalf("ldif: %v %v", rows, err)
	}
}

func TestParseIDoc(t *testing.T) {
	doc := "HEAD|DOCNUM=100|BUKRS=1000\nITEM|MATNR=M-1|MENGE=5\nHEAD|DOCNUM=200|BUKRS=2000\n"
	rows := parseIDoc([]byte(doc), "HEAD")
	if len(rows) != 2 || rows[0]["DOCNUM"] != "100" || rows[1]["BUKRS"] != "2000" {
		t.Fatalf("idoc: %v", rows)
	}
}

func TestXLSXRoundtrip(t *testing.T) {
	rows := []Row{{"id": "1", "name": "Alpha"}, {"id": "2", "name": "Beta"}}
	data, err := rowsToXLSX(rows)
	if err != nil {
		t.Fatal(err)
	}
	back, err := parseXLSX(data, true)
	if err != nil || len(back) != 2 || back[0]["name"] != "Alpha" || back[1]["id"] != "2" {
		t.Fatalf("xlsx roundtrip: %v %v", back, err)
	}
}

func TestApplyMappingAndLimit(t *testing.T) {
	rows := []Row{{"a": "1", "b": "2"}, {"a": "3", "b": "4"}}
	mapped := ApplyMapping(rows, map[string]string{"x": "a"}, 1)
	if len(mapped) != 1 || mapped[0]["x"] != "1" || len(mapped[0]) != 1 {
		t.Fatalf("mapping: %v", mapped)
	}
}

func TestSecretRules(t *testing.T) {
	plainKey := Config{"api_key": "klartext"}
	if !ContainsPlaintextSecret(plainKey) {
		t.Fatal("Klartext api_key muss erkannt werden")
	}
	nested := Config{"nested": Config{"token": "abc"}}
	if !ContainsPlaintextSecret(nested) {
		t.Fatal("verschachteltes Klartext-Token muss erkannt werden")
	}
	tokenEnv := Config{"token_env": "MY_TOKEN"}
	if ContainsPlaintextSecret(tokenEnv) {
		t.Fatal("token_env (Name) darf kein Fehler sein")
	}
	envRef := Config{"password": map[string]any{"$env": "PW"}}
	if ContainsPlaintextSecret(envRef) {
		t.Fatal("$env-Referenz darf kein Fehler sein")
	}
	t.Setenv("TALVIX_CONN_MY_SECRET", "geheim")
	secretCfg := Config{"password": map[string]any{"$env": "TALVIX_CONN_MY_SECRET"}}
	resolved, err := secretCfg.ResolveSecrets()
	if err != nil || resolved["password"] != "geheim" {
		t.Fatalf("resolve: %v %v", resolved, err)
	}
	missingCfg := Config{"password": map[string]any{"$env": "TALVIX_CONN_NICHT_GESETZT_XYZ"}}
	if _, err := missingCfg.ResolveSecrets(); err == nil {
		t.Fatal("fehlende Env-Referenz muss Fehler geben")
	}
}

func TestInputPathGuard(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TALVIX_IMPORT_DIR", dir)
	if _, err := resolveInputPath("demo.csv"); err != nil {
		t.Fatalf("relativer Pfad ok erwartet: %v", err)
	}
	if _, err := resolveInputPath("../outside.csv"); err == nil {
		t.Fatal("Pfad-Breakout muss abgelehnt werden")
	}
	abs := filepath.Join(dir, "x.csv")
	if _, err := resolveInputPath(abs); err != nil {
		t.Fatalf("absoluter Pfad innerhalb ok erwartet: %v", err)
	}
	other := filepath.Join(os.TempDir(), "sapops-outside.csv")
	if _, err := resolveInputPath(other); err == nil {
		t.Fatal("absoluter Pfad außerhalb muss abgelehnt werden")
	}
}

func TestRESTConnector(t *testing.T) {
	var gotAuth, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotQuery = r.URL.Query().Get("q")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"value":[{"id":1,"name":"A"},{"id":2,"name":"B"}]}`))
	}))
	defer srv.Close()
	t.Setenv("TALVIX_CONN_TEST_TOKEN", "sekret123")
	c, ok := DefaultRegistry.Get("rest_http")
	if !ok {
		t.Fatal("rest_http fehlt in Registry")
	}
	cfg := Config{
		"url":   srv.URL + "/items",
		"auth":  Config{"type": "bearer", "token_env": "TALVIX_CONN_TEST_TOKEN"},
		"query": Config{"q": "x"},
	}
	resolved, _ := cfg.ResolveSecrets()
	rows, err := c.Extract(context.Background(), resolved, JobContext{})
	if err != nil || len(rows) != 2 {
		t.Fatalf("extract: %v %v", rows, err)
	}
	if gotAuth != "Bearer sekret123" || gotQuery != "x" {
		t.Fatalf("auth/query falsch: auth=%q q=%q", gotAuth, gotQuery)
	}
	if err := c.Test(context.Background(), resolved); err != nil {
		t.Fatalf("test: %v", err)
	}
}

func TestRegistryCompleteness(t *testing.T) {
	want := []string{
		"file_csv", "file_json", "file_xml", "file_xlsx", "file_ldif", "file_idoc",
		"rest_http", "webhook_out", "sap_rfc_bridge", "sap_odata",
		"db_postgres", "db_sqlite", "db_mysql", "db_mssql", "db_oracle", "db_odbc",
		"directory_ldap", "scim_out",
		"sink_csv", "sink_http_post", "sink_syslog", "smtp_send", "sink_s3", "sink_excel",
		"sftp", "smb", "imap", "mqtt",
		"entra_id", "keycloak", "okta", "google_workspace", "msgraph", "jira", "servicenow", "salesforce", "hubspot",
	}
	for _, id := range want {
		c, ok := DefaultRegistry.Get(id)
		if !ok {
			t.Errorf("connector %s fehlt", id)
			continue
		}
		if c.Name() == "" || c.ExampleConfig() == "" {
			t.Errorf("connector %s ohne Name/Example", id)
		}
		var js any
		if err := json.Unmarshal([]byte(c.ExampleConfig()), &js); err != nil {
			t.Errorf("connector %s Example kein JSON: %v", id, err)
		}
	}
}

func TestStubConnectorsReportNotSupported(t *testing.T) {
	for _, id := range []string{"db_mysql", "sftp", "mqtt"} {
		c, _ := DefaultRegistry.Get(id)
		if err := c.Test(context.Background(), Config{}); err == nil {
			t.Errorf("%s muss ErrNotSupported liefern", id)
		}
	}
}

func TestSecretEnvPrefix(t *testing.T) {
	t.Setenv("TALVIX_DB_DSN", "geheim")
	for _, name := range []string{"TALVIX_DB_DSN", "PATH", "", "TALVIX_CONN_", "talvix_conn_x"} {
		if v, err := LookupSecretEnv(name); err == nil {
			t.Errorf("%q darf nicht auflösbar sein (%d Zeichen)", name, len(v))
		}
	}
	nested := Config{"target": map[string]any{"config": map[string]any{"auth": map[string]any{"token_env": "TALVIX_DB_DSN"}}}}
	if ValidateSecretRefs(nested) == nil {
		t.Error("verschachtelte Referenz muss abgelehnt werden")
	}
	for _, c := range DefaultRegistry.All() {
		var cfg map[string]any
		if err := json.Unmarshal([]byte(c.ExampleConfig()), &cfg); err != nil {
			t.Fatal(err)
		}
		if err := ValidateSecretRefs(cfg); err != nil {
			t.Errorf("Beispiel von %s ist selbst ungültig: %v", c.ID(), err)
		}
	}
}

func TestImportDirPflichtUndSymlink(t *testing.T) {
	t.Setenv("TALVIX_IMPORT_DIR", "")
	if _, err := readImportFile("go.mod"); err == nil {
		t.Fatal("ohne TALVIX_IMPORT_DIR dürfen keine Dateien lesbar sein")
	}
	dir, outside := t.TempDir(), t.TempDir()
	t.Setenv("TALVIX_IMPORT_DIR", dir)
	if err := writeImportFile("a.csv", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if b, err := readImportFile("a.csv"); err != nil || string(b) != "x" {
		t.Fatalf("lesen: %q %v", b, err)
	}
	if err := os.WriteFile(filepath.Join(outside, "geheim"), []byte("s"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Skipf("Symlinks nicht verfügbar: %v", err)
	}
	if _, err := readImportFile("link/geheim"); err == nil {
		t.Fatal("Symlink aus dem Import-Verzeichnis heraus muss scheitern")
	}
}

func TestOutboundAddr(t *testing.T) {
	for addr, ok := range map[string]bool{
		"169.254.169.254:80": false, "[fe80::1]:80": false, "[::ffff:169.254.169.254]:80": false,
		"0.0.0.0:80": false, "[fd00:ec2::254]:80": false, "192.168.1.10:443": true, "93.184.216.34:443": true,
	} {
		if err := checkOutboundAddr(addr); (err == nil) != ok {
			t.Errorf("%s: err=%v, erlaubt erwartet: %v", addr, err, ok)
		}
	}
}
