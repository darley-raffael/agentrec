package schema

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/darley-raffael/agentrec/internal/arec"
)

// Issue is a validation problem.
type Issue struct {
	Line    int
	Type    string
	Record  string // key value, or "" for header-level issues
	Field   string
	Rule    string
	Msg     string
	Warning bool
	// Pos is the position of the record among the records (1-based; 0 for
	// syntax and header issues). Schema operations neither add nor remove
	// records, so they compare issues by position (esquema-por-comando RN-2).
	Pos   int
	ident string // stable identity of the record (independent of line numbers)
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
// before and after an edit can be compared (all-or-nothing writes).
func (i Issue) Identity() string {
	return strings.Join([]string{i.Type, i.ident, i.Field, i.Rule, i.Msg}, "\x00")
}

// RecordLabel returns how a record is named in messages: its key value, or
// "(record at line N)".
func RecordLabel(s *Schema, r *arec.Block) string {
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

func recordIdent(r *arec.Block) string {
	var sb strings.Builder
	for _, f := range r.Fields() {
		sb.WriteString(f.Name + "\x01" + strings.Join(f.Values(), "\x03") + "\x02")
	}
	return sb.String()
}

// Result holds the validation of a document.
type Result struct {
	Issues []Issue
	Schema *Schema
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

// Resolver returns the schema and the (normalized) keys of the records of
// another .arec file (record targets, RN-24); path is the target as
// written, relative to the file being validated. ok is false when the file
// cannot be read, and msg then says why.
type Resolver func(path string) (s *Schema, keys map[string]bool, msg string, ok bool)

// Validate checks the document without resolving references to other
// files (they are reported as not checked).
func Validate(d *arec.Document, path string) *Result { return ValidateWith(d, path, nil) }

// ValidateWith checks the whole document: syntax, header and records.
func ValidateWith(d *arec.Document, path string, ext Resolver) *Result {
	s := Compile(d, path)
	res := &Result{Schema: s}
	for _, e := range d.Issues {
		res.Issues = append(res.Issues, Issue{Line: e.Line, Type: s.Name, Rule: "syntax", Msg: e.Msg})
	}
	res.Issues = append(res.Issues, s.Issues...)
	res.Issues = append(res.Issues, validateRecords(s, d.Records(), ext)...)
	return res
}

type validator struct {
	s   *Schema
	out []Issue
	pos map[*arec.Block]int
}

func (v *validator) add(r *arec.Block, field, rule, msg string, warning bool, line int) {
	i := Issue{Type: v.s.Name, Field: field, Rule: rule, Msg: msg, Warning: warning, Line: line}
	if r != nil {
		i.Record, i.ident, i.Pos = RecordLabel(v.s, r), recordIdent(r), v.pos[r]
		if i.Line == 0 {
			i.Line = r.Line
			if field != "" {
				i.Line = r.FieldLine(field)
			}
		}
	}
	v.out = append(v.out, i)
}

func validateRecords(s *Schema, recs []*arec.Block, ext Resolver) []Issue {
	v := &validator{s: s, pos: make(map[*arec.Block]int, len(recs))}
	for k, r := range recs {
		v.pos[r] = k + 1
	}
	keys := map[string]bool{}
	keySeen := map[string]bool{}
	uniqueSeen := map[string]map[string]bool{}
	for _, r := range recs {
		if s.Key != "" {
			k, ok := r.Get(s.Key)
			switch {
			case !ok:
				v.add(r, s.Key, "%key", "key field is missing", false, 0)
			case keySeen[s.KeyNorm(k)]:
				v.add(r, s.Key, "%key", fmt.Sprintf("duplicate key %q", k), false, 0)
			}
			if ok {
				keySeen[s.KeyNorm(k)] = true
				keys[s.KeyNorm(k)] = true
			}
		}
		for _, m := range r.Meta {
			if _, ok := ParseDateTime(m.At); !ok {
				v.add(r, "@"+m.Name, "provenance", fmt.Sprintf("@%s: %q is not a date and time with time zone", m.Name, m.At), false, m.Line)
			}
		}
		for _, f := range r.Fields() {
			v.checkField(r, f, uniqueSeen)
		}
		for _, f := range s.Fields {
			if f.Required && f.Derive == nil {
				if _, ok := r.Field(f.Name); !ok {
					v.add(r, f.Name, "required", "required field is missing", false, 0)
				}
			}
			if f.Derive != nil {
				for _, val := range s.derive(r, f.Derive) {
					if msg := f.Type.Check(val); msg != "" { // RN-18: a value outside the type is an error
						v.add(r, f.Derive.Source, "derive", fmt.Sprintf("derived field %s: %s", f.Name, msg), false, 0)
					}
				}
			}
		}
	}
	v.checkRefs(recs, keys, ext)
	v.checkSupersedes(recs, keys)
	return v.out
}

func (v *validator) checkField(r *arec.Block, f arec.Field, uniqueSeen map[string]map[string]bool) {
	s := v.s
	def := s.Def(f.Name)
	if def == nil {
		if !s.Open {
			v.add(r, f.Name, "field", fmt.Sprintf("%s is not declared; declare it with '%%field %s TYPE' or remove it", f.Name, f.Name), false, 0)
		}
		return
	}
	if def.Derive != nil {
		v.add(r, f.Name, "derive", fmt.Sprintf("derived from %s and must not be stored; remove it with update --unset %s", def.Derive.Source, f.Name), false, 0)
		return
	}
	if f.List && !def.List {
		v.add(r, f.Name, "field", fmt.Sprintf("%s is not a list; write it as '%s: value'", f.Name, f.Name), false, 0)
		return
	}
	for i, val := range f.Values() {
		line := r.ItemLine(f.Name, i)
		if def.List && val == "" {
			v.add(r, f.Name, "list", "empty list item (it is dropped on the next write)", true, line)
			continue
		}
		if msg := def.Type.Check(val); msg != "" {
			v.add(r, f.Name, "type", msg, false, line)
		}
		if def.Unique {
			if uniqueSeen[f.Name] == nil {
				uniqueSeen[f.Name] = map[string]bool{}
			}
			if uniqueSeen[f.Name][val] {
				v.add(r, f.Name, "unique", fmt.Sprintf("value %q is already used by another record", val), false, line)
			}
			uniqueSeen[f.Name][val] = true
		}
	}
}

// fileTarget resolves the file a value points to; ok is false when the
// value cannot be used in a path (RN-24).
func (v *validator) fileTarget(pattern, val string) (string, string, bool) {
	if val == "" {
		return "", "empty value", false
	}
	clean := filepath.ToSlash(val)
	if filepath.IsAbs(val) || strings.HasPrefix(clean, "/") || filepath.VolumeName(val) != "" {
		return "", fmt.Sprintf("%q is an absolute path; the pattern decides the folder", val), false
	}
	for _, seg := range strings.Split(clean, "/") {
		if seg == ".." {
			return "", fmt.Sprintf("%q leaves the folder of the pattern (..)", val), false
		}
	}
	if strings.Contains(pattern, "*") && strings.ContainsAny(val, "*?[\\") {
		return "", fmt.Sprintf("%q has *, ?, [ or \\, which a pattern with * cannot match literally", val), false
	}
	p := strings.ReplaceAll(pattern, "{}", val)
	if !filepath.IsAbs(p) && v.s.Path != "" {
		p = filepath.Join(filepath.Dir(v.s.Path), p)
	}
	return p, "", true
}

type refCheck struct {
	keys map[string]bool
	sc   *Schema
	msg  string // not checked: why
}

func (v *validator) checkRefs(recs []*arec.Block, ownKeys map[string]bool, ext Resolver) {
	s := v.s
	targets := map[string]*refCheck{}
	resolve := func(t Target) *refCheck {
		if rc, ok := targets[t.Path]; ok {
			return rc
		}
		rc := &refCheck{}
		switch {
		case s.Path != "" && samePath(filepath.Join(filepath.Dir(s.Path), t.Path), s.Path):
			rc.keys, rc.sc = ownKeys, s
			if s.Key == "" {
				rc.keys, rc.msg = nil, "this file has no %key"
			}
		case ext == nil:
			rc.msg = "no file context"
		default:
			sc, keys, msg, ok := ext(t.Path)
			if ok {
				rc.sc, rc.keys = sc, keys
			} else {
				rc.msg = msg
			}
		}
		targets[t.Path] = rc
		return rc
	}
	for _, f := range s.Fields {
		if len(f.Targets) == 0 || f.Role == RoleSupersedes {
			continue
		}
		var unchecked []string
		for _, t := range f.Targets {
			switch {
			case t.Kind == "record":
				if rc := resolve(t); rc.keys == nil {
					unchecked = append(unchecked, fmt.Sprintf("%s: %s", t.Path, rc.msg))
				}
			case s.Path == "":
				unchecked = append(unchecked, fmt.Sprintf("%s: no file context", t.Path))
			}
		}
		if len(unchecked) > 0 && len(recs) > 0 {
			v.add(nil, f.Name, "ref", "references not checked: "+strings.Join(unchecked, "; "), true, f.Line)
		}
		for _, r := range recs {
			fld, ok := r.Field(f.Name)
			if !ok || fld.List && !f.List {
				continue
			}
			for i, val := range fld.Values() {
				if val == "" && f.List {
					continue
				}
				ok, why, skip, refused := v.matchTargets(f, val, resolve)
				if ok && why != "" { // matched, with a warning (several files)
					v.add(r, f.Name, "ref", why, true, r.ItemLine(f.Name, i))
				}
				if ok || skip {
					continue
				}
				// a value that cannot be a path is refused even with broken: warn (RN-24)
				v.add(r, f.Name, "ref", why, f.Warn && !refused, r.ItemLine(f.Name, i))
			}
		}
	}
}

// matchTargets checks one value against the destinations of a field: valid
// when it matches any of them (why then carries a warning, if any). skip is true when some destination could not
// be checked: the value may be valid there (the warning about it is given
// once per field, RN-25). refused is true when the value cannot be used as
// a path in a file destination.
func (v *validator) matchTargets(f *FieldDef, val string, resolve func(Target) *refCheck) (ok bool, why string, skip, refused bool) {
	var whys []string
	unchecked := false
	for _, t := range f.Targets {
		switch t.Kind {
		case "record":
			rc := resolve(t)
			if rc.keys == nil {
				unchecked = true
				continue
			}
			if rc.keys[rc.sc.KeyNorm(val)] {
				return true, "", false, false
			}
			whys = append(whys, fmt.Sprintf("%q does not exist in %s", val, t.Path))
		case "file":
			p, bad, okPath := v.fileTarget(t.Path, val)
			if !okPath && val != "" {
				refused = true
				whys = append(whys, bad)
				continue
			}
			if v.s.Path == "" {
				unchecked = true // no file context: not checked
				continue
			}
			if !okPath {
				whys = append(whys, bad)
				continue
			}
			if !strings.Contains(t.Path, "*") {
				if _, err := os.Stat(p); err == nil {
					return true, "", false, false
				}
				whys = append(whys, fmt.Sprintf("file %s does not exist", strings.ReplaceAll(t.Path, "{}", val)))
				continue
			}
			// a pattern with *: exactly one file should match (#20)
			matches, _ := filepath.Glob(p)
			switch len(matches) {
			case 0:
				whys = append(whys, fmt.Sprintf("no file matches %s", strings.ReplaceAll(t.Path, "{}", val)))
			case 1:
				return true, "", false, false
			default:
				names := make([]string, len(matches))
				for k, m := range matches {
					names[k] = filepath.Base(m)
				}
				return true, fmt.Sprintf("%q matches %d files (%s); rename one so the reference is not ambiguous", val, len(matches), strings.Join(names, ", ")), false, false
			}
		}
	}
	if unchecked && !refused {
		return false, "", true, false
	}
	return false, strings.Join(whys, ", and "), false, refused
}

func samePath(a, b string) bool {
	ca, cb := canonical(a), canonical(b)
	return ca == cb
}

func canonical(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return filepath.Clean(p)
}

func (v *validator) checkSupersedes(recs []*arec.Block, keys map[string]bool) {
	s := v.s
	field := s.Supersedes
	if field == "" {
		return
	}
	next := map[string][]string{}
	for _, r := range recs {
		targets := s.Values(r, field)
		if len(targets) == 0 || s.Key == "" {
			continue
		}
		k, _ := r.Get(s.Key)
		k = s.KeyNorm(k)
		for i, target := range targets {
			switch {
			case s.KeyNorm(target) == k:
				v.add(r, field, "supersedes", "a record cannot supersede itself", false, r.ItemLine(field, i))
			case !keys[s.KeyNorm(target)]:
				v.add(r, field, "supersedes", fmt.Sprintf("superseded record %q does not exist", target), false, r.ItemLine(field, i))
			default:
				next[k] = append(next[k], s.KeyNorm(target))
			}
		}
	}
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
	byKey := map[string]*arec.Block{}
	for _, r := range recs {
		if k, ok := r.Get(s.Key); ok {
			byKey[s.KeyNorm(k)] = r
		}
	}
	starts := make([]string, 0, len(next))
	for k := range next {
		starts = append(starts, k)
	}
	sort.Strings(starts)
	for _, k := range starts {
		if color[k] == white {
			if c := visit(k); c != "" {
				v.add(byKey[k], field, "supersedes", fmt.Sprintf("supersedes cycle involving %q", c), false, 0)
			}
		}
	}
}
