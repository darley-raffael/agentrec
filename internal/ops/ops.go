// Package ops implements the agentrec operations shared by the CLI and the
// MCP server: describe, query, count, insert, update, delete and validate.
// Operations work on an in-memory document; package store handles files.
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
	"github.com/darley-raffael/agentrec/internal/query"
	"github.com/darley-raffael/agentrec/internal/rec"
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

// Env carries the clock and the actor.
type Env struct {
	Now   func() time.Time
	Actor string
	// Path is the file being processed; references in %agentrec_ref are
	// relative to its directory. Load reads another file (nil: references to
	// other files are not checked nor expanded).
	Path string
	Load func(path string) (*rec.Document, error)
}

func (e Env) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

// Request holds the parameters of every operation.
type Request struct {
	Type              string
	Where             []query.Cond
	Fields            []string
	Sort              string
	Limit             int
	IncludeExpired    bool
	IncludeSuperseded bool
	Format            string // recview (default), rec, json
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

type target struct {
	set *rec.RecordSet
	sc  *schema.Schema
}

func typeNames(sets []*rec.RecordSet) string {
	var names []string
	for _, s := range sets {
		if s.Name == "" {
			names = append(names, UntypedName)
		} else {
			names = append(names, s.Name)
		}
	}
	return strings.Join(names, ", ")
}

// resolve picks the record set for the request (RN-20).
// UntypedName addresses records that come before any %rec descriptor.
const UntypedName = "(untyped records)"

func resolve(d *rec.Document, typ string) (*target, error) {
	sets := d.Sets()
	if typ == UntypedName {
		for _, s := range sets {
			if s.Name == "" {
				return &target{s, schema.Compile(s)}, nil
			}
		}
	}
	if typ != "" {
		for _, s := range sets {
			if s.Name == typ {
				return &target{s, schema.Compile(s)}, nil
			}
		}
		if len(sets) == 0 {
			return nil, userErr("type %q does not exist: the file has no records", typ)
		}
		return nil, userErr("type %q does not exist; types: %s", typ, typeNames(sets))
	}
	switch len(sets) {
	case 0:
		return nil, userErr("the file has no records")
	case 1:
		return &target{sets[0], schema.Compile(sets[0])}, nil
	}
	return nil, userErr("the file has several types; pass type (one of: %s)", typeNames(sets))
}

// hiddenHint explains when matching records exist but are hidden because they
// are expired or superseded (RN-21).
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

func (t *target) selectRecords(req Request, env Env) ([]*rec.Block, error) {
	f, err := query.Compile(t.sc, req.Where)
	if err != nil {
		return nil, userErr("%s", err)
	}
	var out []*rec.Block
	for _, r := range agent.Active(t.sc, t.set.Records, env.now(), req.IncludeExpired, req.IncludeSuperseded) {
		if f.Match(r) {
			out = append(out, r)
		}
	}
	return out, nil
}

// Query runs a query and renders the result (RN-13, RN-14).
func Query(d *rec.Document, req Request, env Env) (string, error) {
	t, err := resolve(d, req.Type)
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
		for _, f := range t.sc.Sort { // only known fields (schema drops the others)
			keys = append(keys, query.SortKey{Field: f})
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
	tbl := render.Table{Type: t.set.Name, Total: total, Records: recs, Fields: req.Fields,
		IsList: t.sc.IsList, Values: t.sc.Values, Nested: t.sc.Nested}
	if len(req.Expand) > 0 {
		if err := t.expand(d, &tbl, req.Expand, env); err != nil {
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

// Count returns the number of matching records (RN-15).
func Count(d *rec.Document, req Request, env Env) (string, error) {
	t, err := resolve(d, req.Type)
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

func errorIdents(d *rec.Document, env Env) map[string]bool {
	out := map[string]bool{}
	for _, i := range schema.ValidateWith(d, env.resolver(d)).Errors() {
		out[i.Identity()] = true
	}
	return out
}

// checkNoNewErrors enforces all-or-nothing writes (RN-7): the edited copy
// is rejected if it has any validation error that the original did not have.
// Errors that already existed in untouched records (e.g. hand edits) do not
// block the write. The original is only validated when the copy has errors,
// so the common case costs a single validation.
func checkNoNewErrors(orig, edited *rec.Document, env Env) error {
	errs := schema.ValidateWith(edited, env.resolver(edited)).Errors()
	if len(errs) == 0 {
		return nil
	}
	before := errorIdents(orig, env)
	var msgs []string
	for _, i := range errs {
		if !before[i.Identity()] {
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
	if strings.TrimSpace(env.Actor) == "" {
		return userErr("actor is required for writes: pass --actor, set AGENTREC_ACTOR, or use an MCP client that sends its name")
	}
	return nil
}

// values flattens a JSON-ish value into recfile values. A list may hold
// only scalars: recfiles have no nested lists or lists of objects.
func values(field string, v any) ([]string, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			switch e.(type) {
			case []any, map[string]any:
				return nil, userErr("field %s: list items must be text, numbers or booleans; recfiles have no nested lists or lists of objects (use a separate record type and a rec reference)", field)
			}
			out = append(out, query.ValueString(e))
		}
		return out, nil
	case []string:
		return x, nil
	}
	return []string{query.ValueString(v)}, nil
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

// convert normalizes and checks a value against the field type (RN-16).
func convert(sc *schema.Schema, field, v string) (string, error) {
	if err := rec.CheckValue(v); err != nil {
		return "", userErr("field %s: %s", field, err)
	}
	t := sc.Types[field]
	if t == nil {
		if field == sc.Agent.Expires {
			if _, zone, ok := schema.ParseDate(v); !ok || !zone {
				return "", userErr("field %s: expiration must be a date and time with time zone, e.g. 2026-12-31T23:59:00-03:00", field)
			}
		}
		return v, nil
	}
	switch t.Kind {
	case "int", "range":
		if n, ok := schema.ParseInt(v); ok && !strings.HasPrefix(strings.ToLower(strings.TrimLeft(v, "+-")), "0x") {
			v = strconv.FormatInt(n, 10)
		} else if f, okf := schema.ParseReal(v); okf && f == float64(int64(f)) {
			v = strconv.FormatInt(int64(f), 10)
		}
	case "bool":
		if b, ok := schema.ParseBool(v); ok && (v == "1" || v == "0") {
			v = strconv.FormatBool(b)
		}
	case "date":
		if _, _, ok := schema.ParseDate(v); !ok {
			return "", userErr("field %s: %q is not a date; use ISO 8601, e.g. 2026-12-31 or 2026-12-31T23:59:00-03:00", field, v)
		}
	}
	if msg, warn := t.Check(v); msg != "" && !warn {
		return "", userErr("field %s: %s", field, msg)
	}
	return v, nil
}

func (t *target) checkWritable(field string, forUpdate bool) error {
	if !rec.ValidFieldName(field) || strings.HasPrefix(field, "%") {
		return userErr("invalid field name %q: use letters, digits and '_', starting with a letter", field)
	}
	if d, ok := t.sc.Derived[field]; ok {
		return userErr("field %s is derived from %s (%%agentrec_derive) and cannot be written; write %s instead", field, d.Source, d.Source)
	}
	if t.sc.Agent.Provenance()[field] {
		return userErr("field %s is set automatically (provenance) and cannot be written", field)
	}
	if forUpdate && field == t.sc.Key && t.sc.Key != "" {
		return nil
	}
	if t.set.Descriptor != nil && len(t.set.Records) > 0 && !t.sc.Known(field) {
		return userErr("unknown field %q; fields of %s: %s (declare new fields in the %%rec descriptor first)",
			field, labelOf(t.set), strings.Join(t.sc.FieldNames(), ", "))
	}
	return nil
}

func labelOf(s *rec.RecordSet) string {
	if s.Name == "" {
		return "this file"
	}
	return s.Name
}

func (t *target) convertAll(field string, vals []string) ([]string, error) {
	if vals == nil {
		return nil, nil // null: remove the field (distinct from an empty list)
	}
	out := make([]string, 0, len(vals))
	for _, v := range vals {
		c, err := convert(t.sc, field, v)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// orderedKeys returns map keys in schema order, then alphabetically.
func (t *target) orderedKeys(m map[string]any) []string {
	rank := map[string]int{}
	if t.sc.Key != "" {
		rank[t.sc.Key] = 0
	}
	for i, f := range t.sc.Fields {
		if _, ok := rank[f.Name]; !ok {
			rank[f.Name] = i + 1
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

// ensureAllowed adds provenance fields to %allowed when the descriptor
// restricts fields, so the file stays valid for GNU recutils (RN-2).
func (t *target) ensureAllowed() {
	if len(t.sc.Allowed) == 0 || t.set.Descriptor == nil {
		return
	}
	var missing []string
	a := t.sc.Agent
	for _, f := range []string{a.CreatedBy, a.CreatedAt, a.UpdatedBy, a.UpdatedAt} {
		found := false
		for _, x := range t.sc.Allowed {
			found = found || x == f
		}
		if !found {
			missing = append(missing, f)
		}
	}
	if len(missing) > 0 {
		t.set.Descriptor.Append("%allowed", []string{strings.Join(missing, " ")}, nil)
	}
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func (t *target) autoValue(field string, now time.Time) string {
	if ty := t.sc.Types[field]; ty != nil {
		switch ty.Kind {
		case "uuid":
			return newUUID()
		case "date":
			return now.Format(agent.TimeFormat)
		}
	}
	var max int64
	for _, r := range t.set.Records {
		for _, v := range r.GetAll(field) {
			if n, ok := schema.ParseInt(v); ok && n > max {
				max = n
			}
		}
	}
	return strconv.FormatInt(max+1, 10)
}

func insert(d *rec.Document, req Request, env Env) (string, error) {
	if err := requireActor(env); err != nil {
		return "", err
	}
	if len(req.Record) == 0 {
		return "", userErr("record is empty: pass the fields of the new record")
	}
	var t *target
	if len(d.Sets()) == 0 {
		if req.Type == "" {
			return "", userErr("the file has no records yet: pass type to create the first record type")
		}
		if !rec.ValidFieldName(req.Type) {
			return "", userErr("invalid type name %q", req.Type)
		}
		d.AppendDescriptor(req.Type)
	}
	t, err := resolve(d, req.Type)
	if err != nil {
		return "", err
	}
	fields := flatten(req.Record)
	now := env.now()
	var out []rec.Field
	for _, k := range t.orderedKeys(fields) {
		if err := t.checkWritable(k, false); err != nil {
			return "", err
		}
		vals, err := values(k, fields[k])
		if err == nil {
			vals = t.splitItems(k, vals)
			_, err = t.encode(k, vals) // separator first: clearer than a type error
		}
		if err == nil {
			vals, err = t.convertAll(k, vals)
		}
		if err == nil {
			vals, err = t.encode(k, vals)
		}
		if err != nil {
			return "", err
		}
		for _, v := range vals {
			out = append(out, rec.Field{Name: k, Value: v})
		}
	}
	for _, a := range t.sc.Auto {
		if _, given := fields[a]; !given {
			out = append([]rec.Field{{Name: a, Value: t.autoValue(a, now)}}, out...)
		}
	}
	r := rec.NewRecord(out)
	if t.sc.Key != "" {
		if _, ok := r.Get(t.sc.Key); !ok {
			return "", userErr("key field %s is required", t.sc.Key)
		}
	}
	agent.Stamp(t.sc, r, env.Actor, now, true)
	t.ensureAllowed()
	after := t.set.Descriptor
	if n := len(t.set.Records); n > 0 {
		after = t.set.Records[n-1]
	}
	d.InsertAfter(after, r)
	return "inserted " + describeRecord(t.sc, r), nil
}

func describeRecord(sc *schema.Schema, r *rec.Block) string {
	if sc.Key != "" {
		if v, ok := r.Get(sc.Key); ok {
			return v
		}
	}
	return "1 record"
}

func summary(verb string, sc *schema.Schema, recs []*rec.Block) string {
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

// encode turns list items into the lines to write: one line joined by the
// separator for a one-line list (an empty list is an empty line), one line
// per item otherwise; nil (remove the field) stays nil (listas-e-objetos
// RN-2 to RN-4).
func (t *target) encode(field string, items []string) ([]string, error) {
	sep := t.sc.Lists[field]
	if sep == "" || items == nil {
		return items, nil
	}
	var keep []string
	for _, it := range items {
		if strings.Contains(it, sep) {
			return nil, userErr("field %s: item %q contains the list separator %q; items of this list cannot contain it", field, it, sep)
		}
		if strings.Contains(it, "\n") {
			return nil, userErr("field %s: item %q has a line break; items of a one-line list must fit on one line", field, it)
		}
		for i := 1; i < len(sep); i++ { // with a multi-character separator, an edge of an item could merge with it
			if strings.HasSuffix(it, sep[:i]) || strings.HasPrefix(it, sep[len(sep)-i:]) {
				return nil, userErr("field %s: item %q cannot be written with the separator %q without changing it (it starts or ends with part of the separator)", field, it, sep)
			}
		}
		if strings.TrimSpace(it) != "" { // empty items are not kept (they would read back as nothing)
			keep = append(keep, strings.TrimSpace(it))
		}
	}
	line := strings.Join(keep, sep+" ")
	if got := schema.SplitList(line, sep); !slices.Equal(got, keep) {
		return nil, userErr("field %s: items %q cannot be written with the separator %q without changing them (an item starts or ends with part of it)", field, keep, sep)
	}
	return []string{line}, nil
}

// splitItems prepares the items of a one-line list: a value with the
// declared separator becomes several items (ajustes-do-piloto RN-1), and
// empty items are dropped (they would read back as nothing); nil stays nil.
func (t *target) splitItems(field string, items []string) []string {
	sep := t.sc.Lists[field]
	if sep == "" || items == nil {
		return items
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, schema.SplitList(it, sep)...)
	}
	return out
}

// change is a converted set or append for one field.
type change struct {
	field string
	vals  []string
}

// prepareChanges checks and converts set/append values (shared by update and
// upsert). A nil set value means "remove the field".
func (t *target) prepareChanges(set, app map[string]any) (sets, apps []change, err error) {
	for _, k := range t.orderedKeys(set) {
		if _, derived := t.sc.Derived[k]; derived && set[k] == nil {
			sets = append(sets, change{k, nil}) // removing a derived field stored by hand is allowed
			continue
		}
		if err := t.checkWritable(k, true); err != nil {
			return nil, nil, err
		}
		vals, err := values(k, set[k])
		if err == nil {
			vals = t.splitItems(k, vals)
			_, err = t.encode(k, vals) // separator first: clearer than a type error
		}
		if err == nil {
			vals, err = t.convertAll(k, vals)
		}
		if err == nil {
			_, err = t.encode(k, vals) // conversion may change items (e.g. bool 1 -> true)
		}
		if err != nil {
			return nil, nil, err
		}
		sets = append(sets, change{k, vals})
	}
	for _, k := range t.orderedKeys(app) {
		if err := t.checkWritable(k, true); err != nil {
			return nil, nil, err
		}
		vals, err := values(k, app[k])
		if err == nil {
			vals = t.splitItems(k, vals)
			_, err = t.encode(k, vals) // separator first: clearer than a type error
		}
		if err == nil {
			vals, err = t.convertAll(k, vals)
		}
		if err == nil {
			_, err = t.encode(k, vals)
		}
		if err != nil {
			return nil, nil, err
		}
		if len(vals) == 0 {
			return nil, nil, userErr("append to %s needs at least one value", k)
		}
		apps = append(apps, change{k, vals})
	}
	return sets, apps, nil
}

// applyChanges applies prepared changes to one record and stamps it. Writes
// run on a copy of the document, so an error leaves the file untouched.
func (t *target) applyChanges(r *rec.Block, sets, apps []change, actor string, now time.Time) error {
	tail := t.sc.Agent.Provenance()
	for _, c := range sets {
		enc, err := t.encode(c.field, c.vals)
		if err != nil {
			return err
		}
		r.Set(c.field, enc, tail)
	}
	for _, c := range apps {
		if t.sc.Lists[c.field] != "" { // one-line list: rewrite the line (D-3)
			enc, err := t.encode(c.field, append(t.sc.Values(r, c.field), c.vals...))
			if err != nil {
				return userErr("record %s: %s", schema.RecordLabel(t.sc, r), err)
			}
			r.Set(c.field, enc, tail)
			continue
		}
		r.Append(c.field, c.vals, tail)
	}
	agent.Stamp(t.sc, r, actor, now, false)
	return nil
}

func update(d *rec.Document, req Request, env Env) (string, error) {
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
	t, err := resolve(d, req.Type)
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
		if err := t.applyChanges(r, sets, apps, env.Actor, now); err != nil {
			return "", err
		}
	}
	if len(recs) > 0 {
		t.ensureAllowed()
	}
	return summary("updated", t.sc, recs) + hint, nil
}

// upsert creates the record with the given key, or changes only the given
// fields of the existing one (RN-8 to RN-13).
func upsert(d *rec.Document, req Request, env Env) (string, error) {
	if err := requireActor(env); err != nil {
		return "", err
	}
	if len(req.Record) == 0 {
		return "", userErr("record is empty: pass the key and the fields to write")
	}
	if len(d.Sets()) == 0 {
		return "", userErr("upsert needs a record type with %%key; the file has none yet (use insert, or declare %%rec and %%key)")
	}
	t, err := resolve(d, req.Type)
	if err != nil {
		return "", err
	}
	if t.sc.Key == "" {
		return "", userErr("upsert finds the record by its key, but %s has no %%key; use insert/update, or declare %%key", labelOf(t.set))
	}
	fields := flatten(req.Record)
	keyVals, err := values(t.sc.Key, fields[t.sc.Key])
	if err == nil && len(keyVals) != 1 {
		err = userErr("upsert needs exactly one value for the key field %s in the record", t.sc.Key)
	}
	if err == nil {
		keyVals, err = t.convertAll(t.sc.Key, keyVals)
	}
	if err != nil {
		return "", err
	}
	key := keyVals[0]
	var found *rec.Block
	for _, r := range t.set.Records { // D-5: hidden records too (RN-11)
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
		return insert(d, Request{Type: req.Type, Record: create}, env)
	}
	set := map[string]any{}
	for k, v := range fields {
		if k != t.sc.Key {
			set[k] = v
		}
	}
	if len(set) == 0 {
		return "", userErr("nothing to change: %s %s exists and only the key was sent", labelOf(t.set), key)
	}
	sets, _, err := t.prepareChanges(set, nil)
	if err != nil {
		return "", err
	}
	now := env.now()
	hidden := !slices.Contains(agent.Active(t.sc, t.set.Records, now, false, false), found)
	if err := t.applyChanges(found, sets, nil, env.Actor, now); err != nil {
		return "", err
	}
	t.ensureAllowed()
	out := "updated " + key
	if hidden {
		out += " (it was expired or superseded and stays hidden)"
	}
	return out, nil
}

func deleteRecords(d *rec.Document, req Request, env Env) (string, error) {
	if len(req.Where) == 0 {
		return "", userErr("delete needs at least one condition in where (no deletion of all records without an explicit filter)")
	}
	t, err := resolve(d, req.Type)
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

// checkExpect enforces the expected number of affected records
// (escritas-e-esquema RN-1): a different count is a conflict and nothing is
// written.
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

// Validate checks the whole document (RN-8). ok is false when there are
// errors (warnings alone keep ok true).
func Validate(d *rec.Document, env Env) (report string, ok bool) {
	report, nerr, _ := ValidateCount(d, env)
	return report, nerr == 0
}

// ValidateCount is Validate with the number of errors and warnings, for
// callers that decide on warnings too (validate --max-warnings).
func ValidateCount(d *rec.Document, env Env) (report string, nerr, nwarn int) {
	res := schema.ValidateWith(d, env.resolver(d))
	n := 0
	for _, s := range res.Sets {
		n += len(s.Records)
	}
	var lines []string
	for _, i := range res.Issues {
		if i.Warning {
			nwarn++
		} else {
			nerr++
		}
		lines = append(lines, i.String())
	}
	report = fmt.Sprintf("%d records in %d types: %d errors, %d warnings\n", n, len(res.Sets), nerr, nwarn)
	if len(lines) > 0 {
		report += strings.Join(lines, "\n") + "\n"
	}
	return report, nerr, nwarn
}

// atomically applies a write to a copy of the document and keeps it only if
// the operation succeeds (RN-7: all or nothing).
func atomically(d *rec.Document, fn func(*rec.Document, Request, Env) (string, error), req Request, env Env) (string, error) {
	c := d.Clone()
	out, err := fn(c, req, env)
	if err != nil {
		return "", err
	}
	if err := checkNoNewErrors(d, c, env); err != nil {
		return "", err
	}
	*d = *c
	return out, nil
}

// Insert creates a record (RN-16, RN-6 %auto, RN-22).
func Insert(d *rec.Document, req Request, env Env) (string, error) {
	return atomically(d, insert, req, env)
}

// Update changes matching records (RN-17, RN-18, RN-19).
func Update(d *rec.Document, req Request, env Env) (string, error) {
	return atomically(d, update, req, env)
}

// Upsert inserts a record or changes the one with the same key (RN-8).
func Upsert(d *rec.Document, req Request, env Env) (string, error) {
	return atomically(d, upsert, req, env)
}

// Delete removes matching records (RN-18, RN-19).
func Delete(d *rec.Document, req Request, env Env) (string, error) {
	return atomically(d, deleteRecords, req, env)
}
