package connector

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ---------- Generischer REST-Connector (Quelle) + Presets ----------

type restDep struct {
	Base
	defaultURL  string
	defaultAuth string // "bearer" | "basic" | "apikey" | "none"
}

func (r restDep) baseConfig(cfg Config) (string, Config) {
	u := cfg.GetString("url", r.defaultURL)
	auth := cfg.GetObject("auth")
	if len(auth) == 0 && r.defaultAuth != "" && r.defaultAuth != "none" {
		return u, Config{"type": r.defaultAuth}
	}
	return u, auth
}

func applyAuth(req *http.Request, auth Config) error {
	switch auth.GetString("type", "none") {
	case "none", "":
		return nil
	case "bearer", "oauth2_token_env", "oauth2":
		token, err := auth.secretValue("token", "token_env")
		if err != nil {
			return err
		}
		if token == "" {
			return fmt.Errorf("auth: kein Bearer-Token (token/token_env leer)")
		}
		req.Header.Set("Authorization", "Bearer "+token)
	case "basic":
		user := auth.GetString("username", "")
		pw, err := auth.secretValue("password", "password_env")
		if err != nil {
			return err
		}
		req.SetBasicAuth(user, pw)
	case "apikey", "api_key":
		header := auth.GetString("header", "X-Api-Key")
		val, err := auth.secretValue("value", "value_env")
		if err != nil {
			return err
		}
		if val == "" {
			return fmt.Errorf("auth: kein API-Key (value/value_env leer)")
		}
		req.Header.Set(header, val)
	default:
		return fmt.Errorf("auth: unbekannter Typ %q", auth.GetString("type", ""))
	}
	return nil
}

func doREST(ctx context.Context, cfg Config, defaultURL, defaultAuth string) ([]byte, int, error) {
	r := restDep{defaultURL: defaultURL, defaultAuth: defaultAuth}
	rawURL, auth := r.baseConfig(cfg)
	if rawURL == "" {
		return nil, 0, fmt.Errorf("url ist Pflicht")
	}
	method := strings.ToUpper(cfg.GetString("method", "GET"))
	var body io.Reader
	if bm := cfg.GetObject("body"); len(bm) > 0 {
		raw, _ := json.Marshal(bm)
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range cfg.GetObject("headers") {
		if s, ok := v.(string); ok {
			req.Header.Set(k, s)
		}
	}
	if q := cfg.GetObject("query"); len(q) > 0 {
		vals := req.URL.Query()
		for k, v := range q {
			if s, ok := v.(string); ok {
				vals.Set(k, s)
			}
		}
		req.URL.RawQuery = vals.Encode()
	}
	if err := applyAuth(req, auth); err != nil {
		return nil, 0, err
	}
	client := HTTPClient(30 * time.Second)
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	return data, resp.StatusCode, nil
}

func (r restDep) Test(ctx context.Context, cfg Config) error {
	_, status, err := doREST(ctx, cfg, r.defaultURL, r.defaultAuth)
	if err != nil {
		return err
	}
	if status >= 400 {
		return fmt.Errorf("HTTP %d", status)
	}
	return nil
}

func (r restDep) Extract(ctx context.Context, cfg Config, job JobContext) ([]Row, error) {
	data, status, err := doREST(ctx, cfg, r.defaultURL, r.defaultAuth)
	if err != nil {
		return nil, err
	}
	if status >= 400 {
		return nil, fmt.Errorf("HTTP %d: %s", status, strings.TrimSpace(string(data)))
	}
	var raw any
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("json parse: %w", err)
	}
	// OData-Envelope ($value) und übliche Wrapper unterstützen
	if obj, ok := raw.(map[string]any); ok {
		if d, ok2 := obj["d"].(map[string]any); ok2 {
			if results, ok3 := d["results"].([]any); ok3 {
				raw = results
			}
		} else if v, ok2 := obj["value"].([]any); ok2 {
			raw = v
		}
	}
	if arr, ok := extractArray(raw); ok {
		var rows []Row
		for _, item := range arr {
			if o, ok := item.(map[string]any); ok {
				rows = append(rows, Row(o))
			} else {
				rows = append(rows, Row{"value": item})
			}
		}
		return limitRows(rows, jobLimit(job)), nil
	}
	if obj, ok := raw.(map[string]any); ok {
		return limitRows([]Row{Row(obj)}, jobLimit(job)), nil
	}
	return nil, fmt.Errorf("unerwartete Antwortform (erwartet JSON-Array/Objekt)")
}

