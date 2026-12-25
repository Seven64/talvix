package backup

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"
)

// Der Prüfer muss unabhängig davon arbeiten, wo der Datenstrom geteilt ist.
func TestRowScanner(t *testing.T) {
	row := func(content, sum string) string { return "id\t" + sum + "\t" + content + "\trest\n" }
	good := func(content string) string {
		sum := sha256.Sum256([]byte(content))
		return row(`\\x`+hex.EncodeToString([]byte(content)), hex.EncodeToString(sum[:]))
	}
	for _, tc := range []struct {
		name, data  string
		rows, files int64
		ok          bool
	}{
		{"gültig", good("") + good("abc") + good("a\tb\n"), 3, 3, true},
		{"ohne Inhalt", row(`\N`, `\N`) + good("x"), 2, 1, true},
		{"falscher Hash", row(`\\x616263`, fmt.Sprintf("%064d", 0)), 0, 0, false},
		{"halbes Byte", row(`\\x6`, fmt.Sprintf("%064d", 0)), 0, 0, false},
		{"kein Hex", row(`\\xzz`, fmt.Sprintf("%064d", 0)), 0, 0, false},
		{"leeres Feld", row(``, fmt.Sprintf("%064d", 0)), 0, 0, false},
		{"zu langer Hash", row(`\\x`, fmt.Sprintf("%065d", 0)), 0, 0, false},
	} {
		for size := 1; size <= len(tc.data); size++ {
			s := &rowScanner{sumCol: 1, contentCol: 2}
			var err error
			for rest := []byte(tc.data); len(rest) > 0 && err == nil; {
				n := min(size, len(rest))
				_, err = s.Write(rest[:n])
				rest = rest[n:]
			}
			if (err == nil) != tc.ok || tc.ok && (s.rows != tc.rows || s.files != tc.files) {
				t.Fatalf("%s, Blockgröße %d: %d Zeilen, %d Dateien, %v", tc.name, size, s.rows, s.files, err)
			}
		}
	}
}
