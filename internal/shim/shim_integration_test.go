//go:build darwin || linux

package shim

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
)

func TestShimHelperProcess(t *testing.T) {
	if os.Getenv("JMANAGE_SHIM_HELPER") != "1" {
		return
	}
	if err := Run("java", []string{"-version", "hello world"}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func TestShimExecutesFakeJDKAndPreservesStreamsAndExitStatus(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "state")
	installDir := filepath.Join(root, "jdks")
	store := newShimStore(t)
	store.InstallDir = installDir
	store.MetadataDir = filepath.Join(stateDir, "installs")
	store.CurrentPath = filepath.Join(stateDir, "current")
	metadata := saveShimJDK(t, store)
	javaHome, err := store.JavaHome(metadata)
	if err != nil {
		t.Fatal(err)
	}
	outputPath := filepath.Join(root, "output")
	script := `#!/bin/sh
printf 'fake-java-output\n'
printf 'fake-java-error\n' >&2
printf '%s\n' "$@" > "$JMANAGE_SHIM_OUTPUT"
printf '%s\n' "$JAVA_HOME" >> "$JMANAGE_SHIM_OUTPUT"
printf '%s\n' "$CUSTOM" >> "$JMANAGE_SHIM_OUTPUT"
exit 7
`
	if err := os.WriteFile(filepath.Join(javaHome, "bin", "java"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(os.Args[0], "-test.run=^TestShimHelperProcess$")
	command.Env = append(os.Environ(),
		"JMANAGE_SHIM_HELPER=1",
		"JMANAGE_SHIM_OUTPUT="+outputPath,
		"CUSTOM=preserved",
		config.StateDirEnv+"="+stateDir,
		config.InstallDirEnv+"="+installDir,
		config.ShimsDirEnv+"="+filepath.Join(stateDir, "shims"),
	)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err = command.Run()
	var exitError *exec.ExitError
	if !errors.As(err, &exitError) || exitError.ExitCode() != 7 {
		t.Fatalf("error = %v, stderr = %q", err, stderr.String())
	}
	if stdout.String() != "fake-java-output\n" || stderr.String() != "fake-java-error\n" {
		t.Fatalf("stdout = %q, stderr = %q", stdout.String(), stderr.String())
	}
	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	want := []string{"-version", "hello world", javaHome, "preserved"}
	if strings.Join(lines, "|") != strings.Join(want, "|") {
		t.Fatalf("output lines = %#v, want %#v", lines, want)
	}
}
