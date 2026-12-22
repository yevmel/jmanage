package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInvokedPathPrefersStableLink(t *testing.T) {
	requireSymlinkSupport(t)
	root := t.TempDir()
	executable := filepath.Join(root, "versioned", "jmanage")
	link := filepath.Join(root, "bin", "jmanage")
	other := filepath.Join(root, "other", "jmanage")
	for _, path := range []string{executable, link, other} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{executable, other} {
		if err := os.WriteFile(path, []byte("binary"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(executable, link); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", filepath.Dir(link))
	if got := invokedPath("jmanage", executable); got != link {
		t.Errorf("found through PATH = %q, want %q", got, link)
	}
	if got := invokedPath(link, executable); got != link {
		t.Errorf("run by path = %q, want %q", got, link)
	}
	t.Setenv("PATH", filepath.Dir(other))
	if got := invokedPath("jmanage", executable); got != executable {
		t.Errorf("unrelated binary in PATH = %q, want %q", got, executable)
	}
}
