package ops

import (
	"encoding/json"
	"strings"
	"testing"
)

// sch runs a schema operation and returns the output and the new file.
func sch(t *testing.T, src string, req SchemaRequest) (string, string, error) {
	t.Helper()
	d := doc(t, src)
	out, err := Schema(d, req, Env{Path: "dir/coisas.arec"})
	return out, string(d.Bytes()), err
}

func mustSch(t *testing.T, src string, req SchemaRequest) (string, string) {
	t.Helper()
	out, got, err := sch(t, src, req)
	if err != nil {
		t.Fatal(err)
	}
	return out, got
}

const base = `%agentrec 1
# antes do tipo
%type Coisa
%key chave
%sort -chave status

# campos
%field chave line
  doc: |
    a chave
    em duas linhas
%field status enum required
  values:
    a: primeiro
    b
%field nota int

chave: k1
status: a
nota: 01
@created: 2026-11-01T10:00:00-03:00 agent:x

chave:   k2
status: b
@created: 2026-11-01T10:00:00-03:00 agent:x
@updated: 2026-11-02T10:00:00-03:00 agent:y
`

func TestSchemaCommon(t *testing.T) { // RN-1, RN-3, RN-4, RN-8 — CA-16
	_, _, err := sch(t, base, SchemaRequest{Op: "nada"})
	mustErr(t, err, "operations: init, add-field, drop-field, rename-field, set-type, set-doc, set-sort, derive")
	_, _, err = sch(t, base, SchemaRequest{Op: "drop-field", Field: "nada"})
	mustErr(t, err, "no field nada in Coisa; fields: chave, status, nota")
	// dry run: same output with the prefix; the store is who does not save
	out, _ := mustSch(t, base, SchemaRequest{Op: "set-sort", Sort: []string{"nota"}, DryRun: true})
	if out != "dry run (nothing written): set %sort to nota\n%sort nota\n" {
		t.Fatalf("%q", out)
	}
	_, _, err = sch(t, base, SchemaRequest{Op: "set-sort", Sort: []string{"nada"}, DryRun: true})
	mustErr(t, err, "unknown field nada")
}

func TestFieldSpecJSON(t *testing.T) { // RN-15
	var f FieldSpec
	err := json.Unmarshal([]byte(`{"name":"s","type":"enum","required":true,"values":["a",{"value":"b","doc":"bê"}],"doc":"o s"}`), &f)
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Node().String(); got != "%field s enum required\n  doc: o s\n  values:\n    a\n    b: bê\n" {
		t.Fatalf("%q", got)
	}
	f = FieldSpec{}
	if err := json.Unmarshal([]byte(`{"name":"o","type":"list ref","record":"x.arec","file":["a/{}.md","b/{}.md"],"broken":"warn"}`), &f); err != nil {
		t.Fatal(err)
	}
	if got := f.Node().String(); got != "%field o list ref\n  record: x.arec\n  file: a/{}.md\n  file: b/{}.md\n  broken: warn\n" {
		t.Fatalf("%q", got)
	}
	p, _ := ParseFieldLine("tags list line required unique")
	if p.Name != "tags" || p.Type != "list line" || !p.Required || !p.Unique {
		t.Fatalf("%+v", p)
	}
}

