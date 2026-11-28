package rec

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func fieldsOf(d *Document) [][]Field {
	var out [][]Field
	for _, b := range d.Blocks {
		if b.Kind == KindRecord || b.Kind == KindDescriptor {
			out = append(out, b.Fields())
		}
	}
	return out
}

// FuzzRoundTrip checks that (1) an untouched document is written back byte
// for byte and (2) rewriting every block in canonical form preserves all
// fields and values.
func FuzzRoundTrip(f *testing.F) {
	files, _ := filepath.Glob("../../testdata/rec/*.rec")
	for _, p := range files {
		data, _ := os.ReadFile(p)
		f.Add(data)
	}
	f.Add([]byte("A: 1\n+ x\n\n# c\nB: 2 \\\n3\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := Parse(data)
		if err != nil {
			return
		}
		if got := d.Bytes(); string(got) != string(data) {
			t.Fatalf("untouched round trip differs:\n got %q\nwant %q", got, data)
		}
		want := fieldsOf(d)
		for _, b := range d.Blocks {
			if b.Kind != KindRecord && b.Kind != KindDescriptor {
				continue
			}
			for _, fl := range b.Fields() {
				if CheckValue(fl.Value) != nil {
					return // value not representable canonically; writes reject it
				}
			}
			b.Dirty = true
		}
		d2, err := Parse(d.Bytes())
		if err != nil {
			t.Fatalf("canonical output does not parse: %v\n%q", err, d.Bytes())
		}
		if got := fieldsOf(d2); !reflect.DeepEqual(got, want) {
			t.Fatalf("canonical round trip changed fields:\n got %q\nwant %q", got, want)
		}
	})
}
