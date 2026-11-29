package ops

import (
	"strings"
	"testing"

	"github.com/darley-raffael/agentrec/internal/query"
)

func TestFieldAndValueDocs(t *testing.T) { // RN-41, CA-16
	d := doc(t, "%agentrec 1\n%type A\n  doc: lições\n%key Id\n\n%field Id line\n%field Status enum\n  doc: situação do teste\n  values:\n    hipotese: ainda não testada\n    regra: confirmada várias vezes\n    descartada\n%field origem ref\n  record: canais.arec\n  file: ../estudos/{}.md\n  broken: warn\n\nId: a1\nStatus: regra\n")
	desc := Describe(d, env())
	for _, want := range []string{
		"Type A: 1 records, key Id. lições\n",
		"- Status (enum: hipotese, regra, descartada): situação do teste\n  values: hipotese = ainda não testada; regra = confirmada várias vezes\n",
		"- origem (reference to the key of canais.arec or file ../estudos/{}.md, broken references only warn; no values yet)\n",
	} {
		if !strings.Contains(desc, want) {
			t.Fatalf("describe lacks %q:\n%s", want, desc)
		}
	}
}

func TestSortHint(t *testing.T) {
	hint := `no default sort: results come in file order; for the most recent first, query with --sort -Data (MCP sort: "-Data")`
	if desc := Describe(doc(t, "%agentrec 1\n\n%field Data date\n\nData: 2026-01-01\n"), env()); !strings.Contains(desc, hint) {
		t.Fatalf("declared date:\n%s", desc)
	}
	if desc := Describe(doc(t, "%agentrec 1\n\nData: 2026-01-01\n"), env()); !strings.Contains(desc, hint) {
		t.Fatalf("inferred date:\n%s", desc)
	}
	for _, body := range []string{
		"%agentrec 1\n%sort -Data\n\n%field Data date\n\nData: 2026-01-01\n", // has %sort
		"%agentrec 1\n\nX: 1\n@created: 2026-01-01T00:00:00Z a\n",            // only provenance
		"%agentrec 1\n\n%field V datetime\n  role: expires\n",                // only the expiration
	} {
		if desc := Describe(doc(t, body), env()); strings.Contains(desc, "no default sort") {
			t.Fatalf("no hint expected:\n%s", desc)
		}
	}
}

func TestDescribeRolesAndDerived(t *testing.T) {
	d := doc(t, facts+"\n")
	desc := Describe(d, envAt("f.arec"))
	for _, want := range []string{
		"- Sub (list of reference to the key of f.arec; in 1 of 4)",
		"Expires (date-time with zone) hides expired records; Sub (key of another record) hides the superseded one",
		"@created/@created_by/@updated/@updated_by are set automatically",
	} {
		if !strings.Contains(desc, want) {
			t.Fatalf("describe lacks %q:\n%s", want, desc)
		}
	}
	d = doc(t, "%agentrec 1\n%key chave\n\n%field chave line\n%field video line\n  derive: chave ^([^@]+)@\n  doc: vídeo\n\nchave: C1@2h\n")
	if desc := Describe(d, env()); !strings.Contains(desc, "- video (derived from chave by /^([^@]+)@/, not stored; line): vídeo\n") {
		t.Fatalf("derived:\n%s", desc)
	}
}

func TestSortDirectives(t *testing.T) { // RN-27
	body := "%agentrec 1\n%type F\n%sort -data\n\n%field chave line\n%field data date\n%field status line\n\nchave: a\ndata: 2026-02-01\nstatus: x\n\nchave: b\ndata: 2026-01-01\nstatus: x\n\nchave: c\ndata: 2026-03-01\nstatus: x\n"
	d := doc(t, body)
	if rep, ok := Validate(d, Env{}); !ok {
		t.Fatal(rep)
	}
	if out, err := Query(d, Request{Where: []query.Cond{w("status", "eq", "x")}, Fields: []string{"chave"}}, env()); err != nil || out != "F[3]{chave}\nc\na\nb\n" {
		t.Fatalf("query: %q %v", out, err)
	}
	// an unknown field warns and is skipped; the next one sorts; describe agrees
	d = doc(t, strings.Replace(body, "%sort -data", "%sort nada data", 1))
	if rep, ok := Validate(d, Env{}); !ok || !strings.Contains(rep, "%sort field nada is not a field of F; it is ignored") {
		t.Fatalf("unknown field:\n%s", rep)
	}
	if out, err := Query(d, Request{Fields: []string{"chave"}}, env()); err != nil || out != "F[3]{chave}\nb\na\nc\n" {
		t.Fatalf("query with unknown %%sort: %q %v", out, err)
	}
	if desc := Describe(d, env()); !strings.Contains(desc, "default sort: data\n") {
		t.Fatalf("describe:\n%s", desc)
	}
	_, err := Query(d, Request{Sort: "nada"}, env())
	mustErr(t, err, `unknown sort field "nada"`)
	// a bad %sort is an error, but does not block writes (it already existed)
	bad := strings.Replace(body, "%sort -data", "%sort data-x", 1)
	if rep, ok := Validate(doc(t, bad), Env{}); ok || !strings.Contains(rep, `%sort value "data-x" is not a field`) {
		t.Fatalf("bad %%sort:\n%s", rep)
	}
	if _, err := Insert(doc(t, bad), Request{Record: map[string]any{"chave": "d", "data": "2026-03-01"}}, env()); err != nil {
		t.Fatalf("write blocked by a pre-existing %%sort error: %v", err)
	}
}
