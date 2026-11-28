// Package importer converts CSV, JSON and JSONL into a recfile with a deduced
// schema (import-e-upgrade RN-1 to RN-6).
package importer

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/darley-raffael/agentrec/internal/rec"
	"github.com/darley-raffael/agentrec/internal/schema"
)

// Options configure an import.
type Options struct {
	Type       string // record type name (required)
	Key        string // key field (optional, name after conversion)
	From       string // csv, json or jsonl; "" = by the file suffix
	Source     string // file name, for the header comment and the format
	SchemaOnly bool
	Now        time.Time
}

// field is one field of an input record after flattening.
type field struct {
	name   string
	orig   string // path in the source (a.b for nested objects), for messages
	values []string
	list   bool // came from an array
}

type record []field

// Run reads the input and returns the recfile text.
func Run(r io.Reader, o Options) (string, error) {
	if !rec.ValidFieldName(o.Type) {
		return "", fmt.Errorf("invalid type name %q: use letters, digits and '_', starting with a letter", o.Type)
	}
	format := strings.ToLower(o.From)
	if format == "" {
		switch strings.ToLower(filepath.Ext(o.Source)) {
		case ".csv":
			format = "csv"
		case ".json":
			format = "json"
		case ".jsonl", ".ndjson":
			format = "jsonl"
		default:
			return "", fmt.Errorf("cannot tell the format of %q; pass --from csv, json or jsonl", o.Source)
		}
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return "", err
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")) // UTF-8 BOM
	var recs []record
	nested := map[string]bool{}
	switch format {
	case "csv":
		recs, err = readCSV(data)
	case "json":
		recs, err = readJSON(data, nested)
	case "jsonl":
		recs, err = readJSONL(data, nested)
	default:
		return "", fmt.Errorf("unknown format %q; use csv, json or jsonl", o.From)
	}
	if err != nil {
		return "", err
	}
	return build(recs, nested, o)
}

// ---------- reading ----------

func readCSV(data []byte) ([]record, error) {
	cr := csv.NewReader(bytes.NewReader(data))
	first, _, _ := bytes.Cut(data, []byte("\n"))
	if !bytes.Contains(first, []byte(",")) && bytes.Contains(first, []byte(";")) {
		cr.Comma = ';' // common in spreadsheets exported in pt-BR
	}
	cr.FieldsPerRecord = 0 // every row must have as many cells as the header
	rows, err := cr.ReadAll()
	if err != nil {
		var pe *csv.ParseError
		if errors.As(err, &pe) {
			return nil, fmt.Errorf("CSV line %d: %v", pe.Line, pe.Err)
		}
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	head := rows[0]
	seen := map[string]bool{}
	for _, h := range head {
		if seen[h] {
			return nil, fmt.Errorf("CSV header has the column %q twice; rename one", h)
		}
		seen[h] = true
	}
	var out []record
	for _, row := range rows[1:] {
		var r record
		for i, v := range row {
			if strings.TrimSpace(v) != "" {
				r = append(r, field{name: head[i], orig: head[i], values: []string{v}})
			}
		}
		out = append(out, r)
	}
	return out, nil
}

func readJSON(data []byte, nested map[string]bool) ([]record, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, nil
	}
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('[') {
		return nil, fmt.Errorf("JSON input must be an array of objects")
	}
	line := func() int { return 1 + bytes.Count(data[:dec.InputOffset()], []byte("\n")) }
	var out []record
	for i := 1; dec.More(); i++ {
		v, err := decodeOrdered(dec)
		if err != nil {
			return nil, fmt.Errorf("JSON line %d (record %d): %v", line(), i, err)
		}
		r, err := toRecord(v, nested, fmt.Sprintf("JSON line %d (record %d)", line(), i)) // line where the record ends
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if _, err := dec.Token(); err != nil { // the closing ']'
		return nil, fmt.Errorf("JSON line %d: %v", line(), err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("JSON line %d: unexpected content after the array", line())
	}
	return out, nil
}

func readJSONL(data []byte, nested map[string]bool) ([]record, error) {
	var out []record
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 1024*1024), 64*1024*1024)
	for n := 1; sc.Scan(); n++ {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		dec := json.NewDecoder(bytes.NewReader(line))
		dec.UseNumber()
		v, err := decodeOrdered(dec)
		if err != nil {
			return nil, fmt.Errorf("JSONL line %d: %v", n, err)
		}
		r, err := toRecord(v, nested, fmt.Sprintf("line %d", n))
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, sc.Err()
}

// object keeps the key order of a JSON object.
type object struct {
	keys []string
	vals map[string]any
}

func decodeOrdered(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			o := &object{vals: map[string]any{}}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				k := kt.(string)
				v, err := decodeOrdered(dec)
				if err != nil {
					return nil, err
				}
				if _, dup := o.vals[k]; !dup {
					o.keys = append(o.keys, k)
				}
				o.vals[k] = v
			}
			_, err := dec.Token() // '}'
			return o, err
		case '[':
			var arr []any
			for dec.More() {
				v, err := decodeOrdered(dec)
				if err != nil {
					return nil, err
				}
				arr = append(arr, v)
			}
			_, err := dec.Token() // ']'
			if arr == nil {
				arr = []any{}
			}
			return arr, err
		}
	}
	return tok, nil
}