func TestSchemaInit(t *testing.T) { // RN-9 to RN-14 — CA-17, CA-18, CA-19
	empty := "%agentrec 1\n"
	d := doc(t, empty)
	out, err := Schema(d, SchemaRequest{Op: "init", Key: "id", Fields: []FieldSpec{{Name: "titulo", Type: "line", Required: true}}, Sort: []string{"titulo"}},
		Env{Path: "x/tarefas.arec"})
	if err != nil {
		t.Fatal(err)
	}
	want := "%agentrec 1\n%type tarefas\n%key id\n%sort titulo\n\n%field id line\n%field titulo line required\n"
	if got := string(d.Bytes()); got != want {
		t.Fatalf("%q", got)
	}
	if !strings.HasPrefix(out, "created tarefas with 2 fields\n%agentrec 1\n%type tarefas\n") {
		t.Fatalf("%q", out)
	}
	// insert works right after
	if _, err := Insert(d, Request{Record: map[string]any{"id": "1", "titulo": "x"}}, envAt("x/tarefas.arec")); err != nil {
		t.Fatal(err)
	}
	// already exists
	_, err = Schema(d, SchemaRequest{Op: "init"}, Env{Path: "x/tarefas.arec"})
	mustErr(t, err, "already exists")
	// full fields from JSON
	var st FieldSpec
	_ = json.Unmarshal([]byte(`{"name":"status","type":"enum","values":[{"value":"aberta","doc":"a fazer"},"feita"]}`), &st)
	req := SchemaRequest{Op: "init", TypeName: "Tarefa", Doc: "o que fazer", Key: "id", Fields: []FieldSpec{{Name: "id", Type: "int", Auto: true}, st, {Name: "dono", Type: "ref", Record: StringList{"pessoas.arec"}, Broken: "warn"}}}
	_, got := mustSch(t, empty, req)
	want = "%agentrec 1\n%type Tarefa\n  doc: o que fazer\n%key id\n\n%field id int\n  auto:\n%field status enum\n  values:\n    aberta: a fazer\n    feita\n%field dono ref\n  record: pessoas.arec\n  broken: warn\n"
	if got != want {
		t.Fatalf("%q", got)
	}
	// errors: enum without values, sort unknown, repeated field
	_, _, err = sch(t, empty, SchemaRequest{Op: "init", Fields: []FieldSpec{{Name: "s", Type: "enum"}}})
	mustErr(t, err, "enum needs its values")
	_, _, err = sch(t, empty, SchemaRequest{Op: "init", Sort: []string{"x"}})
	mustErr(t, err, "%sort field x is not one of the fields")
	_, _, err = sch(t, empty, SchemaRequest{Op: "init", Fields: []FieldSpec{{Name: "a", Type: "line"}, {Name: "a", Type: "int"}}})
	mustErr(t, err, "declared twice")
	// no fields: open file
	_, got = mustSch(t, empty, SchemaRequest{Op: "init"})
	if got != "%agentrec 1\n%type coisas\n" {
		t.Fatalf("%q", got)
	}
}

func TestAddField(t *testing.T) { // RN-16 to RN-19 — CA-6, CA-7
	out, got := mustSch(t, base, SchemaRequest{Op: "add-field", Spec: &FieldSpec{Name: "data", Type: "date", Required: true}, Default: "2026-11-29", After: "chave"})
	if !strings.Contains(got, "    em duas linhas\n%field data date required\n%field status") {
		t.Fatalf("%s", got)
	}
	if !strings.Contains(got, "chave: k1\ndata: 2026-11-29\nstatus: a\n") || !strings.Contains(got, "chave:   k2\ndata: 2026-11-29\n") {
		t.Fatalf("%s", got)
	}
	if strings.Count(got, "@updated") != 1 { // RN-6
		t.Fatalf("provenance changed:\n%s", got)
	}
	if out != "added field data (default written to 2 records)\n%field data date required\n" {
		t.Fatalf("%q", out)
	}
	_, _, err := sch(t, base, SchemaRequest{Op: "add-field", Spec: &FieldSpec{Name: "data", Type: "date", Required: true}})
	mustErr(t, err, "2 records do not have data, which would be required; pass --default")
	_, _, err = sch(t, base, SchemaRequest{Op: "add-field", Spec: &FieldSpec{Name: "nota", Type: "int"}})
	mustErr(t, err, "already declared")
	_, _, err = sch(t, base, SchemaRequest{Op: "add-field", Spec: &FieldSpec{Name: "x", Type: "int"}, Default: "abc"})
	mustErr(t, err, "field x")
	// at the end, by default
	_, got = mustSch(t, base, SchemaRequest{Op: "add-field", Spec: &FieldSpec{Name: "x", Type: "line", Doc: "o x"}})
	if !strings.Contains(got, "%field nota int\n%field x line\n  doc: o x\n\nchave: k1") {
		t.Fatalf("%s", got)
	}
	// file without %field: the other fields of the records are declared too,
	// by the type of their values, in the order of the data (RN-19)
	open := "%agentrec 1\n\na: 1\nb: x\nc:\n  - p\n\nd: 2026-11-29\n"
	out, got = mustSch(t, open, SchemaRequest{Op: "add-field", Spec: &FieldSpec{Name: "b", Type: "line", Doc: "o b"}})
	if got != "%agentrec 1\n\n%field a int\n%field b line\n  doc: o b\n%field c list line\n%field d date\n\na: 1\nb: x\nc:\n  - p\n\nd: 2026-11-29\n" {
		t.Fatalf("%q", got)
	}
	if !strings.Contains(out, "declared too, with the type of their values: a, c, d\n%field a int\n") {
		t.Fatalf("%q", out)
	}
	_, got = mustSch(t, open, SchemaRequest{Op: "add-field", Spec: &FieldSpec{Name: "e", Type: "int"}})
	if !strings.Contains(got, "%field d date\n%field e int\n") {
		t.Fatalf("%q", got)
	}
	_, _, err = sch(t, open, SchemaRequest{Op: "add-field", Spec: &FieldSpec{Name: "e", Type: "int"}, After: "a"})
	mustErr(t, err, "leave --after out")
	_, _, err = sch(t, base, SchemaRequest{Op: "add-field", Spec: &FieldSpec{Name: "e", Type: "int"}, After: "zz"})
	mustErr(t, err, "no field zz is declared; fields: chave, status, nota")
	_, got = mustSch(t, "%agentrec 1\n%key a\n\na: 1\n", SchemaRequest{Op: "add-field", Spec: &FieldSpec{Name: "a", Type: "int"}})
	if got != "%agentrec 1\n%key a\n\n%field a int\n\na: 1\n" {
		t.Fatalf("%q", got)
	}
}

