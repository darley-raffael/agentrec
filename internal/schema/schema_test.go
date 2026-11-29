package schema

import (
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/darley-raffael/agentrec/internal/arec"
)

func parse(t *testing.T, s string) *arec.Document {
	t.Helper()
	d, err := arec.Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func messages(issues []Issue) string {
	var out []string
	for _, i := range issues {
		out = append(out, i.String())
	}
	return strings.Join(out, "\n")
}

func TestCompileExample(t *testing.T) { // RN-2, RN-12 to RN-17, CA-6
	data, err := os.ReadFile("../../testdata/arec/aprendizados.arec")
	if err != nil {
		t.Fatal(err)
	}
	d := parse(t, string(data))
	s := Compile(d, "x/aprendizados.arec")
	if len(s.Issues) > 0 {
		t.Fatal(messages(s.Issues))
	}
	if s.Name != "Aprendizado" || s.Key != "chave" || !strings.HasPrefix(s.Doc, "o que funciona") || s.Open {
		t.Fatalf("%+v", s)
	}
	if !reflect.DeepEqual(s.Sort, []SortKey{{Field: "data"}}) {
		t.Fatalf("sort %+v", s.Sort)
	}
	st := s.Def("status")
	if st.Type.Kind != "enum" || !st.Required || len(st.Type.Values) != 6 || st.Type.Values[1].Doc != "padrão nos dados, sem teste isolado" {
		t.Fatalf("status %+v", st)
	}
	or := s.Def("origem")
	if !or.Warn || len(or.Targets) != 2 || or.Targets[0] != (Target{"record", "canais.arec", or.Targets[0].Line}) || or.Targets[1].Path != "../estudos/{}.md" {
		t.Fatalf("origem %+v", or)
	}
	if !s.Def("testes").List || s.Def("licao").Type.Kind != "text" || s.IsList("licao") {
		t.Fatal("testes/licao")
	}
	if got := strings.Join(s.Order(), " "); !strings.HasPrefix(got, "chave data canal area status") {
		t.Fatalf("order %s", got)
	}
	res := Validate(d, "")
	if errs := res.Errors(); len(errs) > 0 {
		t.Fatal(messages(errs))
	}
	// without a file context, references are reported as not checked
	if got := messages(res.Issues); !strings.Contains(got, "Aprendizado: field testes: references not checked: leituras.arec: no file context") ||
		!strings.Contains(got, "field memoria: references not checked: ../../memory/{}.md: no file context") {
		t.Fatal(messages(res.Issues))
	}
	// no %type: the name is the file name
	if s := Compile(parse(t, "%agentrec 1\n"), "/a/b/tarefas.arec"); s.Name != "tarefas" || !s.Open {
		t.Fatalf("%+v", s)
	}
}

func TestHeaderErrors(t *testing.T) { // RN-12 to RN-14, casos de borda
	d := parse(t, `%agentrec 1
%type Bad Name
%key a + b
%sort -nada x-y
%bogus 1
%field a line
%field a int
%field b nope
%field c list list
%field d list text
%field e enum
%field f ref
%field g int required unique optional
  values:
    x
  doc: ok
  color: red
%field h enum
  values: a, b
%field i line
  derive: a ([)
%field j line required
  derive: a ^(.)
%field k datetime
  role: expires
%field l date
  role: expires
%field m ref
  record: outro.arec
  role: supersedes
%field n ref
  record: sem-extensao
  file: sem-placeholder
  broken: talvez
%field o enum
  values:
    ok
    com espaço
    ok
%key a
%type Outro
`)
	got := messages(Compile(d, "x/t.arec").Issues)
	for _, want := range []string{
		`line 2: t: invalid type name "Bad Name"`,
		`line 3: t: composite keys are not supported yet`,
		"line 5: t: unknown directive %bogus",
		"line 7: t: field a: a is declared twice (first at line 6)",
		`line 8: t: field b: unknown type "nope"`,
		"line 9: t: field c: a list of lists is not supported",
		"line 10: t: field d: list items have one line each",
		"line 11: t: field e: enum needs its values",
		"line 12: t: field f: ref needs a destination",
		`line 13: t: field g: unknown option "optional"`,
		"line 14: t: field g: values does not apply to a int field (only enum)",
		`line 17: t: field g: unknown property "color"`,
		"line 19: t: field h: write the values one per line",
		"line 21: t: field i: invalid regex /([)/",
		"line 22: t: field j: a derived field is computed, so it cannot be required",
		"line 26: t: field l: role expires needs a datetime field",
		"line 28: t: field m: role supersedes needs 'record:' pointing to this same file",
		`line 32: t: field n: record needs an .arec file, got "sem-extensao"`,
		`line 33: t: field n: file needs a pattern with {} for the value`,
		`line 34: t: field n: broken is error or warn, got "talvez"`,
		`line 38: t: field o: invalid enum value "com espaço"`,
		`line 39: t: field o: enum value "ok" appears twice`,
		"line 40: t: %key appears twice (first at line 3)",
		"line 41: t: %type appears twice (first at line 2)",
		`line 4: t: %sort value "x-y" is not a field`,
		"warning: line 4: t: field nada: %sort field nada is not a field of t; it is ignored",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q", want)
		}
	}
	if t.Failed() {
		t.Log(got)
	}
}

