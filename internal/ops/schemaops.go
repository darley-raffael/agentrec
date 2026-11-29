package ops

// Schema operations (esquema-por-comando): create a file with its schema and
// change the schema without editing the header by hand. Every operation
// edits header directives (arec.Node) and the affected records on a copy of
// the document; the copy is kept only if it has no new validation errors
// (RN-2), so the schema rules live in package schema alone (D-5).

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/darley-raffael/agentrec/internal/arec"
	"github.com/darley-raffael/agentrec/internal/importer"
	"github.com/darley-raffael/agentrec/internal/query"
	"github.com/darley-raffael/agentrec/internal/schema"
)

// SchemaOps lists the schema operations, in the order of the help.
var SchemaOps = []string{"init", "add-field", "drop-field", "rename-field", "set-type", "set-doc", "set-sort", "derive"}

// EnumSpec is a value of an enum field: "value" or {"value": ..., "doc": ...}.
type EnumSpec struct {
	Value string `json:"value"`
	Doc   string `json:"doc,omitempty"`
}

// UnmarshalJSON accepts a string or an object.
func (e *EnumSpec) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*e = EnumSpec{Value: s}
		return nil
	}
	type plain EnumSpec
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return fmt.Errorf(`an enum value is "value" or {"value": "...", "doc": "..."}`)
	}
	*e = EnumSpec(p)
	return nil
}

// ParseEnumSpec reads "value" or "value:doc" (CLI).
func ParseEnumSpec(s string) EnumSpec {
	v, doc, _ := strings.Cut(s, ":")
	return EnumSpec{Value: strings.TrimSpace(v), Doc: strings.TrimSpace(doc)}
}

// StringList is a text or an array of texts.
type StringList []string

// UnmarshalJSON accepts a string or an array of strings.
func (l *StringList) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*l = StringList{s}
		return nil
	}
	var a []string
	if err := json.Unmarshal(b, &a); err != nil {
		return fmt.Errorf("expected a text or an array of texts")
	}
	*l = a
	return nil
}

// FieldSpec describes a field to declare (RN-15): the same object in the
// --json of init and add-field and in the MCP.
type FieldSpec struct {
	Name     string     `json:"name,omitempty"`
	Type     string     `json:"type,omitempty"` // as in %field: "line", "list ref"...
	Required bool       `json:"required,omitempty"`
	Unique   bool       `json:"unique,omitempty"`
	Doc      string     `json:"doc,omitempty"`
	Values   []EnumSpec `json:"values,omitempty"`
	Record   StringList `json:"record,omitempty"`
	File     StringList `json:"file,omitempty"`
	Broken   string     `json:"broken,omitempty"`
	Derive   string     `json:"derive,omitempty"` // "SOURCE REGEX"
	Role     string     `json:"role,omitempty"`
	Auto     bool       `json:"auto,omitempty"`
}

// ParseFieldLine reads a field written like a %field line, without the
// directive: "status enum required" (CLI --field).
func ParseFieldLine(s string) (FieldSpec, error) {
	parts := strings.Fields(s)
	if len(parts) < 2 {
		return FieldSpec{}, userErr("field %q needs a name and a type, e.g. 'status enum required'", s)
	}
	f := FieldSpec{Name: parts[0]}
	var typ []string
	for _, p := range parts[1:] {
		switch p {
		case "required":
			f.Required = true
		case "unique":
			f.Unique = true
		default:
			typ = append(typ, p)
		}
	}
	f.Type = strings.Join(typ, " ")
	return f, nil
}

// typeProps are the properties a FieldSpec sets that depend on the type.
func (f FieldSpec) typeProps() []arec.Node {
	var out []arec.Node
	if len(f.Values) > 0 {
		v := arec.Node{Name: "values"}
		for _, e := range f.Values {
			v.Children = append(v.Children, arec.Node{Name: e.Value, Value: e.Doc})
		}
		out = append(out, v)
	}
	for _, r := range f.Record {
		out = append(out, arec.Node{Name: "record", Value: r})
	}
	for _, p := range f.File {
		out = append(out, arec.Node{Name: "file", Value: p})
	}
	if f.Broken != "" {
		out = append(out, arec.Node{Name: "broken", Value: f.Broken})
	}
	if f.Auto {
		out = append(out, arec.Node{Name: "auto"})
	}
	return out
}

