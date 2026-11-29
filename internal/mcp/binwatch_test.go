package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestBinWatch(t *testing.T) { // #17
	exe := filepath.Join(t.TempDir(), "agentrec")
	_ = os.WriteFile(exe, []byte("old"), 0o755)
	installed, calls := "0.3.1", 0
	w := watchBinary(exe, "0.3.0", func(string) string { calls++; return installed })

	if n := w.note(); n != "" {
		t.Fatalf("unchanged: %q", n)
	}
	// replaced by a newer version (a different size is enough to notice it)
	_ = os.WriteFile(exe, []byte("newer"), 0o755)
	want := "agentrec 0.3.1 is installed, but this MCP server is still 0.3.0; restart the MCP client"
	if n := w.note(); !strings.Contains(n, want) {
		t.Fatalf("replaced: %q", n)
	}
	if w.note(); calls != 1 {
		t.Fatalf("version read %d times; it should be cached", calls)
	}
	// replaced again, version unknown
	installed = ""
	later := time.Now().Add(time.Hour)
	_ = os.Chtimes(exe, later, later)
	if n := w.note(); !strings.Contains(n, "executable was replaced after this MCP server started (running 0.3.0)") {
		t.Fatalf("unknown version: %q", n)
	}
	// reinstalled with the running version: nothing to say
	installed = "0.3.0"
	_ = os.WriteFile(exe, []byte("same version"), 0o755)
	if n := w.note(); n != "" {
		t.Fatalf("same version: %q", n)
	}
	// a failed read is retried after retryUnknown, not kept for good
	_ = os.WriteFile(exe, []byte("retry"), 0o755)
	installed = ""
	if n := w.note(); !strings.Contains(n, "executable was replaced") {
		t.Fatalf("failed read: %q", n)
	}
	installed, w.seenAt = "0.3.0", time.Now().Add(-2*retryUnknown)
	if n := w.note(); n != "" {
		t.Fatalf("retried read: %q", n)
	}
	// a rebuilt development binary also says dev: still reported as replaced
	d := watchBinary(exe, "dev", func(string) string { return "dev" })
	_ = os.WriteFile(exe, []byte("rebuilt"), 0o755)
	if n := d.note(); !strings.Contains(n, "executable was replaced after this MCP server started (running dev)") {
		t.Fatalf("dev rebuild: %q", n)
	}
	// missing (moved aside mid-upgrade): no note, no error
	_ = os.Remove(exe)
	if n := w.note(); n != "" {
		t.Fatalf("missing: %q", n)
	}
	var none *binWatch
	if none.note() != "" {
		t.Fatal("nil watch")
	}
}

func TestBinWatchInResults(t *testing.T) { // #17: the note reaches tool results, errors included
	f := filepath.Join(t.TempDir(), "facts.arec")
	_ = os.WriteFile(f, []byte("%agentrec 1\n%type Fact\n%key Id\n\nId: f1\n"), 0o644)
	exe := filepath.Join(t.TempDir(), "agentrec")
	_ = os.WriteFile(exe, []byte("old"), 0o755)
	s := &server{files: []string{f}, version: "0.3.0", bin: watchBinary(exe, "0.3.0", func(string) string { return "0.3.1" })}
	_ = os.WriteFile(exe, []byte("newer"), 0o755)
	for _, err := range []error{nil, os.ErrNotExist} {
		r, _, _ := s.result("ok\n", err)
		txt := r.Content[0].(*sdk.TextContent).Text
		if !strings.HasSuffix(txt, "\nnote: agentrec 0.3.1 is installed, but this MCP server is still 0.3.0; restart the MCP client to use the new version.\n") || r.IsError != (err != nil) {
			t.Fatalf("%v: %q", err, txt)
		}
	}
}

func TestDescribeShowsVersion(t *testing.T) { // #17
	f := filepath.Join(t.TempDir(), "facts.arec")
	_ = os.WriteFile(f, []byte("%agentrec 1\n%type Fact\n%key Id\n\nId: f1\n"), 0o644)
	if out, _ := call(t, connect(t, f), "describe", nil); !strings.HasSuffix(out, "\nserver: agentrec test\n") {
		t.Fatalf("%q", out)
	}
}
