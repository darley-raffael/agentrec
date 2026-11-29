// Package schema compiles the header of an .arec file (directives %type,
// %key, %sort and %field with their properties) and validates documents
// against it (formato-proprio RN-12 to RN-33).
package schema

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/darley-raffael/agentrec/internal/arec"
)

// Target is a destination of a reference field (RN-24).
type Target struct {
	Kind string // "record" or "file"
	Path string // record: the .arec file; file: the pattern with {}
	Line int
}

// Derive is a virtual field computed from another field by a regex
// (RN-28): the first capture group, or the whole match.
type Derive struct {
	Source string
	Re     *regexp.Regexp
}

// Roles of fields (RN-29).
const (
	RoleExpires    = "expires"
	RoleSupersedes = "supersedes"
)

// FieldDef is a declared field (%field).
type FieldDef struct {
	Name     string
	Type     *Type
	List     bool
	Required bool
	Unique   bool
	Doc      string
	Targets  []Target // ref
	Warn     bool     // broken: warn
	Derive   *Derive
	Role     string
	Auto     bool
	Line     int
}

// SortKey is a field of %sort.
type SortKey struct {
	Field string
	Desc  bool
}

// FieldInfo describes a field as seen in the data (describe, and the types
// of a file without %field).
type FieldInfo struct {
	Name     string
	Count    int  // records that contain the field
	List     bool // written as a list in some record
	MultiLn  bool // some value spans several lines
	Distinct []string
	TooMany  bool // more distinct values than kept in Distinct
	Inferred string
}

const maxDistinct = 8

// Virtual provenance fields (RN-32).
const (
	MetaCreated   = "@created"
	MetaCreatedBy = "@created_by"
	MetaUpdated   = "@updated"
	MetaUpdatedBy = "@updated_by"
)

// MetaFields lists the virtual provenance fields.
var MetaFields = []string{MetaCreated, MetaCreatedBy, MetaUpdated, MetaUpdatedBy}

// Schema is the compiled header of a file.
type Schema struct {
	Name       string
	Doc        string
	Key        string
	Sort       []SortKey
	Fields     []*FieldDef // in declaration order
	Open       bool        // no %field: any field is accepted (RN-17)
	Expires    string      // field with role expires
	Supersedes string      // field with role supersedes
	Records    int
	Inferred   []*FieldInfo // fields seen in the data, key first
	Issues     []Issue      // problems in the header itself
	Path       string       // file of the schema ("" when unknown)
	byName     map[string]*FieldDef
	line       int
}

// Def returns a declared field, or nil.
func (s *Schema) Def(name string) *FieldDef { return s.byName[name] }

// Info returns data statistics about a field, or nil.
func (s *Schema) Info(name string) *FieldInfo {
	for _, f := range s.Inferred {
		if f.Name == name {
			return f
		}
	}
	return nil
}

// IsMeta reports whether name is a virtual provenance field.
func IsMeta(name string) bool { return slices.Contains(MetaFields, name) }

// Known reports whether a field can be used in queries and writes: declared,
// seen in the data of a file without %field, or a provenance field.
func (s *Schema) Known(name string) bool {
	if IsMeta(name) || s.byName[name] != nil {
		return true
	}
	return s.Open && s.Info(name) != nil
}

// Order returns the declared field names in order (where new fields go in a
// record, arec D-5).
func (s *Schema) Order() []string {
	out := make([]string, len(s.Fields))
	for i, f := range s.Fields {
		out[i] = f.Name
	}
	return out
}

// FieldNames lists the fields for messages: declared ones, or the ones seen
// in the data of an open file.
func (s *Schema) FieldNames() []string {
	if !s.Open {
		return s.Order()
	}
	out := make([]string, len(s.Inferred))
	for i, f := range s.Inferred {
		out[i] = f.Name
	}
	return out
}

// KeyNorm returns the form used to compare key values (RN-25): numeric keys
// compare by value, so "01" and "1" are the same key.
func (s *Schema) KeyNorm(v string) string {
	if s.Kind(s.Key) != "number" {
		return v
	}
	if n, ok := ParseInt(v); ok {
		return strconv.FormatInt(n, 10)
	}
	if f, ok := ParseDecimal(v); ok {
		return strconv.FormatFloat(f, 'g', -1, 64)
	}
	return v
}

