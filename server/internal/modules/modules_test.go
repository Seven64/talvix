package modules

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/talvix/server/internal/config"
)

// Jeder Aktionscode im Menü des Clients braucht eine Funktion am Server.
func TestMenueVollstaendig(t *testing.T) {
	src, err := os.ReadFile("../../../client/src/renderer/App.tsx")
	if err != nil {
		t.Skip("Client-Quellen nicht vorhanden")
	}
	codes := regexp.MustCompile(`'([A-Z]{2,5}[0-9]{0,2}[A-Z]?)'`).FindAllStringSubmatch(
		strings.Join(regexp.MustCompile(`leaves\([^)]*\)`).FindAllString(string(src), -1), ""), -1)
	if len(codes) < 12 {
		t.Fatalf("nur %d Menüeinträge gefunden", len(codes))
	}
	reg := Registry(config.Config{})
	for _, c := range codes {
		if !reg.Has(c[1]) {
			t.Errorf("Menüpunkt %s hat keine Funktion", c[1])
		}
	}
}
