// Package ops implements the agentrec operations shared by the CLI and the
// MCP server: describe, query, count, aggregate, insert, update, upsert,
// delete and validate. Operations work on an in-memory document; package
// store handles files.
package ops

import (
	"crypto/rand"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/darley-raffael/agentrec/internal/agent"
	"github.com/darley-raffael/agentrec/internal/arec"
	"github.com/darley-raffael/agentrec/internal/query"
	"github.com/darley-raffael/agentrec/internal/render"
	"github.com/darley-raffael/agentrec/internal/schema"
)

// Exit/error codes (plan: CLI exit codes).
const (
	CodeUser     = 1 // usage or validation error
	CodeConflict = 2 // file changed or locked; the caller may retry
	CodeInternal = 3
)

// Error is an operation error with a code.
type Error struct {
	Code int
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

func userErr(format string, a ...any) error {
	return &Error{Code: CodeUser, Msg: fmt.Sprintf(format, a...)}
}

// DefaultLimit is the number of records returned by query when no limit is
// given.
const DefaultLimit = 100

// Env carries the clock, the actor and the file context.
type Env struct {
	Now   func() time.Time
	Actor string
	// Path is the file being processed: the type name defaults to its base
	// name, and references (record:, file:) are relative to its directory.
	// Load reads another file (nil: references to other files are not
	// checked nor expanded).
	Path string
	Load func(path string) (*arec.Document, error)
}

func (e Env) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

// Request holds the parameters of every operation.
type Request struct {
	Where             []query.Cond
	Fields            []string
	Sort              string
	Limit             int
	IncludeExpired    bool
	IncludeSuperseded bool
	Format            string // recview (default), rec, json, table, md
	Record            map[string]any
	Set               map[string]any
	Append            map[string]any
	Expand            []string // query: reference fields whose records are included
	Nearest           string   // query: "Field=value", keep the closest record (per group)
	Expect            *int     // update/delete: number of records that must be affected
	Width             int      // format table: max cell width in characters (0 = no limit)
	Per               []string // query: group fields for Nearest
	GroupBy           []string // aggregate
	Metrics           []string // aggregate: "count", "sum:F", "avg:F", "min:F", "max:F"
}

// target is the document with its compiled schema.
type target struct {
	d    *arec.Document
	recs []*arec.Block
	sc   *schema.Schema
}

func resolve(d *arec.Document, env Env) (*target, error) {
	return &target{d: d, recs: d.Records(), sc: schema.Compile(d, env.Path)}, nil
}

func (t *target) label() string {
	if t.sc.Name == "" {
		return "this file"
	}
	return t.sc.Name
}

// hiddenHint explains when matching records exist but are hidden because they
// are expired or superseded.
func (t *target) hiddenHint(req Request, env Env, shown int) string {
	if req.IncludeExpired && req.IncludeSuperseded {
		return ""
	}
	all := req
	all.IncludeExpired, all.IncludeSuperseded = true, true
	recs, err := t.selectRecords(all, env)
	if err != nil || len(recs) == shown {
		return ""
	}
	return fmt.Sprintf(" (%d more matching records are expired or superseded; include them to change them)", len(recs)-shown)
}

func (t *target) selectRecords(req Request, env Env) ([]*arec.Block, error) {
	f, err := query.Compile(t.sc, req.Where)
	if err != nil {
		return nil, userErr("%s", err)
	}
	var out []*arec.Block
	for _, r := range agent.Active(t.sc, t.recs, env.now(), req.IncludeExpired, req.IncludeSuperseded) {
		if f.Match(r) {
			out = append(out, r)
		}
	}
	return out, nil
}

// Query runs a query and renders the result.
func Query(d *arec.Document, req Request, env Env) (string, error) {
	t, err := resolve(d, env)
	if err != nil {
		return "", err
	}
	recs, err := t.selectRecords(req, env)
	if err != nil {
		return "", err
	}
	for _, f := range req.Fields {
		if !t.sc.Known(f) {
			return "", userErr("unknown field %q in fields; fields: %s", f, strings.Join(t.sc.FieldNames(), ", "))
		}
	}
	if recs, err = t.nearest(recs, req); err != nil {
		return "", err
	}
	keys := query.ParseSort(req.Sort)
	if len(keys) == 0 {
		for _, k := range t.sc.Sort { // only known fields (schema drops the others)
			keys = append(keys, query.SortKey{Field: k.Field, Desc: k.Desc})
		}
	}
	for _, k := range keys {
		if !t.sc.Known(k.Field) {
			return "", userErr("unknown sort field %q; fields: %s", k.Field, strings.Join(t.sc.FieldNames(), ", "))
		}
	}
	query.Sort(t.sc, recs, keys)
	total := len(recs)
	limit := req.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	if len(recs) > limit {
		recs = recs[:limit]
	}
	tbl := render.Table{Type: t.sc.Name, Total: total, Records: recs, Fields: req.Fields,
		IsList: t.sc.IsList, Values: t.sc.Values}
	if len(req.Expand) > 0 {
		if err := t.expand(&tbl, req.Expand, env); err != nil {
			return "", err
		}
	}
	if err := checkWidth(req); err != nil {
		return "", err
	}
	switch req.Format {
	case "", "recview":
		return render.Recview(tbl), nil
	case "rec":
		return render.Rec(tbl), nil
	case "json":
		return render.JSON(tbl), nil
	case "table":
		return tbl.Text(req.Width), nil
	case "md":
		return tbl.Markdown(), nil
	}
	return "", userErr("unknown format %q; use recview, rec, json, table or md", req.Format)
}

// Count returns the number of matching records.
func Count(d *arec.Document, req Request, env Env) (string, error) {
	t, err := resolve(d, env)
	if err != nil {
		return "", err
	}
	recs, err := t.selectRecords(req, env)
	if err != nil {
		return "", err
	}
	return strconv.Itoa(len(recs)), nil
}

// ---------- writes ----------

// checkNoNewErrors enforces all-or-nothing writes: the edited copy is
// rejected if it has any validation error that the original did not have.
// Errors that already existed in untouched records (e.g. hand edits) do not
// block the write. The original is only validated when the copy has errors,
// so the common case costs a single validation.
func checkNoNewErrors(orig, edited *arec.Document, env Env) error {
	return checkNoNewErrorsBy(orig, edited, env, nil)
}

// checkNoNewErrorsBy is checkNoNewErrors with another identity for issues:
// ident(issue, before) (nil: Issue.Identity).
func checkNoNewErrorsBy(orig, edited *arec.Document, env Env, ident func(schema.Issue, bool) string) error {
	errs := schema.ValidateWith(edited, env.Path, env.resolver(edited)).Errors()
	if len(errs) == 0 {
		return nil
	}
	if ident == nil {
		ident = func(i schema.Issue, _ bool) string { return i.Identity() }
	}
	before := map[string]bool{}
	for _, i := range schema.ValidateWith(orig, env.Path, env.resolver(orig)).Errors() {
		before[ident(i, true)] = true
	}
	var msgs []string
	for _, i := range errs {
		if !before[ident(i, false)] {
			i.Line = 0 // lines of the edited version are meaningless to the caller
			msgs = append(msgs, i.String())
		}
	}
	if len(msgs) == 0 {
		return nil
	}
	if len(msgs) > 10 {
		msgs = append(msgs[:10], fmt.Sprintf("... and %d more", len(msgs)-10))
	}
	return userErr("nothing was written: %s", strings.Join(msgs, "; "))
}

func requireActor(env Env) error {
	a := strings.TrimSpace(env.Actor)
	switch {
	case a == "":
		return userErr("actor is required for writes: pass --actor, set AGENTREC_ACTOR, or use an MCP client that sends its name")
	case strings.ContainsAny(a, " \t\n"):
		return userErr("actor %q cannot contain spaces (e.g. agent:name)", a)
	}
	return nil
}

// input is the value sent for a field: its values, whether it came as an
// array (a list, for a field not declared) and whether list values with
// commas are split into items (RN-22: text from -s and plain strings are; a
// JSON array is not, so an item can hold a comma).
type input struct {
	vals  []string
	array bool
	split bool
}

// values flattens a JSON-ish value into field values. A list may hold only
// scalars: the format has no nested lists or lists of objects.
func values(field string, v any) (input, error) {
	switch x := v.(type) {
	case nil:
		return input{}, nil
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			switch e.(type) {
			case []any, map[string]any:
				return input{}, userErr("field %s: list items must be text, numbers or booleans; there are no nested lists or lists of objects (use another file and a ref field)", field)
			}
			out = append(out, query.ValueString(e))
		}
		return input{vals: out, array: true}, nil
	case []string: // repeated -s on the command line
		return input{vals: x, array: true, split: true}, nil
	}
	return input{vals: []string{query.ValueString(v)}, split: true}, nil
}