func scalar(v any) (string, bool) {
	switch x := v.(type) {
	case nil:
		return "", true
	case string:
		return x, true
	case json.Number:
		return x.String(), true
	case bool:
		if x {
			return "true", true
		}
		return "false", true
	}
	return "", false
}

func toRecord(v any, nested map[string]bool, where string) (record, error) {
	o, ok := v.(*object)
	if !ok {
		return nil, fmt.Errorf("%s: expected a JSON object", where)
	}
	var r record
	var walk func(prefix, path string, o *object) error
	walk = func(prefix, path string, o *object) error {
		for _, k := range o.keys {
			name, orig := k, k
			if prefix != "" {
				name, orig = prefix+"_"+k, path+"."+k
			}
			switch x := o.vals[k].(type) {
			case *object:
				nested[name] = true
				if err := walk(name, orig, x); err != nil {
					return err
				}
			case []any:
				f := field{name: name, orig: orig, list: true}
				for _, it := range x {
					s, ok := scalar(it)
					if !ok {
						return fmt.Errorf("%s, field %s: lists can only hold text, numbers or booleans (recfiles have no nested lists or lists of objects)", where, name)
					}
					if strings.TrimSpace(s) != "" {
						f.values = append(f.values, s)
					}
				}
				if len(f.values) > 0 {
					r = append(r, f)
				}
			default:
				s, _ := scalar(x)
				if strings.TrimSpace(s) != "" {
					r = append(r, field{name: name, orig: orig, values: []string{s}})
				}
			}
		}
		return nil
	}
	return r, walk("", "", o)
}

// ---------- names ----------

var accents = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a", "Á", "A", "À", "A", "Â", "A", "Ã", "A", "Ä", "A",
	"é", "e", "è", "e", "ê", "e", "ë", "e", "É", "E", "È", "E", "Ê", "E", "Ë", "E",
	"í", "i", "ì", "i", "î", "i", "ï", "i", "Í", "I", "Ì", "I", "Î", "I", "Ï", "I",
	"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o", "Ó", "O", "Ò", "O", "Ô", "O", "Õ", "O", "Ö", "O",
	"ú", "u", "ù", "u", "û", "u", "ü", "u", "Ú", "U", "Ù", "U", "Û", "U", "Ü", "U",
	"ç", "c", "Ç", "C", "ñ", "n", "Ñ", "N",
)

var invalidRun = regexp.MustCompile(`[^A-Za-z0-9_]+`)
var underscores = regexp.MustCompile(`_+`)

// FieldName converts a source column or key into a valid recfile field name
// (RN-2).
func FieldName(s string) string {
	s = accents.Replace(s)
	s = invalidRun.ReplaceAllString(s, "_")
	s = strings.Trim(underscores.ReplaceAllString(s, "_"), "_")
	if s == "" {
		s = "F"
	} else if s[0] >= '0' && s[0] <= '9' {
		s = "F_" + s
	}
	return s
}

// ---------- schema and output ----------

// Patterns accepted by GNU recutils (stricter than agentrec's own parsing),
// so that the generated file passes recfix.
var (
	enumValue = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)
	gnuInt    = regexp.MustCompile(`^-?([0-9]+|0x[0-9a-fA-F]+)$`)
	gnuReal   = regexp.MustCompile(`^-?[0-9]*\.?[0-9]+$`)
)

func kindOf(vals []string) string {
	if len(vals) == 0 {
		return ""
	}
	all := func(ok func(string) bool) bool {
		for _, v := range vals {
			if !ok(v) {
				return false
			}
		}
		return true
	}
	switch {
	case all(func(v string) bool { _, ok := schema.ParseInt(v); return ok && gnuInt.MatchString(v) }):
		return "int"
	case all(func(v string) bool {
		f, ok := schema.ParseReal(v)
		return ok && !math.IsNaN(f) && !math.IsInf(f, 0) && gnuReal.MatchString(v)
	}):
		return "real"
	case all(func(v string) bool { return v == "true" || v == "false" }):
		return "bool"
	case all(func(v string) bool { _, _, ok := schema.ParseDate(v); return ok }):
		return "date"
	}
	distinct := map[string]bool{}
	for _, v := range vals {
		distinct[v] = true
	}
	if len(distinct) <= 8 && len(distinct) < len(vals) && all(enumValue.MatchString) {
		var ev []string
		for _, v := range vals {
			if distinct[v] {
				ev = append(ev, v)
				delete(distinct, v)
			}
		}
		return "enum " + strings.Join(ev, " ")
	}
	return ""
}

