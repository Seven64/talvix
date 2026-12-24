package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadRequiresDSN(t *testing.T) {
	t.Setenv("TALVIX_DB_DSN", "")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "Pflicht") {
		t.Fatalf("erwartet Pflichtfehler, bekam: %v", err)
	}
}

func TestLoadDefaults(t *testing.T) {
	t.Setenv("TALVIX_DB_DSN", "postgres://x")
	t.Setenv("TALVIX_HTTP_ADDR", "")
	t.Setenv("TALVIX_SESSION_TTL", "")
	t.Setenv("TALVIX_BCRYPT_COST", "")
	t.Setenv("TALVIX_ALLOWED_ORIGINS", "")
	t.Setenv("TALVIX_UI_SCRIPTING", "")
	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.HTTPAddr != ":8080" || c.SessionTTL != 8*time.Hour || c.BcryptCost != 12 {
		t.Fatalf("unerwartete Defaults: %+v", c)
	}
	for value, want := range map[string]bool{"": false, "vielleicht": false, "false": false, "true": true} {
		t.Setenv("TALVIX_UI_SCRIPTING", value)
		if c, err := Load(); err != nil || c.UIScripting != want {
			t.Errorf("TALVIX_UI_SCRIPTING=%q: %v (%v)", value, c.UIScripting, err)
		}
	}
}

func TestLoadInvalidValuesAreErrors(t *testing.T) {
	t.Setenv("TALVIX_DB_DSN", "postgres://x")

	t.Setenv("TALVIX_SESSION_TTL", "keine-dauer")
	if _, err := Load(); err == nil {
		t.Fatal("ungültige Dauer muss Fehler geben statt still Default zu nutzen")
	}
	t.Setenv("TALVIX_SESSION_TTL", "")

	t.Setenv("TALVIX_BCRYPT_COST", "abc")
	if _, err := Load(); err == nil {
		t.Fatal("ungültige Bcrypt-Kosten müssen Fehler geben")
	}
	t.Setenv("TALVIX_BCRYPT_COST", "31")
	if _, err := Load(); err == nil {
		t.Fatal("Bcrypt-Kosten 31 (DoS) müssen abgelehnt werden")
	}
	t.Setenv("TALVIX_BCRYPT_COST", "4")
	if _, err := Load(); err == nil {
		t.Fatal("Bcrypt-Kosten 4 (zu schwach) müssen abgelehnt werden")
	}
}

func TestLoadParsesOrigins(t *testing.T) {
	t.Setenv("TALVIX_DB_DSN", "postgres://x")
	t.Setenv("TALVIX_ALLOWED_ORIGINS", "https://a.example, https://b.example ,")
	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(c.AllowedOrigins) != 2 || c.AllowedOrigins[0] != "https://a.example" {
		t.Fatalf("Origins falsch geparst: %v", c.AllowedOrigins)
	}
}

func TestLoadFamiliarCodes(t *testing.T) {
	t.Setenv("TALVIX_DB_DSN", "postgres://x")
	for v, ownOnly := range map[string]bool{"": false, "true": false, "false": true} {
		t.Setenv("TALVIX_FAMILIAR_CODES", v)
		if c, err := Load(); err != nil || c.OwnCodesOnly != ownOnly {
			t.Errorf("TALVIX_FAMILIAR_CODES=%q: OwnCodesOnly=%v, %v", v, c.OwnCodesOnly, err)
		}
	}
}
