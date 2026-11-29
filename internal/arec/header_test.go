package arec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const hdr = "\ufeff# topo\r\n%agentrec 1\r\n%type T\r\n  doc: |\r\n    linha 1\r\n\r\n    linha 2\r\n# entre\r\n%key a\r\n%sort   a\r\n\r\n%field a line\r\n  doc: da\r\n# fim\r\n%field b enum\r\n  values:\r\n    x: um\r\n    y\r\n\r\na: 1\r\n"

// esquema-por-comando RN-5, D-2: files are written back unchanged, and every
// header written in canonical form reads back to the same directives.
func TestHeaderRoundTrip(t *testing.T) {
	files, _ := filepath.Glob("../../testdata/*/*.arec")
	more, _ := filepath.Glob("../../testdata/*.arec")
	for _, f := range append(files, more...) {
		data, _ := os.ReadFile(f)
		d, err := Parse(data)
		if err != nil {
			continue
		}
		if string(d.Bytes()) != string(data) {
			t.Errorf("%s: not lossless", f)
		}
	}
	d := parse(t, hdr)
	if string(d.Bytes()) != hdr {
		t.Fatalf("not lossless:\n%q", d.Bytes())
	}
	before := headerString(d)
	for _, r := range d.Directives() {
		d.SetDirective(r, d.Directive(r))
	}
	out := string(d.Bytes())
	for _, keep := range []string{"\ufeff# topo\r\n", "# entre\r\n", "# fim\r\n", "\r\n\r\na: 1\r\n"} {
		if !strings.Contains(out, keep) {
			t.Errorf("lost %q:\n%q", keep, out)
		}
	}
	if !strings.Contains(out, "%sort a\r\n") || !strings.Contains(out, "  doc: |\r\n    linha 1\r\n\r\n    linha 2\r\n") {
		t.Errorf("canonical:\n%q", out)
	}
	d2 := parse(t, out)
	if len(d2.Issues) > 0 || headerString(d2) != before {
		t.Fatalf("%v\n%s\n%s", d2.Issues, before, headerString(d2))
	}
}

func headerString(d *Document) string {
	var sb strings.Builder
	var walk func(n Node, depth int)
	walk = func(n Node, depth int) {
		sb.WriteString(strings.Repeat(" ", depth) + n.Name + "=" + n.Value + "\n")
		for _, c := range n.Children {
			walk(c, depth+1)
		}
	}
	for _, n := range d.Header() {
		walk(n, 0)
	}
	return sb.String()
}

func TestEditDirectives(t *testing.T) { // esquema-por-comando RN-5 (CA-4 in arec)
	src := "%agentrec 1\n# c1\n%key a\n%sort a b\n\n%field a line\n  doc: x\n# c2\n%field b  line   required\n\na: 1\nb: 2\n"
	d := parse(t, src)
	rs := d.Directives()
	// change %field a: only its lines change
	n := d.Directive(rs[3])
	n.Children[0].Value = "várias\nlinhas"
	d.SetDirective(rs[3], n)
	want := strings.Replace(src, "  doc: x\n", "  doc: |\n    várias\n    linhas\n", 1)
	if got := string(d.Bytes()); got != want {
		t.Fatalf("set:\n%q\n%q", got, want)
	}
	// the clone is independent
	c := d.Clone()
	cr := c.Directives()
	c.RemoveDirective(cr[2]) // %sort
	if string(d.Bytes()) != want {
		t.Fatal("clone shares the header")
	}
	if got := string(c.Bytes()); got != strings.Replace(want, "%sort a b\n", "", 1) {
		t.Fatalf("remove:\n%q", got)
	}
	// insert after %field a, and at the end
	rs = d.Directives()
	d.InsertDirective(&rs[3], Node{Name: "%field", Value: "c int"})
	d.InsertDirective(nil, Node{Name: "%field", Value: "z bool", Children: []Node{{Name: "auto"}}})
	got := string(d.Bytes())
	if !strings.Contains(got, "    linhas\n%field c int\n# c2\n%field b  line   required\n%field z bool\n  auto:\n\na: 1\n") {
		t.Fatalf("insert:\n%s", got)
	}
	if d2 := parse(t, got); len(d2.Issues) > 0 {
		t.Fatal(d2.Issues)
	}
	// removing every directive of a block removes the block and a blank line
	d = parse(t, "%agentrec 1\n\n%sort a\n\na: 1\n")
	d.RemoveDirective(d.Directives()[1])
	if got := string(d.Bytes()); got != "%agentrec 1\n\na: 1\n" {
		t.Fatalf("%q", got)
	}
	// a file without final newline
	d = parse(t, "%agentrec 1")
	d.InsertDirective(nil, Node{Name: "%key", Value: "a"})
	if got := string(d.Bytes()); got != "%agentrec 1\n%key a\n" {
		t.Fatalf("%q", got)
	}
	// a new header block
	d = parse(t, "%agentrec 1\n%key a\n\na: 1\n")
	nb := d.InsertHeaderBlock(d.Blocks[0])
	d.InsertDirective(&DirRef{Block: nb, Index: -1}, Node{Name: "%field", Value: "a line"})
	if got := string(d.Bytes()); got != "%agentrec 1\n%key a\n\n%field a line\n\na: 1\n" {
		t.Fatalf("%q", got)
	}
}
