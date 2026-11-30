// Package query implements record filtering, sorting and projection.
package query

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/darley-raffael/agentrec/internal/arec"
	"github.com/darley-raffael/agentrec/internal/schema"
)

// Ops lists the supported condition operators.
var Ops = []string{"eq", "ne", "in", "nin", "contains", "has", "word", "missing", "present", "gt", "gte", "lt", "lte"}

// Cond is one filter condition. Conditions are combined with AND.
type Cond struct {
	Field string `json:"field"`
	Op    string `json:"op" jsonschema:"on lists each operator tests every item and eq/ne mean has/has not; in/nin take an array (equals any / none); contains = substring, ignoring case; has = whole value or item, ignoring case; word = whole word"`
	Value any    `json:"value,omitempty"`
}

// cliOps maps the CLI spelling of operators.
var cliOps = map[string]string{
	"=": "eq", "==": "eq", "eq": "eq", "!=": "ne", "ne": "ne",
	"~": "contains", "contains": "contains", "has": "has",
	"word": "word", ">": "gt", "gt": "gt", "<": "lt", "lt": "lt",
	">=": "gte", "gte": "gte", "<=": "lte", "lte": "lte", "in": "in", "nin": "nin",
	"missing": "missing", "present": "present",
}

// ParseCLI parses "FIELD OP [VALUE]", e.g. "Status = pending", "Port > 1000",
// "Tags has infra", "Text ~ redis", "Due missing", "Area in visual,camera".
// Only in/nin split the value on commas (`\,` is a literal comma).
func ParseCLI(s string) (Cond, error) {
	s = strings.TrimSpace(s)
	sp := strings.IndexAny(s, " \t")
	if sp < 0 {
		return Cond{}, fmt.Errorf("condition %q: expected 'FIELD OP VALUE', e.g. 'Status = pending'", s)
	}
	field, rest := s[:sp], strings.TrimSpace(s[sp:])
	opTok, value, _ := strings.Cut(rest, " ")
	op, ok := cliOps[opTok]
	if !ok {
		return Cond{}, fmt.Errorf("condition %q: unknown operator %q; use =, !=, in, nin, ~ (contains), has (whole item), word, >, >=, <, <=, missing, present", s, opTok)
	}
	value = strings.TrimSpace(value)
	list := op == "in" || op == "nin" // quotes are removed per item by splitList
	if !list && len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		value = value[1 : len(value)-1]
	}
	c := Cond{Field: field, Op: op}
	if op != "missing" && op != "present" {
		if value == "" {
			return Cond{}, fmt.Errorf("condition %q: operator %s needs a value", s, opTok)
		}
		c.Value = value
		if list {
			items := splitList(value)
			if len(items) == 0 {
				return Cond{}, fmt.Errorf("condition %q: operator %s needs at least one value, e.g. 'Area %s a,b'", s, opTok, opTok)
			}
			c.Value = items
		}
	}
	return c, nil
}

// splitList splits `a, b,c\,d` on unescaped commas, trimming spaces and
// dropping empty items.
func splitList(s string) []any {
	var out []any
	var cur strings.Builder
	flush := func() {
		v := strings.TrimSpace(cur.String())
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		if v != "" {
			out = append(out, v)
		}
		cur.Reset()
	}
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s) && s[i+1] == ',':
			cur.WriteByte(',')
			i++
		case s[i] == ',':
			flush()
		default:
			cur.WriteByte(s[i])
		}
	}
	flush()
	return out
}

// ValueString converts a JSON-ish value to its recfile string form.
func ValueString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1e15 {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	}
	return fmt.Sprint(v)
}

type compiled struct {
	field, op, value string
	values           []string // in, nin
	get              func(*arec.Block) []string
	has              func(*arec.Block) bool
	kind             string // number, date, bool, text
	list             bool   // field is repeated (a list) in the data
	num              float64
	date             time.Time
	word             *regexp.Regexp
}

// Filter is a compiled list of conditions.
type Filter struct{ conds []compiled }

