package master

import (
	"regexp"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/txn"
)

// accountRange sind die Personenkonten einer Rolle.
type accountRange struct {
	first, last int64
	pattern     *regexp.Regexp
}

func accountsOf(role string) accountRange {
	if role == Supplier {
		return accountRange{70000, 99999, regexp.MustCompile(`^[7-9][0-9]{4}$`)}
	}
	return accountRange{10000, 69999, regexp.MustCompile(`^[1-6][0-9]{4}$`)}
}

func (r accountRange) check(account string) error {
	if !r.pattern.MatchString(account) {
		return txn.FieldErrorf("datev_account", "Personenkonto: bitte eine Nummer von %d bis %d angeben", r.first, r.last)
	}
	return nil
}

// checkAccount prüft ein von Hand eingetragenes Personenkonto; self ist der Partner selbst.
func checkAccount(c *txn.Ctx, role, account string, self uuid.UUID) error {
	r := accountsOf(role)
	if err := r.check(account); err != nil {
		return err
	}
	var taken bool
	if err := c.Tx.QueryRow(c, `SELECT EXISTS (SELECT 1 FROM partner WHERE tenant_id = $1 AND datev_account = $2 AND id <> $3)`,
		c.TenantID, account, self).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return txn.FieldErrorf("datev_account", "Personenkonto %s ist schon vergeben", account)
	}
	return nil
}

// nextAccount zieht das nächste freie Personenkonto; von Hand vergebene werden übersprungen.
func nextAccount(c *txn.Ctx, role string) (string, error) {
	r := accountsOf(role)
	for {
		s, err := c.NextNumber("DATEV_"+role, r.first)
		if err != nil {
			return "", err
		}
		if n, err := strconv.ParseInt(s, 10, 64); err != nil || n > r.last {
			return "", txn.FieldErrorf("datev_account", "Der Nummernkreis der Personenkonten (%d bis %d) ist erschöpft", r.first, r.last)
		}
		var taken bool
		if err := c.Tx.QueryRow(c, `SELECT EXISTS (SELECT 1 FROM partner WHERE tenant_id = $1 AND datev_account = $2)`, c.TenantID, s).Scan(&taken); err != nil {
			return "", err
		}
		if !taken {
			return s, nil
		}
	}
}

// nextAccounts zieht count freie Personenkonten auf einmal; reserved wird übersprungen.
func nextAccounts(c *txn.Ctx, role string, count int, reserved map[string]bool) ([]string, error) {
	if count == 0 {
		return nil, nil
	}
	first, err := nextAccount(c, role) // sperrt den Nummernkreis
	if err != nil {
		return nil, err
	}
	rows, err := c.Tx.Query(c, `SELECT datev_account FROM partner WHERE tenant_id = $1 AND datev_account <> ''`, c.TenantID)
	if err != nil {
		return nil, err
	}
	taken, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	for _, a := range taken {
		used[a] = true
	}
	n, err := strconv.ParseInt(first, 10, 64)
	if err != nil {
		return nil, err
	}
	r, out := accountsOf(role), make([]string, 0, count)
	for ; len(out) < count; n++ {
		if n > r.last {
			return nil, txn.FieldErrorf("datev_account", "Der Nummernkreis der Personenkonten (%d bis %d) ist erschöpft", r.first, r.last)
		}
		if a := strconv.FormatInt(n, 10); !used[a] && !reserved[a] {
			out = append(out, a)
		}
	}
	_, err = c.Tx.Exec(c, `UPDATE number_range SET current_nr = $3 WHERE tenant_id = $1 AND obj_name = $2`, c.TenantID, "DATEV_"+role, n-1)
	return out, err
}

// AssignAccounts vergibt Personenkonten an alle Partner ohne Konto, in der Reihenfolge ihrer Nummern.
func AssignAccounts(c *txn.Ctx) (int, error) {
	rows, err := c.Tx.Query(c, `SELECT id, role, number FROM partner WHERE tenant_id = $1 AND datev_account = '' ORDER BY role, length(number), number FOR UPDATE`, c.TenantID)
	if err != nil {
		return 0, err
	}
	type entry struct {
		ID           uuid.UUID
		Role, Number string
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[entry])
	if err != nil {
		return 0, err
	}
	for _, p := range list {
		account, err := nextAccount(c, p.Role)
		if err != nil {
			return 0, err
		}
		if _, err := c.Tx.Exec(c, `UPDATE partner SET datev_account = $3, version = version + 1, changed_at = now(), changed_by = $4
			WHERE tenant_id = $1 AND id = $2`, c.TenantID, p.ID, account, c.UserID.String()); err != nil {
			return 0, err
		}
		if err := c.Audit("update", "partner", p.Number, map[string]any{"role": p.Role, "datev_account": ""}, map[string]any{"role": p.Role, "datev_account": account}); err != nil {
			return 0, err
		}
	}
	return len(list), nil
}
