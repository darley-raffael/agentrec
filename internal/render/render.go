// Package render formats query results as recview, .arec records, JSON or tables.
package render

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/darley-raffael/agentrec/internal/arec"
)

// Table is a query result.
type Table struct {
	Type    string
	Total   int           // records that matched
	Records []*arec.Block // records shown (after limit)
	Fields  []string      // projection; nil = every field present in Records
	IsList  func(field string) bool
	Values  func(r *arec.Block, field string) []string // nil: the stored values
	// Expanded maps a reference field and one of its values to the
	// referenced record (query expand); Extra holds those records grouped by
	// type, rendered after the main table in recview and rec.
	Expanded map[string]map[string]*arec.Block
	// ExpandedSchema tells, for each referenced record, which fields are
	// lists and how to read values (each target file has its own schema).
	ExpandedSchema map[*arec.Block]Schema
	Extra          []Table
}

// Schema is what rendering needs from the schema of a file.
type Schema struct {
	IsList func(field string) bool
	Values func(r *arec.Block, field string) []string
}

func (t Table) columns() []string {
	if len(t.Fields) > 0 {
		return t.Fields
	}
	seen := map[string]bool{}
	var cols []string
	for _, r := range t.Records {
		for _, f := range r.Fields() {
			if !seen[f.Name] {
				seen[f.Name] = true
				cols = append(cols, f.Name)
			}
		}
	}
	return cols
}

func header(t Table, sep string, cols []string) string {
	name := t.Type
	if name == "" {
		name = "Record"
	}
	count := strconv.Itoa(t.Total)
	if len(t.Records) < t.Total {
		count = fmt.Sprintf("%d/%d", len(t.Records), t.Total)
	}
	return fmt.Sprintf("%s[%s]{%s}", name, count, strings.Join(cols, sep))
}

func (t Table) values(r *arec.Block, field string) []string {
	if t.Values != nil {
		return t.Values(r, field)
	}
	return r.GetAll(field)
}