// Compile validates conditions against the schema (unknown fields, invalid
// operators, values not allowed by an enum) and prepares them.
func Compile(s *schema.Schema, conds []Cond) (*Filter, error) {
	f := &Filter{}
	for _, c := range conds {
		if !s.Known(c.Field) {
			return nil, fmt.Errorf("unknown field %q in condition; fields of %s: %s", c.Field, typeLabel(s), strings.Join(s.FieldNames(), ", "))
		}
		if !slices.Contains(Ops, c.Op) {
			return nil, fmt.Errorf("unknown operator %q; use one of: %s", c.Op, strings.Join(Ops, ", "))
		}
		field := c.Field
		cc := compiled{field: c.Field, op: c.Op, kind: s.Kind(c.Field), list: s.IsList(c.Field),
			get: func(r *arec.Block) []string { return s.Values(r, field) },
			has: func(r *arec.Block) bool { return s.Present(r, field) }}
		if c.Op == "missing" || c.Op == "present" {
			f.conds = append(f.conds, cc)
			continue
		}
		if c.Value == nil {
			return nil, fmt.Errorf("operator %s on %s needs a value", c.Op, c.Field)
		}
		if c.Op == "in" || c.Op == "nin" {
			vals, err := listValues(c)
			if err != nil {
				return nil, err
			}
			cc.values = vals
		} else {
			switch c.Value.(type) {
			case []any, []string, map[string]any:
				return nil, fmt.Errorf("operator %s on %s takes one value; use in/nin for several values", c.Op, c.Field)
			}
			cc.value = ValueString(c.Value)
		}
		if cc.kind == "number" && c.Op != "in" && c.Op != "nin" {
			cc.value = schema.CommaDecimal(cc.value) // formato-proprio RN-19: 72,5 means 72.5
		}
		if t := s.TypeOf(c.Field); t != nil && t.Kind == "enum" && slices.Contains([]string{"eq", "ne", "in", "nin"}, c.Op) {
			check := cc.values
			if c.Op == "eq" || c.Op == "ne" {
				check = []string{cc.value}
			}
			for _, v := range check {
				if !t.Has(v) {
					return nil, fmt.Errorf("value %q is not allowed for %s; allowed: %s", v, c.Field, strings.Join(t.EnumValues(), ", "))
				}
			}
		}
		switch c.Op {
		case "word":
			cc.word = regexp.MustCompile(`(?i)(^|[^\pL\pN_])` + regexp.QuoteMeta(cc.value) + `($|[^\pL\pN_])`)
		case "gt", "gte", "lt", "lte":
			switch cc.kind {
			case "number":
				n, ok := schema.ParseDecimal(cc.value)
				if !ok {
					if i, okI := schema.ParseInt(cc.value); okI {
						n, ok = float64(i), true
					}
				}
				if !ok {
					return nil, fmt.Errorf("%s is numeric; %q is not a number", c.Field, cc.value)
				}
				cc.num = n
			case "date":
				d, ok := schema.ParseTime(cc.value)
				if !ok {
					return nil, fmt.Errorf("%s is a date; use YYYY-MM-DD or a date and time with zone, e.g. 2026-12-31 or 2026-12-31T23:59:00-03:00", c.Field)
				}
				cc.date = d
			}
		case "eq", "ne":
			if cc.kind == "number" {
				if n, ok := numberOf(cc.value); ok {
					cc.num = n
				}
			}
		}
		f.conds = append(f.conds, cc)
	}
	return f, nil
}

// listValues reads the value of in/nin: an array of scalars, or one scalar
// taken as a one-item list (D-4).
func listValues(c Cond) ([]string, error) {
	var items []any
	switch x := c.Value.(type) {
	case []any:
		items = x
	case []string:
		for _, v := range x {
			items = append(items, v)
		}
	default:
		items = []any{x}
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		switch it.(type) {
		case nil, []any, map[string]any:
			return nil, fmt.Errorf("operator %s on %s: values must be text, numbers or booleans", c.Op, c.Field)
		}
		out = append(out, ValueString(it))
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("operator %s on %s needs at least one value", c.Op, c.Field)
	}
	return out, nil
}

func typeLabel(s *schema.Schema) string {
	if s.Name == "" {
		return "this file"
	}
	return s.Name
}

func numberOf(v string) (float64, bool) {
	if i, ok := schema.ParseInt(v); ok {
		return float64(i), true
	}
	return schema.ParseDecimal(v)
}

func (c compiled) equal(v string) bool { return c.equalTo(v, c.value) }

// equalTo compares v and want by the field kind.
func (c compiled) equalTo(v, want string) bool {
	switch c.kind {
	case "number":
		if n, ok := numberOf(v); ok {
			if m, ok2 := numberOf(want); ok2 {
				return n == m
			}
		}
	case "bool":
		a, ok1 := schema.ParseBool(v)
		b, ok2 := schema.ParseBool(want)
		if ok1 && ok2 {
			return a == b
		}
	case "date":
		a, ok1 := schema.ParseTime(v)
		b, ok2 := schema.ParseTime(want)
		if ok1 && ok2 {
			return a.Equal(b)
		}
	case "enum":
		return schema.NFC(v) == schema.NFC(want) // formato-proprio RN-16
	}
	return v == want
}

