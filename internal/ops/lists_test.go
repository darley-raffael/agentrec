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

const oneLine = "%rec: N\n%key: Id\n%agentrec_list: Tags ,\n%agentrec_type: Tags enum a b c d\n%allowed: Id Tags Obs\n\nId: 1\nTags: a, b\n\nId: 2\nTags:\n\nId: 3\nObs: sem tags\n"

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
	// ajustes-do-piloto RN-1: a value with the separator becomes several items
	mustOK(Insert(d, Request{Record: map[string]any{"Id": "6", "Tags": []any{"a,b"}}}, env()))
	if !strings.Contains(string(d.Bytes()), "Id: 6\nTags: a, b\n") {
		t.Fatalf("split on insert:\n%s", d.Bytes())
	}
	before = string(d.Bytes())
	_, err := Update(d, Request{Where: []query.Cond{w("Id", "eq", "4")}, Append: map[string]any{"Tags": "x"}}, env())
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

func TestOneLineListReviewFixes(t *testing.T) {
	// RN-10: %type on a one-line list is a schema error (GNU checks the whole line)
	rep, ok := Validate(doc(t, "%rec: N\n%type: Tags enum a b\n%agentrec_list: Tags ,\n\nTags: a, b\n"), Env{})
	if ok || !strings.Contains(rep, "declare the item type with '%agentrec_type: Tags ...'") {
		t.Fatalf("%%type on a one-line list:\n%s", rep)
	}
	if rep, ok := Validate(doc(t, "%rec: N\n%type: Tags line\n%agentrec_list: Tags ,\n\nTags: a, b\n"), Env{}); !ok {
		t.Fatalf("%%type line is fine:\n%s", rep)
	}
	// an item with a line break (hand edit) refuses the append instead of dropping the field
	d := doc(t, "%rec: N\n%key: Id\n%agentrec_list: Tags ,\n\nId: 5\nTags: p, q\n+ r\n")
	before := string(d.Bytes())
	_, err := Update(d, Request{Where: []query.Cond{w("Id", "eq", "5")}, Append: map[string]any{"Tags": "s"}}, env())
	mustErr(t, err, "has a line break")
	if string(d.Bytes()) != before {
		t.Fatal("the refused append changed the document")
	}
	// conversion that produces the separator is refused on update too
	d = doc(t, "%rec: N\n%key: Id\n%agentrec_list: F r\n%agentrec_type: F bool\n\nId: 1\nF: false\n")
	_, err = Update(d, Request{Where: []query.Cond{w("Id", "eq", "1")}, Set: map[string]any{"F": "1"}}, env())
	mustErr(t, err, "contains the list separator")
	// multi-character separator: items that would not read back are refused; a,,b reads two items
	d = doc(t, "%rec: N\n%key: Id\n%agentrec_list: M ::\n\nId: 1\nM: x:: y\n\nId: 2\nM: a::::b\n")
	_, err = Update(d, Request{Where: []query.Cond{w("Id", "eq", "1")}, Append: map[string]any{"M": "z:"}}, env())
	mustErr(t, err, "cannot be written with the separator")
	if out, _ := Query(d, Request{Fields: []string{"M"}}, env()); out != "N[2]{M}\nx;y\na;b\n" {
		t.Fatalf("multi-char separator: %q", out)
	}
	if _, err := Update(d, Request{Where: []query.Cond{w("Id", "eq", "1")}, Append: map[string]any{"M": "w"}}, env()); err != nil || !strings.Contains(string(d.Bytes()), "M: x:: y:: w\n") {
		t.Fatalf("append with multi-char separator: %v\n%s", err, d.Bytes())
	}
	// an empty item is not written
	d = doc(t, oneLine)
	_, err = Update(d, Request{Where: []query.Cond{w("Id", "eq", "1")}, Append: map[string]any{"Tags": " "}}, env())
	mustErr(t, err, "append to Tags needs at least one value")
	if _, err := Insert(d, Request{Record: map[string]any{"Id": "9", "Tags": []any{"a", " "}}}, env()); err != nil || !strings.Contains(string(d.Bytes()), "Id: 9\nTags: a\n") {
		t.Fatalf("blank item dropped on insert: %v\n%s", err, d.Bytes())
	}
	// set and upsert over lines repeated by hand (CA-6)
	d = doc(t, strings.Replace(oneLine, "Tags: a, b", "Tags: a\nTags: b", 1))
	if _, err := Upsert(d, Request{Record: map[string]any{"Id": "1", "Tags": []any{"c", "d"}}}, env()); err != nil || !strings.Contains(string(d.Bytes()), "Id: 1\nTags: c, d\n") {
		t.Fatalf("upsert over repeated lines: %v\n%s", err, d.Bytes())
	}
	// separator declared twice: warning; tab before the separator works
	rep, _ = Validate(doc(t, "%rec: N\n%agentrec_list: X ,\n%agentrec_list: X ;\n\nX: a; b\n"), Env{})
	if !strings.Contains(rep, "declared twice with different separators") {
		t.Fatalf("duplicate declaration:\n%s", rep)
	}
	if out, _ := Query(doc(t, "%rec: N\n%agentrec_list: X\t;\n\nX: a; b\n"), Request{Format: "json"}, env()); !strings.Contains(strings.Join(strings.Fields(out), ""), `"X":["a","b"]`) {
		t.Fatalf("tab before separator:\n%s", out)
	}
	// aggregate over a one-line list with a per-item type
	d = doc(t, "%rec: N\n%agentrec_list: V ,\n%agentrec_type: V int\n\nV: 1, 2\n\nV: 5\n")
	if out, _ := Aggregate(d, Request{Metrics: []string{"sum:V", "max:V"}}, env()); out != "N[1]{sum(V)|max(V)}\n8|5\n" {
		t.Fatalf("aggregate items: %q", out)
	}
}

func TestSplitItems(t *testing.T) { // ajustes-do-piloto RN-1, RN-2, CA-1, CA-2
	d := doc(t, "%rec: A\n%key: Id\n%agentrec_list: Testes ,\n\nId: a1\nTestes: C7\n\n%rec: B\n%key: Id\n\nId: b1\nTags: x\nTags: y\n")
	mustOK := func(_ string, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	mustOK(Upsert(d, Request{Type: "A", Record: map[string]any{"Id": "a1", "Testes": "C1,C2"}}, env()))
	if !strings.Contains(string(d.Bytes()), "Id: a1\nTestes: C1, C2\n") {
		t.Fatalf("upsert split:\n%s", d.Bytes())
	}
	mustOK(Update(d, Request{Type: "A", Where: []query.Cond{w("Id", "eq", "a1")}, Append: map[string]any{"Testes": []any{"C3, C4"}}}, env()))
	if !strings.Contains(string(d.Bytes()), "Testes: C1, C2, C3, C4\n") {
		t.Fatalf("append split:\n%s", d.Bytes())
	}
	// a repeated-style list keeps the value as one item
	mustOK(Update(d, Request{Type: "B", Where: []query.Cond{w("Id", "eq", "b1")}, Append: map[string]any{"Tags": "a,b"}}, env()))
	if !strings.Contains(string(d.Bytes()), "Tags: y\nTags: a,b\n") {
		t.Fatalf("repeated style:\n%s", d.Bytes())
	}
}
