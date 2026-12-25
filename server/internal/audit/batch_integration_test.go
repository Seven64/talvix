package audit

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
)

// Append und AppendAll gemischt und gleichzeitig ergeben eine einzige, nachrechenbare Kette.
func TestIntegrationAppendAllGemischt(t *testing.T) {
	p := testPool(t)
	tenant := newTenant(t, p)
	ctx := context.Background()
	// Schlüsselreihenfolge, Umlaute, Zahlen und nil: Hier unterscheidet sich jsonb vom JSON-Text.
	entry := func(g, i int) Entry {
		return Entry{TenantID: tenant, Actor: "t", Action: "create", ObjType: "material", ObjID: fmt.Sprintf("%d-%d", g, i),
			NewValue: map[string]any{"zz": 1.50, "a": "Grüße <&> \u2028", "note": nil, "n": i}}
	}
	const workers, rounds, size = 6, 5, 7
	errs := make(chan error, workers*rounds)
	var wg sync.WaitGroup
	for g := range workers {
		wg.Go(func() {
			for r := range rounds {
				errs <- p.WithTenant(ctx, tenant, func(tx pgx.Tx) error {
					if err := Append(ctx, tx, entry(g, r*100)); err != nil {
						return err
					}
					list := make([]Entry, size)
					for i := range list {
						list[i] = entry(g, r*100+i+1)
					}
					if err := AppendAll(ctx, tx, list); err != nil {
						return err
					}
					return Append(ctx, tx, entry(g, r*100+size+1))
				})
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := p.WithTenant(ctx, tenant, func(tx pgx.Tx) error {
		if err := AppendAll(ctx, tx, nil); err != nil {
			return err
		}
		res, err := Verify(ctx, tx, tenant)
		if err != nil {
			return err
		}
		if want := int64(workers * rounds * (size + 2)); res.BrokenID != 0 || res.Checked != want || res.Legacy != 0 {
			t.Errorf("Verify: %+v, erwartet %d Einträge ohne Befund", res, want)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
