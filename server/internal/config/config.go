// Package config lädt die Server-Konfiguration aus Umgebungsvariablen.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Config enthält alle Laufzeitparameter des Servers.
type Config struct {
	HTTPAddr       string
	DBDSN          string
	RedisAddr      string
	LogLevel       string
	SessionTTL     time.Duration
	BcryptCost     int
	MigrationsDir  string
	WebDir         string // gebaute Weboberfläche; leer = nicht ausliefern
	AllowedOrigins []string

	// Passwort-Policy (Mindestlänge neuer Passwörter; Obergrenze fix 128)
	PasswordMinLength int
	// Rate-Limiting pro IP/Minute (0 = deaktiviert)
	RateLimitPerMinute int
	// Proxys, deren X-Forwarded-For für das Rate-Limit gilt (leer = keine)
	TrustedProxies []netip.Prefix
	// true: Start verweigern, wenn die DB-Rolle RLS umgeht
	RequireRLS bool
	// Optionaler Bearer-Token für /metrics (leer = offen, nur intern exponieren!)
	MetricsToken string

	// true (TALVIX_FAMILIAR_CODES=false): nur eigene Aktionscodes sind startbar und
	// sichtbar, vertraute Kürzel nicht
	OwnCodesOnly bool

	// true: Clients dürfen aufgezeichnete Eingaben abspielen (UI-Scripting, Standard aus)
	UIScripting bool

	// OIDC (optional; leer = SSO deaktiviert)
	OIDCIssuer          string
	OIDCClientID        string
	OIDCClientSecretEnv string // Name der Env-Variable mit dem Client-Secret
	OIDCRedirectURI     string // z. B. https://server/api/v1/auth/oidc/callback
	OIDCClientOrigin    string // Wohin der Browser nach SSO geht (Token im Fragment)
	OIDCJITProvisioning bool

	// LDAP (optional; leer = LDAP-Login deaktiviert)
	LDAPURL     string
	LDAPBaseDN  string
	LDAPBindDN  string
	LDAPBindEnv string // Env-Name für Bind-Passwort
	LDAPJIT     bool
}

// OIDCEnabled meldet, ob die OIDC-Konfiguration vollständig ist.
func (c Config) OIDCEnabled() bool { return c.OIDCIssuer != "" && c.OIDCClientID != "" }

// LDAPEnabled meldet, ob LDAP konfiguriert ist.
func (c Config) LDAPEnabled() bool { return c.LDAPURL != "" && c.LDAPBaseDN != "" }

// OIDCClientSecret löst das Client-Secret über die konfigurierte Env-Variable auf.
func (c Config) OIDCClientSecret() string {
	if c.OIDCClientSecretEnv == "" {
		return ""
	}
	return os.Getenv(c.OIDCClientSecretEnv)
}

// processSecret ist der Ersatz für ein fehlendes TALVIX_MFA_SECRET: zufällig und
// nur für diesen Prozess gültig. Ein aus der DSN abgeleiteter Wert wäre bei
// bekanntem Standardpasswort vorhersagbar.
var processSecret = sync.OnceValue(func() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
})

// MFAChallengeSecret liefert das HMAC-Secret für MFA-Challenges und OIDC-State
// (TALVIX_MFA_SECRET). Ohne Konfiguration überleben laufende Anmeldungen keinen
// Neustart und funktionieren nicht über mehrere Instanzen hinweg.
func (c Config) MFAChallengeSecret() string {
	if v := os.Getenv("TALVIX_MFA_SECRET"); v != "" {
		return v
	}
	return processSecret()
}

// envDuration liest einen Dauer-Wert; ungültige Werte sind ein Fehler,
// statt still auf den Default zurückzufallen (verdeckte Fehlkonfiguration).
func envDuration(key string, def time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s: ungültige Dauer %q: %w", key, v, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%s: Dauer muss positiv sein, war %q", key, v)
	}
	return d, nil
}

func envInt(key string, def int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s: ungültige Zahl %q: %w", key, v, err)
	}
	return n, nil
}

func envBool(key string, def bool) bool {
	switch strings.ToLower(os.Getenv(key)) {
	case "true", "1", "yes":
		return true
	case "false", "0", "no":
		return false
	}
	return def
}

