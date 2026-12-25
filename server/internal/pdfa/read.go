package pdfa

import (
	"bytes"
	"compress/zlib"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
)

// Grenzen für fremde Dateien.
const (
	maxObjects  = 50_000
	maxInflated = 20 << 20 // je Datenstrom
	maxTotal    = 60 << 20 // alle Datenströme einer Datei
)

var (
	// ErrNotPDF: Die Datei beginnt nicht wie ein PDF.
	ErrNotPDF = errors.New("keine PDF-Datei")
	// ErrEncrypted: Verschlüsselte Dateien werden nicht gelesen.
	ErrEncrypted = errors.New("die PDF-Datei ist verschlüsselt")
	// ErrLimit: Die Datei ist zu groß oder zu verschachtelt.
	ErrLimit = errors.New("die PDF-Datei überschreitet die Größengrenzen")
)

// Embedded ist eine eingebettete Datei.
type Embedded struct {
	Name    string
	Content []byte
}

var (
	objectStart = regexp.MustCompile(`(?:^|[\r\n \t>])(\d{1,8})[ \t\r\n]+\d{1,5}[ \t\r\n]+obj\b`)
	encryptKey  = regexp.MustCompile(`/Encrypt[\s\d<]`)
	fileRef     = regexp.MustCompile(`/EF\s*<<[^>]*?/(?:UF|F)\s+(\d{1,8})\s+\d{1,5}\s+R`)
	fileRefTo   = regexp.MustCompile(`/EF\s+(\d{1,8})\s+\d{1,5}\s+R`)
	streamRef   = regexp.MustCompile(`/(?:UF|F)\s+(\d{1,8})\s+\d{1,5}\s+R`)
	lengthKey   = regexp.MustCompile(`/Length\s+(\d{1,10})(\s+\d{1,5}\s+R)?`)
	filterKey   = regexp.MustCompile(`/Filter\s*(\[[^\]]*\]|/[A-Za-z0-9]+)`)
	firstKey    = regexp.MustCompile(`/First\s+(\d{1,8})`)
	countKey    = regexp.MustCompile(`/N\s+(\d{1,8})`)
	objStmKey   = regexp.MustCompile(`/Type\s*/ObjStm\b`)
)

type object struct{ dict, stream []byte }

// EmbeddedFiles liefert die Anhänge einer fremden PDF-Datei. Gelesen werden alle
// Objekte der Reihe nach statt über die Querverweistabelle: Das kommt auch mit
// beschädigten Tabellen zurecht und folgt keinen Verweisen im Kreis. Bei mehreren
// Fassungen eines Objekts gilt wie in PDF die letzte.
func EmbeddedFiles(data []byte) ([]Embedded, error) {
	if i := bytes.Index(data[:min(len(data), 1024)], []byte("%PDF-")); i < 0 {
		return nil, ErrNotPDF
	}
	starts := objectStart.FindAllSubmatchIndex(data, maxObjects+1)
	if len(starts) > maxObjects {
		return nil, ErrLimit
	}
	objects, order, budget := map[int]object{}, []int{}, maxTotal
	add := func(n int, o object) {
		if _, known := objects[n]; !known {
			order = append(order, n)
		}
		objects[n] = o
	}
	end := 0
	for i, s := range starts {
		if s[0] < end { // liegt im Datenstrom des vorigen Objekts
			continue
		}
		n, _ := strconv.Atoi(string(data[s[2]:s[3]]))
		next := len(data)
		if i+1 < len(starts) {
			next = starts[i+1][0]
		}
		o, stop := parseObject(data, s[1], next)
		end = stop
		add(n, o)
	}
	if tail := bytes.LastIndex(data, []byte("trailer")); tail >= 0 && encryptKey.Match(data[tail:]) {
		return nil, ErrEncrypted
	}
	for _, n := range append([]int{}, order...) {
		o := objects[n]
		if o.stream != nil && bytes.Contains(o.dict, []byte("/XRef")) && encryptKey.Match(o.dict) {
			return nil, ErrEncrypted
		}
		if o.stream == nil || !objStmKey.Match(o.dict) {
			continue
		}
		content, err := decode(o, &budget)
		if err != nil {
			if errors.Is(err, ErrLimit) {
				return nil, err
			}
			continue
		}
		first, count := intOf(firstKey, o.dict), intOf(countKey, o.dict)
		if first > len(content) || count > maxObjects || len(objects)+count > maxObjects {
			return nil, ErrLimit
		}
		head := strings.Fields(string(content[:first]))
		for i := 0; i+1 < len(head) && i/2 < count; i += 2 {
			num, err1 := strconv.Atoi(head[i])
			from, err2 := strconv.Atoi(head[i+1])
			to := len(content)
			if i+3 < len(head) {
				if v, err := strconv.Atoi(head[i+3]); err == nil {
					to = first + v
				}
			}
			from += first
			if err1 != nil || err2 != nil || from < first || to > len(content) || from > to {
				continue
			}
			add(num, object{dict: content[from:to]})
		}
	}

	var out []Embedded
	seen := map[int]bool{}
	for _, n := range order {
		dict := objects[n].dict
		ref := intOf(fileRef, dict)
		if ref == 0 {
			if ef := intOf(fileRefTo, dict); ef > 0 {
				ref = intOf(streamRef, objects[ef].dict)
			}
		}
		if ref == 0 || seen[ref] || objects[ref].stream == nil {
			continue
		}
		seen[ref] = true
		content, err := decode(objects[ref], &budget)
		if errors.Is(err, ErrLimit) {
			return nil, err
		}
		if err != nil {
			continue
		}
		out = append(out, Embedded{Name: fileName(dict), Content: content})
	}
	return out, nil
}

