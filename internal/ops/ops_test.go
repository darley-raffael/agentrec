package ops

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darley-raffael/agentrec/internal/arec"
	"github.com/darley-raffael/agentrec/internal/query"
)

var fixedNow = time.Date(2026, 11, 27, 15, 4, 5, 0, time.FixedZone("BRT", -3*3600))

func env() Env { return Env{Now: func() time.Time { return fixedNow }, Actor: "agent:test"} }

// envAt is env() for a file at path (type name, references to the same file).
func envAt(path string) Env {
	e := env()
	e.Path = path
	return e
}

func doc(t *testing.T, s string) *arec.Document {
	t.Helper()
	d, err := arec.Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func w(field, op string, v any) query.Cond { return query.Cond{Field: field, Op: op, Value: v} }

func mustErr(t *testing.T, err error, contains string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), contains) {
		t.Fatalf("want error containing %q, got %v", contains, err)
	}
}

const stamp = "@created: 2026-11-27T15:04:05-03:00 agent:test\n"

const tasks = `# tarefas
%agentrec 1
%type Task
%key Id

%field Id line
%field Title text required
%field Status enum
  values:
    pending
    doing
    done
%field Points int
%field Tags list line

Id: t1
Title: Write spec
Status: pending
Points: 3

Id: t2
# feito à mão
Title: Review   spacing kept
Status: done
Points: 5
`

