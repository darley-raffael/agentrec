package ops

import (
	"strings"
	"testing"

	"github.com/darley-raffael/agentrec/internal/query"
)

func TestDeclaredList(t *testing.T) { // listas-e-objetos RN-1, CA-1
	d := doc(t, "%rec: N\n%key: Id\n%agentrec_list: Tags\n\nId: 1\nTags: x\n")
	out, _ := Query(d, Request{Format: "json"}, env())
	if !strings.Contains(out, `"Tags": [`) {
		t.Fatalf("one item must be an array:\n%s", out)
	}
	if desc := Describe(d); !strings.Contains(desc, "Tags (list of") {
		t.Fatalf("describe:\n%s", desc)
	}
}

const oneLine = "%rec: N\n%key: Id\n%agentrec_list: Tags ,\n%type: Tags enum a b c d\n%allowed: Id Tags Obs\n\nId: 1\nTags: a, b\n\nId: 2\nTags:\n\nId: 3\nObs: sem tags\n"

func TestOneLineListRead(t *testing.T) { // RN-2, RN-3, RN-5
	d := doc(t, oneLine)
	q := func(req Request) string {
		t.Helper()
		out, err := Query(d, req, env())
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	// CA-2: filters see items
	if got := q(Request{Where: []query.Cond{w("Tags", "contains", "b")}, Fields: []string{"Id"}}); got != "N[1]{Id}\n1\n" {
		t.Fatalf("has b: %q", got)
	}
	if got := q(Request{Where: []query.Cond{w("Tags", "in", []any{"a", "d"})}, Fields: []string{"Id"}}); got != "N[1]{Id}\n1\n" {
		t.Fatalf("in: %q", got)
	}
	// CA-4: an empty line is an empty list: present, [] in JSON
	if got := q(Request{Where: []query.Cond{w("Tags", "present", nil)}, Fields: []string{"Id"}}); got != "N[2]{Id}\n1\n2\n" {
		t.Fatalf("present: %q", got)
	}
	if got := q(Request{Where: []query.Cond{w("Tags", "missing", nil)}, Fields: []string{"Id"}}); got != "N[1]{Id}\n3\n" {
		t.Fatalf("missing: %q", got)
	}
	got := q(Request{Where: []query.Cond{w("Id", "eq", "2")}, Format: "json"})
	if !strings.Contains(got, `"Tags": []`) {
		t.Fatalf("empty list:\n%s", got)
	}
	if got := q(Request{Fields: []string{"Id", "Tags"}}); got != "N[3]{Id|Tags}\n1|a;b\n2|\n3|\n" {
		t.Fatalf("recview: %q", got)
	}
	// CA-2: aggregate groups by item
	agg, _ := Aggregate(d, Request{GroupBy: []string{"Tags"}}, env())
	if agg != "N[3]{Tags|count}\na|1\nb|1\n|2\n" {
		t.Fatalf("aggregate: %q", agg)
	}
	// CA-3: enum checked item by item
	rep, ok := Validate(doc(t, strings.Replace(oneLine, "Tags: a, b", "Tags: a, x", 1)), Env{})
	if ok || !strings.Contains(rep, `field Tags: "x" is not allowed`) {
		t.Fatalf("enum per item:\n%s", rep)
	}
	// RN-5: repeated lines written by hand are read together
	d2 := doc(t, strings.Replace(oneLine, "Tags: a, b", "Tags: a\nTags: b, c", 1))
	if got, _ := Query(d2, Request{Where: []query.Cond{w("Id", "eq", "1")}, Fields: []string{"Tags"}}, env()); got != "N[1]{Tags}\na;b;c\n" {
		t.Fatalf("hand-repeated: %q", got)
	}
	if desc := Describe(d); !strings.Contains(desc, `on one line separated by ","`) {
		t.Fatalf("describe:\n%s", desc)
	}
}

func TestOneLineListWrite(t *testing.T) { // RN-2 to RN-5
	d := doc(t, oneLine)
	mustOK := func(_ string, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// CA-2: insert writes one line; append rewrites it
	mustOK(Insert(d, Request{Record: map[string]any{"Id": "4", "Tags": []any{"a", "b"}}}, env()))
	if !strings.Contains(string(d.Bytes()), "Id: 4\nTags: a, b\n") {
		t.Fatalf("insert:\n%s", d.Bytes())
	}
	mustOK(Update(d, Request{Where: []query.Cond{w("Id", "eq", "4")}, Append: map[string]any{"Tags": "c"}}, env()))
	if !strings.Contains(string(d.Bytes()), "Id: 4\nTags: a, b, c\n") {
		t.Fatalf("append:\n%s", d.Bytes())
	}
	// CA-4: an empty list is an empty line; null removes the field
	mustOK(Insert(d, Request{Record: map[string]any{"Id": "5", "Tags": []any{}}}, env()))
	if !strings.Contains(string(d.Bytes()), "Id: 5\nTags:") {
		t.Fatalf("empty list:\n%s", d.Bytes())
	}
	mustOK(Upsert(d, Request{Record: map[string]any{"Id": "5", "Tags": nil, "Obs": "x"}}, env()))
	if strings.Contains(string(d.Bytes()), "Id: 5\nTags:") {
		t.Fatalf("null must remove:\n%s", d.Bytes())
	}
	// CA-5: an item with the separator is refused; enum per item on write
	before := string(d.Bytes())
	_, err := Insert(d, Request{Record: map[string]any{"Id": "6", "Tags": []any{"a,b"}}}, env())
	mustErr(t, err, `item "a,b" contains the list separator ","`)
	_, err = Update(d, Request{Where: []query.Cond{w("Id", "eq", "4")}, Append: map[string]any{"Tags": "x"}}, env())
	mustErr(t, err, `"x" is not allowed`)
	if string(d.Bytes()) != before {
		t.Fatal("refused writes must not change the file")
	}
	// CA-6: lines repeated by hand become one line when the field changes;
	// other records are not reformatted
	d2 := doc(t, strings.Replace(oneLine, "Tags: a, b", "Tags: a\nTags: b", 1)+"\nId: 7\nTags: c\nTags: d\n")
	mustOK(Update(d2, Request{Where: []query.Cond{w("Id", "eq", "1")}, Append: map[string]any{"Tags": "c"}}, env()))
	got := string(d2.Bytes())
	if !strings.Contains(got, "Id: 1\nTags: a, b, c\n") || !strings.Contains(got, "Id: 7\nTags: c\nTags: d\n") {
		t.Fatalf("hand-repeated rewrite:\n%s", got)
	}
}