// flatten expands nested objects into Parent_child fields.
func flatten(m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		if sub, ok := v.(map[string]any); ok {
			for k2, v2 := range flatten(sub) {
				out[k+"_"+k2] = v2
			}
			continue
		}
		out[k] = v
	}
	return out
}

// convert normalizes and checks one value (or list item) against the field
// type.
func (t *target) convert(field, v string, item bool) (string, error) {
	v = strings.TrimRight(v, "\n")
	check := arec.CheckValue
	if item {
		check = arec.CheckItem
	}
	if err := check(v); err != nil {
		return "", userErr("field %s: %s", field, err)
	}
	ty := t.sc.TypeOf(field)
	if ty == nil {
		return v, nil
	}
	switch ty.Kind {
	case "int":
		if n, ok := schema.ParseInt(v); ok {
			v = strconv.FormatInt(n, 10)
		} else if f, okf := schema.ParseDecimal(v); okf && f == float64(int64(f)) {
			v = strconv.FormatInt(int64(f), 10)
		}
	case "decimal":
		if !item { // formato-proprio RN-19: 72,6 is written 72.6
			v = schema.CommaDecimal(v)
		}
	case "bool":
		switch v {
		case "1":
			v = "true"
		case "0":
			v = "false"
		}
	case "enum":
		v = schema.NFC(v)
	}
	if msg := ty.Check(v); msg != "" {
		return "", userErr("field %s: %s", field, msg)
	}
	return v, nil
}