func restHTTPConnector() restDep {
	return restDep{Base: Base{
		ConnectorID: "rest_http", ConnectorName: "REST/HTTP (generisch)",
		ConnectorDesc: "Generischer REST-Connector (GET/POST, Auth: none/basic/bearer/oauth2_token_env/apikey). Secrets nur per *_env-Referenz.",
		Source:        true,
		ExampleJSON:   `{"url":"https://example.com/api/items","method":"GET","auth":{"type":"bearer","token_env":"TALVIX_CONN_EXAMPLE_TOKEN"}}`,
	}}
}

func preset(id, name, desc, defURL, defAuth, example string) restDep {
	return restDep{
		Base:       Base{ConnectorID: id, ConnectorName: name, ConnectorDesc: desc, Source: true, ExampleJSON: example},
		defaultURL: defURL, defaultAuth: defAuth,
	}
}

func entraPreset() restDep {
	return preset("entra_id", "Microsoft Entra ID (über Graph)",
		"Benutzer aus Microsoft Entra ID per Microsoft Graph lesen (Bearer-Token aus Env).",
		"https://graph.microsoft.com/v1.0/users", "bearer",
		`{"url":"https://graph.microsoft.com/v1.0/users?$select=id,userPrincipalName,displayName","auth":{"type":"bearer","token_env":"TALVIX_CONN_ENTRA_ACCESS_TOKEN"}}`)
}
func msgraphPreset() restDep {
	return preset("msgraph", "Microsoft 365 / Graph",
		"Generischer Microsoft-Graph-Connector (z. B. Benutzer/Gruppen lesen).",
		"https://graph.microsoft.com/v1.0/users", "bearer",
		`{"url":"https://graph.microsoft.com/v1.0/groups","auth":{"type":"bearer","token_env":"TALVIX_CONN_GRAPH_ACCESS_TOKEN"}}`)
}
func keycloakPreset() restDep {
	return preset("keycloak", "Keycloak (Admin-API)",
		"Benutzer aus Keycloak per Admin-REST lesen (Service-Account-Token).",
		"https://keycloak.example/auth/admin/realms/demo/users", "bearer",
		`{"url":"https://keycloak.example/auth/admin/realms/demo/users","auth":{"type":"bearer","token_env":"TALVIX_CONN_KEYCLOAK_ADMIN_TOKEN"}}`)
}
func oktaPreset() restDep {
	return preset("okta", "Okta",
		"Benutzer aus Okta per API lesen (SSWS-Token im Header).",
		"https://demo.okta.com/api/v1/users", "",
		`{"url":"https://demo.okta.com/api/v1/users","auth":{"type":"apikey","header":"Authorization","value_env":"TALVIX_CONN_OKTA_API_TOKEN"}}`)
}
func googleWSAPreset() restDep {
	return preset("google_workspace", "Google Workspace",
		"Benutzer aus Google Workspace per Admin-SDK lesen (OAuth2-Token aus Env).",
		"https://admin.googleapis.com/admin/directory/v1/users", "bearer",
		`{"url":"https://admin.googleapis.com/admin/directory/v1/users","auth":{"type":"bearer","token_env":"TALVIX_CONN_GOOGLE_ACCESS_TOKEN"}}`)
}
func jiraPreset() restDep {
	return preset("jira", "Atlassian Jira (REST)",
		"Issues per Jira-REST-Suche lesen (POST mit JQL).",
		"https://demo.atlassian.net/rest/api/3/search", "basic",
		`{"url":"https://demo.atlassian.net/rest/api/3/search","method":"POST","body":{"jql":"ORDER BY created DESC","maxResults":100},"auth":{"type":"basic","username":"svc@example.com","password_env":"TALVIX_CONN_JIRA_API_TOKEN"}}`)
}
func servicenowPreset() restDep {
	return preset("servicenow", "ServiceNow (REST)",
		"Datensätze per ServiceNow Table-API lesen.",
		"https://demo.service-now.com/api/now/table/incident", "basic",
		`{"url":"https://demo.service-now.com/api/now/table/incident?sysparm_limit=100","auth":{"type":"basic","username":"svc","password_env":"TALVIX_CONN_SNOW_PASSWORD"}}`)
}
func salesforcePreset() restDep {
	return preset("salesforce", "Salesforce (SOQL-Query)",
		"Datensätze per Salesforce SOQL-REST-Abfrage lesen.",
		"https://demo.my.salesforce.com/services/data/v59.0/query", "bearer",
		`{"url":"https://demo.my.salesforce.com/services/data/v59.0/query?q=SELECT+Id,Name+FROM+Account","auth":{"type":"bearer","token_env":"TALVIX_CONN_SF_ACCESS_TOKEN"}}`)
}
func hubspotPreset() restDep {
	return preset("hubspot", "HubSpot (CRM-API)",
		"Kontakte aus HubSpot lesen (Private-App-Token).",
		"https://api.hubapi.com/crm/v3/objects/contacts", "bearer",
		`{"url":"https://api.hubapi.com/crm/v3/objects/contacts?limit=100","auth":{"type":"bearer","token_env":"TALVIX_CONN_HUBSPOT_TOKEN"}}`)
}
func sapODataConnector() restDep {
	return preset("sap_odata", "SAP OData",
		"SAP-OData-Entitäten lesen (Basic-Auth, User per Env-Passwort). Antwort wird als OData-JSON (d.results/value) geparst.",
		"https://sap.example/sap/opu/odata/sap/API_BUSINESS_PARTNER/A_BusinessPartner?$top=100", "basic",
		`{"url":"https://sap.example/sap/opu/odata/sap/API_BUSINESS_PARTNER/A_BusinessPartner?$top=100","auth":{"type":"basic","username":"svc","password_env":"TALVIX_CONN_SAP_PASSWORD"},"headers":{"Accept":"application/json"}}`)
}

