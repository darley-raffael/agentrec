package importer

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/darley-raffael/agentrec/internal/arec"
	legacyrec "github.com/darley-raffael/agentrec/internal/legacy/rec"
	legacy "github.com/darley-raffael/agentrec/internal/legacy/schema"
	"github.com/darley-raffael/agentrec/internal/schema"
)

// fromRec converts a recfile (agentrec up to 0.3) into an .arec file
// (formato-proprio RN-36 to RN-39). Problems that do not stop the conversion
// are returned as warnings.
func fromRec(data []byte, o Options) (string, []string, error) {
	d, err := legacyrec.Parse(data)
	if err != nil {
		return "", nil, fmt.Errorf("the recfile does not parse: %v", err)
	}
	sets := d.Sets()
	var set *legacyrec.RecordSet
	var names []string
	for _, s := range sets {
		name := s.Name
		if name == "" {
			name = "(untyped records)"
		}
		names = append(names, name)
		if o.Type != "" && name == o.Type {
			set = s
		}
	}
	switch {
	case len(sets) == 0:
		return "", nil, fmt.Errorf("the recfile has no record types")
	case o.Type != "" && set == nil:
		return "", nil, fmt.Errorf("type %q does not exist; types: %s", o.Type, strings.Join(names, ", "))
	case set == nil && len(sets) > 1:
		return "", nil, fmt.Errorf("the recfile has several types; choose one with --type (one of: %s)", strings.Join(names, ", "))
	case set == nil:
		set = sets[0]
	}
	c := &recConverter{set: set, sc: legacy.Compile(set), o: o, comments: headerComments(d, set)}
	return c.run()
}

// headerComments are the comments of the file that belong to the type: the
// comment blocks before its descriptor (after the previous type) and the
// comments inside the descriptor. They go to the header of the .arec.
func headerComments(d *legacyrec.Document, set *legacyrec.RecordSet) []string {
	var out []string
	for _, b := range d.Blocks {
		switch {
		case b == set.Descriptor:
			for _, e := range b.Entries {
				if e.IsComment {
					out = append(out, e.Comment)
				}
			}
			return out
		case b.Kind == legacyrec.KindComment:
			for _, e := range b.Entries {
				out = append(out, e.Comment)
			}
		case b.Kind == legacyrec.KindDescriptor || b.Kind == legacyrec.KindRecord:
			if set.Descriptor != nil {
				out = nil // comments of an earlier type
			} else {
				return out // untyped records: comments before the first record
			}
		}
	}
	return out
}

type recConverter struct {
	set      *legacyrec.RecordSet
	sc       *legacy.Schema
	o        Options
	comments []string
	warn     []string
}

func (c *recConverter) warnf(format string, a ...any) {
	c.warn = append(c.warn, fmt.Sprintf(format, a...))
}

// recField is a field of the converted schema.
type recField struct {
	name, kind, doc, derive, role string
	list, required, unique, auto  bool
	values                        []string
	valueDocs                     map[string]string
	targets                       []string // record targets
	warn                          bool
}

func (c *recConverter) provenance() map[string]bool {
	return c.sc.Agent.Provenance()
}

