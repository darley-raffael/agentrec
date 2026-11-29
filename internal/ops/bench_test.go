package ops

import (
	"fmt"
	"strings"
	"testing"

	"github.com/darley-raffael/agentrec/internal/arec"
	"github.com/darley-raffael/agentrec/internal/query"
)

func bigDoc(b *testing.B) []byte {
	var sb strings.Builder
	sb.WriteString("%agentrec 1\n%type Fact\n%key Id\n\n%field Id line\n%field Text line\n%field Confidence enum\n  values:\n    high\n    medium\n    low\n%field Score int\n%field Tags list line\n")
	lv := []string{"high", "medium", "low"}
	for i := range 10000 {
		fmt.Fprintf(&sb, "\nId: f%d\nText: Fact number %d about service %d\nConfidence: %s\nScore: %d\nTags:\n  - t%d\n", i, i, i%37, lv[i%3], i%100, i%11)
	}
	return []byte(sb.String())
}

func BenchmarkQuery10k(b *testing.B) {
	data := bigDoc(b)
	for b.Loop() {
		d, _ := arec.Parse(data)
		_, _ = Query(d, Request{Where: []query.Cond{{Field: "Confidence", Op: "eq", Value: "high"}, {Field: "Score", Op: "gt", Value: "50"}}, Sort: "-Score", Limit: 20}, Env{})
	}
}

func BenchmarkUpdate10k(b *testing.B) {
	data := bigDoc(b)
	for b.Loop() {
		d, _ := arec.Parse(data)
		_, _ = Update(d, Request{Where: []query.Cond{{Field: "Id", Op: "eq", Value: "f9999"}}, Set: map[string]any{"Score": "99"}}, Env{Actor: "x"})
		_ = d.Bytes()
	}
}
