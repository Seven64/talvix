package api

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	ldaplib "github.com/go-ldap/ldap/v3"
)

// ldapLogin: POST /api/v1/auth/ldap {tenant, username, password}
// Ablauf: optionales Service-Bind → User per sAMAccountName/uid suchen →
// Bind als Benutzer (Passwortprüfung durchs Verzeichnis) → lokale Session
// (Bestandsbenutzer oder JIT je nach TALVIX_LDAP_JIT_PROVISIONING).
func (s *Server) ldapLogin(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.LDAPEnabled() {
		writeError(w, http.StatusNotImplemented, "SSO_NOT_IMPLEMENTED", "LDAP ist nicht konfiguriert (TALVIX_LDAP_URL/TALVIX_LDAP_BASE_DN)")
		return
	}
	var req struct {
		Tenant   string `json:"tenant"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeLimited(w, r, &req); err != nil || req.Username == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_REQUIRED", "tenant, username und password sind Pflicht")
		return
	}
	tenantID, err := resolveTenant(r.Context(), s.pool, req.Tenant)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "AUTHN_UNKNOWN_TENANT", "unbekannter Mandant")
		return
	}

	username, err := ldapAuthenticate(s.ldapCfg(), req.Username, req.Password)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "AUTHN_LDAP_FAILED", "LDAP-Anmeldung fehlgeschlagen")
		return
	}
	resp, err := s.sessionForExternalUser(r.Context(), tenantID, username, s.cfg.LDAPJIT, "ldap")
	if err != nil {
		writeError(w, http.StatusForbidden, "AUTHZ_USER_UNKNOWN", "Benutzer existiert lokal nicht (JIT-Provisionierung deaktiviert)")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// ldapAuthenticate prüft die Zugangsdaten gegen das Verzeichnis und liefert
// den kanonischen lokalen Benutzernamen (sAMAccountName oder uid).
func ldapAuthenticate(cfg ldapCfg, username, password string) (string, error) {
	conn, err := ldaplib.DialURL(cfg.URL)
	if err != nil {
		return "", fmt.Errorf("ldap dial: %w", err)
	}
	defer conn.Close()
	conn.SetTimeout(10 * time.Second)

	if cfg.BindDN != "" {
		if err := conn.Bind(cfg.BindDN, cfg.BindPassword); err != nil {
			return "", fmt.Errorf("ldap service bind: %w", err)
		}
	}
	escaped := ldaplib.EscapeFilter(username)
	filter := fmt.Sprintf("(|(sAMAccountName=%s)(uid=%s))", escaped, escaped)
	searchReq := ldaplib.NewSearchRequest(
		cfg.BaseDN, ldaplib.ScopeWholeSubtree, ldaplib.NeverDerefAliases,
		2, 0, false, filter,
		[]string{"sAMAccountName", "uid", "cn"}, nil,
	)
	result, err := conn.Search(searchReq)
	if err != nil {
		return "", fmt.Errorf("ldap search: %w", err)
	}
	if len(result.Entries) != 1 {
		return "", fmt.Errorf("ldap: Benutzer nicht eindeutig gefunden (%d Treffer)", len(result.Entries))
	}
	entry := result.Entries[0]
	if err := conn.Bind(entry.DN, password); err != nil {
		return "", fmt.Errorf("ldap user bind: %w", err)
	}
	local := entry.GetAttributeValue("sAMAccountName")
	if local == "" {
		local = entry.GetAttributeValue("uid")
	}
	if local == "" {
		local = strings.TrimSpace(username)
	}
	return local, nil
}

// ldapCfg ist die für ldapAuthenticate benötigte Konfig-Teilmenge.
type ldapCfg struct {
	URL          string
	BaseDN       string
	BindDN       string
	BindPassword string
}

// ldapCfgFromServer baut die Teilmenge aus der Server-Config.
func (s *Server) ldapCfg() ldapCfg {
	bindPw := ""
	if s.cfg.LDAPBindEnv != "" {
		bindPw = os.Getenv(s.cfg.LDAPBindEnv)
	}
	return ldapCfg{URL: s.cfg.LDAPURL, BaseDN: s.cfg.LDAPBaseDN, BindDN: s.cfg.LDAPBindDN, BindPassword: bindPw}
}
