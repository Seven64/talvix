package i18n

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestResolve(t *testing.T) {
	inner := Text("Zurück")
	s := "4711 " + T("%s: höchstens %d Zeichen", inner, 40) + "!"
	if got := Resolve(De, s); got != "4711 Zurück: höchstens 40 Zeichen!" {
		t.Error(got)
	}
	if got := Resolve(En, s); got != "4711 Back: at most 40 characters!" {
		t.Error(got)
	}
	// Benutzerdaten bleiben unverändert, auch wenn sie einem Schlüssel gleichen.
	if got := Resolve(En, "Zurück"); got != "Zurück" {
		t.Error(got)
	}
	if got := Resolve(En, T("%s", errors.New("100 %d"))); got != "100 %d" {
		t.Error(got)
	}
}

func TestMatch(t *testing.T) {
	for in, want := range map[string]string{"": De, "en": En, "en-US,de;q=0.5": En, "EN": En, "de-DE,en;q=0.9": De, "fr": De, "enx": De} {
		if got := Match(in); got != want {
			t.Errorf("%q: %s", in, got)
		}
	}
}

// Beide Sprachen brauchen dieselben Verben, sonst entstehen „%!s(MISSING)"-Texte.
func TestVerbs(t *testing.T) {
	index := regexp.MustCompile(`\[\d+\]`)
	list := func(s string) []string {
		v := verbs.FindAllString(s, -1)
		for i := range v {
			v[i] = index.ReplaceAllString(v[i], "")
		}
		slices.Sort(v)
		return v
	}
	for k, v := range en {
		if v == "" || !slices.Equal(list(k), list(v)) {
			t.Errorf("%q → %q: Verben weichen ab", k, v)
		}
	}
}

// Jeder feste Text im Quelltext muss übersetzt sein.
func TestComplete(t *testing.T) {
	calls := map[string]int{"T": 0, "Text": 0, "Label": 0, "Errorf": 0, "FieldErrorf": 1, "Msg": 1, "NewScreen": 1, "Fn": 1, "writeError": 3, "sendError": 2}
	labels := map[string]bool{"Label": true, "Header": true, "Title": true}
	missing := map[string][]string{}
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.Contains(path, "txntest") {
			return err
		}
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, path, nil, 0)
		if err != nil {
			return err
		}
		check := func(e ast.Expr) {
			lit, ok := e.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return
			}
			if s, _ := strconv.Unquote(lit.Value); !Known(s) {
				missing[s] = append(missing[s], set.Position(lit.Pos()).String())
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				name := ""
				switch f := n.Fun.(type) {
				case *ast.Ident:
					name = f.Name
				case *ast.SelectorExpr:
					if x, ok := f.X.(*ast.Ident); ok && (x.Name == "fmt" || x.Name == "log") {
						return true
					}
					name = f.Sel.Name
				}
				if i, ok := calls[name]; ok && i < len(n.Args) {
					check(n.Args[i])
				}
			case *ast.KeyValueExpr:
				if k, ok := n.Key.(*ast.Ident); ok && labels[k.Name] {
					check(n.Value)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for s, at := range missing {
		t.Errorf("ohne Übersetzung: %q (%s)", s, at[0])
	}
}

func TestTechnical(t *testing.T) {
	in := `Umgebungsvariable "X" ist nicht erlaubt: Name muss mit TALVIX_ beginnen`
	if got := Technical(En, in); got != `Environment variable "X" is not allowed: the name must start with TALVIX_` {
		t.Error(got)
	}
	if Technical(De, in) != in {
		t.Error("Deutsch verändert")
	}
}

// Fehlertexte von Connectoren und OIDC erreichen den Benutzer über Technical.
func TestTechnicalComplete(t *testing.T) {
	german := regexp.MustCompile(`(?i)[äöüß]|\b(ist|sind|nicht|kein|keine|und|ohne|mit|liegt|muss|weder|leer|abgelaufen|zeile)\b`)
	literal := regexp.MustCompile(`(?:fmt\.Errorf|errors\.New)\(("(?:[^"\\]|\\.)*")`)
	files, _ := filepath.Glob("../connector/*.go")
	for _, path := range append(files, "../authn/oidc.go", "../api/connectors.go") {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range literal.FindAllStringSubmatch(string(src), -1) {
			s, _ := strconv.Unquote(m[1])
			if got := Technical(En, verbs.ReplaceAllString(s, "7")); german.MatchString(got) {
				t.Errorf("%s: noch deutsch: %q", path, got)
			}
		}
	}
}
