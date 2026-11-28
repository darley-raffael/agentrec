package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/darley-raffael/agentrec/internal/ops"
	"github.com/darley-raffael/agentrec/internal/rec"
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
	f := filepath.Join(t.TempDir(), "facts.rec")
	_ = os.WriteFile(f, []byte("%rec: Fact\n%key: Id\n%type: Confidence enum high low\n\nId: f1\nText: Uses Go\nConfidence: high\n"), 0o644)
	cs := connect(t, f)

	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range tools.Tools {
		names = append(names, tl.Name)
	}
	if strings.Join(names, ",") != "aggregate,count,delete,describe,insert,query,update,upsert,validate" {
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
	if !strings.Contains(string(data), "Created_by: mcp:tester") {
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
	const start = "%rec: Fact\n%key: Id\n%type: Confidence enum high low\n\nId: f1\nText: Uses Go\nConfidence: high\nTags: a\n"
	viaMCP, viaOps := filepath.Join(dir, "mcp.rec"), filepath.Join(dir, "ops.rec")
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
		if _, err := store.Write(viaOps, false, store.Options{}, func(d *rec.Document) (string, error) {
			return ops.Upsert(d, ops.Request{Record: inputs[i]}, ops.Env{Actor: "agent:x"})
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
		if !strings.HasPrefix(l, "Created_at:") && !strings.HasPrefix(l, "Updated_at:") {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

func TestExpandAndRefs(t *testing.T) { // consultas-e-referencias CA-10, CA-11 via MCP
	dir := t.TempDir()
	a, c := filepath.Join(dir, "a.rec"), filepath.Join(dir, "c.rec")
	_ = os.WriteFile(a, []byte("%rec: A\n%key: Id\n%agentrec_ref: Canal c.rec\n\nId: a1\nCanal: x\n"), 0o644)
	_ = os.WriteFile(c, []byte("%rec: Canal\n%key: Id\n\nId: x\nNome: Xis\n"), 0o644)
	cs := connect(t, a)
	if out, isErr := call(t, cs, "query", map[string]any{"expand": []any{"Canal"}, "format": "json"}); isErr || !strings.Contains(out, `"Nome": "Xis"`) {
		t.Fatalf("expand: %s", out)
	}
	if out, isErr := call(t, cs, "insert", map[string]any{"record": map[string]any{"Id": "a2", "Canal": "y"}}); !isErr || !strings.Contains(out, `Canal "y" does not exist in c.rec`) {
		t.Fatalf("external reference must be validated on writes: %s", out)
	}
	if out, _ := call(t, cs, "validate", nil); !strings.Contains(out, "0 errors, 0 warnings") {
		t.Fatalf("validate with file context: %s", out)
	}
}

func TestNearestMCP(t *testing.T) { // ajustes-do-piloto RN-5, RN-6
	f := filepath.Join(t.TempDir(), "l.rec")
	_ = os.WriteFile(f, []byte("%rec: L\n%type: Idade int\n\nV: a\nIdade: 3\n\nV: a\nIdade: 23\n\nV: b\nIdade: 30\n"), 0o644)
	cs := connect(t, f)
	if out, isErr := call(t, cs, "query", map[string]any{"nearest": "Idade=24", "per": []any{"V"}}); isErr || out != "L[2]{V|Idade}\na|23\nb|30\n" {
		t.Fatalf("nearest: %q", out)
	}
	// ajustes-do-piloto CA-1 through MCP: a string or an array item with the separator
	g := filepath.Join(t.TempDir(), "g.rec")
	_ = os.WriteFile(g, []byte("%rec: A\n%key: Id\n%agentrec_list: T ,\n\nId: 1\nT: x\n"), 0o644)
	cs2 := connect(t, g)
	for _, v := range []any{"C1,C2", []any{"C1,C2"}} {
		if out, isErr := call(t, cs2, "upsert", map[string]any{"record": map[string]any{"Id": "1", "T": v}}); isErr {
			t.Fatal(out)
		}
		if data, _ := os.ReadFile(g); !strings.Contains(string(data), "T: C1, C2\n") {
			t.Fatalf("%v:\n%s", v, data)
		}
	}
	// CA-3 through query: ';' escaped only in list columns
	_ = os.WriteFile(g, []byte("%rec: A\n%key: Id\n%agentrec_list: T ,\n\nId: 1\nT: a;b, c\nObs: ruim; ok\n"), 0o644)
	if out, _ := call(t, cs2, "query", map[string]any{"fields": []any{"T", "Obs"}}); out != "A[1]{T|Obs}\na\\;b;c|ruim; ok\n" {
		t.Fatalf("recview escaping: %q", out)
	}
}

func TestSeveralFiles(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.rec"), filepath.Join(dir, "b.rec")
	_ = os.WriteFile(a, []byte("X: 1\n"), 0o644)
	_ = os.WriteFile(b, []byte("X: 1\n\nX: 2\n"), 0o644)
	cs := connect(t, a, b)
	if out, isErr := call(t, cs, "count", nil); !isErr || !strings.Contains(out, "pass file") {
		t.Fatal(out)
	}
	if out, _ := call(t, cs, "count", map[string]any{"file": "b.rec"}); out != "2" {
		t.Fatal(out)
	}
}

func TestFileMatching(t *testing.T) {
	s := &server{files: []string{"/x/a.rec", "/y/a.rec", "/z/b.rec"}}
	if f, err := s.file("b.rec"); err != nil || f != "/z/b.rec" {
		t.Fatal(f, err)
	}
	if _, err := s.file("a.rec"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatal(err)
	}
	if f, _ := s.file("/y/a.rec"); f != "/y/a.rec" {
		t.Fatal(f)
	}
	if _, err := s.file("/elsewhere/b.rec"); err == nil {
		t.Fatal("a different path with the same basename must not match")
	}
}
