package elster

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"golang.org/x/text/encoding/charmap"

	"github.com/talvix/server/internal/i18n"
)

const (
	bridgeTimeout = 45 * time.Second
	maxAnswer     = 1 << 20
)

// ERiC übergibt den Datensatz an ein Hilfsprogramm des Betreibers, das die Bibliothek
// ERiC der Finanzverwaltung lädt. TALVIX liefert weder ERiC noch das Hilfsprogramm mit:
// ERiC, Zertifikat und Hersteller-ID bekommt nur ein registrierter Hersteller.
//
// Das Programm liest einen JSON-Auftrag (request) von der Standardeingabe und antwortet
// mit JSON (answer) auf der Standardausgabe. Die PIN steht nur in diesem Auftrag, nie in
// Argumenten, Umgebung oder Protokoll.
type ERiC struct {
	bridge, home, certificate, manufacturer string
	pin                                     string
	test                                    bool
}

type request struct {
	Action       string `json:"action"` // validate oder submit
	DataType     string `json:"data_type"`
	Test         bool   `json:"test"`
	Payload      []byte `json:"payload"` // base64
	EricHome     string `json:"eric_home"`
	Certificate  string `json:"certificate"`
	PIN          string `json:"pin"`
	Manufacturer string `json:"manufacturer_id"`
}

type answer struct {
	OK       bool   `json:"ok"`
	Rejected bool   `json:"rejected"` // sicher nicht angenommen
	Message  string `json:"message"`
	Ticket   string `json:"ticket"`
}

var manufacturerID = regexp.MustCompile(`^[0-9]{5}$`)

func ericFromEnv(getenv func(string) string) (Provider, error) {
	e := &ERiC{bridge: getenv("TALVIX_ERIC_BRIDGE"), home: getenv("TALVIX_ERIC_HOME"), certificate: getenv("TALVIX_ELSTER_CERT"),
		manufacturer: getenv("TALVIX_ELSTER_HERSTELLER_ID"), pin: getenv("TALVIX_ELSTER_PIN"),
		// Echte Abgaben nur nach ausdrücklicher Freigabe.
		test: strings.ToLower(getenv("TALVIX_ELSTER_TEST")) != "false"}
	var missing []string
	file := func(name, path string, dir bool) {
		if info, err := os.Stat(path); path == "" || err != nil || info.IsDir() != dir {
			missing = append(missing, name)
		}
	}
	file("TALVIX_ERIC_BRIDGE", e.bridge, false)
	file("TALVIX_ERIC_HOME", e.home, true)
	file("TALVIX_ELSTER_CERT", e.certificate, false)
	if e.pin == "" {
		missing = append(missing, "TALVIX_ELSTER_PIN")
	}
	if !manufacturerID.MatchString(e.manufacturer) {
		missing = append(missing, "TALVIX_ELSTER_HERSTELLER_ID")
	}
	if len(missing) > 0 {
		return nil, &NotConfiguredError{missing}
	}
	return e, nil
}

func (e *ERiC) Name() string         { return "ERIC" }
func (e *ERiC) Test() bool           { return e.test }
func (e *ERiC) Manufacturer() string { return e.manufacturer }

// String und GoString verhindern, dass die PIN über %v in ein Protokoll gerät.
func (e *ERiC) String() string   { return "ERiC" }
func (e *ERiC) GoString() string { return "ERiC" }

func (e *ERiC) Validate(ctx context.Context, s Submission) error {
	_, err := e.call(ctx, "validate", s)
	return err
}

func (e *ERiC) Submit(ctx context.Context, s Submission) (Receipt, error) {
	a, err := e.call(ctx, "submit", s)
	if err != nil {
		return Receipt{}, err
	}
	if a.Ticket == "" { // ohne Transferticket ist der Eingang nicht belegt
		return Receipt{}, errors.New("antwort ohne Transferticket")
	}
	return Receipt{a.Ticket, a.Message}, nil
}

// limited bricht ab, wenn das Hilfsprogramm zu viel schreibt.
type limited struct{ bytes.Buffer }

func (l *limited) Write(p []byte) (int, error) {
	if l.Len()+len(p) > maxAnswer {
		return 0, errors.New("antwort zu groß")
	}
	return l.Buffer.Write(p)
}

func (e *ERiC) call(ctx context.Context, action string, s Submission) (a answer, err error) {
	ctx, cancel := context.WithTimeout(ctx, bridgeTimeout)
	defer cancel()
	in, err := json.Marshal(request{action, fmt.Sprintf("UStVA_%d", s.Year), e.test, s.Payload, e.home, e.certificate, e.pin, e.manufacturer})
	if err != nil {
		return a, err
	}
	out := &limited{}
	cmd := exec.CommandContext(ctx, e.bridge) //nolint:gosec // Pfad stammt vom Betreiber
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = e.home, bytes.NewReader(in), out, io.Discard
	cmd.WaitDelay = 5 * time.Second
	// Die Umgebung des Servers enthält Geheimnisse, das Hilfsprogramm bekommt nur das Nötige.
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "SystemRoot=" + os.Getenv("SystemRoot"), "TEMP=" + os.TempDir(), "TMPDIR=" + os.TempDir()}
	runErr := cmd.Run()
	if err := json.Unmarshal(out.Bytes(), &a); err != nil || runErr != nil {
		return a, errors.New("das ERiC-Hilfsprogramm hat keine gültige Antwort geliefert")
	}
	a.Message, a.Ticket = e.scrub(a.Message, 1000), e.scrub(a.Ticket, 100)
	switch {
	case a.OK:
		return a, nil
	case a.Rejected || action == "validate":
		if a.Message == "" {
			a.Message = i18n.T("ohne Angabe von Gründen")
		}
		return a, &RejectedError{a.Message}
	}
	return a, errors.New("das ERiC-Hilfsprogramm meldet einen unklaren Ausgang")
}

// scrub kürzt fremden Text und entfernt die PIN, falls das Hilfsprogramm sie wiederholt.
func (e *ERiC) scrub(s string, limit int) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, "?"), e.pin, "***")
	s = strings.Map(func(r rune) rune {
		if r < ' ' {
			return ' '
		}
		return r
	}, s)
	if r := []rune(s); len(r) > limit {
		s = string(r[:limit])
	}
	return s
}

func charsetReader(charset string, in io.Reader) (io.Reader, error) {
	if !strings.EqualFold(charset, "ISO-8859-15") {
		return nil, errors.New("zeichensatz")
	}
	return charmap.ISO8859_15.NewDecoder().Reader(in), nil
}
