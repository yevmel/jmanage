package app

import (
	"bytes"
	"context"
	"runtime"
	"strings"
	"testing"
)

func TestHelpListsCommands(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"help"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	for _, command := range []string{"available", "installed", "doctor", "env"} {
		if !strings.Contains(stdout.String(), command) {
			t.Errorf("help does not contain %q", command)
		}
	}
	for _, removed := range []string{"jmanage list", "jmanage versions", "version <version>", "install <version>", "uninstall <version>"} {
		if strings.Contains(stdout.String(), removed) {
			t.Errorf("help still contains %q", removed)
		}
	}
}

func TestUnknownCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"unknown"}, strings.NewReader(""), &stdout, &stderr)
	if code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "unknown command") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRemovedCommandsAreRejected(t *testing.T) {
	for _, command := range []string{"list", "versions", "version", "install", "uninstall"} {
		var stdout, stderr bytes.Buffer
		code := Run(context.Background(), []string{command, "21"}, strings.NewReader(""), &stdout, &stderr)
		if code != 2 || !strings.Contains(stderr.String(), "unknown command") {
			t.Errorf("%s: code = %d, stderr = %q", command, code, stderr.String())
		}
	}
}

func TestEnvCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"env"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	output := stdout.String()
	if !strings.Contains(output, "PATH") {
		t.Errorf("env output does not contain PATH")
	}
	if runtime.GOOS == "windows" {
		if !strings.Contains(output, "$env:Path") || !strings.Contains(output, "shims") {
			t.Errorf("Windows env output does not contain PowerShell PATH setup: %q", output)
		}
	} else if !strings.Contains(output, "$HOME") {
		t.Errorf("env output does not contain $HOME")
	}
	if !strings.Contains(output, "shims") {
		t.Errorf("env output does not contain shims")
	}
}

func TestShellPathQuoting(t *testing.T) {
	for _, test := range []struct{ path, want string }{
		{"/home/me/.jmanage/shims", "$HOME/.jmanage/shims"},
		{"/home/me/my shims", "$HOME/my shims"},
		{"/opt/a$b`c\"d", "/opt/a\\$b\\`c\\\"d"},
		{"/home/other/shims", "/home/other/shims"},
	} {
		if got := shellPath("/home/me", test.path); got != test.want {
			t.Errorf("shellPath(%q) = %q, want %q", test.path, got, test.want)
		}
	}
}

func TestEnvCommandQuotesPath(t *testing.T) {
	t.Setenv("JMANAGE_SHIMS_DIR", "/opt/my shims")
	var stdout, stderr bytes.Buffer
	if code := Run(context.Background(), []string{"env"}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	if runtime.GOOS == "windows" {
		if !strings.Contains(stdout.String(), "$env:Path") || !strings.Contains(stdout.String(), "my shims") {
			t.Fatalf("Windows stdout = %q", stdout.String())
		}
	} else if want := `export PATH="/opt/my shims:$PATH"`; !strings.Contains(stdout.String(), want) {
		t.Fatalf("stdout = %q, want %q", stdout.String(), want)
	}
}

func TestVersionFlag(t *testing.T) {
	original := version
	t.Cleanup(func() { version = original })
	version = "1.2.3"
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"--version"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 || stdout.String() != "jmanage 1.2.3\n" {
		t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout.String(), stderr.String())
	}
}

func TestEnvCommandRejectsArguments(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"env", "extra"}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "usage: jmanage env") {
		t.Errorf("stderr = %q, want usage message", stderr.String())
	}
}
