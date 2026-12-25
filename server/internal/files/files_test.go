package files

import (
	"strings"
	"testing"
)

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{"": "datei", "..": "datei", `C:\tmp\a.csv`: "a.csv", "../../x/ä.xml": "ä.xml",
		"a\r\nb:c.txt": "a__b_c.txt", "x\xff.csv": "x_.csv"} {
		if got := CleanName(in); got != want {
			t.Errorf("%q → %q, erwartet %q", in, got, want)
		}
	}
	if got := CleanName(strings.Repeat("ä", 500)); got != strings.Repeat("ä", maxName) {
		t.Errorf("Länge %d", len([]rune(got)))
	}
}
