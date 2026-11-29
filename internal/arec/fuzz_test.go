package arec

import (
	"strings"
	"testing"
)

// FuzzRoundTrip: whatever parses is written back byte for byte, and marking
// every record dirty yields a file that parses to the same fields.
func FuzzRoundTrip(f *testing.F) {
	for _, s := range []string{
		"%agentrec 1\n\na: 1\nb:\n  - x\n",
		"%agentrec 1\r\n%field a line\r\n  doc: d\r\n\r\na: |\r\n  x\r\n\r\n  y\r\n",
		"# c\n%agentrec 1\n\na: 1\n@created: 2026-01-01T00:00:00Z a\n\n\nb:  x \n",
		"%agentrec 1\n%field s enum\n  values:\n    a: um\n    b\n\ns: a\n",
		"%agentrec 1\n# c\n%type T\n  doc: |\n    a\n\n    b\n%field a line\n  auto:\n",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		d, err := Parse([]byte(s))
		if err != nil {
			return
		}
		if string(d.Bytes()) != s {
			t.Fatalf("not lossless:\n%q\n%q", s, d.Bytes())
		}
		if len(d.Issues) > 0 || strings.Contains(s, "\r") {
			return // canonical comparison only for clean LF files
		}
		before := fields(d)
		hdrBefore := headerString(d)
		for _, b := range d.Records() {
			b.Dirty = true
		}
		for _, r := range d.Directives() {
			d.SetDirective(r, d.Directive(r))
		}
		d2, err := Parse(d.Bytes())
		if err != nil {
			t.Fatalf("canonical output does not parse: %v\n%q", err, d.Bytes())
		}
		if len(d2.Issues) > 0 {
			t.Fatalf("canonical output has issues: %v\n%q", d2.Issues, d.Bytes())
		}
		if h := headerString(d2); h != hdrBefore {
			t.Fatalf("canonical changed the header:\n%s\n%s\n%q", hdrBefore, h, d.Bytes())
		}
		if after := fields(d2); after != before {
			t.Fatalf("canonical changed the fields:\n%s\n%s\n%q", before, after, d.Bytes())
		}
	})
}

func fields(d *Document) string {
	var sb strings.Builder
	for _, r := range d.Records() {
		for _, f := range r.Fields() {
			sb.WriteString(f.Name + "=" + strings.Join(f.Values(), "\x00") + "\x01")
		}
		for _, m := range r.Meta {
			sb.WriteString("@" + m.Name + "=" + m.At + " " + m.By + "\x01")
		}
		sb.WriteString("\x02")
	}
	return sb.String()
}

// FuzzValue: any value accepted by CheckValue, and any item accepted by
// CheckItem, reads back identically from the canonical form.
func FuzzValue(f *testing.F) {
	for _, s := range []string{"x", "", " a", "a ", "|", "a\n\nb", "\n a", "- x", "#x", "a:b", "\tx"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, v string) {
		if CheckValue(v) != nil {
			return
		}
		item := v
		if CheckItem(v) != nil {
			item = "x"
		}
		d := New()
		d.InsertAfter(nil, NewRecord([]Field{{Name: "a", Value: v}, {Name: "l", List: true, Items: []string{item, "z"}}}))
		back, err := Parse(d.Bytes())
		if err != nil || len(back.Issues) > 0 {
			t.Fatalf("%v %v\n%q", err, back.Issues, d.Bytes())
		}
		r := back.Records()
		if len(r) != 1 {
			t.Fatalf("records %d\n%q", len(r), d.Bytes())
		}
		if got, _ := r[0].Get("a"); got != v {
			t.Fatalf("value %q read back as %q\n%q", v, got, d.Bytes())
		}
		if got := r[0].GetAll("l"); len(got) != 2 || got[0] != item {
			t.Fatalf("item %q read back as %q\n%q", item, got, d.Bytes())
		}
	})
}
