package ops

import (
	"strings"
	"testing"

	"github.com/darley-raffael/agentrec/internal/query"
)

func TestNested(t *testing.T) { // listas-e-objetos RN-6 to RN-8, CA-7, CA-8
	d := doc(t, "%rec: C\n%key: Id\n%type: Opcoes_timeout int\n%agentrec_nested: Opcoes Opcoes_rede\n\nId: c1\nOpcoes_timeout: 30\nOpcoes_retry: 3\nOpcoes_rede_porta: 8080\n\nId: c2\nOpcoes: simples\nOpcoes_timeout: 5\n")
	out, err := Query(d, Request{Format: "json", Where: []query.Cond{w("Id", "eq", "c1")}}, env())
	if err != nil {
		t.Fatal(err)
	}
	compact := strings.Join(strings.Fields(out), "")
	if !strings.Contains(compact, `"Opcoes":{"rede":{"porta":"8080"},"retry":"3","timeout":"30"}`) {
		t.Fatalf("nested:\n%s", out)
	}
	// CA-8: filters, fields and sort keep the flat names
	out, err = Query(d, Request{Where: []query.Cond{w("Opcoes_timeout", "gt", "10")}, Fields: []string{"Id", "Opcoes_timeout"}, Sort: "-Opcoes_timeout"}, env())
	if err != nil || out != "C[1]{Id|Opcoes_timeout}\nc1|30\n" {
		t.Fatalf("flat names: %q %v", out, err)
	}
	// a plain field named like the prefix goes under "_"; projection keeps only projected fields
	out, _ = Query(d, Request{Format: "json", Where: []query.Cond{w("Id", "eq", "c2")}, Fields: []string{"Opcoes", "Opcoes_timeout"}}, env())
	if compact := strings.Join(strings.Fields(out), ""); !strings.Contains(compact, `"Opcoes":{"_":"simples","timeout":"5"}`) {
		t.Fatalf("plain field:\n%s", out)
	}
	// writes still accept nested objects (flattened)
	if _, err := Insert(d, Request{Record: map[string]any{"Id": "c3", "Opcoes": map[string]any{"timeout": 7}}}, env()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(d.Bytes()), "Id: c3\nOpcoes_timeout: 7\n") {
		t.Fatalf("flattened write:\n%s", d.Bytes())
	}
	if desc := Describe(d); !strings.Contains(desc, "fields Opcoes_* form the object Opcoes in JSON") {
		t.Fatalf("describe:\n%s", desc)
	}
}
