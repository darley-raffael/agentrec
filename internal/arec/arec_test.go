package arec

import (
	"os"
	"strings"
	"testing"
)

func parse(t *testing.T, s string) *Document {
	t.Helper()
	d, err := Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func issues(d *Document) string {
	var out []string
	for _, i := range d.Issues {
		out = append(out, i.Error())
	}
	return strings.Join(out, "\n")
}

func TestVersion(t *testing.T) { // RN-1
	for _, c := range []struct{ in, want string }{
		{"", "not an agentrec file"},
		{"%rec: Fato\n\nId: 1\n", "not an agentrec file"},
		{"chave: x\n", "not an agentrec file"},
		{"%agentrec 2\n", "format version 2"},
		{"%agentrec x\n", "invalid format version"},
		{"%agentrec\n", "expected '%agentrec 1'"},
	} {
		if _, err := Parse([]byte(c.in)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v", c.in, err)
		}
	}
	d := parse(t, "# comentário antes\n\n%agentrec 1\n")
	if d.Version != 1 || len(d.Records()) != 0 {
		t.Fatalf("%+v", d)
	}
}

func TestExample(t *testing.T) { // RN-3, RN-7, RN-12, RN-13, RN-15
	data, err := os.ReadFile("../../testdata/arec/aprendizados.arec")
	if err != nil {
		t.Fatal(err)
	}
	d := parse(t, string(data))
	if len(d.Issues) > 0 {
		t.Fatal(issues(d))
	}
	if string(d.Bytes()) != string(data) {
		t.Fatal("round trip changed the file")
	}
	h := d.Header()
	var names []string
	for _, n := range h {
		names = append(names, n.Name)
	}
	if got := strings.Join(names, " "); !strings.HasPrefix(got, "%agentrec %type %key %sort %field %field") {
		t.Fatalf("directives: %s", got)
	}
	if h[1].Value != "Aprendizado" || h[1].Children[0].Name != "doc" || !strings.HasPrefix(h[1].Children[0].Value, "o que funciona") {
		t.Fatalf("%%type: %+v", h[1])
	}
	var status, origem Node
	for _, n := range h {
		switch {
		case strings.HasPrefix(n.Value, "status "):
			status = n
		case strings.HasPrefix(n.Value, "origem "):
			origem = n
		}
	}
	vals, _ := status.Child("values")
	if len(vals.Children) != 6 || vals.Children[3].Name != "testada-falhou" || !strings.HasPrefix(vals.Children[3].Value, "testada com 1") {
		t.Fatalf("values: %+v", vals)
	}
	if origem.Value != "origem ref" || len(origem.Children) != 4 || origem.Children[1].Name != "file" || origem.Children[1].Value != "../estudos/{}.md" {
		t.Fatalf("origem: %+v", origem)
	}

	recs := d.Records()
	if len(recs) != 2 {
		t.Fatalf("records: %d", len(recs))
	}
	r := recs[0]
	if got := r.GetAll("testes"); strings.Join(got, ",") != "C004@44h,C002@48h" {
		t.Fatalf("testes: %v", got)
	}
	if f, _ := r.Field("memoria"); !f.List || len(f.Items) != 1 {
		t.Fatalf("memoria: %+v", f)
	}
	if m, ok := r.GetMeta("created"); !ok || m.At != "2026-11-24T10:00:00-03:00" || m.By != "agent:canal" {
		t.Fatalf("meta: %+v", r.Meta)
	}
	if v, _ := recs[1].Get("licao"); v != "Capa com contradição visível segura o clique,\nmas só quando o título não repete a contradição." {
		t.Fatalf("licao: %q", v)
	}
	if r.ItemLine("testes", 1) != r.FieldLine("testes")+2 {
		t.Fatalf("item line %d, field line %d", r.ItemLine("testes", 1), r.FieldLine("testes"))
	}
}

func TestForms(t *testing.T) { // RN-7, RN-9
	d := parse(t, "%agentrec 1\n\n"+
		"a: x\n"+
		"b:\n"+
		"c:  dois espaços\n"+
		"d: |\n  linha 1\n\n    recuada\n  linha 3\n"+
		"e:\n  - um\n  -\n  - três\n"+
		"f: valor # não é comentário\n")
	if len(d.Issues) > 0 {
		t.Fatal(issues(d))
	}
	r := d.Records()[0]
	want := map[string]string{"a": "x", "b": "", "c": " dois espaços", "d": "linha 1\n\n  recuada\nlinha 3", "f": "valor # não é comentário"}
	for k, v := range want {
		if got, _ := r.Get(k); got != v {
			t.Errorf("%s: %q", k, got)
		}
	}
	if got := r.GetAll("e"); len(got) != 3 || got[1] != "" || got[2] != "três" {
		t.Errorf("e: %q", got)
	}
}

func TestBlankLineInBlock(t *testing.T) { // RN-9, CA-5
	in := "%agentrec 1\n\na: |\n  um\n\n  dois\n\nb: x\n"
	d := parse(t, in)
	recs := d.Records()
	if len(recs) != 2 {
		t.Fatalf("records: %d (%s)", len(recs), issues(d))
	}
	if v, _ := recs[0].Get("a"); v != "um\n\ndois" {
		t.Fatalf("%q", v)
	}
	// a blank line followed by a field ends the block (and the record)
	d = parse(t, "%agentrec 1\n\na: |\n  um\n\nb: x\n")
	if len(d.Records()) != 2 {
		t.Fatal("the blank line should end the record")
	}
	// canonical form round trips
	r := NewRecord([]Field{{Name: "a", Value: "um\n\n  dois\n|"}, {Name: "b", Value: " x "}, {Name: "c", Value: "|"}})
	doc := New()
	doc.InsertAfter(nil, r)
	back := parse(t, string(doc.Bytes()))
	got := back.Records()[0]
	for _, f := range r.Fields() {
		if v, _ := got.Get(f.Name); v != f.Value {
			t.Errorf("%s: %q, want %q\n%s", f.Name, v, f.Value, doc.Bytes())
		}
	}
}

func TestSyntaxIssues(t *testing.T) { // RN-6, RN-8, RN-10, RN-11, CA-4
	in := "%agentrec 1\n%field a line\n  doc: ok\n\tdoc: tab\n\n" +
		"a: 1\n  solta\n" +
		"b:\n  não é item\n" +
		"a: 2\n" +
		"@created: 2026-11-28T10:00:00-03:00 agent:x\n" +
		"c: depois\n" +
		"@outro: x\n" +
		"@created: 2026-11-28T10:00:00-03:00 agent:x\n" +
		"1x: nome ruim\n" +
		"sem dois pontos\n\n" +
		"%field tarde line\n\n" +
		"d: |\n\tcom tab\n"
	d := parse(t, in)
	got := issues(d)
	for _, want := range []string{
		"line 4: tab in indentation",
		"line 7: indented line outside a block",
		"line 9: indented line under b",
		"line 10: field a appears more than once",
		"line 12: field c after a provenance line",
		"line 13: unknown provenance line",
		"line 14: @created appears more than once",
		`line 15: invalid field name "1x"`,
		`line 16: expected 'field: value'`,
		"line 18: directives must come before the first record",
		"line 21: tab in indentation",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	// the file is still read and written back untouched
	if string(d.Bytes()) != in {
		t.Fatal("round trip changed the file")
	}
	if len(d.Records()) != 2 {
		t.Fatalf("records: %d", len(d.Records()))
	}
}

func TestHeaderThenRecordWithoutBlank(t *testing.T) {
	d := parse(t, "%agentrec 1\n%field a line\na: 1\n")
	if len(d.Issues) > 0 || len(d.Records()) != 1 || len(d.Header()) != 2 {
		t.Fatalf("%s %+v", issues(d), d.Blocks)
	}
}

func TestPreservation(t *testing.T) { // RN-34, CA-3
	in := "# topo\r\n%agentrec 1\r\n%field a line\r\n%field b line\r\n%field c list line\r\n\r\n" +
		"a:    à mão\r\n# comentário\r\nb: 1\r\n\r\n\r\n" +
		"a: dois\r\nb: 2\r\n"
	d := parse(t, in)
	if string(d.Bytes()) != in {
		t.Fatal("round trip changed the file")
	}
	order := []string{"a", "b", "c"}
	recs := d.Records()
	recs[1].Set("c", []string{"x", "y"}, true, order)
	recs[1].SetMeta("updated", "2026-11-29T10:00:00-03:00", "agent:t")
	out := string(d.Bytes())
	want := "# topo\r\n%agentrec 1\r\n%field a line\r\n%field b line\r\n%field c list line\r\n\r\n" +
		"a:    à mão\r\n# comentário\r\nb: 1\r\n\r\n\r\n" +
		"a: dois\r\nb: 2\r\nc:\r\n  - x\r\n  - y\r\n@updated: 2026-11-29T10:00:00-03:00 agent:t\r\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestSetOrder(t *testing.T) { // D-5
	order := []string{"a", "b", "c", "d"}
	r := NewRecord([]Field{{Name: "d", Value: "4"}, {Name: "x", Value: "?"}, {Name: "b", Value: "2"}})
	r.Set("c", []string{"3"}, false, order) // after b, the last field declared before c
	r.Set("a", []string{"1"}, false, order) // nothing declared before: before the first field
	r.Set("z", []string{"9"}, false, order) // not declared: at the end
	r.Set("b", []string{"dois"}, false, order)
	var got []string
	for _, f := range r.Fields() {
		got = append(got, f.Name+"="+f.Value)
	}
	if strings.Join(got, " ") != "a=1 d=4 x=? b=dois c=3 z=9" {
		t.Fatalf("%v", got)
	}
	r.Set("x", nil, false, order)
	r.Append("c", []string{"mais"}, order)
	r.Append("e", []string{"novo"}, order)
	if f, _ := r.Field("c"); !f.List || strings.Join(f.Items, ",") != "3,mais" {
		t.Fatalf("append: %+v", f)
	}
	if _, ok := r.Field("x"); ok {
		t.Fatal("x should be removed")
	}
}

func TestCloneIsDeep(t *testing.T) {
	d := parse(t, "%agentrec 1\n\na:\n  - 1\n")
	c := d.Clone()
	c.Records()[0].Append("a", []string{"2"}, nil)
	c.Records()[0].SetMeta("created", "x", "y")
	if got := d.Records()[0].GetAll("a"); len(got) != 1 || len(d.Records()[0].Meta) != 0 {
		t.Fatalf("original changed: %v", got)
	}
}

func TestNewAndInsert(t *testing.T) {
	d := New()
	d.InsertAfter(nil, NewRecord([]Field{{Name: "a", Value: "1"}}))
	d.InsertAfter(nil, NewRecord([]Field{{Name: "a", Value: "2"}}))
	if got := string(d.Bytes()); got != "%agentrec 1\n\na: 1\n\na: 2\n" {
		t.Fatalf("%q", got)
	}
	d.Remove(d.Records()[0])
	if got := string(d.Bytes()); got != "%agentrec 1\n\na: 2\n" {
		t.Fatalf("%q", got)
	}
}

func TestCheckValue(t *testing.T) {
	if CheckValue("a\r\nb") == nil || CheckValue("a\n") == nil || CheckValue("a\n  ") == nil || CheckValue("a\nb") != nil || CheckValue(" ") != nil {
		t.Fatal("CheckValue")
	}
	if CheckItem("a\nb") == nil || CheckItem("a, b") != nil {
		t.Fatal("CheckItem")
	}
}

func TestNoFinalNewline(t *testing.T) {
	d := parse(t, "%agentrec 1\r\n\r\na: 1")
	if string(d.Bytes()) != "%agentrec 1\r\n\r\na: 1" || d.LE != "\r\n" {
		t.Fatal("round trip")
	}
	d.InsertAfter(nil, NewRecord([]Field{{Name: "a", Value: "2"}}))
	if got := string(d.Bytes()); got != "%agentrec 1\r\n\r\na: 1\r\n\r\na: 2\r\n" {
		t.Fatalf("%q", got)
	}
}
