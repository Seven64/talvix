package finance

import (
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/txn"
)

const (
	periodOpen   = "OPEN"
	periodLocked = "LOCKED"
)

var periodStates = []txn.Option{
	{Value: periodOpen, Text: txn.T("Offen")},
	{Value: periodLocked, Text: txn.T("Gesperrt")},
}

func periodKey(year, period int) string { return fmt.Sprintf("%02d/%d", period, year) }

func periodLockKey(c *txn.Ctx) string { return "posting_period:" + c.TenantID.String() }

// checkPeriod verlangt eine offene Buchungsperiode. Die geteilte Sperre lässt
// eine gleichzeitige Periodensperre warten, bis diese Buchung abgeschlossen ist.
func checkPeriod(c *txn.Ctx, date time.Time) error {
	if _, err := c.Tx.Exec(c, `SELECT pg_advisory_xact_lock_shared(hashtext($1))`, periodLockKey(c)); err != nil {
		return err
	}
	var locked bool
	year, month := date.Year(), int(date.Month())
	if err := c.Tx.QueryRow(c, `SELECT EXISTS (SELECT 1 FROM posting_period
		WHERE tenant_id = $1 AND fiscal_year = $2 AND period = $3 AND locked)`, c.TenantID, year, month).Scan(&locked); err != nil {
		return err
	}
	if locked {
		return txn.Errorf("Buchungsperiode %s ist gesperrt. Bitte ein anderes Buchungsdatum wählen", periodKey(year, month))
	}
	// Auch ein früheres, bei seinem Abschluss leeres Jahr ist zu: Sonst ändert sich der Vortrag nachträglich.
	var closed *int
	if err := c.Tx.QueryRow(c, `SELECT max(fiscal_year) FROM fiscal_closing WHERE tenant_id = $1 AND fiscal_year >= $2 AND reopened_at IS NULL`,
		c.TenantID, year).Scan(&closed); err != nil {
		return err
	}
	if closed != nil {
		return txn.FieldErrorf("posting_date", "Geschäftsjahr %d ist abgeschlossen. Bitte ein späteres Buchungsdatum wählen", *closed)
	}
	return nil
}

// periods ist OB52.
type periods struct {
	year  int
	shown [12]string // zuletzt gelesener Stand
}

type periodRow struct {
	period    int
	state     string
	documents int
	changed   string
}

func (p *periods) Start(c *txn.Ctx) (*txn.Screen, error) { return p.load(c, today().Year()) }

func (p *periods) load(c *txn.Ctx, year int) (*txn.Screen, error) {
	list, err := queryPeriods(c, year)
	if err != nil {
		return nil, err
	}
	p.year = year
	for i, r := range list {
		p.shown[i] = r.state
	}
	return periodScreen(year, list), nil
}

func queryPeriods(c *txn.Ctx, year int) ([]periodRow, error) {
	rows, err := c.Tx.Query(c, `
		SELECT n, CASE WHEN p.locked THEN 'LOCKED' ELSE 'OPEN' END,
		       (SELECT count(*) FROM gl_document d WHERE d.tenant_id = $1 AND d.fiscal_year = $2
		          AND extract(month FROM d.posting_date) = n),
		       coalesce(to_char(p.changed_at, 'DD.MM.YYYY HH24:MI') || coalesce(' ' || u.username, ''), '')
		FROM generate_series(1, 12) n
		LEFT JOIN posting_period p ON p.tenant_id = $1 AND p.fiscal_year = $2 AND p.period = n
		LEFT JOIN user_account u ON u.tenant_id = $1 AND u.id::text = p.changed_by
		ORDER BY n`, c.TenantID, year)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (r periodRow, err error) {
		err = row.Scan(&r.period, &r.state, &r.documents, &r.changed)
		return
	})
}

