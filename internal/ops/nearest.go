package ops

import (
	"math"
	"strings"

	"github.com/darley-raffael/agentrec/internal/arec"
	"github.com/darley-raffael/agentrec/internal/schema"
)

// nearest keeps, among the matching records, the one whose field is closest
// to a value, per combination of the "per" fields (ajustes-do-piloto RN-5 to
// RN-7). Ties keep the record that comes first in the file.
func (t *target) nearest(recs []*arec.Block, req Request) ([]*arec.Block, error) {
	if req.Nearest == "" {
		if len(req.Per) > 0 {
			return nil, userErr("per needs nearest, e.g. --nearest Idade=24 --per Video")
		}
		return recs, nil
	}
	field, target, ok := strings.Cut(req.Nearest, "=")
	field, target = strings.TrimSpace(field), strings.TrimSpace(target)
	if !ok || field == "" || target == "" {
		return nil, userErr("nearest needs FIELD=VALUE, e.g. Idade=24")
	}
	if !t.sc.Known(field) {
		return nil, userErr("unknown field %q in nearest; fields: %s", field, strings.Join(t.sc.FieldNames(), ", "))
	}
	for _, f := range req.Per {
		if !t.sc.Known(f) {
			return nil, userErr("unknown field %q in per; fields: %s", f, strings.Join(t.sc.FieldNames(), ", "))
		}
	}
	var dist func(v string) (float64, bool)
	switch kind := t.sc.Kind(field); kind {
	case "number":
		want, ok := number(target)
		if !ok {
			return nil, userErr("nearest: %s is numeric; %q is not a number", field, target)
		}
		dist = func(v string) (float64, bool) {
			n, ok := number(v)
			return math.Abs(n - want), ok
		}
	case "date":
		want, ok := schema.ParseTime(target)
		if !ok {
			return nil, userErr("nearest: %s is a date; use YYYY-MM-DD or a date and time with zone, e.g. 2026-12-31", field)
		}
		dist = func(v string) (float64, bool) {
			d, ok := schema.ParseTime(v)
			// Unix seconds, not time.Sub, which saturates after ~292 years
			secs := float64(d.Unix()-want.Unix()) + float64(d.Nanosecond()-want.Nanosecond())/1e9
			return math.Abs(secs), ok
		}
	default:
		return nil, userErr("nearest needs a numeric or date field; %s is %s", field, kindLabel(kind))
	}
	chosen := map[*arec.Block]bool{}
	for _, g := range groupsOf(recs, req.Per, t.sc.Values, t.groupNorm) {
		var best *arec.Block
		bestD := math.Inf(1)
		for _, r := range g.recs {
			for _, v := range t.sc.Values(r, field) {
				if d, ok := dist(v); ok && d < bestD {
					best, bestD = r, d
				}
			}
		}
		if best != nil {
			chosen[best] = true
		}
	}
	var out []*arec.Block // file order, like any query without sort
	for _, r := range recs {
		if chosen[r] {
			out = append(out, r)
		}
	}
	return out, nil
}
