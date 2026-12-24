package authn

import (
	"strings"
	"testing"
	"time"
)

// Testvektoren aus RFC 4226 (HOTP, Secret "12345678901234567890" = ASCII):
// Base32 davon: GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ
func TestTOTPKnownVectors(t *testing.T) {
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	vectors := []struct {
		counter uint64
		want    string
	}{
		{0, "755224"}, {1, "287082"}, {2, "359152"}, {3, "969429"}, {4, "338314"},
		{5, "254676"}, {6, "287922"}, {7, "162583"}, {8, "399871"}, {9, "520489"},
	}
	for _, v := range vectors {
		got, err := hotp(secret, v.counter)
		if err != nil {
			t.Fatalf("hotp(%d): %v", v.counter, err)
		}
		if got != v.want {
			t.Errorf("counter %d: got %s want %s", v.counter, got, v.want)
		}
	}
}

func TestVerifyTOTPSkew(t *testing.T) {
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	// t=59s → counter 1 → Code 287082 (RFC-4226-Vektor)
	now := time.Unix(59, 0).UTC()
	code, _ := TOTPCode(secret, now)
	if code != "287082" {
		t.Fatalf("code=%s want 287082", code)
	}
	if !VerifyTOTP(secret, code, now) {
		t.Fatal("aktueller Code muss gültig sein")
	}
	if !VerifyTOTP(secret, code, now.Add(30*time.Second)) {
		t.Fatal("Code muss ±1 Schritt Toleranz haben")
	}
	if VerifyTOTP(secret, "000000", now) {
		t.Fatal("falscher Code darf nicht durchgehen")
	}
	if VerifyTOTP(secret, code, now.Add(10*time.Minute)) {
		t.Fatal("abgelaufener Code darf nicht durchgehen")
	}
	if VerifyTOTP(secret, "28708", now) {
		t.Fatal("Code mit falscher Länge muss abgewiesen werden")
	}
}

func TestGenerateAndProvisioningURI(t *testing.T) {
	s1, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	s2, _ := GenerateTOTPSecret()
	if s1 == s2 || len(s1) != 32 {
		t.Fatalf("Secrets müssen eindeutig/32 Zeichen (Base32) sein: %q %q", s1, s2)
	}
	uri := ProvisioningURI(s1, "TALVIX", "admin@DEMO")
	if want := "otpauth://totp/TALVIX:"; len(uri) < len(want) || uri[:len(want)] != want {
		t.Fatalf("URI falsch: %s", uri)
	}
	if !strings.Contains(uri, "secret="+s1) {
		t.Fatalf("URI ohne Secret: %s", uri)
	}
}
