package ops

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/darley-raffael/agentrec/internal/arec"
	"github.com/darley-raffael/agentrec/internal/query"
)

// fileEnv returns an Env for path that loads other files from disk.
func fileEnv(path string) Env {
	e := envAt(path)
	e.Load = func(p string) (*arec.Document, error) {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		return arec.Parse(b)
	}
	return e
}

const learnings = `%agentrec 1
%type Aprendizado
%key Id

%field Id line
%field Licao line
%field Origem ref
  record: canais.arec
%field Testes list ref
  record: leituras.arec

Id: a1
Licao: fábula segura
Origem: orbita
Testes:
  - C7
  - C5

Id: a2
Licao: câmera parada perde gente
Origem: nada
Testes:
  - C7
`

const canais = "%agentrec 1\n%type Canal\n%key Id\n\n%field Id line\n%field Nome line\n\nId: orbita\nNome: Órbita\n"

const leituras = "%agentrec 1\n%type Leitura\n%key Id\n\n%field Id line\n%field Ficaram decimal\n%field Tags list line\n\nId: C7\nFicaram: 85.5\n\nId: C5\nFicaram: 71.3\nTags:\n  - a\n  - b\n"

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

func TestExternalRefsValidate(t *testing.T) { // RN-24, RN-25
	dir := writeFiles(t, map[string]string{"aprendizados.arec": learnings, "canais.arec": canais, "leituras.arec": leituras})
	path := filepath.Join(dir, "aprendizados.arec")
	d := doc(t, learnings)
	rep, ok := Validate(d, fileEnv(path))
	if ok || !strings.Contains(rep, `Aprendizado a2: field Origem: "nada" does not exist in canais.arec`) || strings.Count(rep, "does not exist") != 1 {
		t.Fatalf("missing origin must be the only error:\n%s", rep)
	}
	// a write that introduces a bad reference is refused; a good one passes
	_, err := Update(d, Request{Where: []query.Cond{w("Id", "eq", "a1")}, Set: map[string]any{"Testes": []any{"C9"}}}, fileEnv(path))
	mustErr(t, err, `"C9" does not exist in leituras.arec`)
	if _, err := Update(d, Request{Where: []query.Cond{w("Id", "eq", "a2")}, Set: map[string]any{"Origem": "orbita"}}, fileEnv(path)); err != nil {
		t.Fatal(err)
	}
	// missing file: warning, not error
	os.Remove(filepath.Join(dir, "canais.arec"))
	rep, ok = Validate(d, fileEnv(path))
	if !ok || !strings.Contains(rep, "warning: line 7: Aprendizado: field Origem: references not checked: canais.arec:") {
		t.Fatalf("missing file must warn:\n%s", rep)
	}
	// no file context: warning too
	if rep, ok = Validate(d, env()); !ok || !strings.Contains(rep, "not checked: canais.arec: no file context") {
		t.Fatalf("no context:\n%s", rep)
	}
	// target without key
	os.WriteFile(filepath.Join(dir, "canais.arec"), []byte("%agentrec 1\n\nId: orbita\n"), 0o644)
	if rep, _ := Validate(d, fileEnv(path)); !strings.Contains(rep, "canais.arec has no %key") {
		t.Fatalf("no key:\n%s", rep)
	}
	// a reference to the same file uses the document being edited
	self := people
	p2 := filepath.Join(dir, "p.arec")
	os.WriteFile(p2, []byte(self), 0o644)
	d3 := doc(t, self)
	if _, err := Insert(d3, Request{Record: map[string]any{"Id": "z"}}, fileEnv(p2)); err != nil {
		t.Fatal(err)
	}
	// record z exists only in the document in memory, not on disk
	if _, err := Insert(d3, Request{Record: map[string]any{"Id": "y", "Pai": "z"}}, fileEnv(p2)); err != nil {
		t.Fatalf("self reference must use the document being edited: %v", err)
	}
	if desc := Describe(doc(t, learnings), env()); !strings.Contains(desc, "Origem (reference to the key of canais.arec") {
		t.Fatal(desc)
	}
}

