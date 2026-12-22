package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"jmanage/internal/config"
)

func TestDoctorPassingChecks(t *testing.T) {
	cfg := configureTestDirs(t)
	createTestShims(t, cfg)
	metadata := saveTestJDK(t, cfg, "openjdk-21.0.2.jdk", "21.0.2", 21)
	t.Setenv("PATH", cfg.ShimsDir+string(os.PathListSeparator)+"/usr/bin")
	t.Setenv("JAVA_HOME", "/tmp/jdk")
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"doctor"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "✓ Shim for java: used") || !strings.Contains(stdout.String(), "✓ Installed JDK "+metadata.Name+": found") {
		t.Fatalf("stdout = %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "✓ Shims directory in PATH: yes") || !strings.Contains(stdout.String(), "✓ JAVA_HOME: set (/tmp/jdk)") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestDoctorReportsShadowedShims(t *testing.T) {
	cfg := configureTestDirs(t)
	createTestShims(t, cfg)
	other := t.TempDir()
	shadowPath := testShimPath(other, "java")
	if err := os.WriteFile(shadowPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JAVA_HOME", "/tmp/jdk")
	t.Setenv("PATH", other+string(os.PathListSeparator)+cfg.ShimsDir)
	code, stdout, _ := runWorkflowCommand(t, "doctor")
	if code != 1 || !strings.Contains(stdout, "✗ Shim for java: shadowed by "+shadowPath) || !strings.Contains(stdout, "✓ Shim for javac: used") {
		t.Fatalf("code = %d, stdout = %q", code, stdout)
	}
}

func TestDoctorReportsMissingAndBrokenShims(t *testing.T) {
	requireSymlinkSupport(t)
	cfg := configureTestDirs(t)
	if err := os.MkdirAll(cfg.ShimsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(cfg.StateDir, "gone"), filepath.Join(cfg.ShimsDir, "java")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JAVA_HOME", "/tmp/jdk")
	t.Setenv("PATH", cfg.ShimsDir)
	code, stdout, _ := runWorkflowCommand(t, "doctor")
	if code != 1 || !strings.Contains(stdout, "✗ Shim for java: broken link") || !strings.Contains(stdout, "✗ Shim for javac: not created yet") {
		t.Fatalf("code = %d, stdout = %q", code, stdout)
	}
}

func TestDoctorReportsMissingJDK(t *testing.T) {
	cfg := configureTestDirs(t)
	createTestShims(t, cfg)
	kept := saveTestJDK(t, cfg, "openjdk-17.0.1.jdk", "17.0.1", 17)
	missing := saveTestJDK(t, cfg, "openjdk-21.0.2.jdk", "21.0.2", 21)
	if err := os.RemoveAll(filepath.Join(cfg.InstallDir, missing.Name)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.MetadataDir(), "corrupt.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JAVA_HOME", "/tmp/jdk")
	t.Setenv("PATH", cfg.ShimsDir)
	code, stdout, _ := runWorkflowCommand(t, "doctor")
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	for _, want := range []string{
		"✓ Installed JDK " + kept.Name + ": found",
		"✗ Installed JDK " + missing.Name + ": missing from disk",
		"✗ Installed JDK corrupt: parse ",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	}
}

func TestPathContainsWindowsCaseInsensitive(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows path case folding")
	}
	root := t.TempDir()
	if !pathContains(strings.ToUpper(root), root) || !pathContains(root, strings.ToUpper(root)) {
		t.Fatal("Windows PATH entries with different case did not match")
	}
}

func createTestShims(t *testing.T, cfg config.Config) {
	t.Helper()
	if err := ensureShimLinks(cfg); err != nil {
		t.Fatal(err)
	}
}

func TestDoctorFailingChecks(t *testing.T) {
	configureTestDirs(t)
	t.Setenv("PATH", "/usr/bin")
	t.Setenv("JAVA_HOME", "")
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"doctor"}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(stdout.String(), "✗ Shims directory in PATH: no") || !strings.Contains(stdout.String(), "✗ JAVA_HOME: not set") {
		t.Fatalf("stdout = %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "doctor found 2 failed check(s)") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestPathContainsCanonicalizesSymlinks(t *testing.T) {
	requireSymlinkSupport(t)
	root := t.TempDir()
	realDirectory := filepath.Join(root, "real")
	if err := os.Mkdir(realDirectory, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(realDirectory, link); err != nil {
		t.Fatal(err)
	}
	if !pathContains(link, realDirectory) || !pathContains(realDirectory, link) {
		t.Fatal("canonical PATH entries did not match")
	}
	if pathContains(realDirectory, filepath.Join(root, "other")) {
		t.Fatal("different directory matched")
	}
}
