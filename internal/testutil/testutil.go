// Package testutil provides shared test helpers for platform-gated capabilities.
package testutil

import (
	"os"
	"path/filepath"
	"testing"
)

// RequireSymlink skips the test when the platform cannot create symlinks
// (Windows without Developer Mode or elevation).
func RequireSymlink(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "link")); err != nil {
		t.Skipf("symlinks unavailable on this platform/user: %v", err)
	}
}
