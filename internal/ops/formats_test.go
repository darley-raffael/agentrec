package ops

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/darley-raffael/agentrec/internal/query"
)

func TestHumanFormats(t *testing.T) { // derivados-e-formatos RN-6 to RN-9
	long := strings.Repeat("á", 60)
	d := doc(t, "%agentrec 1\n%type N\n%key Id\n\n%field Id line\n%field Texto line\n%field Tags list line\n%field Canal ref\n  record: c.arec\n\nId: 1\nTexto: "+long+"\nTags:\n  - a\n  - b\n\nId: 22\nTexto: com | barra\nCanal: x\n")
	dir := writeFiles(t, map[string]string{"c.arec": "%agentrec 1\n%type C\n%key Id\n\nId: x\nNome: Xis\n"})
	e := fileEnv(filepath.Join(dir, "n.arec"))
	q := func(req Request) string {
		t.Helper()
		out, err := Query(d, req, e)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	// CA-6: aligned columns, lists with ", ", cut at 40 runes with "…"
	got := q(Request{Format: "table", Width: 40, Fields: []string{"Id", "Texto", "Tags"}})
	cut := strings.Repeat("á", 39) + "…"
	want := "N: 2 records\n\nId  Texto" + strings.Repeat(" ", 35) + "  Tags\n--  " + strings.Repeat("-", 40) + "  ----\n1   " + cut + "  a, b\n22  com | barra\n"
	if got != want {
		t.Fatalf("table:\n%q\nwant\n%q", got, want)
	}
	if got := q(Request{Format: "table", Width: 0, Fields: []string{"Texto"}, Limit: 1}); !strings.Contains(got, long) || !strings.HasPrefix(got, "N: 1 of 2 records") {
		t.Fatalf("width 0 / count line:\n%s", got)
	}
	// CA-7: markdown escapes |
	got = q(Request{Format: "md", Fields: []string{"Id", "Texto"}, Limit: 2})
	if !strings.Contains(got, "| Id | Texto |\n|---|---|\n") || !strings.Contains(got, "| 22 | com \\| barra |") {
		t.Fatalf("md:\n%s", got)
	}
	// CA-8: expand tables come after; aggregate table
	got = q(Request{Format: "table", Width: 40, Fields: []string{"Id", "Canal"}, Expand: []string{"Canal"}})
	if !strings.Contains(got, "\nC@c.arec: 1 record\n\nId  Nome\n--  ----\nx   Xis\n") {
		t.Fatalf("expand table:\n%s", got)
	}
	agg, err := Aggregate(d, Request{GroupBy: []string{"Tags"}, Format: "table", Width: 40}, env())
	if err != nil || !strings.HasPrefix(agg, "N: 3 groups\n\nTags  count\n----  -----\na     1\n") {
		t.Fatalf("aggregate table:\n%s %v", agg, err)
	}
	for _, wd := range []int{-1, 1, 2} {
		_, err = Query(d, Request{Format: "recview", Width: wd}, env())
		mustErr(t, err, "width must be 0 (no limit) or at least 3")
	}
	// empty result without projection; md escapes backslash before |; tabs; header never cut
	if got := q(Request{Format: "table", Width: 40, Where: []query.Cond{w("Id", "eq", "nada")}}); got != "N: 0 records\n" {
		t.Fatalf("empty table: %q", got)
	}
	d2 := doc(t, "%agentrec 1\n%type M\n\nValor: a\\|b\nTab: x\ty\n")
	if got, _ := Query(d2, Request{Format: "md"}, env()); !strings.Contains(got, `| a\\\|b | x	y |`) {
		t.Fatalf("md backslash:\n%s", got)
	}
	if got, _ := Query(d2, Request{Format: "table", Width: 3}, env()); !strings.Contains(got, "Valor  Tab\n-----  ---\na\\…    x y\n") {
		t.Fatalf("narrow table:\n%q", got)
	}
	if got, _ := Aggregate(d, Request{Format: "md"}, env()); got != "N: 1 group\n\n| count |\n|---|\n| 2 |\n" {
		t.Fatalf("aggregate md: %q", got)
	}
}