// Load liest die Konfiguration und validiert Pflichtfelder.
func Load() (Config, error) {
	ttl, err := envDuration("TALVIX_SESSION_TTL", 8*time.Hour)
	if err != nil {
		return Config{}, err
	}
	cost, err := envInt("TALVIX_BCRYPT_COST", 12)
	if err != nil {
		return Config{}, err
	}
	// bcrypt-Kosten begrenzen: <10 zu schwach, >14 macht Login/DOS unpraktikabel.
	if cost < 10 || cost > 14 {
		return Config{}, fmt.Errorf("TALVIX_BCRYPT_COST muss zwischen 10 und 14 liegen, war %d", cost)
	}
	pwMin, err := envInt("TALVIX_PASSWORD_MIN_LENGTH", 8)
	if err != nil {
		return Config{}, err
	}
	if pwMin < 4 || pwMin > 64 {
		return Config{}, fmt.Errorf("TALVIX_PASSWORD_MIN_LENGTH muss zwischen 4 und 64 liegen, war %d", pwMin)
	}
	rateLimit, err := envInt("TALVIX_RATE_LIMIT_PER_MINUTE", 120)
	if err != nil {
		return Config{}, err
	}
	if rateLimit < 0 {
		return Config{}, fmt.Errorf("TALVIX_RATE_LIMIT_PER_MINUTE darf nicht negativ sein")
	}

	var origins []string
	for _, o := range strings.Split(os.Getenv("TALVIX_ALLOWED_ORIGINS"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			origins = append(origins, o)
		}
	}

	var proxies []netip.Prefix
	for _, v := range strings.Split(os.Getenv("TALVIX_TRUSTED_PROXIES"), ",") {
		if v = strings.TrimSpace(v); v == "" {
			continue
		}
		p, err := netip.ParsePrefix(v)
		if err != nil {
			return Config{}, fmt.Errorf("TALVIX_TRUSTED_PROXIES: ungültiges Netz %q (erwartet z. B. 10.0.0.0/8): %w", v, err)
		}
		proxies = append(proxies, p)
	}

	c := Config{
		TrustedProxies:      proxies,
		RequireRLS:          envBool("TALVIX_REQUIRE_RLS", false),
		UIScripting:         envBool("TALVIX_UI_SCRIPTING", false),
		OwnCodesOnly:        !envBool("TALVIX_FAMILIAR_CODES", true),
		HTTPAddr:            env("TALVIX_HTTP_ADDR", ":8080"),
		DBDSN:               os.Getenv("TALVIX_DB_DSN"),
		RedisAddr:           env("TALVIX_REDIS_ADDR", ""),
		LogLevel:            env("TALVIX_LOG_LEVEL", "info"),
		SessionTTL:          ttl,
		BcryptCost:          cost,
		MigrationsDir:       env("TALVIX_MIGRATIONS_DIR", "db/migrations"),
		WebDir:              os.Getenv("TALVIX_WEB_DIR"),
		AllowedOrigins:      origins,
		PasswordMinLength:   pwMin,
		RateLimitPerMinute:  rateLimit,
		MetricsToken:        os.Getenv("TALVIX_METRICS_TOKEN"),
		OIDCIssuer:          strings.TrimRight(os.Getenv("TALVIX_OIDC_ISSUER"), "/"),
		OIDCClientID:        os.Getenv("TALVIX_OIDC_CLIENT_ID"),
		OIDCClientSecretEnv: os.Getenv("TALVIX_OIDC_CLIENT_SECRET_ENV"),
		OIDCRedirectURI:     os.Getenv("TALVIX_OIDC_REDIRECT_URI"),
		OIDCClientOrigin:    env("TALVIX_OIDC_CLIENT_ORIGIN", "http://localhost:5173"),
		OIDCJITProvisioning: envBool("TALVIX_OIDC_JIT_PROVISIONING", false),
		LDAPURL:             os.Getenv("TALVIX_LDAP_URL"),
		LDAPBaseDN:          os.Getenv("TALVIX_LDAP_BASE_DN"),
		LDAPBindDN:          os.Getenv("TALVIX_LDAP_BIND_DN"),
		LDAPBindEnv:         os.Getenv("TALVIX_LDAP_BIND_PASSWORD_ENV"),
		LDAPJIT:             envBool("TALVIX_LDAP_JIT_PROVISIONING", false),
	}
	if c.DBDSN == "" {
		return Config{}, fmt.Errorf("TALVIX_DB_DSN ist Pflicht")
	}
	if c.OIDCEnabled() && c.OIDCRedirectURI == "" {
		return Config{}, fmt.Errorf("TALVIX_OIDC_REDIRECT_URI ist bei aktivem OIDC Pflicht")
	}
	if c.HTTPAddr == "" {
		return Config{}, fmt.Errorf("TALVIX_HTTP_ADDR darf nicht leer sein")
	}
	return c, nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
