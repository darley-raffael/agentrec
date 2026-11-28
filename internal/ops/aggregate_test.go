package ops

import (
	"strings"
	"testing"

	"github.com/darley-raffael/agentrec/internal/query"
)

const readings = `%rec: Leitura
%key: Id
%type: Ficaram real
%type: Views int
%type: Data date

Id: C1
Canal: imensitude
Ficaram: 1
Views: 10
Data: 2026-11-20
Tags: infra
Tags: dados

Id: C2
Canal: imensitude
Ficaram: 2
Views: 5
Data: 2026-11-25
Tags: infra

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
