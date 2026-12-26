package logistics

import (
	"github.com/talvix/server/internal/modules/master"
	"github.com/talvix/server/internal/modules/material"
	"github.com/talvix/server/internal/txn"
)

const okNewProduct = "NEW"

// --- Produkt nachschlagen und anlegen ---

// productScreen zeigt ein Material zum gescannten Code; leer ist number vor dem ersten Scan.
func (p *scanProgram) productScreen(c *txn.Ctx, number string) (*txn.Screen, error) {
	s := txn.NewScreen("ZSCAN.PRODUCT", p.mode.title()).WithBack().Add(scanField()).Fn(txn.OKEnter, "Weiter", "✓", "recommended")
	if number != "" {
		fields, err := material.Summary(c, number)
		if err != nil {
			return nil, err
		}
		s.Add(fields...)
		stock, err := c.Allowed("MMBE")
		if err != nil {
			return nil, err
		}
		if stock {
			list, err := freeMaterials(c, []string{number})
			if err != nil {
				return nil, err
			}
			if m := list[number]; !m.Service {
				s.Add(show("stock", "Bestand", txn.Dec, short(m.Stock)))
			}
		}
		if err := p.labels.Offer(c, s); err != nil {
			return nil, err
		}
	}
	create, err := c.Allowed("MM01")
	if create {
		s.Fn(okNewProduct, "Material anlegen", "➕", "")
	}
	return s, err
}

func (p *scanProgram) productInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	if p.labels.Active() {
		s, err := p.labels.Input(c, in)
		if s != nil || err != nil {
			return s, err
		}
		if s, err = p.productScreen(c, p.product); err == nil {
			p.labels.Close()
		}
		return s, err
	}
	switch in.OK {
	case txn.OKBack:
		return p.toMenu(c)
	case material.OKLabel:
		return p.labels.Open(c, p.product)
	case okNewProduct:
		return p.createScreen(c, in.Get("scan"))
	}
	code := in.Get("scan")
	if code == "" {
		return p.productScreen(c, p.product)
	}
	number, err := master.LookupScanned(c, code)
	if err != nil {
		return nil, err
	}
	if number == "" {
		return p.unknown(c, code)
	}
	s, err := p.productScreen(c, number)
	if err != nil {
		return nil, err
	}
	p.product = number
	return s.Msg("S", "„%s“ gehört zu Material %s", code, number), nil
}

// unknown behandelt einen Code ohne Material: Wer anlegen darf, bekommt die Anlagemaske.
func (p *scanProgram) unknown(c *txn.Ctx, code string) (*txn.Screen, error) {
	ok, err := c.Allowed("MM01")
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, master.UnknownCode("scan", code)
	}
	s, err := p.createScreen(c, code)
	if err != nil {
		return nil, err
	}
	return s.Msg("W", "Zu „%s“ gibt es kein Material. Hier anlegen oder mit „Zurück“ abbrechen", code), nil
}

func (p *scanProgram) createScreen(c *txn.Ctx, code string) (*txn.Screen, error) {
	if err := c.Check("transaction", "MM01", "execute"); err != nil {
		return nil, err
	}
	s := material.NewForm(code)
	p.view = scanCreate
	return s, nil
}

func (p *scanProgram) createInput(c *txn.Ctx, in txn.Input) (*txn.Screen, error) {
	// Aus dem Zählen geöffnet: Die Erfassung wartet in draft.
	counting := p.mode.free != ""
	if in.OK == txn.OKBack {
		if counting {
			p.view = scanFree
			return p.freeScreen(p.draft), nil
		}
		s, err := p.productScreen(c, p.product)
		if err == nil {
			p.view = scanProduct
		}
		return s, err
	}
	if err := c.Check("transaction", "MM01", "execute"); err != nil {
		return nil, err
	}
	number, s, err := material.CreateFromForm(c, in)
	if s != nil || err != nil {
		return s, err
	}
	if !counting {
		if s, err = p.productScreen(c, number); err != nil {
			return nil, err
		}
		p.view, p.product = scanProduct, number
		return s.Msg("S", "Material %s wurde angelegt", number), nil
	}
	draft := p.draft.input()
	step, err := readStep(draft)
	if err != nil {
		return nil, err
	}
	lines, err := p.readFree(c, draft, number, step)
	if err != nil {
		return nil, err
	}
	p.view = scanFree
	return p.freeScreen(freeDraft{p.draft.fields, lines}).Msg("S", "Material %s wurde angelegt und gezählt", number), nil
}

// input sind die erfassten Werte, wie die Maske sie senden würde.
func (d freeDraft) input() txn.Input {
	in := txn.Input{Fields: d.fields, Rows: map[string][]map[string]string{}}
	for _, l := range d.lines {
		in.Rows["items"] = append(in.Rows["items"], map[string]string{"material": l.Number, "quantity": qty(l.count), "price": l.price})
	}
	return in
}
