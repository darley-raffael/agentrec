// Package upgrade replaces the running agentrec with a release from GitHub
// (import-e-upgrade RN-7 to RN-10).
package upgrade

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Package variables, replaced in tests.
var (
	APIURL      = "https://api.github.com/repos/darley-raffael/agentrec/releases/latest"
	DownloadURL = "https://github.com/darley-raffael/agentrec/releases/download"
	Executable  = os.Executable
	Client      = &http.Client{Timeout: 5 * time.Minute}
	GOOS        = runtime.GOOS
	GOARCH      = runtime.GOARCH
	// moveAside: the running executable must be renamed before it is replaced
	// (Windows does not allow overwriting a running .exe)
	moveAside = runtime.GOOS == "windows"
)

// Options configure an upgrade.
type Options struct {
	Current string // version in use ("dev" for a development build)
	Version string // version to install; "" = latest
	Check   bool   // only report
	Force   bool   // replace a dev build, or reinstall the same version
	Out     io.Writer
}

// Run checks for a release and replaces the executable.
func Run(o Options) error {
	exe, err := Executable()
	if err != nil {
		return fmt.Errorf("cannot find the agentrec executable: %v", err)
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	removeAside(exe)

	target := strings.TrimPrefix(strings.TrimSpace(o.Version), "v")
	if target == "" {
		if target, err = latest(o.Current); err != nil {
			return err
		}
	}
	tv, ok := parse(target)
	if !ok {
		return fmt.Errorf("invalid version %q; use MAJOR.MINOR.PATCH, e.g. 0.3.0", target)
	}
	cv, devBuild := parse(o.Current)
	devBuild = !devBuild
	if o.Check && o.Version != "" { // a specific version: only report what would happen
		switch c := compare(tv, cv); {
		case devBuild:
			fmt.Fprintf(o.Out, "agentrec %s would replace this development build (%s); run 'agentrec upgrade --version %s --force'\n", target, o.Current, target)
		case c > 0:
			fmt.Fprintf(o.Out, "agentrec %s is newer than %s; run 'agentrec upgrade --version %s'\n", target, o.Current, target)
		case c < 0:
			fmt.Fprintf(o.Out, "agentrec %s is older than %s (a downgrade); run 'agentrec upgrade --version %s'\n", target, o.Current, target)
		default:
			fmt.Fprintf(o.Out, "agentrec %s is the version in use\n", target)
		}
		return nil
	}
	switch {
	case o.Check && devBuild:
		fmt.Fprintf(o.Out, "agentrec %s is the latest release (this is a development build, %s)\n", target, o.Current)
		return nil
	case o.Check && compare(tv, cv) > 0:
		fmt.Fprintf(o.Out, "agentrec %s is available (installed %s); run 'agentrec upgrade'\n", target, o.Current)
		return nil
	case o.Check:
		fmt.Fprintf(o.Out, "agentrec %s is up to date\n", o.Current)
		return nil
	case devBuild && !o.Force:
		return fmt.Errorf("this is a development build (%s); run 'agentrec upgrade --force' to replace it with %s", o.Current, target)
	case !devBuild && !o.Force && o.Version == "" && compare(tv, cv) <= 0:
		fmt.Fprintf(o.Out, "agentrec %s is up to date\n", o.Current)
		return nil
	case !devBuild && !o.Force && compare(tv, cv) == 0:
		fmt.Fprintf(o.Out, "agentrec %s is already installed (use --force to reinstall)\n", o.Current)
		return nil
	}

	bin, err := download(target)
	if err != nil {
		return err
	}
	if err := replace(exe, bin); err != nil {
		return err
	}
	fmt.Fprintf(o.Out, "agentrec updated from %s to %s (%s)\n", o.Current, target, exe)
	fmt.Fprintln(o.Out, "MCP servers already running ('agentrec mcp') keep the old version until their client is restarted")
	return nil
}

func get(url, current string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "agentrec/"+current)
	resp, err := Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cannot reach GitHub: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func latest(current string) (string, error) {
	body, err := get(APIURL, current)
	if err != nil {
		return "", err
	}
	var rel struct {
		Tag string `json:"tag_name"`
	}
	if err := json.Unmarshal(body, &rel); err != nil || rel.Tag == "" {
		return "", fmt.Errorf("cannot read the latest release from GitHub")
	}
	return strings.TrimPrefix(rel.Tag, "v"), nil
}

// download fetches the archive for this system, checks it against
// checksums.txt and returns the agentrec binary inside it.
func download(version string) ([]byte, error) {
	ext, name := "tar.gz", "agentrec"
	if GOOS == "windows" {
		ext, name = "zip", "agentrec.exe"
	}
	archive := fmt.Sprintf("agentrec_%s_%s_%s.%s", version, GOOS, GOARCH, ext)
	base := fmt.Sprintf("%s/v%s", DownloadURL, version)
	data, err := get(base+"/"+archive, version)
	if err != nil {
		return nil, fmt.Errorf("download of %s failed (is there a release %s for %s/%s?): %v", archive, version, GOOS, GOARCH, err)
	}
	sums, err := get(base+"/checksums.txt", version)
	if err != nil {
		return nil, fmt.Errorf("download of checksums.txt failed: %v", err)
	}
	want := ""
	for _, line := range strings.Split(string(sums), "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[1] == archive {
			want = strings.ToLower(f[0])
		}
	}
	got := sha256.Sum256(data)
	if want == "" || hex.EncodeToString(got[:]) != want {
		return nil, fmt.Errorf("checksum of %s does not match checksums.txt; nothing was changed", archive)
	}
	if ext == "zip" {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, err
		}
		for _, f := range zr.File {
			if filepath.Base(f.Name) == name && !f.FileInfo().IsDir() {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer rc.Close()
				return nonEmpty(io.ReadAll(rc))
			}
		}
		return nil, fmt.Errorf("%s has no %s", archive, name)
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%s has no %s", archive, name)
		}
		if err != nil {
			return nil, err
		}
		if filepath.Base(h.Name) == name && h.Typeflag == tar.TypeReg {
			return nonEmpty(io.ReadAll(tr))
		}
	}
}

