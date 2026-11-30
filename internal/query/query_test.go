package query

import (
	"reflect"
	"strings"
	"testing"

	"github.com/darley-raffael/agentrec/internal/arec"
	"github.com/darley-raffael/agentrec/internal/schema"
)

const data = `%agentrec 1
%type Svc
%key Id

%field Id line
%field Port int
%field Env enum
  values:
    dev
    prod
    interação
%field Due date
%field On bool
%field Tags list line
%field Text text
%field Load decimal

Id: s1
Port: 9000
Env: dev
Tags:
  - infra
  - data
Text: Uses Redis and CI
On: true
Due: 2026-03-01
Load: 72.6
@created: 2026-11-01T10:00:00-03:00 agent:a

Id: s2
Port: 443
Env: prod
Text: no cache here
On: false
Load: 10
@created: 2026-11-20T10:00:00-03:00 agent:b
@updated: 2026-11-21T10:00:00-03:00 agent:a

Id: s3
Port: 80
Env: interação
Tags:
  - infra
Text: exigência
Due: 2026-12-31
`

func setup(t *testing.T) (*schema.Schema, []*arec.Block) {
	d, err := arec.Parse([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return schema.Compile(d, ""), d.Records()
}

func ids(recs []*arec.Block) string {
	var out []string
	for _, r := range recs {
		v, _ := r.Get("Id")
		out = append(out, v)
	}
	return strings.Join(out, ",")
}

func run(t *testing.T, s *schema.Schema, recs []*arec.Block, conds ...Cond) string {
	t.Helper()
	f, err := Compile(s, conds)
	if err != nil {
		t.Fatal(err)
	}
	var out []*arec.Block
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
		{Cond{"Env", "eq", "prod"}, "s2"},
		{Cond{"Env", "ne", "prod"}, "s1,s3"},
		{Cond{"Env", "eq", "interac\u0327a\u0303o"}, "s3"}, // NFD input (RN-16)
		{Cond{"Tags", "eq", "infra"}, "s1,s3"},             // list membership
		{Cond{"Tags", "ne", "infra"}, "s2"},
		{Cond{"Tags", "contains", "dat"}, "s1"}, // list: substring of an item (#21)
		{Cond{"Tags", "contains", "DATA"}, "s1"},
		{Cond{"Tags", "contains", "nfr"}, "s1,s3"},
		{Cond{"Text", "contains", "REDIS"}, "s1"},
		{Cond{"Tags", "has", "dat"}, ""}, // has: whole item, not substring
		{Cond{"Tags", "has", "DATA"}, "s1"},
		{Cond{"Env", "has", "PROD"}, "s2"}, // text: whole value
		{Cond{"Env", "has", "pro"}, ""},
		{Cond{"Text", "word", "CI"}, "s1"}, // not inside "exigência"
		{Cond{"Tags", "missing", nil}, "s2"},
		{Cond{"Due", "present", nil}, "s1,s3"},
		{Cond{"Due", "gt", "2026-06-01"}, "s3"},
		{Cond{"On", "eq", true}, "s1"},
		{Cond{"On", "eq", "false"}, "s2"},
		// decimal comma in single-value operators (RN-19)
		{Cond{"Load", "gt", "72,5"}, "s1"},
		{Cond{"Load", "eq", "72,6"}, "s1"},
		{Cond{"Load", "in", "72,6"}, ""}, // in splits on commas: 72 or 6
		// provenance (RN-32)
		{Cond{"@created", "gte", "2026-11-10"}, "s2"},
		{Cond{"@updated_by", "eq", "agent:a"}, "s2"},
		{Cond{"@created", "missing", nil}, "s3"},
		// gte/lte (RN-5): inclusive, typed
		{Cond{"Port", "gte", "443"}, "s1,s2"},
		{Cond{"Port", "lte", 443.0}, "s2,s3"},
		{Cond{"Due", "gte", "2026-03-01"}, "s1,s3"}, // CA-8
		{Cond{"Due", "lte", "2026-03-01"}, "s1"},
		{Cond{"Tags", "lte", "data"}, "s1"}, // list: some item satisfies
		// in/nin (RN-1, RN-2)
		{Cond{"Env", "in", []any{"dev", "prod"}}, "s1,s2"},
		{Cond{"Env", "in", []any{"prod"}}, "s2"},
		{Cond{"Env", "nin", []any{"prod"}}, "s1,s3"},
		{Cond{"Tags", "in", []any{"data", "nope"}}, "s1"},  // CA-2: list contains any
		{Cond{"Tags", "nin", []any{"infra"}}, "s2"},        // CA-4: missing field matches nin
		{Cond{"Tags", "in", "infra"}, "s1,s3"},             // D-4: scalar = one-item list
		{Cond{"Port", "in", []any{"0443", 80.0}}, "s2,s3"}, // CA-3: numeric equality
		{Cond{"Port", "in", []string{"9000"}}, "s1"},
		{Cond{"Due", "nin", []any{"2026-03-01"}}, "s2,s3"},
		{Cond{"Env", "in", []any{"prod", "prod"}}, "s2"}, // repeated value
	}
	for _, c := range cases {
		if got := run(t, s, recs, c.c); got != c.want {
			t.Errorf("%+v: got %q want %q", c.c, got, c.want)
		}
	}
	if got := run(t, s, recs, Cond{"Port", "lt", "1000"}, Cond{"Tags", "eq", "infra"}); got != "s3" {
		t.Errorf("AND: got %q", got)
	}
}

func TestCompileErrors(t *testing.T) {
	s, _ := setup(t)
	cases := map[string]Cond{
		`unknown field "Nope"`:      {"Nope", "eq", "x"},
		`unknown operator "like"`:   {"Env", "like", "x"},
		`"stage" is not allowed`:    {"Env", "eq", "stage"},
		`needs a value`:             {"Env", "eq", nil},
		`"abc" is not a number`:     {"Port", "gt", "abc"},
		`is a date; use YYYY-MM-DD`: {"Due", "lt", "tomorrow"},
		`"xpto" is not allowed for Env; allowed: dev, prod, interação`: {"Env", "in", []any{"prod", "xpto"}}, // CA-5
		`needs at least one value`:                                     {"Env", "nin", []any{}},              // CA-6
		`operator eq on Text takes one value; use in/nin`:              {"Text", "eq", []any{"c"}},
		`value "" is not allowed for Env`:                              {"Env", "ne", ""},
		`value "" is not allowed for Env; allowed`:                     {"Env", "in", []any{""}},
		`values must be text, numbers or booleans`:                     {"Env", "in", []any{[]any{"a"}}},
		`"x" is not a number`:                                          {"Port", "gte", "x"},
		`2026-12-31T23:59:00-03:00`:                                    {"Due", "lte", "tomorrow"},
		`unknown field "@criado"`:                                      {"@criado", "eq", "x"},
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
		"Status = pending":          {"Status", "eq", "pending"},
		"Port > 1000":               {"Port", "gt", "1000"},
		"Tags has infra":            {"Tags", "has", "infra"},
		"Text ~ 'redis cache'":      {"Text", "contains", "redis cache"},
		"Text word CI":              {"Text", "word", "CI"},
		"Due missing":               {"Due", "missing", nil},
		"Title = Write the spec":    {"Title", "eq", "Write the spec"},
		"Port >= 10":                {"Port", "gte", "10"},
		"Port <= 10":                {"Port", "lte", "10"},
		"Port lte 10":               {"Port", "lte", "10"},
		"Area in visual, camera":    {"Area", "in", []any{"visual", "camera"}},
		"Status nin descartada":     {"Status", "nin", []any{"descartada"}},
		`Obs in "a\,b",c`:           {"Obs", "in", []any{"a,b", "c"}},          // CA-9
		"Text = a,b":                {"Text", "eq", "a,b"},                     // only in/nin split
		`Area in "visual","camera"`: {"Area", "in", []any{"visual", "camera"}}, // quotes per item
	}
	for in, want := range cases {
		got, err := ParseCLI(in)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %+v, %v", in, got, err)
		}
	}
	for _, bad := range []string{"Status", "Status like x", "Status =", "Area in", "Area in ,"} {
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
	Sort(s, recs, ParseSort("-@created"))
	if got := ids(recs); got != "s2,s1,s3" {
		t.Fatalf("provenance sort: %s", got)
	}
}