func TestSetDocAndSort(t *testing.T) { // RN-31 to RN-36 — CA-4, CA-12, CA-13
	out, got := mustSch(t, base, SchemaRequest{Op: "set-doc", Docs: []DocSet{{"nota", "de 0 a 10"}, {"status.b", "segundo"}, {"%type", "uma coisa"}}})
	want := strings.Replace(base, "%field nota int\n", "%field nota int\n  doc: de 0 a 10\n", 1)
	want = strings.Replace(want, "    b\n", "    b: segundo\n", 1)
	want = strings.Replace(want, "%type Coisa\n", "%type Coisa\n  doc: uma coisa\n", 1)
	if got != want { // CA-4: only the target lines changed
		t.Fatalf("%s", got)
	}
	if !strings.HasPrefix(out, "documented %field nota, %field status, %type\n") {
		t.Fatalf("%q", out)
	}
	// empty removes; same text: nothing to change
	_, got = mustSch(t, base, SchemaRequest{Op: "set-doc", Docs: []DocSet{{"chave", ""}, {"status.a", ""}}})
	if strings.Contains(got, "a chave") || !strings.Contains(got, "%field chave line\n%field status") || !strings.Contains(got, "    a\n    b\n") {
		t.Fatalf("%s", got)
	}
	out, got = mustSch(t, base, SchemaRequest{Op: "set-doc", Docs: []DocSet{{"status.a", "primeiro"}}})
	if got != base || !strings.HasPrefix(out, "nothing to change") {
		t.Fatalf("%q", out)
	}
	_, _, err := sch(t, base, SchemaRequest{Op: "set-doc", Docs: []DocSet{{"chave.x", "t"}}})
	mustErr(t, err, "only enum values have their own documentation")
	_, _, err = sch(t, base, SchemaRequest{Op: "set-doc", Docs: []DocSet{{"status.z", "t"}}})
	mustErr(t, err, `no value "z"; values: a, b`)
	// %type created when missing, after %agentrec
	_, got = mustSch(t, "%agentrec 1\n%field a line\n", SchemaRequest{Op: "set-doc", Docs: []DocSet{{"%type", "linha 1\nlinha 2"}}})
	if got != "%agentrec 1\n%type coisas\n  doc: |\n    linha 1\n    linha 2\n%field a line\n" {
		t.Fatalf("%q", got)
	}
	// set-sort
	_, got = mustSch(t, base, SchemaRequest{Op: "set-sort", Sort: []string{"-nota", "chave"}})
	if !strings.Contains(got, "%key chave\n%sort -nota chave\n\n") {
		t.Fatalf("%s", got)
	}
	out, got = mustSch(t, base, SchemaRequest{Op: "set-sort"})
	if strings.Contains(got, "%sort") || out != "removed %sort\n- %sort -chave status\n" {
		t.Fatalf("%q\n%s", out, got)
	}
	_, got = mustSch(t, "%agentrec 1\n%type T\n%field a line\n", SchemaRequest{Op: "set-sort", Sort: []string{"a"}})
	if got != "%agentrec 1\n%type T\n%sort a\n%field a line\n" {
		t.Fatalf("%q", got)
	}
}

