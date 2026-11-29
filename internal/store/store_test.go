package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofrs/flock"

	"github.com/darley-raffael/agentrec/internal/arec"
	"github.com/darley-raffael/agentrec/internal/ops"
)

var env = ops.Env{Actor: "test", Now: func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }}

func insert(path, id string) (string, error) {
	return Write(path, true, Options{}, func(d *arec.Document) (string, error) {
		return ops.Insert(d, ops.Request{Record: map[string]any{"Id": id}}, env)
	})
}

func code(err error) int {
	var e *ops.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return -1
}

func TestCreateAndRead(t *testing.T) {
	p := filepath.Join(t.TempDir(), "n.arec")
	if _, err := Read(p); code(err) != ops.CodeUser {
		t.Fatalf("missing file: %v", err)
	}
	if _, err := insert(p, "1"); err != nil {
		t.Fatal(err)
	}
	d, err := Read(p)
	if err != nil || len(d.Records()) != 1 {
		t.Fatal(err)
	}
}

func TestInterruptedWriteKeepsOriginal(t *testing.T) { // RN-28
	p := filepath.Join(t.TempDir(), "n.arec")
	_, _ = insert(p, "1")
	before, _ := os.ReadFile(p)
	beforeRename = func() error { return fmt.Errorf("simulated crash") }
	defer func() { beforeRename = nil }()
	if _, err := insert(p, "2"); err == nil {
		t.Fatal("expected failure")
	}
	after, _ := os.ReadFile(p)
	if string(after) != string(before) {
		t.Fatal("original changed")
	}
	entries, _ := os.ReadDir(filepath.Dir(p))
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp") {
			t.Fatalf("temp file left behind: %s", e.Name())
		}
	}
}

func TestConflict(t *testing.T) { // RN-30
	p := filepath.Join(t.TempDir(), "n.arec")
	_, _ = insert(p, "1")
	afterApply = func(path string) {
		f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
		f.WriteString("\nId: edited-by-human\n")
		f.Close()
	}
	defer func() { afterApply = nil }()
	_, err := insert(p, "2")
	if code(err) != ops.CodeConflict || !strings.Contains(err.Error(), "changed since it was read") {
		t.Fatalf("want conflict, got %v", err)
	}
	data, _ := os.ReadFile(p)
	if !strings.Contains(string(data), "edited-by-human") || strings.Contains(string(data), "Id: 2") {
		t.Fatalf("human edit must win:\n%s", data)
	}
}

func TestLockTimeout(t *testing.T) { // RN-29
	p := filepath.Join(t.TempDir(), "n.arec")
	_, _ = insert(p, "1")
	release := make(chan struct{})
	started := make(chan struct{})
	go func() {
		_, _ = Write(p, false, Options{}, func(d *arec.Document) (string, error) {
			close(started)
			<-release
			return "", nil
		})
	}()
	<-started
	_, err := Write(p, false, Options{LockTimeout: 100 * time.Millisecond}, func(*arec.Document) (string, error) { return "", nil })
	close(release)
	if code(err) != ops.CodeConflict || !strings.Contains(err.Error(), "locked") {
		t.Fatalf("want lock conflict, got %v", err)
	}
}

func TestConcurrentInserts(t *testing.T) { // CA-18 (in-process; the CLI test uses processes)
	p := filepath.Join(t.TempDir(), "n.arec")
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := insert(p, fmt.Sprint(i)); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("insert failed: %v", err)
	}
	d, err := Read(p)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(d.Records()); n != 20 {
		t.Fatalf("got %d records", n)
	}
	if rep, ok := ops.Validate(d, ops.Env{}); !ok {
		t.Fatal(rep)
	}
}

func TestCRLFPreserved(t *testing.T) { // CA-4
	p := filepath.Join(t.TempDir(), "n.arec")
	_ = os.WriteFile(p, []byte("%agentrec 1\r\n%type Note\r\n\r\nId: 1\r\n"), 0o600)
	if _, err := insert(p, "2"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(p)
	if strings.Count(string(data), "\n") != strings.Count(string(data), "\r\n") {
		t.Fatalf("mixed line endings: %q", data)
	}
	// Windows has no Unix permission bits; only check them elsewhere.
	if st, _ := os.Stat(p); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("permissions not preserved: %v", st.Mode())
	}
	q := filepath.Join(t.TempDir(), "new.arec")
	_, _ = insert(q, "1")
	data, _ = os.ReadFile(q)
	if strings.Contains(string(data), "\r") {
		t.Fatal("new files must use LF")
	}
}