// Node returns the %field directive of the spec.
func (f FieldSpec) Node() arec.Node {
	head := []string{f.Name}
	head = append(head, strings.Fields(f.Type)...)
	if f.Required {
		head = append(head, "required")
	}
	if f.Unique {
		head = append(head, "unique")
	}
	n := arec.Node{Name: "%field", Value: strings.Join(head, " ")}
	if f.Doc != "" {
		n.Children = append(n.Children, arec.Node{Name: "doc", Value: f.Doc})
	}
	n.Children = append(n.Children, f.typeProps()...)
	if f.Derive != "" {
		n.Children = append(n.Children, arec.Node{Name: "derive", Value: f.Derive})
	}
	if f.Role != "" {
		n.Children = append(n.Children, arec.Node{Name: "role", Value: f.Role})
	}
	return n
}

// DocSet is one documentation of set-doc: a field, "field.value" (an enum
// value) or "%type", and the text ("" removes it).
type DocSet struct {
	Target string
	Text   string
}

// SchemaRequest holds the parameters of the schema operations.
type SchemaRequest struct {
	Op       string
	DryRun   bool       // only changes the output; the store does not save (D-3)
	Field    string     // add-field (when Spec has no name), drop, rename, set-type, derive
	To       string     // rename-field
	Type     string     // set-type; derive of a field not declared
	Spec     *FieldSpec // add-field; set-type: properties of the new type
	After    string     // add-field
	Default  any        // add-field
	Docs     []DocSet   // set-doc
	Sort     []string   // set-sort, init
	Source   string     // derive
	Regex    string     // derive
	TypeName string     // init
	Doc      string     // init
	Key      string     // init
	Fields   []FieldSpec
}

// result is the output of an operation (RN-4): a summary line and the
// directives as written.
type result struct {
	summary string
	lines   []string
}

func (r *result) dir(n arec.Node) { r.lines = append(r.lines, strings.TrimRight(n.String(), "\n")) }

func (r *result) removed(n arec.Node) {
	r.lines = append(r.lines, "- "+strings.SplitN(n.String(), "\n", 2)[0])
}

func (r *result) String() string {
	out := r.summary + "\n"
	for _, l := range r.lines {
		out += l + "\n"
	}
	return out
}

var schemaFuncs = map[string]func(*arec.Document, SchemaRequest, Env) (*result, error){
	"init": schemaInit, "add-field": addField, "drop-field": dropField, "rename-field": renameField,
	"set-type": setType, "set-doc": setDoc, "set-sort": setSort, "derive": deriveField,
}

// Schema runs a schema operation on the document. Everything is checked on
// a copy, which replaces d only if it has no new errors (RN-2). Provenance
// is not touched and no actor is needed (RN-6).
func Schema(d *arec.Document, req SchemaRequest, env Env) (string, error) {
	fn := schemaFuncs[req.Op]
	if fn == nil {
		return "", userErr("unknown schema operation %q; operations: %s", req.Op, strings.Join(SchemaOps, ", "))
	}
	c := d.Clone()
	res, err := fn(c, req, env)
	if err != nil {
		return "", err
	}
	if res.lines == nil && strings.HasPrefix(res.summary, "nothing to change") {
		return res.prefixed(req.DryRun), nil
	}
	var from, to string
	if req.Op == "rename-field" {
		from, to = req.Field, req.To
	}
	if err := commitBy(d, c, env, schemaIdent(from, to)); err != nil {
		return "", err
	}
	return res.prefixed(req.DryRun), nil
}

func (r *result) prefixed(dry bool) string {
	if dry {
		return "dry run (nothing written): " + r.String()
	}
	return r.String()
}

// schemaIdent identifies a validation error by the position of its record
// (schema operations neither add nor remove records), so an error that was
// already there is not taken for a new one because its record was rewritten
// or its field renamed (RN-2). Errors from before a rename-field are read
// with the new name.
func schemaIdent(from, to string) func(schema.Issue, bool) string {
	var re *regexp.Regexp
	if from != "" {
		re = regexp.MustCompile(`\b` + regexp.QuoteMeta(from) + `\b`)
	}
	return func(i schema.Issue, before bool) string {
		field, msg := i.Field, i.Msg
		if before && re != nil {
			if field == from {
				field = to
			}
			msg = re.ReplaceAllString(msg, to)
		}
		return fmt.Sprintf("%d\x00%s\x00%s\x00%s", i.Pos, field, i.Rule, msg)
	}
}

// ---------- helpers ----------

// setDir replaces a directive, with the line of %field and %sort in
// canonical form (single spaces).
func setDir(d *arec.Document, r arec.DirRef, n arec.Node) {
	switch n.Name {
	case "%field":
		n.Value = parseHead(n.Value).String()
	case "%sort":
		n.Value = strings.Join(strings.Fields(n.Value), " ")
	}
	d.SetDirective(r, n)
}

