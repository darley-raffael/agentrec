// Package store reads and writes recfiles safely: writes take a lock, check
// that the file did not change since it was read, and replace the file
// atomically (RN-27..30, plan D-6..D-8).
package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/gofrs/flock"

	"github.com/darley-raffael/agentrec/internal/arec"
	"github.com/darley-raffael/agentrec/internal/ops"
)

// Options configure writes.
type Options struct {
	LockTimeout time.Duration // default 5s
	// DryRun runs the whole write (lock, read, apply, validate) without
	// saving: the output and the errors are those of the real write
	// (esquema-por-comando D-3). Only the lock file may be created, as in
	// any write.
	DryRun bool
	// CreateOnly refuses a file that already exists, even empty (schema
	// init, D-4). It implies create.
	CreateOnly bool
}

// Test hooks.
var (
	afterApply   func(path string) // between applying the edit and the final hash check
	beforeRename func() error      // after the temp file is written
)

func conflict(format string, a ...any) error {
	return &ops.Error{Code: ops.CodeConflict, Msg: fmt.Sprintf(format, a...)}
}

func userErr(format string, a ...any) error {
	return &ops.Error{Code: ops.CodeUser, Msg: fmt.Sprintf(format, a...)}
}

func internal(err error) error { return &ops.Error{Code: ops.CodeInternal, Msg: err.Error()} }

// LockPath is the lock file of a data file: a hidden file next to it
// (".memoria.arec.lock"). It is kept after the write on purpose: deleting it
// would let two writers hold locks on different files at the same time.
func LockPath(path string) string {
	return filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".lock")
}

// checkExt refuses files that are not .arec (formato-proprio RN-5).
func checkExt(path string) error {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".arec":
		return nil
	case ".rec":
		return userErr("%s is a recfile; agentrec now uses .arec files: convert it with 'agentrec import %s -o %s'", path, path, strings.TrimSuffix(path, filepath.Ext(path))+".arec")
	}
	return userErr("%s: agentrec files use the .arec extension (to convert CSV, JSON or a recfile, use 'agentrec import')", path)
}

func parse(path string, data []byte) (*arec.Document, error) {
	d, err := arec.Parse(data)
	if err != nil {
		var fe *arec.FormatError
		if errors.As(err, &fe) {
			return nil, userErr("%s: %s", filepath.Base(path), fe.Msg)
		}
		return nil, internal(err)
	}
	return d, nil
}

// Read loads and parses a file for read-only operations. Each call reads the
// current content (RN-27).
func Read(path string) (*arec.Document, error) {
	if err := checkExt(path); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, userErr("file %s does not exist", path)
	}
	if err != nil {
		return nil, internal(err)
	}
	return parse(path, data)
}

// Write applies fn to the document under the file lock and saves the result.
// When create is true a missing file starts as "%agentrec 1" without schema.
func Write(path string, create bool, opts Options, fn func(*arec.Document) (string, error)) (string, error) {
	if err := checkExt(path); err != nil {
		return "", err
	}
	create = create || opts.CreateOnly
	if opts.LockTimeout <= 0 {
		opts.LockTimeout = 5 * time.Second
		if v, err := time.ParseDuration(os.Getenv("AGENTREC_LOCK_TIMEOUT")); err == nil && v > 0 {
			opts.LockTimeout = v
		}
	}
	lockPath := LockPath(path)
	lock := flock.New(lockPath)
	ctx, cancel := context.WithTimeout(context.Background(), opts.LockTimeout)
	defer cancel()
	ok, err := lock.TryLockContext(ctx, 20*time.Millisecond)
	if err != nil || !ok {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
			return "", userErr("cannot create lock file %s: %v", lockPath, err)
		}
		return "", conflict("file %s is locked by another writer; retry", path)
	}
	defer lock.Unlock() //nolint:errcheck
	hide(lockPath)
	return apply(path, create, opts, fn)
}

// apply reads the file, runs fn and saves the result (unless DryRun).
func apply(path string, create bool, opts Options, fn func(*arec.Document) (string, error)) (string, error) {
	old, err := os.ReadFile(path)
	exists := err == nil
	switch {
	case errors.Is(err, fs.ErrNotExist) && create:
		old = nil
	case errors.Is(err, fs.ErrNotExist):
		return "", userErr("file %s does not exist", path)
	case err == nil && opts.CreateOnly:
		return "", userErr("file %s already exists; change its schema with the other 'schema' operations", path)
	case err != nil:
		return "", internal(err)
	}
	var d *arec.Document
	if exists {
		if d, err = parse(path, old); err != nil {
			return "", err
		}
	} else {
		d = arec.New()
	}
	out, err := fn(d)
	if err != nil {
		return "", err
	}
	data := d.Bytes()
	if opts.DryRun || exists && bytes.Equal(data, old) {
		return out, nil
	}
	if afterApply != nil {
		afterApply(path)
	}
	// detect edits made while we were working (editors ignore the lock)
	cur, err := os.ReadFile(path)
	switch {
	case exists && err != nil:
		return "", conflict("file %s changed since it was read; retry", path)
	case exists && sha256.Sum256(cur) != sha256.Sum256(old):
		return "", conflict("file %s changed since it was read; retry", path)
	case !exists && err == nil:
		return "", conflict("file %s was created by someone else meanwhile; retry", path)
	}
	if err := atomicWrite(path, data); err != nil {
		return "", err
	}
	return out, nil
}

// atomicWrite writes to a temp file in the same directory, syncs it and
// renames it over the destination (RN-28).
func atomicWrite(path string, data []byte) error {
	dir := filepath.Dir(path)
	mode := fs.FileMode(0o644)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp*")
	if err != nil {
		return internal(err)
	}
	name := tmp.Name()
	cleanup := func() { _ = os.Remove(name) }
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		cleanup()
		return internal(err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		cleanup()
		return internal(err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return internal(err)
	}
	_ = os.Chmod(name, mode)
	if beforeRename != nil {
		if err := beforeRename(); err != nil {
			cleanup()
			return internal(err)
		}
	}
	// On Windows another program holding the file open can make the rename
	// fail temporarily: retry with backoff for up to ~2s (plan D-6).
	delay := 10 * time.Millisecond
	deadline := time.Now().Add(2 * time.Second)
	for {
		err = os.Rename(name, path)
		if err == nil {
			break
		}
		if runtime.GOOS != "windows" || time.Now().After(deadline) {
			cleanup()
			return conflict("cannot replace %s (is it open in another program?): %v", path, err)
		}
		time.Sleep(delay)
		delay *= 2
	}
	if runtime.GOOS != "windows" {
		if f, err := os.Open(dir); err == nil {
			_ = f.Sync()
			f.Close()
		}
	}
	return nil
}
