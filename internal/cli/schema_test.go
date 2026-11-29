package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// esquema-por-comando: the schema operations from the command line (RN-1,
// RN-3, RN-6) — CA-1, CA-3, CA-13, CA-17, CA-18.
func TestSchemaCLI(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "tarefas.arec")
	read := func() string { b, _ := os.ReadFile(f); return string(b) }

	// dry run of init creates nothing
	if r := run(t, nil, "schema", "init", f, "--key", "id", "--field", "titulo line required", "--sort", "titulo", "--dry-run"); r.code != 0 || !strings.HasPrefix(r.out, "dry run (nothing written): created tarefas") {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat(f); err == nil {
		t.Fatal("dry run created the file")
	}
	if r := run(t, nil, "schema", "init", f, "--key", "id", "--field", "titulo line required", "--sort", "titulo"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if got := read(); got != "%agentrec 1\n%type tarefas\n%key id\n%sort titulo\n\n%field id line\n%field titulo line required\n" {
		t.Fatalf("%q", got)
	}
	if r := run(t, nil, "schema", "init", f); r.code != 1 || !strings.Contains(r.err, "already exists") {
		t.Fatalf("%+v", r)
	}
	// write a record, then evolve the schema without an actor (RN-6)
	if r := run(t, []string{"AGENTREC_ACTOR=agent:t"}, "insert", f, "-s", "id=1", "-s", "titulo=x"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if r := run(t, nil, "schema", "add-field", f, "status", "--type", "enum", "--values", "aberta:a fazer, com prazo", "--values", "feita", "--required", "--default", "aberta"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if r := run(t, nil, "schema", "set-doc", f, "titulo=o que fazer", "status.feita=pronta", `%type=tarefas\ndo projeto`); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	before := read()
	if r := run(t, nil, "schema", "set-sort", f, "--dry-run", "--", "-status", "id"); r.code != 0 || !strings.Contains(r.out, "%sort -status id") {
		t.Fatalf("%+v", r)
	}
	if read() != before {
		t.Fatal("dry run wrote")
	}
	if r := run(t, nil, "schema", "set-sort", f, "--", "-status", "id"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if r := run(t, nil, "schema", "rename-field", f, "titulo", "nome"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	want := "%agentrec 1\n%type tarefas\n  doc: |\n    tarefas\n    do projeto\n%key id\n%sort -status id\n\n%field id line\n%field nome line required\n  doc: o que fazer\n%field status enum required\n  values:\n    aberta: a fazer, com prazo\n    feita: pronta\n\nid: 1\nnome: x\nstatus: aberta\n"
	if got := read(); !strings.HasPrefix(got, want) {
		t.Fatalf("%s", got)
	}
	// errors: same in the dry run (CA-3), exit 1
	for _, extra := range [][]string{nil, {"--dry-run"}} {
		args := append([]string{"schema", "set-type", f, "nome", "int"}, extra...)
		if r := run(t, nil, args...); r.code != 1 || !strings.Contains(r.err, "nothing was written") {
			t.Fatalf("%v %+v", extra, r)
		}
	}
	if r := run(t, nil, "schema", "drop-field", f, "nada"); r.code != 1 || !strings.Contains(r.err, "fields: id, nome, status") {
		t.Fatalf("%+v", r)
	}
	if r := run(t, nil, "schema", "rename-field", f, "nome"); r.code != 1 || !strings.Contains(r.err, "needs TO") {
		t.Fatalf("%+v", r)
	}
	// derive and set-type
	g := filepath.Join(dir, "leituras.arec")
	js := `{"key":"chave","fields":[{"name":"chave","type":"line"},{"name":"video","type":"line","required":true}]}`
	if r := run(t, nil, "schema", "init", g, "--json", js); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	_ = os.WriteFile(g, []byte(string(mustReadFile(t, g))+"\nchave: C1@2h\nvideo: C1\n"), 0o644)
	if r := run(t, nil, "schema", "derive", g, "video", "chave", "^([^@]+)@"); r.code != 0 || !strings.Contains(r.out, "removed from 1 record") {
		t.Fatalf("%+v", r)
	}
	if r := run(t, nil, "schema", "add-field", g, "--json", `{"name":"tags","type":"line"}`); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if r := run(t, nil, "schema", "set-type", g, "tags", "list line"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if got := string(mustReadFile(t, g)); !strings.Contains(got, "%field tags list line\n") || strings.Contains(got, "video: C1") {
		t.Fatalf("%s", got)
	}
	if r := run(t, nil, "schema", "init", filepath.Join(dir, "x.arec"), "--json", `{"type":"X"}`, "--key", "k"); r.code != 1 || !strings.Contains(r.err, "not both") {
		t.Fatalf("%+v", r)
	}
	for _, extra := range [][]string{nil, {"--dry-run"}} { // CA-3: the dry run fails the same way
		args := append([]string{"schema", "init", filepath.Join(dir, "nada", "x.arec")}, extra...)
		if r := run(t, nil, args...); r.code != 1 || !strings.Contains(r.err, "lock file") {
			t.Fatalf("%v %+v", extra, r)
		}
	}
	h := filepath.Join(dir, "h.arec")
	if r := run(t, nil, "schema", "init", h, "--type", "Coisa", "--doc", `uma\ncoisa`, "--field", "a line", "--field", "b int", "--sort", "a -b"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if got := string(mustReadFile(t, h)); got != "%agentrec 1\n%type Coisa\n  doc: |\n    uma\n    coisa\n%sort a -b\n\n%field a line\n%field b int\n" {
		t.Fatalf("%q", got)
	}
	if r := run(t, nil, "schema", "drop-field", filepath.Join(dir, "nao.arec"), "a"); r.code != 1 || !strings.Contains(r.err, "does not exist") {
		t.Fatalf("%+v", r)
	}
	if r := run(t, nil, "schema", "init", filepath.Join(dir, "x.rec")); r.code != 1 || !strings.Contains(r.err, ".arec") {
		t.Fatalf("%+v", r)
	}
	if r := run(t, nil, "schema", "set-doc", g, "chave"); r.code != 1 || !strings.Contains(r.err, "expected TARGET=TEXT") {
		t.Fatalf("%+v", r)
	}
}

func mustReadFile(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