func TestExpand(t *testing.T) { // RN-26
	dir := writeFiles(t, map[string]string{"canais.arec": canais, "leituras.arec": leituras})
	path := filepath.Join(dir, "aprendizados.arec")
	d := doc(t, learnings)
	q := func(req Request) string {
		t.Helper()
		out, err := Query(d, req, fileEnv(path))
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	// referenced records after the main table, each once (C7 is cited twice)
	got := q(Request{Fields: []string{"Id", "Testes"}, Expand: []string{"Testes"}})
	want := "Aprendizado[2]{Id|Testes}\na1|C7;C5\na2|C7\nLeitura@leituras.arec[2]{Id|Ficaram|Tags}\nC7|85.5|\nC5|71.3|a;b\n"
	if got != want {
		t.Fatalf("recview:\n%s\nwant\n%s", got, want)
	}
	// JSON objects in place; a missing reference stays text
	got = q(Request{Fields: []string{"Id", "Origem", "Testes"}, Expand: []string{"Testes", "Origem"}, Format: "json"})
	for _, s := range []string{`"Origem": {`, `"Nome": "Órbita"`, `"Origem": "nada"`, `"Ficaram": "85.5"`, `"Tags": [`} {
		if !strings.Contains(got, s) {
			t.Fatalf("json lacks %s:\n%s", s, got)
		}
	}
	if got = q(Request{Expand: []string{"Origem"}, Format: "rec"}); !strings.Contains(got, "# Canal@canais.arec: 1 of 1 records\nId: orbita\nNome: Órbita\n") {
		t.Fatalf("rec:\n%s", got)
	}
	// errors: not a reference, unknown field, field not projected
	_, err := Query(d, Request{Expand: []string{"Licao"}}, fileEnv(path))
	mustErr(t, err, "expand needs a reference field; Licao is not one")
	_, err = Query(d, Request{Expand: []string{"Nope"}}, fileEnv(path))
	mustErr(t, err, `unknown field "Nope" in expand`)
	_, err = Query(d, Request{Fields: []string{"Id"}, Expand: []string{"Origem"}}, fileEnv(path))
	mustErr(t, err, "expand field Origem must also be in fields")
	// an unreadable file does not stop the query: values stay as text
	os.Remove(filepath.Join(dir, "canais.arec"))
	if got := q(Request{Fields: []string{"Id", "Origem"}, Expand: []string{"Origem"}}); got != "Aprendizado[2]{Id|Origem}\na1|orbita\na2|nada\n" {
		t.Fatalf("missing file: %q", got)
	}
}

func TestExpandSeveralTargets(t *testing.T) { // RN-24, RN-26
	dir := writeFiles(t, map[string]string{"canais.arec": canais, "outros.arec": strings.Replace(canais, "orbita\nNome: Órbita", "ricks\nNome: Rick", 1)})
	_ = os.MkdirAll(filepath.Join(dir, "estudos"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "estudos", "intro.md"), nil, 0o644)
	body := "%agentrec 1\n%type A\n%key Id\n\n%field Id line\n%field Origem ref\n  record: canais.arec\n  record: outros.arec\n  file: estudos/{}.md\n\nId: 1\nOrigem: orbita\n\nId: 2\nOrigem: ricks\n\nId: 3\nOrigem: intro\n"
	path := filepath.Join(dir, "a.arec")
	d := doc(t, body)
	if rep, ok := Validate(d, fileEnv(path)); !ok {
		t.Fatal(rep)
	}
	got, err := Query(d, Request{Expand: []string{"Origem"}}, fileEnv(path))
	if err != nil || !strings.Contains(got, "Canal@canais.arec[1]{Id|Nome}\norbita|Órbita\n") || !strings.Contains(got, "Canal@outros.arec[1]{Id|Nome}\nricks|Rick\n") {
		t.Fatalf("%q %v", got, err)
	}
	// a hidden (expired) target is still expanded, through a symlink to the same file
	self := "%agentrec 1\n%key Id\n\n%field Id line\n%field Expires datetime\n  role: expires\n%field Ref ref\n  record: s.arec\n\nId: x\nExpires: 2020-01-01T00:00:00Z\n\nId: b1\nRef: x\n"
	sp := filepath.Join(dir, "s.arec")
	_ = os.WriteFile(sp, []byte(self), 0o644)
	link := filepath.Join(dir, "link.arec")
	if err := os.Symlink(sp, link); err == nil {
		got, err := Query(doc(t, self), Request{Expand: []string{"Ref"}}, fileEnv(link))
		if err != nil || !strings.Contains(got, "link[1]{Id|Expires}\nx|2020-01-01T00:00:00Z\n") || strings.Contains(got, "@") {
			t.Fatalf("self through symlink: %q %v", got, err)
		}
	}
}

func TestExternalRefWarn(t *testing.T) { // RN-25
	dir := writeFiles(t, map[string]string{"leituras.arec": leituras})
	path := filepath.Join(dir, "a.arec")
	warn := "%agentrec 1\n%type A\n%key Id\n\n%field Id line\n%field Testes list ref\n  record: leituras.arec\n  broken: warn\n\nId: a1\nTestes:\n  - C7\n  - velho\n  - velho\n"
	d := doc(t, warn)
	rep, ok := Validate(d, fileEnv(path))
	if !ok || !strings.Contains(rep, `warning: line 13: A a1: field Testes: "velho" does not exist in leituras.arec`) || !strings.Contains(rep, "warning: line 14:") {
		t.Fatalf("warn mode, one line per item:\n%s", rep)
	}
	if _, err := Insert(d, Request{Record: map[string]any{"Id": "a2", "Testes": "nada"}}, fileEnv(path)); err != nil {
		t.Fatalf("write must pass in warn mode: %v", err)
	}
	if !strings.Contains(Describe(d, env()), "broken references only warn") {
		t.Fatal(Describe(d, env()))
	}
	d2 := doc(t, strings.Replace(warn, "broken: warn", "broken: error", 1))
	_, err := Insert(d2, Request{Record: map[string]any{"Id": "a3", "Testes": "nada"}}, fileEnv(path))
	mustErr(t, err, `"nada" does not exist`)
}

func TestAbsoluteRef(t *testing.T) {
	dir := writeFiles(t, map[string]string{"leituras.arec": leituras})
	abs := "%agentrec 1\n%type X\n%key Id\n\n%field Id line\n%field R ref\n  record: " + filepath.Join(dir, "leituras.arec") + "\n\nId: x1\nR: C7\n\nId: x2\nR: nope\n"
	if rep, _ := Validate(doc(t, abs), fileEnv(filepath.Join(t.TempDir(), "x.arec"))); !strings.Contains(rep, `"nope" does not exist`) || strings.Count(rep, "does not exist") != 1 {
		t.Fatalf("absolute path:\n%s", rep)
	}
}

func mustRead(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestExpandSchemaPerTarget(t *testing.T) { // each target file has its own lists
	dir := writeFiles(t, map[string]string{
		"a.arec": "%agentrec 1\n%type A\n%key Id\n\n%field Id line\n%field tags list line\n\nId: x\ntags: só\n",
		"b.arec": "%agentrec 1\n%type B\n%key Id\n\n%field Id line\n%field tags line\n\nId: y\ntags: um\n",
	})
	d := doc(t, "%agentrec 1\n%type R\n%key Id\n\n%field Id line\n%field r list ref\n  record: a.arec\n  record: b.arec\n\nId: 1\nr:\n  - x\n  - y\n")
	got, err := Query(d, Request{Expand: []string{"r"}, Format: "json"}, fileEnv(filepath.Join(dir, "r.arec")))
	flat := strings.Join(strings.Fields(got), "")
	if err != nil || !strings.Contains(flat, `"tags":["só"]`) || !strings.Contains(flat, `"tags":"um"`) {
		t.Fatalf("%v\n%s", err, got)
	}
}
