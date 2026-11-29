package ops

import (
	"strings"
	"testing"

	"github.com/darley-raffael/agentrec/internal/query"
)

const listDoc = "%agentrec 1\n%type N\n%key Id\n\n%field Id line\n%field Tags list enum\n  values:\n    a\n    b\n    c\n    d\n%field Obs line\n\n" +
	"Id: 1\nTags:\n  - a\n  - b\n\nId: 2\nTags: c\n\nId: 3\nObs: sem tags\n"

func TestListRead(t *testing.T) { // RN-21, CA-8
	d := doc(t, listDoc)
	q := func(req Request) string {
		t.Helper()
		out, err := Query(d, req, env())
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := q(Request{Where: []query.Cond{w("Tags", "contains", "b")}, Fields: []string{"Id"}}); got != "N[1]{Id}\n1\n" {
		t.Fatalf("has b: %q", got)
	}
	if got := q(Request{Where: []query.Cond{w("Tags", "in", []any{"a", "c"})}, Fields: []string{"Id"}}); got != "N[2]{Id}\n1\n2\n" {
		t.Fatalf("in: %q", got)
	}
	if got := q(Request{Where: []query.Cond{w("Tags", "missing", nil)}, Fields: []string{"Id"}}); got != "N[1]{Id}\n3\n" {
		t.Fatalf("missing: %q", got)
	}
	// a list written by hand on one line is one item; JSON is always an array
	got := q(Request{Where: []query.Cond{w("Id", "eq", "2")}, Format: "json"})
	if !strings.Contains(strings.Join(strings.Fields(got), ""), `"Tags":["c"]`) {
		t.Fatalf("one item:\n%s", got)
	}
	if got := q(Request{Fields: []string{"Id", "Tags"}}); got != "N[3]{Id|Tags}\n1|a;b\n2|c\n3|\n" {
		t.Fatalf("recview: %q", got)
	}
	agg, _ := Aggregate(d, Request{GroupBy: []string{"Tags"}}, env())
	if agg != "N[4]{Tags|count}\na|1\nb|1\nc|1\n|1\n" {
		t.Fatalf("aggregate: %q", agg)
	}
	rep, ok := Validate(doc(t, strings.Replace(listDoc, "  - b\n", "  - x\n", 1)), Env{})
	if ok || !strings.Contains(rep, `field Tags: "x" is not allowed`) {
		t.Fatalf("enum per item:\n%s", rep)
	}
	if desc := Describe(d, env()); !strings.Contains(desc, "Tags (list of enum: a, b, c, d;") {
		t.Fatalf("describe:\n%s", desc)
	}
}

func TestListWrite(t *testing.T) { // RN-16, RN-21, RN-22, CA-8
	d := doc(t, listDoc)
	mustOK := func(_ string, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	mustOK(Insert(d, Request{Record: map[string]any{"Id": "4", "Tags": []any{"a"}}}, env()))
	if !strings.Contains(string(d.Bytes()), "Id: 4\nTags:\n  - a\n@created") {
		t.Fatalf("one item in block:\n%s", d.Bytes())
	}
	mustOK(Update(d, Request{Where: []query.Cond{w("Id", "eq", "4")}, Append: map[string]any{"Tags": "b,c"}}, env()))
	if !strings.Contains(string(d.Bytes()), "Id: 4\nTags:\n  - a\n  - b\n  - c\n") {
		t.Fatalf("append split:\n%s", d.Bytes())
	}
	// an empty list is not written; null removes the field
	mustOK(Insert(d, Request{Record: map[string]any{"Id": "5", "Tags": []any{}, "Obs": "x"}}, env()))
	if strings.Contains(string(d.Bytes()), "Id: 5\nTags") {
		t.Fatalf("empty list:\n%s", d.Bytes())
	}
	mustOK(Upsert(d, Request{Record: map[string]any{"Id": "4", "Tags": nil}}, env()))
	if strings.Contains(string(d.Bytes()), "Id: 4\nTags") {
		t.Fatalf("null must remove:\n%s", d.Bytes())
	}
	// a hand-written one-line list is rewritten as a block when it changes
	mustOK(Update(d, Request{Where: []query.Cond{w("Id", "eq", "2")}, Append: map[string]any{"Tags": "d"}}, env()))
	if !strings.Contains(string(d.Bytes()), "Id: 2\nTags:\n  - c\n  - d\n") {
		t.Fatalf("rewrite:\n%s", d.Bytes())
	}
	before := string(d.Bytes())
	_, err := Update(d, Request{Where: []query.Cond{w("Id", "eq", "1")}, Append: map[string]any{"Tags": "x"}}, env())
	mustErr(t, err, `"x" is not allowed`)
	_, err = Update(d, Request{Where: []query.Cond{w("Id", "eq", "1")}, Append: map[string]any{"Tags": " , "}}, env())
	mustErr(t, err, "append to Tags needs at least one value")
	if string(d.Bytes()) != before {
		t.Fatal("refused writes must not change the file")
	}
	// a field that is not a list cannot be written as one
	rep, ok := Validate(doc(t, strings.Replace(listDoc, "Obs: sem tags", "Obs:\n  - a", 1)), Env{})
	if ok || !strings.Contains(rep, "Obs is not a list") {
		t.Fatalf("not a list:\n%s", rep)
	}
}

func TestListAggregate(t *testing.T) {
	d := doc(t, "%agentrec 1\n%type N\n\n%field V list int\n\nV:\n  - 1\n  - 2\n\nV:\n  - 5\n")
	if out, _ := Aggregate(d, Request{Metrics: []string{"sum:V", "max:V"}}, env()); out != "N[1]{sum(V)|max(V)}\n8|5\n" {
		t.Fatalf("aggregate items: %q", out)
	}
}
