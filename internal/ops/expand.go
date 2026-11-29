package ops

import (
	"fmt"
	"strings"

	"github.com/darley-raffael/agentrec/internal/arec"
	"github.com/darley-raffael/agentrec/internal/render"
)

// refTargetsOf returns the record targets of a reference field. Targets
// that cannot be read are skipped: like validate, an unreadable file does
// not stop the query, the values stay as text. File targets are not
// expanded (formato-proprio RN-26).
func (t *target) refTargetsOf(l *loader, field string) ([]*refTarget, error) {
	if !t.sc.Known(field) {
		return nil, userErr("unknown field %q in expand; fields: %s", field, strings.Join(t.sc.FieldNames(), ", "))
	}
	def := t.sc.Def(field)
	if def == nil || def.Type.Kind != "ref" {
		return nil, userErr("expand needs a reference field; %s is not one (declare it as '%%field %s ref' with 'record: FILE.arec')", field, field)
	}
	var out []*refTarget
	for _, tg := range def.Targets {
		if tg.Kind != "record" {
			continue
		}
		if rt, err := l.target(tg.Path); err == nil {
			out = append(out, rt)
		}
	}
	return out, nil
}

// expand adds the records referenced by the shown records: inline objects in
// JSON, and one extra table per referenced file for the other formats, in
// order of first citation and without repetition. A missing reference keeps
// its text. With several record targets, a value expands to the first one
// that has it.
func (t *target) expand(tbl *render.Table, fields []string, env Env) error {
	l := env.loader(t.d)
	tbl.Expanded = map[string]map[string]*arec.Block{}
	tbl.ExpandedList = map[string]func(string) bool{}
	tbl.ExpandedValues = map[string]func(*arec.Block, string) []string{}
	extra := map[string]int{} // target identity -> index in tbl.Extra
	seen := map[*arec.Block]bool{}
	for _, f := range fields {
		if len(tbl.Fields) > 0 && !contains(tbl.Fields, f) {
			return userErr("expand field %s must also be in fields", f)
		}
		rts, err := t.refTargetsOf(l, f)
		if err != nil {
			return err
		}
		if len(rts) == 0 {
			continue
		}
		indexes := make([]map[string]*arec.Block, len(rts))
		for i, rt := range rts {
			indexes[i] = rt.byKey()
		}
		m := map[string]*arec.Block{}
		for _, r := range tbl.Records {
			for _, v := range t.sc.Values(r, f) {
				var b *arec.Block
				var rt *refTarget
				for i, idx := range indexes {
					if b = idx[rts[i].sc.KeyNorm(v)]; b != nil {
						rt = rts[i]
						break
					}
				}
				if b == nil {
					continue
				}
				m[v] = b
				tbl.ExpandedList[f] = rt.sc.IsList
				tbl.ExpandedValues[f] = rt.sc.Values
				if seen[b] {
					continue
				}
				seen[b] = true
				id := rt.file + "\x00" + rt.sc.Name
				i, ok := extra[id]
				if !ok {
					name := rt.sc.Name
					if rt.file != "" {
						name = fmt.Sprintf("%s@%s", name, rt.file)
					}
					tbl.Extra = append(tbl.Extra, render.Table{Type: name, IsList: rt.sc.IsList, Values: rt.sc.Values})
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
