package connector

import (
	"testing"

	"github.com/talvix/server/internal/i18n"
)

func TestKatalogUebersetzt(t *testing.T) {
	// Produktnamen sind in beiden Sprachen gleich.
	same := map[string]bool{"Atlassian Jira (REST)": true, "Google Workspace": true, "LDAP / Active Directory": true, "MQTT": true,
		"Microsoft 365 / Graph": true, "Microsoft SQL Server": true, "MySQL / MariaDB": true, "Okta": true, "PostgreSQL": true, "Oracle": true, "SAP OData": true,
		"SFTP": true, "SMB/CIFS": true, "SQLite": true, "ServiceNow (REST)": true, "Syslog/SIEM (UDP)": true}
	for _, c := range DefaultRegistry.All() {
		for _, s := range []string{c.Name(), c.Description()} {
			if !same[s] && !i18n.Known(s) {
				t.Errorf("%s: ohne Übersetzung: %q", c.ID(), s)
			}
		}
	}
}