func TestDropAndRename(t *testing.T) { // RN-20 to RN-25 — CA-5, CA-8, CA-9
	out, got := mustSch(t, base, SchemaRequest{Op: "drop-field", Field: "status"})
	if strings.Contains(got, "status") || !strings.Contains(got, "%sort -chave\n") {
		t.Fatalf("%s", got)
	}
	if out != "dropped field status from the header and 2 records\n- %field status enum required\n%sort -chave\n" {
		t.Fatalf("%q", out)
	}
	_, got = mustSch(t, "%agentrec 1\n%sort b\n%field a line\n%field b line\n\na: 1\nb: 2\n", SchemaRequest{Op: "drop-field", Field: "b"})
	if got != "%agentrec 1\n%field a line\n\na: 1\n" {
		t.Fatalf("%q", got)
	}
	_, _, err := sch(t, base, SchemaRequest{Op: "drop-field", Field: "chave"})
	mustErr(t, err, "is the %key")
	derived := "%agentrec 1\n%field c line\n%field v line\n  derive: c ^(.)\n\nc: x1\n"
	_, _, err = sch(t, derived, SchemaRequest{Op: "drop-field", Field: "c"})
	mustErr(t, err, "source of the derived field v")
	// open file: only records
	_, got = mustSch(t, "%agentrec 1\n\na: 1\nb: 2\n", SchemaRequest{Op: "drop-field", Field: "b"})
	if got != "%agentrec 1\n\na: 1\n" {
		t.Fatalf("%q", got)
	}
	// rename
	src := "%agentrec 1\n%key chave\n%sort -chave\n%field chave line\n%field v line\n  derive: chave ^(.)chave\n%field o ref\n  record: coisas.arec\n\nchave: k1\n# comentário\no: k1\n@created: 2026-11-01T10:00:00-03:00 agent:x\n"
	out, got = mustSch(t, src, SchemaRequest{Op: "rename-field", Field: "chave", To: "id"})
	want := "%agentrec 1\n%key id\n%sort -id\n%field id line\n%field v line\n  derive: id ^(.)chave\n%field o ref\n  record: coisas.arec\n\nid: k1\n# comentário\no: k1\n@created: 2026-11-01T10:00:00-03:00 agent:x\n"
	if got != want {
		t.Fatalf("%s", got)
	}
	if !strings.HasPrefix(out, "renamed chave to id in the header and 1 record\n") {
		t.Fatalf("%q", out)
	}
	_, _, err = sch(t, base, SchemaRequest{Op: "rename-field", Field: "chave", To: "nota"})
	mustErr(t, err, "already exists")
	_, _, err = sch(t, base, SchemaRequest{Op: "rename-field", Field: "chave", To: "chave"})
	mustErr(t, err, "nothing to change")
	_, _, err = sch(t, base, SchemaRequest{Op: "rename-field", Field: "chave", To: "x-y"})
	mustErr(t, err, "invalid field name")
	// CA-5: many records, provenance untouched
	var sb strings.Builder
	sb.WriteString("%agentrec 1\n%field video line\n")
	for i := 0; i < 49; i++ {
		sb.WriteString("\nvideo: C1\n@created: 2026-11-01T10:00:00-03:00 agent:x\n@updated: 2026-11-02T10:00:00-03:00 agent:y\n")
	}
	_, got = mustSch(t, sb.String(), SchemaRequest{Op: "rename-field", Field: "video", To: "clip"})
	if strings.Count(got, "clip: C1\n@created: 2026-11-01T10:00:00-03:00 agent:x\n@updated: 2026-11-02T10:00:00-03:00 agent:y\n") != 49 {
		t.Fatalf("%s", got)
	}
}

