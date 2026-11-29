// Package schema compiles the descriptors of a recfile record set. It is the
// schema package of agentrec up to 0.3, kept for 'agentrec import'
// (formato-proprio D-2).
package schema

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/darley-raffael/agentrec/internal/legacy/rec"
)

// AgentFields holds the names of the fields with agentrec semantics
// (RN-22..26, RN-32). Defaults can be overridden with %agentrec_* descriptors.
type AgentFields struct {
	CreatedBy, CreatedAt, UpdatedBy, UpdatedAt, Expires, Supersedes string
}

// DefaultAgentFields are used when the descriptor does not override them.
var DefaultAgentFields = AgentFields{
	CreatedBy: "Created_by", CreatedAt: "Created_at",
	UpdatedBy: "Updated_by", UpdatedAt: "Updated_at",
	Expires: "Expires", Supersedes: "Supersedes",
}

// Provenance returns the provenance field names (kept at the end of records).
func (a AgentFields) Provenance() map[string]bool {
	return map[string]bool{a.CreatedBy: true, a.CreatedAt: true, a.UpdatedBy: true, a.UpdatedAt: true}
}

// SizeRule is a compiled %size descriptor.
type SizeRule struct {
	Op string
	N  int
}

func (s SizeRule) ok(n int) bool {
	switch s.Op {
	case "<":
		return n < s.N
	case "<=":
		return n <= s.N
	case ">":
		return n > s.N
	case ">=":
		return n >= s.N
	}
	return n == s.N
}

// ExtRef is a reference to the key of a record type in another file
// (%agentrec_ref: Field file.rec [Type]); File is relative to the file that
// declares it, Type may be empty when that file has a single type.
type ExtRef struct {
	File, Type string
	Warn       bool // broken references are warnings, not errors (escritas-e-esquema RN-7)
}

// Derive is a virtual field computed from another field by a regex
// (derivados-e-formatos RN-1): the first capture group, or the whole match.
type Derive struct {
	Source string
	Re     *regexp.Regexp
}

// FieldInfo describes a field as seen in the data (used by describe and for
// type inference when there is no %type).
type FieldInfo struct {
	Name     string
	Count    int  // records that contain the field
	Multi    bool // some record has the field more than once
	MultiLn  bool // some value spans several lines
	Distinct []string
	TooMany  bool // more distinct values than kept in Distinct
	Inferred string
}

const maxDistinct = 8

// Schema is the compiled schema of a record set.
type Schema struct {
	Name        string
	Key         string
	Mandatory   []string
	Prohibit    []string
	Unique      []string
	Singular    []string
	Allowed     []string
	Sort        []string
	Auto        []string
	Size        *SizeRule
	Types       map[string]*Type
	Doc         string
	NotEnforced []string // descriptor fields preserved but not applied
	Agent       AgentFields
	Refs        map[string]ExtRef            // %agentrec_ref: field -> record type in another file
	Lists       map[string]string            // %agentrec_list: field -> separator ("" = repeated field)
	Nested      []string                     // %agentrec_nested prefixes
	Derived     map[string]Derive            // %agentrec_derive: Field Source regex
	FieldDocs   map[string]string            // %agentrec_doc: Field text
	ValueDocs   map[string]map[string]string // %agentrec_doc: Field.value text
	docOrder    []string                     // documented field or field.value, in order
	Fields      []*FieldInfo                 // in display order
	Records     int
	Issues      []Issue // problems in the descriptor itself
	declared    map[string]bool
	line        int
}

// Field returns data statistics about a field, or nil.
func (s *Schema) Field(name string) *FieldInfo {
	for _, f := range s.Fields {
		if f.Name == name {
			return f
		}
	}
	return nil
}

// Known reports whether a field is declared or present in the data, or is an
// agent field.
func (s *Schema) Known(name string) bool {
	if s.declared[name] || s.Field(name) != nil {
		return true
	}
	a := s.Agent
	switch name {
	case a.CreatedBy, a.CreatedAt, a.UpdatedBy, a.UpdatedAt, a.Expires, a.Supersedes:
		return true
	}
	return false
}

