//go:build !windows

package store

// hide is a no-op outside Windows: the leading dot already hides the file.
func hide(string) {}
