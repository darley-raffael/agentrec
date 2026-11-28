package schema

import (
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/darley-raffael/agentrec/internal/rec"
)

func parse(t *testing.T, s string) *rec.Document {
	t.Helper()
	d, err := rec.Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestCompileDescriptors(t *testing.T) {
	d := parse(t, `%rec: Book
%key: Id
%mandatory: Title Author
%prohibit: Secret
%unique: Title
%singular: Isbn
%allowed: Title Author Year Isbn Tags
%sort: Year
%auto: Id
%doc: Library books
%size: > 0
%typedef: Year_t range 1450 MAX
%type: Year Year_t
%type: Id int
%type: Kind enum paper ebook
%confidential: Secret
%constraint: Year > 0
%agentrec_expires: Valid_until
%agentrec_bogus: X

Id: 1
Title: A
Author: B
`)
	s := Compile(d.Sets()[0])
	if s.Key != "Id" || s.Doc != "Library books" || s.Size == nil || s.Size.Op != ">" {
		t.Fatalf("basic fields wrong: %+v", s)
	}
	check := map[string][]string{"mandatory": s.Mandatory, "prohibit": s.Prohibit, "unique": s.Unique,
		"singular": s.Singular, "allowed": s.Allowed, "sort": s.Sort, "auto": s.Auto, "notEnforced": s.NotEnforced}
	want := map[string][]string{"mandatory": {"Title", "Author"}, "prohibit": {"Secret"}, "unique": {"Title"},
		"singular": {"Isbn"}, "allowed": {"Title", "Author", "Year", "Isbn", "Tags"}, "sort": {"Year"},
		"auto": {"Id"}, "notEnforced": {"%confidential", "%constraint"}}
	if !reflect.DeepEqual(check, want) {
		t.Fatalf("lists\n got %v\nwant %v", check, want)
	}
	if y := s.Types["Year"]; y == nil || y.Kind != "range" || y.Min != 1450 {
		t.Fatalf("typedef not resolved: %+v", y)
	}
	if s.Agent.Expires != "Valid_until" || s.Agent.CreatedBy != "Created_by" {
		t.Fatalf("agent fields: %+v", s.Agent)
	}
	if len(s.Issues) != 1 || !s.Issues[0].Warning || !strings.Contains(s.Issues[0].Msg, "%agentrec_bogus") {
		t.Fatalf("issues: %v", s.Issues)
	}
	if !s.Known("Kind") || !s.Known("Created_at") || s.Known("Nope") {
		t.Fatal("Known() wrong")
	}
}

func TestInference(t *testing.T) {
	d := parse(t, "Id: 1\nN: 10\nT: a\nT: b\nD: 2026-01-01\n\nId: 2\nN: 2.5\nX: y\n+ z\n")
	s := Compile(d.Sets()[0])
	got := map[string]string{}
	for _, f := range s.Fields {
		got[f.Name] = f.Inferred
	}
	want := map[string]string{"Id": "int", "N": "real", "T": "line", "D": "date", "X": "text"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	if !s.Field("T").Multi || s.Field("Id").Count != 2 || s.Field("X").Count != 1 {
		t.Fatal("stats wrong")
	}
	if !s.Open() == true && s.Records == 0 {
		t.Fatal()
	}
}

func TestTypeChecks(t *testing.T) {
	cases := []struct {
		desc, ok, bad string
		warn          bool
	}{
		{"int", "0x1F", "1.5", false},
		{"real", "-2.5e3", "abc", false},
		{"range 1 5", "3", "6", false},
		{"bool", "yes", "maybe", false},
		{"enum a b (c) d", "d", "c", false},
		{"line", "x", "a\nb", false},
		{"size 3", "abc", "abcd", false},
		{"regexp /^[a-z]+$/", "abc", "ABC", false},
		{"email", "a@b.org", "a@b", false},
		{"uuid", "123e4567-e89b-12d3-a456-426614174000", "123", false},
		{"field", "Name_1", "1x", false},
		{"date", "2026-12-31T10:00:00-03:00", "next tuesday", true},
	}
	for _, c := range cases {
		ty, err := parseType(c.desc, nil)
		if err != nil {
			t.Fatalf("%s: %v", c.desc, err)
		}
		if msg, _ := ty.Check(c.ok); msg != "" {
			t.Errorf("%s: %q should be valid: %s", c.desc, c.ok, msg)
		}
		msg, warn := ty.Check(c.bad)
		if msg == "" || warn != c.warn {
			t.Errorf("%s: %q should fail (warn=%v), got %q warn=%v", c.desc, c.bad, c.warn, msg, warn)
		}
	}
	if ty, _ := parseType(`regexp /(a)\1/`, nil); ty.Re != nil {
		t.Error("backreference should be unsupported by RE2")
	} else if _, warn := ty.Check("aa"); !warn {
		t.Error("unsupported regexp must be a warning")
	}
	for _, bad := range []string{"", "range", "enum", "size x", "regexp", "rec", "nope"} {
		if _, err := parseType(bad, nil); err == nil {
			t.Errorf("%q should not compile", bad)
		}
	}
}

func TestValidateInvalidFile(t *testing.T) {
	data, _ := os.ReadFile("../../testdata/invalid/many.rec")
	d, err := rec.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	res := Validate(d)
	var got []string
	for _, i := range res.Issues {
		got = append(got, i.String())
	}
	sort.Strings(got)
	want := []string{
		`line 1: Task: type has 4 records; %size requires <= 3`,
		`line 29: Task t1: field Owner: Person "zeca" does not exist`,
		`line 30: Task t1: field Code: value "ABC" is already used by another record`,
		`line 24: Task t1: field Id: duplicate key "t1"`,
		`line 31: Task t1: field Mail: "not-an-email" is not an email address`,
		`line 28: Task t1: field Points: 20 is out of range 0..13`,
		`line 27: Task t1: field Status: "doing" is not allowed; allowed: pending, done`,
		`line 25: Task t1: field Title: field must appear at most once in a record`,
		`line 34: Task t3: field Title: mandatory field is missing`,
		`line 36: Task t3: field Until: expiration "2026-12-31" must be a date and time with time zone, e.g. 2026-12-31T23:59:00-03:00`,
		`line 41: Task t4: field Code: "abc" does not match /^[A-Z]{3}$/`,
		`warning: line 32: Task t1: field Due: date "Tue, 27 Nov 2026" not checked: agentrec understands ISO 8601 (e.g. 2026-12-31 or 2026-12-31T23:59:00-03:00)`,
	}
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("issues\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestSupersedes(t *testing.T) {
	d := parse(t, "%rec: F\n%key: Id\n\nId: a\nSupersedes: b\n\nId: b\nSupersedes: a\n\nId: c\nSupersedes: zz\n")
	res := Validate(d)
	var msgs []string
	for _, i := range res.Errors() {
		msgs = append(msgs, i.Msg)
	}
	joined := strings.Join(msgs, "|")
	if !strings.Contains(joined, "cycle") || !strings.Contains(joined, `"zz" does not exist`) {
		t.Fatalf("got %v", msgs)
	}
}

func TestHandEditedValidPasses(t *testing.T) {
	data, _ := os.ReadFile("../../testdata/rec/basic.rec")
	d, _ := rec.Parse(data)
	if errs := Validate(d).Errors(); len(errs) != 0 {
		t.Fatalf("unexpected: %v", errs)
	}
}

func TestKeyNorm(t *testing.T) { // RN-13, CA-13
	d, err := rec.Parse([]byte("%rec: N\n%key: Id\n%type: Id int\n\nId: 01\n\nId: 1\n\n%rec: R\n%type: N rec N\n\nN: 1.0\n\nN: 001\n\n%rec: T\n%key: Id\n\nId: 01\n\nId: 1\n"))
	if err != nil {
		t.Fatal(err)
	}
	var errs []string
	for _, i := range Validate(d).Errors() {
		errs = append(errs, i.String())
	}
	got := strings.Join(errs, "\n")
	if strings.Count(got, "duplicate key") != 1 || !strings.Contains(got, `N 1: field Id: duplicate key "1"`) {
		t.Fatalf("numeric keys 01 and 1 must collide only in N (text keys in T do not):\n%s", got)
	}
	if strings.Contains(got, "does not exist") {
		t.Fatalf("references 1.0 and 001 must resolve to the numeric key 1:\n%s", got)
	}
}
