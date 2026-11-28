package ops

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darley-raffael/agentrec/internal/query"
	"github.com/darley-raffael/agentrec/internal/rec"
)

var fixedNow = time.Date(2026, 11, 27, 15, 4, 5, 0, time.FixedZone("BRT", -3*3600))

func env() Env { return Env{Now: func() time.Time { return fixedNow }, Actor: "agent:test"} }

func doc(t *testing.T, s string) *rec.Document {
	t.Helper()
	d, err := rec.Parse([]byte(s))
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

const tasks = `# tarefas
%rec: Task
%key: Id
%type: Status enum pending doing done
%type: Points int
%mandatory: Title

Id: t1
Title: Write spec
Status: pending
Points: 3

Id: t2
Title: Review   spacing kept
Status: done
Points: 5
`

func TestInsertAndCanonical(t *testing.T) {
	d := doc(t, tasks)
	out, err := Insert(d, Request{Record: map[string]any{"Id": "t3", "Title": "Code", "Status": "doing", "Points": 8.0, "Tags": []any{"a", "b"}}}, env())
	mustErr(t, err, `unknown field "Tags"`) // closed schema: Tags is not known
	_ = out
	out, err = Insert(d, Request{Record: map[string]any{"Points": 8.0, "Status": "doing", "Title": "Code\nsecond line", "Id": "t3"}}, env())
	if err != nil || out != "inserted t3" {
		t.Fatal(out, err)
	}
	want := tasks + "\nId: t3\nTitle: Code\n+ second line\nStatus: doing\nPoints: 8\nCreated_by: agent:test\nCreated_at: 2026-11-27T15:04:05-03:00\n"
	if got := string(d.Bytes()); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestInsertValidation(t *testing.T) {
	d := doc(t, tasks)
	_, err := Insert(d, Request{Record: map[string]any{"Id": "t1", "Title": "x"}}, env())
	mustErr(t, err, `duplicate key "t1"`)
	_, err = Insert(d, Request{Record: map[string]any{"Id": "t9", "Title": "x", "Status": "feito"}}, env())
	mustErr(t, err, `"feito" is not allowed; allowed: pending, doing, done`) // CA-5
	_, err = Insert(d, Request{Record: map[string]any{"Id": "t9"}}, env())
	mustErr(t, err, "mandatory field is missing")
	_, err = Insert(d, Request{Record: map[string]any{"Title": "no key"}}, env())
	mustErr(t, err, "key field Id is required")
	_, err = Insert(d, Request{Record: map[string]any{"Id": "t9", "Title": "x", "Created_by": "me"}}, env())
	mustErr(t, err, "set automatically")
	_, err = Insert(d, Request{Record: map[string]any{"Id": "t9", "Title": "x"}}, Env{})
	mustErr(t, err, "actor is required") // CA-14
	_, err = Insert(d, Request{Record: map[string]any{"Id": "t9", "Title": "ends with \\"}}, env())
	mustErr(t, err, "backslash")
	_, err = Insert(d, Request{Record: map[string]any{"Id": "t9", "Title": "x", "Points": []any{[]any{"a"}}}}, env())
	mustErr(t, err, "field Points: list items must be text")
	_, err = Insert(d, Request{Record: map[string]any{"Id": "t9", "Title": "x", "Points": []any{map[string]any{"a": "b"}}}}, env())
	mustErr(t, err, "no nested lists or lists of objects")
	_, err = Update(d, Request{Where: []query.Cond{w("Id", "eq", "t1")}, Append: map[string]any{"Points": []any{[]any{"a"}}}}, env())
	mustErr(t, err, "field Points: list items must be text")
	if string(d.Bytes()) != tasks {
		t.Fatal("failed inserts must not change the document")
	}
}

func TestAuto(t *testing.T) { // CA-22
	d := doc(t, "%rec: N\n%key: Id\n%type: Id int\n%auto: Id\n%type: U uuid\n%auto: U\n%type: Text line\n\nId: 7\nU: 123e4567-e89b-12d3-a456-426614174000\n")
	if _, err := Insert(d, Request{Record: map[string]any{"Text": "x"}}, env()); err != nil {
		t.Fatal(err)
	}
	r := d.Sets()[0].Records[1]
	id, _ := r.Get("Id")
	u, _ := r.Get("U")
	if id != "8" || len(u) != 36 {
		t.Fatalf("auto values: Id=%q U=%q", id, u)
	}
}

func TestUpdate(t *testing.T) {
	d := doc(t, tasks)
	out, err := Update(d, Request{Where: []query.Cond{w("Status", "eq", "pending")}, Set: map[string]any{"Status": "doing"}, Append: map[string]any{"Points": nil}}, env())
	mustErr(t, err, "append to Points needs at least one value")
	out, err = Update(d, Request{Where: []query.Cond{w("Status", "eq", "pending")}, Set: map[string]any{"Status": "doing"}}, env())
	if err != nil || out != "1 record updated: t1" {
		t.Fatal(out, err)
	}
	got := string(d.Bytes())
	// CA-3: only t1's lines change; t2 keeps its manual spacing
	want := strings.Replace(tasks, "Status: pending\nPoints: 3\n", "Status: doing\nPoints: 3\nUpdated_by: agent:test\nUpdated_at: 2026-11-27T15:04:05-03:00\n", 1)
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestUpdateRules(t *testing.T) {
	d := doc(t, tasks)
	_, err := Update(d, Request{Set: map[string]any{"Status": "done"}}, env())
	mustErr(t, err, "at least one condition") // CA-12
	_, err = Delete(d, Request{}, env())
	mustErr(t, err, "at least one condition")
	_, err = Update(d, Request{Where: []query.Cond{w("Id", "eq", "t1")}, Set: map[string]any{"Title": "x"}, Append: map[string]any{"Title": "y"}}, env())
	mustErr(t, err, "use set OR append") // CA-11
	// CA-6: one violating record => nothing changes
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

func TestAppendCreatesList(t *testing.T) { // CA-11
	d := doc(t, "%rec: F\n%key: Id\n\nId: f1\nText: a\n\nId: f2\nTags: x\n")
	if _, err := Update(d, Request{Where: []query.Cond{w("Id", "eq", "f1")}, Append: map[string]any{"Tags": "infra"}}, env()); err != nil {
		t.Fatal(err)
	}
	if got := d.Sets()[0].Records[0].GetAll("Tags"); len(got) != 1 || got[0] != "infra" {
		t.Fatalf("got %v", got)
	}
}

func TestDelete(t *testing.T) {
	d := doc(t, "%rec: P\n%key: Id\n\nId: a\n\nId: b\n\n%rec: L\n%type: Who rec P\n\nWho: a\n")
	_, err := Delete(d, Request{Type: "P", Where: []query.Cond{w("Id", "eq", "a")}}, env())
	mustErr(t, err, `P "a" does not exist`) // would break a reference
	out, err := Delete(d, Request{Type: "P", Where: []query.Cond{w("Id", "eq", "b")}}, env())
	if err != nil || out != "1 record deleted: b" {
		t.Fatal(out, err)
	}
	if got := string(d.Bytes()); got != "%rec: P\n%key: Id\n\nId: a\n\n%rec: L\n%type: Who rec P\n\nWho: a\n" {
		t.Fatalf("got %q", got)
	}
}

func TestTypeRequired(t *testing.T) { // CA-13
	d := doc(t, "%rec: Fact\n\nA: 1\n\n%rec: Task\n\nB: 2\n")
	_, err := Query(d, Request{}, env())
	mustErr(t, err, "pass type (one of: Fact, Task)")
	_, err = Count(d, Request{Type: "Nope"}, env())
	mustErr(t, err, `type "Nope" does not exist; types: Fact, Task`)
	if n, err := Count(d, Request{Type: "Task"}, env()); err != nil || n != "1" {
		t.Fatal(n, err)
	}
}

func TestRefOnInsert(t *testing.T) { // CA-23
	d := doc(t, "%rec: Person\n%key: Login\n\nLogin: ana\n\n%rec: Book\n%type: Author rec Person\n\nAuthor: ana\n")
	_, err := Insert(d, Request{Type: "Book", Record: map[string]any{"Author": "zeca"}}, env())
	mustErr(t, err, `Person "zeca" does not exist`)
}

func TestQueryFormatsAndSort(t *testing.T) {
	d := doc(t, "%rec: F\n%key: Id\n%sort: Created\n\nId: b\nCreated: 2026-02-01\n\nId: a\nCreated: 2026-01-01\nNote: x|y\n")
	out, err := Query(d, Request{}, env()) // CA-24: default sort from %sort
	if err != nil || out != "F[2]{Id|Created|Note}\na|2026-01-01|x\\|y\nb|2026-02-01|\n" {
		t.Fatalf("%q %v", out, err)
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

func TestExpiresAndSupersedes(t *testing.T) { // CA-15, CA-16
	d := doc(t, `%rec: Fact
%key: Id

Id: f1
Text: old

Id: f2
Text: new
Supersedes: f1

Id: f3
Text: temporary
Expires: 2026-11-26T10:00:00-03:00

Id: f4
Text: still valid
Expires: 2026-11-28T10:00:00-03:00
`)
	count := func(r Request) string {
		n, err := Count(d, r, env())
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
	_, err := Update(d, Request{Where: []query.Cond{w("Id", "eq", "f1")}, Set: map[string]any{"Supersedes": "f2"}, IncludeSuperseded: true}, env())
	mustErr(t, err, "supersedes cycle")
	_, err = Insert(d, Request{Record: map[string]any{"Id": "f5", "Expires": "2026-12-31"}}, env())
	mustErr(t, err, "time zone")
}

func TestAllowedGetsProvenance(t *testing.T) { // RN-2 with %allowed
	d := doc(t, "%rec: T\n%allowed: Id Title\n\nId: 1\nTitle: a\n")
	if _, err := Insert(d, Request{Record: map[string]any{"Id": "2", "Title": "b"}}, env()); err != nil {
		t.Fatal(err)
	}
	if v := d.Sets()[0].Descriptor.GetAll("%allowed"); len(v) != 2 {
		t.Fatalf("%%allowed = %v", v)
	}
	if rep, ok := Validate(d, Env{}); !ok {
		t.Fatal(rep)
	}
}

func TestNewFile(t *testing.T) {
	d := doc(t, "")
	_, err := Insert(d, Request{Record: map[string]any{"A": "1"}}, env())
	mustErr(t, err, "pass type")
	if _, err := Insert(d, Request{Type: "Note", Record: map[string]any{"Text": "hi", "Tags": []any{"a", "b"}}}, env()); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(d.Bytes()), "%rec: Note\n\nTags: a\nTags: b\nText: hi\nCreated_by") {
		t.Fatalf("%q", d.Bytes())
	}
	if Describe(doc(t, "")) == "" {
		t.Fatal("describe of empty file")
	}
}

func TestHandEditedInvalidDoesNotBlock(t *testing.T) {
	d := doc(t, "%rec: T\n%key: Id\n%mandatory: Title\n\nId: 1\n\nId: 2\nTitle: ok\n")
	if _, err := Update(d, Request{Where: []query.Cond{w("Id", "eq", "2")}, Set: map[string]any{"Title": "changed"}}, env()); err != nil {
		t.Fatalf("pre-existing error in another record must not block: %v", err)
	}
	rep, ok := Validate(d, Env{})
	if ok || !strings.Contains(rep, "line 5: T 1: field Title: mandatory field is missing") {
		t.Fatal(rep)
	}
}

func TestDescribeMemoria(t *testing.T) { // CA-8 (token count checked by the benchmark script)
	data, err := os.ReadFile("../../testdata/memoria.rec")
	if err != nil {
		t.Fatal(err)
	}
	out := Describe(doc(t, string(data)))
	for _, want := range []string{"Type Fato: 50 records, key Id.", "Fonte (line; values: usuario, agente, ferramenta)", "Tags (list of line; in 27 of 50"} {
		if !strings.Contains(out, want) {
			t.Errorf("describe misses %q:\n%s", want, out)
		}
	}
	if words := len(strings.Fields(out)); words > 200 {
		t.Errorf("describe too long: %d words", words)
	}
}

// TestAgentFieldsGNU (CA-2, task 20): a file produced with provenance,
// expiration and supersession is accepted by GNU recfix.
func TestAgentFieldsGNU(t *testing.T) {
	recfix, err := exec.LookPath("recfix")
	if err != nil {
		t.Skip("recfix not installed")
	}
	d := doc(t, "%rec: Fact\n%key: Id\n%type: Expires date\n%type: Supersedes rec Fact\n%agentrec_expires: Expires\n%allowed: Id Text Expires Supersedes\n\nId: f1\nText: old\n")
	e := env()
	mustOK := func(_ string, err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	mustOK(Insert(d, Request{Record: map[string]any{"Id": "f2", "Text": "new", "Supersedes": "f1", "Expires": "2026-12-31T23:59:00-03:00"}}, e))
	mustOK(Update(d, Request{Where: []query.Cond{w("Id", "eq", "f2")}, Set: map[string]any{"Text": "newer\nwith two lines"}}, e))
	p := filepath.Join(t.TempDir(), "f.rec")
	_ = os.WriteFile(p, d.Bytes(), 0o644)
	if out, err := exec.Command(recfix, p).CombinedOutput(); err != nil {
		t.Fatalf("recfix rejected:\n%s\n%s", out, d.Bytes())
	}
}

func TestReviewFixes(t *testing.T) {
	// multi-valued Supersedes: every value checked (existence and cycles)
	d := doc(t, "%rec: F\n%key: Id\n\nId: a\nSupersedes: c\nSupersedes: b\n\nId: b\nSupersedes: a\n\nId: c\n")
	if rep, ok := Validate(d, Env{}); ok || !strings.Contains(rep, "cycle") {
		t.Fatalf("cycle through second value not found:\n%s", rep)
	}
	d = doc(t, "%rec: F\n%key: Id\n\nId: f1\n\nId: f2\nSupersedes: f1\n")
	_, err := Update(d, Request{Where: []query.Cond{w("Id", "eq", "f2")}, Append: map[string]any{"Supersedes": "f2"}}, env())
	mustErr(t, err, "cycle") // self-supersede refused
	_, err = Update(d, Request{Where: []query.Cond{w("Id", "eq", "f2")}, Append: map[string]any{"Supersedes": "nope"}}, env())
	mustErr(t, err, `"nope" does not exist`)

	// hidden records are explained on writes
	out, err := Delete(d, Request{Where: []query.Cond{w("Id", "eq", "f1")}}, env())
	if err != nil || !strings.Contains(out, "0 records deleted (1 more matching records are expired or superseded") {
		t.Fatalf("%q %v", out, err)
	}

	// an expired replacement no longer hides the old record
	d = doc(t, "%rec: F\n%key: Id\n\nId: f1\n\nId: f2\nSupersedes: f1\nExpires: 2020-01-01T00:00:00Z\n")
	if n, _ := Count(d, Request{}, env()); n != "1" {
		t.Fatalf("count = %s, want 1 (f1 visible again)", n)
	}

	// untyped records reachable in a multi-type file
	d = doc(t, "Loose: 1\n\n%rec: A\n\nX: 1\n")
	if n, err := Count(d, Request{Type: UntypedName}, env()); err != nil || n != "1" {
		t.Fatal(n, err)
	}

	// descriptor-less data accepts new fields (RN-9); so does a declared type without records
	d = doc(t, "Id: 1\nA: x\n")
	if _, err := Insert(d, Request{Record: map[string]any{"Id": "2", "New": "y"}}, env()); err != nil {
		t.Fatal(err)
	}
	d = doc(t, "%rec: T\n%key: Id\n")
	if _, err := Insert(d, Request{Record: map[string]any{"Id": "1", "Text": "y"}}, env()); err != nil {
		t.Fatal(err)
	}
}

func TestOneOfTenViolates(t *testing.T) { // CA-6, literally
	var sb strings.Builder
	sb.WriteString("%rec: T\n%key: Id\n%unique: Extra\n")
	for i := 1; i <= 10; i++ {
		fmt.Fprintf(&sb, "\nId: %d\n", i)
		if i == 10 {
			sb.WriteString("Extra: 1\n")
		}
	}
	d := doc(t, sb.String())
	before := string(d.Bytes())
	_, err := Update(d, Request{Where: []query.Cond{w("Id", "present", nil)}, Append: map[string]any{"Extra": "2"}}, env())
	mustErr(t, err, "nothing was written")
	if string(d.Bytes()) != before {
		t.Fatal("no record may change")
	}
}

func TestProhibit(t *testing.T) {
	d := doc(t, "%rec: T\n%prohibit: Secret\n\nId: 1\n")
	_, err := Insert(d, Request{Record: map[string]any{"Id": "2", "Secret": "x"}}, env())
	mustErr(t, err, "field is prohibited")
}

func TestUpsert(t *testing.T) { // RN-8 to RN-13
	d := doc(t, tasks)
	out, err := Upsert(d, Request{Record: map[string]any{"Id": "t9", "Title": "New", "Status": "doing"}}, env())
	if err != nil || out != "inserted t9" { // CA-11
		t.Fatalf("create: %q %v", out, err)
	}
	if !strings.Contains(string(d.Bytes()), "Id: t9\nTitle: New\nStatus: doing\nCreated_by: agent:test\nCreated_at: 2026-11-27T15:04:05-03:00\n") {
		t.Fatalf("created record:\n%s", d.Bytes())
	}
	out, err = Upsert(d, Request{Record: map[string]any{"Id": "t1", "Status": "done"}}, env())
	if err != nil || out != "updated t1" { // CA-12
		t.Fatalf("change: %q %v", out, err)
	}
	want := "Id: t1\nTitle: Write spec\nStatus: done\nPoints: 3\nUpdated_by: agent:test\nUpdated_at: 2026-11-27T15:04:05-03:00\n"
	if !strings.Contains(string(d.Bytes()), want) {
		t.Fatalf("changed record:\n%s", d.Bytes())
	}
	before := string(d.Bytes())
	_, err = Upsert(d, Request{Record: map[string]any{"Id": "t1"}}, env())
	mustErr(t, err, "nothing to change")
	_, err = Upsert(d, Request{Record: map[string]any{"Id": "t1", "Status": "feito"}}, env()) // CA-16
	mustErr(t, err, `"feito" is not allowed`)
	_, err = Upsert(d, Request{Record: map[string]any{"Id": "t1", "Nope": "x"}}, env())
	mustErr(t, err, `unknown field "Nope"`)
	_, err = Upsert(d, Request{Record: map[string]any{"Id": "t1", "Status": "done"}}, Env{})
	mustErr(t, err, "actor is required")
	_, err = Upsert(d, Request{Record: map[string]any{"Id": "t8", "Status": "done"}}, env())
	mustErr(t, err, "mandatory field is missing")                                 // creation follows insert rules
	_, err = Upsert(d, Request{Record: map[string]any{"Title": "no key"}}, env()) // CA-14
	mustErr(t, err, "exactly one value for the key field Id")
	_, err = Upsert(d, Request{Record: map[string]any{"Id": []any{"a", "b"}, "Title": "x"}}, env())
	mustErr(t, err, "exactly one value for the key field Id")
	if string(d.Bytes()) != before {
		t.Fatal("failed upserts must not change the document")
	}
}

func TestUpsertEdges(t *testing.T) {
	// CA-13: a sent list replaces the whole list; null removes the field
	d := doc(t, "%rec: N\n%key: Id\n\nId: x1\nTags: a\nTags: b\nObs: o\n")
	if out, err := Upsert(d, Request{Record: map[string]any{"Id": "x1", "Tags": []any{"c"}, "Obs": nil}}, env()); err != nil || out != "updated x1" {
		t.Fatalf("%q %v", out, err)
	}
	if got := string(d.Bytes()); !strings.Contains(got, "Id: x1\nTags: c\nUpdated_by") || strings.Contains(got, "Obs") {
		t.Fatalf("list/unset:\n%s", got)
	}
	// CA-14: no %key; %auto does not make up the key
	_, err := Upsert(doc(t, "%rec: N\n\nA: 1\n"), Request{Record: map[string]any{"A": "2"}}, env())
	mustErr(t, err, "has no %key")
	_, err = Upsert(doc(t, "%rec: N\n%key: Id\n%auto: Id\n%type: Id int\n\nId: 1\nObs: o\n"), Request{Record: map[string]any{"Obs": "p"}}, env())
	mustErr(t, err, "exactly one value for the key field Id")
	_, err = Upsert(doc(t, ""), Request{Type: "N", Record: map[string]any{"Id": "1"}}, env())
	mustErr(t, err, "needs a record type with %key")
	// D-5: the key is normalized by its type before the lookup
	d = doc(t, "%rec: N\n%key: Id\n%type: Id int\n\nId: 7\nObs: o\n")
	for _, k := range []any{"07", 7.0} {
		if out, err := Upsert(d, Request{Record: map[string]any{"Id": k, "Obs": "p"}}, env()); err != nil || out != "updated 7" {
			t.Fatalf("key %v: %q %v", k, out, err)
		}
	}
	// RN-13 (consultas-e-referencias CA-13): a key stored as 01 by hand is found by 1
	d = doc(t, "%rec: N\n%key: Id\n%type: Id int\n\nId: 01\nObs: o\n")
	if out, err := Upsert(d, Request{Record: map[string]any{"Id": "1", "Obs": "p"}}, env()); err != nil || out != "updated 1" {
		t.Fatalf("hand-written key: %q %v", out, err)
	}
	if got := string(d.Bytes()); strings.Count(got, "Id:") != 1 || !strings.Contains(got, "Id: 01\nObs: p") {
		t.Fatalf("hand-written key:\n%s", got)
	}
	_, err = Insert(d, Request{Record: map[string]any{"Id": "1.0", "Obs": "x"}}, env())
	mustErr(t, err, "duplicate key")
	// CA-15: an expired record is found and changed, not duplicated
	d = doc(t, "%rec: N\n%key: Id\n%type: Expires date\n\nId: x1\nObs: o\nExpires: 2020-01-01T00:00:00-03:00\n")
	out, err := Upsert(d, Request{Record: map[string]any{"Id": "x1", "Obs": "p"}}, env())
	if err != nil || out != "updated x1 (it was expired or superseded and stays hidden)" {
		t.Fatalf("%q %v", out, err)
	}
	if got := string(d.Bytes()); strings.Count(got, "Id: x1") != 1 || !strings.Contains(got, "Obs: p") {
		t.Fatalf("expired:\n%s", got)
	}
	// CA-15: a superseded record too
	d = doc(t, "%rec: N\n%key: Id\n%type: Supersedes rec N\n\nId: x1\nObs: o\n\nId: x2\nObs: new\nSupersedes: x1\n")
	out, err = Upsert(d, Request{Record: map[string]any{"Id": "x1", "Obs": "p"}}, env())
	if err != nil || out != "updated x1 (it was expired or superseded and stays hidden)" {
		t.Fatalf("superseded: %q %v", out, err)
	}
}

func TestSupersedesNumericKey(t *testing.T) { // consultas-e-referencias RN-13 + supersedes
	d := doc(t, "%rec: F\n%key: Id\n%type: Id int\n\nId: 01\nT: old\n\nId: 2\nSupersedes: 01\n")
	if rep, ok := Validate(d, Env{}); !ok {
		t.Fatalf("supersedes 01 must resolve:\n%s", rep)
	}
	if out, _ := Query(d, Request{Fields: []string{"Id"}}, env()); out != "F[1]{Id}\n2\n" {
		t.Fatalf("01 must be hidden: %q", out)
	}
	if _, err := Insert(d, Request{Record: map[string]any{"Id": "3", "Supersedes": "1"}}, env()); err != nil {
		t.Fatal(err)
	}
}
