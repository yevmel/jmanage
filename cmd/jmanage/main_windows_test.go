//go:build windows

package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"jmanage/internal/config"
	"jmanage/internal/shim"
	"jmanage/internal/versions"
)

func TestWindowsShimHelperProcess(t *testing.T) {
	if os.Getenv("JMANAGE_WINDOWS_HELPER") != "1" {
		return
	}
	fmt.Fprintf(os.Stdout, "helper args=%s home=%s\n", strings.Join(os.Args[1:], "|"), os.Getenv("JAVA_HOME"))
	os.Exit(7)
}

func TestBuiltBinaryWindowsWrapper(t *testing.T) {
	root := t.TempDir()
	binary := filepath.Join(root, "100%", "jmanage.exe")
	if err := os.MkdirAll(filepath.Dir(binary), 0o755); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build binary: %v\n%s", err, output)
	}

	stateDir := filepath.Join(root, "state")
	installDir := filepath.Join(root, "jdks")
	shimsDir := filepath.Join(stateDir, "shims")
	javaHome := filepath.Join(installDir, "fake-jdk")
	if err := os.MkdirAll(filepath.Join(javaHome, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	copyWindowsTestBinary(t, executable, filepath.Join(javaHome, "bin", "java.exe"))

	store := &versions.Store{
		InstallDir:  installDir,
		MetadataDir: filepath.Join(stateDir, "installs"),
		CurrentPath: filepath.Join(stateDir, "current"),
	}
	metadata := versions.Metadata{Name: "fake-jdk", Version: "1.0.0", VersionMajor: 1}
	if err := store.Save(metadata); err != nil {
		t.Fatal(err)
	}
	if err := store.SetCurrent(metadata.Name); err != nil {
		t.Fatal(err)
	}
	if err := shim.EnsureWrappers(shimsDir, binary, []string{"java"}); err != nil {
		t.Fatal(err)
	}

	command := exec.Command(
		filepath.Join(shimsDir, "java.cmd"),
		"-test.run=^TestWindowsShimHelperProcess$",
		"hello world",
	)
	command.Env = append(os.Environ(),
		config.StateDirEnv+"="+stateDir,
		config.InstallDirEnv+"="+installDir,
		config.ShimsDirEnv+"="+shimsDir,
		"JMANAGE_WINDOWS_HELPER=1",
	)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err = command.Run()
	var exitError *exec.ExitError
	if !errors.As(err, &exitError) || exitError.ExitCode() != 7 {
		t.Fatalf("wrapper error = %v, stderr = %q", err, stderr.String())
	}
	if !strings.Contains(stdout.String(), "hello world") || !strings.Contains(stdout.String(), javaHome) {
		t.Fatalf("wrapper stdout = %q", stdout.String())
	}
}

func copyWindowsTestBinary(t *testing.T, source, destination string) {
	t.Helper()
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, data, 0o755); err != nil {
		t.Fatal(err)
	}
}