// KeyNorm returns the form used to compare key values (RN-13): numeric keys
// (int, real, range) compare by their numeric reading, so "01" and "1" are
// the same key; other keys compare as text. The stored text never changes.
func (s *Schema) KeyNorm(v string) string {
	t := s.Types[s.Key]
	if t == nil || (t.Kind != "int" && t.Kind != "real" && t.Kind != "range") {
		return v
	}
	if n, ok := ParseInt(v); ok {
		return strconv.FormatInt(n, 10)
	}
	if f, ok := ParseReal(v); ok {
		return strconv.FormatFloat(f, 'g', -1, 64)
	}
	return v
}

// checkDocs warns about %agentrec_doc for unknown fields or for values that
// are not in the field's enum (escritas-e-esquema RN-4). It runs after
// inference, so fields that only appear in the data count as known.
func (s *Schema) checkDocs() {
	for _, target := range s.docOrder {
		field, value, isValue := strings.Cut(target, ".")
		if !s.Known(field) {
			s.issue("%agentrec_doc", field, fmt.Sprintf("%%agentrec_doc documents %s, which is not a field of %s", field, s.Name), true)
			continue
		}
		if isValue {
			if t := s.Types[field]; t == nil || t.Kind != "enum" || !contains(t.Enum, value) {
				s.issue("%agentrec_doc", field, fmt.Sprintf("%%agentrec_doc documents %s.%s, but %q is not a value of the enum of %s", field, value, value, field), true)
			}
		}
	}
}

// checkDerivedCycles drops derived fields whose sources form a cycle.
func (s *Schema) checkDerivedCycles() {
	names := make([]string, 0, len(s.Derived))
	for f := range s.Derived {
		names = append(names, f)
	}
	sort.Strings(names)
	drop := map[string]bool{}
	for _, f := range names {
		path := []string{f}
		for cur := s.Derived[f].Source; ; cur = s.Derived[cur].Source {
			if _, ok := s.Derived[cur]; !ok {
				break
			}
			if i := slices.Index(path, cur); i >= 0 { // every field of the cycle is rejected
				for _, c := range path[i:] {
					drop[c] = true
				}
				break
			}
			path = append(path, cur)
		}
	}
	for _, f := range names {
		if drop[f] {
			s.issue("%agentrec_derive", f, fmt.Sprintf("%s is part of a cycle of derived fields", f), false)
			delete(s.Derived, f)
		}
	}
}

// checkDerived warns about derived fields whose source is unknown, and about
// derived fields in %mandatory, which GNU recutils would report as missing.
func (s *Schema) checkDerived() {
	names := make([]string, 0, len(s.Derived))
	for f := range s.Derived {
		names = append(names, f)
	}
	sort.Strings(names)
	for _, f := range names {
		if src := s.Derived[f].Source; !s.Known(src) {
			s.issue("%agentrec_derive", f, fmt.Sprintf("%s is derived from %s, which is not a field of %s", f, src, s.Name), true)
		}
		if slices.Contains(s.Mandatory, f) {
			s.issue("%agentrec_derive", f, fmt.Sprintf("%s is derived (not stored) and in %%mandatory: GNU recutils will report it missing", f), true)
		}
	}
}