func intOf(re *regexp.Regexp, b []byte) int {
	m := re.FindSubmatch(b)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(string(m[1]))
	return n
}

// parseObject liest ab from. next begrenzt Objekte ohne Datenstrom.
func parseObject(data []byte, from, next int) (o object, end int) {
	body := data[from:next]
	i := bytes.Index(body, []byte("stream"))
	if i < 0 {
		return object{dict: body}, next
	}
	o.dict = body[:i]
	start := from + i + len("stream")
	if start < len(data) && data[start] == '\r' {
		start++
	}
	if start < len(data) && data[start] == '\n' {
		start++
	}
	// /Length ist verlässlich, wenn danach endstream folgt; sonst wird danach gesucht.
	if m := lengthKey.FindSubmatch(o.dict); m != nil && m[2] == nil {
		if n, err := strconv.Atoi(string(m[1])); err == nil && n <= len(data)-start &&
			bytes.HasPrefix(bytes.TrimLeft(data[start+n:min(len(data), start+n+16)], "\r\n \t"), []byte("endstream")) {
			o.stream = data[start : start+n]
			return o, start + n
		}
	}
	n := bytes.Index(data[start:], []byte("endstream"))
	if n < 0 {
		n = len(data) - start
	}
	o.stream = data[start : start+n]
	return o, start + n
}

// decode entpackt einen Datenstrom; budget begrenzt die Summe je Datei.
func decode(o object, budget *int) ([]byte, error) {
	out := o.stream
	if m := filterKey.FindSubmatch(o.dict); m != nil {
		switch names := strings.Fields(strings.NewReplacer("[", " ", "]", " ", "/", " ").Replace(string(m[1]))); {
		case len(names) == 0:
		case len(names) == 1 && (names[0] == "FlateDecode" || names[0] == "Fl"):
			if bytes.Contains(o.dict, []byte("/Predictor")) && !bytes.Contains(o.dict, []byte("/Predictor 1 ")) {
				return nil, errors.New("Filterparameter nicht unterstützt")
			}
			z, err := zlib.NewReader(bytes.NewReader(o.stream))
			if err != nil {
				return nil, err
			}
			limit := min(maxInflated, *budget)
			// Ein beschädigtes Ende (fehlende Prüfsumme) ist bei PDF üblich und unschädlich.
			out, err = io.ReadAll(io.LimitReader(z, int64(limit)+1))
			if len(out) > limit {
				return nil, ErrLimit
			}
			if err != nil && len(out) == 0 {
				return nil, err
			}
		default:
			return nil, errors.New("Filter nicht unterstützt")
		}
	}
	if len(out) > *budget {
		return nil, ErrLimit
	}
	*budget -= len(out)
	return out, nil
}

// fileName liest /UF, sonst /F, als (…) oder <…>.
func fileName(dict []byte) string {
	for _, key := range []string{"/UF", "/F"} {
		for rest := dict; ; {
			i := bytes.Index(rest, []byte(key))
			if i < 0 {
				break
			}
			rest = bytes.TrimLeft(rest[i+len(key):], " \r\n\t")
			if len(rest) == 0 {
				break
			}
			switch {
			case rest[0] == '(':
				return decodeText(literal(rest[1:]))
			case rest[0] == '<' && len(rest) > 1 && rest[1] != '<':
				if end := bytes.IndexByte(rest, '>'); end > 0 {
					return decodeText(unhex(rest[1:end]))
				}
			}
		}
	}
	return ""
}

func literal(b []byte) (out []byte) {
	depth := 1
	for i := 0; i < len(b) && len(out) < 1000; i++ {
		switch c := b[i]; c {
		case '\\':
			if i++; i >= len(b) {
				return out
			}
			if b[i] >= '0' && b[i] <= '7' {
				v := 0
				for k := 0; k < 3 && i < len(b) && b[i] >= '0' && b[i] <= '7'; k++ {
					v = v*8 + int(b[i]-'0')
					i++
				}
				i--
				out = append(out, byte(v))
				continue
			}
			out = append(out, b[i])
		case '(':
			depth++
			out = append(out, c)
		case ')':
			if depth--; depth == 0 {
				return out
			}
			out = append(out, c)
		default:
			out = append(out, c)
		}
	}
	return out
}

func unhex(b []byte) (out []byte) {
	digits := bytes.Map(func(r rune) rune {
		if strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return r
		}
		return -1
	}, b)
	if len(digits)%2 == 1 {
		digits = append(digits, '0')
	}
	for i := 0; i+1 < len(digits); i += 2 {
		v, _ := strconv.ParseUint(string(digits[i:i+2]), 16, 8)
		out = append(out, byte(v))
	}
	return out
}

func decodeText(b []byte) string {
	if len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF {
		u := make([]uint16, 0, len(b)/2)
		for i := 2; i+1 < len(b); i += 2 {
			u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
		}
		return string(utf16.Decode(u))
	}
	return strings.ToValidUTF8(string(b), "_")
}
