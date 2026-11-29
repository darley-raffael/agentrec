package ops

import (
	"strings"
	"testing"

	"github.com/darley-raffael/agentrec/internal/query"
)

const derived = `%agentrec 1
%type Leitura
%key Id

%field Id line
%field Item line
  derive: Id ^([^@]+)@
%field Num int
  derive: Id @(\d+)h
%field Idade int

Id: C7@3h
Idade: 3

Id: C7@23h
Idade: 23

Id: C8@48h
Idade: 48

Id: C8@9h
Idade: 9

Id: semarroba
Idade: 1
`

func TestDerivedField(t *testing.T) { // derivados-e-formatos RN-1 to RN-5
	d := doc(t, derived)
	q := func(req Request) string {
		t.Helper()
		out, err := Query(d, req, env())
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	// CA-1: filter and projection; not shown when not projected
	if got := q(Request{Where: []query.Cond{w("Item", "in", []any{"C8"})}, Fields: []string{"Id", "Item"}}); got != "Leitura[2]{Id|Item}\nC8@48h|C8\nC8@9h|C8\n" {
		t.Fatalf("filter: %q", got)
	}
	if got := q(Request{Where: []query.Cond{w("Id", "eq", "C7@3h")}}); got != "Leitura[1]{Id|Idade}\nC7@3h|3\n" {
		t.Fatalf("default columns: %q", got)
	}
	// no match: the derived field is missing
	if got := q(Request{Where: []query.Cond{w("Item", "missing", nil)}, Fields: []string{"Id"}}); got != "Leitura[1]{Id}\nsemarroba\n" {
		t.Fatalf("missing: %q", got)
	}
	// CA-2: group_by and nearest/per
	agg, err := Aggregate(d, Request{GroupBy: []string{"Item"}}, env())
	if err != nil || agg != "Leitura[3]{Item|count}\nC7|2\nC8|2\n|1\n" {
		t.Fatalf("aggregate: %q %v", agg, err)
	}
	if got := q(Request{Nearest: "Idade=24", Per: []string{"Item"}, Where: []query.Cond{w("Item", "present", nil)}, Fields: []string{"Id"}}); got != "Leitura[2]{Id}\nC7@23h\nC8@9h\n" {
		t.Fatalf("nearest per derived: %q", got)
	}
	// CA-4: typed derived field sorts numerically
	if got := q(Request{Sort: "-Num", Fields: []string{"Id"}, Limit: 2}); got != "Leitura[2/5]{Id}\nC8@48h\nC7@23h\n" {
		t.Fatalf("sort: %q", got)
	}
	// rec and json with projection
	if got := q(Request{Where: []query.Cond{w("Id", "eq", "C7@3h")}, Fields: []string{"Id", "Item"}, Format: "rec"}); !strings.Contains(got, "Id: C7@3h\nItem: C7\n") {
		t.Fatalf("rec: %q", got)
	}
	// describe
	if desc := Describe(d, env()); !strings.Contains(desc, "Item (derived from Id by /^([^@]+)@/, not stored") {
		t.Fatalf("describe:\n%s", desc)
	}
	// CA-3: never written; stored by hand is an error
	_, err = Insert(d, Request{Record: map[string]any{"Id": "C9@1h", "Item": "x"}}, env())
	mustErr(t, err, "field Item is derived from Id and cannot be written")
	rep, ok := Validate(doc(t, strings.Replace(derived, "Id: C7@3h\n", "Id: C7@3h\nItem: C7\n", 1)), Env{})
	if ok || !strings.Contains(rep, "field Item: derived from Id and must not be stored; remove it with update --unset Item") {
		t.Fatalf("stored derived:\n%s", rep)
	}
	// the way out: --unset of the stored derived field is allowed
	d2 := doc(t, strings.Replace(derived, "Id: C7@3h\n", "Id: C7@3h\nItem: C7\n", 1))
	if _, err := Update(d2, Request{Where: []query.Cond{w("Id", "eq", "C7@3h")}, Set: map[string]any{"Item": nil}}, env()); err != nil {
		t.Fatalf("unset stored derived: %v", err)
	}
	if rep, ok := Validate(d2, Env{}); !ok {
		t.Fatalf("after unset:\n%s", rep)
	}
	_, err = Update(d2, Request{Where: []query.Cond{w("Id", "eq", "C7@3h")}, Set: map[string]any{"Item": "x"}}, env())
	mustErr(t, err, "cannot be written")
	_, err = Upsert(d2, Request{Record: map[string]any{"Id": "C7@3h", "Item": "x"}}, env())
	mustErr(t, err, "cannot be written")
	// derived from a list (one value per item), derived from derived, typed values
	d3 := doc(t, "%agentrec 1\n%type A\n\n%field T list line\n%field P line\n  derive: T ^(\\w)\n%field Q line\n  derive: P (.)\n%field N int\n  derive: T (\\w+)\n\nT:\n  - ab\n  - cd\n")
	if out, _ := Query(d3, Request{Fields: []string{"P", "Q"}}, env()); out != "A[1]{P|Q}\na;c|a;c\n" {
		t.Fatalf("list source / derived of derived: %q", out)
	}
	rep, _ = Validate(d3, Env{})
	if !strings.Contains(rep, `derived field N: "ab" is not an integer`) {
		t.Fatalf("typed derived:\n%s", rep)
	}
	// a cycle rejects every field in it, deterministically
	for i := 0; i < 5; i++ {
		rep, _ := Validate(doc(t, "%agentrec 1\n\n%field Id line\n%field X line\n  derive: Y a\n%field Y line\n  derive: X a\n\nId: 1\n"), Env{})
		if !strings.Contains(rep, "X is part of a cycle") || !strings.Contains(rep, "Y is part of a cycle") {
			t.Fatalf("cycle:\n%s", rep)
		}
	}
	// invalid regex, self source, unknown source and required are schema errors
	for body, want := range map[string]string{
		"%agentrec 1\n\n%field Id line\n%field X line\n  derive: Id ([\n":         "invalid regex",
		"%agentrec 1\n\n%field Id line\n%field X line\n  derive: X a\n":           "cannot be derived from itself",
		"%agentrec 1\n\n%field Id line\n%field X line\n  derive: Nada a\n":        "derive source Nada is not a declared field",
		"%agentrec 1\n\n%field Id line\n%field X line required\n  derive: Id a\n": "cannot be required",
	} {
		if rep, ok := Validate(doc(t, body), Env{}); ok || !strings.Contains(rep, want) {
			t.Fatalf("want %q:\n%s", want, rep)
		}
	}
}
