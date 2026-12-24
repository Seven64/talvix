package authn

import (
	"strings"
	"testing"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("geheim-123", 10)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if hash == "geheim-123" || !strings.HasPrefix(hash, "$2") {
		t.Fatalf("Hash sieht nicht nach bcrypt aus: %q", hash)
	}
	if err := VerifyPassword("geheim-123", hash); err != nil {
		t.Fatalf("VerifyPassword sollte passen: %v", err)
	}
	if err := VerifyPassword("falsch", hash); err == nil {
		t.Fatal("VerifyPassword darf falsches Passwort nicht akzeptieren")
	}
}

func TestNewTokenUnique(t *testing.T) {
	raw1, hash1, err := newToken()
	if err != nil {
		t.Fatalf("newToken: %v", err)
	}
	raw2, hash2, _ := newToken()
	if raw1 == raw2 || hash1 == hash2 {
		t.Fatal("Tokens müssen eindeutig sein")
	}
	if len(raw1) != 64 {
		t.Fatalf("Roh-Token sollte 64 hex-Zeichen haben, hat %d", len(raw1))
	}
}
