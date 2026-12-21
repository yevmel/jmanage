//go:build darwin || linux

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"jmanage/internal/config"
	"jmanage/internal/shim"
	"jmanage/internal/versions"
)

func TestBuiltBinaryDispatchesShim(t *testing.T) {
	root := t.TempDir()
	binary := filepath.Join(root, "jmanage")
	build := exec.Command("go", "build", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build binary: %v\n%s", err, output)
	}
	stateDir := filepath.Join(root, "state")
	installDir := filepath.Join(root, "jdks")
	shimsDir := filepath.Join(stateDir, "shims")
	store := &versions.Store{InstallDir: installDir, MetadataDir: filepath.Join(stateDir, "installs"), CurrentPath: filepath.Join(stateDir, "current")}
	metadata := versions.Metadata{Name: "fake-jdk", Version: "1.0.0", VersionMajor: 1, JavaHomeRelative: "Contents/Home", InstalledAt: time.Now()}
	javaHome, err := store.JavaHome(metadata)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(javaHome, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nprintf 'arg=%s home=%s' \"$1\" \"$JAVA_HOME\"\nexit 7\n"
	if err := os.WriteFile(filepath.Join(javaHome, "bin", "java"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(metadata); err != nil {
		t.Fatal(err)
	}
	if err := store.SetCurrent(metadata.Name); err != nil {
		t.Fatal(err)
	}
	if err := shim.EnsureLinks(shimsDir, binary, []string{"java"}); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(filepath.Join(shimsDir, "java"), "hello")
	command.Env = append(os.Environ(),
		config.StateDirEnv+"="+stateDir,
		config.InstallDirEnv+"="+installDir,
		config.ShimsDirEnv+"="+shimsDir,
	)
	var stdout bytes.Buffer
	command.Stdout = &stdout
	err = command.Run()
	var exitError *exec.ExitError
	if !errors.As(err, &exitError) || exitError.ExitCode() != 7 {
		t.Fatalf("shim error = %v", err)
	}
	if want := "arg=hello home=" + javaHome; stdout.String() != want {
		t.Fatalf("stdout = %q, want %q", stdout.String(), want)
	}
}
