package connector

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// ---------- CSV (Quelle) ----------

type csvFileConnector struct{ Base }

func newCSVFileConnector() csvFileConnector {
	return csvFileConnector{Base: Base{
		ConnectorID: "file_csv", ConnectorName: "CSV-Datei",
		ConnectorDesc: "CSV-Datei vom Server-Dateisystem (unterhalb TALVIX_IMPORT_DIR) oder inline (content) einlesen.",
		Source:        true,
		ExampleJSON:   `{"path":"import/demo.csv","has_header":true,"delimiter":","}`,
	}}
}

func parseCSV(data []byte, delimiter string, hasHeader bool) ([]Row, error) {
	r := csv.NewReader(bytes.NewReader(data))
	if delimiter != "" {
		r.Comma = []rune(delimiter)[0]
	}
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	records, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("csv parse: %w", err)
	}
	var headers []string
	start := 0
	if hasHeader && len(records) > 0 {
		headers = records[0]
		start = 1
	}
	var rows []Row
	for i := start; i < len(records); i++ {
		rec := records[i]
		row := Row{}
		if headers != nil {
			for j, h := range headers {
				v := ""
				if j < len(rec) {
					v = rec[j]
				}
				row[h] = v
			}
		} else {
			for j, v := range rec {
				row[fmt.Sprintf("col%d", j+1)] = v
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func (c csvFileConnector) Test(ctx context.Context, cfg Config) error {
	data, err := readInput(cfg)
	if err != nil {
		return err
	}
	_, err = parseCSV(data, cfg.GetString("delimiter", ","), cfg.GetBool("has_header", true))
	return err
}

func (c csvFileConnector) Extract(ctx context.Context, cfg Config, job JobContext) ([]Row, error) {
	data, err := readInput(cfg)
	if err != nil {
		return nil, err
	}
	rows, err := parseCSV(data, cfg.GetString("delimiter", ","), cfg.GetBool("has_header", true))
	return limitRows(rows, jobLimit(job)), err
}

func jobLimit(job JobContext) int {
	if job.Limit > 0 {
		return job.Limit
	}
	return 10000
}

// ---------- JSON (Quelle) ----------

type jsonFileConnector struct{ Base }

func newJSONFileConnector() jsonFileConnector {
	return jsonFileConnector{Base: Base{
		ConnectorID: "file_json", ConnectorName: "JSON-Datei",
		ConnectorDesc: "JSON-Array von Objekten (oder Objekt mit rows/items/value-Array) einlesen.",
		Source:        true,
		ExampleJSON:   `{"path":"import/demo.json"}`,
	}}
}

func parseJSONRows(data []byte) ([]Row, error) {
	var raw any
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("json parse: %w", err)
	}
	arr, ok := extractArray(raw)
	if !ok {
		return nil, fmt.Errorf("json: kein Array und kein rows/items/value-Feld gefunden")
	}
	var rows []Row
	for _, item := range arr {
		if obj, ok := item.(map[string]any); ok {
			rows = append(rows, Row(obj))
		} else {
			rows = append(rows, Row{"value": item})
		}
	}
	return rows, nil
}

func extractArray(v any) ([]any, bool) {
	switch t := v.(type) {
	case []any:
		return t, true
	case map[string]any:
		for _, key := range []string{"rows", "items", "value", "results", "data"} {
			if arr, ok := t[key].([]any); ok {
				return arr, true
			}
		}
	}
	return nil, false
}

func (c jsonFileConnector) Test(ctx context.Context, cfg Config) error {
	data, err := readInput(cfg)
	if err != nil {
		return err
	}
	_, err = parseJSONRows(data)
	return err
}

func (c jsonFileConnector) Extract(ctx context.Context, cfg Config, job JobContext) ([]Row, error) {
	data, err := readInput(cfg)
	if err != nil {
		return nil, err
	}
	rows, err := parseJSONRows(data)
	return limitRows(rows, jobLimit(job)), err
}

// ---------- XML (Quelle) ----------

type xmlFileConnector struct{ Base }

func newXMLFileConnector() xmlFileConnector {
	return xmlFileConnector{Base: Base{
		ConnectorID: "file_xml", ConnectorName: "XML-Datei",
		ConnectorDesc: "XML mit wiederkehrenden Datensatz-Elementen (record_element, Default 'row'); Kindelemente werden zu Feldern.",
		Source:        true,
		ExampleJSON:   `{"path":"import/demo.xml","record_element":"row"}`,
	}}
}

func parseXMLRows(data []byte, recordElement string) ([]Row, error) {
	if recordElement == "" {
		recordElement = "row"
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	var rows []Row
	var current Row
	var fieldName string
	var fieldText strings.Builder
	depth := 0
	recordDepth := -1
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("xml parse: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if t.Name.Local == recordElement && recordDepth < 0 {
				current = Row{}
				recordDepth = depth
				for _, attr := range t.Attr {
					current[attr.Name.Local] = attr.Value
				}
			} else if recordDepth >= 0 && depth == recordDepth+1 {
				fieldName = t.Name.Local
				fieldText.Reset()
			}
		case xml.CharData:
			if fieldName != "" {
				fieldText.Write([]byte(t))
			}
		case xml.EndElement:
			if recordDepth >= 0 && depth == recordDepth+1 && fieldName != "" {
				current[fieldName] = strings.TrimSpace(fieldText.String())
				fieldName = ""
			}
			if recordDepth >= 0 && depth == recordDepth && t.Name.Local == recordElement {
				rows = append(rows, current)
				current = nil
				recordDepth = -1
			}
			depth--
		}
	}
	return rows, nil
}

func (c xmlFileConnector) Test(ctx context.Context, cfg Config) error {
	data, err := readInput(cfg)
	if err != nil {
		return err
	}
	_, err = parseXMLRows(data, cfg.GetString("record_element", "row"))
	return err
}

func (c xmlFileConnector) Extract(ctx context.Context, cfg Config, job JobContext) ([]Row, error) {
	data, err := readInput(cfg)
	if err != nil {
		return nil, err
	}
	rows, err := parseXMLRows(data, cfg.GetString("record_element", "row"))
	return limitRows(rows, jobLimit(job)), err
}

// ---------- XLSX (Quelle, nur Stdlib: ZIP + XML) ----------

type xlsxFileConnector struct{ Base }

func newXLSXFileConnector() xlsxFileConnector {
	return xlsxFileConnector{Base: Base{
		ConnectorID: "file_xlsx", ConnectorName: "Excel-Datei (XLSX)",
		ConnectorDesc: "Erste Tabelle einer XLSX-Datei; erste Zeile ist die Kopfzeile (außer has_header=false).",
		Source:        true,
		ExampleJSON:   `{"path":"import/demo.xlsx","has_header":true}`,
	}}
}

func parseXLSX(data []byte, hasHeader bool) ([]Row, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("xlsx öffnen: %w", err)
	}
	var shared []string
	var sheetData []byte
	for _, f := range zr.File {
		switch f.Name {
		case "xl/sharedStrings.xml":
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			raw, _ := io.ReadAll(rc)
			rc.Close()
			shared = parseSharedStrings(raw)
		case "xl/worksheets/sheet1.xml":
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			sheetData, _ = io.ReadAll(rc)
			rc.Close()
		}
	}
	if sheetData == nil {
		return nil, fmt.Errorf("xlsx: xl/worksheets/sheet1.xml nicht gefunden")
	}
	grid := parseSheetXML(sheetData, shared)
	var headers []string
	start := 0
	if hasHeader && len(grid) > 0 {
		headers = grid[0]
		start = 1
	}
	var rows []Row
	for i := start; i < len(grid); i++ {
		row := Row{}
		for j, v := range grid[i] {
			key := fmt.Sprintf("col%d", j+1)
			if headers != nil && j < len(headers) {
				key = headers[j]
			}
			row[key] = v
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func parseSharedStrings(data []byte) []string {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var out []string
	var cur strings.Builder
	inT := false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "t" {
				inT = true
				cur.Reset()
			}
		case xml.CharData:
			if inT {
				cur.Write([]byte(t))
			}
		case xml.EndElement:
			if t.Name.Local == "t" {
				inT = false
			}
			if t.Name.Local == "si" {
				out = append(out, cur.String())
			}
		}
	}
	return out
}

func columnIndex(ref string) int {
	col := 0
	for _, ch := range ref {
		if ch >= 'A' && ch <= 'Z' {
			col = col*26 + int(ch-'A'+1)
		} else {
			break
		}
	}
	return col - 1
}

func parseSheetXML(data []byte, shared []string) [][]string {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var grid [][]string
	var row []string
	var cellType string
	var cellRef string
	var cellText strings.Builder
	inCell := false
	flushCell := func() {
		if !inCell {
			return
		}
		idx := columnIndex(cellRef)
		if idx < 0 {
			idx = len(row)
		}
		for len(row) <= idx {
			row = append(row, "")
		}
		v := cellText.String()
		if cellType == "s" {
			if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 0 && n < len(shared) {
				v = shared[n]
			}
		}
		row[idx] = v
		cellText.Reset()
		inCell = false
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				row = []string{}
			case "c":
				inCell = true
				cellText.Reset()
				cellType, cellRef = "", ""
				for _, a := range t.Attr {
					if a.Name.Local == "t" {
						cellType = a.Value
					}
					if a.Name.Local == "r" {
						cellRef = a.Value
					}
				}
			}
		case xml.CharData:
			if inCell {
				cellText.Write([]byte(t))
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "c":
				flushCell()
			case "row":
				grid = append(grid, row)
				row = nil
			}
		}
	}
	return grid
}

