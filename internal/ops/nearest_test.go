package ops

import (
	"testing"

	"github.com/darley-raffael/agentrec/internal/query"
)

const ages = `%agentrec 1
%type Leitura
%key Id

%field Id line
%field Video line
%field Idade decimal
%field Data date

Id: C7@3h
Video: C7
Idade: 3
Data: 2026-11-20

Id: C7@23h
Video: C7
Idade: 23
Data: 2026-11-21

Id: C7@48h
Video: C7
Idade: 48

Id: C8@20h
Video: C8
Idade: 20

Id: C8@28h
Video: C8
Idade: 28

Id: C8@x
Video: C8

Id: E1@30h
Video: E1
Idade: 30
`

func TestNearest(t *testing.T) { // ajustes-do-piloto RN-5 to RN-7
	d := doc(t, ages)
	q := func(req Request) string {
		t.Helper()
		out, err := Query(d, req, env())
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	// CA-4, CA-5: one per video; C8 tie (20 and 28) keeps the first; C8@x has no Idade
	if got := q(Request{Nearest: "Idade=24", Per: []string{"Video"}, Fields: []string{"Id"}}); got != "Leitura[3]{Id}\nC7@23h\nC8@20h\nE1@30h\n" {
		t.Fatalf("per video: %q", got)
	}
	// without per: a single record; where applies first; sort/limit after
	if got := q(Request{Nearest: "Idade=40", Fields: []string{"Id"}}); got != "Leitura[1]{Id}\nC7@48h\n" {
		t.Fatalf("single: %q", got)
	}
	if got := q(Request{Where: []query.Cond{w("Video", "ne", "C7")}, Nearest: "Idade=24", Per: []string{"Video"}, Fields: []string{"Id"}, Sort: "-Idade", Limit: 1}); got != "Leitura[1/2]{Id}\nE1@30h\n" {
		t.Fatalf("where/sort/limit: %q", got)
	}
	// dates
	if got := q(Request{Nearest: "Data=2026-11-22", Fields: []string{"Id"}}); got != "Leitura[1]{Id}\nC7@23h\n" {
		t.Fatalf("date: %q", got)
	}
	// CA-6: errors
	for want, req := range map[string]Request{
		"nearest needs a numeric or date field; Video is": {Nearest: "Video=C7"},
		"per needs nearest":           {Per: []string{"Video"}},
		"nearest needs FIELD=VALUE":   {Nearest: "Idade"},
		`"x" is not a number`:         {Nearest: "Idade=x"},
		`unknown field "Nope" in per`: {Nearest: "Idade=1", Per: []string{"Nope"}},
	} {
		_, err := Query(d, req, env())
		mustErr(t, err, want)
	}
}

func TestNearestReviewFixes(t *testing.T) {
	// result in file order (not group order); a list in per; the same record winning two groups appears once
	d := doc(t, "%agentrec 1\n%type L\n%key Id\n\n%field Id line\n%field I int\n%field V list line\n\nId: 1\nV: b\nI: 1\n\nId: 2\nV: a\nI: 1\n\nId: 3\nV:\n  - b\n  - c\nI: 5\n\nId: 4\nI: 9\n")
	if out, _ := Query(d, Request{Nearest: "I=5", Per: []string{"V"}, Fields: []string{"Id"}}, env()); out != "L[3]{Id}\n2\n3\n4\n" {
		t.Fatalf("file order / list per / empty group: %q", out)
	}
	// dates far apart do not tie
	d = doc(t, "%agentrec 1\n%type D\n\n%field D date\n\nD: 1500-01-01\n\nD: 1700-01-01\n")
	if out, _ := Query(d, Request{Nearest: "D=2026-01-01"}, env()); out != "D[1]{D}\n1700-01-01\n" {
		t.Fatalf("distant dates: %q", out)
	}
	// with a declared type, an unreadable value is left out
	d = doc(t, "%agentrec 1\n%type L\n\n%field I int\n\nI: abc\n\nI: 20\n")
	if out, _ := Query(d, Request{Nearest: "I=0"}, env()); out != "L[1]{I}\n20\n" {
		t.Fatalf("unreadable: %q", out)
	}
}
