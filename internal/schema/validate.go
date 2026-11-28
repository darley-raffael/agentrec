package schema

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/darley-raffael/agentrec/internal/rec"
)

// Issue is a validation problem.
type Issue struct {
	Line    int
	Type    string
	Record  string // key value, or "" for descriptor/set-level issues
	Field   string
	Rule    string
	Msg     string
	Warning bool
	ident   string // stable identity of the record (independent of line numbers)
}

func (i Issue) String() string {
	var sb strings.Builder
	if i.Warning {
		sb.WriteString("warning: ")
	}
	if i.Line > 0 {
		fmt.Fprintf(&sb, "line %d: ", i.Line)
	}
	if i.Type != "" {
		sb.WriteString(i.Type)
		if i.Record != "" {
			sb.WriteString(" " + i.Record)
		}
		sb.WriteString(": ")
	} else if i.Record != "" {
		sb.WriteString("record " + i.Record + ": ")
	}
	if i.Field != "" {
		sb.WriteString("field " + i.Field + ": ")
	}
	sb.WriteString(i.Msg)
	return sb.String()
}

// Identity identifies an issue independently of line numbers, so that issues
// before and after an edit can be compared (RN-7 all-or-nothing).
func (i Issue) Identity() string {
	return strings.Join([]string{i.Type, i.ident, i.Field, i.Rule, i.Msg}, "\x00")
}

// RecordLabel returns how a record is named in messages: its key value, or
// "at line N".
func RecordLabel(s *Schema, r *rec.Block) string {
	if s.Key != "" {
		if v, ok := r.Get(s.Key); ok {
			return v
		}
	}
	if r.Line > 0 {
		return fmt.Sprintf("(record at line %d)", r.Line)
	}
	return "(new record)"
}

func recordIdent(r *rec.Block) string {
	var sb strings.Builder
	for _, f := range r.Fields() {
		sb.WriteString(f.Name + "\x01" + f.Value + "\x02")
	}
	return sb.String()
}

// Result holds the validation of a whole document.
type Result struct {
	Issues  []Issue
	Schemas map[string]*Schema
	Sets    []*rec.RecordSet
}

// Errors returns only the non-warning issues.
func (r *Result) Errors() []Issue {
	var out []Issue
	for _, i := range r.Issues {
		if !i.Warning {
			out = append(out, i)
		}
	}
	return out
}

// Resolver returns the schema and the (normalized) keys of a record type in
// another file, for %agentrec_ref; ok is false when the file or the type
// cannot be read, and msg then says why.
type Resolver func(ref ExtRef) (s *Schema, keys map[string]bool, msg string, ok bool)

// Validate checks the whole document (RN-6, RN-8, RN-24..26). References to
// other files are reported as not checked.
func Validate(d *rec.Document) *Result { return ValidateWith(d, nil) }

// ValidateWith is Validate with a resolver for references to other files
// (consultas-e-referencias RN-11).
func ValidateWith(d *rec.Document, ext Resolver) *Result {
	res := &Result{Schemas: map[string]*Schema{}, Sets: d.Sets()}
	keys := map[string]map[string]bool{}
	for _, set := range res.Sets {
		s := Compile(set)
		res.Schemas[set.Name] = s
		res.Issues = append(res.Issues, s.Issues...)
		if s.Key != "" {
			ks := map[string]bool{}
			for _, r := range set.Records {
				if v, ok := r.Get(s.Key); ok {
					ks[s.KeyNorm(v)] = true
				}
			}
			keys[set.Name] = ks
		}
	}
	for _, set := range res.Sets {
		s := res.Schemas[set.Name]
		res.Issues = append(res.Issues, validateSet(s, set, keys, res.Schemas)...)
		res.Issues = append(res.Issues, validateExtRefs(s, set, ext)...)
	}
	return res
}