// order lists the fields: the key, then the fields in the order the
// descriptors first name them (%allowed usually lists them all), then the
// fields seen only in the data; provenance fields are not fields.
func (c *recConverter) order() []string {
	prov := c.provenance()
	var out []string
	add := func(n string) {
		if n != "" && !prov[n] && legacyrec.ValidFieldName(n) && !strings.HasPrefix(n, "%") && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	add(c.sc.Key)
	if c.set.Descriptor != nil {
		for _, f := range c.set.Descriptor.Fields() {
			words := strings.Fields(f.Value)
			if len(words) == 0 {
				continue
			}
			switch f.Name {
			case "%mandatory", "%allowed", "%unique", "%singular", "%sort", "%auto", "%prohibit":
				for _, w := range words {
					add(strings.Trim(w, ",-"))
				}
			case "%type", "%agentrec_type":
				for _, n := range strings.Split(words[0], ",") {
					add(n)
				}
			case "%agentrec_list", "%agentrec_ref", "%agentrec_derive", "%agentrec_expires", "%agentrec_supersedes":
				add(words[0])
			case "%agentrec_doc":
				n, _, _ := strings.Cut(words[0], ".")
				add(n)
			}
		}
	}
	for _, f := range c.sc.Fields {
		add(f.Name)
	}
	for _, n := range c.sc.FieldNames() {
		add(n)
	}
	return out
}

// allValues returns every value of a field in the records.
func (c *recConverter) allValues(name string) []string {
	var out []string
	for _, r := range c.set.Records {
		out = append(out, c.sc.Values(r, name)...)
	}
	return out
}

func allOK(vals []string, ok func(string) bool) bool {
	for _, v := range vals {
		if !ok(v) {
			return false
		}
	}
	return true
}

func (c *recConverter) field(name string) *recField {
	sc := c.sc
	f := &recField{name: name, kind: "line", doc: sc.FieldDocs[name], valueDocs: sc.ValueDocs[name]}
	f.list = sc.IsList(name)
	f.required = slices.Contains(sc.Mandatory, name) && name != sc.Key // the key is always required
	f.unique = slices.Contains(sc.Singular, name)
	f.auto = slices.Contains(sc.Auto, name)
	vals := c.allValues(name)
	if d, ok := sc.Derived[name]; ok {
		f.derive = d.Source + " " + d.Re.String()
		f.list, f.required = false, false
	}
	t := sc.Types[name]
	switch {
	case t == nil:
		if !f.list && !allOK(vals, func(v string) bool { return !strings.Contains(v, "\n") }) {
			f.kind = "text"
		}
	case t.Kind == "int" || t.Kind == "bool" || t.Kind == "email" || t.Kind == "uuid" || t.Kind == "line":
		f.kind = t.Kind
		if t.Kind == "bool" && !allOK(vals, func(v string) bool { return v == "true" || v == "false" }) {
			f.kind = "line"
			c.warnf("%s: boolean values other than true/false (yes, 1...) are not accepted; the field became line", name)
		}
	case t.Kind == "real":
		f.kind = "decimal"
	case t.Kind == "range":
		f.kind = "int"
		c.warnf("%s: range %d..%d has no equivalent; the field became int, without the bounds", name, t.Min, t.Max)
	case t.Kind == "date":
		switch {
		case allOK(vals, func(v string) bool { _, ok := schema.ParseDate(v); return ok }):
			f.kind = "date"
		case allOK(vals, func(v string) bool { _, ok := schema.ParseDateTime(v); return ok }):
			f.kind = "datetime"
		default:
			c.warnf("%s: dates in different forms (or not ISO 8601); the field became line, review it", name)
		}
	case t.Kind == "enum":
		f.kind = "enum"
		f.values = t.Enum
		for _, v := range t.Enum {
			if !schema.ValidEnumValue(v) {
				c.warnf("%s: the enum value %q is not valid in .arec (letters, digits, '-', '_'); fix it in the schema", name, v)
			}
		}
	case t.Kind == "rec" && t.Ref == c.set.Name && c.set.Name != "":
		f.kind = "ref"
		f.targets = []string{"SELF"}
	case t.Kind == "rec":
		c.warnf("%s: reference to the type %s of the same recfile; it became line (import %s to its own file and declare 'record:')", name, t.Ref, t.Ref)
	default:
		c.warnf("%s: type %s has no equivalent; the field became line", name, t.Kind)
	}
	if ref, ok := sc.Refs[name]; ok {
		f.kind = "ref"
		file := ref.File
		if strings.EqualFold(filepath.Ext(file), ".rec") {
			file = strings.TrimSuffix(file, filepath.Ext(file)) + ".arec"
			c.warnf("%s: references %s, which must also be imported (as %s)", name, ref.File, file)
		}
		f.targets = []string{file}
		f.warn = ref.Warn
		if ref.Type != "" {
			c.warnf("%s: the reference named the type %s; in .arec each file has one type", name, ref.Type)
		}
	}
	if f.list && f.kind == "text" {
		f.kind = "line"
	}
	if f.auto && !slices.Contains([]string{"int", "uuid", "date", "datetime"}, f.kind) {
		if f.kind == "line" && allOK(vals, func(v string) bool { _, ok := schema.ParseInt(v); return ok }) {
			f.kind = "int"
		} else {
			f.auto = false
			c.warnf("%s: %%auto only applies to int, uuid, date and datetime; it was dropped", name)
		}
	}
	switch name {
	case sc.Agent.Expires:
		f.role = schema.RoleExpires
		f.kind = "datetime"
	case sc.Agent.Supersedes:
		f.role = schema.RoleSupersedes
		f.kind = "ref"
		f.targets = []string{"SELF"}
	}
	return f
}

func (c *recConverter) run() (string, []string, error) {
	sc := c.sc
	for _, n := range sc.NotEnforced {
		c.warnf("%s has no equivalent and was dropped", n)
	}
	if sc.Size != nil {
		c.warnf("%%size has no equivalent and was dropped")
	}
	if len(sc.Prohibit) > 0 {
		c.warnf("%%prohibit has no equivalent and was dropped (only declared fields are accepted)")
	}
	if len(sc.Nested) > 0 {
		c.warnf("%%agentrec_nested was dropped: JSON output keeps the flat names (%s_...)", sc.Nested[0])
	}
	for _, i := range sc.Issues {
		if !i.Warning {
			c.warnf("the recfile schema has a problem: %s", i.String())
		}
	}
	self := filepath.Base(c.o.Output)
	if self == "." || self == "" {
		self = "this file"
	}
	var sb strings.Builder
	sb.WriteString("%agentrec 1\n")
	src := c.o.Source
	if src == "" || src == "-" {
		src = "standard input"
	}
	for _, l := range c.comments {
		sb.WriteString(l + "\n")
	}
	fmt.Fprintf(&sb, "# Imported from %s by agentrec import on %s.\n", filepath.Base(src), c.o.Now.Format("2006-01-02"))
	if c.set.Name != "" {
		fmt.Fprintf(&sb, "%%type %s\n", c.set.Name)
		if sc.Doc != "" {
			fmt.Fprintf(&sb, "  doc: %s\n", oneLine(sc.Doc))
		}
	}
	if sc.Key != "" {
		fmt.Fprintf(&sb, "%%key %s\n", sc.Key)
	}
	if len(sc.Sort) > 0 {
		var keys []string
		for _, k := range sc.Sort {
			switch k {
			case sc.Agent.CreatedAt:
				k = "@created"
			case sc.Agent.CreatedBy:
				k = "@created_by"
			case sc.Agent.UpdatedAt:
				k = "@updated"
			case sc.Agent.UpdatedBy:
				k = "@updated_by"
			}
			keys = append(keys, k)
		}
		fmt.Fprintf(&sb, "%%sort %s\n", strings.Join(keys, " "))
	}
	sb.WriteString("\n")
	order := c.order()
	fields := map[string]*recField{}
	for _, n := range order {
		f := c.field(n)
		fields[n] = f
		line := "%field " + n + " "
		if f.list {
			line += "list "
		}
		line += f.kind
		if f.required {
			line += " required"
		}
		if f.unique {
			line += " unique"
		}
		sb.WriteString(line + "\n")
		if f.doc != "" {
			sb.WriteString("  doc: " + oneLine(f.doc) + "\n")
		}
		if len(f.values) > 0 {
			sb.WriteString("  values:\n")
			for _, v := range f.values {
				if d := f.valueDocs[v]; d != "" {
					sb.WriteString("    " + v + ": " + oneLine(d) + "\n")
				} else {
					sb.WriteString("    " + v + "\n")
				}
			}
		}
		for _, t := range f.targets {
			if t == "SELF" {
				if c.o.Output == "" {
					c.warnf("%s: references records of the same file; set 'record:' to the name of the .arec file (pass -o to fill it in)", n)
					t = "THIS-FILE.arec"
				} else {
					t = self
				}
			}
			sb.WriteString("  record: " + t + "\n")
		}
		if f.warn {
			sb.WriteString("  broken: warn\n")
		}
		if f.derive != "" {
			sb.WriteString("  derive: " + f.derive + "\n")
		}
		if f.role != "" {
			sb.WriteString("  role: " + f.role + "\n")
		}
		if f.auto {
			sb.WriteString("  auto:\n")
		}
	}
	if !c.o.SchemaOnly {
		prov := sc.Agent
		for i, r := range c.set.Records {
			b := arec.NewRecord(nil)
			for _, e := range r.Entries {
				if e.IsComment {
					b.Entries = append(b.Entries, arec.Entry{IsComment: true, Comment: e.Comment})
				}
			}
			for _, n := range order {
				f := fields[n]
				if f.derive != "" {
					continue
				}
				vals := sc.Values(r, n)
				if len(vals) == 0 {
					continue
				}
				if f.list {
					for _, v := range vals {
						if err := arec.CheckItem(v); err != nil {
							return "", nil, fmt.Errorf("record %d, field %s: %v", i+1, n, err)
						}
					}
					b.Entries = append(b.Entries, arec.Entry{Field: arec.Field{Name: n, List: true, Items: vals}})
					continue
				}
				if len(vals) > 1 {
					c.warnf("record %d: %s has %d values; only the first was kept", i+1, n, len(vals))
				}
				v := strings.TrimRight(vals[0], "\n")
				if err := arec.CheckValue(v); err != nil {
					return "", nil, fmt.Errorf("record %d, field %s: %v", i+1, n, err)
				}
				b.Entries = append(b.Entries, arec.Entry{Field: arec.Field{Name: n, Value: v}})
			}
			for _, m := range []struct{ name, at, by string }{{"created", prov.CreatedAt, prov.CreatedBy}, {"updated", prov.UpdatedAt, prov.UpdatedBy}} {
				if at, by, ok := c.meta(i+1, r, m.name, m.at, m.by); ok {
					b.SetMeta(m.name, at, by)
				}
			}
			sb.WriteString("\n" + b.Canonical("\n"))
		}
	}
	out := sb.String()
	doc, err := arec.Parse([]byte(out))
	if err != nil {
		return "", nil, fmt.Errorf("internal error: the generated file does not parse: %v", err)
	}
	res := schema.Validate(doc, c.o.Output)
	for _, i := range res.Issues {
		if i.Rule != "ref" || !i.Warning { // "not checked" references: the other files come later
			c.warnf("after import: %s", strings.TrimPrefix(i.String(), "warning: "))
		}
	}
	return out, c.warn, nil
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// meta converts the provenance fields of a record into an @ line: the date
// in RFC 3339 (old forms are converted; without a zone, UTC is assumed) and
// the actor without spaces. Problems are warnings.
func (c *recConverter) meta(rec int, r *legacyrec.Block, name, atField, byField string) (at, by string, ok bool) {
	at, okAt := r.Get(atField)
	by, okBy := r.Get(byField)
	by = strings.TrimSpace(by)
	if !okAt {
		if okBy {
			c.warnf("record %d: %s without %s was dropped (@%s needs the date)", rec, byField, atField, name)
		}
		return "", "", false
	}
	if _, valid := schema.ParseDateTime(at); !valid {
		t, zone, parsed := legacy.ParseDate(at)
		if !parsed {
			c.warnf("record %d: %s %q is not a date; @%s was dropped", rec, atField, at, name)
			return "", "", false
		}
		converted := t.Format(time.RFC3339)
		if !zone {
			converted = t.UTC().Format(time.RFC3339)
			c.warnf("record %d: %s %q has no time zone; UTC was assumed (%s)", rec, atField, at, converted)
		}
		at = converted
	}
	if strings.ContainsAny(by, " \t") {
		fixed := strings.Join(strings.Fields(by), "_")
		c.warnf("record %d: the actor %q has spaces; it became %q", rec, by, fixed)
		by = fixed
	}
	return at, by, true
}
