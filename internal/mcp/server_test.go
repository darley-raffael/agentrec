package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	if strings.Join(names, ",") != "count,delete,describe,insert,query,update,validate" {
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
	if out, isErr = call(t, cs, "query", map[string]any{"where": []any{map[string]any{"field": "Confidence", "op": "nin", "value": []any{"high"}}}, "fields": []any{"Id"}}); isErr || out != "Fact[1]{Id}\nf2\n" {
		t.Fatalf("query nin = %q", out)
	}
	if out, isErr = call(t, cs, "count", map[string]any{"where": []any{map[string]any{"field": "Confidence", "op": "in", "value": []any{"xpto"}}}}); !isErr || !strings.Contains(out, "allowed: high, low") {
		t.Fatalf("enum check in = %q", out)
	}
	out, isErr = call(t, cs, "update", map[string]any{"where": []any{map[string]any{"field": "Id", "op": "eq", "value": "f1"}},
		"set": map[string]any{"Text": "x"}, "append": map[string]any{"Text": "y"}})
	if !isErr || !strings.Contains(out, "use set OR append") {
		t.Fatal(out)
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
