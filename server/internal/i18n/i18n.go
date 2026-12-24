// Package i18n übersetzt Servertexte erst bei der Ausgabe. Schlüssel ist der
// deutsche Text (bei Formaten samt Verben); die englischen Texte stehen in
// en/*.json, eine Datei je Modul.
//
// T verpackt Format und Argumente in eine Marke, die Resolve je Sprache
// auflöst. So wechselt eine offene Maske die Sprache, ohne neu gelesen zu
// werden, und Benutzerdaten werden nie versehentlich übersetzt. Marken gehören
// nur in Maskentexte: Das Trennzeichen NUL lehnt PostgreSQL ab, eine
// versehentlich gespeicherte Marke fällt also sofort auf.
package i18n

import (
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
)

const (
	De  = "de"
	En  = "en"
	sep = "\x00"
)

//go:embed en/*.json
var files embed.FS

var en = load()

func load() map[string]string {
	entries, err := files.ReadDir("en")
	if err != nil {
		panic(err)
	}
	all := map[string]string{}
	for _, e := range entries {
		data, err := files.ReadFile("en/" + e.Name())
		if err != nil {
			panic(err)
		}
		var m map[string]string
		if err := json.Unmarshal(data, &m); err != nil {
			panic(fmt.Sprintf("i18n: %s: %v", e.Name(), err))
		}
		for k, v := range m {
			if old, dup := all[k]; dup && old != v {
				panic(fmt.Sprintf("i18n: %s: %q ist schon anders übersetzt (%q)", e.Name(), k, old))
			}
			all[k] = v
			if e.Name() == "errors.json" {
				fragments = append(fragments, newFragment(k, v))
			}
		}
	}
	// Längere zuerst, damit kurze Texte keine Teile längerer ersetzen.
	slices.SortFunc(fragments, func(a, b fragment) int { return b.size - a.size })
	return all
}

// fragment übersetzt einen technischen Fehlertext innerhalb eines fertigen Textes.
type fragment struct {
	size int
	from *regexp.Regexp
	to   string
}

var fragments []fragment

func newFragment(key, english string) fragment {
	var b strings.Builder
	last := 0
	for _, m := range verbs.FindAllStringIndex(key, -1) {
		b.WriteString(regexp.QuoteMeta(key[last:m[0]]))
		if m[1] == len(key) {
			b.WriteString("(.+)")
		} else {
			b.WriteString("(.+?)")
		}
		last = m[1]
	}
	b.WriteString(regexp.QuoteMeta(key[last:]))
	n := 0
	to := verbs.ReplaceAllStringFunc(strings.ReplaceAll(english, "$", "$$"), func(string) string {
		n++
		return fmt.Sprintf("${%d}", n)
	})
	return fragment{size: len(key), from: regexp.MustCompile(b.String()), to: to}
}

// Technical übersetzt fertige deutsche Fehlertexte aus en/errors.json, etwa von
// Connectoren: Sie werden samt Ursache protokolliert und erst später angezeigt.
func Technical(lang, s string) string {
	if lang != En {
		return s
	}
	for _, f := range fragments {
		s = f.from.ReplaceAllString(s, f.to)
	}
	return s
}

// OnMissing meldet Texte ohne Übersetzung; nur für Tests.
var OnMissing func(key string)

var verbs = regexp.MustCompile(`%(\[\d+\])?[-+# 0]*\d*(\.\d+)?[a-zA-Z%]`)

// Known sagt, ob key übersetzt ist oder keinen übersetzbaren Text enthält.
func Known(key string) bool {
	_, ok := en[key]
	return ok || !strings.ContainsFunc(verbs.ReplaceAllString(key, ""), func(r rune) bool {
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r > 127
	})
}

type mark struct {
	Key  string `json:"k"`
	Args []arg  `json:"a,omitempty"`
}

type arg struct {
	S *string  `json:"s,omitempty"`
	I *int64   `json:"i,omitempty"`
	F *float64 `json:"f,omitempty"`
}

// T verpackt einen übersetzbaren Text. Argumente dürfen selbst Marken sein
// (T, Text oder ein Fehler mit Marke).
func T(format string, args ...any) string {
	if false {
		_ = fmt.Sprintf(format, args...) // go vet prüft T damit wie Printf
	}
	return pack(format, args)
}

// Text verpackt einen festen Text aus einer Variablen, etwa eine Bezeichnung.
func Text(key string) string {
	if key == "" || strings.Contains(key, sep) {
		return key
	}
	return pack(key, nil)
}

func pack(key string, args []any) string {
	t := mark{Key: key}
	for _, a := range args {
		v := reflect.ValueOf(a)
		switch {
		case isText(a):
			s := fmt.Sprint(a)
			if m, ok := a.(interface{ Marked() string }); ok {
				s = m.Marked()
			}
			t.Args = append(t.Args, arg{S: &s})
		case v.IsValid() && v.CanInt():
			i := v.Int()
			t.Args = append(t.Args, arg{I: &i})
		case v.IsValid() && v.CanUint():
			i := int64(v.Uint())
			t.Args = append(t.Args, arg{I: &i})
		case v.IsValid() && v.CanFloat():
			f := v.Float()
			t.Args = append(t.Args, arg{F: &f})
		default:
			s := fmt.Sprint(a)
			t.Args = append(t.Args, arg{S: &s})
		}
	}
	data, _ := json.Marshal(t)
	return sep + base64.RawStdEncoding.EncodeToString(data) + sep
}

func isText(a any) bool {
	switch a.(type) {
	case string, error, fmt.Stringer:
		return true
	}
	return false
}

// Resolve ersetzt alle Marken in s durch den Text der Sprache; der Rest bleibt.
func Resolve(lang, s string) string {
	if !strings.Contains(s, sep) {
		return s
	}
	parts := strings.Split(s, sep)
	for i := 1; i < len(parts); i += 2 {
		var t mark
		data, err := base64.RawStdEncoding.DecodeString(parts[i])
		if err != nil || json.Unmarshal(data, &t) != nil {
			continue
		}
		format := translate(lang, t.Key)
		if len(t.Args) == 0 {
			parts[i] = strings.ReplaceAll(format, "%%", "%")
			continue
		}
		args := make([]any, len(t.Args))
		for n, a := range t.Args {
			switch {
			case a.S != nil:
				args[n] = Resolve(lang, *a.S)
			case a.I != nil:
				args[n] = *a.I
			case a.F != nil:
				args[n] = *a.F
			}
		}
		parts[i] = fmt.Sprintf(format, args...)
	}
	return strings.Join(parts, "")
}

// Label übersetzt einen festen Text; Marken werden aufgelöst. Nur für Stellen,
// an denen nie Benutzerdaten stehen (Bezeichnungen, Überschriften, Tasten).
func Label(lang, s string) string {
	if strings.Contains(s, sep) {
		return Resolve(lang, s)
	}
	return translate(lang, s)
}

func translate(lang, key string) string {
	if v, ok := en[key]; ok {
		if lang == En {
			return v
		}
		return key
	}
	if OnMissing != nil && !Known(key) {
		OnMissing(key)
	}
	return key
}

// Match wählt die Sprache aus einem Kürzel oder Accept-Language; sonst Deutsch.
func Match(s string) string {
	if len(s) >= 2 && strings.EqualFold(s[:2], En) && (len(s) == 2 || strings.ContainsRune("-_,;", rune(s[2]))) {
		return En
	}
	return De
}
