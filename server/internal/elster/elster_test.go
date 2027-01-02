package elster

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/talvix/server/internal/i18n"
)

const testPIN = "geheim-4711"

// TestMain spielt das Hilfsprogramm, wenn der Test es als ERiC-Ersatz startet: Der
// Marker liegt im Arbeitsverzeichnis, weil Argumente und Umgebung leer bleiben müssen.
func TestMain(m *testing.M) {
	mode, err := os.ReadFile("eric-double")
	if err != nil {
		os.Exit(m.Run())
	}
	var r request
	if err := json.NewDecoder(os.Stdin).Decode(&r); err != nil {
		os.Exit(1)
	}
	a := answer{Message: "double " + r.PIN}
	leaked := strings.Contains(strings.Join(append(os.Args, os.Environ()...), " "), testPIN) || os.Getenv("TALVIX_DB_DSN") != ""
	switch {
	case leaked || r.PIN != testPIN || r.Manufacturer != "12345" || !Supported(r.year()):
		a.Rejected = true
		a.Message = "Auftrag falsch"
	case string(mode) == "stumm":
		os.Exit(3)
	case string(mode) == "unklar":
	case Mock{}.Validate(context.Background(), Submission{Year: r.year(), Payload: r.Payload}) != nil:
		a.Rejected = true
	default:
		a.OK = true
		if r.Action == "submit" && string(mode) != "ohne Ticket" {
			a.Ticket = "et0001"
		}
	}
	_ = json.NewEncoder(os.Stdout).Encode(a)
	os.Exit(0)
}

func (r request) year() (year int) {
	_, _ = fmt.Sscanf(r.DataType, "UStVA_%d", &year)
	return year
}

func environment(t *testing.T, mode string) map[string]string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "eric-double"), []byte(mode), 0o600); err != nil {
		t.Fatal(err)
	}
	cert := filepath.Join(home, "test.pfx")
	if err := os.WriteFile(cert, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return map[string]string{"TALVIX_ELSTER_PROVIDER": "eric", "TALVIX_ERIC_BRIDGE": exe, "TALVIX_ERIC_HOME": home, "TALVIX_ELSTER_CERT": cert,
		"TALVIX_ELSTER_PIN": testPIN, "TALVIX_ELSTER_HERSTELLER_ID": "12345"}
}

func provider(t *testing.T, env map[string]string) Provider {
	t.Helper()
	p, err := FromEnv(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func example(year int) Return {
	return Return{Year: year, Period: "03", Created: time.Date(2026, 4, 2, 0, 0, 0, 0, time.UTC), Name: "Müller & Söhne €", TaxNumber: "9181081508155",
		Values: []Value{{"83", -1234, false}, {"81", 1234599, true}, {"86", -50000, true}, {"66", 5, false}, {"87", 0, true}}}
}

func TestPayload(t *testing.T) {
	r := example(2026)
	r.Corrected = true
	raw, err := r.Payload("12345")
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	if !strings.Contains(s, "M\xfcller &amp; S\xf6hne \xa4") {
		t.Errorf("Zeichensatz: %q", s)
	}
	at := -1
	for _, want := range []string{"<Kz09>12345<", "<Kz10>1<", "<Kz66>0,05<", "<Kz81>12345<", "<Kz83>-12,34<", "<Kz86>-500<"} {
		i := strings.Index(s, want)
		if i <= at {
			t.Errorf("%s fehlt oder steht falsch:\n%s", want, s)
		}
		at = i
	}
	if strings.Contains(s, "Kz87") {
		t.Error("Kennzahl ohne Wert")
	}
}

// Mock und ERiC-Adapter erfüllen denselben Vertrag.
func TestVertrag(t *testing.T) {
	t.Setenv("TALVIX_DB_DSN", "darf nicht ankommen")
	for name, p := range map[string]Provider{"Mock": Mock{}, "ERiC": provider(t, environment(t, "gut"))} {
		for _, year := range Years() {
			t.Run(fmt.Sprintf("%s %d", name, year), func(t *testing.T) { contract(t, p, year) })
		}
	}
}

func contract(t *testing.T, p Provider, year int) {
	ctx := context.Background()
	raw, _ := example(year).Payload(p.Manufacturer())
	if !p.Test() {
		t.Error("Vorgabe muss Testbetrieb sein")
	}
	if err := p.Validate(ctx, Submission{year, raw}); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	got, err := p.Submit(ctx, Submission{year, raw})
	if err != nil || got.Ticket == "" || strings.Contains(got.Message, testPIN) {
		t.Fatalf("Submit: %+v %v", got, err)
	}
	var rejected *RejectedError
	for _, bad := range []string{"", "<x/>", strings.Replace(string(raw), "<Kz83>-12,34</Kz83>", "", 1)} {
		if err := p.Validate(ctx, Submission{year, []byte(bad)}); !errors.As(err, &rejected) {
			t.Errorf("Validate nimmt %q an: %v", bad, err)
		}
		if _, err := p.Submit(ctx, Submission{year, []byte(bad)}); !errors.As(err, &rejected) || strings.Contains(err.Error(), testPIN) {
			t.Errorf("Submit nimmt %q an: %v", bad, err)
		}
	}
}

// Ein unklarer Ausgang darf weder als angenommen noch als abgelehnt gelten.
func TestUnklarerAusgang(t *testing.T) {
	for _, mode := range []string{"stumm", "unklar", "ohne Ticket"} {
		p := provider(t, environment(t, mode))
		raw, _ := example(2026).Payload(p.Manufacturer())
		var rejected *RejectedError
		if _, err := p.Submit(context.Background(), Submission{2026, raw}); err == nil || errors.As(err, &rejected) || strings.Contains(err.Error(), testPIN) {
			t.Errorf("%s: %v", mode, err)
		}
	}
}

func TestEinrichtung(t *testing.T) {
	if p := provider(t, nil); p.Name() != "MOCK" {
		t.Error("Vorgabe ist nicht Mock")
	}
	for _, key := range []string{"TALVIX_ERIC_BRIDGE", "TALVIX_ERIC_HOME", "TALVIX_ELSTER_CERT", "TALVIX_ELSTER_PIN", "TALVIX_ELSTER_HERSTELLER_ID"} {
		env := environment(t, "gut")
		delete(env, key)
		_, err := FromEnv(func(k string) string { return env[k] })
		var missing *NotConfiguredError
		if !errors.As(err, &missing) || !strings.Contains(i18n.Resolve(i18n.De, err.Error()), key) {
			t.Errorf("%s: %v", key, err)
		}
	}
	if _, err := FromEnv(func(string) string { return "x" }); err == nil {
		t.Error("unbekannter Anbieter angenommen")
	}
	env := environment(t, "gut")
	env["TALVIX_ELSTER_TEST"] = "false"
	p := provider(t, env)
	if p.Test() {
		t.Error("Echtbetrieb nicht wählbar")
	}
	if s := fmt.Sprintf("%v %+v %#v", p, p, p); strings.Contains(s, testPIN) {
		t.Error("PIN in der Ausgabe")
	}
}
