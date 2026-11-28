package ops

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/darley-raffael/agentrec/internal/query"
	"github.com/darley-raffael/agentrec/internal/rec"
)

// fileEnv returns an Env for path that loads other files from disk.
func fileEnv(path string) Env {
	e := env()
	e.Path = path
	e.Load = func(p string) (*rec.Document, error) {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		return rec.Parse(b)
	}
	return e
}

const learnings = `%rec: Aprendizado
%key: Id
%agentrec_ref: Origem canais.rec Canal
%agentrec_ref: Testes leituras.rec
%allowed: Id Licao Origem Testes

Id: a1
Licao: fábula segura
Origem: orbita
Testes: C7
Testes: C5

Id: a2
Licao: câmera parada perde gente
Origem: nada
Testes: C7
`

func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestExternalRefsValidate(t *testing.T) { // RN-10, RN-11, CA-10
	dir := writeFiles(t, map[string]string{
		"aprendizados.rec": learnings,
		"canais.rec":       "%rec: Canal\n%key: Id\n\nId: orbita\n\n%rec: Outro\n\nX: 1\n",
		"leituras.rec":     "%rec: Leitura\n%key: Id\n\nId: C7\n\nId: C5\n",
	})
	path := filepath.Join(dir, "aprendizados.rec")
	d := doc(t, learnings)
	rep, ok := Validate(d, fileEnv(path))
	if ok || !strings.Contains(rep, `Aprendizado a2: field Origem: Canal "nada" does not exist in canais.rec`) || strings.Count(rep, "does not exist") != 1 {
		t.Fatalf("missing origin must be the only error:\n%s", rep)
	}
	// a write that introduces a bad reference is refused; a good one passes
	_, err := Update(d, Request{Where: []query.Cond{w("Id", "eq", "a1")}, Set: map[string]any{"Testes": []any{"C9"}}}, fileEnv(path))
	mustErr(t, err, `Leitura "C9" does not exist in leituras.rec`)
	if _, err := Update(d, Request{Where: []query.Cond{w("Id", "eq", "a2")}, Set: map[string]any{"Origem": "orbita"}}, fileEnv(path)); err != nil {
		t.Fatal(err)
	}
	// missing file: warning, not error
	os.Remove(filepath.Join(dir, "canais.rec"))
	rep, ok = Validate(d, fileEnv(path))
	if !ok || !strings.Contains(rep, "warning: line 1: Aprendizado: field Origem: references to canais.rec not checked:") {
		t.Fatalf("missing file must warn:\n%s", rep)
	}
	// no file context: warning too
	if rep, ok = Validate(d, env()); !ok || !strings.Contains(rep, "not checked: no file context") {
		t.Fatalf("no context:\n%s", rep)
	}
	// type omitted with several types in the file; unknown type; type without key
	for body, want := range map[string]string{
		"%rec: A\n%key: Id\n\nId: orbita\n\n%rec: B\n\nX: 1\n": "has 2 record types",
		"%rec: Canal\n\nId: orbita\n":                          "has no %key",
	} {
		os.WriteFile(filepath.Join(dir, "canais.rec"), []byte(body), 0o644)
		d2 := doc(t, strings.Replace(learnings, "canais.rec Canal", "canais.rec", 1))
		if strings.Contains(want, "no %key") {
			d2 = doc(t, learnings)
		}
		if rep, _ := Validate(d2, fileEnv(path)); !strings.Contains(rep, want) {
			t.Fatalf("want %q:\n%s", want, rep)
		}
	}
	// reference to the same file uses the document being edited
	self := "%rec: N\n%key: Id\n%agentrec_ref: Pai n.rec N\n\nId: 1\n\nId: 2\nPai: 1\n"
	p2 := filepath.Join(dir, "n.rec")
	os.WriteFile(p2, []byte(self), 0o644)
	d3 := doc(t, self)
	if _, err := Insert(d3, Request{Record: map[string]any{"Id": "3"}}, fileEnv(p2)); err != nil {
		t.Fatal(err)
	}
	// record 3 exists only in the document in memory, not on disk
	if _, err := Insert(d3, Request{Record: map[string]any{"Id": "4", "Pai": "3"}}, fileEnv(p2)); err != nil {
		t.Fatalf("self reference must use the document being edited: %v", err)
	}
	if !strings.Contains(Describe(doc(t, learnings)), "Origem (reference to Canal in canais.rec") {
		t.Fatal(Describe(doc(t, learnings)))
	}
}

func TestExpand(t *testing.T) { // RN-7 to RN-9
	dir := writeFiles(t, map[string]string{
		"canais.rec":   "%rec: Canal\n%key: Id\n\nId: orbita\nNome: Órbita\n",
		"leituras.rec": "%rec: Leitura\n%key: Id\n%type: Ficaram real\n\nId: C7\nFicaram: 85.5\n\nId: C5\nFicaram: 71.3\nTags: a\nTags: b\n",
	})
	path := filepath.Join(dir, "aprendizados.rec")
	d := doc(t, learnings)
	q := func(req Request) string {
		t.Helper()
		out, err := Query(d, req, fileEnv(path))
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	// CA-8: referenced records after the main table, each once (C7 is cited twice)
	got := q(Request{Fields: []string{"Id", "Testes"}, Expand: []string{"Testes"}})
	want := "Aprendizado[2]{Id|Testes}\na1|C7;C5\na2|C7\nLeitura@leituras.rec[2]{Id|Ficaram|Tags}\nC7|85.5|\nC5|71.3|a;b\n"
	if got != want {
		t.Fatalf("recview:\n%s\nwant\n%s", got, want)
	}
	// CA-7, CA-9, CA-11: JSON objects in place; across files; a missing reference stays text
	got = q(Request{Fields: []string{"Id", "Origem", "Testes"}, Expand: []string{"Testes", "Origem"}, Format: "json"})
	for _, s := range []string{`"Origem": {`, `"Nome": "Órbita"`, `"Origem": "nada"`, `"Ficaram": "85.5"`, `"Tags": [`} {
		if !strings.Contains(got, s) {
			t.Fatalf("json lacks %s:\n%s", s, got)
		}
	}
	// rec format: extra sections
	if got = q(Request{Expand: []string{"Origem"}, Format: "rec"}); !strings.Contains(got, "# Canal@canais.rec: 1 of 1 records\nId: orbita\nNome: Órbita\n") {
		t.Fatalf("rec:\n%s", got)
	}
	// same-file %type rec, and a hidden (expired) target is still expanded
	d2 := doc(t, "%rec: A\n%key: Id\n%type: Expires date\n\nId: x\nExpires: 2020-01-01T00:00:00Z\n\n%rec: B\n%key: Id\n%type: Ref rec A\n\nId: b1\nRef: x\n")
	if got, err := Query(d2, Request{Type: "B", Expand: []string{"Ref"}}, env()); err != nil || !strings.Contains(got, "A[1]{Id|Expires}\nx|2020-01-01T00:00:00Z\n") {
		t.Fatalf("same file: %q %v", got, err)
	}
	// errors: not a reference, unknown field, unreadable target
	_, err := Query(d, Request{Expand: []string{"Licao"}}, fileEnv(path))
	mustErr(t, err, "expand needs a reference field; Licao is not one")
	_, err = Query(d, Request{Expand: []string{"Nope"}}, fileEnv(path))
	mustErr(t, err, `unknown field "Nope" in expand`)
	os.Remove(filepath.Join(dir, "canais.rec"))
	_, err = Query(d, Request{Expand: []string{"Origem"}}, fileEnv(path))
	mustErr(t, err, "cannot expand Origem")
}
