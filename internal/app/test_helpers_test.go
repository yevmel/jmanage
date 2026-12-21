package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"jmanage/internal/config"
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
	if err := os.WriteFile(filepath.Join(javaHome, "bin", "java"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(installPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(metadata); err != nil {
		t.Fatal(err)
	}
	return metadata
}
