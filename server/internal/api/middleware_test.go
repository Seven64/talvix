package api

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestRateLimitMiddleware(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	h := rateLimitMiddleware(inner, 2)

	do := func(path string) int {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = "203.0.113.7:1234"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if do("/api/v1/auth/login") != 200 || do("/api/v1/auth/login") != 200 {
		t.Fatal("erste zwei Anfragen müssen durchgehen")
	}
	if code := do("/api/v1/auth/login"); code != http.StatusTooManyRequests {
		t.Fatalf("dritte Anfrage muss 429 sein, bekam %d", code)
	}
	// Health-Endpunkte sind ausgenommen
	if code := do("/healthz"); code != 200 {
		t.Fatalf("healthz muss trotz Limit 200 liefern, bekam %d", code)
	}
}

func TestMetricsMiddlewareAndEndpoint(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ping", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(201) })
	state := newMetricsState()
	h := metricsMiddleware(mux, state)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ping", nil))
	if rec.Code != 201 {
		t.Fatalf("status %d", rec.Code)
	}

	// /metrics ohne Token-Konfiguration → 200 mit Zählern
	mreq := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	mrec := httptest.NewRecorder()
	writeMetrics(mrec, state, "", mreq)
	body := mrec.Body.String()
	if mrec.Code != 200 || !strings.Contains(body, "talvix_http_requests_total{method=\"GET\",route=\"GET /ping\"}") {
		t.Fatalf("metrics ohne Zähler:\n%s", body)
	}
	if !strings.Contains(body, "talvix_go_goroutines") {
		t.Fatal("Go-Metriken fehlen")
	}

	// mit gesetztem Token → ohne Bearer 401, mit Bearer 200
	mrec2 := httptest.NewRecorder()
	writeMetrics(mrec2, state, "sekret", mreq)
	if mrec2.Code != http.StatusUnauthorized {
		t.Fatalf("ohne Token erwartet 401, bekam %d", mrec2.Code)
	}
	mreq2 := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	mreq2.Header.Set("Authorization", "Bearer sekret")
	mrec3 := httptest.NewRecorder()
	writeMetrics(mrec3, state, "sekret", mreq2)
	if mrec3.Code != 200 {
		t.Fatalf("mit Token erwartet 200, bekam %d", mrec3.Code)
	}
}

func TestStatusRecorderHijackUnsupported(t *testing.T) {
	rec := httptest.NewRecorder()
	sr := &statusRecorder{ResponseWriter: rec, status: 200}
	if _, _, err := sr.Hijack(); err == nil {
		t.Fatal("Hijack auf ResponseRecorder muss ErrNotSupported liefern (kein stiller Nil-Erfolg)")
	}
	// Unwrap muss den zugrunde liegenden Writer zurückgeben (ResponseController)
	if sr.Unwrap() != http.ResponseWriter(rec) {
		t.Fatal("Unwrap muss den Original-Writer liefern")
	}
}

func TestClientIPTrustedProxy(t *testing.T) {
	proxies := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	for _, c := range []struct{ name, remote, xff, want string }{
		{"direkt, Header gefälscht", "203.0.113.7:1", "1.2.3.4", "203.0.113.7"},
		{"über Proxy", "10.0.0.5:1", "198.51.100.9", "198.51.100.9"},
		{"Client fälscht ersten Eintrag", "10.0.0.5:1", "1.2.3.4, 198.51.100.9", "198.51.100.9"},
		{"Proxy-Kette", "10.0.0.5:1", "198.51.100.9, 10.0.0.6", "198.51.100.9"},
		{"unbrauchbarer Header", "10.0.0.5:1", "unknown", "10.0.0.5"},
		{"ohne Header", "10.0.0.5:1", "", "10.0.0.5"},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := clientIP(r, proxies); got != c.want {
			t.Errorf("%s: %q, erwartet %q", c.name, got, c.want)
		}
	}
}
