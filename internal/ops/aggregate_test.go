package ops

import (
	"strings"
	"testing"

	"github.com/darley-raffael/agentrec/internal/query"
)

const readings = `%agentrec 1
%type Leitura
%key Id

%field Id line
%field Canal line
%field Ficaram decimal
%field Views int
%field Data date
%field Tags list line
%field Texto line

Id: C1
Canal: imensitude
Ficaram: 1
Views: 10
Data: 2026-11-20
Tags:
  - infra
  - dados

Id: C2
Canal: imensitude
Ficaram: 2
Views: 5
Data: 2026-11-25
Tags:
  - infra

Id: C3
Canal: imensitude
Ficaram: 2
Data: 2026-11-21

Id: E1
Canal: zeca
Views: 7
Texto: sem ficaram

Id: X1
Ficaram: 9
`

func agg(t *testing.T, req Request) string {
	t.Helper()
	out, err := Aggregate(doc(t, readings), req, env())
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAggregate(t *testing.T) {
	// CA-1, CA-3, CA-6: count and avg by channel; E1 has no Ficaram (counted, not averaged);
	// X1 has no Canal (empty group, sorted last)
	got := agg(t, Request{GroupBy: []string{"Canal"}, Metrics: []string{"count", "avg:Ficaram"}})
	want := "Leitura[3]{Canal|count|avg(Ficaram)}\nimensitude|3|1.6667\nzeca|1|\n|1|9\n"
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	// no metric = count; no group = one row; where applies
	if got := agg(t, Request{Where: []query.Cond{w("Canal", "eq", "zeca")}}); got != "Leitura[1]{count}\n1\n" {
		t.Fatalf("plain count: %q", got)
	}
	if got := agg(t, Request{Where: []query.Cond{w("Canal", "eq", "nada")}, Metrics: []string{"count", "sum:Views"}}); got != "Leitura[1]{count|sum(Views)}\n0|\n" {
		t.Fatalf("empty: %q", got)
	}
	if got := agg(t, Request{Where: []query.Cond{w("Canal", "eq", "nada")}, GroupBy: []string{"Canal"}}); got != "Leitura[0]{Canal|count}\n" {
		t.Fatalf("empty grouped: %q", got)
	}
	// CA-4: a list puts the record in one group per item
	got = agg(t, Request{GroupBy: []string{"Tags"}, Metrics: []string{"count", "sum:Views", "min:Data", "max:Views"}})
	want = "Leitura[3]{Tags|count|sum(Views)|min(Data)|max(Views)}\ndados|1|10|2026-11-20|10\ninfra|2|15|2026-11-20|10\n|3|7|2026-11-21|7\n"
	if got != want {
		t.Fatalf("by list:\n%s\nwant\n%s", got, want)
	}
	// CA-5: sort by a metric, descending, and limit
	got = agg(t, Request{GroupBy: []string{"Canal"}, Metrics: []string{"avg:Ficaram"}, Sort: "-avg(Ficaram)", Limit: 1})
	if got != "Leitura[1/3]{Canal|avg(Ficaram)}\n|9\n" {
		t.Fatalf("sort/limit: %q", got)
	}
	// several group fields
	got = agg(t, Request{GroupBy: []string{"Canal", "Tags"}, Where: []query.Cond{w("Canal", "present", nil)}})
	if !strings.Contains(got, "imensitude|dados|1\nimensitude|infra|2\nimensitude||1\nzeca||1\n") {
		t.Fatalf("two fields:\n%s", got)
	}
	// json: metrics are numbers, missing values null
	got = agg(t, Request{GroupBy: []string{"Canal"}, Metrics: []string{"count", "avg:Ficaram"}, Format: "json"})
	for _, s := range []string{`"avg(Ficaram)": 1.6667`, `"count": 3`, `"avg(Ficaram)": null`, `"Canal": "zeca"`} {
		if !strings.Contains(got, s) {
			t.Fatalf("json lacks %s:\n%s", s, got)
		}
	}
}

func TestAggregateErrors(t *testing.T) {
	d := doc(t, readings)
	cases := map[string]Request{
		"sum needs a numeric field; Canal is text": {Metrics: []string{"sum:Canal"}}, // CA-2
		`invalid metric "median:Views"`:            {Metrics: []string{"median:Views"}},
		"metric avg needs a field":                 {Metrics: []string{"avg"}},
		`unknown field "Nope" in metric`:           {Metrics: []string{"max:Nope"}},
		`unknown field "Nope" in group_by`:         {GroupBy: []string{"Nope"}},
		`unknown sort column "views"`:              {Sort: "views"},
		`unknown format "xml"`:                     {Format: "xml"},
	}
	for want, req := range cases {
		_, err := Aggregate(d, req, env())
		mustErr(t, err, want)
	}
}

func TestAggregateReviewFixes(t *testing.T) {
	run := func(body string, req Request) string {
		t.Helper()
		out, err := Aggregate(doc(t, body), req, env())
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	// Inf is not a decimal: unreadable and skipped, JSON stays valid
	if got := run("%agentrec 1\n%type R\n\n%field V decimal\n\nV: 1\n\nV: +Inf\n", Request{Metrics: []string{"sum:V", "max:V"}, Format: "json"}); !strings.Contains(got, `"sum(V)": 1`) || !strings.Contains(got, `"max(V)": 1`) {
		t.Fatalf("inf/nan:\n%s", got)
	}
	// exact integer sum; max keeps the stored value
	got := run("%agentrec 1\n%type R\n\n%field V int\n\nV: 9007199254740993\n\nV: 2\n", Request{Metrics: []string{"sum:V", "max:V"}, Format: "json"})
	if !strings.Contains(got, `"sum(V)": 9007199254740995`) || !strings.Contains(got, `"max(V)": 9007199254740993`) {
		t.Fatalf("big ints:\n%s", got)
	}
	// float sum without binary noise
	if got := run("%agentrec 1\n%type R\n\n%field V decimal\n\nV: 0.1\n\nV: 0.2\n", Request{Metrics: []string{"sum:V"}}); got != "R[1]{sum(V)}\n0.3\n" {
		t.Fatalf("float sum: %q", got)
	}
	// numeric group values group by value; empty text metric is null in JSON
	body := "%agentrec 1\n%type R\n\n%field G int\n%field N line\n\nG: 01\nN: b\n\nG: 1\nN: a\n\nG: 2\n"
	if got := run(body, Request{GroupBy: []string{"G"}, Metrics: []string{"count", "min:N"}}); got != "R[2]{G|count|min(N)}\n01|2|a\n2|1|\n" {
		t.Fatalf("numeric groups: %q", got)
	}
	if got := run(body, Request{GroupBy: []string{"G"}, Metrics: []string{"min:N"}, Format: "json"}); !strings.Contains(got, `"min(N)": null`) {
		t.Fatalf("null:\n%s", got)
	}
	// sort by a group column, descending
	if got := run(body, Request{GroupBy: []string{"G"}, Sort: "-G"}); got != "R[2]{G|count}\n2|1\n01|2\n" {
		t.Fatalf("sort group desc: %q", got)
	}
	// RN-2 with a field inferred as numeric (no %type)
	if got := run("%agentrec 1\n%type R\n\nV: 2\n\nV: 3\n", Request{Metrics: []string{"avg:V"}}); got != "R[1]{avg(V)}\n2.5\n" {
		t.Fatalf("inferred numeric: %q", got)
	}
}