// derive computes the values of a derived field.
func (s *Schema) derive(r *arec.Block, d *Derive) []string {
	var out []string
	for _, v := range s.Values(r, d.Source) {
		m := d.Re.FindStringSubmatch(v)
		switch {
		case m == nil:
		case len(m) > 1 && m[1] != "":
			out = append(out, m[1])
		case len(m) == 1 && m[0] != "":
			out = append(out, m[0])
		}
	}
	return out
}

// Values returns the values of a field: the items of a list, the value of
// any other field, a computed derived value or a provenance value.
func (s *Schema) Values(r *arec.Block, field string) []string {
	if IsMeta(field) {
		name, part, _ := strings.Cut(strings.TrimPrefix(field, "@"), "_")
		m, ok := r.GetMeta(name)
		switch {
		case !ok:
			return nil
		case part == "by":
			if m.By == "" {
				return nil
			}
			return []string{m.By}
		}
		return []string{m.At}
	}
	if f := s.byName[field]; f != nil && f.Derive != nil {
		return s.derive(r, f.Derive)
	}
	return r.GetAll(field)
}

// Present reports whether the record has the field.
func (s *Schema) Present(r *arec.Block, field string) bool {
	if IsMeta(field) || (s.byName[field] != nil && s.byName[field].Derive != nil) {
		return len(s.Values(r, field)) > 0
	}
	_, ok := r.Field(field)
	return ok
}

// IsList reports whether a field is a list: declared as list, or written as
// a list in some record of a file without %field.
func (s *Schema) IsList(field string) bool {
	if f := s.byName[field]; f != nil {
		return f.List
	}
	if s.Open {
		fi := s.Info(field)
		return fi != nil && fi.List
	}
	return false
}

// Kind returns how values of a field compare: number, date, bool, enum,
// text and so on (the declared type, or the inferred one).
func (s *Schema) Kind(field string) string {
	switch field {
	case MetaCreated, MetaUpdated:
		return "date"
	case MetaCreatedBy, MetaUpdatedBy:
		return "text"
	}
	if f := s.byName[field]; f != nil {
		switch {
		case f.Type.Numeric():
			return "number"
		case f.Type.Temporal():
			return "date"
		case f.Type.Kind == "bool" || f.Type.Kind == "enum":
			return f.Type.Kind
		}
		return "text"
	}
	if f := s.Info(field); f != nil {
		switch f.Inferred {
		case "int", "decimal":
			return "number"
		case "date", "datetime":
			return "date"
		}
	}
	return "text"
}

// TypeOf returns the declared type of a field (of each item, for lists), or
// nil.
func (s *Schema) TypeOf(field string) *Type {
	if f := s.byName[field]; f != nil {
		return f.Type
	}
	return nil
}

// ---- compile ----

