package store

import (
	"path/filepath"
	"syscall"
	"testing"

	"github.com/darley-raffael/agentrec/internal/arec"
)

func TestLockFileHiddenAttribute(t *testing.T) {
	p := filepath.Join(t.TempDir(), "memoria.arec")
	if _, err := Write(p, true, Options{}, func(d *arec.Document) (string, error) { return "", nil }); err != nil {
		t.Fatal(err)
	}
	ptr, _ := syscall.UTF16PtrFromString(LockPath(p))
	attrs, err := syscall.GetFileAttributes(ptr)
	if err != nil || attrs&syscall.FILE_ATTRIBUTE_HIDDEN == 0 {
		t.Fatalf("lock file must be hidden on Windows (attrs %x, %v)", attrs, err)
	}
}