// derive computes the values of a derived field.
func (s *Schema) derive(r *rec.Block, d Derive) []string {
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

// Values returns the values of a field: the items of a list written on one
// line (%agentrec_list with a separator), or one value per line otherwise
// (listas-e-objetos RN-2, RN-5).
func (s *Schema) Values(r *rec.Block, field string) []string {
	if d, ok := s.Derived[field]; ok {
		return s.derive(r, d)
	}
	vals := r.GetAll(field)
	sep := s.Lists[field]
	if sep == "" {
		return vals
	}
	var out []string
	for _, v := range vals {
		out = append(out, SplitList(v, sep)...)
	}
	return out
}

// SplitList splits a one-line list, trimming items and dropping empty ones.
func SplitList(v, sep string) []string {
	var out []string
	for _, it := range strings.Split(v, sep) {
		if it = strings.TrimSpace(it); it != "" {
			out = append(out, it)
		}
	}
	return out
}

// Present reports whether the record has the field, even with an empty value
// (an empty one-line list is present, RN-3).
func (s *Schema) Present(r *rec.Block, field string) bool {
	if d, ok := s.Derived[field]; ok {
		return len(s.derive(r, d)) > 0
	}
	_, ok := r.Get(field)
	return ok
}

// IsList reports whether a field is a list: declared with %agentrec_list, or
// repeated in some record.
func (s *Schema) IsList(field string) bool {
	if _, ok := s.Lists[field]; ok {
		return true
	}
	fi := s.Field(field)
	return fi != nil && fi.Multi
}

// Open reports whether the type has no declared fields and no records yet,
// in which case writes may introduce any field.
func (s *Schema) Open() bool { return len(s.declared) == 0 && s.Records == 0 }

// FieldNames lists known field names (for error messages).
func (s *Schema) FieldNames() []string {
	seen := map[string]bool{}
	var out []string
	add := func(n string) {
		if n != "" && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	for _, f := range s.Fields {
		add(f.Name)
	}
	var decl []string
	for n := range s.declared {
		decl = append(decl, n)
	}
	sort.Strings(decl)
	for _, n := range decl {
		add(n)
	}
	return out
}

// Kind returns the effective comparison kind of a field: the declared type
// kind, or the inferred one.
func (s *Schema) Kind(field string) string {
	if t := s.Types[field]; t != nil {
		if t.Numeric() {
			return "number"
		}
		return t.Kind
	}
	if field == s.Agent.CreatedAt || field == s.Agent.UpdatedAt || field == s.Agent.Expires {
		return "date"
	}
	if f := s.Field(field); f != nil {
		switch f.Inferred {
		case "int", "real":
			return "number"
		case "date":
			return "date"
		}
	}
	return "text"
}

var knownDescriptors = map[string]bool{
	"%rec": true, "%key": true, "%type": true, "%typedef": true, "%mandatory": true,
	"%unique": true, "%prohibit": true, "%allowed": true, "%singular": true, "%size": true,
	"%sort": true, "%auto": true, "%doc": true,
}

func fieldList(v string) []string {
	return strings.FieldsFunc(v, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == ',' })
}

// Compile builds the schema of a record set.
func Compile(set *rec.RecordSet) *Schema {
	s := &Schema{Name: set.Name, Types: map[string]*Type{}, Agent: DefaultAgentFields, Refs: map[string]ExtRef{}, Lists: map[string]string{},
		FieldDocs: map[string]string{}, ValueDocs: map[string]map[string]string{}, Derived: map[string]Derive{},
		declared: map[string]bool{}, Records: len(set.Records)}
	if set.Descriptor != nil {
		s.line = set.Descriptor.Line
		s.compileDescriptor(set.Descriptor)
	}
	s.checkDerivedCycles()
	s.infer(set.Records)
	s.checkDocs()
	s.checkDerived()
	known := s.Sort[:0] // sort-invalido RN-2: unknown fields warn and are dropped
	for _, f := range s.Sort {
		if s.Known(f) {
			known = append(known, f)
		} else {
			s.issue("%sort", f, fmt.Sprintf("%%sort field %s is not a field of %s; it is ignored", f, s.Name), true)
		}
	}
	s.Sort = known
	return s
}

func (s *Schema) issue(rule, field, msg string, warning bool) {
	s.issueAt(s.line, rule, field, msg, warning)
}

// issueAt reports a descriptor problem at a given line (0 = the descriptor's).
func (s *Schema) issueAt(line int, rule, field, msg string, warning bool) {
	if line == 0 {
		line = s.line
	}
	s.Issues = append(s.Issues, Issue{Line: line, Type: s.Name, Field: field, Rule: rule, Msg: msg, Warning: warning})
}

// fieldListDescriptors take a list of field names separated by blanks.
var fieldListDescriptors = map[string]bool{"%mandatory": true, "%prohibit": true, "%unique": true, "%singular": true, "%allowed": true, "%sort": true, "%auto": true}

func (s *Schema) compileDescriptor(d *rec.Block) {
	typedefs := map[string]string{}
	var typeDecls []rec.Field
	for _, f := range d.Fields() {
		if f.Name == "%typedef" {
			parts := strings.Fields(f.Value)
			if len(parts) < 2 {
				s.issue("%typedef", "", "%typedef needs a name and a type", false)
				continue
			}
			typedefs[parts[0]] = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(f.Value), parts[0]))
		}
	}
	var lookup func(name string, depth int) (*Type, error)
	lookup = func(name string, depth int) (*Type, error) {
		desc, ok := typedefs[name]
		if !ok {
			return nil, fmt.Errorf("unknown type %q", name)
		}
		if depth > 10 {
			return nil, fmt.Errorf("typedef %q is recursive", name)
		}
		return parseType(desc, func(n string) (*Type, error) { return lookup(n, depth+1) })
	}
	declare := func(names ...string) {
		for _, n := range names {
			s.declared[n] = true
		}
	}
	sortSeen := false
	for _, f := range d.Fields() {
		v := strings.TrimSpace(f.Value)
		if fieldListDescriptors[f.Name] && strings.Contains(v, ",") {
			s.issueAt(d.FieldLine(f.Name, &f.Value), f.Name, "", fmt.Sprintf("%s separates field names with spaces; GNU recutils refuses the commas in %q", f.Name, v), true)
		}
		switch f.Name {
		case "%rec", "%typedef":
		case "%key":
			s.Key = v
			declare(v)
		case "%mandatory":
			s.Mandatory = append(s.Mandatory, fieldList(v)...)
			declare(fieldList(v)...)
		case "%prohibit":
			s.Prohibit = append(s.Prohibit, fieldList(v)...)
			declare(fieldList(v)...) // known, so writes get the "prohibited" message
		case "%unique":
			s.Unique = append(s.Unique, fieldList(v)...)
			declare(fieldList(v)...)
		case "%singular":
			s.Singular = append(s.Singular, fieldList(v)...)
			declare(fieldList(v)...)
		case "%allowed":
			s.Allowed = append(s.Allowed, fieldList(v)...)
			declare(fieldList(v)...)
		case "%sort":
			if sortSeen {
				s.issueAt(d.FieldLine(f.Name, &f.Value), "%sort", "", "only one %sort is allowed (GNU recutils refuses a second one); the fields are added to the first", true)
			}
			sortSeen = true
			for _, name := range fieldList(v) {
				if rec.ValidFieldName(name) {
					s.Sort = append(s.Sort, name)
					continue
				}
				// e.g. -data (sort-invalido RN-1)
				msg := fmt.Sprintf("%%sort value %q is not a field name", name)
				if rest := strings.TrimPrefix(name, "-"); rest != name && rec.ValidFieldName(rest) {
					msg += fmt.Sprintf(": %%sort only sorts ascending; for descending order, query with --sort -%s (MCP sort: \"-%s\")", rest, rest)
				}
				s.issueAt(d.FieldLine(f.Name, &f.Value), "%sort", strings.TrimLeft(name, "-+"), msg, false)
			}
		case "%auto":
			s.Auto = append(s.Auto, fieldList(v)...)
			declare(fieldList(v)...)
		case "%doc":
			s.Doc = v
		case "%size":
			parts := strings.Fields(v)
			op, num := "=", ""
			switch len(parts) {
			case 1:
				num = parts[0]
			case 2:
				op, num = parts[0], parts[1]
			}
			n, err := strconv.Atoi(num)
			if err != nil || !map[string]bool{"<": true, "<=": true, ">": true, ">=": true, "=": true}[op] {
				s.issue("%size", "", "invalid %size; use e.g. '%size: <= 100'", false)
				continue
			}
			s.Size = &SizeRule{Op: op, N: n}
		case "%type", "%agentrec_type":
			typeDecls = append(typeDecls, f)
		default:
			if strings.HasPrefix(f.Name, "%agentrec_") {
				s.agentDescriptor(f.Name, v)
			} else if !knownDescriptors[f.Name] {
				s.NotEnforced = append(s.NotEnforced, f.Name)
			}
		}
	}
	gnuTyped := map[string]string{} // fields typed with %type, which GNU checks on the whole line
	defer func() {
		// listas-e-objetos RN-10: GNU recutils checks %type against the whole
		// line, so a one-line list can only carry an item type agentrec reads
		for name, kind := range gnuTyped {
			if s.Lists[name] != "" && kind != "line" {
				s.issue("%type", name, fmt.Sprintf("%s is a one-line list: GNU recutils would check %%type against the whole line; declare the item type with '%%agentrec_type: %s ...' instead", name, name), false)
			}
		}
	}()
	for _, f := range typeDecls {
		v := strings.TrimSpace(f.Value)
		sp := strings.IndexAny(v, " \t")
		if sp < 0 {
			s.issue("%type", "", fmt.Sprintf("%%type %q needs field names and a type", v), false)
			continue
		}
		t, err := parseType(v[sp+1:], func(n string) (*Type, error) { return lookup(n, 0) })
		for _, name := range strings.Split(v[:sp], ",") {
			if err != nil {
				s.issue("%type", name, err.Error(), false)
				continue
			}
			s.Types[name] = t
			declare(name)
			if f.Name == "%type" {
				gnuTyped[name] = t.Kind
			}
			if t.Kind == "regexp" && t.Re == nil {
				s.issue("%type", name, fmt.Sprintf("pattern /%s/ is not supported by agentrec and will not be checked", t.ReSrc), true)
			}
		}
	}
}