func TestSetType(t *testing.T) { // RN-26 to RN-30 — CA-2, CA-10, CA-11
	_, _, err := sch(t, "%agentrec 1\n%field a line\n\na: abc\n", SchemaRequest{Op: "set-type", Field: "a", Type: "int"})
	mustErr(t, err, "nothing was written")
	mustErr(t, err, "abc")
	out, got := mustSch(t, base, SchemaRequest{Op: "set-type", Field: "status", Type: "line"})
	if !strings.Contains(got, "%field status line required\n%field nota") {
		t.Fatalf("%s", got)
	}
	if out != "changed the type of status from enum to line\nremoved properties: values\n%field status line required\n" {
		t.Fatalf("%q", out)
	}
	_, got = mustSch(t, "%agentrec 1\n%field s line\n\ns: a\n", SchemaRequest{Op: "set-type", Field: "s", Type: "enum", Spec: &FieldSpec{Values: []EnumSpec{{Value: "a"}, {Value: "b"}}}})
	if got != "%agentrec 1\n%field s enum\n  values:\n    a\n    b\n\ns: a\n" {
		t.Fatalf("%q", got)
	}
	_, _, err = sch(t, "%agentrec 1\n%field s line\n\ns: c\n", SchemaRequest{Op: "set-type", Field: "s", Type: "enum", Spec: &FieldSpec{Values: []EnumSpec{{Value: "a"}}}})
	mustErr(t, err, "nothing was written")
	// value <-> list
	src := "%agentrec 1\n%field t line\n\nt: x\n\nt: y\n"
	out, got = mustSch(t, src, SchemaRequest{Op: "set-type", Field: "t", Type: "list line"})
	if got != "%agentrec 1\n%field t list line\n\nt:\n  - x\n\nt:\n  - y\n" || !strings.Contains(out, "(2 records rewritten)") {
		t.Fatalf("%q %q", got, out)
	}
	_, back := mustSch(t, got, SchemaRequest{Op: "set-type", Field: "t", Type: "line"})
	if back != src {
		t.Fatalf("%q", back)
	}
	_, _, err = sch(t, "%agentrec 1\n%key k\n%field k line\n%field t list line\n\nk: 1\nt:\n  - a\n  - b\n", SchemaRequest{Op: "set-type", Field: "t", Type: "line"})
	mustErr(t, err, "1 record has more than one item of t; leave one item in each (update) and run again: k 1")
	out, _ = mustSch(t, base, SchemaRequest{Op: "set-type", Field: "nota", Type: "int"})
	if !strings.HasPrefix(out, "nothing to change") {
		t.Fatalf("%q", out)
	}
	_, _, err = sch(t, "%agentrec 1\n\na: 1\n", SchemaRequest{Op: "set-type", Field: "a", Type: "int"})
	mustErr(t, err, "not declared")
}

func TestDerive(t *testing.T) { // RN-37 to RN-40 — CA-14, CA-15
	src := "%agentrec 1\n%key chave\n%field chave line\n%field video line required\n%field horas int\n\nchave: C007@24h\nvideo: C007\nhoras: 024\n\nchave: C008@48h\nvideo: C008\n\nchave: C009@1h\n"
	out, got := mustSch(t, src, SchemaRequest{Op: "derive", Field: "video", Source: "chave", Regex: "^([^@]+)@"})
	want := "%agentrec 1\n%key chave\n%field chave line\n%field video line\n  derive: chave ^([^@]+)@\n%field horas int\n\nchave: C007@24h\nhoras: 024\n\nchave: C008@48h\n\nchave: C009@1h\n"
	if got != want {
		t.Fatalf("%s", got)
	}
	if !strings.HasPrefix(out, "video is now derived from chave (removed from 2 records)\n") {
		t.Fatalf("%q", out)
	}
	// compared by type: 024 = 24
	if _, _, err := sch(t, src, SchemaRequest{Op: "derive", Field: "horas", Source: "chave", Regex: `@(\d+)h`}); err != nil {
		t.Fatal(err)
	}
	// divergence: nothing written, records listed
	bad := strings.Replace(src, "video: C008", "video: C010", 1)
	_, _, err := sch(t, bad, SchemaRequest{Op: "derive", Field: "video", Source: "chave", Regex: "^([^@]+)@"})
	mustErr(t, err, `1 record has a stored video different from the computed value`)
	mustErr(t, err, `chave C008@48h: stored "C010", computed "C008"`)
	_, _, err = sch(t, src, SchemaRequest{Op: "derive", Field: "video", Source: "chave", Regex: "^X(.*)"})
	mustErr(t, err, `computed nothing`)
	// not declared
	_, _, err = sch(t, src, SchemaRequest{Op: "derive", Field: "canal", Source: "chave", Regex: "^(.)"})
	mustErr(t, err, "pass its type with --type")
	_, got = mustSch(t, src, SchemaRequest{Op: "derive", Field: "canal", Type: "line", Source: "chave", Regex: "^(.)"})
	if !strings.Contains(got, "%field horas int\n%field canal line\n  derive: chave ^(.)\n") {
		t.Fatalf("%s", got)
	}
	// key, role/auto, unknown source, bad regex
	_, _, err = sch(t, src, SchemaRequest{Op: "derive", Field: "chave", Source: "video", Regex: "(.)"})
	mustErr(t, err, "the key cannot be a derived field")
	_, _, err = sch(t, "%agentrec 1\n%field a line\n%field n int\n  auto:\n", SchemaRequest{Op: "derive", Field: "n", Source: "a", Regex: "(.)"})
	mustErr(t, err, "role or auto")
	_, _, err = sch(t, src, SchemaRequest{Op: "derive", Field: "horas", Source: "nada", Regex: "(.)"})
	mustErr(t, err, "derive source nada must be another declared field; fields: chave, video, horas")
	_, _, err = sch(t, src, SchemaRequest{Op: "derive", Field: "horas", Source: "chave", Regex: "("})
	mustErr(t, err, "invalid regex")
}

