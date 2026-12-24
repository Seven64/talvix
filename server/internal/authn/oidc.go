package authn

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Minimaler OIDC-Client (nur Stdlib): Discovery, Authorization-Code mit PKCE,
// ID-Token-Verifikation (RS256 gegen JWKS des Issuers).

type OIDCConfig struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	RedirectURI  string
	HTTPClient   *http.Client
}

type discoveredEndpoints struct {
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
}

type jwkKey struct {
	KID string `json:"kid"`
	N   string `json:"n"`
	E   string `json:"e"`
	Alg string `json:"alg"`
	Kty string `json:"kty"`
}

type jwksDoc struct {
	Keys []jwkKey `json:"keys"`
}

// OIDCClient hält Discovery-/JWKS-Cache.
type OIDCClient struct {
	cfg     OIDCConfig
	mu      sync.Mutex
	disc    *discoveredEndpoints
	jwks    *jwksDoc
	jwksExp time.Time
}

func NewOIDCClient(cfg OIDCConfig) *OIDCClient {
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &OIDCClient{cfg: cfg}
}

func (c *OIDCClient) http() *http.Client { return c.cfg.HTTPClient }

func (c *OIDCClient) Discover() (*discoveredEndpoints, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.discoverLocked()
}

// discoverLocked setzt die Discovery voraus, dass c.mu bereits gehalten wird
// (Aufrufer: Discover und jwksKeys — kein erneutes Locken, Deadlock-sicher).
func (c *OIDCClient) discoverLocked() (*discoveredEndpoints, error) {
	if c.disc != nil {
		return c.disc, nil
	}
	resp, err := c.http().Get(c.cfg.Issuer + "/.well-known/openid-configuration")
	if err != nil {
		return nil, fmt.Errorf("oidc discovery: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("oidc discovery: HTTP %d", resp.StatusCode)
	}
	var d discoveredEndpoints
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&d); err != nil {
		return nil, fmt.Errorf("oidc discovery decode: %w", err)
	}
	if d.AuthorizationEndpoint == "" || d.TokenEndpoint == "" || d.JWKSURI == "" {
		return nil, fmt.Errorf("oidc discovery: unvollständiges Dokument")
	}
	c.disc = &d
	return &d, nil
}

func (c *OIDCClient) jwksKeys() (*jwksDoc, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.jwks != nil && time.Now().Before(c.jwksExp) {
		return c.jwks, nil
	}
	disc, err := c.discoverLocked()
	if err != nil {
		return nil, err
	}
	resp, err := c.http().Get(disc.JWKSURI)
	if err != nil {
		return nil, fmt.Errorf("jwks: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("jwks: HTTP %d", resp.StatusCode)
	}
	var doc jwksDoc
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&doc); err != nil {
		return nil, fmt.Errorf("jwks decode: %w", err)
	}
	c.jwks = &doc
	c.jwksExp = time.Now().Add(10 * time.Minute)
	return &doc, nil
}

func rsaKeyFromJWK(k jwkKey) (*rsa.PublicKey, error) {
	nBytes, err := base64.RawURLEncoding.DecodeString(k.N)
	if err != nil {
		return nil, err
	}
	eBytes, err := base64.RawURLEncoding.DecodeString(k.E)
	if err != nil {
		return nil, err
	}
	eInt := 0
	for _, b := range eBytes {
		eInt = eInt<<8 | int(b)
	}
	if eInt == 0 {
		return nil, fmt.Errorf("jwks: ungültiger Exponent")
	}
	return &rsa.PublicKey{N: new(big.Int).SetBytes(nBytes), E: eInt}, nil
}

// Claims ist die ausgewertete ID-Token-Claims-Kernmenge.
type Claims struct {
	Issuer            string `json:"iss"`
	Subject           string `json:"sub"`
	Audience          any    `json:"aud"`
	ExpiresAt         int64  `json:"exp"`
	Nonce             string `json:"nonce"`
	Email             string `json:"email"`
	PreferredUsername string `json:"preferred_username"`
	Name              string `json:"name"`
}