func validateSet(s *Schema, set *rec.RecordSet, keys map[string]map[string]bool, schemas map[string]*Schema) []Issue {
	var out []Issue
	add := func(r *rec.Block, field, rule, msg string, warning bool) {
		i := Issue{Type: s.Name, Field: field, Rule: rule, Msg: msg, Warning: warning}
		if r != nil {
			i.Line, i.Record, i.ident = r.Line, RecordLabel(s, r), recordIdent(r)
			if field != "" {
				i.Line = r.FieldLine(field, nil)
			}
		} else {
			i.Line = s.line
		}
		out = append(out, i)
	}
	allowed := map[string]bool{}
	if len(s.Allowed) > 0 {
		for _, n := range slices.Concat(s.Allowed, s.Mandatory, []string{s.Key}) {
			allowed[n] = true
		}
	}
	singularSeen := map[string]map[string]bool{}
	keySeen := map[string]bool{}
	for _, r := range set.Records {
		count := map[string]int{}
		for _, f := range r.Fields() {
			count[f.Name]++
		}
		if s.Key != "" {
			switch count[s.Key] {
			case 0:
				add(r, s.Key, "%key", "key field is missing", false)
			case 1:
				v, _ := r.Get(s.Key)
				if keySeen[s.KeyNorm(v)] {
					add(r, s.Key, "%key", fmt.Sprintf("duplicate key %q", v), false)
				}
				keySeen[s.KeyNorm(v)] = true
			default:
				add(r, s.Key, "%key", "key field appears more than once", false)
			}
		}
		for name := range count {
			if d, ok := s.Derived[name]; ok {
				add(r, name, "%agentrec_derive", fmt.Sprintf("derived from %s and must not be stored; remove it with update --unset %s", d.Source, name), false)
			}
		}
		for name, d := range s.Derived { // a declared type is checked on the computed values
			t := s.Types[name]
			if t == nil {
				continue
			}
			for _, v := range s.derive(r, d) {
				if msg, _ := t.Check(v); msg != "" {
					add(r, d.Source, "%agentrec_derive", fmt.Sprintf("derived field %s: %s", name, msg), true)
				}
			}
		}
		for _, m := range s.Mandatory {
			if s.Derived[m].Re != nil {
				continue // a mandatory derived field is computed, not stored
			}
			if count[m] == 0 {
				add(r, m, "%mandatory", "mandatory field is missing", false)
			}
		}
		for _, p := range s.Prohibit {
			if count[p] > 0 {
				add(r, p, "%prohibit", "field is prohibited in this type", false)
			}
		}
		for _, u := range s.Unique {
			if count[u] > 1 {
				add(r, u, "%unique", "field must appear at most once in a record", false)
			}
		}
		if len(allowed) > 0 {
			for name := range count {
				if !allowed[name] {
					add(r, name, "%allowed", "field is not in %allowed: "+strings.Join(s.Allowed, ", "), false)
				}
			}
		}
		for _, f := range r.Fields() {
			items := []string{f.Value}
			if sep := s.Lists[f.Name]; sep != "" {
				items = SplitList(f.Value, sep) // checked item by item (listas-e-objetos D-5)
			}
			for _, v := range items {
				t := s.Types[f.Name]
				if t == nil {
					break
				}
				if msg, warn := t.Check(v); msg != "" {
					add(r, f.Name, "%type", msg, warn)
				}
				if t.Kind == "rec" {
					ks, ok := keys[t.Ref]
					switch {
					case !ok:
						add(r, f.Name, "%type", fmt.Sprintf("reference not checked: type %s does not exist or has no %%key", t.Ref), true)
					case !ks[schemas[t.Ref].KeyNorm(v)]:
						add(r, f.Name, "%type", fmt.Sprintf("%s %q does not exist", t.Ref, v), false)
					}
				}
			}
			if slices.Contains(s.Singular, f.Name) {
				if singularSeen[f.Name] == nil {
					singularSeen[f.Name] = map[string]bool{}
				}
				if singularSeen[f.Name][f.Value] {
					add(r, f.Name, "%singular", fmt.Sprintf("value %q is already used by another record", f.Value), false)
				}
				singularSeen[f.Name][f.Value] = true
			}
		}
		if v, ok := r.Get(s.Agent.Expires); ok {
			if _, zone, okd := ParseDate(v); !okd || !zone {
				add(r, s.Agent.Expires, "expires", fmt.Sprintf("expiration %q must be a date and time with time zone, e.g. 2026-12-31T23:59:00-03:00", v), false)
			}
		}
	}
	if s.Size != nil && !s.Size.ok(len(set.Records)) {
		add(nil, "", "%size", fmt.Sprintf("type has %d records; %%size requires %s %d", len(set.Records), s.Size.Op, s.Size.N), false)
	}
	out = append(out, validateSupersedes(s, set, keys[s.Name], add)...)
	return out
}

