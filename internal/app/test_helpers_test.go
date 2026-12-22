package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"jmanage/internal/config"
	"jmanage/internal/platform"
	"jmanage/internal/versions"
)

func configureTestDirs(t *testing.T) config.Config {
	t.Helper()
	root := t.TempDir()
	t.Setenv(config.StateDirEnv, filepath.Join(root, "state"))
	t.Setenv(config.InstallDirEnv, filepath.Join(root, "JavaVirtualMachines"))
	t.Setenv(config.ShimsDirEnv, filepath.Join(root, "state", "shims"))
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func saveTestJDK(t *testing.T, cfg config.Config, name, version string, major int) versions.Metadata {
	t.Helper()
	store := &versions.Store{InstallDir: cfg.InstallDir, MetadataDir: cfg.MetadataDir(), CurrentPath: cfg.CurrentPath()}
	metadata := versions.Metadata{
		Name: name, Version: version, VersionMajor: major, Vendor: "Oracle", Product: "OpenJDK",
		SuggestedName: "openjdk-" + version, Aliases: []string{version}, JavaHomeRelative: "Contents/Home", InstalledAt: time.Now(),
	}
	installPath, err := store.InstallPath(name)
	if err != nil {
		t.Fatal(err)
	}
	javaHome, err := store.JavaHome(metadata)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(javaHome, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"java", "javac"} {
		if err := os.WriteFile(testToolPath(javaHome, tool), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(installPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(metadata); err != nil {
		t.Fatal(err)
	}
	return metadata
}

func testToolPath(javaHome, tool string) string {
	return filepath.Join(javaHome, "bin", platform.ExecutableName(runtime.GOOS, tool))
}

func testShimPath(directory, tool string) string {
	return filepath.Join(directory, platform.ShimFileName(runtime.GOOS, tool))
}

func assertTestShim(t *testing.T, path string) {
	t.Helper()
	if platform.IsWindows(runtime.GOOS) {
		data, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(data), "jmanage wrapper") {
			t.Fatalf("wrapper %s: data = %q, err = %v", path, data, err)
		}
		return
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("shim %s: info = %v, err = %v", path, info, err)
	}
}

func requireSymlinkSupport(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires additional Windows privileges")
	}
}