func periodScreen(year int, list []periodRow) *txn.Screen {
	t := txn.Table{Name: "periods", Title: "Buchungsperioden", Editable: true, FixedRows: true, Columns: []txn.Column{
		{Field: "period", Header: "Periode", Type: txn.Char, Width: 100},
		{Field: "state", Header: "Status", Type: txn.Select, Width: 140, Editable: true, Options: periodStates},
		{Field: "documents", Header: "Anzahl Belege", Type: txn.Char, Width: 120, Align: "right"},
		{Field: "changed", Header: "Zuletzt geändert", Type: txn.Char, Width: 240},
	}}
	for _, r := range list {
		t.Rows = append(t.Rows, []string{periodKey(year, r.period), r.state, strconv.Itoa(r.documents), r.changed})
	}
	return txn.NewScreen("OB52.1", "Buchungsperioden pflegen").Add(
		txn.Field{Name: "year", Label: "Geschäftsjahr", Type: txn.Numc, Length: 4, Required: true, Value: strconv.Itoa(year)},
	).AddTable(t).Fn(txn.OKSave, "Sichern", "💾", "recommended")
}

func (p *periods) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	year, err := parseYear(in.Get("year"))
	if err != nil {
		return nil, err
	}
	if year != p.year {
		if in.OK == txn.OKSave {
			return nil, txn.FieldErrorf("year", "Bitte das neue Geschäftsjahr zuerst mit ENTER laden")
		}
		return p.load(c, year)
	}

	// Nur was hier umgestellt wurde, wird geschrieben; so überschreibt niemand
	// eine gleichzeitige Änderung an einer anderen Periode.
	want := map[int]string{}
	for _, r := range in.Rows["periods"] {
		n, err := strconv.Atoi(r[txn.RowNo])
		if err != nil || n < 1 || n > 12 {
			return nil, txn.Errorf("Zeile nicht gefunden")
		}
		if err := txn.OneOf("", "Status", r["state"], periodStates); err != nil {
			return nil, err
		}
		if r["state"] != p.shown[n-1] {
			want[n] = r["state"]
		}
	}
	if in.OK != txn.OKSave {
		list, err := queryPeriods(c, year)
		if err != nil {
			return nil, err
		}
		for n, state := range want {
			list[n-1].state = state
		}
		s := periodScreen(year, list)
		if len(want) > 0 {
			s.Msg("I", "Änderungen sind noch nicht gesichert")
		}
		return s, nil
	}
	if len(want) == 0 {
		s, err := p.load(c, year)
		if err != nil {
			return nil, err
		}
		return s.Msg("I", "Es wurde nichts geändert"), nil
	}
	if err := lockPeriodsExclusive(c); err != nil {
		return nil, err
	}
	if closed, err := activeClosing(c, year); err != nil {
		return nil, err
	} else if closed != nil {
		return nil, txn.Errorf("Geschäftsjahr %d ist abgeschlossen. Bitte zuerst den Abschluss in FAGLGVTR zurücknehmen", year)
	}
	for n := 1; n <= 12; n++ {
		state, changed := want[n]
		if !changed {
			continue
		}
		if _, err := c.Tx.Exec(c, `INSERT INTO posting_period (tenant_id, fiscal_year, period, locked, changed_by) VALUES ($1,$2,$3,$4,$5)
			ON CONFLICT (tenant_id, fiscal_year, period) DO UPDATE SET locked = EXCLUDED.locked, changed_at = now(), changed_by = EXCLUDED.changed_by`,
			c.TenantID, year, n, state == periodLocked, c.UserID.String()); err != nil {
			return nil, err
		}
		if err := c.Audit("update", "posting_period", periodKey(year, n), map[string]any{"state": p.shown[n-1]}, map[string]any{"state": state}); err != nil {
			return nil, err
		}
	}
	s, err := p.load(c, year)
	if err != nil {
		return nil, err
	}
	return s.Msg("S", "%d Buchungsperioden geändert", len(want)), nil
}