func TestNotArecRefused(t *testing.T) { // RN-1, RN-5, CA-1
	dir := t.TempDir()
	p := filepath.Join(dir, "n.arec")
	_ = os.WriteFile(p, []byte("Id: 1\n"), 0o644)
	_, err := insert(p, "2")
	if code(err) != ops.CodeUser || !strings.Contains(err.Error(), "n.arec: not an agentrec file") || !strings.Contains(err.Error(), "agentrec import") {
		t.Fatalf("got %v", err)
	}
	old := filepath.Join(dir, "m.rec")
	_ = os.WriteFile(old, []byte("%rec: A\n\nId: 1\n"), 0o644)
	if _, err := Read(old); code(err) != ops.CodeUser || !strings.Contains(err.Error(), "agentrec import "+old+" -o "+filepath.Join(dir, "m.arec")) {
		t.Fatalf("got %v", err)
	}
	if _, err := insert(filepath.Join(dir, "x.txt"), "1"); code(err) != ops.CodeUser || !strings.Contains(err.Error(), "use the .arec extension") {
		t.Fatalf("got %v", err)
	}
	// syntax problems inside an .arec do not block the reading (validate reports them)
	_ = os.WriteFile(p, []byte("%agentrec 1\n\nId: 1\nbroken line\n"), 0o644)
	if _, err := insert(p, "2"); err != nil {
		t.Fatalf("got %v", err)
	}
}

func TestLockFileIsHidden(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "memoria.arec")
	if _, err := Write(p, true, Options{}, func(d *arec.Document) (string, error) { return "", nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".memoria.arec.lock")); err != nil {
		t.Fatalf("hidden lock file missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "memoria.arec.lock")); err == nil {
		t.Fatal("the old visible lock name must not be used")
	}
}

func TestDryRunAndCreateOnly(t *testing.T) { // esquema-por-comando RN-3, RN-9; D-3, D-4
	dir := t.TempDir()
	p := filepath.Join(dir, "a.arec")
	add := func(d *arec.Document) (string, error) {
		d.InsertDirective(nil, arec.Node{Name: "%key", Value: "id"})
		return "ok", nil
	}
	// dry run of a creation: output, but no file (only the lock, as any write)
	out, err := Write(p, false, Options{DryRun: true, CreateOnly: true}, add)
	if err != nil || out != "ok" {
		t.Fatal(out, err)
	}
	if _, err := os.Stat(p); err == nil {
		t.Fatal("dry run created the file")
	}
	// same errors as the real write: missing folder, locked file
	missing := filepath.Join(dir, "nada", "a.arec")
	for _, dry := range []bool{true, false} {
		if _, err := Write(missing, false, Options{DryRun: dry, CreateOnly: true}, add); err == nil {
			t.Fatalf("dry=%v: missing folder accepted", dry)
		}
	}
	held := flock.New(LockPath(p))
	if ok, _ := held.TryLock(); !ok {
		t.Fatal("cannot hold the lock")
	}
	if _, err := Write(p, false, Options{DryRun: true, CreateOnly: true, LockTimeout: 50 * time.Millisecond}, add); err == nil || !strings.Contains(err.Error(), "locked") {
		t.Fatalf("locked: %v", err)
	}
	_ = held.Unlock()
	if _, err := Write(p, false, Options{CreateOnly: true}, add); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(p)
	if string(data) != "%agentrec 1\n%key id\n" {
		t.Fatalf("%q", data)
	}
	// exists: refused, in the dry run too
	for _, dry := range []bool{true, false} {
		if _, err := Write(p, false, Options{DryRun: dry, CreateOnly: true}, add); err == nil || !strings.Contains(err.Error(), "already exists") {
			t.Fatalf("dry=%v: %v", dry, err)
		}
	}
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Write(p, false, Options{CreateOnly: true}, add); err == nil {
		t.Fatal("empty file accepted")
	}
	// dry run of an edit leaves the file as it was
	if err := os.WriteFile(p, []byte("%agentrec 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Write(p, false, Options{DryRun: true}, add); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(p); string(data) != "%agentrec 1\n" {
		t.Fatalf("%q", data)
	}
}
