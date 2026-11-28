package render

import (
	"reflect"
	"strings"
	"testing"

	"github.com/darley-raffael/agentrec/internal/rec"
)

func TestRecviewRoundTrip(t *testing.T) {
	tricky := "a|b;c\\d\nsecond line"
	recs := []*rec.Block{
		rec.NewRecord([]rec.Field{fl("Id", "1"), fl("Text", tricky), fl("Tag", "x;y"), fl("Tag", "z")}),
		rec.NewRecord([]rec.Field{fl("Id", "2")}),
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
	recs := []*rec.Block{rec.NewRecord([]rec.Field{fl("Id", "1"), fl("A", "x"), fl("T", "a"), fl("T", "b")})}
	tbl := Table{Type: "R", Total: 1, Records: recs, Fields: []string{"Id", "T"}}
	if got := Recview(tbl); got != "R[1]{Id|T}\n1|a;b\n" {
		t.Errorf("recview: %q", got)
	}
	if got := Rec(tbl); got != "# R: 1 of 1 records\nId: 1\nT: a\nT: b\n" {
		t.Errorf("rec: %q", got)
	}
	js := JSON(tbl)
	if !strings.Contains(js, `"T": [`) || !strings.Contains(js, `"total": 1`) || strings.Contains(js, `"A"`) {
		t.Errorf("json: %s", js)
	}
}

func fl(n, v string) rec.Field { return rec.Field{Name: n, Value: v} }

func TestRecviewSemicolonOnlyEscapedInLists(t *testing.T) { // ajustes-do-piloto RN-3, CA-3
	recs := []*rec.Block{rec.NewRecord([]rec.Field{fl("Obs", "ruim; mas ok"), fl("Tag", "a;b"), fl("Tag", "c")})}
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
