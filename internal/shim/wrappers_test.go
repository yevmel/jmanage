package shim

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureWrappersIsRefreshableAndRefusesUserFiles(t *testing.T) {
	root := t.TempDir()
	executable := filepath.Join(root, "jmanage.exe")
	if err := os.WriteFile(executable, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	directory := filepath.Join(root, "shims")
	if err := EnsureWrappers(directory, executable, DefaultTools); err != nil {
		t.Fatal(err)
	}
	if err := EnsureWrappers(directory, executable, DefaultTools); err != nil {
		t.Fatal(err)
	}
	for _, tool := range DefaultTools {
		path := filepath.Join(directory, tool+".cmd")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), wrapperMarker) || !strings.Contains(string(data), WrapperCommand+" "+tool) {
			t.Fatalf("wrapper %s = %q", path, data)
		}
		target, err := parseWrapperTarget(string(data))
		if err != nil || target != executable {
			t.Fatalf("wrapper target = %q, %v; want %q", target, err, executable)
		}
	}

	userWrapper := filepath.Join(directory, "java.cmd")
	if err := os.Remove(userWrapper); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(userWrapper, []byte("user file"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := EnsureWrappers(directory, executable, []string{"java"}); err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Fatalf("expected refusal, got %v", err)
	}
}

func TestWrapperEscapesPercentAndRefreshesTarget(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "100%", "jmanage.exe")
	second := filepath.Join(root, "next", "jmanage.exe")
	for _, path := range []string{first, second} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("binary"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	directory := filepath.Join(root, "shims")
	if err := EnsureWrappers(directory, first, []string{"java"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "java.cmd")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "100%%") {
		t.Fatalf("wrapper does not escape percent: %q", data)
	}
	target, err := parseWrapperTarget(string(data))
	if err != nil || target != first {
		t.Fatalf("target = %q, %v; want %q", target, err, first)
	}
	if err := EnsureWrappers(directory, second, []string{"java"}); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	target, err = parseWrapperTarget(string(data))
	if err != nil || target != second {
		t.Fatalf("refreshed target = %q, %v; want %q", target, err, second)
	}
}

func TestWithJavaHomeWindowsCaseInsensitive(t *testing.T) {
	got := withJavaHomeForOS([]string{"Path=C:\\Windows", "Java_Home=C:\\old", "JAVA_HOME=C:\\older"}, `C:\new`, "windows")
	want := []string{"Path=C:\\Windows", "JAVA_HOME=C:\\new"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("environment = %#v, want %#v", got, want)
	}
}
