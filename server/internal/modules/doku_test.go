package modules

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/talvix/server/internal/config"
	"github.com/talvix/server/internal/modules/roles"
)

// docs/TRANSACTIONS.md nennt jede registrierte Transaktion mit eigenem Code und genau den
// Vorlagenrollen, die sie enthalten.
func TestTransaktionenDokumentiert(t *testing.T) {
	raw, err := os.ReadFile("../../../docs/TRANSACTIONS.md")
	if err != nil {
		t.Fatal(err)
	}
	type row struct{ own, roles string }
	documented := map[string]row{}
	line := regexp.MustCompile("(?m)^\\| `([^`]+)` \\| `([A-Z]{2}\\.[A-Z]{3}\\.[0-9]{3})` \\|[^|]+\\|([^|]*)\\|")
	for _, m := range line.FindAllStringSubmatch(string(raw), -1) {
		if _, twice := documented[m[1]]; twice {
			t.Errorf("%s steht mehrfach in docs/TRANSACTIONS.md", m[1])
		}
		documented[m[1]] = row{m[2], strings.TrimSpace(m[3])}
	}
	registry := Registry(config.Config{})
	own := map[string]string{}
	for _, e := range registry.Catalog() {
		own[e.Code] = e.Own
	}
	for _, code := range registry.Codes() {
		var names []string
		for _, r := range roles.Templates {
			if slices.Contains(r.Codes, code) {
				names = append(names, "`"+r.Name+"`")
			}
		}
		want := row{own[code], strings.Join(names, ", ")}
		if want.roles == "" {
			want.roles = "–"
		}
		if got, ok := documented[code]; !ok {
			t.Errorf("%s fehlt in docs/TRANSACTIONS.md", code)
		} else if got != want {
			t.Errorf("%s: dokumentiert %+v, im Code %+v", code, got, want)
		}
		delete(documented, code)
	}
	for code := range documented {
		t.Errorf("%s ist dokumentiert, aber nicht registriert", code)
	}
}

// Vorlagenrollen nennen nur Transaktionen, die es gibt: Ensure überspringt unbekannte still.
func TestVorlagenrollenRegistriert(t *testing.T) {
	registry := Registry(config.Config{})
	for _, r := range roles.Templates {
		for _, code := range r.Codes {
			if !registry.Has(code) {
				t.Errorf("Rolle %s: %s ist nicht registriert", r.Name, code)
			}
		}
	}
}
