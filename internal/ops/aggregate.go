package ops

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/darley-raffael/agentrec/internal/rec"
	"github.com/darley-raffael/agentrec/internal/render"
	"github.com/darley-raffael/agentrec/internal/schema"
)

var metricFuncs = []string{"count", "sum", "avg", "min", "max"}

type metric struct {
	fn, field, col string
}

func (t *target) parseMetrics(specs []string) ([]metric, error) {
	if len(specs) == 0 {
		specs = []string{"count"}
	}
	var out []metric
	for _, sp := range specs {
		fn, field, _ := strings.Cut(strings.TrimSpace(sp), ":")
		fn, field = strings.ToLower(strings.TrimSpace(fn)), strings.TrimSpace(field)
		switch {
		case fn == "count" && field == "":
			out = append(out, metric{fn: "count", col: "count"})
			continue
		case fn == "count" || !contains(metricFuncs, fn):
			return nil, userErr("invalid metric %q; use count, sum:FIELD, avg:FIELD, min:FIELD or max:FIELD", sp)
		case field == "":
			return nil, userErr("metric %s needs a field, e.g. %s:Points", fn, fn)
		case !t.sc.Known(field):
			return nil, userErr("unknown field %q in metric %s; fields: %s", field, sp, strings.Join(t.sc.FieldNames(), ", "))
		}
		if (fn == "sum" || fn == "avg") && t.sc.Kind(field) != "number" {
			return nil, userErr("%s needs a numeric field; %s is %s", fn, field, kindLabel(t.sc.Kind(field)))
		}
		out = append(out, metric{fn: fn, field: field, col: fmt.Sprintf("%s(%s)", fn, field)})
	}
	return out, nil
}

func kindLabel(k string) string {
	if k == "" {
		return "text"
	}
	return k
}

func contains(xs []string, v string) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

type group struct {
	vals []string
	recs []*rec.Block
}

// groupsOf splits records by the combination of group_by values; a missing
// field is the empty value and each item of a list makes its own group (RN-4).
func groupsOf(recs []*rec.Block, by []string, values func(*rec.Block, string) []string, norm func(field, v string) string) []*group {
	index := map[string]*group{}
	var order []*group
	for _, r := range recs {
		combos := [][]string{{}}
		for _, f := range by {
			var vals []string
			seen := map[string]bool{}
			for _, v := range values(r, f) {
				if k := norm(f, v); !seen[k] {
					seen[k] = true
					vals = append(vals, v)
				}
			}
			if len(vals) == 0 {
				vals = []string{""}
			}
			var next [][]string
			for _, c := range combos {
				for _, v := range vals {
					next = append(next, append(append([]string{}, c...), v))
				}
			}
			combos = next
		}
		for _, c := range combos {
			parts := make([]string, len(c))
			for i, v := range c {
				parts[i] = norm(by[i], v)
			}
			k := strings.Join(parts, "\x00")
			g := index[k]
			if g == nil {
				g = &group{vals: c}
				index[k] = g
				order = append(order, g)
			}
			g.recs = append(g.recs, r)
		}
	}
	return order
}

