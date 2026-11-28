package rec

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// The GNU recutils test inputs are GPL-licensed, so they are downloaded at
// test time instead of being copied into this repository (plan D-13).
const gnuTarball = "https://ftp.gnu.org/gnu/recutils/recutils-1.9.tar.gz"

var declRe = regexp.MustCompile(`(?s)test_declare_input_file\s+(\S+)\s*\\?\s*\n'(.*?)'\n`)

// GNUCorpus returns recfile snippets from the GNU recutils test suite, keyed
// by name. It skips the test when the tarball cannot be obtained.
func GNUCorpus(t testing.TB) map[string]string {
	t.Helper()
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	cache := filepath.Join(dir, "agentrec-test", "recutils-1.9.tar.gz")
	if _, err := os.Stat(cache); err != nil {
		if os.Getenv("AGENTREC_OFFLINE") != "" {
			t.Skip("offline")
		}
		resp, err := http.Get(gnuTarball)
		if err != nil || resp.StatusCode != 200 {
			t.Skipf("cannot download GNU recutils corpus: %v", err)
		}
		defer resp.Body.Close()
		_ = os.MkdirAll(filepath.Dir(cache), 0o755)
		f, err := os.Create(cache + ".tmp")
		if err != nil {
			t.Skip(err)
		}
		if _, err := io.Copy(f, resp.Body); err != nil {
			f.Close()
			t.Skip(err)
		}
		f.Close()
		_ = os.Rename(cache+".tmp", cache)
	}
	f, err := os.Open(cache)
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Skip(err)
	}
	tr := tar.NewReader(gz)
	out := map[string]string{}
	for {
		h, err := tr.Next()
		if err != nil {
			break
		}
		name := h.Name
		switch {
		case strings.Contains(name, "/torture/utils/") && strings.HasSuffix(name, ".sh"):
			data, _ := io.ReadAll(tr)
			for _, m := range declRe.FindAllStringSubmatch(string(data), -1) {
				out[filepath.Base(name)+":"+m[1]] = m[2]
			}
		case strings.HasSuffix(name, ".rec"):
			data, _ := io.ReadAll(tr)
			out[filepath.Base(name)] = string(data)
		}
	}
	return out
}

func recfixAccepts(t *testing.T, recfix, content string) bool {
	t.Helper()
	p := filepath.Join(t.TempDir(), "x.rec")
	_ = os.WriteFile(p, []byte(content), 0o644)
	return exec.Command(recfix, p).Run() == nil
}

// TestGNUCompat (CA-1): every input that GNU recfix accepts must parse,
// round-trip byte for byte, and still be accepted by recfix (with the same
// fields) after a full canonical rewrite.
func TestGNUCompat(t *testing.T) {
	recfix, err := exec.LookPath("recfix")
	if err != nil {
		t.Skip("recfix not installed")
	}
	corpus := GNUCorpus(t)
	if len(corpus) < 50 {
		t.Fatalf("corpus too small: %d", len(corpus))
	}
	checked := 0
	for name, content := range corpus {
		if !recfixAccepts(t, recfix, content) {
			continue
		}
		checked++
		d, err := Parse([]byte(content))
		if err != nil {
			t.Errorf("%s: recfix accepts but agentrec rejects: %v", name, err)
			continue
		}
		if got := string(d.Bytes()); got != content {
			t.Errorf("%s: round trip differs", name)
			continue
		}
		want := fieldsOf(d)
		representable := true
		for _, b := range d.Blocks {
			for _, f := range b.Fields() {
				if CheckValue(f.Value) != nil {
					representable = false
				}
			}
			if b.Kind == KindRecord || b.Kind == KindDescriptor {
				b.Dirty = true
			}
		}
		if !representable {
			continue
		}
		out := string(d.Bytes())
		if !recfixAccepts(t, recfix, out) {
			t.Errorf("%s: canonical rewrite rejected by recfix:\n%s", name, out)
			continue
		}
		d2, _ := Parse([]byte(out))
		if got := fieldsOf(d2); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: canonical rewrite changed fields", name)
		}
	}
	t.Logf("checked %d inputs accepted by recfix (of %d)", checked, len(corpus))
}

// TestGNUValueSemantics compares values read by agentrec with recsel for
// tricky whitespace and continuation cases (RN-1).
func TestGNUValueSemantics(t *testing.T) {
	recsel, err := exec.LookPath("recsel")
	if err != nil {
		t.Skip("recsel not installed")
	}
	cases := map[string]string{
		"spaces": "A:    lead\n", "tab": "A:\tx\n", "nospace": "A:x\n", "empty": "A:\n",
		"plus": "A: a\n+  b\n+\n", "backslash": "A: one \\\ntwo\n", "trailing": "A: x  \n",
	}
	for name, in := range cases {
		p := filepath.Join(t.TempDir(), "v.rec")
		_ = os.WriteFile(p, []byte(in), 0o644)
		out, err := exec.Command(recsel, "-P", "A", p).Output()
		if err != nil {
			t.Fatalf("%s: recsel: %v", name, err)
		}
		d, err := Parse([]byte(in))
		if err != nil {
			t.Fatal(err)
		}
		got, _ := d.Sets()[0].Records[0].Get("A")
		if want := strings.TrimSuffix(string(out), "\n"); got != want {
			t.Errorf("%s: agentrec %q, recsel %q", name, got, want)
		}
	}
}
