package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
)

// TestComputeHash prüft die Hash-Formel gegen eine unabhängige Berechnung
// (und dass Zeitstempel und Vorgänger-Hash in den Hash eingehen).
func TestComputeHash(t *testing.T) {
	tenant := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	e := Entry{TenantID: tenant, Actor: "admin", Action: "change", ObjType: "user", ObjID: "42"}
	ts := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)

	payload := fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%s", "abc", "admin", "change", "user:42", "null", "null", tenant, ts.Format(time.RFC3339Nano))
	sum := sha256.Sum256([]byte(payload))
	want := hex.EncodeToString(sum[:])

	got := computeHash("abc", e, []byte("null"), []byte("null"), ts)
	if got != want {
		t.Fatalf("Hash falsch:\n got %s\nwant %s", got, want)
	}
	if len(got) != 64 {
		t.Fatalf("Hash-Länge falsch: %d", len(got))
	}

	// Anderer Vorgänger oder Zeitstempel → anderer Hash (Ketten-/Zeitbindung).
	if computeHash("xyz", e, []byte("null"), []byte("null"), ts) == got {
		t.Fatal("prev_hash muss Einfluss haben")
	}
	if computeHash("abc", e, []byte("null"), []byte("null"), ts.Add(time.Second)) == got {
		t.Fatal("Zeitstempel muss Einfluss haben")
	}
}