func (t *target) checkWritable(field string, forUpdate bool) error {
	if strings.HasPrefix(field, "@") {
		return userErr("field %s is provenance, set automatically; it cannot be written", field)
	}
	if !arec.ValidFieldName(field) {
		return userErr("invalid field name %q: use letters, digits and '_', starting with a letter", field)
	}
	def := t.sc.Def(field)
	if def != nil && def.Derive != nil {
		return userErr("field %s is derived from %s and cannot be written; write %s instead", field, def.Derive.Source, def.Derive.Source)
	}
	if forUpdate && field == t.sc.Key && t.sc.Key != "" {
		return nil
	}
	if def == nil && !t.sc.Open {
		return userErr("unknown field %q; fields of %s: %s (declare a new field with '%%field %s TYPE' first)",
			field, t.label(), strings.Join(t.sc.FieldNames(), ", "), field)
	}
	return nil
}

// isList tells whether a written field is a list: declared as list, already
// a list in the data of a file without %field, or sent as an array to a
// field that is not declared.
func (t *target) isList(field string, in input) bool {
	if def := t.sc.Def(field); def != nil {
		return def.List
	}
	return t.sc.IsList(field) || in.array
}

// prepare checks and converts the values sent for a field. A list value with
// commas is split into items (RN-22); empty items are dropped. nil (remove
// the field) stays nil.
func (t *target) prepare(field string, raw any) (change, error) {
	in, err := values(field, raw)
	if err != nil {
		return change{}, err
	}
	c := change{field: field, list: t.isList(field, in)}
	if in.vals == nil {
		return c, nil
	}
	if !c.list {
		if len(in.vals) != 1 {
			return change{}, userErr("field %s takes one value, got %d; declare it as a list ('%%field %s list TYPE') to keep several", field, len(in.vals), field)
		}
		v, err := t.convert(field, in.vals[0], false)
		if err != nil {
			return change{}, err
		}
		c.vals = []string{v}
		return c, nil
	}
	c.vals = []string{}
	for _, raw := range in.vals {
		parts := []string{raw}
		if in.split {
			parts = strings.Split(raw, ",")
		}
		for _, p := range parts {
			if p = strings.TrimSpace(p); p == "" {
				continue
			}
			v, err := t.convert(field, p, true)
			if err != nil {
				return change{}, err
			}
			c.vals = append(c.vals, v)
		}
	}
	return c, nil
}

