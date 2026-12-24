package api

import (
	"bufio"
	"crypto/subtle"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// ---------- Rate-Limiting (pro IP, feste 1-Minuten-Fenster) ----------

type rateBucket struct {
	windowStart time.Time
	count       int
}

// rateLimitMiddleware begrenzt Anfragen pro Client-IP (Konfiguration:
// TALVIX_RATE_LIMIT_PER_MINUTE, 0 = deaktiviert). Health-Endpunkte sind
// ausgenommen, damit Probes nicht ins Limit laufen. Login profitiert
// besonders (bcrypt verlangsamt zusätzlich).
func rateLimitMiddleware(next http.Handler, perMinute int, trustedProxies ...netip.Prefix) http.Handler {
	if perMinute <= 0 {
		return next
	}
	var mu sync.Mutex
	buckets := map[string]*rateBucket{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			next.ServeHTTP(w, r)
			return
		}
		ip := clientIP(r, trustedProxies)
		now := time.Now()
		mu.Lock()
		b, ok := buckets[ip]
		if !ok || now.Sub(b.windowStart) >= time.Minute {
			buckets[ip] = &rateBucket{windowStart: now, count: 1}
			b = buckets[ip]
			// Gelegentlich abgelaufene Buckets aufräumen (Speicherbegrenzung)
			if len(buckets) > 10000 {
				for k, v := range buckets {
					if now.Sub(v.windowStart) >= time.Minute {
						delete(buckets, k)
					}
				}
			}
		} else {
			b.count++
		}
		count := b.count
		mu.Unlock()
		if count > perMinute {
			w.Header().Set("Retry-After", "60")
			writeError(w, http.StatusTooManyRequests, "RATE_LIMITED", "zu viele Anfragen — bitte kurz warten")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// clientIP liefert die Client-Adresse. X-Forwarded-For zählt nur, wenn die
// Verbindung von einem vertrauenswürdigen Proxy kommt (TALVIX_TRUSTED_PROXIES);
// sonst könnte jeder Client das Limit per Header umgehen. Maßgeblich ist der
// letzte Eintrag, der nicht selbst ein vertrauenswürdiger Proxy ist.
func clientIP(r *http.Request, trustedProxies []netip.Prefix) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	trusted := func(s string) bool {
		ip, err := netip.ParseAddr(s)
		if err != nil {
			return false
		}
		for _, p := range trustedProxies {
			if p.Contains(ip.Unmap()) {
				return true
			}
		}
		return false
	}
	if !trusted(host) {
		return host
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		hop := strings.TrimSpace(hops[i])
		if _, err := netip.ParseAddr(hop); err != nil {
			break // unbrauchbarer Eintrag: nichts davor ist vertrauenswürdig
		}
		if !trusted(hop) {
			return hop
		}
	}
	return host
}

// attemptLimiter begrenzt Versuche je Schlüssel (MFA-Challenge, Benutzer beim
// Passwortwechsel) und verhindert die Wiederverwendung einer Challenge. Der
// Zustand liegt im Speicher, die Fristen sind kurz.
type attemptLimiter struct {
	mu   sync.Mutex
	seen map[string]*attempts
}

type attempts struct {
	n       int
	expires time.Time
}

const maxMFAAttempts = 5

func newAttemptLimiter() *attemptLimiter { return &attemptLimiter{seen: map[string]*attempts{}} }

// allow zählt einen Versuch und meldet, ob er noch erlaubt ist.
func (l *attemptLimiter) allow(key string, expires time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	for k, a := range l.seen {
		if now.After(a.expires) {
			delete(l.seen, k)
		}
	}
	a := l.seen[key]
	if a == nil {
		a = &attempts{expires: expires.Add(time.Second)}
		l.seen[key] = a
	}
	a.n++
	return a.n <= maxMFAAttempts
}

// consume entwertet einen Schlüssel nach erfolgreicher Verwendung.
func (l *attemptLimiter) consume(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if a := l.seen[key]; a != nil {
		a.n = maxMFAAttempts
	}
}

// reset vergisst die Versuche eines Schlüssels.
func (l *attemptLimiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.seen, key)
}

// ---------- Metriken (Prometheus-Textformat, ohne externe Abhängigkeit) ----------

var metricsStart = time.Now()

// metricsState hält HTTP-Zähler pro Route (Pattern aus net/http-Mux).
type metricsState struct {
	mu       sync.Mutex
	requests map[string]int64 // "METHOD route"
	statuses map[string]int64 // "route code"
	durSum   map[string]float64
	durCount map[string]int64
}

func newMetricsState() *metricsState {
	return &metricsState{
		requests: map[string]int64{},
		statuses: map[string]int64{},
		durSum:   map[string]float64{},
		durCount: map[string]int64{},
	}
}

// statusRecorder zeichnet den Statuscode auf und delegiert Hijack
// (WebSocket-Upgrade) an den zugrunde liegenden Writer.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hj, ok := r.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}
	return hj.Hijack()
}

