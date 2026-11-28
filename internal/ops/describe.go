package ops

import (
	"fmt"
	"sort"
	"strings"

	"github.com/darley-raffael/agentrec/internal/rec"
	"github.com/darley-raffael/agentrec/internal/schema"
)

const maxValueLen = 30

// Describe summarizes the schema of every type (RN-11). It is meant to be
// read by an agent at the start of a session, so it stays short.
func Describe(d *rec.Document) string {
	sets := d.Sets()
	if len(sets) == 0 {
		return "The file has no records yet. Use insert with a type name to create the first record.\n"
	}
	var sb strings.Builder
	for i, set := range sets {
		if i > 0 {
			sb.WriteByte('\n')
		}
		describeSet(&sb, set, schema.Compile(set))
	}
	return sb.String()
}

func describeSet(sb *strings.Builder, set *rec.RecordSet, s *schema.Schema) {
	name := set.Name
	if name == "" {
		name = "(untyped records)"
	}
	fmt.Fprintf(sb, "Type %s: %d records", name, s.Records)
	if s.Key != "" {
		fmt.Fprintf(sb, ", key %s", s.Key)
	}
	sb.WriteString(".")
	if s.Doc != "" {
		sb.WriteString(" " + s.Doc)
	}
	sb.WriteString("\nFields:\n")
	seen := map[string]bool{}
	for _, f := range s.Fields {
		seen[f.Name] = true
		sb.WriteString("- " + fieldLine(s, f.Name, f) + "\n")
	}
	for _, n := range s.FieldNames() {
		if !seen[n] {
			sb.WriteString("- " + fieldLine(s, n, nil) + "\n")
		}
	}
	var extra []string
	if len(s.Sort) > 0 {
		extra = append(extra, "default sort: "+strings.Join(s.Sort, ", "))
	}
	if len(s.Allowed) > 0 {
		extra = append(extra, "only these fields are allowed: "+strings.Join(s.Allowed, ", "))
	}
	if s.Size != nil {
		extra = append(extra, fmt.Sprintf("number of records must be %s %d", s.Size.Op, s.Size.N))
	}
	if len(s.Sort) == 0 { // escritas-e-esquema RN-5
		if f := firstDateField(s); f != "" {
			extra = append(extra, fmt.Sprintf("no default sort: results come in file order; for the most recent first, query with --sort -%s (MCP sort: \"-%s\"); %%sort in the schema only sorts ascending", f, f))
		}
	}
	for _, f := range sortedKeys(s.Lists) {
		if s.Lists[f] == "" && contains(s.Unique, f) {
			extra = append(extra, fmt.Sprintf("warning: %s is declared as a list (%%agentrec_list) and as %%unique", f))
		}
	}
	for _, p := range s.Nested {
		extra = append(extra, fmt.Sprintf("fields %s_* form the object %s in JSON output (filter and write with the flat names)", p, p))
	}
	if len(s.NotEnforced) > 0 {
		extra = append(extra, "not enforced by agentrec: "+strings.Join(s.NotEnforced, ", "))
	}
	a := s.Agent
	declaredOrUsed := func(field, def string) bool {
		return field != def || s.Field(field) != nil || s.Types[field] != nil
	}
	// Explain expiration/supersession only when the type uses them (saves tokens).
	if declaredOrUsed(a.Expires, schema.DefaultAgentFields.Expires) || declaredOrUsed(a.Supersedes, schema.DefaultAgentFields.Supersedes) {
		extra = append(extra, fmt.Sprintf("%s (date-time with zone) hides expired records; %s (key of another record) hides the superseded one", a.Expires, a.Supersedes))
	}
	extra = append(extra, fmt.Sprintf("%s/%s/%s/%s are set automatically", a.CreatedBy, a.CreatedAt, a.UpdatedBy, a.UpdatedAt))
	for _, e := range extra {
		sb.WriteString(e + "\n")
	}
}

func fieldLine(s *schema.Schema, name string, f *schema.FieldInfo) string {
	var parts []string
	kind := ""
	if d, ok := s.Derived[name]; ok {
		kind = fmt.Sprintf("derived from %s by /%s/, not stored", d.Source, d.Re.String())
		if t := s.Types[name]; t != nil {
			kind += "; " + t.Describe()
		}
	} else if ref, ok := s.Refs[name]; ok {
		kind = "reference to the key of " + ref.File
		if ref.Type != "" {
			kind = fmt.Sprintf("reference to %s in %s", ref.Type, ref.File)
		}
		if ref.Warn {
			kind += ", broken references only warn"
		}
	} else if t := s.Types[name]; t != nil {
		kind = t.Describe()
	} else if f != nil {
		kind = f.Inferred
		if f.MultiLn {
			kind = "multiline text"
		}
	}
	if _, derived := s.Derived[name]; s.IsList(name) && !derived {
		kind = strings.TrimSpace("list of " + kind)
		if sep := s.Lists[name]; sep != "" {
			kind += fmt.Sprintf(", on one line separated by %q", sep)
		}
	}
	if kind != "" {
		parts = append(parts, kind)
	}
	required := name == s.Key
	for _, m := range s.Mandatory {
		required = required || m == name
	}
	switch {
	case required:
		parts = append(parts, "required")
	case f == nil:
		parts = append(parts, "no values yet")
	case f.Count < s.Records:
		parts = append(parts, fmt.Sprintf("in %d of %d", f.Count, s.Records))
	}
	for _, rule := range []struct {
		list []string
		word string
	}{{s.Unique, "at most once per record"}, {s.Singular, "unique across records"}, {s.Auto, "auto-generated if omitted"}} {
		for _, x := range rule.list {
			if x == name {
				parts = append(parts, rule.word)
			}
		}
	}
	if f != nil && showValues(s, name, f) {
		parts = append(parts, "values: "+strings.Join(f.Distinct, ", "))
	}
	line := name
	if len(parts) > 0 {
		line += " (" + strings.Join(parts, "; ") + ")"
	}
	if doc := s.FieldDocs[name]; doc != "" {
		line += ": " + doc
	}
	if vd := s.ValueDocs[name]; len(vd) > 0 {
		var vals []string
		order := []string{}
		if t := s.Types[name]; t != nil && t.Kind == "enum" {
			order = t.Enum
		}
		// only values of the enum: documented values outside it are warned by validate
		// and must not look allowed here
		for _, v := range order {
			if d, ok := vd[v]; ok {
				vals = append(vals, v+" = "+d)
			}
		}
		if len(vals) > 0 {
			line += "\n  values: " + strings.Join(vals, "; ")
		}
	}
	return line
}

func showValues(s *schema.Schema, name string, f *schema.FieldInfo) bool {
	if t := s.Types[name]; t != nil && t.Kind == "enum" {
		return false
	}
	if name == s.Key || f.TooMany || len(f.Distinct) < 2 || f.MultiLn || f.Inferred == "real" || f.Inferred == "date" {
		return false
	}
	for _, v := range f.Distinct {
		if len(v) > maxValueLen {
			return false
		}
	}
	return true
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// firstDateField is the first date field in display order that is not
// provenance or expiration.
func firstDateField(s *schema.Schema) string {
	skip := s.Agent.Provenance()
	skip[s.Agent.Expires] = true
	for _, n := range append(fieldOrder(s), s.FieldNames()...) {
		if !skip[n] && s.Kind(n) == "date" {
			return n
		}
	}
	return ""
}

func fieldOrder(s *schema.Schema) []string {
	out := make([]string, 0, len(s.Fields))
	for _, f := range s.Fields {
		out = append(out, f.Name)
	}
	return out
}