// orderedKeys returns map keys in schema order, then alphabetically.
func (t *target) orderedKeys(m map[string]any) []string {
	rank := map[string]int{}
	if t.sc.Key != "" {
		rank[t.sc.Key] = -1
	}
	for i, n := range t.sc.Order() {
		if _, ok := rank[n]; !ok {
			rank[n] = i
		}
	}
	for i, f := range t.sc.Inferred {
		if _, ok := rank[f.Name]; !ok {
			rank[f.Name] = len(t.sc.Fields) + i
		}
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		ri, oki := rank[keys[i]]
		rj, okj := rank[keys[j]]
		switch {
		case oki && okj:
			return ri < rj
		case oki != okj:
			return oki
		}
		return keys[i] < keys[j]
	})
	return keys
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func (t *target) autoValue(f *schema.FieldDef, now time.Time) string {
	switch f.Type.Kind {
	case "uuid":
		return newUUID()
	case "date":
		return now.Format("2006-01-02")
	case "datetime":
		return now.Format(agent.TimeFormat)
	}
	var max int64
	for _, r := range t.recs {
		for _, v := range r.GetAll(f.Name) {
			if n, ok := schema.ParseInt(v); ok && n > max {
				max = n
			}
		}
	}
	return strconv.FormatInt(max+1, 10)
}

func insert(d *arec.Document, req Request, env Env) (string, error) {
	if err := requireActor(env); err != nil {
		return "", err
	}
	if len(req.Record) == 0 {
		return "", userErr("record is empty: pass the fields of the new record")
	}
	t, err := resolve(d, env)
	if err != nil {
		return "", err
	}
	fields := flatten(req.Record)
	now := env.now()
	r := arec.NewRecord(nil)
	order := t.sc.Order()
	for _, k := range t.orderedKeys(fields) {
		if err := t.checkWritable(k, false); err != nil {
			return "", err
		}
		c, err := t.prepare(k, fields[k])
		if err != nil {
			return "", err
		}
		if len(c.vals) > 0 {
			r.Set(k, c.vals, c.list, order)
		}
	}
	for _, f := range t.sc.Fields {
		if _, given := fields[f.Name]; f.Auto && !given {
			r.Set(f.Name, []string{t.autoValue(f, now)}, f.List, order)
		}
	}
	if t.sc.Key != "" {
		if _, ok := r.Get(t.sc.Key); !ok {
			return "", userErr("key field %s is required", t.sc.Key)
		}
	}
	agent.Stamp(r, env.Actor, now, true)
	var after *arec.Block
	if n := len(t.recs); n > 0 {
		after = t.recs[n-1]
	}
	d.InsertAfter(after, r)
	return "inserted " + describeRecord(t.sc, r), nil
}

func describeRecord(sc *schema.Schema, r *arec.Block) string {
	if sc.Key != "" {
		if v, ok := r.Get(sc.Key); ok {
			return v
		}
	}
	return "1 record"
}

func summary(verb string, sc *schema.Schema, recs []*arec.Block) string {
	n := len(recs)
	word := "records"
	if n == 1 {
		word = "record"
	}
	s := fmt.Sprintf("%d %s %s", n, word, verb)
	if sc.Key == "" || n == 0 {
		return s
	}
	var ids []string
	for i, r := range recs {
		if i == 20 {
			ids = append(ids, fmt.Sprintf("... (+%d)", n-20))
			break
		}
		v, _ := r.Get(sc.Key)
		ids = append(ids, v)
	}
	return s + ": " + strings.Join(ids, ", ")
}

// change is a converted set or append for one field.
type change struct {
	field string
	vals  []string // nil: remove the field
	list  bool
}

// prepareChanges checks and converts set/append values (shared by update and
// upsert). A nil set value means "remove the field".
func (t *target) prepareChanges(set, app map[string]any) (sets, apps []change, err error) {
	for _, k := range t.orderedKeys(set) {
		if def := t.sc.Def(k); def != nil && def.Derive != nil && set[k] == nil {
			sets = append(sets, change{field: k}) // removing a derived field stored by hand is allowed
			continue
		}
		if err := t.checkWritable(k, true); err != nil {
			return nil, nil, err
		}
		c, err := t.prepare(k, set[k])
		if err != nil {
			return nil, nil, err
		}
		sets = append(sets, c)
	}
	for _, k := range t.orderedKeys(app) {
		if err := t.checkWritable(k, true); err != nil {
			return nil, nil, err
		}
		if def := t.sc.Def(k); def != nil && !def.List {
			return nil, nil, userErr("append needs a list field; %s is not a list (use set)", k)
		}
		v := app[k]
		if s, ok := v.(string); ok {
			v = []string{s} // append makes a list, also of a field not declared yet
		}
		c, err := t.prepare(k, v)
		if err != nil {
			return nil, nil, err
		}
		if len(c.vals) == 0 {
			return nil, nil, userErr("append to %s needs at least one value", k)
		}
		apps = append(apps, c)
	}
	return sets, apps, nil
}

