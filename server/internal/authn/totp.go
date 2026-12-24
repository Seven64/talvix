package authn

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// TOTP (RFC 6238) mit HMAC-SHA1, 6 Stellen, 30s-Schritt — kompatibel zu
// Standard-Authenticator-Apps (Google/Microsoft Authenticator u. a.).

// GenerateTOTPSecret erzeugt ein neues Base32-Secret (160 Bit).
func GenerateTOTPSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base32.StdEncoding.EncodeToString(b), nil
}

// ProvisioningURI baut die otpauth-URI zur Anzeige in Authenticator-Apps.
func ProvisioningURI(secret, issuer, account string) string {
	label := url.PathEscape(issuer + ":" + account)
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", "6")
	q.Set("period", "30")
	return fmt.Sprintf("otpauth://totp/%s?%s", label, q.Encode())
}

func hotp(secret string, counter uint64) (string, error) {
	key, err := base32.StdEncoding.DecodeString(strings.ToUpper(strings.ReplaceAll(secret, " ", "")))
	if err != nil {
		return "", fmt.Errorf("totp secret: %w", err)
	}
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], counter)
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(buf[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	code := (uint32(sum[offset]&0x7f) << 24) |
		(uint32(sum[offset+1]) << 16) |
		(uint32(sum[offset+2]) << 8) |
		uint32(sum[offset+3])
	return fmt.Sprintf("%06d", code%1000000), nil
}

// TOTPCode berechnet den aktuellen Code zum Zeitpunkt t.
func TOTPCode(secret string, t time.Time) (string, error) {
	return hotp(secret, uint64(t.Unix())/30)
}

// VerifyTOTP prüft einen Code mit ±1 Schritt Toleranz (Uhrdrift).
func VerifyTOTP(secret, code string, t time.Time) bool {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(code) != 6 {
		return false
	}
	if _, err := strconv.Atoi(code); err != nil {
		return false
	}
	counter := uint64(t.Unix()) / 30
	for _, delta := range []int64{-1, 0, 1} {
		c := int64(counter) + delta
		if c < 0 {
			continue
		}
		want, err := hotp(secret, uint64(c))
		if err == nil && hmac.Equal([]byte(want), []byte(code)) {
			return true
		}
	}
	return false
}
