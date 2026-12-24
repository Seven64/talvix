// Package connector stellt die Plugin-artige Connector-Schnittstelle bereit:
// Registry, Konfiguration (Secrets nur als {"$env":"NAME"}-Referenzen),
// Zeilen-Mapping und die eingebauten Connectoren (Dateien, REST, DB, Sink-Ziele).
package connector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ErrNotSupported kennzeichnet Connectoren/Operationen, die im aktuellen
// Build nicht aktiviert sind (z. B. native DB-Treiber) — mit Begründung.
var ErrNotSupported = errors.New("connector: in diesem Build nicht unterstützt")

// Row ist ein Datensatz als Feldmap (JSON-kompatibel).
type Row map[string]any

// Config ist die Connector-Konfiguration (JSON-Objekt aus der DB).
// Secret-Werte stehen ausschließlich als {"$env":"VAR_NAME"} und werden
// bei der Ausführung über ResolveSecrets aufgelöst — niemals im Klartext.
type Config map[string]any

// FromJSON parst ein JSON-Objekt.
func FromJSON(raw json.RawMessage) (Config, error) {
	if len(raw) == 0 {
		return Config{}, nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	if m == nil {
		m = map[string]any{}
	}
	return Config(m), nil
}

// GetString liest einen String-Wert mit Default.
func (c Config) GetString(key, def string) string {
	if v, ok := c[key].(string); ok && v != "" {
		return v
	}
	return def
}

// GetBool liest einen Bool-Wert mit Default.
func (c Config) GetBool(key string, def bool) bool {
	if v, ok := c[key].(bool); ok {
		return v
	}
	return def
}

// GetInt liest einen Zahl-Wert (JSON number) mit Default.
func (c Config) GetInt(key string, def int) int {
	switch v := c[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case json.Number:
		n, _ := v.Int64()
		return int(n)
	}
	return def
}

// GetObject liest ein verschachteltes Objekt.
func (c Config) GetObject(key string) Config {
	switch v := c[key].(type) {
	case map[string]any:
		return Config(v)
	case Config:
		return v
	}
	return Config{}
}

// SecretEnvPrefix ist Pflicht für alle Umgebungsvariablen, auf die Connectoren
// und Webhooks verweisen dürfen. Ohne diese Grenze könnte ein Mandanten-Admin
// Server-Geheimnisse (TALVIX_DB_DSN, TALVIX_MFA_SECRET …) auslesen lassen.
const SecretEnvPrefix = "TALVIX_CONN_"

// CheckSecretEnvName prüft, ob ein Variablenname referenziert werden darf.
func CheckSecretEnvName(name string) error {
	if !strings.HasPrefix(name, SecretEnvPrefix) || len(name) == len(SecretEnvPrefix) {
		return fmt.Errorf("Umgebungsvariable %q ist nicht erlaubt: Name muss mit %s beginnen", name, SecretEnvPrefix)
	}
	return nil
}

// LookupSecretEnv löst eine erlaubte Umgebungsvariable auf. Nicht erlaubte,
// fehlende und leere Variablen sind ein Fehler (kein stiller Fallback).
func LookupSecretEnv(name string) (string, error) {
	if err := CheckSecretEnvName(name); err != nil {
		return "", err
	}
	val := os.Getenv(name)
	if val == "" {
		return "", fmt.Errorf("Umgebungsvariable %s ist nicht gesetzt (Secret-Referenz)", name)
	}
	return val, nil
}

// secretValue liest key direkt oder über die Referenz envKey.
func (c Config) secretValue(key, envKey string) (string, error) {
	if v := c.GetString(key, ""); v != "" {
		return v, nil
	}
	if name := c.GetString(envKey, ""); name != "" {
		return LookupSecretEnv(name)
	}
	return "", nil
}

// ValidateSecretRefs prüft rekursiv alle Secret-Referenzen einer Konfiguration.
func ValidateSecretRefs(v any) error {
	switch t := v.(type) {
	case Config:
		return ValidateSecretRefs(map[string]any(t))
	case map[string]any:
		for k, val := range t {
			if s, ok := val.(string); ok && s != "" && (k == "$env" || strings.HasSuffix(strings.ToLower(k), "_env")) {
				if err := CheckSecretEnvName(s); err != nil {
					return err
				}
			}
			if err := ValidateSecretRefs(val); err != nil {
				return err
			}
		}
	case []any:
		for _, val := range t {
			if err := ValidateSecretRefs(val); err != nil {
				return err
			}
		}
	}
	return nil
}

// ResolveSecrets ersetzt {"$env":"NAME"}-Objekte rekursiv durch den
// Umgebungswert. Fehlende Variablen sind ein Fehler (kein stiller Fallback).
func (c Config) ResolveSecrets() (Config, error) {
	out, err := resolveValue(map[string]any(c))
	if err != nil {
		return nil, err
	}
	return Config(out.(map[string]any)), nil
}

func resolveValue(v any) (any, error) {
	switch t := v.(type) {
	case Config:
		return resolveValue(map[string]any(t))
	case map[string]any:
		if envName, ok := t["$env"].(string); ok && len(t) == 1 {
			val, err := LookupSecretEnv(envName)
			if err != nil {
				return nil, err
			}
			return val, nil
		}
		out := make(map[string]any, len(t))
		for k, val := range t {
			rv, err := resolveValue(val)
			if err != nil {
				return nil, err
			}
			out[k] = rv
		}
		return out, nil
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			rv, err := resolveValue(val)
			if err != nil {
				return nil, err
			}
			out[i] = rv
		}
		return out, nil
	default:
		return v, nil
	}
}