// ---------- Webhook-Out (Sink) ----------

type webhookOutConnector struct{ Base }

func newWebhookOutConnector() webhookOutConnector {
	return webhookOutConnector{Base: Base{
		ConnectorID: "webhook_out", ConnectorName: "Webhook (Ausgang)",
		ConnectorDesc: "Zeilen als JSON an eine URL senden (X-Talvix-Signature = HMAC bei secret_env).",
		Sink:          true,
		ExampleJSON:   `{"url":"https://example.com/hook","secret_env":"TALVIX_CONN_WEBHOOK_SECRET","event":"connector.export"}`,
	}}
}

func signPayload(secret string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

func (c webhookOutConnector) Test(ctx context.Context, cfg Config) error {
	_, err := c.Push(ctx, cfg, []Row{{"test": true}})
	return err
}

func (c webhookOutConnector) Push(ctx context.Context, cfg Config, rows []Row) (int, error) {
	u := cfg.GetString("url", "")
	if u == "" {
		return 0, fmt.Errorf("url ist Pflicht")
	}
	event := cfg.GetString("event", "connector.export")
	payload, _ := json.Marshal(map[string]any{"event": event, "rows": rows})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(payload))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Talvix-Event", event)
	if envName := cfg.GetString("secret_env", ""); envName != "" {
		secret, err := LookupSecretEnv(envName)
		if err != nil {
			return 0, err // nie still unsigniert senden
		}
		req.Header.Set("X-Talvix-Signature", "sha256="+signPayload(secret, payload))
	}
	resp, err := HTTPClient(15 * time.Second).Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode >= 400 {
		return 0, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return len(rows), nil
}

// ---------- SAP-Bridge (RFC/BAPI über HTTP-Bridge) ----------

type sapBridgeConnector struct{ Base }

func newSAPBridgeConnector() sapBridgeConnector {
	return sapBridgeConnector{Base: Base{
		ConnectorID: "sap_rfc_bridge", ConnectorName: "SAP RFC/BAPI (Bridge)",
		ConnectorDesc: "Aufruf eines SAP-Funktionsbausteins über eine HTTP-Bridge (z. B. gorfc-basiert). Extract: Funktionsname+Parameter → rows; Push: Zeilen an push_function.",
		Source:        true, Sink: true,
		ExampleJSON: `{"url":"https://bridge.example/rfc/call","function":"Z_TALVIX_GET","push_function":"Z_TALVIX_POST","auth":{"type":"bearer","token_env":"TALVIX_CONN_SAP_BRIDGE_TOKEN"},"params":{"IV_WERKS":"1000"}}`,
	}}
}

func (c sapBridgeConnector) call(ctx context.Context, cfg Config, fn string, payload any) ([]byte, int, error) {
	u := cfg.GetString("url", "")
	if u == "" {
		return nil, 0, fmt.Errorf("url ist Pflicht")
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	_ = fn
	if err := applyAuth(req, cfg.GetObject("auth")); err != nil {
		return nil, 0, err
	}
	resp, err := HTTPClient(30 * time.Second).Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	return data, resp.StatusCode, nil
}

func (c sapBridgeConnector) Test(ctx context.Context, cfg Config) error {
	_, status, err := c.call(ctx, cfg, "PING", map[string]any{"function": "PING"})
	if err != nil {
		return err
	}
	if status >= 400 {
		return fmt.Errorf("HTTP %d", status)
	}
	return nil
}

func (c sapBridgeConnector) Extract(ctx context.Context, cfg Config, job JobContext) ([]Row, error) {
	fn := cfg.GetString("function", "Z_TALVIX_GET")
	params := cfg.GetObject("params")
	data, status, err := c.call(ctx, cfg, fn, map[string]any{"function": fn, "params": params})
	if err != nil {
		return nil, err
	}
	if status >= 400 {
		return nil, fmt.Errorf("HTTP %d: %s", status, strings.TrimSpace(string(data)))
	}
	var raw any
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("bridge json: %w", err)
	}
	if arr, ok := extractArray(raw); ok {
		var rows []Row
		for _, item := range arr {
			if o, ok := item.(map[string]any); ok {
				rows = append(rows, Row(o))
			}
		}
		return limitRows(rows, jobLimit(job)), nil
	}
	return nil, fmt.Errorf("bridge: Antwort ohne rows-Array")
}

func (c sapBridgeConnector) Push(ctx context.Context, cfg Config, rows []Row) (int, error) {
	fn := cfg.GetString("push_function", "Z_TALVIX_POST")
	data, status, err := c.call(ctx, cfg, fn, map[string]any{"function": fn, "rows": rows})
	if err != nil {
		return 0, err
	}
	if status >= 400 {
		return 0, fmt.Errorf("HTTP %d: %s", status, strings.TrimSpace(string(data)))
	}
	var resp struct {
		Written *int `json:"written"`
	}
	if json.Unmarshal(data, &resp) == nil && resp.Written != nil {
		return *resp.Written, nil
	}
	return len(rows), nil
}

// ---------- SCIM-Out (Sink: Benutzer an SCIM-Endpunkt) ----------

type scimOutConnector struct{ Base }

func newSCIMOutConnector() scimOutConnector {
	return scimOutConnector{Base: Base{
		ConnectorID: "scim_out", ConnectorName: "SCIM 2.0 (Ausgang)",
		ConnectorDesc: "Benutzer-Zeilen als SCIM-2.0-Users an einen IdP provisionieren (userName aus userName/username/uid).",
		Sink:          true,
		ExampleJSON:   `{"url":"https://idp.example/scim/v2","auth":{"type":"bearer","token_env":"TALVIX_CONN_SCIM_TOKEN"}}`,
	}}
}

func (c scimOutConnector) Test(ctx context.Context, cfg Config) error {
	base := strings.TrimRight(cfg.GetString("url", ""), "/")
	if base == "" {
		return fmt.Errorf("url ist Pflicht")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/Users?startIndex=1&count=1", nil)
	if err != nil {
		return err
	}
	if err := applyAuth(req, cfg.GetObject("auth")); err != nil {
		return err
	}
	resp, err := HTTPClient(15 * time.Second).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

func (c scimOutConnector) Push(ctx context.Context, cfg Config, rows []Row) (int, error) {
	base := strings.TrimRight(cfg.GetString("url", ""), "/")
	if base == "" {
		return 0, fmt.Errorf("url ist Pflicht")
	}
	written := 0
	for _, row := range rows {
		username := firstString(row, "userName", "username", "uid", "id")
		if username == "" {
			continue
		}
		payload := map[string]any{
			"schemas":  []string{"urn:ietf:params:scim:schemas:core:2.0"},
			"userName": username,
			"active":   true,
		}
		if dn := firstString(row, "displayName", "cn", "name"); dn != "" {
			payload["displayName"] = dn
		}
		if mail := firstString(row, "mail", "email"); mail != "" {
			payload["emails"] = []map[string]any{{"value": mail, "primary": true}}
		}
		body, _ := json.Marshal(payload)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/Users", bytes.NewReader(body))
		if err != nil {
			return written, err
		}
		req.Header.Set("Content-Type", "application/scim+json")
		if err := applyAuth(req, cfg.GetObject("auth")); err != nil {
			return written, err
		}
		u, _ := url.Parse(base)
		_ = u
		resp, err := HTTPClient(15 * time.Second).Do(req)
		if err != nil {
			return written, err
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode >= 400 {
			return written, fmt.Errorf("SCIM POST %s: HTTP %d", username, resp.StatusCode)
		}
		written++
	}
	return written, nil
}

func firstString(row Row, keys ...string) string {
	for _, k := range keys {
		if v, ok := row[k].(string); ok && v != "" {
			return v
		}
	}
	return ""
}
