package query

import (
	"strings"
	"testing"

	"github.com/darley-raffael/agentrec/internal/rec"
	"github.com/darley-raffael/agentrec/internal/schema"
)

const data = `%rec: Svc
%key: Id
%type: Port int
%type: Env enum dev prod
%type: Due date
%type: On bool

Id: s1
Port: 9000
Env: dev
Tags: infra
Tags: data
Text: Uses Redis and CI
On: yes
Due: 2026-03-01

Id: s2
Port: 443
Env: prod
Text: no cache here
On: false

Id: s3
Port: 80
Env: prod
Tags: infra
Text: exigência
Due: 2026-12-31T10:00:00-03:00
`

func setup(t *testing.T) (*schema.Schema, []*rec.Block) {
	d, err := rec.Parse([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	set := d.Sets()[0]
	return schema.Compile(set), set.Records
}

func ids(recs []*rec.Block) string {
	var out []string
	for _, r := range recs {
		v, _ := r.Get("Id")
		out = append(out, v)
	}
	return strings.Join(out, ",")
}

func run(t *testing.T, s *schema.Schema, recs []*rec.Block, conds ...Cond) string {
	t.Helper()
	f, err := Compile(s, conds)
	if err != nil {
		t.Fatal(err)
	}
	var out []*rec.Block
	for _, r := range recs {
		if f.Match(r) {
			out = append(out, r)
		}
	}
	return ids(out)
}

func TestOperators(t *testing.T) {
	s, recs := setup(t)
	cases := []struct {
		c    Cond
		want string
	}{
		{Cond{"Port", "gt", "1000"}, "s1"},   // numeric, not text (CA-9)
		{Cond{"Port", "lt", 500.0}, "s2,s3"}, // JSON number
		{Cond{"Port", "eq", "0443"}, "s2"},   // numeric equality
		{Cond{"Env", "eq", "prod"}, "s2,s3"},
		{Cond{"Env", "ne", "prod"}, "s1"},
		{Cond{"Tags", "eq", "infra"}, "s1,s3"}, // list membership
		{Cond{"Tags", "ne", "infra"}, "s2"},
		{Cond{"Tags", "contains", "dat"}, ""}, // list: item, not substring
		{Cond{"Tags", "contains", "DATA"}, "s1"},
		{Cond{"Text", "contains", "REDIS"}, "s1"},
		{Cond{"Text", "word", "CI"}, "s1"}, // not inside "exigência"
		{Cond{"Tags", "missing", nil}, "s2"},
		{Cond{"Due", "present", nil}, "s1,s3"},
		{Cond{"Due", "gt", "2026-06-01"}, "s3"},
		{Cond{"On", "eq", true}, "s1"},
		{Cond{"On", "eq", "no"}, "s2"},
	}
	for _, c := range cases {
		if got := run(t, s, recs, c.c); got != c.want {
			t.Errorf("%+v: got %q want %q", c.c, got, c.want)
		}
	}
	if got := run(t, s, recs, Cond{"Env", "eq", "prod"}, Cond{"Tags", "eq", "infra"}); got != "s3" {
		t.Errorf("AND: got %q", got)
	}
}

func TestCompileErrors(t *testing.T) {
	s, _ := setup(t)
	cases := map[string]Cond{
		`unknown field "Nope"`:    {"Nope", "eq", "x"},
		`unknown operator "like"`: {"Env", "like", "x"},
		`"stage" is not allowed`:  {"Env", "eq", "stage"},
		`needs a value`:           {"Env", "eq", nil},
		`"abc" is not a number`:   {"Port", "gt", "abc"},
		`is a date; use ISO 8601`: {"Due", "lt", "tomorrow"},
	}
	for want, c := range cases {
		_, err := Compile(s, []Cond{c})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%+v: want error containing %q, got %v", c, want, err)
		}
	}
}

func TestParseCLI(t *testing.T) {
	cases := map[string]Cond{
		"Status = pending":       {"Status", "eq", "pending"},
		"Port > 1000":            {"Port", "gt", "1000"},
		"Tags has infra":         {"Tags", "contains", "infra"},
		"Text ~ 'redis cache'":   {"Text", "contains", "redis cache"},
		"Text word CI":           {"Text", "word", "CI"},
		"Due missing":            {"Due", "missing", nil},
		"Title = Write the spec": {"Title", "eq", "Write the spec"},
	}
	for in, want := range cases {
		got, err := ParseCLI(in)
		if err != nil || got != want {
			t.Errorf("%q: got %+v, %v", in, got, err)
		}
	}
	for _, bad := range []string{"Status", "Status like x", "Status ="} {
		if _, err := ParseCLI(bad); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
}

func TestSort(t *testing.T) {
	s, recs := setup(t)
	Sort(s, recs, ParseSort("Port"))
	if got := ids(recs); got != "s3,s2,s1" {
		t.Fatalf("numeric sort: %s", got)
	}
	Sort(s, recs, ParseSort("-Due"))
	if got := ids(recs); got != "s3,s1,s2" {
		t.Fatalf("desc date sort, missing last: %s", got)
	}
}