// escapeText escapes a value of a column that is not a list: like EscapeCell,
// but ';' stays as is (ajustes-do-piloto RN-3).
func escapeText(v string) string {
	r := strings.NewReplacer(`\`, `\\`, "|", `\|`, "\n", `\n`)
	return r.Replace(v)
}

// EscapeCell escapes a value for recview: \\ \| \; \n.
func EscapeCell(v string) string {
	r := strings.NewReplacer(`\`, `\\`, "|", `\|`, ";", `\;`, "\n", `\n`)
	return r.Replace(v)
}

// Recview renders the compact view (RN-14): a header
// Type[shown/total]{f1|f2}, then one line per record, '|' between fields,
// ';' between repeated values, empty cell for a missing field.
func Recview(t Table) string {
	cols := t.columns()
	var sb strings.Builder
	sb.WriteString(header(t, "|", cols) + "\n")
	for _, r := range t.Records {
		for i, c := range cols {
			if i > 0 {
				sb.WriteByte('|')
			}
			vals := t.values(r, c)
			list := t.IsList == nil || t.IsList(c) // ';' only needs escaping where it separates items
			for j, v := range vals {
				if j > 0 {
					sb.WriteByte(';')
				}
				if list {
					sb.WriteString(EscapeCell(v))
				} else {
					sb.WriteString(escapeText(v))
				}
			}
		}
		sb.WriteByte('\n')
	}
	for _, x := range t.Extra {
		sb.WriteString(Recview(x))
	}
	return sb.String()
}

// DecodeRecview parses recview text back into rows of cells (each cell a list
// of values), treating every column as a list. It is the inverse of Recview
// for tables without IsList; DecodeRecviewWith handles the others.
func DecodeRecview(s string) (header string, rows [][][]string, err error) {
	return DecodeRecviewWith(s, nil)
}

// DecodeRecviewWith is DecodeRecview where isList tells which columns are
// lists; in the other columns ';' is plain text.
func DecodeRecviewWith(s string, isList func(col string) bool) (header string, rows [][][]string, err error) {
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	if len(lines) == 0 {
		return "", nil, fmt.Errorf("empty recview")
	}
	header = lines[0]
	var cols []string
	if i, j := strings.Index(header, "{"), strings.LastIndex(header, "}"); i >= 0 && j > i {
		cols = strings.Split(header[i+1:j], "|")
	}
	listCol := func(n int) bool { return isList == nil || n >= len(cols) || isList(cols[n]) }
	for _, line := range lines[1:] {
		var row [][]string
		var cell []string
		var cur strings.Builder
		for i := 0; i < len(line); i++ {
			c := line[i]
			switch {
			case c == '\\' && i+1 < len(line):
				i++
				if line[i] == 'n' {
					cur.WriteByte('\n')
				} else {
					cur.WriteByte(line[i])
				}
			case c == ';' && listCol(len(row)):
				cell = append(cell, cur.String())
				cur.Reset()
			case c == '|':
				cell = append(cell, cur.String())
				row = append(row, cell)
				cell, cur = nil, strings.Builder{}
			default:
				cur.WriteByte(c)
			}
		}
		cell = append(cell, cur.String())
		row = append(row, cell)
		rows = append(rows, row)
	}
	return header, rows, nil
}

// Rec renders the records in canonical .arec form, separated by blank
// lines; with a projection, only those fields (computed and provenance ones
// included).
func Rec(t Table) string {
	cols := t.Fields
	var parts []string
	for _, r := range t.Records {
		var b *arec.Block
		if len(cols) > 0 {
			var fs []arec.Field
			for _, c := range cols { // in the order of the projection
				if f, ok := r.Field(c); ok {
					fs = append(fs, f)
					continue
				}
				// computed fields (derived, provenance) have no stored line
				switch vals := t.values(r, c); {
				case len(vals) == 1 && (t.IsList == nil || !t.IsList(c)):
					fs = append(fs, arec.Field{Name: c, Value: vals[0]})
				case len(vals) > 0:
					fs = append(fs, arec.Field{Name: c, List: true, Items: vals})
				}
			}
			b = arec.NewRecord(fs)
		} else {
			b = arec.NewRecord(r.Fields()) // provenance only when projected (RN-32)
		}
		parts = append(parts, b.Canonical("\n"))
	}
	head := fmt.Sprintf("# %s: %d of %d records\n", typeOr(t.Type), len(t.Records), t.Total)
	out := head + strings.Join(parts, "\n")
	for _, x := range t.Extra {
		out += "\n" + Rec(x)
	}
	return out
}

func typeOr(s string) string {
	if s == "" {
		return "Record"
	}
	return s
}

// object converts an expanded record to a JSON object; lists are arrays.
func object(b *arec.Block, values func(*arec.Block, string) []string, isList func(string) bool) map[string]any {
	if values == nil {
		values = func(r *arec.Block, f string) []string { return r.GetAll(f) }
	}
	m := map[string]any{}
	for _, f := range b.Fields() {
		if _, done := m[f.Name]; done {
			continue
		}
		vals := values(b, f.Name)
		if len(vals) > 1 || (isList != nil && isList(f.Name)) {
			if vals == nil {
				vals = []string{}
			}
			m[f.Name] = vals
		} else if len(vals) == 1 {
			m[f.Name] = vals[0]
		}
	}
	return m
}

// JSON renders {"type","total","shown","records":[{field: value|[values]}]}.
func JSON(t Table) string {
	cols := t.columns()
	recs := make([]map[string]any, 0, len(t.Records))
	for _, r := range t.Records {
		m := map[string]any{}
		for _, c := range cols {
			raw := t.values(r, c)
			vals := make([]any, 0, len(raw))
			for _, v := range raw {
				if b := t.Expanded[c][v]; b != nil {
					sc := t.ExpandedSchema[b]
					vals = append(vals, object(b, sc.Values, sc.IsList))
				} else {
					vals = append(vals, v)
				}
			}
			isList := t.IsList != nil && t.IsList(c)
			switch {
			case len(vals) == 0:
			case len(vals) > 1 || isList:
				m[c] = vals
			default:
				m[c] = vals[0]
			}
		}
		recs = append(recs, m)
	}
	out := map[string]any{"type": typeOr(t.Type), "total": t.Total, "shown": len(t.Records), "records": recs}
	b, _ := json.MarshalIndent(out, "", "  ")
	return string(b) + "\n"
}

// Groups is an aggregate result: one row per group (aggregate RN-5).
type Groups struct {
	Type   string
	Total  int // groups before limit
	Cols   []string
	Rows   [][]string
	Metric map[string]bool // metric columns: JSON number when the value is a number literal, null when empty
}

func (g Groups) header(sep string) string {
	count := strconv.Itoa(g.Total)
	if len(g.Rows) < g.Total {
		count = fmt.Sprintf("%d/%d", len(g.Rows), g.Total)
	}
	return fmt.Sprintf("%s[%s]{%s}", typeOr(g.Type), count, strings.Join(g.Cols, sep))
}

// Recview renders the groups like the compact view of records.
func (g Groups) Recview() string {
	var sb strings.Builder
	sb.WriteString(g.header("|") + "\n")
	for _, row := range g.Rows {
		for i, v := range row {
			if i > 0 {
				sb.WriteByte('|')
			}
			sb.WriteString(EscapeCell(v))
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

// Rec renders one block per group, "column: value".
func (g Groups) Rec() string {
	var parts []string
	for _, row := range g.Rows {
		var sb strings.Builder
		for i, v := range row {
			fmt.Fprintf(&sb, "%s: %s\n", g.Cols[i], strings.ReplaceAll(v, "\n", "\n+ "))
		}
		parts = append(parts, sb.String())
	}
	return fmt.Sprintf("# %s: %d of %d groups\n", typeOr(g.Type), len(g.Rows), g.Total) + strings.Join(parts, "\n")
}

var jsonNumber = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)

// JSON renders {"type","total","shown","groups":[{column: value}]}; metric
// columns are numbers, missing values are null.
func (g Groups) JSON() string {
	groups := make([]map[string]any, 0, len(g.Rows))
	for _, row := range g.Rows {
		m := map[string]any{}
		for i, v := range row {
			c := g.Cols[i]
			switch {
			case g.Metric[c] && v == "":
				m[c] = nil
			case g.Metric[c] && jsonNumber.MatchString(v):
				m[c] = json.Number(v) // the value as computed or stored, without float rounding
			default:
				m[c] = v
			}
		}
		groups = append(groups, m)
	}
	out := map[string]any{"type": typeOr(g.Type), "total": g.Total, "shown": len(g.Rows), "groups": groups}
	b, _ := json.MarshalIndent(out, "", "  ")
	return string(b) + "\n"
}

// ---------- formats for humans (derivados-e-formatos RN-6 to RN-9) ----------

func countLine(typ string, shown, total int, unit string) string {
	if total == 1 {
		unit = strings.TrimSuffix(unit, "s")
	}
	if shown == total {
		return fmt.Sprintf("%s: %d %s", typeOr(typ), total, unit)
	}
	return fmt.Sprintf("%s: %d of %d %s", typeOr(typ), shown, total, unit)
}

// grid renders an aligned text table (md false) or a Markdown table.
func grid(title string, cols []string, rows [][]string, width int, md bool) string {
	if len(cols) == 0 {
		return title + "\n"
	}
	clean := func(v string, cut bool) string {
		if md {
			v = strings.ReplaceAll(v, `\`, `\\`)
			v = strings.ReplaceAll(v, "|", `\|`)
			return strings.ReplaceAll(v, "\n", "<br>")
		}
		v = strings.ReplaceAll(strings.ReplaceAll(v, "\n", "↵"), "\t", " ")
		if r := []rune(v); cut && width > 0 && len(r) > width {
			v = string(r[:width-1]) + "…"
		}
		return v
	}
	head := make([]string, len(cols))
	for i, c := range cols {
		head[i] = clean(c, false) // column names are never cut
	}
	body := make([][]string, len(rows))
	for i, row := range rows {
		body[i] = make([]string, len(cols))
		for j := range cols {
			if j < len(row) {
				body[i][j] = clean(row[j], true)
			}
		}
	}
	var sb strings.Builder
	sb.WriteString(title + "\n\n")
	if md {
		line := func(cells []string) { sb.WriteString("| " + strings.Join(cells, " | ") + " |\n") }
		line(head)
		seps := make([]string, len(cols))
		for i := range seps {
			seps[i] = "---"
		}
		sb.WriteString("|" + strings.Join(seps, "|") + "|\n")
		for _, r := range body {
			line(r)
		}
		return sb.String()
	}
	w := make([]int, len(cols))
	for i, c := range head {
		w[i] = utf8.RuneCountInString(c)
	}
	for _, r := range body {
		for i, c := range r {
			w[i] = max(w[i], utf8.RuneCountInString(c))
		}
	}
	line := func(cells []string) {
		var parts []string
		for i, c := range cells {
			parts = append(parts, c+strings.Repeat(" ", w[i]-utf8.RuneCountInString(c)))
		}
		sb.WriteString(strings.TrimRight(strings.Join(parts, "  "), " ") + "\n")
	}
	line(head)
	seps := make([]string, len(cols))
	for i := range seps {
		seps[i] = strings.Repeat("-", w[i])
	}
	line(seps)
	for _, r := range body {
		line(r)
	}
	return sb.String()
}

func (t Table) grid(width int, md bool) string {
	cols := t.columns()
	rows := make([][]string, len(t.Records))
	for i, r := range t.Records {
		rows[i] = make([]string, len(cols))
		for j, c := range cols {
			rows[i][j] = strings.Join(t.values(r, c), ", ")
		}
	}
	out := grid(countLine(t.Type, len(t.Records), t.Total, "records"), cols, rows, width, md)
	for _, x := range t.Extra {
		out += "\n" + x.grid(width, md)
	}
	return out
}

// Text renders an aligned table for terminals; cells longer than width
// runes are cut with "…" (0 = no limit).
func (t Table) Text(width int) string { return t.grid(width, false) }

// Markdown renders a Markdown table.
func (t Table) Markdown() string { return t.grid(0, true) }

// Text renders the groups as an aligned table.
func (g Groups) Text(width int) string {
	return grid(countLine(g.Type, len(g.Rows), g.Total, "groups"), g.Cols, g.Rows, width, false)
}

// Markdown renders the groups as a Markdown table.
func (g Groups) Markdown() string {
	return grid(countLine(g.Type, len(g.Rows), g.Total, "groups"), g.Cols, g.Rows, 0, true)
}
