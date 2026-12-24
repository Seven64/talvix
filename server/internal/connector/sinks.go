package connector

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/smtp"
	"sort"
	"strings"
	"time"
)

// ---------- CSV-Datei (Sink) ----------

type csvSinkConnector struct{ Base }

func newCSVSinkConnector() csvSinkConnector {
	return csvSinkConnector{Base: Base{
		ConnectorID: "sink_csv", ConnectorName: "CSV-Datei (Export)",
		ConnectorDesc: "Zeilen als CSV in eine Datei unterhalb TALVIX_IMPORT_DIR schreiben.",
		Sink:          true,
		ExampleJSON:   `{"path":"export/report.csv"}`,
	}}
}

func rowsToCSV(rows []Row) ([]byte, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	// Spaltenreihenfolge: Reihenfolge der ersten Zeile, dann übrige Schlüssel sortiert.
	var cols []string
	seen := map[string]bool{}
	for k := range rows[0] {
		cols = append(cols, k)
		seen[k] = true
	}
	var extra []string
	for _, r := range rows {
		for k := range r {
			if !seen[k] {
				extra = append(extra, k)
				seen[k] = true
			}
		}
	}
	sort.Strings(extra)
	cols = append(cols, extra...)

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write(cols); err != nil {
		return nil, err
	}
	for _, r := range rows {
		record := make([]string, len(cols))
		for i, c := range cols {
			record[i] = fmt.Sprintf("%v", r[c])
		}
		if err := w.Write(record); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

func (c csvSinkConnector) Test(ctx context.Context, cfg Config) error {
	_, err := resolveInputPath(cfg.GetString("path", "test.csv"))
	return err
}

func (c csvSinkConnector) Push(ctx context.Context, cfg Config, rows []Row) (int, error) {
	p := cfg.GetString("path", "")
	if p == "" {
		return 0, fmt.Errorf("path ist Pflicht")
	}
	data, err := rowsToCSV(rows)
	if err != nil {
		return 0, err
	}
	if err := writeImportFile(p, data); err != nil {
		return 0, err
	}
	return len(rows), nil
}

// ---------- HTTP-POST (Sink) ----------

type httpPostSinkConnector struct{ Base }

func newHTTPPostSinkConnector() httpPostSinkConnector {
	return httpPostSinkConnector{Base: Base{
		ConnectorID: "sink_http_post", ConnectorName: "HTTP-POST (Export)",
		ConnectorDesc: "Zeilen als JSON {\"rows\":[...]} per POST an eine URL senden (Auth wie rest_http).",
		Sink:          true,
		ExampleJSON:   `{"url":"https://example.com/ingest","auth":{"type":"bearer","token_env":"TALVIX_CONN_INGEST_TOKEN"}}`,
	}}
}

func (c httpPostSinkConnector) Test(ctx context.Context, cfg Config) error {
	_, err := c.Push(ctx, cfg, []Row{{"test": true}})
	return err
}

func (c httpPostSinkConnector) Push(ctx context.Context, cfg Config, rows []Row) (int, error) {
	u := cfg.GetString("url", "")
	if u == "" {
		return 0, fmt.Errorf("url ist Pflicht")
	}
	body, _ := json.Marshal(map[string]any{"rows": rows})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if err := applyAuth(req, cfg.GetObject("auth")); err != nil {
		return 0, err
	}
	resp, err := HTTPClient(30 * time.Second).Do(req)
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

// ---------- Syslog/SIEM (Sink, UDP) ----------

type syslogSinkConnector struct{ Base }

func newSyslogSinkConnector() syslogSinkConnector {
	return syslogSinkConnector{Base: Base{
		ConnectorID: "sink_syslog", ConnectorName: "Syslog/SIEM (UDP)",
		ConnectorDesc: "Jede Zeile als Syslog-Nachricht (RFC 5424-ähnlich) per UDP an ein SIEM senden.",
		Sink:          true,
		ExampleJSON:   `{"host":"siem.example:514"}`,
	}}
}

func (c syslogSinkConnector) Test(ctx context.Context, cfg Config) error {
	conn, err := net.DialTimeout("udp", cfg.GetString("host", ""), 5*time.Second)
	if err != nil {
		return err
	}
	return conn.Close()
}

func (c syslogSinkConnector) Push(ctx context.Context, cfg Config, rows []Row) (int, error) {
	host := cfg.GetString("host", "")
	if host == "" {
		return 0, fmt.Errorf("host ist Pflicht (host:port)")
	}
	conn, err := net.DialTimeout("udp", host, 10*time.Second)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	written := 0
	for _, row := range rows {
		raw, _ := json.Marshal(row)
		line := fmt.Sprintf("<%d>1 %s talvix connector %s - - %s", 134, time.Now().UTC().Format(time.RFC3339), cfg.GetString("app", "talvix"), string(raw))
		if _, err := conn.Write([]byte(line)); err != nil {
			return written, err
		}
		written++
	}
	return written, nil
}

// ---------- SMTP (Sink) ----------

type smtpSinkConnector struct{ Base }

func newSMTPSinkConnector() smtpSinkConnector {
	return smtpSinkConnector{Base: Base{
		ConnectorID: "smtp_send", ConnectorName: "E-Mail (SMTP)",
		ConnectorDesc: "Zeilen als CSV im E-Mail-Body versenden (Passwort nur per password_env).",
		Sink:          true,
		ExampleJSON:   `{"host":"mail.example:587","from":"talvix@example.com","to":"ops@example.com","username":"svc","password_env":"TALVIX_CONN_SMTP_PASSWORD","subject":"TALVIX Export"}`,
	}}
}

func (c smtpSinkConnector) Test(ctx context.Context, cfg Config) error {
	host := cfg.GetString("host", "")
	if host == "" {
		return fmt.Errorf("host ist Pflicht")
	}
	conn, err := net.DialTimeout("tcp", host, 10*time.Second)
	if err != nil {
		return err
	}
	return conn.Close()
}

func (c smtpSinkConnector) Push(ctx context.Context, cfg Config, rows []Row) (int, error) {
	host := cfg.GetString("host", "")
	from := cfg.GetString("from", "")
	to := cfg.GetString("to", "")
	if host == "" || from == "" || to == "" {
		return 0, fmt.Errorf("host, from und to sind Pflicht")
	}
	data, err := rowsToCSV(rows)
	if err != nil {
		return 0, err
	}
	subject := cfg.GetString("subject", "TALVIX Export")
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nContent-Type: text/csv; charset=utf-8\r\n\r\n%s", from, to, subject, string(data))
	var auth smtp.Auth
	if user := cfg.GetString("username", ""); user != "" {
		pw, err := cfg.secretValue("password", "password_env")
		if err != nil {
			return 0, err
		}
		hostOnly, _, _ := net.SplitHostPort(host)
		auth = smtp.PlainAuth("", user, pw, hostOnly)
	}
	if err := smtp.SendMail(host, auth, from, []string{to}, []byte(msg)); err != nil {
		return 0, err
	}
	return len(rows), nil
}

// ---------- S3 (Sink, SigV4 mit Stdlib) ----------

type s3SinkConnector struct{ Base }

func newS3SinkConnector() s3SinkConnector {
	return s3SinkConnector{Base: Base{
		ConnectorID: "sink_s3", ConnectorName: "S3-kompatibel (Export)",
		ConnectorDesc: "Zeilen als CSV-Objekt in einen S3-kompatiblen Speicher schreiben (SigV4, Keys per *_env).",
		Sink:          true,
		ExampleJSON:   `{"endpoint":"https://s3.example.com","bucket":"talvix-export","key":"report.csv","region":"eu-central-1","access_key_env":"TALVIX_CONN_S3_ACCESS_KEY","secret_key_env":"TALVIX_CONN_S3_SECRET_KEY"}`,
	}}
}

func (c s3SinkConnector) Test(ctx context.Context, cfg Config) error {
	if cfg.GetString("bucket", "") == "" || cfg.GetString("endpoint", "") == "" {
		return fmt.Errorf("bucket und endpoint sind Pflicht")
	}
	return nil
}

func (c s3SinkConnector) Push(ctx context.Context, cfg Config, rows []Row) (int, error) {
	endpoint := strings.TrimRight(cfg.GetString("endpoint", ""), "/")
	bucket := cfg.GetString("bucket", "")
	key := cfg.GetString("key", "export.csv")
	region := cfg.GetString("region", "us-east-1")
	access, err := cfg.secretValue("access_key", "access_key_env")
	if err != nil {
		return 0, err
	}
	secret, err := cfg.secretValue("secret", "secret_key_env")
	if err != nil {
		return 0, err
	}
	if endpoint == "" || bucket == "" || access == "" || secret == "" {
		return 0, fmt.Errorf("endpoint, bucket, access_key_env und secret_key_env sind Pflicht")
	}
	data, err := rowsToCSV(rows)
	if err != nil {
		return 0, err
	}
	url := fmt.Sprintf("%s/%s/%s", endpoint, bucket, key)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(data))
	if err != nil {
		return 0, err
	}
	now := time.Now().UTC()
	req.Header.Set("X-Amz-Date", now.Format("20060102T150405Z"))
	req.Header.Set("X-Amz-Content-Sha256", hexSHA256(data))
	signS3Request(req, access, secret, region, now)
	resp, err := HTTPClient(30 * time.Second).Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode >= 300 {
		return 0, fmt.Errorf("S3 PUT HTTP %d", resp.StatusCode)
	}
	return len(rows), nil
}

func hexSHA256(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// signS3Request signiert einen Request minimal nach AWS SigV4 (PUT mit Body-Hash).
func signS3Request(req *http.Request, access, secret, region string, now time.Time) {
	payloadHash := req.Header.Get("X-Amz-Content-Sha256")
	canonicalURI := req.URL.EscapedPath()
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	canonicalHeaders := fmt.Sprintf("host:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n",
		req.URL.Host, payloadHash, req.Header.Get("X-Amz-Date"))
	canonicalRequest := strings.Join([]string{
		req.Method, canonicalURI, req.URL.RawQuery, canonicalHeaders, signedHeaders, payloadHash,
	}, "\n")
	dateStamp := now.Format("20060102")
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256", now.Format("20060102T150405Z"), scope, hexSHA256([]byte(canonicalRequest)),
	}, "\n")
	kDate := hmacSHA256([]byte("AWS4"+secret), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, "s3")
	kSigning := hmacSHA256(kService, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(kSigning, stringToSign))
	req.Header.Set("Authorization", fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		access, scope, signedHeaders, signature))
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

// ---------- Excel (Sink, minimal XLSX writer) ----------

type excelSinkConnector struct{ Base }

func newExcelSinkConnector() excelSinkConnector {
	return excelSinkConnector{Base: Base{
		ConnectorID: "sink_excel", ConnectorName: "Excel-Datei (Export)",
		ConnectorDesc: "Zeilen als XLSX (erste Tabelle, Inline-Strings) in eine Datei unterhalb TALVIX_IMPORT_DIR schreiben.",
		Sink:          true,
		ExampleJSON:   `{"path":"export/report.xlsx"}`,
	}}
}

func xmlEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func rowsToXLSX(rows []Row) ([]byte, error) {
	var cols []string
	seen := map[string]bool{}
	for _, r := range rows {
		for k := range r {
			if !seen[k] {
				cols = append(cols, k)
				seen[k] = true
			}
		}
	}
	sort.Strings(cols)
	var sheet strings.Builder
	sheet.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	rowXML := func(values []string, rowNum int) {
		sheet.WriteString(fmt.Sprintf(`<row r="%d">`, rowNum))
		for i, v := range values {
			colLetters := columnLetters(i + 1)
			sheet.WriteString(fmt.Sprintf(`<c r="%s%d" t="inlineStr"><is><t>%s</t></is></c>`, colLetters, rowNum, xmlEscape(v)))
		}
		sheet.WriteString(`</row>`)
	}
	rowXML(cols, 1)
	for i, r := range rows {
		vals := make([]string, len(cols))
		for j, c := range cols {
			vals[j] = fmt.Sprintf("%v", r[c])
		}
		rowXML(vals, i+2)
	}
	sheet.WriteString(`</sheetData></worksheet>`)

	contentTypes := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>`
	rels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`
	workbook := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Daten" sheetId="1" r:id="rId1"/></sheets></workbook>`
	wbRels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	parts := map[string]string{
		"[Content_Types].xml":        contentTypes,
		"_rels/.rels":                rels,
		"xl/workbook.xml":            workbook,
		"xl/_rels/workbook.xml.rels": wbRels,
		"xl/worksheets/sheet1.xml":   sheet.String(),
	}
	// Deterministische Reihenfolge
	names := []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/_rels/workbook.xml.rels", "xl/worksheets/sheet1.xml"}
	for _, name := range names {
		w, err := zw.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write([]byte(parts[name])); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func columnLetters(n int) string {
	letters := ""
	for n > 0 {
		n--
		letters = string(rune('A'+n%26)) + letters
		n /= 26
	}
	return letters
}

func (c excelSinkConnector) Test(ctx context.Context, cfg Config) error {
	_, err := resolveInputPath(cfg.GetString("path", "test.xlsx"))
	return err
}

func (c excelSinkConnector) Push(ctx context.Context, cfg Config, rows []Row) (int, error) {
	p := cfg.GetString("path", "")
	if p == "" {
		return 0, fmt.Errorf("path ist Pflicht")
	}
	data, err := rowsToXLSX(rows)
	if err != nil {
		return 0, err
	}
	if err := writeImportFile(p, data); err != nil {
		return 0, err
	}
	return len(rows), nil
}
