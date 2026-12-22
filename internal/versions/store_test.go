package versions

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStoreListResolveCurrentAndRemove(t *testing.T) {
	store := newTestStore(t)
	older := testMetadata("openjdk-17.0.1.jdk", "17.0.1", 17)
	newer := testMetadata("openjdk-21.0.2.jdk", "21.0.2", 21)
	for _, metadata := range []Metadata{older, newer} {
		path, err := store.InstallPath(metadata.Name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := store.Save(metadata); err != nil {
			t.Fatal(err)
		}
	}
	installed, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(installed) != 2 || installed[0].Name != newer.Name {
		t.Fatalf("installed = %#v", installed)
	}
	resolved, err := store.Resolve("17")
	if err != nil || resolved.Name != older.Name {
		t.Fatalf("resolved = %#v, %v", resolved, err)
	}
	if err := store.SetCurrent(newer.Name); err != nil {
		t.Fatal(err)
	}
	current, err := store.Current()
	if err != nil || current.Name != newer.Name {
		t.Fatalf("current = %#v, %v", current, err)
	}
	if _, err := store.Remove("17"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(store.InstallDir, older.Name)); !os.IsNotExist(err) {
		t.Fatalf("older installation remains: %v", err)
	}
	current, err = store.Current()
	if err != nil || current.Name != newer.Name {
		t.Fatalf("current after older removal = %#v, %v", current, err)
	}
	if _, err := store.Remove(newer.Name); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Current(); !errors.Is(err, ErrNoCurrent) {
		t.Fatalf("current error = %v", err)
	}
}

func TestResolveRejectsAmbiguousInstalledVendors(t *testing.T) {
	store := newTestStore(t)
	corretto := testMetadata("corretto-21.0.2.jdk", "21.0.2", 21)
	corretto.SuggestedName = "corretto-21"
	corretto.Aliases = []string{"21"}
	openjdk := testMetadata("openjdk-21.0.2.jdk", "21.0.2", 21)
	openjdk.SuggestedName = "openjdk-21"
	openjdk.Aliases = []string{"21"}
	for _, metadata := range []Metadata{corretto, openjdk} {
		path, err := store.InstallPath(metadata.Name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := store.Save(metadata); err != nil {
			t.Fatal(err)
		}
	}
	for _, query := range []string{"21", "21.0.2"} {
		if _, err := store.Resolve(query); err == nil || !strings.Contains(err.Error(), "ambiguous") {
			t.Errorf("Resolve(%q) error = %v, want ambiguity", query, err)
		}
	}
	resolved, err := store.Resolve("openjdk-21")
	if err != nil || resolved.Name != openjdk.Name {
		t.Fatalf("resolved = %#v, %v", resolved, err)
	}
}

func TestInstallPathValidation(t *testing.T) {
	store := newTestStore(t)
	for _, name := range []string{"../outside", "a/b", `a\\b`, "C:outside", ""} {
		if _, err := store.InstallPath(name); err == nil {
			t.Errorf("InstallPath(%q) succeeded", name)
		}
	}
	if _, err := store.InstallPath("openjdk-21.0.2.jdk"); err != nil {
		t.Fatalf("valid name rejected: %v", err)
	}
}

func TestListReturnsErrorForMalformedMetadata(t *testing.T) {
	store := newTestStore(t)
	if err := os.MkdirAll(store.MetadataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.MetadataDir, "broken.json"), []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.List(); err == nil {
		t.Fatal("expected malformed metadata error")
	}
}

func TestJavaHomeRejectsVolumePath(t *testing.T) {
	store := newTestStore(t)
	metadata := testMetadata("openjdk-21", "21", 21)
	metadata.JavaHomeRelative = "C:/outside"
	if _, err := store.JavaHome(metadata); err == nil {
		t.Fatal("expected volume-path error")
	}
}

func newTestStore(t *testing.T) *Store {
	t.Helper()
	root := t.TempDir()
	return &Store{InstallDir: filepath.Join(root, "jdks"), MetadataDir: filepath.Join(root, "state", "installs"), CurrentPath: filepath.Join(root, "state", "current")}
}

func testMetadata(name, version string, major int) Metadata {
	return Metadata{Name: name, Version: version, VersionMajor: major, Vendor: "Oracle", Product: "OpenJDK", SuggestedName: "openjdk-" + version, Aliases: []string{version}, JavaHomeRelative: "Contents/Home", InstalledAt: time.Now()}
}