func (s *Schema) agentDescriptor(name, v string) {
	if name == "%agentrec_ref" {
		parts := strings.Fields(v)
		warn := false
		if n := len(parts); n >= 3 && (parts[n-1] == "warn" || parts[n-1] == "error") {
			warn = parts[n-1] == "warn"
			parts = parts[:n-1]
		}
		if len(parts) < 2 || len(parts) > 3 || !rec.ValidFieldName(parts[0]) {
			s.issue(name, "", "%agentrec_ref needs a field, a file, optionally a type and optionally warn, e.g. '%agentrec_ref: Origem canais.rec Canal warn'", false)
			return
		}
		ref := ExtRef{File: parts[1], Warn: warn}
		if len(parts) == 3 {
			ref.Type = parts[2]
		}
		s.Refs[parts[0]] = ref
		s.declared[parts[0]] = true
		return
	}
	switch name {
	case "%agentrec_list":
		parts := strings.Fields(v)
		if len(parts) == 0 || !rec.ValidFieldName(parts[0]) {
			s.issue(name, "", "%agentrec_list needs a field and optionally a separator, e.g. '%agentrec_list: Tags ,'", false)
			return
		}
		field := parts[0]
		sep := strings.TrimSpace(strings.TrimPrefix(v, field))
		if old, dup := s.Lists[field]; dup && old != sep {
			s.issue(name, field, fmt.Sprintf("%s is declared twice with different separators; the last one (%q) is used", field, sep), true)
		}
		s.Lists[field] = sep
		s.declared[field] = true
		return
	case "%agentrec_derive":
		parts := strings.Fields(v)
		if len(parts) < 3 || !rec.ValidFieldName(parts[0]) || !rec.ValidFieldName(parts[1]) {
			s.issue(name, "", "%agentrec_derive needs a field, the source field and a regex, e.g. '%agentrec_derive: Item Id ^([^@]+)'", false)
			return
		}
		field, source := parts[0], parts[1]
		pattern := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(v, field)), source))
		re, err := regexp.Compile(pattern)
		switch {
		case err != nil:
			s.issue(name, field, fmt.Sprintf("invalid regex /%s/ for %s: %v", pattern, field, err), false)
			return
		case field == source:
			s.issue(name, field, fmt.Sprintf("%s cannot be derived from itself", field), false)
			return
		}
		s.Derived[field] = Derive{Source: source, Re: re}
		s.declared[field] = true
		return
	case "%agentrec_doc":
		target, text, _ := strings.Cut(v, " ")
		text = strings.Join(strings.Fields(text), " ") // continuation lines become spaces
		field, value, isValue := strings.Cut(target, ".")
		if !rec.ValidFieldName(field) || (isValue && value == "") {
			s.issue(name, "", "%agentrec_doc needs FIELD or FIELD.value and a text, e.g. '%agentrec_doc: Status.regra confirmed several times'", false)
			return
		}
		if text == "" {
			s.issue(name, field, fmt.Sprintf("%%agentrec_doc for %s has no text", target), true)
			return
		}
		if slices.Contains(s.docOrder, target) {
			s.issue(name, field, fmt.Sprintf("%s is documented twice; the last text is used", target), true)
		}
		if isValue {
			if s.ValueDocs[field] == nil {
				s.ValueDocs[field] = map[string]string{}
			}
			s.ValueDocs[field][value] = text
		} else {
			s.FieldDocs[field] = text
		}
		s.docOrder = append(s.docOrder, target)
		return
	case "%agentrec_nested":
		for _, p := range strings.Fields(v) {
			if !rec.ValidFieldName(p) {
				s.issue(name, "", fmt.Sprintf("%%agentrec_nested: %q is not a field prefix", p), false)
				continue
			}
			s.Nested = append(s.Nested, p)
		}
		return
	}
	if !rec.ValidFieldName(v) {
		s.issue(name, "", fmt.Sprintf("%s must name a field", name), false)
		return
	}
	switch name {
	case "%agentrec_created_by":
		s.Agent.CreatedBy = v
	case "%agentrec_created_at":
		s.Agent.CreatedAt = v
	case "%agentrec_updated_by":
		s.Agent.UpdatedBy = v
	case "%agentrec_updated_at":
		s.Agent.UpdatedAt = v
	case "%agentrec_expires":
		s.Agent.Expires = v
	case "%agentrec_supersedes":
		s.Agent.Supersedes = v
	default:
		s.issue(name, "", fmt.Sprintf("unknown agentrec descriptor %s", name), true)
	}
}

