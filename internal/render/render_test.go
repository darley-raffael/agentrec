package render

import (
	"reflect"
	"strings"
	"testing"

	"github.com/darley-raffael/agentrec/internal/arec"
)

func TestRecviewRoundTrip(t *testing.T) {
	tricky := "a|b;c\\d\nsecond line"
	recs := []*arec.Block{
		arec.NewRecord([]arec.Field{fl("Id", "1"), fl("Text", tricky), ls("Tag", "x;y", "z")}),
		arec.NewRecord([]arec.Field{fl("Id", "2")}),
	}
	out := Recview(Table{Type: "Note", Total: 5, Records: recs})
	want := "Note[2/5]{Id|Text|Tag}\n" + `1|a\|b\;c\\d\nsecond line|x\;y;z` + "\n2||\n"
	if out != want {
		t.Fatalf("got  %q\nwant %q", out, want)
	}
	head, rows, err := DecodeRecview(out)
	if err != nil || head != "Note[2/5]{Id|Text|Tag}" {
		t.Fatal(head, err)
	}
	wantRows := [][][]string{{{"1"}, {tricky}, {"x;y", "z"}}, {{"2"}, {""}, {""}}}
	if !reflect.DeepEqual(rows, wantRows) {
		t.Fatalf("decoded %q", rows)
	}
}

func TestProjectionAndFormats(t *testing.T) {
	recs := []*arec.Block{arec.NewRecord([]arec.Field{fl("Id", "1"), fl("A", "x"), ls("T", "a", "b")})}
	tbl := Table{Type: "R", Total: 1, Records: recs, Fields: []string{"Id", "T"}}
	if got := Recview(tbl); got != "R[1]{Id|T}\n1|a;b\n" {
		t.Errorf("recview: %q", got)
	}
	if got := Rec(tbl); got != "# R: 1 of 1 records\nId: 1\nT:\n  - a\n  - b\n" {
		t.Errorf("rec: %q", got)
	}
	js := JSON(tbl)
	if !strings.Contains(js, `"T": [`) || !strings.Contains(js, `"total": 1`) || strings.Contains(js, `"A"`) {
		t.Errorf("json: %s", js)
	}
}

func fl(n, v string) arec.Field { return arec.Field{Name: n, Value: v} }

func ls(n string, items ...string) arec.Field { return arec.Field{Name: n, List: true, Items: items} }

func TestRecviewSemicolonOnlyEscapedInLists(t *testing.T) { // ajustes-do-piloto RN-3, CA-3
	recs := []*arec.Block{arec.NewRecord([]arec.Field{fl("Obs", "ruim; mas ok"), ls("Tag", "a;b", "c")})}
	isList := func(f string) bool { return f == "Tag" }
	out := Recview(Table{Type: "N", Total: 1, Records: recs, IsList: isList})
	if out != "N[1]{Obs|Tag}\nruim; mas ok|a\\;b;c\n" {
		t.Fatalf("got %q", out)
	}
	_, rows, err := DecodeRecviewWith(out, isList)
	if err != nil || !reflect.DeepEqual(rows, [][][]string{{{"ruim; mas ok"}, {"a;b", "c"}}}) {
		t.Fatalf("decoded %q %v", rows, err)
	}
}

func TestRecWithProvenance(t *testing.T) {
	r := arec.NewRecord([]arec.Field{fl("Id", "1")})
	r.SetMeta("created", "2026-11-29T10:00:00-03:00", "agent:x")
	got := Rec(Table{Type: "R", Total: 1, Records: []*arec.Block{r}})
	if got != "# R: 1 of 1 records\nId: 1\n@created: 2026-11-29T10:00:00-03:00 agent:x\n" {
		t.Fatalf("%q", got)
	}
	vals := func(r *arec.Block, f string) []string {
		if f == "@created" {
			m, _ := r.GetMeta("created")
			return []string{m.At}
		}
		return r.GetAll(f)
	}
	got = Rec(Table{Type: "R", Total: 1, Records: []*arec.Block{r}, Fields: []string{"@created"}, Values: vals})
	if got != "# R: 1 of 1 records\n@created: 2026-11-29T10:00:00-03:00\n" {
		t.Fatalf("%q", got)
	}
}
