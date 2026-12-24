package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorilla/websocket"

	"github.com/talvix/server/internal/config"
)

func webServer(t *testing.T, dir string) *Server {
	t.Helper()
	s := New(config.Config{WebDir: dir, BcryptCost: 10}, nil)
	t.Cleanup(s.bgCancel)
	return s
}

func TestWebInterface(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"index.html": "<title>TALVIX</title>", "assets/app-1a2b.js": "let x"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := webServer(t, dir)
	for _, c := range []struct {
		path        string
		code        int
		body, cache string
	}{
		{"/", 200, "TALVIX", "no-cache"},
		{"/assets/app-1a2b.js", 200, "let x", "public, max-age=31536000, immutable"},
		{"/assets/", 404, "", ""},
		{"/assets/alt.js", 404, "", ""},
		{"/api/v1/unbekannt", 404, "", ""},
		{"/healthz", 200, `"ok"`, "no-store"},
	} {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, c.path, nil))
		if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.body) {
			t.Errorf("%s: %d %q, erwartet %d mit %q", c.path, rec.Code, rec.Body, c.code, c.body)
		}
		got := rec.Header().Get("Cache-Control")
		if c.cache != "" && got != c.cache || c.code == 404 && strings.Contains(got, "immutable") {
			t.Errorf("%s: Cache-Control %q", c.path, got)
		}
	}
}

// Ohne gebaute Oberfläche bleibt der Server nutzbar und zeigt keine Dateien.
func TestWebInterfaceMissing(t *testing.T) {
	for _, dir := range []string{"", t.TempDir()} {
		rec := httptest.NewRecorder()
		webServer(t, dir).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("WebDir %q: erwartet 404, bekam %d", dir, rec.Code)
		}
	}
}

func TestWebSocketOrigin(t *testing.T) {
	ts := httptest.NewServer(webServer(t, ""))
	defer ts.Close()
	for origin, want := range map[string]int{ts.URL: http.StatusSwitchingProtocols, "https://evil.example": http.StatusForbidden} {
		conn, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(ts.URL, "http")+"/ws", http.Header{"Origin": {origin}})
		if resp == nil {
			t.Fatalf("%s: %v", origin, err)
		}
		if conn != nil {
			_ = conn.Close()
		}
		if resp.StatusCode != want {
			t.Errorf("Origin %s: %d, erwartet %d", origin, resp.StatusCode, want)
		}
	}
}
