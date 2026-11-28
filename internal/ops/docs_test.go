package ops

import (
	"strings"
	"testing"

	"github.com/darley-raffael/agentrec/internal/query"
)

func TestFieldAndValueDocs(t *testing.T) { // escritas-e-esquema RN-3, RN-4
	d := doc(t, "%rec: A\n%key: Id\n%type: Status enum hipotese regra descartada\n%agentrec_doc: Status situação do teste\n%agentrec_doc: Status.regra confirmada várias vezes\n%agentrec_doc: Status.hipotese ainda não testada\n%agentrec_doc: Status.xpto nada\n%agentrec_doc: Nada campo inexistente\n\nId: a1\nStatus: regra\n")
	desc := Describe(d)
	// CA-5
	// CA-5; a documented value outside the enum (xpto) is not shown as if allowed
	if !strings.Contains(desc, "- Status (enum: hipotese, regra, descartada): situação do teste\n  values: hipotese = ainda não testada; regra = confirmada várias vezes\n") {
		t.Fatalf("docs in describe:\n%s", desc)
	}
	// CA-6
	rep, ok := Validate(d, Env{})
	if !ok || !strings.Contains(rep, `"xpto" is not a value of the enum of Status`) || !strings.Contains(rep, "documents Nada, which is not a field of A") {
		t.Fatalf("warnings:\n%s", rep)
	}
}

func TestSortHint(t *testing.T) { // escritas-e-esquema RN-5, CA-7
	hint := `no default sort: results come in file order; for the most recent first, query with --sort -Data (MCP sort: "-Data"); %sort in the schema only sorts ascending` // sort-invalido CA-4
	if desc := Describe(doc(t, "%rec: A\n%type: Data date\n\nData: 2026-01-01\n")); !strings.Contains(desc, hint) {
		t.Fatalf("declared date:\n%s", desc)
	}
	if desc := Describe(doc(t, "%rec: A\n\nData: 2026-01-01\n")); !strings.Contains(desc, hint) {
		t.Fatalf("inferred date:\n%s", desc)
	}
	for _, body := range []string{
		"%rec: A\n%type: Data date\n%sort: Data\n\nData: 2026-01-01\n", // has %sort
		"%rec: A\n\nX: 1\nCreated_at: 2026-01-01T00:00:00Z\n",          // only provenance
	} {
		if desc := Describe(doc(t, body)); strings.Contains(desc, "no default sort") {
			t.Fatalf("no hint expected:\n%s", desc)
		}
	}
}

func TestDocsReviewFixes(t *testing.T) {
	d := doc(t, "%rec: A\n%type: S enum a b\n%agentrec_type: L enum x y\n%agentrec_list: L ,\n%agentrec_doc: S.a primeiro\n%agentrec_doc: S.a redefinido\n%agentrec_doc: L.x item x\n%agentrec_doc: N nome\n+ segunda linha\n%agentrec_doc: Livre.z nada\n%agentrec_doc: S\n\nS: a\nL: x, y\nN: n\nLivre: z\n")
	desc := Describe(d)
	for _, want := range []string{"values: a = redefinido\n", "values: x = item x\n", "): nome segunda linha\n"} {
		if !strings.Contains(desc, want) {
			t.Fatalf("describe lacks %q:\n%s", want, desc)
		}
	}
	if strings.Contains(desc, "z = nada") {
		t.Fatalf("a value doc on a field without enum must not be shown:\n%s", desc)
	}
	rep, _ := Validate(d, Env{})
	for _, want := range []string{"S.a is documented twice", `"z" is not a value of the enum of Livre`, "%agentrec_doc for S has no text"} {
		if !strings.Contains(rep, want) {
			t.Fatalf("validate lacks %q:\n%s", want, rep)
		}
	}
	// the descriptor does not declare the field
	d = doc(t, "%rec: A\n%key: Id\n%agentrec_doc: Novo campo novo\n\nId: 1\n")
	_, err := Insert(d, Request{Record: map[string]any{"Id": "2", "Novo": "x"}}, env())
	mustErr(t, err, `unknown field "Novo"`)
	// sort hint ignores expiration and custom provenance names
	if desc := Describe(doc(t, "%rec: A\n%agentrec_created_at: Quando\n%type: Expires date\n\nQuando: 2026-01-01T00:00:00Z\nExpires: 2027-01-01T00:00:00Z\n")); strings.Contains(desc, "no default sort") {
		t.Fatalf("no hint expected:\n%s", desc)
	}
}

func TestInvalidSort(t *testing.T) { // sort-invalido RN-1 to RN-3
	body := "%rec: F\n%type: data date\n%sort: -data\n\nchave: a\ndata: 2026-02-01\nstatus: x\n\nchave: b\ndata: 2026-01-01\nstatus: x\n"
	d := doc(t, body)
	// CA-1
	rep, ok := Validate(d, Env{})
	if ok || !strings.Contains(rep, `%sort value "-data" is not a field name: %sort only sorts ascending; for descending order, query with --sort -data (MCP sort: "-data")`) {
		t.Fatalf("validate:\n%s", rep)
	}
	// CA-3: the query still works (file order)
	if out, err := Query(d, Request{Where: []query.Cond{w("status", "eq", "x")}, Fields: []string{"chave"}}, env()); err != nil || out != "F[2]{chave}\na\nb\n" {
		t.Fatalf("query: %q %v", out, err)
	}
	// CA-2 and CA-3: an unknown field warns and is skipped; the next one sorts
	d = doc(t, strings.Replace(body, "%sort: -data", "%sort: nada data", 1))
	if rep, ok := Validate(d, Env{}); !ok || !strings.Contains(rep, "%sort field nada is not a field of F; it is ignored") {
		t.Fatalf("unknown field:\n%s", rep)
	}
	if out, err := Query(d, Request{Fields: []string{"chave"}}, env()); err != nil || out != "F[2]{chave}\nb\na\n" { // sorted by data
		t.Fatalf("query with unknown %%sort: %q %v", out, err)
	}
	_, err := Query(d, Request{Sort: "nada"}, env())
	mustErr(t, err, `unknown sort field "nada"`)
	// a write to a file with the bad %sort is not blocked (the error already existed)
	if _, err := Insert(doc(t, body), Request{Record: map[string]any{"chave": "c", "data": "2026-03-01", "status": "y"}}, env()); err != nil {
		t.Fatalf("write blocked by a pre-existing %%sort error: %v", err)
	}
}