func (s *Schema) infer(records []*rec.Block) {
	byName := map[string]*FieldInfo{}
	var order []string
	derived := make([]string, 0, len(s.Derived))
	for f := range s.Derived {
		derived = append(derived, f)
	}
	sort.Strings(derived)
	for _, r := range records {
		count := map[string]int{}
		see := func(name string, items []string) {
			fi := byName[name]
			if fi == nil {
				fi = &FieldInfo{Name: name}
				byName[name] = fi
				order = append(order, name)
			}
			for _, v := range items {
				if strings.Contains(v, "\n") {
					fi.MultiLn = true
				}
				if !fi.TooMany && !contains(fi.Distinct, v) {
					if len(fi.Distinct) == maxDistinct {
						fi.TooMany = true
					} else {
						fi.Distinct = append(fi.Distinct, v)
					}
				}
				fi.Inferred = mergeKind(fi.Inferred, valueKind(v))
			}
		}
		for _, f := range r.Fields() {
			if _, isDerived := s.Derived[f.Name]; isDerived {
				continue // a stored derived field is an error (validate); its value is computed
			}
			count[f.Name]++
			items := []string{f.Value}
			if sep := s.Lists[f.Name]; sep != "" {
				items = SplitList(f.Value, sep)
				count[f.Name] += len(items) // one-line lists are lists
			}
			see(f.Name, items)
		}
		for _, name := range derived { // derived fields are inferred like stored ones (D-2)
			if vals := s.derive(r, s.Derived[name]); len(vals) > 0 {
				count[name] = len(vals)
				see(name, vals)
			}
		}
		for n, c := range count {
			byName[n].Count++
			if c > 1 {
				byName[n].Multi = true
			}
		}
	}
	if s.Key != "" && byName[s.Key] != nil {
		s.Fields = append(s.Fields, byName[s.Key])
	}
	for _, n := range order {
		if n != s.Key {
			s.Fields = append(s.Fields, byName[n])
		}
	}
}

func contains(xs []string, v string) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

func valueKind(v string) string {
	switch {
	case strings.Contains(v, "\n"):
		return "text"
	case v == "":
		return ""
	}
	if c := v[0]; (c >= '0' && c <= '9') || c == '-' || c == '+' || c == '.' { // cheap pre-check
		if _, ok := ParseInt(v); ok {
			return "int"
		}
		if _, ok := ParseReal(v); ok {
			return "real"
		}
		if _, _, ok := ParseDate(v); ok {
			return "date"
		}
	}
	if l := strings.ToLower(v); l == "true" || l == "false" || l == "yes" || l == "no" {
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
	case (a == "int" && b == "real") || (a == "real" && b == "int"):
		return "real"
	case a == "text" || b == "text":
		return "text"
	}
	return "line"
}