// defaultTypeName is the type name from the file name, made a valid name
// (minhas-tarefas -> minhas_tarefas, 2027 -> F_2027), as the import does.
func defaultTypeName(path string) string {
	if path == "" {
		return ""
	}
	return importer.FieldName(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
}

// declaredList lists the declared fields of a document for messages.
func declaredList(d *arec.Document) string {
	var names []string
	for _, r := range d.Directives() {
		if n := fieldName(r.Block.Nodes[r.Index]); n != "" {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return ""
	}
	return "; fields: " + strings.Join(names, ", ")
}

// fieldName returns the field declared by a %field directive.
func fieldName(n arec.Node) string {
	if n.Name != "%field" {
		return ""
	}
	name, _, _ := strings.Cut(strings.TrimSpace(n.Value), " ")
	return name
}

// findDir returns the first directive with the given name ("%sort"), or,
// for "%field", the declaration of field.
func findDir(d *arec.Document, name, field string) (arec.DirRef, bool) {
	for _, r := range d.Directives() {
		n := r.Block.Nodes[r.Index]
		if n.Name == name && (name != "%field" || fieldName(n) == field) {
			return r, true
		}
	}
	return arec.DirRef{}, false
}

// lastDir returns the last directive with one of the names.
func lastDir(d *arec.Document, names ...string) (arec.DirRef, bool) {
	var out arec.DirRef
	found := false
	for _, r := range d.Directives() {
		if slices.Contains(names, r.Block.Nodes[r.Index].Name) {
			out, found = r, true
		}
	}
	return out, found
}

// insertField adds a %field directive: after the declaration of after, else
// after the last %field, else in a new header block after the header.
func insertField(d *arec.Document, n arec.Node, after string) (arec.DirRef, error) {
	if after != "" {
		r, ok := findDir(d, "%field", after)
		if !ok {
			return arec.DirRef{}, userErr("--after %s: no field %s is declared%s", after, after, declaredList(d))
		}
		return d.InsertDirective(&r, n), nil
	}
	if r, ok := lastDir(d, "%field"); ok {
		return d.InsertDirective(&r, n), nil
	}
	if r, ok := lastDir(d, "%agentrec", "%type", "%key", "%sort"); ok {
		d.InsertHeaderBlock(r.Block)
	}
	return d.InsertDirective(nil, n), nil
}

// fieldHead splits the value of a %field line: name, type words, flags and
// anything else (kept as written).
type fieldHead struct {
	name     string
	typ      []string
	required bool
	unique   bool
	extra    []string
}

func parseHead(v string) fieldHead {
	parts := strings.Fields(v)
	h := fieldHead{}
	if len(parts) == 0 {
		return h
	}
	h.name = parts[0]
	for i, p := range parts[1:] {
		switch {
		case p == "required":
			h.required = true
		case p == "unique":
			h.unique = true
		case i == 0 || (i == 1 && parts[1] == "list"):
			h.typ = append(h.typ, p)
		default:
			h.extra = append(h.extra, p)
		}
	}
	return h
}

func (h fieldHead) String() string {
	out := append([]string{h.name}, h.typ...)
	if h.required {
		out = append(out, "required")
	}
	if h.unique {
		out = append(out, "unique")
	}
	return strings.Join(append(out, h.extra...), " ")
}

// recLabel identifies a record in messages: its key, or its line.
func recLabel(sc *schema.Schema, r *arec.Block) string {
	if sc.Key != "" {
		if v, ok := r.Get(sc.Key); ok {
			return sc.Key + " " + v
		}
	}
	return fmt.Sprintf("line %d", r.Line)
}

// present reports whether the field is declared or written in some record.
func present(t *target, name string) bool {
	if t.sc.Def(name) != nil {
		return true
	}
	for _, r := range t.recs {
		if _, ok := r.Field(name); ok {
			return true
		}
	}
	return false
}

// requireField refuses a field that does not exist (RN-8).
func requireField(t *target, name string) error {
	if name == "" {
		return userErr("name the field")
	}
	if present(t, name) {
		return nil
	}
	names := t.sc.FieldNames()
	if len(names) == 0 {
		return userErr("no field %s in %s (it has no fields yet)", name, t.label())
	}
	return userErr("no field %s in %s; fields: %s", name, t.label(), strings.Join(names, ", "))
}

// requireDeclared refuses a field without %field.
func requireDeclared(t *target, name, hint string) (*schema.FieldDef, error) {
	if err := requireField(t, name); err != nil {
		return nil, err
	}
	def := t.sc.Def(name)
	if def == nil {
		return nil, userErr("field %s is not declared; %s", name, hint)
	}
	return def, nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// cleanDoc prepares a documentation text: blanks at the end of each line
// and empty lines at the end are dropped (they would not read back).
func cleanDoc(s string) (string, error) {
	if strings.Contains(s, "\r") {
		return "", userErr("documentation cannot contain a carriage return (\\r)")
	}
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimLeft(l, " "), "\t") {
			return "", userErr("a documentation line cannot start with a tab")
		}
		lines[i] = strings.TrimRight(l, " \t")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n"), nil
}

// ---------- init ----------

func schemaInit(d *arec.Document, req SchemaRequest, env Env) (*result, error) {
	if len(d.Records()) > 0 || len(d.Directives()) > 1 {
		return nil, userErr("file already exists; change its schema with the other 'schema' operations")
	}
	name := req.TypeName
	if name == "" {
		name = defaultTypeName(env.Path)
	}
	if name != "" {
		n := arec.Node{Name: "%type", Value: name}
		if doc, err := cleanDoc(req.Doc); err != nil {
			return nil, err
		} else if doc != "" {
			n.Children = []arec.Node{{Name: "doc", Value: doc}}
		}
		d.InsertDirective(nil, n)
	}
	fields := req.Fields
	if req.Key != "" && !slices.ContainsFunc(fields, func(f FieldSpec) bool { return f.Name == req.Key }) {
		fields = append([]FieldSpec{{Name: req.Key, Type: "line"}}, fields...)
	}
	if req.Key != "" {
		d.InsertDirective(nil, arec.Node{Name: "%key", Value: req.Key})
	}
	sortFields := splitSort(req.Sort)
	for _, s := range sortFields {
		f := strings.TrimPrefix(s, "-")
		if !schema.IsMeta(f) && !slices.ContainsFunc(fields, func(x FieldSpec) bool { return x.Name == f }) {
			return nil, userErr("%%sort field %s is not one of the fields; declare it with --field (MCP: fields)", f)
		}
	}
	if len(sortFields) > 0 {
		d.InsertDirective(nil, arec.Node{Name: "%sort", Value: strings.Join(sortFields, " ")})
	}
	if len(fields) > 0 {
		d.InsertHeaderBlock(d.Directives()[0].Block)
		for _, f := range fields {
			if f.Name == "" || f.Type == "" {
				return nil, userErr("every field needs a name and a type (got %q %q)", f.Name, f.Type)
			}
			d.InsertDirective(nil, f.Node())
		}
	}
	res := &result{summary: fmt.Sprintf("created %s with %s", name, plural(len(fields), "field", "fields"))}
	for _, r := range d.Directives() {
		res.dir(r.Block.Nodes[r.Index])
	}
	return res, nil
}

func splitSort(in []string) []string {
	var out []string
	for _, s := range in {
		out = append(out, strings.Fields(s)...)
	}
	return out
}

// ---------- add-field ----------

func addField(d *arec.Document, req SchemaRequest, env Env) (*result, error) {
	t, _ := resolve(d, env)
	if req.Spec == nil {
		return nil, userErr("add-field needs the field: a name and a type")
	}
	spec := *req.Spec
	if spec.Name == "" {
		spec.Name = req.Field
	}
	if spec.Name == "" || spec.Type == "" {
		return nil, userErr("add-field needs a name and a type, e.g. add-field FILE status --type line")
	}
	if !arec.ValidFieldName(spec.Name) {
		return nil, userErr("invalid field name %q (use letters, digits and '_', starting with a letter)", spec.Name)
	}
	if t.sc.Def(spec.Name) != nil {
		return nil, userErr("field %s is already declared; change it with set-type or set-doc", spec.Name)
	}
	// RN-19: the first %field closes the schema, so the other fields of the
	// records are declared too, with the type inferred from their values, in
	// the order of the data (the new field in its place, or at the end)
	var all []FieldSpec
	var others []string
	if t.sc.Open {
		for _, fi := range t.sc.Inferred {
			if fi.Name == spec.Name {
				all = append(all, spec)
			} else {
				all = append(all, inferredSpec(fi))
				others = append(others, fi.Name)
			}
		}
		if !slices.ContainsFunc(all, func(f FieldSpec) bool { return f.Name == spec.Name }) {
			all = append(all, spec)
		}
		if len(others) > 0 && req.After != "" {
			return nil, userErr("--after: this file has no %%field yet; leave --after out (the fields of the records are declared in their order)")
		}
	}
	missing := 0
	for _, r := range t.recs {
		if _, ok := r.Field(spec.Name); !ok {
			missing++
		}
	}
	if spec.Required && spec.Derive == "" && req.Default == nil && missing > 0 {
		return nil, userErr("%s not have %s, which would be required; pass --default VALUE (MCP: default) to fill them", plural(missing, "record does", "records do"), spec.Name)
	}
	var ref arec.DirRef
	if len(others) > 0 {
		for _, f := range all {
			r, err := insertField(d, f.Node(), "")
			if err != nil {
				return nil, err
			}
			if f.Name == spec.Name {
				ref = r
			}
		}
	} else {
		r, err := insertField(d, spec.Node(), req.After)
		if err != nil {
			return nil, err
		}
		ref = r
	}
	filled := 0
	if req.Default != nil {
		t2, _ := resolve(d, env)
		if err := t2.checkWritable(spec.Name, false); err != nil {
			return nil, err
		}
		ch, err := t2.prepare(spec.Name, req.Default)
		if err != nil {
			return nil, err
		}
		for _, r := range t2.recs {
			if _, ok := r.Field(spec.Name); !ok && len(ch.vals) > 0 {
				r.Set(spec.Name, ch.vals, ch.list, t2.sc.Order())
				filled++
			}
		}
	}
	res := &result{summary: "added field " + spec.Name}
	if filled > 0 {
		res.summary += fmt.Sprintf(" (default written to %s)", plural(filled, "record", "records"))
	}
	if len(others) == 0 {
		res.dir(d.Directive(ref))
		return res, nil
	}
	res.summary += "; the file had no %field, so the other fields of the records were declared too, with the type of their values: " + strings.Join(others, ", ")
	for _, r := range d.Directives() {
		if n := r.Block.Nodes[r.Index]; n.Name == "%field" {
			res.dir(n)
		}
	}
	return res, nil
}

// inferredSpec declares a field seen in the data of a file without %field,
// with the type inferred from its values (RN-19).
func inferredSpec(fi *schema.FieldInfo) FieldSpec {
	kind := fi.Inferred
	if kind == "" || fi.List && kind == "text" {
		kind = "line"
	}
	if fi.List {
		kind = "list " + kind
	}
	return FieldSpec{Name: fi.Name, Type: kind}
}

// ---------- drop-field ----------

// rewriteSort applies fn to each field of %sort (the "-" is kept); fn
// returns "" to drop the field. An empty %sort is removed.
func rewriteSort(d *arec.Document, res *result, fn func(string) string) {
	r, ok := findDir(d, "%sort", "")
	if !ok {
		return
	}
	n := d.Directive(r)
	var out []string
	for _, p := range strings.Fields(n.Value) {
		desc := strings.HasPrefix(p, "-")
		f := fn(strings.TrimPrefix(p, "-"))
		switch {
		case f == "":
		case desc:
			out = append(out, "-"+f)
		default:
			out = append(out, f)
		}
	}
	v := strings.Join(out, " ")
	if v == strings.Join(strings.Fields(n.Value), " ") {
		return
	}
	if v == "" {
		res.removed(n)
		d.RemoveDirective(r)
		return
	}
	n.Value = v
	setDir(d, r, n)
	res.dir(n)
}

func dropField(d *arec.Document, req SchemaRequest, env Env) (*result, error) {
	t, _ := resolve(d, env)
	name := req.Field
	if err := requireField(t, name); err != nil {
		return nil, err
	}
	if name == t.sc.Key {
		return nil, userErr("%s is the %%key; change the key by hand before dropping it", name)
	}
	for _, f := range t.sc.Fields {
		if f.Derive != nil && f.Derive.Source == name {
			return nil, userErr("%s is the source of the derived field %s; drop %s first", name, f.Name, f.Name)
		}
	}
	res := &result{}
	if r, ok := findDir(d, "%field", name); ok {
		res.removed(r.Block.Nodes[r.Index])
		d.RemoveDirective(r)
	}
	rewriteSort(d, res, func(f string) string {
		if f == name {
			return ""
		}
		return f
	})
	n := 0
	for _, r := range t.recs {
		if _, ok := r.Field(name); ok {
			r.Set(name, nil, false, nil)
			n++
		}
	}
	res.summary = fmt.Sprintf("dropped field %s from the header and %s", name, plural(n, "record", "records"))
	return res, nil
}

// ---------- rename-field ----------

func renameField(d *arec.Document, req SchemaRequest, env Env) (*result, error) {
	t, _ := resolve(d, env)
	from, to := req.Field, req.To
	if err := requireField(t, from); err != nil {
		return nil, err
	}
	switch {
	case to == from:
		return nil, userErr("nothing to change: %s already has that name", from)
	case !arec.ValidFieldName(to):
		return nil, userErr("invalid field name %q (use letters, digits and '_', starting with a letter)", to)
	case present(t, to):
		return nil, userErr("field %s already exists in %s", to, t.label())
	}
	res := &result{}
	for _, r := range d.Directives() {
		n := d.Directive(r)
		changed := false
		switch n.Name {
		case "%field":
			if fieldName(n) == from {
				h := parseHead(n.Value)
				h.name = to
				n.Value, changed = h.String(), true
			}
			for i, c := range n.Children {
				if c.Name != "derive" {
					continue
				}
				src, rest, _ := strings.Cut(strings.TrimSpace(c.Value), " ")
				if src == from {
					n.Children[i].Value, changed = to+" "+rest, true
				}
			}
		case "%key":
			if strings.TrimSpace(n.Value) == from {
				n.Value, changed = to, true
			}
		}
		if changed {
			setDir(d, r, n)
			res.dir(n)
		}
	}
	rewriteSort(d, res, func(f string) string {
		if f == from {
			return to
		}
		return f
	})
	count := 0
	for _, r := range t.recs {
		if r.Rename(from, to) {
			count++
		}
	}
	res.summary = fmt.Sprintf("renamed %s to %s in the header and %s", from, to, plural(count, "record", "records"))
	return res, nil
}

// ---------- set-type ----------

func setType(d *arec.Document, req SchemaRequest, env Env) (*result, error) {
	t, _ := resolve(d, env)
	name := req.Field
	def, err := requireDeclared(t, name, "declare it with add-field")
	if err != nil {
		return nil, err
	}
	words := strings.Fields(req.Type)
	if len(words) == 0 {
		return nil, userErr("set-type needs the new type, e.g. set-type FILE %s int", name)
	}
	newList := words[0] == "list"
	kind := words[len(words)-1]
	r, _ := findDir(d, "%field", name)
	n := d.Directive(r)
	h := parseHead(n.Value)
	oldType := strings.Join(h.typ, " ")
	h.typ = words
	n.Value = h.String()
	// RN-27: properties that do not apply to the new type go away
	var removed []string
	var kept []arec.Node
	for _, c := range n.Children {
		fits := schema.PropAllowed(c.Name, kind)
		if c.Name == "role" { // expires needs a datetime, supersedes a ref
			fits = c.Value == schema.RoleExpires && kind == "datetime" && !newList ||
				c.Value == schema.RoleSupersedes && kind == "ref" ||
				c.Value != schema.RoleExpires && c.Value != schema.RoleSupersedes
		}
		if fits {
			kept = append(kept, c)
		} else if !slices.Contains(removed, c.Name) {
			removed = append(removed, c.Name)
		}
	}
	n.Children = kept
	// properties of the new type replace those with the same name
	if req.Spec != nil {
		props := req.Spec.typeProps()
		var names []string
		for _, p := range props {
			names = append(names, p.Name)
		}
		var out []arec.Node
		for _, c := range n.Children {
			if !slices.Contains(names, c.Name) {
				out = append(out, c)
			}
		}
		n.Children = append(out, props...)
	}
	orig := d.Directive(r)
	orig.Value = parseHead(orig.Value).String()
	if n.String() == orig.String() {
		return &result{summary: fmt.Sprintf("nothing to change: %s is already %s", name, oldType)}, nil
	}
	setDir(d, r, n)
	// RN-29: value <-> list
	rewritten := 0
	if def.Derive == nil && newList != def.List {
		order := t.sc.Order()
		var many []string
		for _, rec := range t.recs {
			f, ok := rec.Field(name)
			if !ok {
				continue
			}
			var vals []string // empty values and items are dropped: an empty list is no list
			for _, v := range f.Values() {
				if v != "" {
					vals = append(vals, v)
				}
			}
			switch {
			case len(vals) == 0:
				rec.Set(name, nil, false, order)
			case newList:
				rec.Set(name, vals, true, order)
			case len(vals) > 1:
				many = append(many, recLabel(t.sc, rec))
				continue
			default:
				rec.Set(name, vals, false, order)
			}
			rewritten++
		}
		if len(many) > 0 {
			return nil, userErr("nothing was written: %s more than one item of %s; leave one item in each (update) and run again: %s",
				plural(len(many), "record has", "records have"), name, limitList(many))
		}
	}
	res := &result{summary: fmt.Sprintf("changed the type of %s from %s to %s", name, oldType, strings.Join(words, " "))}
	if rewritten > 0 {
		res.summary += fmt.Sprintf(" (%s rewritten)", plural(rewritten, "record", "records"))
	}
	if len(removed) > 0 {
		res.lines = append(res.lines, "removed properties: "+strings.Join(removed, ", "))
	}
	res.dir(n)
	return res, nil
}

func limitList(items []string) string {
	if len(items) > 10 {
		return strings.Join(items[:10], ", ") + fmt.Sprintf(" and %d more", len(items)-10)
	}
	return strings.Join(items, ", ")
}

// ---------- set-doc ----------

// setChild sets (or, with an empty value, removes) a property; a new one
// goes first.
func setChild(children []arec.Node, name, value string) ([]arec.Node, bool) {
	for i, c := range children {
		if c.Name != name {
			continue
		}
		if value == "" {
			return append(children[:i:i], children[i+1:]...), true
		}
		if c.Value == value {
			return children, false
		}
		children[i].Value = value
		return children, true
	}
	if value == "" {
		return children, false
	}
	return append([]arec.Node{{Name: name, Value: value}}, children...), true
}

func setDoc(d *arec.Document, req SchemaRequest, env Env) (*result, error) {
	t, _ := resolve(d, env)
	if len(req.Docs) == 0 {
		return nil, userErr("set-doc needs TARGET=TEXT (a field, field.value of an enum, or %%type)")
	}
	var touched []string // directives changed, by identity, in order
	changedDirs := map[string]bool{}
	mark := func(id string) {
		if !changedDirs[id] {
			changedDirs[id] = true
			touched = append(touched, id)
		}
	}
	for _, ds := range req.Docs {
		text, err := cleanDoc(ds.Text)
		if err != nil {
			return nil, err
		}
		target := strings.TrimSpace(ds.Target)
		if target == "%type" {
			r, ok := findDir(d, "%type", "")
			if !ok { // RN-33
				if text == "" {
					continue
				}
				name := defaultTypeName(env.Path)
				if name == "" {
					name = t.sc.Name
				}
				first := d.Directives()[0]
				r = d.InsertDirective(&first, arec.Node{Name: "%type", Value: name})
			}
			n := d.Directive(r)
			var changed bool
			if n.Children, changed = setChild(n.Children, "doc", text); changed {
				setDir(d, r, n)
				mark("%type")
			}
			continue
		}
		field, value, isValue := strings.Cut(target, ".")
		def, err := requireDeclared(t, field, "declare it with add-field before documenting it")
		if err != nil {
			return nil, err
		}
		r, _ := findDir(d, "%field", field)
		n := d.Directive(r)
		changed := false
		if isValue {
			if def.Type.Kind != "enum" { // RN-34
				return nil, userErr("%s is a %s field; only enum values have their own documentation (field.value)", field, def.Type.Kind)
			}
			if !def.Type.Has(schema.NFC(value)) {
				return nil, userErr("%s has no value %q; values: %s", field, value, strings.Join(def.Type.EnumValues(), ", "))
			}
			for i, c := range n.Children {
				if c.Name != "values" {
					continue
				}
				for j, e := range c.Children {
					if schema.NFC(e.Name) == schema.NFC(value) && e.Value != text {
						n.Children[i].Children[j].Value, changed = text, true
					}
				}
			}
		} else {
			n.Children, changed = setChild(n.Children, "doc", text)
		}
		if changed {
			setDir(d, r, n)
			mark("%field " + field)
		}
	}
	if len(touched) == 0 {
		return &result{summary: "nothing to change: the documentation is already as given"}, nil
	}
	res := &result{summary: "documented " + strings.Join(touched, ", ")}
	for _, id := range touched {
		name, field, _ := strings.Cut(id, " ")
		if r, ok := findDir(d, name, field); ok {
			res.dir(d.Directive(r))
		}
	}
	return res, nil
}

// ---------- set-sort ----------

func setSort(d *arec.Document, req SchemaRequest, env Env) (*result, error) {
	t, _ := resolve(d, env)
	fields := splitSort(req.Sort)
	for _, p := range fields {
		f := strings.TrimPrefix(p, "-")
		if !arec.ValidFieldName(f) && !schema.IsMeta(f) {
			return nil, userErr("%q is not a field (use field or -field)", p)
		}
		if !t.sc.Known(f) { // RN-36
			return nil, userErr("unknown field %s; fields of %s: %s", f, t.label(), strings.Join(t.sc.FieldNames(), ", "))
		}
	}
	v := strings.Join(fields, " ")
	r, ok := findDir(d, "%sort", "")
	res := &result{}
	switch {
	case ok && v == "":
		res.summary = "removed %sort"
		res.removed(r.Block.Nodes[r.Index])
		d.RemoveDirective(r)
		return res, nil
	case !ok && v == "":
		return &result{summary: "nothing to change: there is no %sort"}, nil
	case ok && strings.Join(strings.Fields(r.Block.Nodes[r.Index].Value), " ") == v:
		return &result{summary: "nothing to change: %sort is already " + v}, nil
	}
	n := arec.Node{Name: "%sort", Value: v}
	if ok {
		n = d.Directive(r)
		n.Value = v
		setDir(d, r, n)
	} else {
		after, found := lastDir(d, "%agentrec", "%type", "%key")
		if found {
			d.InsertDirective(&after, n)
		} else {
			d.InsertDirective(nil, n)
		}
	}
	res.summary = "set %sort to " + v
	res.dir(n)
	return res, nil
}

// ---------- derive ----------

func deriveField(d *arec.Document, req SchemaRequest, env Env) (*result, error) {
	t, _ := resolve(d, env)
	name := req.Field
	if !arec.ValidFieldName(name) {
		return nil, userErr("invalid field name %q", name)
	}
	if req.Source == "" || req.Regex == "" {
		return nil, userErr("derive needs the source field and a regex, e.g. derive FILE video chave '^([^@]+)@'")
	}
	if _, err := regexp.Compile(req.Regex); err != nil {
		return nil, userErr("invalid regex /%s/: %v", req.Regex, err)
	}
	if name == t.sc.Key && name != "" {
		return nil, userErr("%s is the %%key; the key cannot be a derived field", name)
	}
	if src := t.sc.Def(req.Source); src == nil || req.Source == name { // RN-40
		return nil, userErr("derive source %s must be another declared field%s", req.Source, declaredList(d))
	}
	def := t.sc.Def(name)
	var r arec.DirRef
	if def == nil { // RN-39
		if req.Type == "" {
			return nil, userErr("field %s is not declared; pass its type with --type (MCP: type)", name)
		}
		ref, err := insertField(d, FieldSpec{Name: name, Type: req.Type}.Node(), "")
		if err != nil {
			return nil, err
		}
		r = ref
	} else {
		if def.Role != "" || def.Auto { // RN-40
			return nil, userErr("%s has role or auto, which a derived field cannot have", name)
		}
		r, _ = findDir(d, "%field", name)
	}
	n := d.Directive(r)
	h := parseHead(n.Value)
	h.required = false
	n.Value = h.String()
	n.Children, _ = setChild(n.Children, "derive", "")
	n.Children = append(n.Children, arec.Node{Name: "derive", Value: req.Source + " " + req.Regex})
	setDir(d, r, n)
	sc := schema.Compile(d, env.Path)
	nd := sc.Def(name)
	if nd == nil || nd.Derive == nil {
		var msgs []string
		for _, i := range sc.Issues {
			if i.Field == name && !i.Warning {
				msgs = append(msgs, i.Msg)
			}
		}
		if len(msgs) == 0 {
			msgs = []string{"the derived field was not accepted"}
		}
		return nil, userErr("nothing was written: %s", strings.Join(msgs, "; "))
	}
	// RN-38: the stored values must be the computed ones
	var diverge []string
	removed := 0
	for _, rec := range d.Records() {
		f, ok := rec.Field(name)
		if !ok {
			continue
		}
		stored := f.Values()
		computed := sc.Values(rec, name)
		same := len(stored) == len(computed)
		for i := 0; same && i < len(stored); i++ {
			same = query.Equal(sc, name, stored[i], computed[i])
		}
		if !same {
			c := "nothing"
			if len(computed) > 0 {
				c = fmt.Sprintf("%q", strings.Join(computed, ", "))
			}
			diverge = append(diverge, fmt.Sprintf("%s: stored %q, computed %s", recLabel(sc, rec), strings.Join(stored, ", "), c))
			continue
		}
		rec.Set(name, nil, false, nil)
		removed++
	}
	if len(diverge) > 0 {
		return nil, userErr("nothing was written: %s a stored %s different from the computed value (fix them with update and run again):\n  %s",
			plural(len(diverge), "record has", "records have"), name, strings.Join(limitLines(diverge), "\n  "))
	}
	res := &result{summary: fmt.Sprintf("%s is now derived from %s (removed from %s)", name, req.Source, plural(removed, "record", "records"))}
	res.dir(n)
	return res, nil
}

func limitLines(items []string) []string {
	if len(items) > 20 {
		return append(items[:20:20], fmt.Sprintf("... and %d more", len(items)-20))
	}
	return items
}
