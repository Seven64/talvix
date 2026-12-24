package authn

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func signJWT(t *testing.T, key *rsa.PrivateKey, kid string, claims map[string]any) string {
	t.Helper()
	header := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"alg":"RS256","kid":%q,"typ":"JWT"}`, kid)))
	payloadRaw, _ := json.Marshal(claims)
	payload := base64.RawURLEncoding.EncodeToString(payloadRaw)
	input := header + "." + payload
	digest := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(sig)
}

// TestOIDCFlowAgainstFakeIdP: Discovery + JWKS + Token-Exchange + Verify end-to-end.
func TestOIDCFlowAgainstFakeIdP(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var serverURL string
	makeToken := func(mut func(map[string]any)) string {
		claims := map[string]any{
			"iss": serverURL, "sub": "user-42", "aud": "talvix-client",
			"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(),
			"nonce": "n1", "preferred_username": "demo",
		}
		if mut != nil {
			mut(claims)
		}
		return signJWT(t, key, "test-kid", claims)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, `{"issuer":%q,"authorization_endpoint":%q,"token_endpoint":%q,"jwks_uri":%q}`,
			serverURL, serverURL+"/authorize", serverURL+"/token", serverURL+"/jwks")
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		n := base64.RawURLEncoding.EncodeToString(key.PublicKey.N.Bytes())
		e := base64.RawURLEncoding.EncodeToString([]byte{1, 0, 1})
		_, _ = fmt.Fprintf(w, `{"keys":[{"kid":"test-kid","kty":"RSA","alg":"RS256","n":%q,"e":%q}]}`, n, e)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil || r.Form.Get("code_verifier") == "" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id_token": makeToken(nil), "access_token": "at"})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	serverURL = srv.URL

	client := NewOIDCClient(OIDCConfig{Issuer: srv.URL, ClientID: "talvix-client", RedirectURI: srv.URL + "/cb"})

	idToken, err := client.ExchangeCode("code-1", "verifier-x")
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	claims, err := client.VerifyIDToken(idToken)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if claims.Username() != "demo" || claims.Nonce != "n1" {
		t.Fatalf("claims falsch: %+v", claims)
	}

	// Abgelaufenes Token muss abgewiesen werden
	expired := makeToken(func(c map[string]any) { c["exp"] = time.Now().Add(-time.Hour).Unix() })
	if _, err := client.VerifyIDToken(expired); err == nil {
		t.Fatal("abgelaufenes Token muss fehlschlagen")
	}
	// Falsche Audience
	wrongAud := makeToken(func(c map[string]any) { c["aud"] = "fremd" })
	if _, err := client.VerifyIDToken(wrongAud); err == nil {
		t.Fatal("falsche Audience muss fehlschlagen")
	}
	// Manipuliertes Payload (letzte Signaturphase ungültig)
	tampered := idToken[:len(idToken)-2] + "xx"
	if _, err := client.VerifyIDToken(tampered); err == nil {
		t.Fatal("manipuliertes Token muss fehlschlagen")
	}
}

func TestPKCEPair(t *testing.T) {
	verifier, challenge, err := NewPKCEPair()
	if err != nil || verifier == "" || challenge == "" || verifier == challenge {
		t.Fatalf("pkce: %q %q %v", verifier, challenge, err)
	}
	sum := sha256.Sum256([]byte(verifier))
	if want := base64.RawURLEncoding.EncodeToString(sum[:]); challenge != want {
		t.Fatalf("challenge falsch")
	}
}
