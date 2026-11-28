package ops

import (
	"fmt"
	"strings"
	"testing"

	"github.com/darley-raffael/agentrec/internal/query"
	"github.com/darley-raffael/agentrec/internal/rec"
)

func bigDoc(b *testing.B) []byte {
	var sb strings.Builder
	sb.WriteString("%rec: Fact\n%key: Id\n%type: Confidence enum high medium low\n%type: Score int\n")
	lv := []string{"high", "medium", "low"}
	for i := range 10000 {
		fmt.Fprintf(&sb, "\nId: f%d\nText: Fact number %d about service %d\nConfidence: %s\nScore: %d\nTags: t%d\n", i, i, i%37, lv[i%3], i%100, i%11)
	}
	return []byte(sb.String())
}

func BenchmarkQuery10k(b *testing.B) {
	data := bigDoc(b)
	for b.Loop() {
		d, _ := rec.Parse(data)
		_, _ = Query(d, Request{Where: []query.Cond{{Field: "Confidence", Op: "eq", Value: "high"}, {Field: "Score", Op: "gt", Value: "50"}}, Sort: "-Score", Limit: 20}, Env{})
	}
}

func BenchmarkUpdate10k(b *testing.B) {
	data := bigDoc(b)
	for b.Loop() {
		d, _ := rec.Parse(data)
		_, _ = Update(d, Request{Where: []query.Cond{{Field: "Id", Op: "eq", Value: "f9999"}}, Set: map[string]any{"Score": "99"}}, Env{Actor: "x"})
		_ = d.Bytes()
	}
}
