package mcp

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// binWatch notices when the agentrec executable on disk is replaced while the
// MCP server keeps running the old one (agentrec upgrade with the client
// open, #17). The path is taken at start: on Windows the upgrade moves the
// running .exe to .old, and os.Executable may follow it there.
type binWatch struct {
	path    string
	running string // version of this process
	mod     time.Time
	size    int64
	// versionOf reads the version of the executable at path; tests replace it.
	versionOf func(path string) string

	mu        sync.Mutex
	seenMod   time.Time // modification time already looked at
	seenSize  int64
	seenAt    time.Time // when the version was read
	installed string    // version found for seenMod ("" = unknown)
}

// retryUnknown is how long a failed version read is kept before trying again
// (the new executable may have been slow to answer once).
const retryUnknown = time.Minute

func newBinWatch(running string) *binWatch {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	return watchBinary(exe, running, execVersion)
}

func watchBinary(path, running string, versionOf func(string) string) *binWatch {
	fi, err := os.Stat(path)
	if err != nil {
		return nil
	}
	return &binWatch{path: path, running: running, mod: fi.ModTime(), size: fi.Size(), versionOf: versionOf}
}

// note is the warning to add to a tool result, or "" when the executable
// has not changed (or was reinstalled with the same version).
func (w *binWatch) note() string {
	if w == nil {
		return ""
	}
	fi, err := os.Stat(w.path)
	if err != nil || (fi.ModTime().Equal(w.mod) && fi.Size() == w.size) {
		return "" // missing (mid-upgrade) or unchanged
	}
	w.mu.Lock()
	if !fi.ModTime().Equal(w.seenMod) || fi.Size() != w.seenSize || (w.installed == "" && time.Since(w.seenAt) > retryUnknown) {
		w.seenMod, w.seenSize, w.seenAt = fi.ModTime(), fi.Size(), time.Now()
		w.installed = w.versionOf(w.path)
		if w.installed == "dev" {
			w.installed = "" // development builds all say dev: a rebuild is still a change
		}
	}
	installed := w.installed
	w.mu.Unlock()
	switch installed {
	case w.running:
		return ""
	case "":
		return fmt.Sprintf("note: the agentrec executable was replaced after this MCP server started (running %s); restart the MCP client to use the new one.", w.running)
	}
	return fmt.Sprintf("note: agentrec %s is installed, but this MCP server is still %s; restart the MCP client to use the new version.", installed, w.running)
}

// execVersion runs "PATH version" and returns the version it prints
// ("agentrec 0.3.1"), or "" when that fails.
func execVersion(path string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "version").Output()
	if err != nil {
		return ""
	}
	f := strings.Fields(string(out))
	if len(f) != 2 || f[0] != "agentrec" {
		return ""
	}
	return f[1]
}