// Compile builds the schema of a document. path is the file (for the type
// name when there is no %type, and to resolve references); it may be "".
func Compile(d *arec.Document, path string) *Schema {
	s := &Schema{byName: map[string]*FieldDef{}, Path: path, Open: true}
	if path != "" {
		s.Name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	recs := d.Records()
	s.Records = len(recs)
	seen := map[string]int{}
	var sortNode *arec.Node
	var keyNode *arec.Node
	for _, n := range d.Header() {
		n := n
		if s.line == 0 {
			s.line = n.Line
		}
		if n.Name != "%field" {
			if prev, dup := seen[n.Name]; dup {
				s.issueAt(n.Line, n.Name, "", fmt.Sprintf("%s appears twice%s; only one is allowed", n.Name, firstAt(prev)))
				continue
			}
			seen[n.Name] = n.Line
		}
		switch n.Name {
		case "%agentrec":
		case "%type":
			if !arec.ValidFieldName(n.Value) {
				s.issueAt(n.Line, "%type", "", fmt.Sprintf("invalid type name %q (use letters, digits and '_', starting with a letter)", n.Value))
			} else {
				s.Name = n.Value
			}
			for _, c := range n.Children {
				if c.Name == "doc" {
					s.Doc = c.Value
				} else {
					s.issueAt(c.Line, "%type", "", fmt.Sprintf("unknown property %q of %%type (only doc)", c.Name))
				}
			}
		case "%key":
			keyNode = &n
		case "%sort":
			sortNode = &n
		case "%field":
			s.Open = false
			s.compileField(n)
		default:
			s.issueAt(n.Line, n.Name, "", fmt.Sprintf("unknown directive %s; directives: %%agentrec, %%type, %%key, %%sort, %%field", n.Name))
		}
		if n.Name != "%field" && n.Name != "%type" && len(n.Children) > 0 {
			s.issueAt(n.Children[0].Line, n.Name, "", fmt.Sprintf("%s has no properties", n.Name))
		}
	}
	s.checkFields() // before inference: derived fields in a cycle are dropped
	s.infer(recs)
	if keyNode != nil {
		s.compileKey(*keyNode)
	}
	s.sortInferred()
	if sortNode != nil {
		s.compileSort(*sortNode)
	}
	if s.Supersedes != "" && s.Key == "" {
		s.warnAt(s.byName[s.Supersedes].Line, "%field", s.Supersedes, "supersedes needs %key; superseded records are not hidden")
	}
	return s
}

// firstAt points to the first occurrence of something repeated, when it has
// a line (a directive added by a schema operation has none yet).
func firstAt(line int) string {
	if line == 0 {
		return ""
	}
	return fmt.Sprintf(" (first at line %d)", line)
}

func (s *Schema) issueAt(line int, rule, field, msg string) {
	if line == 0 {
		line = s.line
	}
	s.Issues = append(s.Issues, Issue{Line: line, Type: s.Name, Field: field, Rule: rule, Msg: msg})
}

func (s *Schema) warnAt(line int, rule, field, msg string) {
	s.issueAt(line, rule, field, msg)
	s.Issues[len(s.Issues)-1].Warning = true
}

func (s *Schema) compileField(n arec.Node) {
	parts := strings.Fields(n.Value)
	if len(parts) < 2 {
		s.issueAt(n.Line, "%field", "", fmt.Sprintf("%%field needs a name and a type, e.g. '%%field status enum required'; types: %s", strings.Join(Kinds, ", ")))
		return
	}
	name := parts[0]
	if !arec.ValidFieldName(name) {
		s.issueAt(n.Line, "%field", "", fmt.Sprintf("invalid field name %q (use letters, digits and '_', starting with a letter)", name))
		return
	}
	if prev := s.byName[name]; prev != nil {
		s.issueAt(n.Line, "%field", name, fmt.Sprintf("%s is declared twice%s", name, firstAt(prev.Line)))
		return
	}
	f := &FieldDef{Name: name, Line: n.Line}
	rest := parts[1:]
	if rest[0] == "list" {
		f.List = true
		rest = rest[1:]
		if len(rest) == 0 {
			s.issueAt(n.Line, "%field", name, "list needs the type of the items, e.g. 'list ref'")
			return
		}
	}
	kind := rest[0]
	switch {
	case kind == "list":
		s.issueAt(n.Line, "%field", name, "a list of lists is not supported")
		return
	case !knownKind(kind):
		s.issueAt(n.Line, "%field", name, fmt.Sprintf("unknown type %q; types: %s", kind, strings.Join(Kinds, ", ")))
		return
	case f.List && kind == "text":
		s.issueAt(n.Line, "%field", name, "list items have one line each: use 'list line' instead of 'list text'")
		return
	}
	f.Type = &Type{Kind: kind}
	for _, o := range rest[1:] {
		switch o {
		case "required":
			f.Required = true
		case "unique":
			f.Unique = true
		default:
			s.issueAt(n.Line, "%field", name, fmt.Sprintf("unknown option %q; options after the type: required, unique (the rest goes in indented properties)", o))
		}
	}
	for _, c := range n.Children {
		s.compileProperty(f, c)
	}
	if kind == "enum" && len(f.Type.Values) == 0 {
		s.issueAt(n.Line, "%field", name, fmt.Sprintf("enum needs its values: add '  values:' and one value per line below %s", name))
	}
	if kind == "ref" && len(f.Targets) == 0 {
		s.issueAt(n.Line, "%field", name, "ref needs a destination: '  record: other.arec' or '  file: folder/{}.md'")
	}
	s.Fields = append(s.Fields, f)
	s.byName[name] = f
}

// properties allowed per kind ("" = any kind)
var propKinds = map[string][]string{
	"doc": nil, "values": {"enum"}, "record": {"ref"}, "file": {"ref"}, "broken": {"ref"},
	"derive": nil, "role": nil, "auto": {"int", "uuid", "date", "datetime"},
}

func (s *Schema) compileProperty(f *FieldDef, c arec.Node) {
	kinds, known := propKinds[c.Name]
	if !known {
		s.issueAt(c.Line, "%field", f.Name, fmt.Sprintf("unknown property %q; properties: doc, values, record, file, broken, derive, role, auto", c.Name))
		return
	}
	if kinds != nil && !slices.Contains(kinds, f.Type.Kind) {
		s.issueAt(c.Line, "%field", f.Name, fmt.Sprintf("%s does not apply to a %s field (only %s)", c.Name, f.Type.Kind, strings.Join(kinds, ", ")))
		return
	}
	v := c.Value
	switch c.Name {
	case "doc":
		f.Doc = v
	case "values":
		if v != "" || len(c.Children) == 0 {
			s.issueAt(c.Line, "%field", f.Name, "write the values one per line below 'values:', each as 'value' or 'value: documentation'")
			return
		}
		for _, e := range c.Children {
			val := NFC(e.Name)
			switch {
			case !ValidEnumValue(val):
				s.issueAt(e.Line, "%field", f.Name, fmt.Sprintf("invalid enum value %q (letters, digits, '-' and '_'; no spaces)", e.Name))
			case f.Type.Has(val):
				s.issueAt(e.Line, "%field", f.Name, fmt.Sprintf("enum value %q appears twice", e.Name))
			case len(e.Children) > 0:
				s.issueAt(e.Children[0].Line, "%field", f.Name, "an enum value has no properties")
			default:
				f.Type.Values = append(f.Type.Values, EnumValue{Value: val, Doc: e.Value, Line: e.Line})
			}
		}
	case "record":
		if !strings.HasSuffix(v, ".arec") {
			s.issueAt(c.Line, "%field", f.Name, fmt.Sprintf("record needs an .arec file, got %q", v))
			return
		}
		f.Targets = append(f.Targets, Target{Kind: "record", Path: v, Line: c.Line})
	case "file":
		if !strings.Contains(v, "{}") {
			s.issueAt(c.Line, "%field", f.Name, fmt.Sprintf("file needs a pattern with {} for the value, e.g. 'notes/{}.md'; got %q", v))
			return
		}
		if strings.Contains(v, "**") || strings.ContainsAny(v, "?[") {
			s.issueAt(c.Line, "%field", f.Name, fmt.Sprintf("file patterns accept only * (any part of a name, never a folder); got %q", v))
			return
		}
		f.Targets = append(f.Targets, Target{Kind: "file", Path: v, Line: c.Line})
	case "broken":
		switch v {
		case "warn":
			f.Warn = true
		case "error":
		default:
			s.issueAt(c.Line, "%field", f.Name, fmt.Sprintf("broken is error or warn, got %q", v))
		}
	case "derive":
		src, pattern, _ := strings.Cut(strings.TrimSpace(v), " ")
		pattern = strings.TrimSpace(pattern)
		if !arec.ValidFieldName(src) || pattern == "" {
			s.issueAt(c.Line, "%field", f.Name, "derive needs the source field and a regex, e.g. 'derive: chave ^([^@]+)@'")
			return
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			s.issueAt(c.Line, "%field", f.Name, fmt.Sprintf("invalid regex /%s/: %v", pattern, err))
			return
		}
		f.Derive = &Derive{Source: src, Re: re}
	case "role":
		switch v {
		case RoleExpires, RoleSupersedes:
			f.Role = v
		default:
			s.issueAt(c.Line, "%field", f.Name, fmt.Sprintf("unknown role %q; roles: expires, supersedes", v))
		}
	case "auto":
		if v != "" && v != "true" {
			s.issueAt(c.Line, "%field", f.Name, "auto takes no value (or true)")
			return
		}
		f.Auto = true
	}
}

func (s *Schema) compileKey(n arec.Node) {
	k := n.Value
	switch {
	case strings.Contains(k, "+"):
		s.issueAt(n.Line, "%key", "", "composite keys are not supported yet; use one field (a derived field can extract parts of it)")
		return
	case !arec.ValidFieldName(k):
		s.issueAt(n.Line, "%key", "", fmt.Sprintf("%%key needs one field name, got %q", k))
		return
	}
	if f := s.byName[k]; f != nil {
		switch {
		case f.List:
			s.issueAt(n.Line, "%key", k, "the key cannot be a list")
			return
		case f.Derive != nil:
			s.issueAt(n.Line, "%key", k, "the key cannot be a derived field")
			return
		}
	} else if !s.Open {
		s.issueAt(n.Line, "%key", k, fmt.Sprintf("%%key %s is not a declared field", k))
		return
	}
	s.Key = k
}

func (s *Schema) compileSort(n arec.Node) {
	for _, p := range strings.Fields(n.Value) {
		k := SortKey{Field: strings.TrimPrefix(p, "-"), Desc: strings.HasPrefix(p, "-")}
		switch {
		case !arec.ValidFieldName(k.Field) && !IsMeta(k.Field):
			s.issueAt(n.Line, "%sort", "", fmt.Sprintf("%%sort value %q is not a field (use field or -field)", p))
		case !s.Known(k.Field):
			s.warnAt(n.Line, "%sort", k.Field, fmt.Sprintf("%%sort field %s is not a field of %s; it is ignored", k.Field, s.Name))
		default:
			s.Sort = append(s.Sort, k)
		}
	}
}

// checkFields checks rules that involve several fields or properties.
func (s *Schema) checkFields() {
	for _, f := range s.Fields {
		if f.Derive != nil {
			src := s.byName[f.Derive.Source]
			switch {
			case f.Required:
				s.issueAt(f.Line, "%field", f.Name, "a derived field is computed, so it cannot be required")
			case f.Role != "" || f.Auto:
				s.issueAt(f.Line, "%field", f.Name, "a derived field cannot have role or auto")
			case f.Derive.Source == f.Name:
				s.issueAt(f.Line, "%field", f.Name, "a field cannot be derived from itself")
				f.Derive = nil
			case src == nil:
				s.issueAt(f.Line, "%field", f.Name, fmt.Sprintf("derive source %s is not a declared field", f.Derive.Source))
				f.Derive = nil
			}
		}
		switch f.Role {
		case RoleExpires:
			switch {
			case f.Type.Kind != "datetime" || f.List:
				s.issueAt(f.Line, "%field", f.Name, "role expires needs a datetime field")
			case s.Expires != "":
				s.issueAt(f.Line, "%field", f.Name, fmt.Sprintf("role expires is already %s", s.Expires))
			default:
				s.Expires = f.Name
			}
		case RoleSupersedes:
			switch {
			case f.Type.Kind != "ref":
				s.issueAt(f.Line, "%field", f.Name, "role supersedes needs a ref (or list ref) field")
			case s.Supersedes != "":
				s.issueAt(f.Line, "%field", f.Name, fmt.Sprintf("role supersedes is already %s", s.Supersedes))
			case !s.selfTarget(f):
				s.issueAt(f.Line, "%field", f.Name, "role supersedes needs 'record:' pointing to this same file")
			default:
				s.Supersedes = f.Name
			}
		}
	}
	s.checkDeriveCycles()
}

// selfTarget reports whether a ref field points to its own file.
func (s *Schema) selfTarget(f *FieldDef) bool {
	for _, t := range f.Targets {
		if t.Kind != "record" {
			continue
		}
		if s.Path == "" || filepath.Base(t.Path) == filepath.Base(s.Path) && filepath.Clean(filepath.Join(filepath.Dir(s.Path), t.Path)) == filepath.Clean(s.Path) {
			return true
		}
	}
	return false
}

func (s *Schema) checkDeriveCycles() {
	var cyclic []*FieldDef
	for _, f := range s.Fields {
		seen := map[string]bool{}
		for cur := f; cur != nil && cur.Derive != nil && !seen[cur.Name]; cur = s.byName[cur.Derive.Source] {
			seen[cur.Name] = true
			if cur.Derive.Source == f.Name {
				cyclic = append(cyclic, f) // every field of the cycle is rejected
				break
			}
		}
	}
	for _, f := range cyclic {
		s.issueAt(f.Line, "%field", f.Name, fmt.Sprintf("%s is part of a cycle of derived fields", f.Name))
		f.Derive = nil
	}
}

// ---- inference ----

func (s *Schema) infer(records []*arec.Block) {
	byName := map[string]*FieldInfo{}
	var order []string
	see := func(name string, items []string) *FieldInfo {
		fi := byName[name]
		if fi == nil {
			fi = &FieldInfo{Name: name}
			byName[name] = fi
			order = append(order, name)
		}
		fi.Count++
		for _, v := range items {
			if strings.Contains(v, "\n") {
				fi.MultiLn = true
			}
			if !fi.TooMany && !slices.Contains(fi.Distinct, v) {
				if len(fi.Distinct) == maxDistinct {
					fi.TooMany = true
				} else {
					fi.Distinct = append(fi.Distinct, v)
				}
			}
			fi.Inferred = mergeKind(fi.Inferred, valueKind(v))
		}
		return fi
	}
	var derived []*FieldDef
	for _, f := range s.Fields {
		if f.Derive != nil {
			derived = append(derived, f)
		}
	}
	for _, r := range records {
		for _, f := range r.Fields() {
			if d := s.byName[f.Name]; d != nil && d.Derive != nil {
				continue // a stored derived field is an error (validate)
			}
			fi := see(f.Name, f.Values())
			fi.List = fi.List || f.List
		}
		for _, f := range derived {
			if vals := s.derive(r, f.Derive); len(vals) > 0 {
				see(f.Name, vals)
			}
		}
	}
	for _, n := range order {
		s.Inferred = append(s.Inferred, byName[n])
	}
}

// sortInferred puts the key first among the inferred fields (the key is
// compiled after inference).
func (s *Schema) sortInferred() {
	sort.SliceStable(s.Inferred, func(i, j int) bool { return s.Inferred[i].Name == s.Key && s.Inferred[j].Name != s.Key })
}

func valueKind(v string) string {
	switch {
	case strings.Contains(v, "\n"):
		return "text"
	case v == "":
		return ""
	}
	if c := v[0]; (c >= '0' && c <= '9') || c == '-' || c == '+' || c == '.' {
		if _, ok := ParseInt(v); ok {
			return "int"
		}
		if _, ok := ParseDecimal(v); ok {
			return "decimal"
		}
		if _, ok := ParseDate(v); ok {
			return "date"
		}
		if _, ok := ParseDateTime(v); ok {
			return "datetime"
		}
	}
	if v == "true" || v == "false" {
		return "bool"
	}
	return "line"
}

func mergeKind(a, b string) string {
	switch {
	case a == "" || a == b:
		return b
	case b == "":
		return a
	case (a == "int" && b == "decimal") || (a == "decimal" && b == "int"):
		return "decimal"
	case a == "text" || b == "text":
		return "text"
	}
	return "line"
}

// PropAllowed reports whether a %field property applies to a type kind
// ("doc" and "derive" apply to any kind; "values" only to enum...).
func PropAllowed(prop, kind string) bool {
	kinds, known := propKinds[prop]
	return known && (kinds == nil || slices.Contains(kinds, kind))
}