func nonEmpty(b []byte, err error) ([]byte, error) {
	if err == nil && len(b) == 0 {
		return nil, fmt.Errorf("the release archive has an empty agentrec binary; nothing was changed")
	}
	return b, err
}

// removeAside removes the executables that earlier upgrades moved aside on
// Windows (NAME.old, NAME.<n>.old); the ones still running stay for later.
func removeAside(exe string) {
	_ = os.Remove(exe + ".old")
	if more, err := filepath.Glob(exe + ".*.old"); err == nil {
		for _, f := range more {
			_ = os.Remove(f)
		}
	}
}

// replace writes the new binary next to the old one and renames it over it;
// on Windows the running executable is first moved to NAME.old (or
// NAME.<n>.old while an older NAME.old is still in use).
func replace(exe string, bin []byte) error {
	tmp := exe + ".new"
	if err := os.WriteFile(tmp, bin, 0o755); err != nil {
		os.Remove(tmp)
		if errors.Is(err, fs.ErrPermission) {
			return fmt.Errorf("no permission to write in %s; run the install script again or use an account that can write there", filepath.Dir(exe))
		}
		return err
	}
	hint := "close programs using it (e.g. MCP clients running 'agentrec mcp') and try again, or run the install script"
	aside := exe + ".old"
	if moveAside {
		if _, err := os.Lstat(aside); err == nil {
			// still in use: an MCP server started before the previous upgrade
			// keeps running from it, so it cannot be removed or replaced
			aside = fmt.Sprintf("%s.%d.old", exe, time.Now().UnixNano())
		}
		if err := os.Rename(exe, aside); err != nil {
			os.Remove(tmp)
			return fmt.Errorf("cannot move the running %s aside (%v); %s", exe, err, hint)
		}
	}
	if err := os.Rename(tmp, exe); err != nil {
		if moveAside {
			_ = os.Rename(aside, exe)
		}
		os.Remove(tmp)
		return fmt.Errorf("cannot replace %s (%v); %s", exe, err, hint)
	}
	return nil
}

func parse(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.SplitN(strings.TrimPrefix(v, "v"), ".", 3)
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		// a pre-release or pseudo-version (0.2.1-0.2026...+dirty, from go build) is
		// not a release: it is treated as a development build
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func compare(a, b [3]int) int {
	for i := range a {
		switch {
		case a[i] > b[i]:
			return 1
		case a[i] < b[i]:
			return -1
		}
	}
	return 0
}
