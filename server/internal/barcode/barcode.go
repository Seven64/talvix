// Package barcode erzeugt Strichcodes zum Drucken: EAN-13, EAN-8 und Code 128.
package barcode

import (
	"errors"
	"strings"
)

// Bars sind die Breiten der Striche und Lücken im Wechsel, beginnend mit einem Strich,
// in Modulen (der Breite des schmalsten Strichs).
type Bars []int

// Quiet ist die nötige freie Fläche auf jeder Seite in Modulen.
const Quiet = 11

// Modules ist die Gesamtbreite ohne Ruhezonen.
func (b Bars) Modules() (n int) {
	for _, w := range b {
		n += w
	}
	return n
}

// ErrInvalid: Code 128 kennt nur druckbare ASCII-Zeichen.
var ErrInvalid = errors.New("barcode: nur druckbare ASCII-Zeichen")

// Encode wählt die Art nach dem Inhalt: 13 oder 8 Ziffern mit richtiger Prüfziffer
// werden EAN, alles andere Code 128. Scanner liefern in jedem Fall wieder code.
func Encode(code string) (Bars, error) {
	if (len(code) == 13 || len(code) == 8) && digits(code) == len(code) && checkDigit(code[:len(code)-1]) == code[len(code)-1] {
		return ean(code), nil
	}
	return code128(code)
}

// checkDigit ist die Prüfziffer nach GS1: von rechts abwechselnd mit 3 und 1 gewichtet.
func checkDigit(digits string) byte {
	sum := 0
	for i := range len(digits) {
		weight := 1
		if i%2 == 0 {
			weight = 3
		}
		sum += weight * int(digits[len(digits)-1-i]-'0')
	}
	return byte('0' + (10-sum%10)%10)
}

// Ziffern im Satz L (Lücke, Strich, Lücke, Strich); R hat dieselben Breiten, G die umgekehrten.
var eanDigits = [10][4]int{{3, 2, 1, 1}, {2, 2, 2, 1}, {2, 1, 2, 2}, {1, 4, 1, 1}, {1, 1, 3, 2}, {1, 2, 3, 1}, {1, 1, 1, 4}, {1, 3, 1, 2}, {1, 2, 1, 3}, {3, 1, 1, 2}}

// Die erste Ziffer eines EAN-13 steckt in der Folge der Sätze der linken Hälfte.
var eanParity = [10]string{"LLLLLL", "LLGLGG", "LLGGLG", "LLGGGL", "LGLLGG", "LGGLLG", "LGGGLL", "LGLGLG", "LGLGGL", "LGGLGL"}

func ean(code string) Bars {
	parity := "LLLL"
	if len(code) == 13 {
		parity, code = eanParity[code[0]-'0'], code[1:]
	}
	half := len(code) / 2
	out := Bars{1, 1, 1}
	for i := range len(code) {
		if i == half {
			out = append(out, 1, 1, 1, 1, 1)
		}
		w := eanDigits[code[i]-'0']
		if i < half && parity[i] == 'G' {
			w = [4]int{w[3], w[2], w[1], w[0]}
		}
		out = append(out, w[:]...)
	}
	return append(out, 1, 1, 1)
}

// Zeichen von Code 128 nach ihrem Wert; 103 bis 105 sind die Startzeichen, 106 das Ende.
var patterns = strings.Fields(`212222 222122 222221 121223 121322 131222 122213 122312 132212 221213 221312 231212 112232 122132 122231 113222
	123122 123221 223211 221132 221231 213212 223112 312131 311222 321122 321221 312212 322112 322211 212123 212321
	232121 111323 131123 131321 112313 132113 132311 211313 231113 231311 112133 112331 132131 113123 113321 133121
	313121 211331 231131 213113 213311 213131 311123 311321 331121 312113 312311 332111 314111 221411 431111 111224
	111422 121124 121421 141122 141221 112214 112412 122114 122411 142112 142211 241211 221114 413111 241112 134111
	111242 121142 121241 114212 124112 124211 411212 421112 421211 212141 214121 412121 111143 111341 131141 114113
	114311 411113 411311 113141 114131 311141 411131 211412 211214 211232 2331112`)

const (
	toC, toB       = 99, 100
	startB, startC = 104, 105
	stop           = 106
)

// digits zählt die Ziffern am Anfang von s.
func digits(s string) (n int) {
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	return n
}

// code128 nutzt für Ziffernfolgen den Satz C (zwei Ziffern je Zeichen), damit der Code schmal bleibt.
func code128(code string) (Bars, error) {
	if code == "" || strings.ContainsFunc(code, func(r rune) bool { return r < ' ' || r > '~' }) {
		return nil, ErrInvalid
	}
	var values []int
	compact := false
	for i := 0; i < len(code); {
		n := digits(code[i:])
		switch {
		case compact && n >= 2:
			values = append(values, int(code[i]-'0')*10+int(code[i+1]-'0'))
			i += 2
			continue
		case compact:
			values, compact = append(values, toB), false
		case n%2 == 0 && (n >= 6 || n >= 4 && (i == 0 || i+n == len(code)) || n == 2 && len(code) == 2):
			compact = true
			if i > 0 {
				values = append(values, toC)
			} else {
				values = append(values, startC)
			}
			continue
		}
		if len(values) == 0 {
			values = append(values, startB)
		}
		values = append(values, int(code[i]-' '))
		i++
	}
	sum := values[0]
	for i, v := range values[1:] {
		sum += (i + 1) * v
	}
	out := Bars{}
	for _, v := range append(values, sum%103, stop) {
		for _, w := range patterns[v] {
			out = append(out, int(w-'0'))
		}
	}
	return out, nil
}
