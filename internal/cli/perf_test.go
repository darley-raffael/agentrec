package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestPerformance10k (CA-21): query and update on 10,000 records through the
// CLI (process start, read, parse, validate, write) stay under 500 ms.
func TestPerformance10k(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode")
	}
	var sb strings.Builder
	sb.WriteString("%agentrec 1\n%type Fact\n%key Id\n\n%field Id line\n%field Text line\n%field Confidence enum\n  values:\n    high\n    medium\n    low\n%field Score int\n%field Tags list line\n%field Created date\n")
	levels := []string{"high", "medium", "low"}
	for i := range 10000 {
		fmt.Fprintf(&sb, "\nId: f%d\nText: Fact number %d about service %d and its configuration\nConfidence: %s\nScore: %d\nTags:\n  - t%d\nCreated: 2026-%02d-%02d\n",
			i, i, i%37, levels[i%3], i%100, i%11, i%12+1, i%28+1)
	}
	f := filepath.Join(t.TempDir(), "big.arec")
	_ = os.WriteFile(f, []byte(sb.String()), 0o644)
	env := []string{"AGENTREC_ACTOR=perf"}
	measure := func(args ...string) time.Duration {
		best := time.Hour
		for range 3 {
			start := time.Now()
			r := run(t, env, args...)
			d := time.Since(start)
			if r.code != 0 {
				t.Fatalf("%v: %s", args, r.err)
			}
			best = min(best, d)
		}
		return best
	}
	q := measure("query", f, "-w", "Confidence = high", "-w", "Score > 50", "--sort", "-Score", "--limit", "20")
	c := measure("count", f, "-w", "Text word configuration")
	u := measure("update", f, "-w", "Id = f9999", "--set", "Score=99")
	m := measure("update", f, "-w", "Tags = t3", "--set", "Confidence=low")
	t.Logf("10k records: query %v, count %v, update one %v, update many %v", q, c, u, m)
	for name, d := range map[string]time.Duration{"query": q, "count": c, "update one": u, "update many": m} {
		if d > 500*time.Millisecond {
			t.Errorf("%s took %v (> 500ms)", name, d)
		}
	}
}
