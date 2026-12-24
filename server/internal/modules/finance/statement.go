package finance

import (
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/txn"
)

// closingDocSQL erkennt Abschlussbelege d und deren Gegenbelege.
const closingDocSQL = `EXISTS (SELECT 1 FROM fiscal_closing_document f WHERE f.tenant_id = d.tenant_id AND f.gl_document_id IN (d.id, d.reversal_of))`

// accountResult ist ein Konto in einer Währung, Soll minus Haben.
type accountResult struct {
	Currency, Number, Name, Kind string
	Balance                      int64 // Bestand am Ende, mit Abschlussbelegen
	Movement                     int64 // Bewegung im Zeitraum, ohne Abschlussbelege
}

// report sind Bilanz und GuV einer Währung mit natürlichem Vorzeichen.
type report struct {
	Currency                              string
	Assets, Liabilities, Equity, Unclosed int64 // Unclosed: Ergebnis auf noch nicht abgeschlossenen Erfolgskonten
	Revenue, Expense                      int64
}

func (r report) profit() int64 { return r.Revenue - r.Expense }

// natural dreht Passiva, Eigenkapital und Ertrag, damit der übliche Saldo positiv ist.
func natural(kind string, v int64) int64 {
	if kind == "ASSET" || kind == "EXPENSE" {
		return v
	}
	return -v
}

func isProfitLoss(kind string) bool { return slices.Contains(profitLoss, kind) }

// queryStatement liest alle Konten mit Bestand oder Bewegung; currency leer = alle Währungen.
func queryStatement(c *txn.Ctx, from, to time.Time, currency string) ([]accountResult, []report, error) {
	rows, err := c.Tx.Query(c, `
		SELECT * FROM (
			SELECT x.currency, a.number, a.name, a.kind, (sum(x.amount)*100)::bigint AS balance,
			       (coalesce(sum(x.amount) FILTER (WHERE x.posting_date >= $2 AND NOT x.closing), 0)*100)::bigint AS movement
			FROM (SELECT i.account_id, d.currency, d.posting_date, `+closingDocSQL+` AS closing,
			             CASE i.side WHEN 'DEBIT' THEN i.amount ELSE -i.amount END AS amount
			      FROM gl_item i JOIN gl_document d ON d.tenant_id = i.tenant_id AND d.id = i.document_id
			      WHERE i.tenant_id = $1 AND d.posting_date <= $3 AND ($4 = '' OR d.currency = $4)) x
			JOIN gl_account a ON a.tenant_id = $1 AND a.id = x.account_id
			GROUP BY x.currency, a.number, a.name, a.kind) s
		WHERE balance <> 0 OR (movement <> 0 AND kind IN ('REVENUE','EXPENSE'))
		ORDER BY currency, number`, c.TenantID, from, to, currency)
	if err != nil {
		return nil, nil, err
	}
	accounts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[accountResult])
	if err != nil {
		return nil, nil, err
	}
	var out []report
	for _, a := range accounts {
		if len(out) == 0 || out[len(out)-1].Currency != a.Currency {
			out = append(out, report{Currency: a.Currency})
		}
		r := &out[len(out)-1]
		switch a.Kind {
		case "ASSET":
			r.Assets += a.Balance
		case "LIABILITY":
			r.Liabilities -= a.Balance
		case "EQUITY":
			r.Equity -= a.Balance
		case "REVENUE":
			r.Revenue -= a.Movement
			r.Unclosed -= a.Balance
		case "EXPENSE":
			r.Expense += a.Movement
			r.Unclosed -= a.Balance
		}
	}
	return accounts, out, nil
}

