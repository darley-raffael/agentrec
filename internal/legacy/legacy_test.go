// Package legacy holds the recfile reader of agentrec up to 0.3, used only
// by 'agentrec import' to convert .rec files (formato-proprio D-2).
package legacy

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/darley-raffael/agentrec/internal/legacy/rec"
	"github.com/darley-raffael/agentrec/internal/legacy/schema"
)

func TestReadsRecfiles(t *testing.T) {
	files, _ := filepath.Glob("../../testdata/rec/*.rec")
	files = append(files, "../../testdata/memoria.rec")
	if len(files) < 2 {
		t.Fatal("no fixtures")
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		d, err := rec.Parse(data)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, set := range d.Sets() {
			schema.Compile(set)
		}
	}
}

func TestDescriptors(t *testing.T) {
	d, err := rec.Parse([]byte(`%rec: Aprendizado
%key: chave
%mandatory: data
%type: data date
%type: status enum hipotese regra
%agentrec_list: testes ,
%agentrec_ref: testes leituras.rec Leitura warn
%agentrec_derive: video chave ^([^@]+)@
%agentrec_doc: status.regra confirmada
%agentrec_doc: testes leituras
%sort: data

chave: a
data: 2026-11-24
status: regra
testes: C1, C2
Created_by: agent:x
Created_at: 2026-11-24T10:00:00-03:00
`))
	if err != nil {
		t.Fatal(err)
	}
	s := schema.Compile(d.Sets()[0])
	r := d.Sets()[0].Records[0]
	switch {
	case s.Key != "chave" || s.Types["status"].Kind != "enum" || s.Lists["testes"] != ",":
		t.Fatalf("%+v", s)
	case !s.Refs["testes"].Warn || s.Refs["testes"].File != "leituras.rec" || s.Derived["video"].Source != "chave":
		t.Fatalf("refs/derive: %+v %+v", s.Refs, s.Derived)
	case s.ValueDocs["status"]["regra"] != "confirmada" || s.FieldDocs["testes"] != "leituras":
		t.Fatalf("docs: %+v %+v", s.ValueDocs, s.FieldDocs)
	case len(s.Values(r, "testes")) != 2 || s.Agent.CreatedBy != "Created_by":
		t.Fatalf("values: %v", s.Values(r, "testes"))
	}
}