// applyChanges applies prepared changes to one record and stamps it. Writes
// run on a copy of the document, so an error leaves the file untouched.
func (t *target) applyChanges(r *arec.Block, sets, apps []change, actor string, now time.Time) {
	order := t.sc.Order()
	for _, c := range sets {
		r.Set(c.field, c.vals, c.list, order)
	}
	for _, c := range apps {
		r.Append(c.field, c.vals, order)
	}
	t.normalize(r)
	agent.Stamp(r, actor, now, false)
}

// normalize puts the declared lists of a record being written in their
// canonical form (RN-21): a list written by hand on one line becomes a
// block, and empty items are dropped.
func (t *target) normalize(r *arec.Block) {
	order := t.sc.Order()
	for _, f := range r.Fields() {
		def := t.sc.Def(f.Name)
		if def == nil || !def.List {
			continue
		}
		var items []string
		for _, v := range f.Values() {
			if v != "" {
				items = append(items, v)
			}
		}
		if !f.List || len(items) != len(f.Values()) {
			r.Set(f.Name, items, true, order)
		}
	}
}

func update(d *arec.Document, req Request, env Env) (string, error) {
	if err := requireActor(env); err != nil {
		return "", err
	}
	if len(req.Where) == 0 {
		return "", userErr("update needs at least one condition in where (no update of all records without an explicit filter)")
	}
	if len(req.Set) == 0 && len(req.Append) == 0 {
		return "", userErr("update needs set or append")
	}
	set, app := flatten(req.Set), flatten(req.Append)
	for k := range set {
		if _, both := app[k]; both {
			return "", userErr("use set OR append for field %s, not both; append already creates the field when it is missing", k)
		}
	}
	t, err := resolve(d, env)
	if err != nil {
		return "", err
	}
	sets, apps, err := t.prepareChanges(set, app)
	if err != nil {
		return "", err
	}
	recs, err := t.selectRecords(req, env)
	if err != nil {
		return "", err
	}
	hint := t.hiddenHint(req, env, len(recs))
	if err := checkExpect(req, len(recs), hint); err != nil {
		return "", err
	}
	now := env.now()
	for _, r := range recs {
		t.applyChanges(r, sets, apps, env.Actor, now)
	}
	return summary("updated", t.sc, recs) + hint, nil
}

// upsert creates the record with the given key, or changes only the given
// fields of the existing one.
func upsert(d *arec.Document, req Request, env Env) (string, error) {
	if err := requireActor(env); err != nil {
		return "", err
	}
	if len(req.Record) == 0 {
		return "", userErr("record is empty: pass the key and the fields to write")
	}
	t, err := resolve(d, env)
	if err != nil {
		return "", err
	}
	if t.sc.Key == "" {
		return "", userErr("upsert finds the record by its key, but %s has no %%key; use insert/update, or declare %%key", t.label())
	}
	fields := flatten(req.Record)
	kc, err := t.prepare(t.sc.Key, fields[t.sc.Key])
	if err == nil && len(kc.vals) != 1 {
		err = userErr("upsert needs exactly one value for the key field %s in the record", t.sc.Key)
	}
	if err != nil {
		return "", err
	}
	key := kc.vals[0]
	var found *arec.Block
	for _, r := range t.recs { // hidden records too
		if v, ok := r.Get(t.sc.Key); ok && t.sc.KeyNorm(v) == t.sc.KeyNorm(key) {
			found = r
			break
		}
	}
	if found == nil {
		create := map[string]any{}
		for k, v := range fields {
			if v != nil {
				create[k] = v
			}
		}
		create[t.sc.Key] = key
		return insert(d, Request{Record: create}, env)
	}
	set := map[string]any{}
	for k, v := range fields {
		if k != t.sc.Key {
			set[k] = v
		}
	}
	if len(set) == 0 {
		return "", userErr("nothing to change: %s %s exists and only the key was sent", t.label(), key)
	}
	sets, _, err := t.prepareChanges(set, nil)
	if err != nil {
		return "", err
	}
	now := env.now()
	hidden := !slices.Contains(agent.Active(t.sc, t.recs, now, false, false), found)
	t.applyChanges(found, sets, nil, env.Actor, now)
	out := "updated " + key
	if hidden {
		out += " (it was expired or superseded and stays hidden)"
	}
	return out, nil
}