func validateSupersedes(s *Schema, set *rec.RecordSet, keys map[string]bool,
	add func(*rec.Block, string, string, string, bool)) []Issue {
	field := s.Agent.Supersedes
	next := map[string][]string{}
	byKey := map[string]*rec.Block{}
	for _, r := range set.Records {
		targets := s.Values(r, field)
		if len(targets) == 0 {
			continue
		}
		if s.Key == "" {
			add(r, field, "supersedes", "supersedes not checked: the type has no %key", true)
			continue
		}
		k, _ := r.Get(s.Key)
		k = s.KeyNorm(k)
		byKey[k] = r
		for _, target := range targets {
			if !keys[s.KeyNorm(target)] {
				add(r, field, "supersedes", fmt.Sprintf("superseded record %q does not exist", target), false)
				continue
			}
			next[k] = append(next[k], s.KeyNorm(target))
		}
	}
	// cycle detection (DFS with colors), reported once per cycle entry point
	const (
		white = iota
		grey
		black
	)
	color := map[string]int{}
	var visit func(k string) string
	visit = func(k string) string {
		color[k] = grey
		for _, t := range next[k] {
			switch color[t] {
			case grey:
				return t
			case white:
				if c := visit(t); c != "" {
					return c
				}
			}
		}
		color[k] = black
		return ""
	}
	starts := make([]string, 0, len(next))
	for k := range next {
		starts = append(starts, k)
	}
	sort.Strings(starts)
	for _, k := range starts {
		if color[k] == white {
			if c := visit(k); c != "" {
				add(byKey[k], field, "supersedes", fmt.Sprintf("supersedes cycle involving %q", c), false)
			}
		}
	}
	return nil
}

// validateExtRefs checks %agentrec_ref fields against the other file.
func validateExtRefs(s *Schema, set *rec.RecordSet, ext Resolver) []Issue {
	var out []Issue
	for _, field := range sortedRefFields(s) {
		ref := s.Refs[field]
		var (
			ts   *Schema
			keys map[string]bool
			msg  = "no file context"
			ok   bool
		)
		if ext != nil {
			ts, keys, msg, ok = ext(ref)
		}
		if !ok {
			if len(set.Records) > 0 {
				out = append(out, Issue{Type: s.Name, Field: field, Rule: "%agentrec_ref", Line: s.line, Warning: true,
					Msg: fmt.Sprintf("references to %s not checked: %s", ref.File, msg)})
			}
			continue
		}
		for _, r := range set.Records {
			seen := map[string]int{}
			for _, v := range s.Values(r, field) {
				seen[v]++
				line := nthLine(r, field, v, seen[v]) // the item's own line
				if line == r.Line {
					line = r.FieldLine(field, nil) // one-line list: the line of the field
				}
				i := Issue{Type: s.Name, Field: field, Rule: "%agentrec_ref", Line: line,
					Record: RecordLabel(s, r), ident: recordIdent(r)}
				if !keys[ts.KeyNorm(v)] {
					i.Msg = fmt.Sprintf("%s %q does not exist in %s", ts.Name, v, ref.File)
					i.Warning = ref.Warn
					out = append(out, i)
				}
			}
		}
	}
	return out
}

func sortedRefFields(s *Schema) []string {
	var out []string
	for f := range s.Refs {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

// nthLine is the line of the n-th entry of field with value v, or the record
// line when there is none (a one-line list item).
func nthLine(r *rec.Block, field, v string, n int) int {
	for _, e := range r.Entries {
		if !e.IsComment && e.Field.Name == field && e.Field.Value == v && e.Line > 0 {
			if n--; n == 0 {
				return e.Line
			}
		}
	}
	return r.Line
}