func TestInsertAndCanonical(t *testing.T) { // RN-34
	d := doc(t, tasks)
	_, err := Insert(d, Request{Record: map[string]any{"Id": "t3", "Title": "Code", "Nope": "x"}}, env())
	mustErr(t, err, `unknown field "Nope"`) // only declared fields (RN-17)
	out, err := Insert(d, Request{Record: map[string]any{"Points": 8.0, "Status": "doing", "Title": "Code\nsecond line\n", "Id": "t3", "Tags": []any{"a", "b"}}}, env())
	if err != nil || out != "inserted t3" {
		t.Fatal(out, err)
	}
	want := tasks + "\nId: t3\nTitle: |\n  Code\n  second line\nStatus: doing\nPoints: 8\nTags:\n  - a\n  - b\n" + stamp
	if got := string(d.Bytes()); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestInsertValidation(t *testing.T) {
	d := doc(t, tasks)
	_, err := Insert(d, Request{Record: map[string]any{"Id": "t1", "Title": "x"}}, env())
	mustErr(t, err, `duplicate key "t1"`)
	_, err = Insert(d, Request{Record: map[string]any{"Id": "t9", "Title": "x", "Status": "feito"}}, env())
	mustErr(t, err, `"feito" is not allowed; allowed: pending, doing, done`)
	_, err = Insert(d, Request{Record: map[string]any{"Id": "t9"}}, env())
	mustErr(t, err, "required field is missing")
	_, err = Insert(d, Request{Record: map[string]any{"Title": "no key"}}, env())
	mustErr(t, err, "key field Id is required")
	_, err = Insert(d, Request{Record: map[string]any{"Id": "t9", "Title": "x", "@created": "me"}}, env())
	mustErr(t, err, "set automatically")
	_, err = Insert(d, Request{Record: map[string]any{"Id": "t9", "Title": "x"}}, Env{})
	mustErr(t, err, "actor is required")
	_, err = Insert(d, Request{Record: map[string]any{"Id": "t9", "Title": "x"}}, Env{Actor: "agent x"})
	mustErr(t, err, "cannot contain spaces") // RN-33
	_, err = Insert(d, Request{Record: map[string]any{"Id": "t9", "Title": "a\n  "}}, env())
	mustErr(t, err, "cannot end with an empty line")
	_, err = Insert(d, Request{Record: map[string]any{"Id": "t9", "Title": "x", "Tags": []any{"um\ndois"}}}, env())
	mustErr(t, err, "a list item cannot contain a line break")
	_, err = Insert(d, Request{Record: map[string]any{"Id": "t9", "Title": "x", "Points": []any{"1", "2"}}}, env())
	mustErr(t, err, "field Points takes one value")
	_, err = Insert(d, Request{Record: map[string]any{"Id": "t9", "Title": "x", "Tags": []any{[]any{"a"}}}}, env())
	mustErr(t, err, "field Tags: list items must be text")
	_, err = Insert(d, Request{Record: map[string]any{"Id": "t9", "Title": "x", "Tags": []any{map[string]any{"a": "b"}}}}, env())
	mustErr(t, err, "no nested lists or lists of objects")
	_, err = Update(d, Request{Where: []query.Cond{w("Id", "eq", "t1")}, Append: map[string]any{"Points": "1"}}, env())
	mustErr(t, err, "append needs a list field; Points is not a list")
	if string(d.Bytes()) != tasks {
		t.Fatal("failed inserts must not change the document")
	}
}

func TestAuto(t *testing.T) { // RN-23
	d := doc(t, "%agentrec 1\n%key Id\n\n%field Id int\n  auto:\n%field U uuid\n  auto: true\n%field D date\n  auto:\n%field Text line\n\nId: 7\nU: 123e4567-e89b-12d3-a456-426614174000\n")
	if _, err := Insert(d, Request{Record: map[string]any{"Text": "x"}}, env()); err != nil {
		t.Fatal(err)
	}
	r := d.Records()[1]
	id, _ := r.Get("Id")
	u, _ := r.Get("U")
	day, _ := r.Get("D")
	if id != "8" || len(u) != 36 || day != "2026-11-27" {
		t.Fatalf("auto values: Id=%q U=%q D=%q", id, u, day)
	}
}

func TestUpdate(t *testing.T) {
	d := doc(t, tasks)
	_, err := Update(d, Request{Where: []query.Cond{w("Status", "eq", "pending")}, Set: map[string]any{"Status": "doing"}, Append: map[string]any{"Tags": nil}}, env())
	mustErr(t, err, "append to Tags needs at least one value")
	out, err := Update(d, Request{Where: []query.Cond{w("Status", "eq", "pending")}, Set: map[string]any{"Status": "doing"}}, env())
	if err != nil || out != "1 record updated: t1" {
		t.Fatal(out, err)
	}
	got := string(d.Bytes())
	// only t1 changes; t2 keeps its comment and manual spacing
	want := strings.Replace(tasks, "Status: pending\nPoints: 3\n", "Status: doing\nPoints: 3\n@updated: 2026-11-27T15:04:05-03:00 agent:test\n", 1)
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestUpdateRules(t *testing.T) {
	d := doc(t, tasks)
	_, err := Update(d, Request{Set: map[string]any{"Status": "done"}}, env())
	mustErr(t, err, "at least one condition")
	_, err = Delete(d, Request{}, env())
	mustErr(t, err, "at least one condition")
	_, err = Update(d, Request{Where: []query.Cond{w("Id", "eq", "t1")}, Set: map[string]any{"Tags": "x"}, Append: map[string]any{"Tags": "y"}}, env())
	mustErr(t, err, "use set OR append")
	// one violating record => nothing changes
	_, err = Update(d, Request{Where: []query.Cond{w("Points", "gt", 0)}, Set: map[string]any{"Title": nil}}, env())
	mustErr(t, err, "nothing was written")
	if string(d.Bytes()) != tasks {
		t.Fatal("document changed after a rejected update")
	}
	out, err := Update(d, Request{Where: []query.Cond{w("Id", "eq", "zz")}, Set: map[string]any{"Title": "x"}}, env())
	if err != nil || out != "0 records updated" {
		t.Fatal(out, err)
	}
}

func TestAppendCreatesList(t *testing.T) {
	d := doc(t, "%agentrec 1\n\nId: f1\nText: a\n\nId: f2\nTags:\n  - x\n")
	if _, err := Update(d, Request{Where: []query.Cond{w("Id", "eq", "f1")}, Append: map[string]any{"Tags": "infra,dados"}}, env()); err != nil {
		t.Fatal(err)
	}
	if got := d.Records()[0].GetAll("Tags"); len(got) != 2 || got[1] != "dados" {
		t.Fatalf("got %v", got)
	}
	d = doc(t, tasks)
	if _, err := Update(d, Request{Where: []query.Cond{w("Id", "eq", "t1")}, Append: map[string]any{"Tags": []any{"a, b"}}}, env()); err != nil {
		t.Fatal(err)
	}
	if got := d.Records()[0].GetAll("Tags"); len(got) != 1 || got[0] != "a, b" { // a JSON array is not split (RN-22)
		t.Fatalf("got %v", got)
	}
}

const people = "%agentrec 1\n%key Id\n\n%field Id line\n%field Pai ref\n  record: p.arec\n\nId: a\n\nId: b\n\nId: c\nPai: a\n"

func TestDelete(t *testing.T) {
	d := doc(t, people)
	e := envAt(filepath.Join(t.TempDir(), "p.arec"))
	_, err := Delete(d, Request{Where: []query.Cond{w("Id", "eq", "a")}}, e)
	mustErr(t, err, `"a" does not exist in p.arec`) // would break a reference
	out, err := Delete(d, Request{Where: []query.Cond{w("Id", "eq", "b")}}, e)
	if err != nil || out != "1 record deleted: b" {
		t.Fatal(out, err)
	}
	if got := string(d.Bytes()); got != strings.Replace(people, "Id: b\n\n", "", 1) {
		t.Fatalf("got %q", got)
	}
	_, err = Insert(d, Request{Record: map[string]any{"Id": "d", "Pai": "zz"}}, e)
	mustErr(t, err, `"zz" does not exist in p.arec`)
}

func TestTypeFromFileName(t *testing.T) { // RN-2
	d := doc(t, "%agentrec 1\n\nA: 1\n")
	if out, err := Query(d, Request{}, envAt("dados/notas.arec")); err != nil || out != "notas[1]{A}\n1\n" {
		t.Fatalf("%q %v", out, err)
	}
	if n, err := Count(doc(t, "%agentrec 1\n"), Request{}, env()); err != nil || n != "0" {
		t.Fatal(n, err)
	}
}

func TestQueryFormatsAndSort(t *testing.T) { // RN-27, CA-10
	d := doc(t, "%agentrec 1\n%type F\n%key Id\n%sort Created\n\nId: b\nCreated: 2026-02-01\n\nId: a\nCreated: 2026-01-01\nNote: x|y\n")
	out, err := Query(d, Request{}, env()) // default sort from %sort
	if err != nil || out != "F[2]{Id|Created|Note}\na|2026-01-01|x\\|y\nb|2026-02-01|\n" {
		t.Fatalf("%q %v", out, err)
	}
	d2 := doc(t, strings.Replace(string(d.Bytes()), "%sort Created", "%sort -Created", 1))
	if out, _ := Query(d2, Request{Fields: []string{"Id"}}, env()); out != "F[2]{Id}\nb\na\n" {
		t.Fatalf("descending %%sort: %q", out)
	}
	out, _ = Query(d, Request{Sort: "-Id", Limit: 1, Fields: []string{"Id"}}, env())
	if out != "F[1/2]{Id}\nb\n" {
		t.Fatalf("%q", out)
	}
	_, err = Query(d, Request{Fields: []string{"Nope"}}, env())
	mustErr(t, err, `unknown field "Nope"`)
	out, _ = Query(d, Request{Format: "json", Where: []query.Cond{w("Id", "eq", "a")}}, env())
	if !strings.Contains(out, `"Note": "x|y"`) {
		t.Fatalf("%s", out)
	}
}

const facts = `%agentrec 1
%type Fact
%key Id

%field Id line
%field Text line
%field Sub list ref
  record: f.arec
  role: supersedes
%field Expires datetime
  role: expires

Id: f1
Text: old

Id: f2
Text: new
Sub:
  - f1

Id: f3
Text: temporary
Expires: 2026-11-26T10:00:00-03:00

Id: f4
Text: still valid
Expires: 2026-11-28T10:00:00-03:00
`

func TestExpiresAndSupersedes(t *testing.T) { // RN-30, CA-12
	d := doc(t, facts)
	e := envAt("dir/f.arec")
	count := func(r Request) string {
		n, err := Count(d, r, e)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if got := count(Request{}); got != "2" {
		t.Fatalf("active = %s, want 2 (f2, f4)", got)
	}
	if got := count(Request{IncludeExpired: true}); got != "3" {
		t.Fatal(got)
	}
	if got := count(Request{IncludeExpired: true, IncludeSuperseded: true}); got != "4" {
		t.Fatal(got)
	}
	_, err := Update(d, Request{Where: []query.Cond{w("Id", "eq", "f1")}, Set: map[string]any{"Sub": "f2"}, IncludeSuperseded: true}, e)
	mustErr(t, err, "supersedes cycle")
	_, err = Insert(d, Request{Record: map[string]any{"Id": "f5", "Expires": "2026-12-31"}}, e)
	mustErr(t, err, "time zone")
}

func TestProvenanceNeedsNoDeclaration(t *testing.T) { // RN-31 (no %allowed to update)
	d := doc(t, tasks)
	if _, err := Insert(d, Request{Record: map[string]any{"Id": "t3", "Title": "b"}}, env()); err != nil {
		t.Fatal(err)
	}
	if rep, ok := Validate(d, Env{}); !ok {
		t.Fatal(rep)
	}
	if !strings.HasPrefix(string(d.Bytes()), tasks) {
		t.Fatal("the header must not change")
	}
}

func TestNewFile(t *testing.T) { // RN-17
	d := arec.New()
	if _, err := Insert(d, Request{Record: map[string]any{"Text": "hi", "Tags": []any{"a", "b"}}}, env()); err != nil {
		t.Fatal(err)
	}
	if got := string(d.Bytes()); got != "%agentrec 1\n\nTags:\n  - a\n  - b\nText: hi\n"+stamp {
		t.Fatalf("%q", got)
	}
	if !strings.Contains(Describe(arec.New(), env()), "No fields yet") {
		t.Fatal("describe of empty file")
	}
}

func TestHandEditedInvalidDoesNotBlock(t *testing.T) {
	d := doc(t, "%agentrec 1\n%type T\n%key Id\n\n%field Id line\n%field Title line required\n\nId: 1\n\nId: 2\nTitle: ok\n")
	if _, err := Update(d, Request{Where: []query.Cond{w("Id", "eq", "2")}, Set: map[string]any{"Title": "changed"}}, env()); err != nil {
		t.Fatalf("pre-existing error in another record must not block: %v", err)
	}
	rep, ok := Validate(d, Env{})
	if ok || !strings.Contains(rep, "line 8: T 1: field Title: required field is missing") {
		t.Fatal(rep)
	}
}

func TestDescribeMemoria(t *testing.T) { // describe stays short
	data, err := os.ReadFile("../../testdata/memoria.arec")
	if err != nil {
		t.Fatal(err)
	}
	out := Describe(doc(t, string(data)), env())
	for _, want := range []string{"Type Fato: 50 records, key Id.", "Fonte (enum: usuario, agente, ferramenta", "Tags (list of line; in 27 of 50"} {
		if !strings.Contains(out, want) {
			t.Errorf("describe misses %q:\n%s", want, out)
		}
	}
	if words := len(strings.Fields(out)); words > 200 {
		t.Errorf("describe too long: %d words", words)
	}
}

func TestReviewFixes(t *testing.T) {
	e := envAt("dir/f.arec")
	// a list of superseded records: every value checked (existence and cycles)
	d := doc(t, strings.Replace(facts, "Id: f1\nText: old\n", "Id: f1\nText: old\nSub:\n  - f4\n  - f2\n", 1))
	if rep, ok := Validate(d, e); ok || !strings.Contains(rep, "cycle") {
		t.Fatalf("cycle through second value not found:\n%s", rep)
	}
	d = doc(t, facts)
	_, err := Update(d, Request{Where: []query.Cond{w("Id", "eq", "f2")}, Append: map[string]any{"Sub": "f2"}}, e)
	mustErr(t, err, "cannot supersede itself")
	_, err = Update(d, Request{Where: []query.Cond{w("Id", "eq", "f2")}, Append: map[string]any{"Sub": "nope"}}, e)
	mustErr(t, err, `"nope" does not exist`)

	// hidden records are explained on writes
	out, err := Delete(d, Request{Where: []query.Cond{w("Id", "eq", "f1")}}, e)
	if err != nil || !strings.Contains(out, "0 records deleted (1 more matching records are expired or superseded") {
		t.Fatalf("%q %v", out, err)
	}

	// an expired replacement no longer hides the old record
	d = doc(t, strings.Replace(facts, "Sub:\n  - f1\n", "Sub:\n  - f1\nExpires: 2020-01-01T00:00:00Z\n", 1))
	if n, _ := Count(d, Request{Where: []query.Cond{w("Id", "in", []any{"f1", "f2"})}}, e); n != "1" {
		t.Fatalf("count = %s, want 1 (f1 visible again)", n)
	}

	// a file without %field accepts new fields, even with %key
	d = doc(t, "%agentrec 1\n\nId: 1\nA: x\n")
	if _, err := Insert(d, Request{Record: map[string]any{"Id": "2", "New": "y"}}, env()); err != nil {
		t.Fatal(err)
	}
	d = doc(t, "%agentrec 1\n%key Id\n")
	if _, err := Insert(d, Request{Record: map[string]any{"Id": "1", "Text": "y"}}, env()); err != nil {
		t.Fatal(err)
	}
}

func TestOneOfTenViolates(t *testing.T) { // all or nothing
	var sb strings.Builder
	sb.WriteString("%agentrec 1\n%key Id\n\n%field Id line\n%field Extra line unique\n")
	for i := 1; i <= 10; i++ {
		fmt.Fprintf(&sb, "\nId: %d\n", i)
		if i == 10 {
			sb.WriteString("Extra: 1\n")
		}
	}
	d := doc(t, sb.String())
	before := string(d.Bytes())
	_, err := Update(d, Request{Where: []query.Cond{w("Id", "nin", []any{"10"})}, Set: map[string]any{"Extra": "1"}}, env())
	mustErr(t, err, "nothing was written")
	if string(d.Bytes()) != before {
		t.Fatal("no record may change")
	}
}

func TestDecimalComma(t *testing.T) { // RN-19, CA-7
	d := doc(t, "%agentrec 1\n%key Id\n\n%field Id line\n%field V decimal\n%field L list decimal\n%field D date\n")
	if _, err := Insert(d, Request{Record: map[string]any{"Id": "a", "V": "72,6", "L": "1,5"}}, env()); err != nil {
		t.Fatal(err)
	}
	if got := string(d.Bytes()); !strings.Contains(got, "V: 72.6\nL:\n  - 1\n  - 5\n") {
		t.Fatalf("%s", got)
	}
	if n, _ := Count(d, Request{Where: []query.Cond{w("V", "gt", "72,5")}}, env()); n != "1" {
		t.Fatalf("count %s", n)
	}
	_, err := Insert(d, Request{Record: map[string]any{"Id": "b", "D": "27/11/2026"}}, env())
	mustErr(t, err, "is not a date; use YYYY-MM-DD")
}

func TestEnumNFC(t *testing.T) { // RN-16, CA-14
	d := doc(t, "%agentrec 1\n%key Id\n\n%field Id line\n%field Area enum\n  values:\n    interação\n    camera\n")
	nfd := "interac\u0327a\u0303o"
	if _, err := Insert(d, Request{Record: map[string]any{"Id": "a", "Area": nfd}}, env()); err != nil {
		t.Fatal(err)
	}
	if got := string(d.Bytes()); !strings.Contains(got, "Area: interação\n") {
		t.Fatalf("stored in NFC: %q", got)
	}
	if n, _ := Count(d, Request{Where: []query.Cond{w("Area", "eq", nfd)}}, env()); n != "1" {
		t.Fatalf("count %s", n)
	}
}

func TestUpsert(t *testing.T) {
	d := doc(t, tasks)
	out, err := Upsert(d, Request{Record: map[string]any{"Id": "t9", "Title": "New", "Status": "doing"}}, env())
	if err != nil || out != "inserted t9" {
		t.Fatalf("create: %q %v", out, err)
	}
	if !strings.Contains(string(d.Bytes()), "Id: t9\nTitle: New\nStatus: doing\n"+stamp) {
		t.Fatalf("created record:\n%s", d.Bytes())
	}
	out, err = Upsert(d, Request{Record: map[string]any{"Id": "t1", "Status": "done"}}, env())
	if err != nil || out != "updated t1" {
		t.Fatalf("change: %q %v", out, err)
	}
	want := "Id: t1\nTitle: Write spec\nStatus: done\nPoints: 3\n@updated: 2026-11-27T15:04:05-03:00 agent:test\n"
	if !strings.Contains(string(d.Bytes()), want) {
		t.Fatalf("changed record:\n%s", d.Bytes())
	}
	before := string(d.Bytes())
	_, err = Upsert(d, Request{Record: map[string]any{"Id": "t1"}}, env())
	mustErr(t, err, "nothing to change")
	_, err = Upsert(d, Request{Record: map[string]any{"Id": "t1", "Status": "feito"}}, env())
	mustErr(t, err, `"feito" is not allowed`)
	_, err = Upsert(d, Request{Record: map[string]any{"Id": "t1", "Nope": "x"}}, env())
	mustErr(t, err, `unknown field "Nope"`)
	_, err = Upsert(d, Request{Record: map[string]any{"Id": "t1", "Status": "done"}}, Env{})
	mustErr(t, err, "actor is required")
	_, err = Upsert(d, Request{Record: map[string]any{"Id": "t8", "Status": "done"}}, env())
	mustErr(t, err, "required field is missing") // creation follows insert rules
	_, err = Upsert(d, Request{Record: map[string]any{"Title": "no key"}}, env())
	mustErr(t, err, "exactly one value for the key field Id")
	_, err = Upsert(d, Request{Record: map[string]any{"Id": []any{"a", "b"}, "Title": "x"}}, env())
	mustErr(t, err, "field Id takes one value")
	if string(d.Bytes()) != before {
		t.Fatal("failed upserts must not change the document")
	}
}

func TestUpsertEdges(t *testing.T) {
	// a sent list replaces the whole list; null removes the field
	d := doc(t, "%agentrec 1\n%key Id\n\nId: x1\nTags:\n  - a\n  - b\nObs: o\n")
	if out, err := Upsert(d, Request{Record: map[string]any{"Id": "x1", "Tags": []any{"c"}, "Obs": nil}}, env()); err != nil || out != "updated x1" {
		t.Fatalf("%q %v", out, err)
	}
	if got := string(d.Bytes()); !strings.Contains(got, "Id: x1\nTags:\n  - c\n@updated") || strings.Contains(got, "Obs") {
		t.Fatalf("list/unset:\n%s", got)
	}
	// no %key; auto does not make up the key
	_, err := Upsert(doc(t, "%agentrec 1\n\nA: 1\n"), Request{Record: map[string]any{"A": "2"}}, env())
	mustErr(t, err, "has no %key")
	_, err = Upsert(doc(t, "%agentrec 1\n%key Id\n\n%field Id int\n  auto:\n%field Obs line\n\nId: 1\nObs: o\n"), Request{Record: map[string]any{"Obs": "p"}}, env())
	mustErr(t, err, "exactly one value for the key field Id")
	// the key is normalized by its type before the lookup
	num := "%agentrec 1\n%key Id\n\n%field Id int\n%field Obs line\n%field Expires datetime\n  role: expires\n\n"
	d = doc(t, num+"Id: 7\nObs: o\n")
	for _, k := range []any{"07", 7.0} {
		if out, err := Upsert(d, Request{Record: map[string]any{"Id": k, "Obs": "p"}}, env()); err != nil || out != "updated 7" {
			t.Fatalf("key %v: %q %v", k, out, err)
		}
	}
	// a key stored as 01 by hand is found by 1
	d = doc(t, num+"Id: 01\nObs: o\n")
	if out, err := Upsert(d, Request{Record: map[string]any{"Id": "1", "Obs": "p"}}, env()); err != nil || out != "updated 1" {
		t.Fatalf("hand-written key: %q %v", out, err)
	}
	if got := string(d.Bytes()); strings.Count(got, "Id:") != 1 || !strings.Contains(got, "Id: 01\nObs: p") {
		t.Fatalf("hand-written key:\n%s", got)
	}
	_, err = Insert(d, Request{Record: map[string]any{"Id": "1.0", "Obs": "x"}}, env())
	mustErr(t, err, "duplicate key")
	// an expired record is found and changed, not duplicated
	d = doc(t, num+"Id: 1\nObs: o\nExpires: 2020-01-01T00:00:00-03:00\n")
	out, err := Upsert(d, Request{Record: map[string]any{"Id": "1", "Obs": "p"}}, env())
	if err != nil || out != "updated 1 (it was expired or superseded and stays hidden)" {
		t.Fatalf("%q %v", out, err)
	}
	if got := string(d.Bytes()); strings.Count(got, "Id: 1") != 1 || !strings.Contains(got, "Obs: p") {
		t.Fatalf("expired:\n%s", got)
	}
	// a superseded record too
	d = doc(t, facts)
	out, err = Upsert(d, Request{Record: map[string]any{"Id": "f1", "Text": "p"}}, envAt("f.arec"))
	if err != nil || out != "updated f1 (it was expired or superseded and stays hidden)" {
		t.Fatalf("superseded: %q %v", out, err)
	}
}

func TestSupersedesNumericKey(t *testing.T) {
	d := doc(t, "%agentrec 1\n%type F\n%key Id\n\n%field Id int\n%field T line\n%field Sub ref\n  record: f.arec\n  role: supersedes\n\nId: 01\nT: old\n\nId: 2\nSub: 01\n")
	e := envAt("f.arec")
	if rep, ok := Validate(d, e); !ok {
		t.Fatalf("supersedes 01 must resolve:\n%s", rep)
	}
	if out, _ := Query(d, Request{Fields: []string{"Id"}}, e); out != "F[1]{Id}\n2\n" {
		t.Fatalf("01 must be hidden: %q", out)
	}
	if _, err := Insert(d, Request{Record: map[string]any{"Id": "3", "Sub": "1"}}, e); err != nil {
		t.Fatal(err)
	}
}

func TestReviewOfTheFormat(t *testing.T) {
	// a record with syntax errors is not rewritten: its broken lines would be lost
	d := doc(t, "%agentrec 1\n%key k\n\n%field k line\n%field o line\n%field t text\n\nk: a\nt: |\n\tcom tab\no: 1\n")
	_, err := Update(d, Request{Where: []query.Cond{w("k", "eq", "a")}, Set: map[string]any{"o": "2"}}, env())
	mustErr(t, err, "the record at line 8 has syntax errors")
	// declared lists: one-line form and empty items are fixed when the record is written
	d = doc(t, "%agentrec 1\n%key k\n\n%field k line\n%field o line\n%field l list line\n%field n list int\n  auto:\n\nk: a\nl: x\n\nk: b\nl:\n  - p\n  -\n  - q\n")
	for _, k := range []string{"a", "b"} {
		if _, err := Update(d, Request{Where: []query.Cond{w("k", "eq", k)}, Set: map[string]any{"o": "z"}}, env()); err != nil {
			t.Fatal(err)
		}
	}
	got := string(d.Bytes())
	if !strings.Contains(got, "k: a\no: z\nl:\n  - x\n") || !strings.Contains(got, "k: b\no: z\nl:\n  - p\n  - q\n") {
		t.Fatalf("lists:\n%s", got)
	}
	// auto on a list field writes a list
	if _, err := Insert(d, Request{Record: map[string]any{"k": "c"}}, env()); err != nil || !strings.Contains(string(d.Bytes()), "k: c\nn:\n  - 1\n") {
		t.Fatalf("auto list: %v\n%s", err, d.Bytes())
	}
	// a value that is not a path is refused even with broken: warn
	d = doc(t, "%agentrec 1\n%key k\n\n%field k line\n%field o ref\n  file: notas/{}.md\n  broken: warn\n\nk: a\n")
	_, err = Update(d, Request{Where: []query.Cond{w("k", "eq", "a")}, Set: map[string]any{"o": "../x"}}, envAt(filepath.Join(t.TempDir(), "a.arec")))
	mustErr(t, err, `"../x" leaves the folder of the pattern`)
	// an unreadable record target is "not checked", not an error, even with a file target
	d = doc(t, "%agentrec 1\n%key k\n\n%field k line\n%field o ref\n  record: sumiu.arec\n  file: notas/{}.md\n\nk: a\no: talvez\n")
	if rep, ok := Validate(d, fileEnv(filepath.Join(t.TempDir(), "a.arec"))); !ok || !strings.Contains(rep, "references not checked: sumiu.arec") {
		t.Fatalf("unchecked target:\n%s", rep)
	}
}

func TestBOMKept(t *testing.T) {
	d := doc(t, "\ufeff%agentrec 1\n\nA: 1\n")
	if _, err := Insert(d, Request{Record: map[string]any{"A": "2"}}, env()); err != nil {
		t.Fatal(err)
	}
	if got := string(d.Bytes()); !strings.HasPrefix(got, "\ufeff%agentrec 1\n\nA: 1\n\nA: 2\n") {
		t.Fatalf("%q", got)
	}
}
