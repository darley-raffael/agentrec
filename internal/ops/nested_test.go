package ops

import (
	"strings"
	"testing"
)

// Objects sent in a record are flattened into Parent_child fields; JSON
// output keeps the flat names (formato-proprio: %agentrec_nested removed).
func TestObjectsAreFlattened(t *testing.T) {
	d := doc(t, "%agentrec 1\n%type C\n%key Id\n\n%field Id line\n%field Opcoes_timeout int\n%field Opcoes_rede_porta int\n")
	if _, err := Insert(d, Request{Record: map[string]any{"Id": "c1", "Opcoes": map[string]any{"timeout": 30.0, "rede": map[string]any{"porta": 8080.0}}}}, env()); err != nil {
		t.Fatal(err)
	}
	if got := string(d.Bytes()); !strings.Contains(got, "Id: c1\nOpcoes_timeout: 30\nOpcoes_rede_porta: 8080\n") {
		t.Fatalf("%s", got)
	}
	out, _ := Query(d, Request{Format: "json"}, env())
	if !strings.Contains(out, `"Opcoes_timeout": "30"`) || strings.Contains(out, `"Opcoes": {`) {
		t.Fatalf("json:\n%s", out)
	}
	_, err := Insert(d, Request{Record: map[string]any{"Id": "c2", "Opcoes": map[string]any{"cor": "azul"}}}, env())
	mustErr(t, err, `unknown field "Opcoes_cor"`)
}
