package ops

import (
	"strings"
	"testing"
)

func TestFieldAndValueDocs(t *testing.T) { // escritas-e-esquema RN-3, RN-4
	d := doc(t, "%rec: A\n%key: Id\n%type: Status enum hipotese regra descartada\n%agentrec_doc: Status situação do teste\n%agentrec_doc: Status.regra confirmada várias vezes\n%agentrec_doc: Status.hipotese ainda não testada\n%agentrec_doc: Status.xpto nada\n%agentrec_doc: Nada campo inexistente\n\nId: a1\nStatus: regra\n")
	desc := Describe(d)
	// CA-5
	if !strings.Contains(desc, "Status (enum: hipotese, regra, descartada; required") && !strings.Contains(desc, "Status (enum: hipotese, regra, descartada") {
		t.Fatalf("describe:\n%s", desc)
	}
	if !strings.Contains(desc, "): situação do teste\n  values: hipotese = ainda não testada; regra = confirmada várias vezes; xpto = nada") {
		t.Fatalf("docs in describe:\n%s", desc)
	}
	// CA-6
	rep, ok := Validate(d, Env{})
	if !ok || !strings.Contains(rep, `"xpto" is not a value of the enum of Status`) || !strings.Contains(rep, "documents Nada, which is not a field of A") {
		t.Fatalf("warnings:\n%s", rep)
	}
}

func TestSortHint(t *testing.T) { // escritas-e-esquema RN-5, CA-7
	hint := "no default sort: results come in file order; use sort -Data for the most recent first"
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