func TestSchemaBrokenRecord(t *testing.T) { // RN-7
	src := "%agentrec 1\n%field a line\n%field b line\n\na: 1\n  solta\nb: 2\n"
	_, _, err := sch(t, src, SchemaRequest{Op: "rename-field", Field: "b", To: "c"})
	mustErr(t, err, "has syntax errors")
}

// review of esquema-por-comando: errors that were already there do not block
// an operation, even when it rewrites their record or renames their field
// (RN-2, edge case).
func TestSchemaKeepsOldErrors(t *testing.T) {
	src := "%agentrec 1\n%key id\n%field id line\n%field n int\n%field obs line\n%field st enum\n  values:\n    a\n%field q enum\n\nid: 1\nn: x\nobs: o\nst: zz\n"
	for _, req := range []SchemaRequest{
		{Op: "drop-field", Field: "obs"},
		{Op: "add-field", Spec: &FieldSpec{Name: "z", Type: "line"}, Default: "q"},
		{Op: "rename-field", Field: "st", To: "estado"},
		{Op: "rename-field", Field: "id", To: "chave"},
		{Op: "rename-field", Field: "q", To: "r"},
		{Op: "set-doc", Docs: []DocSet{{"n", "um número"}}},
	} {
		if _, _, err := sch(t, src, req); err != nil {
			t.Errorf("%s: %v", req.Op, err)
		}
	}
	// a new error is still refused
	_, _, err := sch(t, src, SchemaRequest{Op: "set-type", Field: "obs", Type: "int"})
	mustErr(t, err, `field obs: "o" is not an integer`)
}