func deleteRecords(d *arec.Document, req Request, env Env) (string, error) {
	if len(req.Where) == 0 {
		return "", userErr("delete needs at least one condition in where (no deletion of all records without an explicit filter)")
	}
	t, err := resolve(d, env)
	if err != nil {
		return "", err
	}
	recs, err := t.selectRecords(req, env)
	if err != nil {
		return "", err
	}
	hint := t.hiddenHint(req, env, len(recs))
	if err := checkExpect(req, len(recs), hint); err != nil {
		return "", err
	}
	for _, r := range recs {
		d.Remove(r)
	}
	return summary("deleted", t.sc, recs) + hint, nil
}

// checkWidth validates the cell width of --format table: 0 (no limit) or at
// least 3, so that a cut cell keeps something before the "…".
func checkWidth(req Request) error {
	if req.Width != 0 && req.Width < 3 {
		return userErr("width must be 0 (no limit) or at least 3")
	}
	return nil
}

// checkExpect enforces the expected number of affected records: a different
// count is a conflict and nothing is written.
func checkExpect(req Request, n int, hint string) error {
	if req.Expect == nil {
		return nil
	}
	if *req.Expect < 0 {
		return userErr("expect must be 0 or more")
	}
	if n != *req.Expect {
		return &Error{Code: CodeConflict, Msg: fmt.Sprintf("expected %d record(s) to change, %d matched; nothing was written%s", *req.Expect, n, hint)}
	}
	return nil
}

// Validate checks the whole document. ok is false when there are errors
// (warnings alone keep ok true).
func Validate(d *arec.Document, env Env) (report string, ok bool) {
	report, nerr, _ := ValidateCount(d, env)
	return report, nerr == 0
}

// ValidateCount is Validate with the number of errors and warnings, for
// callers that decide on warnings too (validate --max-warnings).
func ValidateCount(d *arec.Document, env Env) (report string, nerr, nwarn int) {
	res := schema.ValidateWith(d, env.Path, env.resolver(d))
	var lines []string
	for _, i := range res.Issues {
		if i.Warning {
			nwarn++
		} else {
			nerr++
		}
		lines = append(lines, i.String())
	}
	name := res.Schema.Name
	if name == "" {
		name = "the file"
	}
	report = fmt.Sprintf("%d records in %s: %d errors, %d warnings\n", len(d.Records()), name, nerr, nwarn)
	if len(lines) > 0 {
		report += strings.Join(lines, "\n") + "\n"
	}
	return report, nerr, nwarn
}

// atomically applies a write to a copy of the document and keeps it only if
// the operation succeeds (all or nothing).
func atomically(d *arec.Document, fn func(*arec.Document, Request, Env) (string, error), req Request, env Env) (string, error) {
	c := d.Clone()
	out, err := fn(c, req, env)
	if err != nil {
		return "", err
	}
	if err := commit(d, c, env); err != nil {
		return "", err
	}
	return out, nil
}

// commit replaces d with its edited copy c, unless c rewrites a record with
// syntax errors or has validation errors that d did not have.
func commit(d, c *arec.Document, env Env) error { return commitBy(d, c, env, nil) }

func commitBy(d, c *arec.Document, env Env, ident func(schema.Issue, bool) string) error {
	for _, b := range c.Records() {
		if b.Dirty && b.Broken { // rewriting it would drop the lines that did not parse
			return userErr("nothing was written: the record at line %d has syntax errors (see validate); fix it by hand first", b.Line)
		}
	}
	if err := checkNoNewErrorsBy(d, c, env, ident); err != nil {
		return err
	}
	*d = *c
	return nil
}

// Insert creates a record.
func Insert(d *arec.Document, req Request, env Env) (string, error) {
	return atomically(d, insert, req, env)
}

// Update changes matching records.
func Update(d *arec.Document, req Request, env Env) (string, error) {
	return atomically(d, update, req, env)
}

// Upsert inserts a record or changes the one with the same key.
func Upsert(d *arec.Document, req Request, env Env) (string, error) {
	return atomically(d, upsert, req, env)
}

// Delete removes matching records.
func Delete(d *arec.Document, req Request, env Env) (string, error) {
	return atomically(d, deleteRecords, req, env)
}