func (c xlsxFileConnector) Test(ctx context.Context, cfg Config) error {
	data, err := readInput(cfg)
	if err != nil {
		return err
	}
	_, err = parseXLSX(data, cfg.GetBool("has_header", true))
	return err
}

func (c xlsxFileConnector) Extract(ctx context.Context, cfg Config, job JobContext) ([]Row, error) {
	data, err := readInput(cfg)
	if err != nil {
		return nil, err
	}
	rows, err := parseXLSX(data, cfg.GetBool("has_header", true))
	return limitRows(rows, jobLimit(job)), err
}

// ---------- LDIF (Quelle) ----------

type ldifFileConnector struct{ Base }

func newLDIFFileConnector() ldifFileConnector {
	return ldifFileConnector{Base: Base{
		ConnectorID: "file_ldif", ConnectorName: "LDIF-Datei",
		ConnectorDesc: "LDAP-Dateninterchange-Format (Einträge mit dn: und Attributen) einlesen.",
		Source:        true,
		ExampleJSON:   `{"path":"import/demo.ldif"}`,
	}}
}

func parseLDIF(data []byte) ([]Row, error) {
	var rows []Row
	var current Row
	flush := func() {
		if current != nil {
			rows = append(rows, current)
			current = nil
		}
	}
	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		if strings.HasPrefix(line, " ") && current != nil && len(current) > 0 {
			// Fortsetzungszeile: an letztes Feld anhängen (vereinfacht an dn)
			continue
		}
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.Index(line, ":")
		if idx < 0 {
			continue
		}
		attr := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		val = strings.TrimPrefix(val, " ")
		if current == nil {
			current = Row{}
		}
		if attr == "dn" {
			current["dn"] = val
			continue
		}
		if existing, ok := current[attr]; ok {
			current[attr] = fmt.Sprintf("%v; %s", existing, val)
		} else {
			current[attr] = val
		}
	}
	flush()
	return rows, nil
}

