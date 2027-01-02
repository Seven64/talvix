package dataimport

import (
	"strings"
	"testing"
	"time"

	"github.com/talvix/server/internal/txn"
)

// Das heutige Datum gilt nach der Ortszeit des Servers. Der Test legt die Zeitzone so, dass es
// dort gerade 00:30 oder 23:30 Uhr ist, und greift damit zu jeder Uhrzeit auf jedem Rechner.
func TestBuchungsdatumOrtszeit(t *testing.T) {
	old := time.Local
	t.Cleanup(func() { time.Local = old })
	for _, tc := range []struct {
		name  string
		clock time.Duration
		days  int // Ortsdatum gegenüber dem Datum in UTC
	}{
		{"00:30, östlich von UTC", 30 * time.Minute, 1},
		{"23:30, westlich von UTC", 23*time.Hour + 30*time.Minute, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now().UTC()
			midnight := now.Truncate(24 * time.Hour)
			day := midnight.AddDate(0, 0, tc.days)
			time.Local = time.FixedZone("Test", int(day.Add(tc.clock).Sub(now).Seconds()))

			s, err := (&program{}).Start(nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range s.Fields {
				if f.Name == "posting_date" && f.Value != txn.FormatDate(day) {
					t.Errorf("Vorschlag = %v, erwartet %s", f.Value, txn.FormatDate(day))
				}
			}
			// Ohne Datei endet ein gültiges Datum erst bei der Dateiauswahl.
			for offset, want := range map[int]string{-1: "Datei auswählen", 0: "Datei auswählen", 1: "nicht in der Zukunft"} {
				_, err := (&program{}).Input(nil, txn.Input{OK: okCheck, Fields: map[string]string{
					"object": "STOCK", "existing": onError, "posting_date": txn.FormatDate(day.AddDate(0, 0, offset))}})
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Errorf("Ortsdatum %+d Tage: Fehler = %v, erwartet %q", offset, err, want)
				}
			}
		})
	}
}