// inList reports whether v equals any of the in/nin values.
func (c compiled) inList(v string) bool {
	for _, w := range c.values {
		if c.equalTo(v, w) {
			return true
		}
	}
	return false
}

func (c compiled) cmp(v string) (int, bool) {
	switch c.kind {
	case "number":
		n, ok := numberOf(v)
		if !ok {
			return 0, false
		}
		switch {
		case n < c.num:
			return -1, true
		case n > c.num:
			return 1, true
		}
		return 0, true
	case "date":
		d, ok := schema.ParseTime(v)
		if !ok {
			return 0, false
		}
		return d.Compare(c.date), true
	}
	return strings.Compare(v, c.value), true
}

func (c compiled) match(r *arec.Block) bool {
	vals := c.get(r)
	switch c.op {
	case "missing":
		return !c.has(r)
	case "present":
		return c.has(r)
	case "ne":
		return !slices.ContainsFunc(vals, c.equal)
	case "in":
		return slices.ContainsFunc(vals, c.inList)
	case "nin":
		return !slices.ContainsFunc(vals, c.inList)
	}
	for _, v := range vals {
		switch c.op {
		case "eq":
			if c.equal(v) {
				return true
			}
		case "contains":
			// substring, ignoring case; on a list, of any item (#21)
			if strings.Contains(strings.ToLower(v), strings.ToLower(c.value)) {
				return true
			}
		case "has":
			// whole value, ignoring case; on a list, any item (#21)
			if strings.EqualFold(v, c.value) {
				return true
			}
		case "word":
			if c.word.MatchString(v) {
				return true
			}
		case "gt", "gte", "lt", "lte":
			if r, ok := c.cmp(v); ok && ((c.op == "gt" && r > 0) || (c.op == "gte" && r >= 0) ||
				(c.op == "lt" && r < 0) || (c.op == "lte" && r <= 0)) {
				return true
			}
		}
	}
	return false
}

// Match reports whether a record satisfies every condition.
func (f *Filter) Match(r *arec.Block) bool {
	for _, c := range f.conds {
		if !c.match(r) {
			return false
		}
	}
	return true
}

// SortKey is a field with direction.
type SortKey struct {
	Field string
	Desc  bool
}

// ParseSort parses "Field" or "-Field" (descending), comma separated.
func ParseSort(s string) []SortKey {
	var out []SortKey
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		out = append(out, SortKey{Field: strings.TrimPrefix(p, "-"), Desc: strings.HasPrefix(p, "-")})
	}
	return out
}

// Sort orders records (stable) by the given keys using each field's kind.
// Records without the field go last.
func Sort(s *schema.Schema, recs []*arec.Block, keys []SortKey) {
	sort.SliceStable(recs, func(i, j int) bool {
		for _, k := range keys {
			a, okA := first(s.Values(recs[i], k.Field))
			b, okB := first(s.Values(recs[j], k.Field))
			if !okA || !okB {
				if okA != okB {
					return okA
				}
				continue
			}
			c := compareKind(s.Kind(k.Field), a, b)
			if c == 0 {
				continue
			}
			if k.Desc {
				return c > 0
			}
			return c < 0
		}
		return false
	})
}

func first(vals []string) (string, bool) {
	if len(vals) == 0 {
		return "", false
	}
	return vals[0], true
}

func compareKind(kind, a, b string) int {
	switch kind {
	case "number":
		x, ok1 := numberOf(a)
		y, ok2 := numberOf(b)
		if ok1 && ok2 {
			switch {
			case x < y:
				return -1
			case x > y:
				return 1
			}
			return 0
		}
	case "date":
		x, ok1 := schema.ParseTime(a)
		y, ok2 := schema.ParseTime(b)
		if ok1 && ok2 {
			return x.Compare(y)
		}
	}
	return strings.Compare(a, b)
}

// Equal compares two values of a field the way the '=' condition does:
// numbers by value, dates as instants, enum values in NFC.
func Equal(s *schema.Schema, field, a, b string) bool {
	return compiled{kind: s.Kind(field)}.equalTo(a, b)
}
