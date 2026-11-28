package upgrade

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeReleases serves a "latest" release and its archive/checksums.
func fakeReleases(t *testing.T, latestTag string, binary []byte, badSum bool) {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{Name: "agentrec", Mode: 0o755, Size: int64(len(binary)), Typeflag: tar.TypeReg})
	_, _ = tw.Write(binary)
	_ = tw.Close()
	_ = gz.Close()
	archive := buf.Bytes()
	sum := sha256.Sum256(archive)
	hexsum := hex.EncodeToString(sum[:])
	if badSum {
		hexsum = strings.Repeat("0", 64)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/latest", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"tag_name":"%s"}`, latestTag)
	})
	mux.HandleFunc("/download/", func(w http.ResponseWriter, r *http.Request) {
		if v := strings.Split(r.URL.Path, "/")[2]; v != latestTag && v != "v0.1.0" { // releases that exist
			http.NotFound(w, r)
			return
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/checksums.txt"):
			v := strings.Split(r.URL.Path, "/")[2][1:]
			fmt.Fprintf(w, "%s  agentrec_%s_linux_amd64.tar.gz\n", hexsum, v)
		case strings.HasSuffix(r.URL.Path, "_linux_amd64.tar.gz"):
			_, _ = w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	APIURL, DownloadURL, Client = srv.URL+"/latest", srv.URL+"/download", srv.Client()
	GOOS, GOARCH = "linux", "amd64"
}

func fakeExe(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "agentrec")
	_ = os.WriteFile(p, []byte("old"), 0o755)
	Executable = func() (string, error) { return p, nil }
	return p
}

func TestUpgrade(t *testing.T) { // import-e-upgrade CA-6
	fakeReleases(t, "v0.3.0", []byte("new"), false)
	exe := fakeExe(t)
	var out bytes.Buffer
	if err := Run(Options{Current: "0.2.0", Check: true, Out: &out}); err != nil || !strings.Contains(out.String(), "agentrec 0.3.0 is available (installed 0.2.0)") {
		t.Fatalf("check: %q %v", out.String(), err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Fatal("--check must not change the executable")
	}
	out.Reset()
	if err := Run(Options{Current: "0.2.0", Out: &out}); err != nil || !strings.Contains(out.String(), "agentrec updated from 0.2.0 to 0.3.0") {
		t.Fatalf("upgrade: %q %v", out.String(), err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "new" {
		t.Fatalf("executable not replaced: %q", b)
	}
	if fi, _ := os.Stat(exe); runtime.GOOS != "windows" && fi.Mode().Perm()&0o100 == 0 { // no exec bit on Windows
		t.Fatal("new executable is not executable")
	}
	out.Reset()
	if err := Run(Options{Current: "0.3.0", Out: &out}); err != nil || !strings.Contains(out.String(), "agentrec 0.3.0 is up to date") {
		t.Fatalf("up to date: %q %v", out.String(), err)
	}
	// newer local version (e.g. 0.10.0 vs 0.3.0): numeric comparison, no downgrade
	out.Reset()
	if err := Run(Options{Current: "0.10.0", Out: &out}); err != nil || !strings.Contains(out.String(), "up to date") {
		t.Fatalf("numeric compare: %q %v", out.String(), err)
	}
	// an explicit older version is installed
	out.Reset()
	if err := Run(Options{Current: "0.3.0", Version: "v0.1.0", Out: &out}); err != nil || !strings.Contains(out.String(), "from 0.3.0 to 0.1.0") {
		t.Fatalf("explicit version: %q %v", out.String(), err)
	}
}

func TestUpgradeRefusals(t *testing.T) { // CA-7 and RN-9
	fakeReleases(t, "v0.3.0", []byte("new"), true)
	exe := fakeExe(t)
	var out bytes.Buffer
	err := Run(Options{Current: "0.2.0", Out: &out})
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("bad checksum: %v", err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Fatal("a failed upgrade changed the executable")
	}
	if _, err := os.Stat(exe + ".new"); err == nil {
		t.Fatal("temporary file left behind")
	}
	for _, cur := range []string{"dev", "0.2.1-0.20261128181915-3f613d08db6a+dirty"} {
		if err := Run(Options{Current: cur, Out: &out}); err == nil || !strings.Contains(err.Error(), "development build") {
			t.Fatalf("%s without --force: %v", cur, err)
		}
	}
	if err := Run(Options{Current: "0.2.0", Version: "9.9.9", Out: &out}); err == nil || !strings.Contains(err.Error(), "download of agentrec_9.9.9_linux_amd64.tar.gz failed") {
		t.Fatalf("missing release: %v", err)
	}
	if err := Run(Options{Current: "0.2.0", Version: "abc", Out: &out}); err == nil || !strings.Contains(err.Error(), "invalid version") {
		t.Fatalf("invalid version: %v", err)
	}
}

func TestUpgradeReviewFixes(t *testing.T) {
	fakeReleases(t, "v0.3.0", []byte("new"), false)
	exe := fakeExe(t)
	var out bytes.Buffer
	// --check with --version reports about that version
	if err := Run(Options{Current: "0.3.0", Version: "0.1.0", Check: true, Out: &out}); err != nil || !strings.Contains(out.String(), "older than 0.3.0 (a downgrade)") {
		t.Fatalf("check version: %q %v", out.String(), err)
	}
	// the Windows path: the running executable is moved aside, and the .old is removed next time
	moveAside = true
	defer func() { moveAside = false }()
	out.Reset()
	if err := Run(Options{Current: "0.2.0", Out: &out}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "new" {
		t.Fatalf("not replaced: %q", b)
	}
	if b, _ := os.ReadFile(exe + ".old"); string(b) != "old" {
		t.Fatalf(".old: %q", b)
	}
	_ = Run(Options{Current: "0.3.0", Out: &out})
	if _, err := os.Stat(exe + ".old"); err == nil {
		t.Fatal(".old must be removed by the next run")
	}
	// a .old still in use (an MCP server from the previous upgrade) cannot be
	// removed or replaced; a non-empty directory stands in for it (#17)
	_ = os.WriteFile(exe, []byte("old"), 0o755)
	_ = os.MkdirAll(filepath.Join(exe+".old", "busy"), 0o755)
	if err := Run(Options{Current: "0.2.0", Out: &out}); err != nil {
		t.Fatalf("second upgrade with a busy .old: %v", err)
	}
	aside, _ := filepath.Glob(exe + ".*.old")
	if b, _ := os.ReadFile(exe); string(b) != "new" || len(aside) != 1 {
		t.Fatalf("not replaced: %q, aside %v", b, aside)
	}
	_ = Run(Options{Current: "0.3.0", Out: &out})
	if aside, _ = filepath.Glob(exe + ".*.old"); len(aside) != 0 {
		t.Fatalf("NAME.<n>.old must be removed by the next run: %v", aside)
	}
	_ = os.RemoveAll(exe + ".old")
	// an empty binary in the archive is refused
	fakeReleases(t, "v0.4.0", []byte{}, false)
	if err := Run(Options{Current: "0.3.0", Out: &out}); err == nil || !strings.Contains(err.Error(), "empty agentrec binary") {
		t.Fatalf("empty binary: %v", err)
	}
}