func build(recs []record, nested map[string]bool, o Options) (string, error) {
	// convert names, detecting collisions
	origin := map[string]string{}
	var order []string
	for i := range recs {
		inRecord := map[string]bool{}
		for j := range recs[i] {
			orig := recs[i][j].orig
			name := FieldName(recs[i][j].name)
			if prev, ok := origin[name]; ok && prev != orig {
				return "", fmt.Errorf("%q and %q both become the field %s; rename one in the source", prev, orig, name)
			}
			if inRecord[name] {
				return "", fmt.Errorf("record %d has %q twice", i+1, orig)
			}
			inRecord[name] = true
			if _, ok := origin[name]; !ok {
				origin[name] = orig
				order = append(order, name)
			}
			recs[i][j].name = name
		}
	}
	values := map[string][]string{}
	present := map[string]int{}
	lists := map[string]bool{}
	for _, r := range recs {
		for _, f := range r {
			values[f.name] = append(values[f.name], f.values...)
			present[f.name]++
			if f.list || len(f.values) > 1 {
				lists[f.name] = true
			}
		}
	}
	key := ""
	if o.Key != "" {
		key = FieldName(o.Key)
		if present[key] == 0 && len(recs) > 0 {
			return "", fmt.Errorf("key field %s does not exist; fields: %s", key, strings.Join(order, ", "))
		}
		seen := map[string]int{}
		for i, r := range recs {
			var kv []string
			for _, f := range r {
				if f.name == key {
					kv = f.values
				}
			}
			if len(kv) != 1 {
				return "", fmt.Errorf("record %d: the key %s must have exactly one value", i+1, key)
			}
			if err := rec.CheckValue(kv[0]); err != nil {
				return "", fmt.Errorf("record %d, key %s: %v", i+1, key, err)
			}
			norm := kv[0]
			if k := kindOf(values[key]); k == "int" || k == "real" { // 01 and 1 are the same key
				if f, ok := schema.ParseReal(norm); ok {
					norm = fmt.Sprint(f)
				} else if n, ok := schema.ParseInt(norm); ok {
					norm = fmt.Sprint(n)
				}
			}
			if prev, dup := seen[norm]; dup {
				return "", fmt.Errorf("records %d and %d have the same key %s = %q", prev, i+1, key, kv[0])
			}
			seen[norm] = i + 1
		}
	}

	var sb strings.Builder
	src := o.Source
	if src == "" || src == "-" {
		src = "standard input"
	}
	fmt.Fprintf(&sb, "# Imported from %s by agentrec import on %s.\n# Review the schema: types, enum values and %%mandatory were deduced from the data.\n",
		filepath.Base(src), o.Now.Format("2006-01-02"))
	fmt.Fprintf(&sb, "%%rec: %s\n", o.Type)
	if key != "" {
		fmt.Fprintf(&sb, "%%key: %s\n", key)
	}
	for _, n := range order {
		if k := kindOf(values[n]); k != "" {
			fmt.Fprintf(&sb, "%%type: %s %s\n", n, k)
		}
	}
	var mandatory []string
	for _, n := range order {
		if n != key && len(recs) > 0 && present[n] == len(recs) {
			mandatory = append(mandatory, n)
		}
	}
	if len(mandatory) > 0 {
		fmt.Fprintf(&sb, "%%mandatory: %s\n", strings.Join(mandatory, " "))
	}
	for _, n := range order {
		if lists[n] {
			fmt.Fprintf(&sb, "%%agentrec_list: %s\n", n)
		}
	}
	var prefixes []string
	for p := range nested {
		prefixes = append(prefixes, FieldName(p))
	}
	sort.Strings(prefixes)
	for _, p := range prefixes {
		fmt.Fprintf(&sb, "%%agentrec_nested: %s\n", p)
	}
	if !o.SchemaOnly {
		for i, r := range recs {
			var fs []rec.Field
			if key != "" { // key first, like records written by agentrec
				for _, f := range r {
					if f.name == key {
						fs = append(fs, rec.Field{Name: f.name, Value: f.values[0]})
					}
				}
			}
			for _, f := range r {
				if f.name == key {
					continue
				}
				for _, v := range f.values {
					if err := rec.CheckValue(v); err != nil {
						return "", fmt.Errorf("record %d, field %s: %v", i+1, f.name, err)
					}
					fs = append(fs, rec.Field{Name: f.name, Value: v})
				}
			}
			sb.WriteString("\n" + rec.NewRecord(fs).Canonical("\n"))
		}
	}
	out := sb.String()
	d, err := rec.Parse([]byte(out))
	if err != nil {
		return "", fmt.Errorf("internal error: the generated file does not parse: %v", err)
	}
	if errs := schema.Validate(d).Errors(); len(errs) > 0 {
		return "", fmt.Errorf("internal error: the generated file is not valid: %s", errs[0].String())
	}
	return out, nil
}
