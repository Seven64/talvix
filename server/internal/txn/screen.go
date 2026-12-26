package txn

import "github.com/talvix/server/internal/files"

// Maskenmodell im Client-Vertrag (client/src/shared/types.ts).

// Feldtypen, die der Client darstellt.
const (
	Char   = "CHAR"
	Text   = "LCHR" // mehrzeilig
	Date   = "DATS" // JJJJMMTT
	Dec    = "DEC"
	Numc   = "NUMC"
	Select = "SELECT"
)

// Standard-Funktionscodes. ENTER und PICK sind immer erlaubt, alle anderen nur,
// wenn die Maske sie als aktive Funktion anbietet.
const (
	OKEnter = "ENTER"
	OKPick  = "PICK"
	OKBack  = "BACK"
	OKSave  = "SAVE"
)

type Option struct {
	Value string `json:"value"`
	Text  string `json:"text"`
}

type Field struct {
	Name     string   `json:"name"`
	Label    string   `json:"label"`
	Type     string   `json:"type"`
	Length   int      `json:"length,omitempty"`
	Decimals int      `json:"decimals,omitempty"`
	Required bool     `json:"required,omitempty"`
	ReadOnly bool     `json:"readonly,omitempty"`
	Secret   bool     `json:"secret,omitempty"` // Eingabe verdeckt, Wert wird nie zurückgegeben
	Value    string   `json:"value"`
	Help     string   `json:"value_help,omitempty"` // Name einer registrierten Wertehilfe
	Options  []Option `json:"options,omitempty"`
	Scan     string   `json:"scan,omitempty"` // Der Client bietet die Kamera an: ScanFill, ScanEnter oder ScanSeries
}

// Was nach einem gelesenen Barcode geschieht. Eine Maske hat höchstens ein Feld mit ScanSeries.
const (
	ScanFill   = "fill"   // nur das Feld füllen
	ScanEnter  = "enter"  // Feld füllen und ENTER senden
	ScanSeries = "series" // wie ScanEnter, aber die Kamera bleibt für den nächsten Code an
)

type Column struct {
	Field    string   `json:"field"`
	Header   string   `json:"header"`
	Type     string   `json:"type"`
	Width    int      `json:"width,omitempty"`
	Align    string   `json:"align,omitempty"`
	Decimals int      `json:"decimals,omitempty"`
	Sortable bool     `json:"sortable,omitempty"`
	Summable bool     `json:"summable,omitempty"`
	Editable bool     `json:"editable,omitempty"`
	Length   int      `json:"length,omitempty"`
	Help     string   `json:"value_help,omitempty"`
	Options  []Option `json:"options,omitempty"`
}

type Table struct {
	Name     string     `json:"name"`
	Title    string     `json:"title,omitempty"`
	Columns  []Column   `json:"columns"`
	Rows     [][]string `json:"rows"`
	Editable bool       `json:"editable,omitempty"` // Zeilen hinzufügen/entfernen erlaubt
	Pickable bool       `json:"pickable,omitempty"` // Doppelklick sendet PICK
	// FixedRows: nur Zellen bearbeiten, keine Zeilen hinzufügen oder entfernen.
	FixedRows bool `json:"fixed_rows,omitempty"`
}

type Function struct {
	Code    string `json:"code"`
	Text    string `json:"text"`
	Icon    string `json:"icon"`
	Enabled bool   `json:"enabled"`
	Type    string `json:"type,omitempty"` // normal | critical | recommended
}

type Message struct {
	Type  string `json:"type"` // E, W, I, S
	Text  string `json:"text"`
	Field string `json:"field,omitempty"`
}

// FlowTable ist der feste Name der Belegfluss-Tabelle. Sie hat genau die Spalten
// KIND, NUMBER, TITLE, DATE, STATUS, AMOUNT, CURRENCY und ist Pickable.
const FlowTable = "DOC_FLOW"

// Flow ergänzt die Tabelle FlowTable um den Graphen: Der Client zeichnet daraus die
// Belegfluss-Ansicht, ein Klick auf einen Beleg sendet PICK mit dessen Zeile.
type Flow struct {
	Current int      `json:"current"` // Zeile des geöffneten Belegs
	Edges   [][2]int `json:"edges"`   // Vorgänger → Nachfolger (Zeilen)
	Tones   []string `json:"tones"`   // je Zeile S (erledigt), W (offen/teilweise), E (storniert) oder leer
}

type guiStatus struct {
	Functions []Function `json:"functions"`
}

type Screen struct {
	ID       string      `json:"screen_id"`
	Title    string      `json:"title"`
	Fields   []Field     `json:"fields"`
	Tables   []Table     `json:"table_controls"`
	Status   guiStatus   `json:"gui_status"`
	Messages []Message   `json:"messages"`
	Flow     *Flow       `json:"doc_flow,omitempty"`
	Files    []files.Ref `json:"files,omitempty"` // zum Herunterladen über GET /api/v1/files/{id}
	// HasBack: „Zurück" (F3) geht an das Programm statt die Transaktion zu beenden.
	HasBack bool `json:"-"`
}

// NewScreen legt eine Maske an; „Zurück" und „Abbrechen" sind immer dabei.
func NewScreen(id, title string) *Screen {
	return &Screen{
		ID: id, Title: title, Fields: []Field{}, Tables: []Table{}, Messages: []Message{},
		Status: guiStatus{Functions: []Function{
			{Code: OKBack, Text: "Zurück", Icon: "↩", Enabled: true},
			{Code: "CANCEL", Text: "Abbrechen", Icon: "✕", Enabled: true},
		}},
	}
}

func (s *Screen) Add(f ...Field) *Screen      { s.Fields = append(s.Fields, f...); return s }
func (s *Screen) AddTable(t ...Table) *Screen { s.Tables = append(s.Tables, t...); return s }

// Fn bietet eine Funktion an; typ ist "", "critical" oder "recommended".
func (s *Screen) Fn(code, text, icon, typ string) *Screen {
	s.Status.Functions = append(s.Status.Functions, Function{Code: code, Text: text, Icon: icon, Enabled: true, Type: typ})
	return s
}

func (s *Screen) WithBack() *Screen { s.HasBack = true; return s }

// Msg hängt eine Meldung an; der Text ist ein Format mit Argumenten.
func (s *Screen) Msg(typ, format string, args ...any) *Screen {
	s.Messages = append(s.Messages, Message{Type: typ, Text: T(format, args...)})
	return s
}

// ReadOnly schaltet alle Felder und Tabellen auf Anzeige.
func (s *Screen) ReadOnly() *Screen {
	for i := range s.Fields {
		s.Fields[i].ReadOnly, s.Fields[i].Required = true, false
	}
	for i := range s.Tables {
		s.Tables[i].Editable = false
		for j := range s.Tables[i].Columns {
			s.Tables[i].Columns[j].Editable = false
		}
	}
	return s
}

func (s *Screen) offers(code string) bool {
	if code == OKEnter || code == OKPick {
		return true
	}
	for _, f := range s.Status.Functions {
		if f.Code == code && f.Enabled {
			return true
		}
	}
	return false
}

func (s *Screen) usesHelp(name string) bool {
	for _, f := range s.Fields {
		if f.Help == name && !f.ReadOnly {
			return true
		}
	}
	for _, t := range s.Tables {
		for _, c := range t.Columns {
			if c.Help == name && c.Editable {
				return true
			}
		}
	}
	return false
}
