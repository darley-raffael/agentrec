package importer

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)

func run(t *testing.T, input string, o Options) string {
	t.Helper()
	o.Now = now
	out, err := Run(strings.NewReader(input), o)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func recfixOK(t *testing.T, text string) {
	t.Helper()
	recfix, err := exec.LookPath("recfix")
	if err != nil {
		return
	}
	p := filepath.Join(t.TempDir(), "out.rec")
	_ = os.WriteFile(p, []byte(text), 0o644)
	if out, err := exec.Command(recfix, "--check", p).CombinedOutput(); err != nil {
		t.Fatalf("recfix rejected:\n%s\n%s", out, text)
	}
}

func TestCSV(t *testing.T) { // import-e-upgrade CA-1, CA-2
	csv := "\xef\xbb\xbfid,data,views,canal,nota,Título,1ª visita,ok\n" +
		"C1,2026-11-20,810,zeca,7.5,A,x,true\n" +
		"C2,2026-11-21,7641,imensitude,8,B,,false\n" +
		"C3,2026-11-22T10:00:00-03:00,100,zeca,9,C,y,true\n"
	out := run(t, csv, Options{Type: "Leitura", Key: "id", Source: "l.csv"})
	for _, want := range []string{
		"# Imported from l.csv by agentrec import on 2026-11-28.\n",
		"%rec: Leitura\n%key: id\n",
		"%type: data date\n", "%type: views int\n", "%type: canal enum zeca imensitude\n",
		"%type: nota real\n", "%type: ok bool\n",
		"%mandatory: data views canal nota Titulo ok\n",
		"id: C1\ndata: 2026-11-20\n", "F_1_visita: x\n",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "%type: Titulo") {
		t.Fatalf("Titulo has distinct values only: no enum\n%s", out)
	}
	recfixOK(t, out)
}

func TestJSON(t *testing.T) { // CA-3
	in := `[{"id":"a","tags":["x","y"],"opcoes":{"t":1,"rede":{"p":8080}},"texto":"duas\nlinhas"},{"id":"b","tags":[],"texto":null}]`
	out := run(t, in, Options{Type: "X", Key: "id", Source: "x.json"})
	for _, want := range []string{"%agentrec_list: tags\n", "%agentrec_nested: opcoes\n", "tags: x\ntags: y\n", "opcoes_t: 1\n", "opcoes_rede_p: 8080\n", "texto: duas\n+ linhas\n"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
	recfixOK(t, out)
	jsonl := "{\"id\":1,\"v\":\"a\"}\n\n{\"id\":2,\"v\":\"a\"}\n"
	if out := run(t, jsonl, Options{Type: "L", Key: "id", Source: "x.jsonl"}); !strings.Contains(out, "%type: id int\n") || !strings.Contains(out, "%type: v enum a\n") {
		t.Fatalf("jsonl:\n%s", out)
	}
}

func TestErrors(t *testing.T) { // CA-4 and edge cases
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
	}
	for want, c := range cases {
		c.o.Now = now
		if _, err := Run(strings.NewReader(c.in), c.o); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	// empty source: descriptor only; schema-only drops records
	if out := run(t, "", Options{Type: "A", Source: "a.json"}); !strings.HasSuffix(out, "%rec: A\n") {
		t.Fatalf("empty:\n%s", out)
	}
	if out := run(t, "id\n1\n", Options{Type: "A", Key: "id", Source: "a.csv", SchemaOnly: true}); strings.Contains(out, "id: 1") || !strings.Contains(out, "%key: id") {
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
		"record 1, key id":                               {`[{"id":"a\\","v":1}]`, Options{Type: "A", Key: "id", Source: "a.json"}},
		"unexpected content after the array":             {`[{"a":1}] lixo`, Options{Type: "A", Source: "a.json"}},
		"JSON line 3 (record 2): expected a JSON object": {"[\n{\"a\":1},\n2\n]", Options{Type: "A", Source: "a.json"}},
	}
	for want, c := range errs {
		c.o.Now = now
		if _, err := Run(strings.NewReader(c.in), c.o); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	// numbers and enums only as GNU recutils accepts them; the result passes recfix
	out := run(t, "i,r,e,s,b\n+5,1.,-,1e5,a\n3,2.5,-,2,a\n", Options{Type: "A", Source: "a.csv"})
	for _, bad := range []string{"%type: i int", "%type: r real", "%type: e enum", "%type: s real"} {
		if strings.Contains(out, bad) {
			t.Fatalf("%s must not be deduced (recfix would refuse):\n%s", bad, out)
		}
	}
	if !strings.Contains(out, "%type: b enum a\n") {
		t.Fatalf("enum a:\n%s", out)
	}
	recfixOK(t, out)
	// ';' separator; a value made only of spaces is empty
	out = run(t, "a;b\n1;  \n2;x\n", Options{Type: "A", Source: "a.csv"})
	if !strings.Contains(out, "%mandatory: a\n") || strings.Contains(out, "b:  ") {
		t.Fatalf("semicolon / blank:\n%s", out)
	}
}
