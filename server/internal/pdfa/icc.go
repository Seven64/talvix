package pdfa

import (
	"bytes"
	"encoding/binary"
	"math"
)

// srgbProfile baut ein ICC-Profil (Version 2.1, Matrix und Tonkurve) für sRGB nach
// IEC 61966-2-1. Selbst erzeugt statt eingebettet: So hängt kein fremdes Profil samt
// Lizenz daran.
func srgbProfile() []byte {
	be := binary.BigEndian
	fixed := func(b *bytes.Buffer, v ...float64) {
		for _, x := range v {
			_ = binary.Write(b, be, int32(math.Round(x*65536)))
		}
	}
	tag := func(kind string, body func(*bytes.Buffer)) []byte {
		b := &bytes.Buffer{}
		b.WriteString(kind)
		b.Write(make([]byte, 4))
		body(b)
		for b.Len()%4 != 0 {
			b.WriteByte(0)
		}
		return b.Bytes()
	}
	xyz := func(v ...float64) []byte { return tag("XYZ ", func(b *bytes.Buffer) { fixed(b, v...) }) }
	const name = "sRGB (TALVIX)"
	desc := tag("desc", func(b *bytes.Buffer) {
		_ = binary.Write(b, be, uint32(len(name)+1))
		b.WriteString(name + "\x00")
		b.Write(make([]byte, 4+4+2+1+67)) // keine Unicode- und Scriptcode-Bezeichnung
	})
	curve := tag("curv", func(b *bytes.Buffer) {
		const n = 1024
		_ = binary.Write(b, be, uint32(n))
		for i := range n {
			v := float64(i) / (n - 1)
			if v <= 0.04045 {
				v /= 12.92
			} else {
				v = math.Pow((v+0.055)/1.055, 2.4)
			}
			_ = binary.Write(b, be, uint16(math.Round(v*65535)))
		}
	})
	tags := []struct {
		sig  string
		data []byte
	}{
		{"desc", desc},
		{"cprt", tag("text", func(b *bytes.Buffer) { b.WriteString("Public Domain\x00") })},
		{"wtpt", xyz(0.9642, 1, 0.8249)},
		// Primärfarben, an D50 angepasst (Bradford).
		{"rXYZ", xyz(0.4360747, 0.2225045, 0.0139322)},
		{"gXYZ", xyz(0.3850649, 0.7168786, 0.0971045)},
		{"bXYZ", xyz(0.1430804, 0.0606169, 0.7141733)},
		{"rTRC", curve}, {"gTRC", curve}, {"bTRC", curve},
	}
	table, data := &bytes.Buffer{}, &bytes.Buffer{}
	_ = binary.Write(table, be, uint32(len(tags)))
	start := 128 + 4 + 12*len(tags)
	curveAt := 0
	for _, t := range tags {
		at := start + data.Len()
		if t.sig[1:] == "TRC" && curveAt > 0 {
			at = curveAt // alle Kanäle teilen eine Kurve
		} else {
			data.Write(t.data)
			if t.sig[1:] == "TRC" {
				curveAt = at
			}
		}
		table.WriteString(t.sig)
		_ = binary.Write(table, be, [2]uint32{uint32(at), uint32(len(t.data))})
	}
	head := &bytes.Buffer{}
	_ = binary.Write(head, be, uint32(start+data.Len()))
	head.Write(make([]byte, 4))
	_ = binary.Write(head, be, uint32(0x02100000))
	head.WriteString("mntrRGB XYZ ")
	_ = binary.Write(head, be, [6]uint16{2026, 1, 1, 0, 0, 0})
	head.WriteString("acsp")
	head.Write(make([]byte, 4+4+4+4+8+4)) // Plattform bis Rendering Intent (perzeptiv)
	fixed(head, 0.9642, 1, 0.8249)
	head.Write(make([]byte, 128-head.Len()))
	return append(append(head.Bytes(), table.Bytes()...), data.Bytes()...)
}