func (c ldifFileConnector) Test(ctx context.Context, cfg Config) error {
	data, err := readInput(cfg)
	if err != nil {
		return err
	}
	_, err = parseLDIF(data)
	return err
}

func (c ldifFileConnector) Extract(ctx context.Context, cfg Config, job JobContext) ([]Row, error) {
	data, err := readInput(cfg)
	if err != nil {
		return nil, err
	}
	rows, err := parseLDIF(data)
	return limitRows(rows, jobLimit(job)), err
}

// ---------- IDoc-artige Datei (Quelle) ----------

type idocFileConnector struct{ Base }

func newIDocFileConnector() idocFileConnector {
	return idocFileConnector{Base: Base{
		ConnectorID: "file_idoc", ConnectorName: "IDoc-Datei (vereinfacht)",
		ConnectorDesc: "Zeilenformat TAG|feld=wert|feld=wert; Datensätze beginnen mit record_tag (Default HEAD).",
		Source:        true,
		ExampleJSON:   `{"path":"import/demo.idoc","record_tag":"HEAD"}`,
	}}
}

func parseIDoc(data []byte, recordTag string) []Row {
	if recordTag == "" {
		recordTag = "HEAD"
	}
	var rows []Row
	var current Row
	flush := func() {
		if current != nil {
			rows = append(rows, current)
			current = nil
		}
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "|")
		tag := strings.TrimSpace(parts[0])
		if tag == recordTag {
			flush()
			current = Row{"_segment": tag}
		} else if current == nil {
			current = Row{"_segment": tag}
		}
		for _, p := range parts[1:] {
			if kv := strings.SplitN(p, "=", 2); len(kv) == 2 {
				current[strings.TrimSpace(kv[0])] = strings.TrimSpace(kv[1])
			}
		}
	}
	flush()
	return rows
}

func (c idocFileConnector) Test(ctx context.Context, cfg Config) error {
	data, err := readInput(cfg)
	if err != nil {
		return err
	}
	_ = parseIDoc(data, cfg.GetString("record_tag", "HEAD"))
	return nil
}

func (c idocFileConnector) Extract(ctx context.Context, cfg Config, job JobContext) ([]Row, error) {
	data, err := readInput(cfg)
	if err != nil {
		return nil, err
	}
	rows := parseIDoc(data, cfg.GetString("record_tag", "HEAD"))
	return limitRows(rows, jobLimit(job)), nil
}
