package importer

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/darley-raffael/agentrec/internal/arec"
	"github.com/darley-raffael/agentrec/internal/schema"
)

var now = time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)

func run(t *testing.T, input string, o Options) string {
	t.Helper()
	o.Now = now
	out, _, err := Run(strings.NewReader(input), o)
	if err != nil {
		t.Fatal(err)
	}
	valid(t, out, o.Output)
	return out
}

// valid checks that the output is an .arec file without errors.
func valid(t *testing.T, text, path string) {
	t.Helper()
	d, err := arec.Parse([]byte(text))
	if err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	if errs := schema.Validate(d, path).Errors(); len(errs) > 0 {
		t.Fatalf("%s\n%s", errs[0].String(), text)
	}
}

func TestCSV(t *testing.T) {
	csv := "\xef\xbb\xbfid,data,views,canal,nota,Título,1ª visita,ok,quando\n" +
		"C1,2026-11-20,810,zeca,7.5,A,x,true,2026-11-22T10:00:00-03:00\n" +
		"C2,2026-11-21,7641,imensitude,8,B,,false,2026-11-22T11:00:00Z\n" +
		"C3,2026-11-22,100,zeca,9,C,y,true,2026-11-23T10:00:00-03:00\n"
	out := run(t, csv, Options{Key: "id", Source: "dados/leituras.csv"})
	for _, want := range []string{
		"%agentrec 1\n# Imported from leituras.csv by agentrec import on 2026-11-28.\n",
		"%type leituras\n%key id\n",
		"%field id line\n", "%field data date required\n", "%field views int required\n",
		"%field canal enum required\n  values:\n    zeca\n    imensitude\n",
		"%field nota decimal required\n", "%field ok bool required\n", "%field quando datetime required\n",
		"%field Titulo line required\n", "%field F_1_visita line\n",
		"id: C1\ndata: 2026-11-20\n", "F_1_visita: x\n",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
	// the type name comes from -t, else from the output, else from the source
	if out := run(t, "a\n1\n", Options{Type: "Coisa", Source: "a.csv"}); !strings.Contains(out, "%type Coisa\n") {
		t.Fatal(out)
	}
	if out := run(t, "a\n1\n", Options{Source: "a.csv", Output: "x/minha-lista.arec"}); !strings.Contains(out, "%type minha_lista\n") {
		t.Fatal(out)
	}
}

func TestJSON(t *testing.T) {
	in := `[{"id":"a","tags":["x","y"],"opcoes":{"t":1,"rede":{"p":8080}},"texto":"duas\nlinhas"},{"id":"b","tags":[],"texto":null}]`
	out := run(t, in, Options{Type: "X", Key: "id", Source: "x.json"})
	for _, want := range []string{"%field tags list line\n", "%field texto text\n", "tags:\n  - x\n  - y\n", "opcoes_t: 1\n", "opcoes_rede_p: 8080\n", "texto: |\n  duas\n  linhas\n"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "nested") {
		t.Fatalf("objects are flattened only:\n%s", out)
	}
	jsonl := "{\"id\":1,\"v\":\"a\"}\n\n{\"id\":2,\"v\":\"a\"}\n"
	if out := run(t, jsonl, Options{Type: "L", Key: "id", Source: "x.jsonl"}); !strings.Contains(out, "%field id int\n") || !strings.Contains(out, "%field v enum required\n  values:\n    a\n") {
		t.Fatalf("jsonl:\n%s", out)
	}
}

func TestErrors(t *testing.T) {
	cases := map[string]struct {
		in string
		o  Options
	}{
		`records 1 and 2 have the same key id = "1"`:    {"id\n1\n1\n", Options{Type: "A", Key: "id", Source: "a.csv"}},
		"key field nada does not exist":                 {"id\n1\n", Options{Type: "A", Key: "nada", Source: "a.csv"}},
		"CSV line 3":                                    {"a,b\n1,2\n3\n", Options{Type: "A", Source: "a.csv"}},
		`"a b" and "a-b" both become the field a_b`:     {"a b,a-b\n1,2\n", Options{Type: "A", Source: "a.csv"}},
		"lists can only hold text, numbers or booleans": {`[{"a":[[1]]}]`, Options{Type: "A", Source: "a.json"}},
		"JSON input must be an array of objects":        {`{"a":1}`, Options{Type: "A", Source: "a.json"}},
		"JSONL line 2":                                  {"{\"a\":1}\n{oops\n", Options{Type: "A", Source: "a.jsonl"}},
		"cannot tell the format":                        {"", Options{Type: "A", Source: "a.txt"}},
		"invalid type name":                             {"", Options{Type: "1x", Source: "a.csv"}},
		"pass --type NAME":                              {"a\n1\n", Options{Source: "-", From: "csv"}},
		"a list item cannot contain a line break":       {`[{"a":["x\ny"]}]`, Options{Type: "A", Source: "a.json"}},
		"the key id cannot be a list":                   {`[{"id":["x"]}]`, Options{Type: "A", Key: "id", Source: "a.json"}},
	}
	for want, c := range cases {
		c.o.Now = now
		if _, _, err := Run(strings.NewReader(c.in), c.o); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	// empty source: header only; schema-only drops records
	if out := run(t, "", Options{Type: "A", Source: "a.json"}); !strings.HasSuffix(out, "%type A\n\n") {
		t.Fatalf("empty:\n%q", out)
	}
	if out := run(t, "id\n1\n", Options{Type: "A", Key: "id", Source: "a.csv", SchemaOnly: true}); strings.Contains(out, "id: 1") || !strings.Contains(out, "%key id") {
		t.Fatalf("schema-only:\n%s", out)
	}
}

func TestFieldName(t *testing.T) {
	for in, want := range map[string]string{"Título": "Titulo", "1ª visita": "F_1_visita", "ação/preço": "acao_preco", "___": "F", "ok": "ok"} {
		if got := FieldName(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestReviewFixes(t *testing.T) {
	errs := map[string]struct {
		in string
		o  Options
	}{
		`CSV header has the column "a" twice`:            {"a,a\n1,2\n", Options{Type: "A", Source: "a.csv"}},
		`"a.b" and "a_b" both become the field a_b`:      {`[{"a":{"b":1},"a_b":2}]`, Options{Type: "A", Source: "a.json"}},
		`records 1 and 2 have the same key id = "1"`:     {"id,v\n01,a\n1,b\n", Options{Type: "A", Key: "id", Source: "a.csv"}},
		"unexpected content after the array":             {`[{"a":1}] lixo`, Options{Type: "A", Source: "a.json"}},
		"JSON line 3 (record 2): expected a JSON object": {"[\n{\"a\":1},\n2\n]", Options{Type: "A", Source: "a.json"}},
	}
	for want, c := range errs {
		c.o.Now = now
		if _, _, err := Run(strings.NewReader(c.in), c.o); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	// numbers only in the forms the format reads; enum values with any letters
	out := run(t, "i,r,e,s,b\n+5,1.,-,1e5,ação\n3,2.5,-,2,ação\n", Options{Type: "A", Source: "a.csv"})
	for _, want := range []string{"%field i int", "%field r decimal", "%field e enum", "%field s line", "%field b enum required\n  values:\n    ação\n"} {
		if !strings.Contains(out, want) {
			t.Fatalf("want %q:\n%s", want, out)
		}
	}
	// ';' separator; a value made only of spaces is empty
	out = run(t, "a;b\n1;  \n2;x\n", Options{Type: "A", Source: "a.csv"})
	if !strings.Contains(out, "%field a int required\n") || strings.Contains(out, "b:  ") {
		t.Fatalf("semicolon / blank:\n%s", out)
	}
}

const recfile = `%rec: Aprendizado
%doc: lições
%key: chave
%mandatory: data status
%type: data date
%type: status enum hipotese regra
%type: nota real
%type: pontos range 0 10
%type: Substitui rec Aprendizado
%agentrec_supersedes: Substitui
%agentrec_list: testes ,
%agentrec_ref: testes leituras.rec Leitura warn
%agentrec_derive: prefixo chave ^([a-z]+)
%agentrec_doc: status.regra confirmada várias vezes
%agentrec_doc: testes leituras que provam
%agentrec_nested: Opcoes
%agentrec_expires: Validade
%type: Validade date
%sort: data
%constraint: pontos > 0

chave: camera-parada
data: 2026-11-24
status: regra
nota: 7.5
pontos: 3
testes: C1, C2
Fontes: a
Fontes: b
Obs: duas
+ linhas
Validade: 2027-01-01T00:00:00-03:00
Created_by: agent:canal
Created_at: 2026-11-24T10:00:00-03:00
Updated_by: agent:x
Updated_at: 2026-11-25T10:00:00-03:00

chave: capa
data: 2026-11-25
status: hipotese
Substitui: camera-parada
`

func TestFromRecfile(t *testing.T) { // RN-36 to RN-39, CA-15
	out, warnings, err := Run(strings.NewReader(recfile), Options{Source: "a.rec", Output: "dados/aprendizados.arec", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"%agentrec 1\n# Imported from a.rec by agentrec import on 2026-11-28.\n%type Aprendizado\n  doc: lições\n%key chave\n%sort data\n",
		"%field chave line\n",
		"%field data date required\n",
		"%field status enum required\n  values:\n    hipotese\n    regra: confirmada várias vezes\n",
		"%field nota decimal\n",
		"%field pontos int\n",
		"%field Substitui ref\n  record: aprendizados.arec\n  role: supersedes\n",
		"%field testes list ref\n  doc: leituras que provam\n  record: leituras.arec\n  broken: warn\n",
		"%field prefixo line\n  derive: chave ^([a-z]+)\n",
		"%field Validade datetime\n  role: expires\n",
		"%field Fontes list line\n",
		"%field Obs text\n",
		"testes:\n  - C1\n  - C2\n",
		"Obs: |\n  duas\n  linhas\n",
		"@created: 2026-11-24T10:00:00-03:00 agent:canal\n@updated: 2026-11-25T10:00:00-03:00 agent:x\n",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Created_by") || strings.Contains(out, "prefixo:") {
		t.Fatalf("provenance and derived fields are not fields:\n%s", out)
	}
	all := strings.Join(warnings, "\n")
	for _, want := range []string{
		"%constraint has no equivalent", "%agentrec_nested was dropped",
		"pontos: range 0..10 has no equivalent", "testes: references leituras.rec, which must also be imported (as leituras.arec)",
		"testes: the reference named the type Leitura",
	} {
		if !strings.Contains(all, want) {
			t.Fatalf("warning %q missing:\n%s", want, all)
		}
	}
	d, _ := arec.Parse([]byte(out))
	if errs := schema.Validate(d, "dados/aprendizados.arec").Errors(); len(errs) > 0 {
		t.Fatalf("%s\n%s", errs[0].String(), out)
	}
}

func TestFromRecfileTypes(t *testing.T) { // RN-38
	multi := "%rec: A\n%key: Id\n\nId: 1\n\n%rec: B\n%type: Pai rec A\n\nPai: 1\n"
	_, _, err := Run(strings.NewReader(multi), Options{Source: "m.rec", Now: now})
	if err == nil || !strings.Contains(err.Error(), "choose one with --type (one of: A, B)") {
		t.Fatal(err)
	}
	out, warnings, err := Run(strings.NewReader(multi), Options{Type: "B", Source: "m.rec", Now: now})
	if err != nil || !strings.Contains(out, "%field Pai line\n") || !strings.Contains(strings.Join(warnings, "\n"), "reference to the type A of the same recfile") {
		t.Fatalf("%v %v\n%s", err, warnings, out)
	}
	if _, _, err := Run(strings.NewReader(multi), Options{Type: "C", Source: "m.rec", Now: now}); err == nil || !strings.Contains(err.Error(), `type "C" does not exist`) {
		t.Fatal(err)
	}
	if _, _, err := Run(strings.NewReader("Id: 1\n"), Options{Key: "Id", Source: "m.rec", Now: now}); err == nil || !strings.Contains(err.Error(), "--key does not apply") {
		t.Fatal(err)
	}
	// untyped records and the fixture used by the tests of other packages
	if out := run(t, "Id: 1\nTag: a\nTag: b\n", Options{Source: "m.rec"}); !strings.Contains(out, "%field Tag list line\n") || strings.Contains(out, "%type") {
		t.Fatalf("untyped:\n%s", out)
	}
	data, err := os.ReadFile("../../testdata/rec/memoria.rec")
	if err != nil {
		t.Fatal(err)
	}
	out = run(t, string(data), Options{Source: "memoria.rec", Output: "memoria.arec"})
	if strings.Count(out, "\nId: ") != 50 {
		t.Fatalf("records: %d", strings.Count(out, "\nId: "))
	}
}

func TestFromRecfileReviewFixes(t *testing.T) {
	in := "%rec: N\n%doc: Notas\n+ segunda linha\n%key: Id\n%auto: Id\n%sort: Created_at\n\n" +
		"Id: 1\nCreated_at: 2026-11-02 10:00:00\nCreated_by: agente com espaço\n\n" +
		"Id: 2\nUpdated_by: só o ator\n"
	out, warnings, err := Run(strings.NewReader(in), Options{Source: "n.rec", Output: "n.arec", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	valid(t, out, "n.arec")
	for _, want := range []string{"  doc: Notas segunda linha\n", "%sort @created\n", "%field Id int\n  auto:\n",
		"@created: 2026-11-02T10:00:00Z agente_com_espaço\n"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
	all := strings.Join(warnings, "\n")
	for _, want := range []string{"has no time zone; UTC was assumed", `the actor "agente com espaço" has spaces`, "Updated_by without Updated_at was dropped"} {
		if !strings.Contains(all, want) {
			t.Fatalf("warning %q missing:\n%s", want, all)
		}
	}
	// a text ending with a line break (JSON) is imported without it
	if out := run(t, `[{"a":"x\n"}]`, Options{Type: "A", Source: "a.json"}); !strings.Contains(out, "a: x\n") {
		t.Fatal(out)
	}
}

func TestFromRecfileKeepsComments(t *testing.T) {
	in := "# uso: agentrec query x\n\n%rec: A\n# do esquema\n%key: Id\n\nId: 1\n\n# do tipo B\n%rec: B\n\nX: 1\n"
	out, _, err := Run(strings.NewReader(in), Options{Type: "A", Source: "a.rec", Now: now})
	if err != nil || !strings.HasPrefix(out, "%agentrec 1\n# uso: agentrec query x\n# do esquema\n# Imported from") || strings.Contains(out, "do tipo B") {
		t.Fatalf("%v\n%s", err, out)
	}
	out, _, _ = Run(strings.NewReader(in), Options{Type: "B", Source: "a.rec", Now: now})
	if !strings.HasPrefix(out, "%agentrec 1\n# do tipo B\n# Imported from") {
		t.Fatalf("%s", out)
	}
	out, _, _ = Run(strings.NewReader("# solto\n\nX: 1\n"), Options{Source: "a.rec", Now: now})
	if !strings.HasPrefix(out, "%agentrec 1\n# solto\n") {
		t.Fatalf("%s", out)
	}
}
