package shim

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"jmanage/internal/platform"
	"jmanage/internal/versions"
)

func TestRunResolvesToolAndForwardsExecution(t *testing.T) {
	store := newShimStore(t)
	metadata := saveShimJDK(t, store)
	var gotPath string
	var gotArgs, gotEnvironment []string
	err := run(store, "/usr/local/bin/java", []string{"-version", "hello world"}, []string{"CUSTOM=preserved", "JAVA_HOME=/old"}, func(executable string, args []string, environment []string) error {
		gotPath = executable
		gotArgs = args
		gotEnvironment = environment
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	javaHome, err := store.JavaHome(metadata)
	if err != nil {
		t.Fatal(err)
	}
	wantPath := filepath.Join(javaHome, "bin", platform.ExecutableName(runtime.GOOS, "java"))
	if gotPath != wantPath {
		t.Fatalf("executable = %q, want %q", gotPath, wantPath)
	}
	if !reflect.DeepEqual(gotArgs, []string{wantPath, "-version", "hello world"}) {
		t.Fatalf("args = %#v", gotArgs)
	}
	if !contains(gotEnvironment, "CUSTOM=preserved") || !contains(gotEnvironment, "JAVA_HOME="+javaHome) || contains(gotEnvironment, "JAVA_HOME=/old") {
		t.Fatalf("environment = %#v", gotEnvironment)
	}
}

func TestRunWithoutCurrentSelection(t *testing.T) {
	store := newShimStore(t)
	err := run(store, "java", nil, nil, func(string, []string, []string) error { return nil })
	if !errors.Is(err, versions.ErrNoCurrent) {
		t.Fatalf("error = %v", err)
	}
}

func TestEnsureLinksIsIdempotentAndRefusesRegularFiles(t *testing.T) {
	requireShimSymlinks(t)
	root := t.TempDir()
	executable := filepath.Join(root, "jmanage")
	if err := os.WriteFile(executable, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	directory := filepath.Join(root, "shims")
	if err := EnsureLinks(directory, executable, DefaultTools); err != nil {
		t.Fatal(err)
	}
	if err := EnsureLinks(directory, executable, DefaultTools); err != nil {
		t.Fatal(err)
	}
	for _, tool := range DefaultTools {
		target, err := os.Readlink(filepath.Join(directory, tool))
		if err != nil {
			t.Fatal(err)
		}
		if target != executable {
			t.Fatalf("link target = %q, want %q", target, executable)
		}
	}
	if err := os.Remove(filepath.Join(directory, "java")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "java"), []byte("user file"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := EnsureLinks(directory, executable, DefaultTools); err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Fatalf("expected refusal, got %v", err)
	}
}

func TestEnsureLinksSurviveHomebrewUpgrade(t *testing.T) {
	requireShimSymlinks(t)
	root := t.TempDir()
	binLink := filepath.Join(root, "bin", "jmanage")
	if err := os.MkdirAll(filepath.Dir(binLink), 0o755); err != nil {
		t.Fatal(err)
	}
	installVersion := func(version string) string {
		directory := filepath.Join(root, "Caskroom", "jmanage", version)
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
		binary := filepath.Join(directory, "jmanage")
		if err := os.WriteFile(binary, []byte(version), 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.Remove(binLink)
		if err := os.Symlink(binary, binLink); err != nil {
			t.Fatal(err)
		}
		return directory
	}
	oldVersion := installVersion("0.1.0")
	directory := filepath.Join(root, "shims")
	if err := EnsureLinks(directory, binLink, DefaultTools); err != nil {
		t.Fatal(err)
	}
	installVersion("0.2.0")
	if err := os.RemoveAll(oldVersion); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(directory, "java"))
	if err != nil || string(data) != "0.2.0" {
		t.Fatalf("shim after upgrade = %q, %v", data, err)
	}
}

type testExitError struct{ code int }

func (e testExitError) Error() string { return "exit" }
func (e testExitError) ExitCode() int { return e.code }

func TestExitCode(t *testing.T) {
	if code, ok := ExitCode(testExitError{code: 7}); !ok || code != 7 {
		t.Fatalf("code = %d, %v", code, ok)
	}
}

func newShimStore(t *testing.T) *versions.Store {
	t.Helper()
	root := t.TempDir()
	return &versions.Store{InstallDir: filepath.Join(root, "jdks"), MetadataDir: filepath.Join(root, "state", "installs"), CurrentPath: filepath.Join(root, "state", "current")}
}

func saveShimJDK(t *testing.T, store *versions.Store) versions.Metadata {
	t.Helper()
	metadata := versions.Metadata{Name: "openjdk-21.0.2.jdk", Version: "21.0.2", VersionMajor: 21, JavaHomeRelative: "Contents/Home", InstalledAt: time.Now()}
	javaHome, err := store.JavaHome(metadata)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(javaHome, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"java", "javac"} {
		if err := os.WriteFile(filepath.Join(javaHome, "bin", platform.ExecutableName(runtime.GOOS, tool)), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.Save(metadata); err != nil {
		t.Fatal(err)
	}
	if err := store.SetCurrent(metadata.Name); err != nil {
		t.Fatal(err)
	}
	return metadata
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func requireShimSymlinks(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires additional Windows privileges")
	}
}