// ContainsPlaintextSecret prüft rekursiv, ob ein Config-Schlüssel mit
// Secret-Verdacht einen Klartext-Wert enthält (statt $env-Referenz).
// Schlüssel mit Suffix _env (z. B. password_env) sind Namen, keine Werte.
func ContainsPlaintextSecret(v any) bool {
	switch t := v.(type) {
	case Config:
		return ContainsPlaintextSecret(map[string]any(t))
	case map[string]any:
		if _, isRef := t["$env"]; isRef {
			return false // Referenzobjekt
		}
		for k, val := range t {
			lk := strings.ToLower(k)
			if strings.HasSuffix(lk, "_env") {
				continue
			}
			if isSecretKey(lk) {
				if s, ok := val.(string); ok && s != "" {
					return true
				}
			}
			if ContainsPlaintextSecret(val) {
				return true
			}
		}
	case []any:
		for _, val := range t {
			if ContainsPlaintextSecret(val) {
				return true
			}
		}
	}
	return false
}

func isSecretKey(lowerKey string) bool {
	for _, frag := range []string{"password", "secret", "token", "api_key", "apikey", "access_key", "private_key", "client_secret"} {
		if strings.Contains(lowerKey, frag) {
			return true
		}
	}
	return false
}

// JobContext beschreibt einen Lauf.
type JobContext struct {
	DryRun  bool
	Limit   int // 0 = Default (10000)
	Mapping map[string]string
}

// Result ist das Lauf-Ergebnis eines Connectors.
type Result struct {
	RowsSeen    int      `json:"rows_seen"`
	RowsWritten int      `json:"rows_written"`
	Messages    []string `json:"messages,omitempty"`
	Preview     []Row    `json:"preview,omitempty"`
}

// Connector ist die Plugin-Schnittstelle. Extract liest Zeilen (Quelle),
// Push schreibt Zeilen (Ziel); nicht unterstützte Richtungen liefern
// ErrNotSupported. Test prüft die Verbindung ohne Datenfluss.
type Connector interface {
	ID() string
	Name() string
	Description() string
	IsSource() bool
	IsSink() bool
	ExampleConfig() string
	Test(ctx context.Context, cfg Config) error
	Extract(ctx context.Context, cfg Config, job JobContext) ([]Row, error)
	Push(ctx context.Context, cfg Config, rows []Row) (int, error)
}

// Base erfüllt die Metadaten-Felder für konkrete Connectoren.
type Base struct {
	ConnectorID   string
	ConnectorName string
	ConnectorDesc string
	Source, Sink  bool
	ExampleJSON   string
}

func (b Base) ID() string            { return b.ConnectorID }
func (b Base) Name() string          { return b.ConnectorName }
func (b Base) Description() string   { return b.ConnectorDesc }
func (b Base) IsSource() bool        { return b.Source }
func (b Base) IsSink() bool          { return b.Sink }
func (b Base) ExampleConfig() string { return b.ExampleJSON }
func (b Base) Test(context.Context, Config) error {
	return fmt.Errorf("%w: Test nicht implementiert für %s", ErrNotSupported, b.ConnectorID)
}
func (b Base) Extract(context.Context, Config, JobContext) ([]Row, error) {
	return nil, fmt.Errorf("%w: kein Import für %s", ErrNotSupported, b.ConnectorID)
}
func (b Base) Push(context.Context, Config, []Row) (int, error) {
	return 0, fmt.Errorf("%w: kein Export für %s", ErrNotSupported, b.ConnectorID)
}

// Registry hält alle eingebauten Connectoren nach ID.
type Registry struct {
	connectors map[string]Connector
}

func NewRegistry() *Registry { return &Registry{connectors: map[string]Connector{}} }

// Register trägt einen Connector ein (Duplikate sind ein Programmierfehler).
func (r *Registry) Register(c Connector) {
	if _, exists := r.connectors[c.ID()]; exists {
		panic("connector: doppelte ID " + c.ID())
	}
	r.connectors[c.ID()] = c
}

// Get liefert einen Connector per ID.
func (r *Registry) Get(id string) (Connector, bool) {
	c, ok := r.connectors[id]
	return c, ok
}