func uniq(xs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range xs {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

// number reads a numeric value; NaN and infinities are unreadable (RN-3).
func number(v string) (float64, bool) {
	if n, ok := schema.ParseInt(v); ok {
		return float64(n), true
	}
	f, ok := schema.ParseReal(v)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

func formatNumber(f float64, decimals int) string {
	if decimals >= 0 {
		p := math.Pow(10, float64(decimals))
		f = math.Round(f*p) / p
	}
	if f == math.Trunc(f) && math.Abs(f) < 1e15 {
		if f == 0 {
			return "0"
		}
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// groupNorm is the grouping identity of a value: numbers group by value (01
// and 1 are the same group), other values by text.
func (t *target) groupNorm(field, v string) string {
	if t.sc.Kind(field) == "number" {
		if f, ok := number(v); ok {
			return formatNumber(f, -1)
		}
	}
	return v
}

// compute returns the value of a metric over a group (RN-3, RN-6).
func (t *target) compute(m metric, recs []*rec.Block) string {
	if m.fn == "count" {
		return strconv.Itoa(len(recs))
	}
	kind := t.sc.Kind(m.field)
	var sum float64
	var isum int64
	exact := true // every value so far is an integer and the sum fits in int64
	var n int
	best, have := "", false
	for _, r := range recs {
		for _, v := range t.sc.Values(r, m.field) {
			switch m.fn {
			case "sum", "avg":
				f, ok := number(v)
				if !ok {
					continue
				}
				sum += f
				n++
				if i, isInt := schema.ParseInt(v); exact && isInt {
					if s := isum + i; (i > 0 && s < isum) || (i < 0 && s > isum) {
						exact = false
					} else {
						isum = s
					}
				} else {
					exact = false
				}
			case "min", "max":
				if !readable(kind, v) {
					continue
				}
				if !have {
					best, have = v, true
					continue
				}
				c := compareValues(kind, v, best)
				if (m.fn == "min" && c < 0) || (m.fn == "max" && c > 0) {
					best = v
				}
			}
		}
	}
	switch m.fn {
	case "sum":
		if n == 0 {
			return ""
		}
		if exact {
			return strconv.FormatInt(isum, 10)
		}
		return formatNumber(sum, 10)
	case "avg":
		if n == 0 {
			return ""
		}
		return formatNumber(sum/float64(n), 4)
	}
	return best
}

func readable(kind, v string) bool {
	switch kind {
	case "number":
		_, ok := number(v)
		return ok
	case "date":
		_, _, ok := schema.ParseDate(v)
		return ok
	}
	return true
}

func compareValues(kind, a, b string) int {
	switch kind {
	case "number":
		x, _ := number(a)
		y, _ := number(b)
		switch {
		case x < y:
			return -1
		case x > y:
			return 1
		}
		return 0
	case "date":
		x, _, _ := schema.ParseDate(a)
		y, _, _ := schema.ParseDate(b)
		return x.Compare(y)
	}
	return strings.Compare(a, b)
}

// Aggregate computes metrics over the matching records, optionally grouped
// (RN-1 to RN-6).
func Aggregate(d *rec.Document, req Request, env Env) (string, error) {
	t, err := resolve(d, req.Type)
	if err != nil {
		return "", err
	}
	for _, f := range req.GroupBy {
		if !t.sc.Known(f) {
			return "", userErr("unknown field %q in group_by; fields: %s", f, strings.Join(t.sc.FieldNames(), ", "))
		}
	}
	metrics, err := t.parseMetrics(req.Metrics)
	if err != nil {
		return "", err
	}
	recs, err := t.selectRecords(req, env)
	if err != nil {
		return "", err
	}
	cols := append([]string{}, req.GroupBy...)
	numeric, metricCols := map[string]bool{}, map[string]bool{}
	for _, m := range metrics {
		cols = append(cols, m.col)
		metricCols[m.col] = true
		numeric[m.col] = m.fn == "count" || m.fn == "sum" || m.fn == "avg" || t.sc.Kind(m.field) == "number"
	}
	kinds := make([]string, len(cols))
	for i, c := range cols {
		if i < len(req.GroupBy) {
			kinds[i] = t.sc.Kind(c)
		} else if numeric[c] {
			kinds[i] = "number"
		} else {
			kinds[i] = t.sc.Kind(metrics[i-len(req.GroupBy)].field)
		}
	}
	var rows [][]string
	groups := groupsOf(recs, req.GroupBy, t.sc.Values, t.groupNorm)
	if len(req.GroupBy) == 0 && len(groups) == 0 {
		groups = []*group{{}}
	}
	for _, g := range groups {
		row := append([]string{}, g.vals...)
		for _, m := range metrics {
			row = append(row, t.compute(m, g.recs))
		}
		rows = append(rows, row)
	}
	if err := sortRows(rows, cols, kinds, req.Sort, len(req.GroupBy)); err != nil {
		return "", err
	}
	total := len(rows)
	limit := req.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	if len(rows) > limit {
		rows = rows[:limit]
	}
	g := render.Groups{Type: t.set.Name, Total: total, Cols: cols, Rows: rows, Metric: metricCols}
	switch req.Format {
	case "", "recview":
		return g.Recview(), nil
	case "rec":
		return g.Rec(), nil
	case "json":
		return g.JSON(), nil
	case "table":
		if req.Width < 0 {
			return "", userErr("width must be 0 or more")
		}
		return g.Text(req.Width), nil
	case "md":
		return g.Markdown(), nil
	}
	return "", userErr("unknown format %q; use recview, rec, json, table or md", req.Format)
}

// sortRows orders groups by their group values, or by a result column given
// in sort ("-col" for descending). Empty cells go last (RN-5).
func sortRows(rows [][]string, cols, kinds []string, by string, nGroup int) error {
	type key struct {
		i    int
		desc bool
	}
	var keys []key
	if by = strings.TrimSpace(by); by != "" {
		desc := strings.HasPrefix(by, "-")
		name := strings.TrimPrefix(by, "-")
		i := -1
		for j, c := range cols {
			if c == name {
				i = j
			}
		}
		if i < 0 {
			return userErr("unknown sort column %q; columns: %s", name, strings.Join(cols, ", "))
		}
		keys = append(keys, key{i, desc})
	}
	for i := 0; i < nGroup; i++ {
		keys = append(keys, key{i, false})
	}
	sort.SliceStable(rows, func(a, b int) bool {
		for _, k := range keys {
			x, y := rows[a][k.i], rows[b][k.i]
			if x == "" || y == "" {
				if x != y {
					return y == ""
				}
				continue
			}
			c := compareValues(kinds[k.i], x, y)
			if c == 0 {
				continue
			}
			if k.desc {
				return c > 0
			}
			return c < 0
		}
		return false
	})
	return nil
}
