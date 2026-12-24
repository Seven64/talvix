package api

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// webHandler liefert die gebaute Weboberfläche (client/dist/web) aus. Fehlt sie,
// ist das ein Fehler: Ohne index.html zeigte der Dateiserver das Verzeichnis.
func webHandler(dir string) (http.Handler, error) {
	if _, err := os.Stat(filepath.Join(dir, "index.html")); err != nil {
		return nil, fmt.Errorf("TALVIX_WEB_DIR: %w", err)
	}
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path != "/" && strings.HasSuffix(r.URL.Path, "/"):
			http.NotFound(w, r) // keine Verzeichnislisten
			return
		case strings.HasPrefix(r.URL.Path, "/assets/"):
			// Vite schreibt einen Hash in den Dateinamen: Der Inhalt ändert sich nie.
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		default:
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	}), nil
}

// sameOrigin meldet, ob die Seite vom selben Host stammt wie die Anfrage, also
// die selbst ausgelieferte Weboberfläche ist. Sie braucht keinen Eintrag in
// TALVIX_ALLOWED_ORIGINS.
func sameOrigin(r *http.Request) bool {
	u, err := url.Parse(r.Header.Get("Origin"))
	return err == nil && u.Host != "" && strings.EqualFold(u.Host, r.Host)
}
