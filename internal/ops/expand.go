package ops

import (
	"fmt"
	"strings"

	"github.com/darley-raffael/agentrec/internal/rec"
	"github.com/darley-raffael/agentrec/internal/render"
	"github.com/darley-raffael/agentrec/internal/schema"
)

// refTargetOf returns what a reference field points to: %agentrec_ref (maybe
// another file) or %type FIELD rec TYPE (same file).
func (t *target) refTargetOf(d *rec.Document, l *loader, field string) (*refTarget, error) {
	if !t.sc.Known(field) {
		return nil, userErr("unknown field %q in expand; fields: %s", field, strings.Join(t.sc.FieldNames(), ", "))
	}
	if ref, ok := t.sc.Refs[field]; ok {
		rt, err := l.target(ref)
		if err != nil {
			// like validate, an unreadable file does not stop the query:
			// the values stay as text (RN-8)
			return nil, nil
		}
		return rt, nil
	}
	if ty := t.sc.Types[field]; ty != nil && ty.Kind == "rec" {
		for _, s := range d.Sets() {
			if s.Name == ty.Ref {
				sc := schema.Compile(s)
				if sc.Key == "" {
					return nil, userErr("cannot expand %s: type %s has no %%key", field, s.Name)
				}
				return &refTarget{set: s, sc: sc}, nil
			}
		}
		return nil, userErr("cannot expand %s: type %s does not exist", field, ty.Ref)
	}
	return nil, userErr("expand needs a reference field; %s is not one (declare %%type: %s rec TYPE, or %%agentrec_ref: %s FILE TYPE)", field, field, field)
}

// expand adds the records referenced by the shown records (RN-7 to RN-9):
// inline objects in JSON, and one extra table per referenced type for the
// other formats, in order of first citation and without repetition. A
// missing reference keeps its text.
func (t *target) expand(d *rec.Document, tbl *render.Table, fields []string, env Env) error {
	l := env.loader(d)
	tbl.Expanded = map[string]map[string]*rec.Block{}
	tbl.ExpandedList = map[string]func(string) bool{}
	tbl.ExpandedValues = map[string]func(*rec.Block, string) []string{}
	tbl.ExpandedNested = map[string][]string{}
	extra := map[string]int{} // target identity -> index in tbl.Extra
	seen := map[*rec.Block]bool{}
	for _, f := range fields {
		if len(tbl.Fields) > 0 && !contains(tbl.Fields, f) {
			return userErr("expand field %s must also be in fields", f)
		}
		rt, err := t.refTargetOf(d, l, f)
		if err != nil {
			return err
		}
		if rt == nil {
			continue
		}
		sc := rt.sc
		tbl.ExpandedList[f] = sc.IsList
		tbl.ExpandedValues[f] = sc.Values
		tbl.ExpandedNested[f] = sc.Nested
		index := rt.byKey()
		id := rt.file + "\x00" + rt.set.Name
		m := map[string]*rec.Block{}
		for _, r := range tbl.Records {
			for _, v := range t.sc.Values(r, f) {
				b := index[rt.sc.KeyNorm(v)]
				if b == nil {
					continue
				}
				m[v] = b
				if seen[b] {
					continue
				}
				seen[b] = true
				i, ok := extra[id]
				if !ok {
					name := rt.set.Name
					if rt.file != "" {
						name = fmt.Sprintf("%s@%s", name, rt.file)
					}
					tbl.Extra = append(tbl.Extra, render.Table{Type: name, IsList: sc.IsList, Values: sc.Values})
					i = len(tbl.Extra) - 1
					extra[id] = i
				}
				tbl.Extra[i].Records = append(tbl.Extra[i].Records, b)
				tbl.Extra[i].Total++
			}
		}
		tbl.Expanded[f] = m
	}
	return nil
}
