package connector

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	ldaplib "github.com/go-ldap/ldap/v3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ---------- PostgreSQL (Quelle) ----------

type postgresConnector struct{ Base }

func newPostgresConnector() postgresConnector {
	return postgresConnector{Base: Base{
		ConnectorID: "db_postgres", ConnectorName: "PostgreSQL",
		ConnectorDesc: "SQL-Abfrage gegen eine PostgreSQL-Datenbank (DSN nur per dsn_env-Referenz).",
		Source:        true,
		ExampleJSON:   `{"dsn_env":"TALVIX_CONN_SRC_PG_DSN","query":"SELECT id, username FROM user_account LIMIT 100"}`,
	}}
}

func (c postgresConnector) pool(cfg Config) (*pgxpool.Pool, error) {
	dsn, err := cfg.secretValue("dsn", "dsn_env")
	if err != nil {
		return nil, err
	}
	if dsn == "" {
		return nil, fmt.Errorf("dsn_env ist Pflicht (DSN nur über Umgebungsvariable)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	poolCfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		// Der Originalfehler kann Teile der DSN enthalten.
		return nil, fmt.Errorf("DSN ist ungültig")
	}
	poolCfg.MaxConns = 2
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, err
	}
	return pool, nil
}

func (c postgresConnector) Test(ctx context.Context, cfg Config) error {
	pool, err := c.pool(cfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	return pool.Ping(ctx)
}

func (c postgresConnector) Extract(ctx context.Context, cfg Config, job JobContext) ([]Row, error) {
	pool, err := c.pool(cfg)
	if err != nil {
		return nil, err
	}
	defer pool.Close()
	query := cfg.GetString("query", "")
	if query == "" {
		return nil, fmt.Errorf("query ist Pflicht")
	}
	limit := jobLimit(job)
	// Quelle: nur lesen, auch wenn die konfigurierte Abfrage anderes versucht.
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	rows, err := tx.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	fields := rows.FieldDescriptions()
	var out []Row
	for rows.Next() && len(out) < limit {
		values, err := rows.Values()
		if err != nil {
			return nil, err
		}
		row := Row{}
		for i, f := range fields {
			row[f.Name] = pgValueToJSON(values[i])
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func pgValueToJSON(v any) any {
	switch t := v.(type) {
	case []byte:
		return base64.StdEncoding.EncodeToString(t)
	case time.Time:
		return t.Format(time.RFC3339)
	case nil, bool, string, int, int32, int64, float32, float64:
		return v
	default:
		return fmt.Sprintf("%v", v)
	}
}

// ---------- LDAP/AD (Quelle) ----------

type ldapConnector struct{ Base }

func newLDAPConnector() ldapConnector {
	return ldapConnector{Base: Base{
		ConnectorID: "directory_ldap", ConnectorName: "LDAP / Active Directory",
		ConnectorDesc: "Verzeichnis-Suche (Benutzer) per LDAP; Bind-Passwort nur per bind_password_env.",
		Source:        true,
		ExampleJSON:   `{"url":"ldaps://dc.example:636","base_dn":"DC=example,DC=com","bind_dn":"cn=svc,OU=svc,DC=example,DC=com","bind_password_env":"TALVIX_CONN_LDAP_BIND_PASSWORD","filter":"(objectClass=user)","attributes":["sAMAccountName","cn","mail"]}`,
	}}
}

func (c ldapConnector) dial(cfg Config) (*ldaplib.Conn, error) {
	url := cfg.GetString("url", "")
	if url == "" {
		return nil, fmt.Errorf("url ist Pflicht")
	}
	conn, err := ldaplib.DialURL(url)
	if err != nil {
		return nil, err
	}
	conn.SetTimeout(10 * time.Second)
	bindDN := cfg.GetString("bind_dn", "")
	bindPw, err := cfg.secretValue("bind_password", "bind_password_env")
	if err != nil {
		conn.Close()
		return nil, err
	}
	if bindDN != "" {
		if err := conn.Bind(bindDN, bindPw); err != nil {
			conn.Close()
			return nil, fmt.Errorf("ldap bind: %w", err)
		}
	}
	return conn, nil
}

func (c ldapConnector) Test(ctx context.Context, cfg Config) error {
	conn, err := c.dial(cfg)
	if err != nil {
		return err
	}
	defer conn.Close()
	return nil
}

func (c ldapConnector) Extract(ctx context.Context, cfg Config, job JobContext) ([]Row, error) {
	conn, err := c.dial(cfg)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	baseDN := cfg.GetString("base_dn", "")
	if baseDN == "" {
		return nil, fmt.Errorf("base_dn ist Pflicht")
	}
	filter := cfg.GetString("filter", "(objectClass=*)")
	attrs := []string{"dn", "cn", "mail", "sAMAccountName", "uid", "objectClass"}
	if rawAttrs, ok := cfg["attributes"].([]any); ok && len(rawAttrs) > 0 {
		attrs = attrs[:0]
		for _, a := range rawAttrs {
			if s, ok := a.(string); ok {
				attrs = append(attrs, s)
			}
		}
		attrs = append(attrs, "dn")
	}
	searchReq := ldaplib.NewSearchRequest(baseDN, ldaplib.ScopeWholeSubtree, ldaplib.NeverDerefAliases,
		jobLimit(job), 0, false, filter, attrs, nil)
	result, err := conn.Search(searchReq)
	if err != nil {
		return nil, fmt.Errorf("ldap search: %w", err)
	}
	var rows []Row
	for _, e := range result.Entries {
		row := Row{"dn": e.DN}
		for _, attr := range e.Attributes {
			if len(attr.Values) == 1 {
				row[attr.Name] = attr.Values[0]
			} else {
				row[attr.Name] = strings.Join(attr.Values, ";")
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// ---------- Nicht eingebaute Treiber/Protokolle (ehrliche Stubs) ----------

func stub(id, name, desc, example string, source, sink bool) stubConnector {
	return stubConnector{Base: Base{
		ConnectorID: id, ConnectorName: name, ConnectorDesc: desc,
		Source: source, Sink: sink, ExampleJSON: example,
	}}
}

func sqliteStubConnector() stubConnector {
	if sqliteDriverAvailable {
		return stub("db_sqlite", "SQLite", "SQLite-Datei lesen (Treiber modernc.org/sqlite ist in diesem Build nicht eingebunden, DSN per Env).", `{"dsn_env":"TALVIX_CONN_SQLITE_DSN","query":"SELECT * FROM users"}`, true, false)
	}
	return stub("db_sqlite", "SQLite", "SQLite: Treiber nicht eingebunden — Codepfad vorhanden, Aktivierung erfordert Build mit modernc.org/sqlite.", `{"dsn_env":"TALVIX_CONN_SQLITE_DSN","query":"SELECT * FROM users"}`, true, false)
}

func mysqlStubConnector() stubConnector {
	return stub("db_mysql", "MySQL / MariaDB", "MySQL/MariaDB: Treiber (go-sql-driver/mysql) in diesem Build nicht eingebunden — über Build-Tag aktivierbar, Schnittstelle identisch zu db_postgres.", `{"dsn_env":"TALVIX_CONN_MYSQL_DSN","query":"SELECT id FROM users"}`, true, false)
}
func mssqlStubConnector() stubConnector {
	return stub("db_mssql", "Microsoft SQL Server", "MSSQL: Treiber (microsoft/go-mssqldb) in diesem Build nicht eingebunden — Schnittstelle wie db_postgres.", `{"dsn_env":"TALVIX_CONN_MSSQL_DSN","query":"SELECT id FROM users"}`, true, false)
}
func oracleStubConnector() stubConnector {
	return stub("db_oracle", "Oracle", "Oracle: Treiber (go-ora) in diesem Build nicht eingebunden — Schnittstelle wie db_postgres.", `{"dsn_env":"TALVIX_CONN_ORACLE_DSN","query":"SELECT id FROM users"}`, true, false)
}
func odbcStubConnector() stubConnector {
	return stub("db_odbc", "ODBC / JDBC-Bridge", "ODBC/JDBC: über eine HTTP-Bridge (wie sap_rfc_bridge) anbinden; nativer Treiber in diesem Build nicht enthalten.", `{"url":"https://bridge.example/odbc/query","dsn_env":"TALVIX_CONN_ODBC_DSN_NAME"}`, true, false)
}
func sftpStubConnector() stubConnector {
	return stub("sftp", "SFTP", "SFTP: Bibliothek (pkg/sftp) in diesem Build nicht eingebunden.", `{"host":"sftp.example","user":"svc","password_env":"TALVIX_CONN_SFTP_PASSWORD","path":"/import/demo.csv"}`, true, false)
}
func smbStubConnector() stubConnector {
	return stub("smb", "SMB/CIFS", "SMB: Bibliothek in diesem Build nicht eingebunden.", `{"path":"\\\\server\\share\\demo.csv"}`, true, false)
}
func imapStubConnector() stubConnector {
	return stub("imap", "IMAP (Postfach lesen)", "IMAP: Bibliothek in diesem Build nicht eingebunden — SMTP-Versand ist als Ziel (smtp_send) verfügbar.", `{"host":"imap.example","user":"svc","password_env":"TALVIX_CONN_IMAP_PASSWORD"}`, true, false)
}
func mqttStubConnector() stubConnector {
	return stub("mqtt", "MQTT", "MQTT: Bibliothek (paho.mqtt) in diesem Build nicht eingebunden.", `{"broker":"tcp://broker.example:1883","topic":"talvix/import"}`, true, true)
}

// sqliteDriverAvailable wird per Build dokumentiert; der SQLite-Treiber ist
// bewusst nicht Teil des Standard-Builds (CGO-/Größen-Gründe).
const sqliteDriverAvailable = false

type stubConnector struct{ Base }

func (s stubConnector) Test(ctx context.Context, cfg Config) error {
	return fmt.Errorf("%w: %s — Aktivierungshinweis in der Example-Konfiguration/Doku (docs/CONNECTOR_API.md)", ErrNotSupported, s.ID())
}
func (s stubConnector) Extract(ctx context.Context, cfg Config, job JobContext) ([]Row, error) {
	return nil, fmt.Errorf("%w: %s ist in diesem Build nicht aktiviert (siehe docs/CONNECTOR_API.md)", ErrNotSupported, s.ID())
}
func (s stubConnector) Push(ctx context.Context, cfg Config, rows []Row) (int, error) {
	return 0, fmt.Errorf("%w: %s ist in diesem Build nicht aktiviert (siehe docs/CONNECTOR_API.md)", ErrNotSupported, s.ID())
}
