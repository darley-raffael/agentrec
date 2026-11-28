package ops

import (
	"strings"
	"testing"
)

func TestHumanFormats(t *testing.T) { // derivados-e-formatos RN-6 to RN-9
	long := strings.Repeat("á", 60)
	d := doc(t, "%rec: N\n%key: Id\n%type: Canal rec C\n\nId: 1\nTexto: "+long+"\nTags: a\nTags: b\n\nId: 22\nTexto: com | barra\nCanal: x\n\n%rec: C\n%key: Id\n\nId: x\nNome: Xis\n")
	q := func(req Request) string {
		t.Helper()
		req.Type = "N"
		out, err := Query(d, req, env())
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
	if !strings.Contains(got, "\nC: 1 record\n\nId  Nome\n--  ----\nx   Xis\n") {
		t.Fatalf("expand table:\n%s", got)
	}
	agg, err := Aggregate(d, Request{Type: "N", GroupBy: []string{"Tags"}, Format: "table", Width: 40}, env())
	if err != nil || !strings.HasPrefix(agg, "N: 3 groups\n\nTags  count\n----  -----\na     1\n") {
		t.Fatalf("aggregate table:\n%s %v", agg, err)
	}
	_, err = Query(d, Request{Type: "N", Format: "table", Width: -1}, env())
	mustErr(t, err, "width must be 0 or more")
}
