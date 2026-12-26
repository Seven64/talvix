package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/talvix/server/internal/i18n"
	"github.com/talvix/server/internal/modules/pos"
	"github.com/talvix/server/internal/txn"
)

const (
	scopePOS       = "pos"
	posPath        = "/api/v1/pos/"
	maxPOSBody     = 1 << 20
	maxPOSProducts = 500
)

func (s *Server) registerPOS() {
	s.mux.HandleFunc("POST /api/v1/pos/sales", RequireAuth(s.pool, s.takeSale))
	s.mux.HandleFunc("GET /api/v1/pos/sales", RequireAuth(s.pool, s.findSale))
	s.mux.HandleFunc("GET /api/v1/pos/products", RequireAuth(s.pool, s.posProducts))
}

// keyMayCall begrenzt API-Keys auf ihren Zweck: Die Kassenschnittstelle verlangt den Scope
// "pos", und ein Key, der nur diesen hat, darf sonst nichts. So bleibt der Schaden klein,
// wenn der Schlüssel einer Kasse abhandenkommt.
func keyMayCall(path string, scopes []string) bool {
	if strings.HasPrefix(path, posPath) {
		return containsString(scopes, scopePOS) || containsString(scopes, "*")
	}
	for _, scope := range scopes {
		if scope != scopePOS {
			return true
		}
	}
	return len(scopes) == 0
}

// decimal ist eine Dezimalzahl als JSON-Zahl oder Text, immer mit Punkt und exakt.
type decimal string

func (d *decimal) UnmarshalJSON(b []byte) error {
	var s string
	if len(b) > 0 && b[0] == '"' {
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
	} else {
		s = string(b)
	}
	*d = decimal(s)
	return nil
}

func (d decimal) parse(label string, scale int) (int64, error) {
	s, negative := strings.CutPrefix(string(d), "-")
	if s == "" || strings.Trim(s, "0123456789.") != "" || strings.Count(s, ".") > 1 {
		return 0, txn.Errorf("%s: „%s“ ist keine gültige Zahl", txn.Label(label), string(d))
	}
	v, err := txn.ParseDecimal(label, s, scale)
	if negative {
		v = -v
	}
	return v, err
}

type saleRequest struct {
	Register string `json:"register"`
	Receipt  string `json:"receipt"`
	Date     string `json:"date"`
	Currency string `json:"currency"`
	Lines    []struct {
		Code        string  `json:"code"`
		Description string  `json:"description"`
		Quantity    decimal `json:"quantity"`
		Gross       decimal `json:"gross"`
		TaxRate     decimal `json:"tax_rate"`
	} `json:"lines"`
	Payments []struct {
		Method string  `json:"method"`
		Amount decimal `json:"amount"`
	} `json:"payments"`
}

func (r *saleRequest) sale() (s pos.Sale, err error) {
	s.Register, s.Receipt = strings.TrimSpace(r.Register), strings.TrimSpace(r.Receipt)
	if s.Date, err = time.Parse(time.DateOnly, r.Date); err != nil {
		return s, txn.Errorf("date muss die Form JJJJ-MM-TT haben")
	}
	if r.Currency != "" && r.Currency != pos.Currency {
		return s, txn.Errorf("Kassenumsätze sind nur in %s möglich", pos.Currency)
	}
	for _, l := range r.Lines {
		line := pos.Line{Code: strings.TrimSpace(l.Code), Description: strings.TrimSpace(l.Description)}
		if line.Quantity, err = l.Quantity.parse("Menge", 3); err != nil {
			return s, err
		}
		if line.Gross, err = l.Gross.parse("Brutto", 2); err != nil {
			return s, err
		}
		if line.TaxRate, err = l.TaxRate.parse("Steuersatz", 2); err != nil {
			return s, err
		}
		s.Lines = append(s.Lines, line)
	}
	for _, p := range r.Payments {
		amount, err := p.Amount.parse("Zahlung", 2)
		if err != nil {
			return s, err
		}
		switch p.Method {
		case "cash":
			s.Cash += amount
		case "card":
			s.Card += amount
		default:
			return s, txn.Errorf("method muss cash oder card sein")
		}
	}
	return s, nil
}

type saleResponse struct {
	Register   string `json:"register"`
	Receipt    string `json:"receipt"`
	Status     string `json:"status"`
	Message    string `json:"message"`
	GLDocument string `json:"gl_document"`
}

func saleJSON(st pos.State) saleResponse {
	return saleResponse{st.Register, st.Receipt, st.Status, st.Message, st.Document}
}

// posStep führt fn als Schritt von ZKASSE aus: im Mandanten, mit deren Recht. false: Die Antwort ist schon geschrieben.
func (s *Server) posStep(w http.ResponseWriter, r *http.Request, what string, fn func(c *txn.Ctx) error) bool {
	ctx := r.Context()
	c := &txn.Ctx{Context: ctx, TenantID: TenantFromCtx(ctx), UserID: UserFromCtx(ctx), Code: pos.Code}
	err := s.pool.WithTenant(ctx, c.TenantID, func(tx pgx.Tx) error {
		c.Tx = tx
		if err := CheckPermission(ctx, tx, "transaction", pos.Code, "execute"); err != nil {
			return err
		}
		return fn(c)
	})
	var user *txn.UserError
	switch {
	case err == nil:
		return true
	case errors.Is(err, pos.ErrConflict):
		writeError(w, http.StatusConflict, "POS_RECEIPT_CONFLICT", "Unter dieser Bonnummer ist schon ein anderer Umsatz gespeichert")
	case errors.As(err, &user):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"type": "error", "code": "POS_INVALID_SALE",
			"message": i18n.Resolve(w.Header().Get("Content-Language"), user.Text)})
	default:
		permErr(w, what, err)
	}
	return false
}

// takeSale speichert einen Umsatz und bucht ihn. 201 neu, 200 schon bekannt; in beiden
// Fällen ist er sicher gespeichert, auch wenn er mit status OPEN noch auf eine Klärung wartet.
func (s *Server) takeSale(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPOSBody))
	dec.DisallowUnknownFields()
	var req saleRequest
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_INVALID_JSON", "ungültiger JSON-Body")
		return
	}
	var st pos.State
	var created bool
	if !s.posStep(w, r, "pos-sale", func(c *txn.Ctx) error {
		sale, err := req.sale()
		if err != nil {
			return err
		}
		st, created, err = pos.Take(c, sale, pos.FromAPI)
		return err
	}) {
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, saleJSON(st))
}

func (s *Server) findSale(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var st pos.State
	if s.posStep(w, r, "pos-find", func(c *txn.Ctx) (err error) {
		st, err = pos.Find(c, q.Get("register"), q.Get("receipt"))
		return err
	}) {
		writeJSON(w, http.StatusOK, saleJSON(st))
	}
}

func (s *Server) posProducts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, err := strconv.Atoi(q.Get("limit"))
	if err != nil || limit < 1 || limit > maxPOSProducts {
		limit = maxPOSProducts
	}
	list := []pos.Product{}
	if s.posStep(w, r, "pos-products", func(c *txn.Ctx) error {
		found, err := pos.Products(c, q.Get("after"), limit)
		list = append(list, found...)
		return err
	}) {
		next := ""
		if len(list) == limit {
			next = list[limit-1].Number
		}
		writeJSON(w, http.StatusOK, map[string]any{"products": list, "next": next})
	}
}
