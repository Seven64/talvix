package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/talvix/server/internal/config"
)

func TestBearer(t *testing.T) {
	cases := map[string]string{
		"Bearer abc":  "abc",
		"bearer abc":  "", // strikt wie bisher (RFC: case-insensitive, Clients senden "Bearer")
		"abc":         "",
		"":            "",
		"Bearer ":     "",
		"Bearer a b":  "a b",
		"XBearer abc": "",
	}
	for header, want := range cases {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Authorization", header)
		if got := bearer(r); got != want {
			t.Errorf("bearer(%q) = %q, want %q", header, got, want)
		}
	}
}

func TestRequireAuthWithoutToken(t *testing.T) {
	called := false
	h := RequireAuth(nil, func(w http.ResponseWriter, r *http.Request) { called = true })
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, "/x", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("erwartet 401, bekam %d", rec.Code)
	}
	if called {
		t.Fatal("Handler darf ohne Token nicht laufen")
	}
}

func TestLoginValidationBeforeDB(t *testing.T) {
	s := &Server{cfg: config.Config{}}

	// Ungültiges JSON → 400 (ohne DB, Pool ist nil).
	rec := httptest.NewRecorder()
	s.login(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader("{kaputt")))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("kaputtes JSON: erwartet 400, bekam %d", rec.Code)
	}

	// Fehlende Felder → 400.
	rec = httptest.NewRecorder()
	s.login(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"tenant":"DEMO"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("fehlende Felder: erwartet 400, bekam %d", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("Fehlerantwort kein JSON: %v", err)
	}
	if body["code"] != "VALIDATION_REQUIRED" || body["type"] != "error" {
		t.Fatalf("unerwartete Fehlerantwort: %v", body)
	}
}

func TestCORSMiddleware(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	h := corsMiddleware(inner, nil)

	// Preflight von Dev-Origin (Vite :5173) → 204 + Allow-Origin, Inner nicht aufgerufen
	req := httptest.NewRequest(http.MethodOptions, "/api/v1/auth/login", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Access-Control-Request-Method", "POST")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("Preflight: erwartet 204, bekam %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("Allow-Origin falsch: %q", got)
	}

	// Preflight von fremder Origin → 204 ohne Allow-Origin (Browser blockiert dann)
	req = httptest.NewRequest(http.MethodOptions, "/api/v1/auth/login", nil)
	req.Header.Set("Origin", "http://evil.example")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("fremde Origin muss ohne ACAO bleiben: code=%d acao=%q", rec.Code, rec.Header().Get("Access-Control-Allow-Origin"))
	}

	// Normale Anfrage mit erlaubter Origin → Header gesetzt, Handler läuft
	req = httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("Origin", "http://127.0.0.1:5173")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Access-Control-Allow-Origin") != "http://127.0.0.1:5173" {
		t.Fatalf("GET mit Origin: code=%d acao=%q", rec.Code, rec.Header().Get("Access-Control-Allow-Origin"))
	}

	// Electron file:// (Origin "null") → ACAO *
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	req.Header.Set("Origin", "null")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("Electron-Origin muss * bekommen, bekam %q", rec.Header().Get("Access-Control-Allow-Origin"))
	}
}

func TestOriginAllowed(t *testing.T) {
	cases := []struct {
		origin string
		list   []string
		want   bool
	}{
		{"", nil, true},        // native Clients ohne Header
		{"null", nil, true},    // Electron file://
		{"file://", nil, true}, // Electron file://
		{"http://localhost:5173", nil, true},
		{"http://evil.example", nil, false},
		{"https://app.example.com", []string{"https://app.example.com"}, true},
		{"http://localhost:5173", []string{"https://app.example.com"}, false}, // konfiguriert ersetzt Dev-Default
	}
	// Explizite Assertions (nil-Liste = Dev-Defaults):
	if !originAllowed("http://localhost:5173", nil) {
		t.Error("Dev-Origin ohne Konfiguration erwartet erlaubt")
	}
	if originAllowed("http://evil.example", nil) {
		t.Error("fremde Origin ohne Konfiguration muss abgelehnt werden")
	}
	for _, c := range cases {
		if got := originAllowed(c.origin, c.list); got != c.want {
			t.Errorf("originAllowed(%q, %v) = %v, want %v", c.origin, c.list, got, c.want)
		}
	}
}

// TestWSSendFullBufferNoDeadlock regressiontest fuer den Deadlock in send():
// Bei vollem Buffer wurde close() unter gehaltener Mutex aufgerufen.
func TestWSSendFullBufferNoDeadlock(t *testing.T) {
	c := &WSConn{sendCh: make(chan []byte, 1)}
	c.sendCh <- []byte("voll")

	done := make(chan struct{})
	go func() {
		c.send([]byte("zu viel"))
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("send() bei vollem Buffer hängt (Deadlock)")
	}

	// Nach dem Schließen: weitere Sends sind No-Ops und blockieren nicht.
	done2 := make(chan struct{})
	go func() {
		c.send([]byte("nochwas"))
		close(done2)
	}()
	select {
	case <-done2:
	case <-time.After(2 * time.Second):
		t.Fatal("send() nach close() hängt")
	}
}

func TestFehlerInSpracheDerAnfrage(t *testing.T) {
	h := languageMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusUnauthorized, "X", "ungültige Zugangsdaten")
	}))
	for lang, want := range map[string]string{"": "ungültige Zugangsdaten", "de-DE": "ungültige Zugangsdaten", "en": "invalid credentials"} {
		r, w := httptest.NewRequest(http.MethodGet, "/", nil), httptest.NewRecorder()
		r.Header.Set("Accept-Language", lang)
		h.ServeHTTP(w, r)
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("%q: %s", lang, w.Body)
		}
	}
}