// statementTables sind die Tabellen Summen, GuV und Bilanz.
func statementTables(accounts []accountResult, reports []report) []txn.Table {
	text := func(field, header string, width int) txn.Column {
		return txn.Column{Field: field, Header: header, Type: txn.Char, Width: width}
	}
	unclosed := amountCol("unclosed", "Ergebnis ohne Abschluss")
	unclosed.Width = 200
	sums := txn.Table{Name: "totals", Title: "Summen je Währung", Rows: [][]string{}, Columns: []txn.Column{
		text("currency", "Währung", 80), amountCol("revenue", "Ertrag"), amountCol("expense", "Aufwand"), amountCol("profit", "Ergebnis"),
		amountCol("assets", "Aktiva"), amountCol("liabilities", "Verbindlichkeiten"), amountCol("equity", "Eigenkapital"),
		unclosed,
	}}
	details := []txn.Column{text("currency", "Währung", 80), text("kind", "Kontenart", 190), text("number", "Konto", 110),
		text("name", "Bezeichnung", 260), amountCol("amount", "Betrag")}
	profit := txn.Table{Name: "profit_loss", Title: "Gewinn- und Verlustrechnung", Rows: [][]string{}, Columns: details}
	balance := txn.Table{Name: "balance_sheet", Title: "Bilanz", Rows: [][]string{}, Columns: details}
	for _, r := range reports {
		sums.Rows = append(sums.Rows, []string{r.Currency, money(r.Revenue), money(r.Expense), money(r.profit()),
			money(r.Assets), money(r.Liabilities), money(r.Equity), money(r.Unclosed)})
		// Ertrag vor Aufwand, Aktiva vor Passiva vor Eigenkapital
		for _, kind := range []string{"REVENUE", "EXPENSE", "ASSET", "LIABILITY", "EQUITY"} {
			for _, a := range accounts {
				if a.Currency != r.Currency || a.Kind != kind {
					continue
				}
				t, v := &balance, a.Balance
				if isProfitLoss(kind) {
					t, v = &profit, a.Movement
				}
				if v != 0 {
					t.Rows = append(t.Rows, []string{r.Currency, kindText(kind), a.Number, a.Name, money(natural(kind, v))})
				}
			}
		}
		if p := r.profit(); r.Revenue != 0 || r.Expense != 0 {
			profit.Rows = append(profit.Rows, []string{r.Currency, txn.T("Ergebnis"), "", profitText(p), money(p)})
		}
		if r.Unclosed != 0 {
			balance.Rows = append(balance.Rows, []string{r.Currency, kindText("EQUITY"), "", txn.T("Ergebnis ohne Abschluss"), money(r.Unclosed)})
		}
	}
	return []txn.Table{sums, profit, balance}
}

func profitText(v int64) string {
	if v < 0 {
		return txn.T("Jahresfehlbetrag oder Verlust")
	}
	return txn.T("Jahresüberschuss oder Gewinn")
}

// financialStatement ist FC10.
type financialStatement struct{}

func (financialStatement) Start(*txn.Ctx) (*txn.Screen, error) {
	now := today()
	return statementForm(time.Date(now.Year(), 1, 1, 0, 0, 0, 0, time.UTC), now, ""), nil
}

func (financialStatement) Input(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	from, err := parseDate(in, "from", "Zeitraum von")
	if err != nil {
		return nil, err
	}
	to, err := parseDate(in, "to", "Bilanzstichtag")
	if err != nil {
		return nil, err
	}
	if to.Before(from) {
		return nil, txn.FieldErrorf("to", "Der Bilanzstichtag liegt vor dem Beginn des Zeitraums")
	}
	currency := in.Get("currency")
	if err := txn.OneOf("currency", "Währung", currency, allCurrencies); err != nil {
		return nil, err
	}
	accounts, reports, err := queryStatement(c, from, to, currency)
	if err != nil {
		return nil, err
	}
	s := statementForm(from, to, currency).AddTable(statementTables(accounts, reports)...)
	if len(reports) == 0 {
		s.Msg("I", "Keine Buchungen bis zum Bilanzstichtag")
	}
	return s, nil
}

var allCurrencies = append([]txn.Option{{Value: "", Text: txn.T("Alle Währungen")}}, txn.Currencies...)

func statementForm(from, to time.Time, currency string) *txn.Screen {
	return txn.NewScreen("FC10.1", "Bilanz und GuV").Add(
		txn.Field{Name: "from", Label: "Zeitraum von", Type: txn.Date, Required: true, Value: txn.FormatDate(from)},
		txn.Field{Name: "to", Label: "Bilanzstichtag", Type: txn.Date, Required: true, Value: txn.FormatDate(to)},
		txn.Field{Name: "currency", Label: "Währung", Type: txn.Select, Options: allCurrencies, Value: strings.TrimSpace(currency)},
	).Fn(okExecute, "Ausführen", "▶", "recommended")
}