func TestSchemaReviewFixes(t *testing.T) {
	// default type name made valid (RN-10, RN-33)
	d := doc(t, "%agentrec 1\n")
	if _, err := Schema(d, SchemaRequest{Op: "init", Fields: []FieldSpec{{Name: "x", Type: "line"}}}, Env{Path: "dir/minhas-tarefas.arec"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(d.Bytes()), "%type minhas_tarefas\n") {
		t.Fatalf("%q", d.Bytes())
	}
	d = doc(t, "%agentrec 1\n%field a line\n")
	if _, err := Schema(d, SchemaRequest{Op: "set-doc", Docs: []DocSet{{"%type", "t"}}}, Env{Path: "2027.arec"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(d.Bytes()), "%type F_2027\n  doc: t\n") {
		t.Fatalf("%q", d.Bytes())
	}
	// role that does not fit the new type is removed (RN-27); derive refuses role (RN-40)
	out, got := mustSch(t, "%agentrec 1\n%field e datetime\n  role: expires\n", SchemaRequest{Op: "set-type", Field: "e", Type: "date"})
	if got != "%agentrec 1\n%field e date\n" || !strings.Contains(out, "removed properties: role") {
		t.Fatalf("%q %q", got, out)
	}
	_, got = mustSch(t, "%agentrec 1\n%field r ref\n  record: x.arec\n  broken: warn\n", SchemaRequest{Op: "set-type", Field: "r", Type: "line"})
	if got != "%agentrec 1\n%field r line\n" {
		t.Fatalf("%q", got)
	}
	_, got = mustSch(t, "%agentrec 1\n%field r line\n", SchemaRequest{Op: "set-type", Field: "r", Type: "list ref", Spec: &FieldSpec{Record: StringList{"x.arec"}, File: StringList{"n/{}.md"}, Broken: "warn"}})
	if got != "%agentrec 1\n%field r list ref\n  record: x.arec\n  file: n/{}.md\n  broken: warn\n" {
		t.Fatalf("%q", got)
	}
	_, _, err := sch(t, "%agentrec 1\n%field a line\n%field e datetime\n  role: expires\n", SchemaRequest{Op: "derive", Field: "e", Source: "a", Regex: "(.)"})
	mustErr(t, err, "role or auto")
	// set-type of a derived field (RN-30); derive again changes source and regex (RN-39)
	der := "%agentrec 1\n%field c line\n%field d line\n%field v line\n  derive: c ^(.)\n\nc: 12\nd: x\n"
	_, got = mustSch(t, der, SchemaRequest{Op: "set-type", Field: "v", Type: "int"})
	if !strings.Contains(got, "%field v int\n  derive: c ^(.)\n") {
		t.Fatalf("%q", got)
	}
	_, _, err = sch(t, strings.Replace(der, "c: 12", "c: ab", 1), SchemaRequest{Op: "set-type", Field: "v", Type: "int"})
	mustErr(t, err, "nothing was written")
	_, got = mustSch(t, der, SchemaRequest{Op: "derive", Field: "v", Source: "d", Regex: "(.+)"})
	if !strings.Contains(got, "%field v line\n  derive: d (.+)\n") {
		t.Fatalf("%q", got)
	}
	// a hand-spaced %field line goes to canonical form when changed; same type: nothing to change
	hand := "%agentrec 1\n%field s   line   unique required\n"
	_, got = mustSch(t, hand, SchemaRequest{Op: "set-doc", Docs: []DocSet{{"s", "x"}}})
	if got != "%agentrec 1\n%field s line required unique\n  doc: x\n" {
		t.Fatalf("%q", got)
	}
	out, _ = mustSch(t, hand, SchemaRequest{Op: "set-type", Field: "s", Type: "line"})
	if !strings.HasPrefix(out, "nothing to change") {
		t.Fatalf("%q", out)
	}
	// dry run of nothing to change keeps the prefix (RN-3)
	out, _ = mustSch(t, hand, SchemaRequest{Op: "set-type", Field: "s", Type: "line", DryRun: true})
	if !strings.HasPrefix(out, "dry run (nothing written): nothing to change") {
		t.Fatalf("%q", out)
	}
	// doc with blank lines at the end reads back; tab at the start of a line is refused
	_, got = mustSch(t, hand, SchemaRequest{Op: "set-doc", Docs: []DocSet{{"s", "a  \n  \n"}}})
	if got != "%agentrec 1\n%field s line required unique\n  doc: a\n" {
		t.Fatalf("%q", got)
	}
	_, _, err = sch(t, hand, SchemaRequest{Op: "set-doc", Docs: []DocSet{{"s", "a\n\tb"}}})
	mustErr(t, err, "cannot start with a tab")
	// empty value to a list: no empty item
	_, got = mustSch(t, "%agentrec 1\n%field t line\n\nt:\n", SchemaRequest{Op: "set-type", Field: "t", Type: "list line"})
	if got != "%agentrec 1\n%field t list line\n\n" && got != "%agentrec 1\n%field t list line\n\n\n" {
		t.Fatalf("%q", got)
	}
	// duplicate field in init: no "line 0"
	_, _, err = sch(t, "%agentrec 1\n", SchemaRequest{Op: "init", Fields: []FieldSpec{{Name: "x", Type: "line"}, {Name: "x", Type: "int"}}})
	if err == nil || strings.Contains(err.Error(), "line 0") {
		t.Fatal(err)
	}
	// CRLF and BOM through an operation (RN-5)
	crlf := "\ufeff%agentrec 1\r\n# c\r\n%field a line\r\n\r\na: 1\r\n"
	_, got = mustSch(t, crlf, SchemaRequest{Op: "add-field", Spec: &FieldSpec{Name: "b", Type: "int", Doc: "x\ny"}})
	if got != "\ufeff%agentrec 1\r\n# c\r\n%field a line\r\n%field b int\r\n  doc: |\r\n    x\r\n    y\r\n\r\na: 1\r\n" {
		t.Fatalf("%q", got)
	}
}