// Username leitet den lokalen Benutzernamen aus den Claims ab.
func (cl Claims) Username() string {
	if cl.PreferredUsername != "" {
		return cl.PreferredUsername
	}
	if cl.Email != "" {
		if at := strings.Index(cl.Email, "@"); at > 0 {
			return cl.Email[:at]
		}
	}
	return cl.Subject
}

func (cl Claims) audienceOK(clientID string) bool {
	switch a := cl.Audience.(type) {
	case string:
		return a == clientID
	case []any:
		for _, v := range a {
			if s, ok := v.(string); ok && s == clientID {
				return true
			}
		}
	}
	return false
}

// VerifyIDToken prüft Signatur (RS256), Issuer, Audience und Ablauf.
func (c *OIDCClient) VerifyIDToken(token string) (Claims, error) {
	var claims Claims
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return claims, fmt.Errorf("oidc: Tokenformat ungültig")
	}
	headerRaw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return claims, fmt.Errorf("oidc header: %w", err)
	}
	var header struct {
		Alg string `json:"alg"`
		KID string `json:"kid"`
	}
	if err := json.Unmarshal(headerRaw, &header); err != nil {
		return claims, fmt.Errorf("oidc header decode: %w", err)
	}
	if header.Alg != "RS256" {
		return claims, fmt.Errorf("oidc: alg %q nicht unterstützt (nur RS256)", header.Alg)
	}
	keys, err := c.jwksKeys()
	if err != nil {
		return claims, err
	}
	var pub *rsa.PublicKey
	for _, k := range keys.Keys {
		if k.KID == header.KID || header.KID == "" {
			if k.Kty != "" && k.Kty != "RSA" {
				continue
			}
			pub, err = rsaKeyFromJWK(k)
			if err == nil {
				break
			}
		}
	}
	if pub == nil {
		return claims, fmt.Errorf("oidc: kein passender JWKS-Schlüssel für kid=%q", header.KID)
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return claims, fmt.Errorf("oidc sig decode: %w", err)
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig); err != nil {
		return claims, fmt.Errorf("oidc Signatur ungültig: %w", err)
	}
	payloadRaw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return claims, fmt.Errorf("oidc payload: %w", err)
	}
	if err := json.Unmarshal(payloadRaw, &claims); err != nil {
		return claims, fmt.Errorf("oidc claims decode: %w", err)
	}
	if claims.Issuer != c.cfg.Issuer {
		return claims, fmt.Errorf("oidc: Issuer mismatch (%q)", claims.Issuer)
	}
	if !claims.audienceOK(c.cfg.ClientID) {
		return claims, fmt.Errorf("oidc: Audience mismatch")
	}
	if claims.ExpiresAt <= time.Now().Unix() {
		return claims, fmt.Errorf("oidc: Token abgelaufen")
	}
	return claims, nil
}

// ExchangeCode tauscht den Authorization-Code gegen Tokens (PKCE).
func (c *OIDCClient) ExchangeCode(code, codeVerifier string) (string, error) {
	disc, err := c.Discover()
	if err != nil {
		return "", err
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", c.cfg.RedirectURI)
	form.Set("code_verifier", codeVerifier)
	req, err := http.NewRequest(http.MethodPost, disc.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if c.cfg.ClientSecret != "" {
		req.SetBasicAuth(c.cfg.ClientID, c.cfg.ClientSecret)
	}
	resp, err := c.http().Do(req)
	if err != nil {
		return "", fmt.Errorf("oidc token endpoint: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("oidc token endpoint HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var tok struct {
		IDToken string `json:"id_token"`
	}
	if err := json.Unmarshal(body, &tok); err != nil || tok.IDToken == "" {
		return "", fmt.Errorf("oidc token response ohne id_token")
	}
	return tok.IDToken, nil
}

// PKCE-Hilfen
func NewPKCEPair() (verifier, challenge string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	verifier = base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])
	return verifier, challenge, nil
}

func NewNonce() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