// Unwrap ermöglicht http.ResponseController, Hijack/Flush zu finden.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func metricsMiddleware(next http.Handler, m *metricsState) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)

		route, method := r.Pattern, r.Method
		if route == "" {
			// Methode kommt hier ungeprüft vom Client: nicht als Label übernehmen.
			route, method = "unmatched", "OTHER"
		}
		dur := time.Since(start).Seconds()
		m.mu.Lock()
		m.requests[method+" "+route]++
		m.statuses[fmt.Sprintf("%s|%d", route, rec.status)]++
		m.durSum[route] += dur
		m.durCount[route]++
		m.mu.Unlock()
	})
}

func writeMetrics(w http.ResponseWriter, m *metricsState, token string, r *http.Request) {
	if token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
		writeError(w, http.StatusUnauthorized, "AUTHN_INVALID_TOKEN", "Token ungültig")
		return
	}
	var b strings.Builder
	m.mu.Lock()
	b.WriteString("# HELP talvix_http_requests_total Gesamtzahl HTTP-Anfragen\n# TYPE talvix_http_requests_total counter\n")
	keys := make([]string, 0, len(m.requests))
	for k := range m.requests {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		parts := strings.SplitN(k, " ", 2)
		fmt.Fprintf(&b, "talvix_http_requests_total{method=%q,route=%q} %d\n", parts[0], parts[1], m.requests[k])
	}
	b.WriteString("# HELP talvix_http_responses_total Antworten nach Statuscode\n# TYPE talvix_http_responses_total counter\n")
	skeys := make([]string, 0, len(m.statuses))
	for k := range m.statuses {
		skeys = append(skeys, k)
	}
	sort.Strings(skeys)
	for _, k := range skeys {
		parts := strings.SplitN(k, "|", 2)
		fmt.Fprintf(&b, "talvix_http_responses_total{route=%q,code=%q} %d\n", parts[0], parts[1], m.statuses[k])
	}
	b.WriteString("# HELP talvix_http_request_duration_seconds Summe der Request-Dauern in Sekunden\n# TYPE talvix_http_request_duration_seconds counter\n")
	for route, sum := range m.durSum {
		fmt.Fprintf(&b, "talvix_http_request_duration_seconds_sum{route=%q} %v\n", route, sum)
		fmt.Fprintf(&b, "talvix_http_request_duration_seconds_count{route=%q} %d\n", route, m.durCount[route])
	}
	m.mu.Unlock()

	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	b.WriteString("# HELP talvix_go_goroutines Anzahl Goroutinen\n# TYPE talvix_go_goroutines gauge\n")
	fmt.Fprintf(&b, "talvix_go_goroutines %d\n", runtime.NumGoroutine())
	b.WriteString("# HELP talvix_go_memstats_alloc_bytes Allokierter Heap (Bytes)\n# TYPE talvix_go_memstats_alloc_bytes gauge\n")
	fmt.Fprintf(&b, "talvix_go_memstats_alloc_bytes %d\n", ms.Alloc)
	b.WriteString("# HELP talvix_process_uptime_seconds Prozess-Laufzeit in Sekunden\n# TYPE talvix_process_uptime_seconds gauge\n")
	fmt.Fprintf(&b, "talvix_process_uptime_seconds %v\n", time.Since(metricsStart).Seconds())

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}