func TestInference(t *testing.T) { // RN-17
	d := parse(t, "%agentrec 1\n\nId: 1\nN: 10\nT:\n  - a\n  - b\nD: 2026-01-01\nW: 2026-01-01T10:00:00Z\n\nId: 2\nN: 2.5\nX: |\n  y\n  z\n")
	s := Compile(d, "")
	got := map[string]string{}
	for _, f := range s.Inferred {
		got[f.Name] = f.Inferred
	}
	want := map[string]string{"Id": "int", "N": "decimal", "T": "line", "D": "date", "W": "datetime", "X": "text"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	if !s.Open || !s.IsList("T") || s.Info("Id").Count != 2 || s.Info("X").Count != 1 || !s.Known("X") || s.Kind("N") != "number" || s.Kind("W") != "date" {
		t.Fatal("stats wrong")
	}
}

func TestTypeChecks(t *testing.T) { // RN-18
	cases := []struct{ kind, ok, bad string }{
		{"int", "-15", "0x1F"},
		{"int", "+3", "1.5"},
		{"decimal", "-2.5", "2,5"},
		{"decimal", ".5", "1e3"},
		{"bool", "true", "yes"},
		{"line", "x", "a\nb"},
		{"email", "a@b.org", "a@b"},
		{"uuid", "123e4567-e89b-12d3-a456-426614174000", "123"},
		{"date", "2026-12-31", "2026-12-31T10:00:00-03:00"},
		{"date", "2026-02-28", "27/11/2026"},
		{"datetime", "2026-12-31T10:00:00-03:00", "2026-12-31T10:00:00"},
		{"datetime", "2026-12-31T10:00:00.5Z", "2026-12-31"},
	}
	for _, c := range cases {
		ty := &Type{Kind: c.kind}
		if msg := ty.Check(c.ok); msg != "" {
			t.Errorf("%s: %q should be valid: %s", c.kind, c.ok, msg)
		}
		if msg := ty.Check(c.bad); msg == "" {
			t.Errorf("%s: %q should fail", c.kind, c.bad)
		}
	}
	e := &Type{Kind: "enum", Values: []EnumValue{{Value: NFC("interação")}}}
	if e.Check("interação") != "" || e.Check("interacao") == "" { // NFD input matches (RN-16)
		t.Fatal("enum NFC")
	}
	for in, want := range map[string]string{"72,6": "72.6", "-0,5": "-0.5", "1.000,5": "1.000,5", "a,b": "a,b", "72": "72"} {
		if got := CommaDecimal(in); got != want {
			t.Errorf("CommaDecimal(%q) = %q", in, got)
		}
	}
}

func TestValidateInvalidFile(t *testing.T) {
	data, _ := os.ReadFile("../../testdata/invalid/many.arec")
	d := parse(t, string(data))
	path := "../../testdata/invalid/many.arec"
	res := ValidateWith(d, path, func(p string) (*Schema, map[string]bool, string, bool) {
		if p != "people.arec" {
			return nil, nil, "unexpected " + p, false
		}
		return Compile(parse(t, "%agentrec 1\n%key login\n\n%field login line\n"), ""), map[string]bool{"ana": true}, "", true
	})
	var got []string
	for _, i := range res.Issues {
		got = append(got, i.String())
	}
	sort.Strings(got)
	want := []string{
		`line 28: Task t1: field Id: duplicate key "t1"`,
		`line 30: Task t1: field Status: "doing" is not allowed; allowed: pending, done`,
		`line 31: Task t1: field Points: "2.5" is not an integer`,
		`line 32: Task t1: field Owner: "zeca" does not exist in people.arec`,
		`line 33: Task t1: field Code: value "ABC" is already used by another record`,
		`line 34: Task t1: field Mail: "not-an-email" is not an email address`,
		`line 35: Task t1: field Due: "Tue, 27 Nov 2026" is not a date; use YYYY-MM-DD, e.g. 2026-12-31`,
		`line 36: Task t1: field Extra: Extra is not declared; declare it with '%field Extra TYPE' or remove it`,
		`line 40: Task t3: field Until: "2026-12-31" is not a date and time with time zone; use e.g. 2026-12-31T23:59:00-03:00`,
		`line 42: Task t3: field Title: Title is not a list; write it as 'Title: value'`,
		`line 51: Task t4: field @created: @created: "ontem" is not a date and time with time zone`,
		`warning: line 50: Task t4: field Tags: empty list item (it is dropped on the next write)`,
	}
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("issues\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestSupersedes(t *testing.T) { // RN-29, RN-30
	d := parse(t, "%agentrec 1\n%key Id\n\n%field Id line\n%field Sub list ref\n  record: f.arec\n  role: supersedes\n\n"+
		"Id: a\nSub:\n  - b\n\nId: b\nSub: a\n\nId: c\nSub:\n  - zz\n  - c\n")
	res := Validate(d, "dir/f.arec")
	got := messages(res.Errors())
	for _, want := range []string{"cycle", `superseded record "zz" does not exist`, "line 19: f c: field Sub: a record cannot supersede itself"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if s := res.Schema; s.Supersedes != "Sub" {
		t.Fatalf("%+v", s)
	}
}

func TestKeyNorm(t *testing.T) { // RN-25
	d := parse(t, "%agentrec 1\n%key Id\n\n%field Id int\n%field Pai ref\n  record: n.arec\n\nId: 01\nPai: 1\n\nId: 1\n\nId: 2\nPai: 1.0\n")
	got := messages(Validate(d, "n.arec").Errors())
	if strings.Count(got, "duplicate key") != 1 || !strings.Contains(got, `field Id: duplicate key "1"`) {
		t.Fatalf("numeric keys 01 and 1 must collide:\n%s", got)
	}
	if strings.Contains(got, "does not exist") {
		t.Fatalf("references 1 and 1.0 must resolve to the numeric key 1:\n%s", got)
	}
	d = parse(t, "%agentrec 1\n%key Id\n\n%field Id line\n\nId: 01\n\nId: 1\n")
	if errs := Validate(d, "").Errors(); len(errs) > 0 {
		t.Fatalf("text keys 01 and 1 differ: %s", messages(errs))
	}
}

func TestFileRefs(t *testing.T) { // RN-24, RN-25, CA-9
	dir := t.TempDir()
	_ = os.MkdirAll(dir+"/estudos/sub dir", 0o755)
	_ = os.WriteFile(dir+"/estudos/intro.md", nil, 0o644)
	_ = os.WriteFile(dir+"/estudos/sub dir/x.md", nil, 0o644)
	_ = os.WriteFile(dir+"/canais.arec", []byte("%agentrec 1\n%key chave\n\n%field chave line\n\nchave: ricks\n"), 0o644)
	src := "%agentrec 1\n%key k\n\n%field k line\n%field origem ref\n  record: canais.arec\n  file: estudos/{}.md\n  broken: warn\n%field nota ref\n  file: estudos/sub dir/{}.md\n\n" +
		"k: 1\norigem: ricks\nnota: x\n\nk: 2\norigem: intro\n\nk: 3\norigem: nada\n\nk: 4\norigem: ../segredo\nnota: ../x\n"
	d := parse(t, src)
	ext := func(p string) (*Schema, map[string]bool, string, bool) {
		data, err := os.ReadFile(dir + "/" + p)
		if err != nil {
			return nil, nil, err.Error(), false
		}
		cd := parse(t, string(data))
		return Compile(cd, dir+"/"+p), map[string]bool{"ricks": true}, "", true
	}
	got := messages(ValidateWith(d, dir+"/a.arec", ext).Issues)
	want := []string{
		`warning: line 20: a 3: field origem: "nada" does not exist in canais.arec, and file estudos/nada.md does not exist`,
		`line 23: a 4: field origem: "../segredo" does not exist in canais.arec, and "../segredo" leaves the folder of the pattern (..)`, // refused even with warn
		`line 24: a 4: field nota: "../x" leaves the folder of the pattern (..)`,
	}
	if strings.Count(got, "\n")+1 != len(want) {
		t.Fatalf("got:\n%s", got)
	}
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Fatalf("missing %q in:\n%s", w, got)
		}
	}
}

func TestBrokenHeaderStillValidates(t *testing.T) { // RN-6, CA-4
	d := parse(t, "%agentrec 1\n%key Id\n\n%field Id line\n%field N int\n  cor: azul\n%field X nope\n\nId: 1\nN: dois\n\tsolto\n")
	got := messages(Validate(d, "").Issues)
	for _, want := range []string{
		`line 6: field N: unknown property "cor"`,
		`line 7: field X: unknown type "nope"`,
		`line 10: record 1: field N: "dois" is not an integer`,
		"line 11: tab in indentation",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestFileWildcard(t *testing.T) { // #20
	dir := t.TempDir()
	_ = os.MkdirAll(dir+"/estudos/sub", 0o755)
	for _, f := range []string{"2026-11-26-primeiros-3s.md", "2026-11-25-intro.md", "2026-12-01-intro.md", "sub/2026-11-20-fundo.md"} {
		_ = os.WriteFile(dir+"/estudos/"+f, nil, 0o644)
	}
	src := "%agentrec 1\n%key k\n\n%field k line\n%field origem ref\n  file: estudos/*-{}.md\n\n" +
		"k: 1\norigem: primeiros-3s\n\nk: 2\norigem: intro\n\nk: 3\norigem: nada\n\nk: 4\norigem: fundo\n\nk: 5\norigem: a*b\n"
	got := messages(Validate(parse(t, src), dir+"/a.arec").Issues)
	want := []string{
		`warning: line 12: a 2: field origem: "intro" matches 2 files (2026-11-25-intro.md, 2026-12-01-intro.md); rename one so the reference is not ambiguous`,
		`line 15: a 3: field origem: no file matches estudos/*-nada.md`,
		`line 18: a 4: field origem: no file matches estudos/*-fundo.md`, // * does not cross folders
		`line 21: a 5: field origem: "a*b" has *, ?, [ or \, which a pattern with * cannot match literally`,
	}
	if strings.Count(got, "\n")+1 != len(want) {
		t.Fatalf("got:\n%s", got)
	}
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Fatalf("missing %q in:\n%s", w, got)
		}
	}
	bad := "%agentrec 1\n\n%field o ref\n  file: x/**/{}.md\n%field p ref\n  file: x/?{}.md\n"
	if got := messages(Compile(parse(t, bad), "").Issues); strings.Count(got, "file patterns accept only *") != 2 {
		t.Fatalf("%s", got)
	}
}
