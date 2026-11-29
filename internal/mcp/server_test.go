package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/darley-raffael/agentrec/internal/arec"
	"github.com/darley-raffael/agentrec/internal/ops"
	"github.com/darley-raffael/agentrec/internal/store"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func connect(t *testing.T, files ...string) *sdk.ClientSession {
	t.Helper()
	ctx := context.Background()
	st, ct := sdk.NewInMemoryTransports()
	srv := NewServer(files, "test")
	if _, err := srv.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	c := sdk.NewClient(&sdk.Implementation{Name: "tester", Version: "1"}, nil)
	cs, err := c.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

func call(t *testing.T, cs *sdk.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	r, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var sb strings.Builder
	for _, c := range r.Content {
		if tc, ok := c.(*sdk.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	return sb.String(), r.IsError
}

func TestTools(t *testing.T) {
	f := filepath.Join(t.TempDir(), "facts.arec")
	_ = os.WriteFile(f, []byte("%agentrec 1\n%type Fact\n%key Id\n\n%field Id line\n%field Text line\n%field Confidence enum\n  values:\n    high\n    low\n\nId: f1\nText: Uses Go\nConfidence: high\n"), 0o644)
	cs := connect(t, f)

	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range tools.Tools {
		names = append(names, tl.Name)
	}
	if strings.Join(names, ",") != "aggregate,count,delete,describe,insert,query,schema,update,upsert,validate" {
		t.Fatalf("tools: %v", names)
	}

	if out, _ := call(t, cs, "describe", nil); !strings.Contains(out, "Confidence (enum: high, low") {
		t.Fatal(out)
	}
	out, isErr := call(t, cs, "insert", map[string]any{"record": map[string]any{"Id": "f2", "Text": "Uses Redis", "Confidence": "low", "Tags": []any{"infra"}}})
	if !isErr || !strings.Contains(out, `unknown field "Tags"`) {
		t.Fatalf("closed schema should reject Tags: %s", out)
	}
	if out, isErr = call(t, cs, "insert", map[string]any{"record": map[string]any{"Id": "f2", "Text": "Uses Redis", "Confidence": "low"}}); isErr {
		t.Fatal(out)
	}
	if out, _ = call(t, cs, "count", map[string]any{"where": []any{map[string]any{"field": "Confidence", "op": "eq", "value": "low"}}}); out != "1" {
		t.Fatalf("count = %q", out)
	}
	// CA-10: in/nin/gte/lte are in the schema, and in takes an array
	for _, tl := range tools.Tools {
		if tl.Name != "query" {
			continue
		}
		raw, _ := json.Marshal(tl.InputSchema)
		for _, op := range []string{`"in"`, `"nin"`, `"gte"`, `"lte"`, `"array"`} {
			if !strings.Contains(string(raw), op) {
				t.Fatalf("query schema lacks %s: %s", op, raw)
			}
		}
	}
	if out, isErr = call(t, cs, "count", map[string]any{"where": []any{map[string]any{"field": "Confidence", "op": "in", "value": []any{"low", "high"}}}}); isErr || out != "2" {
		t.Fatalf("count in = %q", out)
	}
	// CA-14 (consultas-e-referencias): aggregate through MCP, same result as ops/CLI
	if out, isErr = call(t, cs, "aggregate", map[string]any{"group_by": []any{"Confidence"}, "metrics": []any{"count"}}); isErr || out != "Fact[2]{Confidence|count}\nhigh|1\nlow|1\n" {
		t.Fatalf("aggregate = %q", out)
	}
	if out, isErr = call(t, cs, "query", map[string]any{"where": []any{map[string]any{"field": "Confidence", "op": "nin", "value": []any{"high"}}}, "fields": []any{"Id"}}); isErr || out != "Fact[1]{Id}\nf2\n" {
		t.Fatalf("query nin = %q", out)
	}
	if out, isErr = call(t, cs, "count", map[string]any{"where": []any{map[string]any{"field": "Confidence", "op": "in", "value": []any{"xpto"}}}}); !isErr || !strings.Contains(out, "allowed: high, low") {
		t.Fatalf("enum check in = %q", out)
	}
	if out, isErr = call(t, cs, "count", map[string]any{"where": []any{map[string]any{"field": "Confidence", "op": "in", "value": []any{}}}}); !isErr || !strings.Contains(out, "at least one value") {
		t.Fatalf("empty in = %q", out) // CA-6
	}
	if out, isErr = call(t, cs, "count", map[string]any{"where": []any{map[string]any{"field": "Text", "op": "eq", "value": []any{"x"}}}}); !isErr || !strings.Contains(out, "use in/nin") {
		t.Fatalf("array on eq = %q", out)
	}
	out, isErr = call(t, cs, "update", map[string]any{"where": []any{map[string]any{"field": "Id", "op": "eq", "value": "f1"}},
		"set": map[string]any{"Text": "x"}, "append": map[string]any{"Text": "y"}})
	if !isErr || !strings.Contains(out, "use set OR append") {
		t.Fatal(out)
	}
	// escritas-e-esquema CA-3: expect through MCP (and the schema says integer, not array)
	if out, isErr = call(t, cs, "delete", map[string]any{"where": []any{map[string]any{"field": "Id", "op": "eq", "value": "nope"}}, "expect": 1}); !isErr || !strings.Contains(out, "expected 1 record(s) to change, 0 matched") {
		t.Fatalf("expect: %s", out)
	}
	if out, isErr = call(t, cs, "update", map[string]any{"where": []any{map[string]any{"field": "Id", "op": "eq", "value": "f2"}}, "set": map[string]any{"Text": "y"}, "expect": 1}); isErr {
		t.Fatalf("update with expect 1: %s", out)
	}
	if out, isErr = call(t, cs, "update", map[string]any{"where": []any{map[string]any{"field": "Id", "op": "eq", "value": "f2"}}, "set": map[string]any{"Text": "z"}, "expect": nil}); isErr {
		t.Fatalf("expect null must be accepted: %s", out)
	}
	for _, tl := range tools.Tools {
		if tl.Name == "update" {
			raw, _ := json.Marshal(tl.InputSchema)
			if !strings.Contains(string(raw), `(conflict)","type":["null","integer"]`) {
				t.Fatalf("expect schema: %s", raw)
			}
		}
	}
	data, _ := os.ReadFile(f)
	if !strings.Contains(string(data), " mcp:tester\n") || !strings.Contains(string(data), "@created: ") {
		t.Fatalf("actor from clientInfo missing:\n%s", data)
	}

	// CA-17: an edit made by a human between two calls is visible immediately
	fh, _ := os.OpenFile(f, os.O_APPEND|os.O_WRONLY, 0)
	fh.WriteString("\nId: f3\nText: added by hand\nConfidence: high\n")
	fh.Close()
	if out, _ = call(t, cs, "query", map[string]any{"where": []any{map[string]any{"field": "Text", "op": "word", "value": "hand"}}, "fields": []any{"Id"}}); out != "Fact[1]{Id}\nf3\n" {
		t.Fatalf("query after hand edit: %q", out)
	}
	if out, _ = call(t, cs, "validate", nil); !strings.Contains(out, "0 errors") {
		t.Fatal(out)
	}
	if out, isErr = call(t, cs, "delete", map[string]any{"where": []any{map[string]any{"field": "Id", "op": "eq", "value": "f3"}}}); isErr || out != "1 record deleted: f3" {
		t.Fatal(out)
	}
}

func TestUpsert(t *testing.T) { // RN-14, CA-17
	dir := t.TempDir()
	const start = "%agentrec 1\n%type Fact\n%key Id\n\n%field Id line\n%field Text line\n%field Confidence enum\n  values:\n    high\n    low\n%field Tags list line\n\nId: f1\nText: Uses Go\nConfidence: high\nTags:\n  - a\n"
	viaMCP, viaOps := filepath.Join(dir, "mcp.arec"), filepath.Join(dir, "ops.arec")
	_ = os.WriteFile(viaMCP, []byte(start), 0o644)
	_ = os.WriteFile(viaOps, []byte(start), 0o644)
	cs := connect(t, viaMCP)
	inputs := []map[string]any{
		{"Id": "f2", "Text": "Uses Redis", "Confidence": "low"},
		{"Id": "f1", "Confidence": "low", "Tags": nil},
	}
	for i, wantOut := range []string{"inserted f2", "updated f1"} {
		out, isErr := call(t, cs, "upsert", map[string]any{"record": inputs[i], "actor": "agent:x"})
		if isErr || out != wantOut {
			t.Fatalf("mcp upsert %d: %q", i, out)
		}
		if _, err := store.Write(viaOps, false, store.Options{}, func(d *arec.Document) (string, error) {
			return ops.Upsert(d, ops.Request{Record: inputs[i]}, ops.Env{Actor: "agent:x", Path: viaOps})
		}); err != nil {
			t.Fatal(err)
		}
	}
	a, _ := os.ReadFile(viaMCP)
	b, _ := os.ReadFile(viaOps)
	if stripTimes(string(a)) != stripTimes(string(b)) {
		t.Fatalf("MCP and CLI path differ:\n%s\n---\n%s", a, b)
	}
	if out, isErr := call(t, cs, "upsert", map[string]any{"record": map[string]any{"Text": "no key"}}); !isErr || !strings.Contains(out, "key field Id") {
		t.Fatal(out)
	}
}

// stripTimes drops provenance timestamps, which differ between two runs.
func stripTimes(s string) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if !strings.HasPrefix(l, "@") {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

func TestExpandAndRefs(t *testing.T) { // consultas-e-referencias CA-10, CA-11 via MCP
	dir := t.TempDir()
	a, c := filepath.Join(dir, "a.arec"), filepath.Join(dir, "c.arec")
	_ = os.WriteFile(a, []byte("%agentrec 1\n%type A\n%key Id\n\n%field Id line\n%field Canal ref\n  record: c.arec\n\nId: a1\nCanal: x\n"), 0o644)
	_ = os.WriteFile(c, []byte("%agentrec 1\n%type Canal\n%key Id\n\nId: x\nNome: Xis\n"), 0o644)
	cs := connect(t, a)
	if out, isErr := call(t, cs, "query", map[string]any{"expand": []any{"Canal"}, "format": "json"}); isErr || !strings.Contains(out, `"Nome": "Xis"`) {
		t.Fatalf("expand: %s", out)
	}
	if out, isErr := call(t, cs, "insert", map[string]any{"record": map[string]any{"Id": "a2", "Canal": "y"}}); !isErr || !strings.Contains(out, `"y" does not exist in c.arec`) {
		t.Fatalf("external reference must be validated on writes: %s", out)
	}
	if out, _ := call(t, cs, "validate", nil); !strings.Contains(out, "0 errors, 0 warnings") {
		t.Fatalf("validate with file context: %s", out)
	}
}

func TestNearestMCP(t *testing.T) { // ajustes-do-piloto RN-5, RN-6
	f := filepath.Join(t.TempDir(), "l.arec")
	_ = os.WriteFile(f, []byte("%agentrec 1\n%type L\n\n%field V line\n%field Idade int\n\nV: a\nIdade: 3\n\nV: a\nIdade: 23\n\nV: b\nIdade: 30\n"), 0o644)
	cs := connect(t, f)
	if out, isErr := call(t, cs, "query", map[string]any{"nearest": "Idade=24", "per": []any{"V"}}); isErr || out != "L[2]{V|Idade}\na|23\nb|30\n" {
		t.Fatalf("nearest: %q", out)
	}
	// a string with commas is split into items; an array item keeps its comma (RN-22)
	g := filepath.Join(t.TempDir(), "g.arec")
	_ = os.WriteFile(g, []byte("%agentrec 1\n%type A\n%key Id\n\n%field Id line\n%field T list line\n%field Obs line\n\nId: 1\nT: x\n"), 0o644)
	cs2 := connect(t, g)
	for v, want := range map[any]string{"C1,C2": "T:\n  - C1\n  - C2\n"} {
		if out, isErr := call(t, cs2, "upsert", map[string]any{"record": map[string]any{"Id": "1", "T": v}}); isErr {
			t.Fatal(out)
		}
		if data, _ := os.ReadFile(g); !strings.Contains(string(data), want) {
			t.Fatalf("%v:\n%s", v, data)
		}
	}
	if out, isErr := call(t, cs2, "upsert", map[string]any{"record": map[string]any{"Id": "1", "T": []any{"a;b, c"}, "Obs": "ruim; ok"}}); isErr {
		t.Fatal(out)
	}
	// ';' escaped only in list columns
	if out, _ := call(t, cs2, "query", map[string]any{"fields": []any{"T", "Obs"}}); out != "A[1]{T|Obs}\na\\;b, c|ruim; ok\n" {
		t.Fatalf("recview escaping: %q", out)
	}
}

func TestSeveralFiles(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.arec"), filepath.Join(dir, "b.arec")
	_ = os.WriteFile(a, []byte("%agentrec 1\n\nX: 1\n"), 0o644)
	_ = os.WriteFile(b, []byte("%agentrec 1\n\nX: 1\n\nX: 2\n"), 0o644)
	cs := connect(t, a, b)
	if out, isErr := call(t, cs, "count", nil); !isErr || !strings.Contains(out, "pass file") {
		t.Fatal(out)
	}
	if out, _ := call(t, cs, "count", map[string]any{"file": "b.arec"}); out != "2" {
		t.Fatal(out)
	}
}

func TestFileMatching(t *testing.T) {
	s := &server{files: []string{"/x/a.arec", "/y/a.arec", "/z/b.arec"}}
	if f, err := s.file("b.arec"); err != nil || f != "/z/b.arec" {
		t.Fatal(f, err)
	}
	if _, err := s.file("a.arec"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatal(err)
	}
	if f, _ := s.file("/y/a.arec"); f != "/y/a.arec" {
		t.Fatal(f)
	}
	if _, err := s.file("/elsewhere/b.arec"); err == nil {
		t.Fatal("a different path with the same basename must not match")
	}
}

func TestSchemaTool(t *testing.T) { // esquema-por-comando RN-1 — CA-1, CA-18 (MCP)
	dir := t.TempDir()
	f := filepath.Join(dir, "tarefas.arec")
	cs := connect(t, f)
	args := map[string]any{"op": "init", "type_name": "Tarefa", "key": "id", "fields": []any{
		map[string]any{"name": "status", "type": "enum", "values": []any{map[string]any{"value": "aberta", "doc": "a fazer"}, "feita"}},
		map[string]any{"name": "dono", "type": "ref", "record": "pessoas.arec", "broken": "warn"},
	}}
	if out, isErr := call(t, cs, "schema", map[string]any{"op": "init", "dry_run": true, "key": "id"}); isErr || !strings.HasPrefix(out, "dry run") {
		t.Fatal(out)
	}
	if _, err := os.Stat(f); err == nil {
		t.Fatal("dry run created the file")
	}
	if out, isErr := call(t, cs, "schema", args); isErr {
		t.Fatal(out)
	}
	got, _ := os.ReadFile(f)
	want := "%agentrec 1\n%type Tarefa\n%key id\n\n%field id line\n%field status enum\n  values:\n    aberta: a fazer\n    feita\n%field dono ref\n  record: pessoas.arec\n  broken: warn\n"
	if string(got) != want {
		t.Fatalf("%q", got)
	}
	if out, isErr := call(t, cs, "insert", map[string]any{"record": map[string]any{"id": "1", "status": "aberta"}}); isErr {
		t.Fatal(out)
	}
	if out, isErr := call(t, cs, "schema", map[string]any{"op": "add-field", "spec": map[string]any{"name": "prazo", "type": "date", "doc": "até quando"}}); isErr {
		t.Fatal(out)
	}
	if out, isErr := call(t, cs, "schema", map[string]any{"op": "set-doc", "docs": map[string]any{"status.feita": "pronta", "%type": "o que fazer"}}); isErr {
		t.Fatal(out)
	}
	if out, isErr := call(t, cs, "schema", map[string]any{"op": "rename-field", "field": "prazo", "to": "ate"}); isErr {
		t.Fatal(out)
	}
	got, _ = os.ReadFile(f)
	for _, s := range []string{"%type Tarefa\n  doc: o que fazer\n", "    feita: pronta\n", "%field ate date\n  doc: até quando\n"} {
		if !strings.Contains(string(got), s) {
			t.Fatalf("missing %q:\n%s", s, got)
		}
	}
	if out, isErr := call(t, cs, "schema", map[string]any{"op": "init"}); !isErr || !strings.Contains(out, "already exists") {
		t.Fatal(out)
	}
	if out, isErr := call(t, cs, "schema", map[string]any{"op": "set-type", "field": "status", "type": "int"}); !isErr || !strings.Contains(out, "nothing was written") {
		t.Fatal(out)
	}
	// spec without name/type: add-field takes the name from field; set-type
	// takes only the properties of the new type (review finding)
	if out, isErr := call(t, cs, "schema", map[string]any{"op": "add-field", "field": "resp", "spec": map[string]any{"type": "line"}}); isErr {
		t.Fatal(out)
	}
	if out, isErr := call(t, cs, "schema", map[string]any{"op": "set-type", "field": "resp", "type": "list ref", "spec": map[string]any{"record": []any{"pessoas.arec"}, "file": "notas/{}.md"}}); isErr {
		t.Fatal(out)
	}
	if out, isErr := call(t, cs, "schema", map[string]any{"op": "add-field", "spec": map[string]any{"name": "n", "type": "int"}, "default": 3}); isErr {
		t.Fatal(out)
	}
	got, _ = os.ReadFile(f)
	if !strings.Contains(string(got), "%field resp list ref\n  record: pessoas.arec\n  file: notas/{}.md\n%field n int\n") || !strings.Contains(string(got), "n: 3\n") {
		t.Fatalf("%s", got)
	}
}
