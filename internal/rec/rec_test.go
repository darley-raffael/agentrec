package rec

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func mustParse(t *testing.T, s string) *Document {
	t.Helper()
	d, err := Parse([]byte(s))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return d
}

func TestParseConstructs(t *testing.T) {
	d := mustParse(t, "%rec: T\n%key: Id\n\nId: 1\n# c\nA: x\n+ y\n+\n+   z\nB: one \\\ntwo\nC:\nD:    lead\n")
	sets := d.Sets()
	if len(sets) != 1 || sets[0].Name != "T" || len(sets[0].Records) != 1 {
		t.Fatalf("sets = %+v", sets)
	}
	r := sets[0].Records[0]
	want := []Field{{"Id", "1"}, {"A", "x\ny\n\n  z"}, {"B", "one two"}, {"C", ""}, {"D", "   lead"}}
	if got := r.Fields(); !reflect.DeepEqual(got, want) {
		t.Fatalf("fields\n got %q\nwant %q", got, want)
	}
	if !r.Entries[1].IsComment || r.Entries[1].Comment != "# c" {
		t.Fatalf("comment entry not kept: %+v", r.Entries[1])
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"no colon":           "A: 1\nsem dois pontos\n",
		"bad name":           "1A: x\n",
		"plus first":         "+ x\n",
		"descriptor w/o rec": "%key: Id\n",
		"mixed":              "%rec: T\nA: 1\n",
	}
	for name, in := range cases {
		if _, err := Parse([]byte(in)); err == nil {
			t.Errorf("%s: expected error", name)
		} else if _, ok := err.(*SyntaxError); !ok {
			t.Errorf("%s: want *SyntaxError, got %T", name, err)
		}
	}
}

func TestSyntaxErrorLine(t *testing.T) {
	_, err := Parse([]byte("A: 1\n\nB: 2\nruim\n"))
	if se, ok := err.(*SyntaxError); !ok || se.Line != 4 {
		t.Fatalf("want error on line 4, got %v", err)
	}
}

func TestRoundTripFixtures(t *testing.T) {
	files, _ := filepath.Glob("../../testdata/rec/*.rec")
	if len(files) == 0 {
		t.Fatal("no fixtures")
	}
	for _, f := range files {
		data, _ := os.ReadFile(f)
		d, err := Parse(data)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if got := d.Bytes(); string(got) != string(data) {
			t.Errorf("%s: round trip differs\n got %q\nwant %q", f, got, data)
		}
	}
}

func TestLineEndingDetected(t *testing.T) {
	d := mustParse(t, "A: 1\r\nB: 2\r\n")
	if d.LE != "\r\n" {
		t.Fatalf("LE = %q", d.LE)
	}
	d.Sets()[0].Records[0].Set("C", []string{"3"}, nil)
	if got := string(d.Bytes()); got != "A: 1\r\nB: 2\r\nC: 3\r\n" {
		t.Fatalf("got %q", got)
	}
}

func TestCanonicalOnlyDirty(t *testing.T) {
	in := "%rec: T\n\nId: 1\nA:   espaços\n\nId: 2\nA: x\n+ y\n"
	d := mustParse(t, in)
	r2 := d.Sets()[0].Records[1]
	r2.Set("A", []string{"x\n\ny"}, nil)
	want := "%rec: T\n\nId: 1\nA:   espaços\n\nId: 2\nA: x\n+\n+ y\n"
	if got := string(d.Bytes()); got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestSetAppendOrdering(t *testing.T) {
	d := mustParse(t, "Id: 1\nA: a\nCreated_by: x\n")
	r := d.Sets()[0].Records[0]
	tail := map[string]bool{"Created_by": true, "Updated_by": true}
	r.Set("B", []string{"b"}, tail)
	r.Append("T", []string{"t1"}, tail)
	r.Append("T", []string{"t2"}, tail)
	r.Set("Updated_by", []string{"y"}, tail)
	r.Set("A", []string{"a2"}, tail)
	want := []Field{{"Id", "1"}, {"A", "a2"}, {"B", "b"}, {"T", "t1"}, {"T", "t2"}, {"Created_by", "x"}, {"Updated_by", "y"}}
	if got := r.Fields(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	r.Set("T", nil, tail)
	if _, ok := r.Get("T"); ok {
		t.Fatal("T should be removed")
	}
}

func TestInsertAndRemove(t *testing.T) {
	in := "%rec: A\n\nId: 1\n\nId: 2\n\n%rec: B\n\nX: 1\n"
	d := mustParse(t, in)
	a := d.Sets()[0]
	d.InsertAfter(a.Records[len(a.Records)-1], NewRecord([]Field{{"Id", "3"}}))
	want := "%rec: A\n\nId: 1\n\nId: 2\n\nId: 3\n\n%rec: B\n\nX: 1\n"
	if got := string(d.Bytes()); got != want {
		t.Fatalf("insert: got %q", got)
	}
	d.Remove(d.Sets()[0].Records[0])
	want = "%rec: A\n\nId: 2\n\nId: 3\n\n%rec: B\n\nX: 1\n"
	if got := string(d.Bytes()); got != want {
		t.Fatalf("remove: got %q", got)
	}
}

func TestInsertNoFinalNewline(t *testing.T) {
	d := mustParse(t, "Id: 1")
	d.InsertAfter(d.Sets()[0].Records[0], NewRecord([]Field{{"Id", "2"}}))
	if got := string(d.Bytes()); got != "Id: 1\n\nId: 2\n" {
		t.Fatalf("got %q", got)
	}
}

func TestNewFileDescriptor(t *testing.T) {
	d := mustParse(t, "")
	desc := d.AppendDescriptor("Fact")
	d.InsertAfter(desc, NewRecord([]Field{{"Id", "f1"}, {"Text", "a\nb"}}))
	if got := string(d.Bytes()); got != "%rec: Fact\n\nId: f1\nText: a\n+ b\n" {
		t.Fatalf("got %q", got)
	}
}

func TestCheckValue(t *testing.T) {
	for _, bad := range []string{"a\\", "x\ny\\", "a\rb"} {
		if CheckValue(bad) == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
	for _, ok := range []string{"", "a", " lead", "a\n  b", "a|b;c\\d"} {
		if err := CheckValue(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
}

func TestCanonicalRoundTripValues(t *testing.T) {
	vals := []string{"", "x", "  spaced", "\ttab", "a\nb", "a\n\nb", "a\n  b", "a\n#not comment", "a\n+plus"}
	for _, v := range vals {
		b := NewRecord([]Field{{"F", v}})
		d, err := Parse([]byte(b.Canonical("\n")))
		if err != nil {
			t.Fatalf("%q: %v", v, err)
		}
		got, _ := d.Sets()[0].Records[0].Get("F")
		if got != v {
			t.Errorf("value %q came back as %q", v, got)
		}
	}
}