// All liefert alle Connectoren, sortiert nach ID.
func (r *Registry) All() []Connector {
	out := make([]Connector, 0, len(r.connectors))
	for _, c := range r.connectors {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID() < out[j].ID() })
	return out
}

// DefaultRegistry ist die globale Registry der eingebauten Connectoren.
var DefaultRegistry = NewRegistry()

func registerAll() {
	for _, c := range []Connector{
		newCSVFileConnector(), newJSONFileConnector(), newXMLFileConnector(), newXLSXFileConnector(),
		newLDIFFileConnector(), newIDocFileConnector(),
		restHTTPConnector(), newWebhookOutConnector(), newSAPBridgeConnector(), sapODataConnector(),
		newPostgresConnector(), sqliteStubConnector(), mysqlStubConnector(), mssqlStubConnector(),
		oracleStubConnector(), odbcStubConnector(),
		newLDAPConnector(), newSCIMOutConnector(),
		newCSVSinkConnector(), newHTTPPostSinkConnector(), newSyslogSinkConnector(), newSMTPSinkConnector(),
		newS3SinkConnector(), newExcelSinkConnector(),
		sftpStubConnector(), smbStubConnector(), imapStubConnector(), mqttStubConnector(),
		entraPreset(), keycloakPreset(), oktaPreset(), googleWSAPreset(),
		msgraphPreset(), jiraPreset(), servicenowPreset(), salesforcePreset(), hubspotPreset(),
	} {
		DefaultRegistry.Register(c)
	}
}

func init() { registerAll() }

// ApplyMapping transformiert Zeilen gemäß Mapping (Ziel → Quelle).
// Leeres Mapping = Zeilen unverändert (abgesehen von der Limit-Anwendung).
func ApplyMapping(rows []Row, mapping map[string]string, limit int) []Row {
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	if len(mapping) == 0 {
		return rows
	}
	out := make([]Row, 0, len(rows))
	for _, row := range rows {
		mapped := Row{}
		for target, source := range mapping {
			if v, ok := row[source]; ok {
				mapped[target] = v
			}
		}
		out = append(out, mapped)
	}
	return out
}

// importBaseDir ist das Basisverzeichnis für Datei-Connectoren
// (Env TALVIX_IMPORT_DIR). Bewusst ohne Default: Das Arbeitsverzeichnis des
// Servers enthält .env und die Migrationen.
func importBaseDir() (string, error) {
	d := os.Getenv("TALVIX_IMPORT_DIR")
	if d == "" {
		return "", fmt.Errorf("Datei-Connectoren sind deaktiviert: TALVIX_IMPORT_DIR ist nicht gesetzt")
	}
	return filepath.Abs(d)
}

// resolveInputPath löst einen konfigurierten Pfad sicher unter dem
// Basisverzeichnis auf (kein Ausbruch per ".." oder absolute Pfade). Gegen
// Symlinks schützen readImportFile/writeImportFile (os.Root).
func resolveInputPath(p string) (string, error) {
	base, err := importBaseDir()
	if err != nil {
		return "", err
	}
	cleaned := filepath.Clean(p)
	full := cleaned
	if !filepath.IsAbs(cleaned) {
		full = filepath.Join(base, cleaned)
	}
	fullAbs, err := filepath.Abs(full)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(base, fullAbs)
	if err != nil || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || rel == ".." {
		return "", fmt.Errorf("Pfad %q liegt außerhalb des Import-Verzeichnisses", p)
	}
	return fullAbs, nil
}

// readInput liest Daten aus `content` (inline) oder `path` (unterhalb des Import-Verzeichnisses).
func readInput(cfg Config) ([]byte, error) {
	if content := cfg.GetString("content", ""); content != "" {
		return []byte(content), nil
	}
	p := cfg.GetString("path", "")
	if p == "" {
		return nil, fmt.Errorf("weder path noch content konfiguriert")
	}
	return readImportFile(p)
}

// openImportRoot öffnet das Import-Verzeichnis als os.Root; Zugriffe darüber
// können es auch über Symlinks nicht verlassen.
func openImportRoot(p string) (*os.Root, string, error) {
	full, err := resolveInputPath(p)
	if err != nil {
		return nil, "", err
	}
	base, err := importBaseDir()
	if err != nil {
		return nil, "", err
	}
	rel, err := filepath.Rel(base, full)
	if err != nil {
		return nil, "", err
	}
	root, err := os.OpenRoot(base)
	return root, rel, err
}

func readImportFile(p string) ([]byte, error) {
	root, rel, err := openImportRoot(p)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.ReadFile(rel)
}

func writeImportFile(p string, data []byte) error {
	root, rel, err := openImportRoot(p)
	if err != nil {
		return err
	}
	defer root.Close()
	return root.WriteFile(rel, data, 0o600)
}

// limitRows schneidet Zeilen auf das Limit ab.
func limitRows(rows []Row, limit int) []Row {
	if limit > 0 && len(rows) > limit {
		return rows[:limit]
	}
	return rows
}
