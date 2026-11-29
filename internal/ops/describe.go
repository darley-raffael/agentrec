package ops

import (
	"fmt"
	"strings"

	"github.com/darley-raffael/agentrec/internal/arec"
	"github.com/darley-raffael/agentrec/internal/schema"
)

const maxValueLen = 30

// Describe summarizes the schema (formato-proprio RN-41). It is meant to be
// read by an agent at the start of a session, so it stays short.
func Describe(d *arec.Document, env Env) string {
	s := schema.Compile(d, env.Path)
	var sb strings.Builder
	name := s.Name
	if name == "" {
		name = "(unnamed)"
	}
	fmt.Fprintf(&sb, "Type %s: %d records", name, s.Records)
	if s.Key != "" {
		fmt.Fprintf(&sb, ", key %s", s.Key)
	}
	sb.WriteString(".")
	if s.Doc != "" {
		sb.WriteString(" " + s.Doc)
	}
	if s.Open && len(s.Inferred) == 0 {
		sb.WriteString("\nNo fields yet: insert accepts any field (declare fields with %field to validate them).\n")
		return sb.String()
	}
	sb.WriteString("\nFields:\n")
	if s.Open {
		for _, f := range s.Inferred {
			sb.WriteString("- " + inferredLine(s, f) + "\n")
		}
	} else {
		for _, f := range s.Fields {
			sb.WriteString("- " + fieldLine(s, f) + "\n")
		}
	}
	var extra []string
	if s.Open {
		extra = append(extra, "no %field declared: any field is accepted")
	}
	if len(s.Sort) > 0 {
		var ks []string
		for _, k := range s.Sort {
			if k.Desc {
				ks = append(ks, "-"+k.Field)
			} else {
				ks = append(ks, k.Field)
			}
		}
		extra = append(extra, "default sort: "+strings.Join(ks, ", "))
	} else if f := firstDateField(s); f != "" {
		extra = append(extra, fmt.Sprintf("no default sort: results come in file order; for the most recent first, query with --sort -%s (MCP sort: \"-%s\")", f, f))
	}
	if s.Expires != "" || s.Supersedes != "" {
		var parts []string
		if s.Expires != "" {
			parts = append(parts, fmt.Sprintf("%s (date-time with zone) hides expired records", s.Expires))
		}
		if s.Supersedes != "" {
			parts = append(parts, fmt.Sprintf("%s (key of another record) hides the superseded one", s.Supersedes))
		}
		extra = append(extra, strings.Join(parts, "; "))
	}
	extra = append(extra, "@created/@created_by/@updated/@updated_by are set automatically")
	for _, e := range extra {
		sb.WriteString(e + "\n")
	}
	return sb.String()
}

func targetsText(f *schema.FieldDef) string {
	var ts []string
	for _, t := range f.Targets {
		if t.Kind == "record" {
			ts = append(ts, "the key of "+t.Path)
		} else {
			ts = append(ts, "file "+t.Path)
		}
	}
	return "reference to " + strings.Join(ts, " or ")
}

func fieldLine(s *schema.Schema, f *schema.FieldDef) string {
	var parts []string
	kind := f.Type.Kind
	switch {
	case f.Derive != nil:
		kind = fmt.Sprintf("derived from %s by /%s/, not stored; %s", f.Derive.Source, f.Derive.Re.String(), f.Type.Kind)
	case f.Type.Kind == "ref":
		kind = targetsText(f)
		if f.Warn {
			kind += ", broken references only warn"
		}
	case f.Type.Kind == "enum":
		kind = "enum: " + strings.Join(f.Type.EnumValues(), ", ")
	case f.Type.Kind == "text":
		kind = "text, may span lines"
	case f.Type.Kind == "datetime":
		kind = "date-time with zone"
	}
	if f.List {
		kind = "list of " + kind
	}
	parts = append(parts, kind)
	info := s.Info(f.Name)
	switch {
	case f.Required || f.Name == s.Key:
		parts = append(parts, "required")
	case f.Derive != nil:
	case info == nil:
		parts = append(parts, "no values yet")
	case info.Count < s.Records:
		parts = append(parts, fmt.Sprintf("in %d of %d", info.Count, s.Records))
	}
	if f.Unique {
		parts = append(parts, "unique across records")
	}
	if f.Auto {
		parts = append(parts, "auto-generated if omitted")
	}
	if info != nil && f.Type.Kind != "enum" && showValues(s, f.Name, info) {
		parts = append(parts, "values: "+strings.Join(info.Distinct, ", "))
	}
	line := f.Name + " (" + strings.Join(parts, "; ") + ")"
	if f.Doc != "" {
		line += ": " + f.Doc
	}
	var docs []string
	for _, v := range f.Type.Values {
		if v.Doc != "" {
			docs = append(docs, v.Value+" = "+v.Doc)
		}
	}
	if len(docs) > 0 {
		line += "\n  values: " + strings.Join(docs, "; ")
	}
	return line
}

func inferredLine(s *schema.Schema, f *schema.FieldInfo) string {
	var parts []string
	kind := f.Inferred
	if f.MultiLn {
		kind = "multiline text"
	}
	if f.List {
		kind = strings.TrimSpace("list of " + kind)
	}
	if kind != "" {
		parts = append(parts, kind)
	}
	switch {
	case f.Name == s.Key:
		parts = append(parts, "required")
	case f.Count < s.Records:
		parts = append(parts, fmt.Sprintf("in %d of %d", f.Count, s.Records))
	}
	if showValues(s, f.Name, f) {
		parts = append(parts, "values: "+strings.Join(f.Distinct, ", "))
	}
	return f.Name + " (" + strings.Join(parts, "; ") + ")"
}

func showValues(s *schema.Schema, name string, f *schema.FieldInfo) bool {
	if name == s.Key || f.TooMany || len(f.Distinct) < 2 || f.MultiLn || f.Inferred == "decimal" || f.Inferred == "date" || f.Inferred == "datetime" {
		return false
	}
	if d := s.Def(name); d != nil && (d.Type.Numeric() || d.Type.Temporal() || d.Type.Kind == "text") {
		return false
	}
	for _, v := range f.Distinct {
		if len(v) > maxValueLen {
			return false
		}
	}
	return true
}

// firstDateField is the first date field in display order that is not the
// expiration.
func firstDateField(s *schema.Schema) string {
	for _, n := range s.FieldNames() {
		if n != s.Expires && s.Kind(n) == "date" {
			return n
		}
	}
	return ""
}
