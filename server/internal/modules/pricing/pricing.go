// Package pricing enthält Preislisten mit Staffeln (VK11, VK13, ME11, ME13), die
// Preisfindung für Bestellung und Kundenauftrag sowie das Rechnen mit Rabatten.
package pricing

import (
	"errors"
	"math/big"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/modules/finance"
	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/txn"
)

// Seiten einer Preisliste (price_condition.side).
const (
	Purchase = "PURCHASE"
	Sales    = "SALES"
)

// Herkunft eines Preises (price_source der Auftragsposition).
const (
	Manual   = "MANUAL"
	Partner  = "PARTNER"
	List     = "LIST"
	Material = "MATERIAL"
	Invoice  = "INVOICE" // Retoure und Gutschrift: Wert der Faktura
)

// Automatic meldet, ob der Preis aus der Preisfindung stammt.
func Automatic(source string) bool {
	return source == Partner || source == List || source == Material
}

// SourceText ist die Herkunft zur Anzeige.
func SourceText(source string) string {
	switch source {
	case Manual:
		return txn.T("Manuell")
	case Partner:
		return txn.T("Partnerpreis")
	case List:
		return txn.T("Preisliste")
	case Material:
		return txn.T("Materialpreis")
	case Invoice:
		return txn.T("Faktura")
	}
	return ""
}

// Request beschreibt, wofür ein Preis gesucht wird.
type Request struct {
	Side     string
	Partner  uuid.UUID // Nil: nur allgemeine Preise
	Material master.Material
	Currency string
	Date     time.Time
	Quantity int64 // 3 Nachkommastellen, in der Basismengeneinheit
}

// Find sucht den Preis: Partnerpreis vor allgemeiner Liste vor Materialpreis, je Ebene
// die größte erreichte Staffel. Eine Ebene ohne erreichte Staffel zählt nicht.
func Find(c *txn.Ctx, r Request) (price int64, source string, found bool, err error) {
	var own bool
	err = c.Tx.QueryRow(c, `SELECT (price*100)::bigint, partner_id IS NOT NULL FROM price_condition
		WHERE tenant_id = $1 AND side = $2 AND material_id = $3 AND currency = $4 AND $5::date BETWEEN valid_from AND valid_to
			AND min_quantity <= $6::text::numeric AND (partner_id IS NULL OR partner_id = $7)
		ORDER BY partner_id IS NULL, valid_from DESC, min_quantity DESC LIMIT 1`,
		c.TenantID, r.Side, r.Material.ID, r.Currency, r.Date, txn.SQLDecimal(r.Quantity, 3), r.Partner).Scan(&price, &own)
	switch {
	case err == nil && own:
		return price, Partner, true, nil
	case err == nil:
		return price, List, true, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return 0, "", false, err
	case r.Material.Currency == r.Currency:
		return r.Material.Price, Material, true, nil
	}
	return 0, "", false, nil
}

// Discount ist der Rabatt aus Prozentsatz (Hundertstel) und Betrag auf value, zusammen
// höchstens value.
func Discount(value, percent, amount int64) (int64, error) {
	if percent > 10000 {
		return 0, txn.Errorf("Rabatt darf höchstens 100 %% betragen")
	}
	d := finance.Share(value, percent, 10000) + amount
	if d > value {
		return 0, txn.Errorf("Rabatt %s ist höher als der Wert %s", txn.FormatDecimal(d, 2), txn.FormatDecimal(value, 2))
	}
	return d, nil
}

// Distribute verteilt total im Verhältnis der Werte, höchstens bis zu deren Höhe. Anteile
// werden abgerundet, den Rest nimmt die letzte Position, die ihn tragen kann. total darf
// die Summe der Werte nicht übersteigen.
func Distribute(total int64, values []int64) []int64 {
	out := make([]int64, len(values))
	var sum int64
	for _, v := range values {
		sum += v
	}
	if sum == 0 {
		return out
	}
	rest := total
	for i, v := range values {
		p := new(big.Int).Mul(big.NewInt(total), big.NewInt(v))
		out[i] = p.Quo(p, big.NewInt(sum)).Int64()
		rest -= out[i]
	}
	for i := len(values) - 1; i >= 0 && rest > 0; i-- {
		n := min(rest, values[i]-out[i])
		out[i] += n
		rest -= n
	}
	return out
}
