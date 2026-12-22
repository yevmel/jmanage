// Package shim implements multicall JDK tool shims.
package shim

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"jmanage/internal/config"
	"jmanage/internal/platform"
	"jmanage/internal/versions"
)

// WrapperCommand is the internal command used by Windows wrapper shims.
const WrapperCommand = "--shim"

// DefaultTools are linked into the shims directory after installation.
var DefaultTools = []string{"java", "javac"}

var knownTools = map[string]bool{
	"java": true, "javac": true, "jar": true, "jarsigner": true, "javadoc": true,
	"javap": true, "jcmd": true, "jconsole": true, "jdeps": true, "jinfo": true,
	"jlink": true, "jmap": true, "jpackage": true, "jps": true, "jshell": true,
	"jstack": true, "jstat": true, "jstatd": true, "jwebserver": true, "keytool": true,
	"rmiregistry": true, "serialver": true,
}

// IsTool reports whether argv0 names a supported multicall tool.
func IsTool(argv0 string) bool {
	tool, ok := platform.ToolFromExecutable(runtime.GOOS, argv0)
	return ok && knownTools[tool]
}

// Run executes the selected JDK tool identified by argv0.
func Run(argv0 string, args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	store := &versions.Store{InstallDir: cfg.InstallDir, MetadataDir: cfg.MetadataDir(), CurrentPath: cfg.CurrentPath()}
	return run(store, argv0, args, os.Environ(), execProcess)
}

type execFunc func(executable string, args []string, environment []string) error

func run(store *versions.Store, argv0 string, args []string, environment []string, execute execFunc) error {
	tool, ok := platform.ToolFromExecutable(runtime.GOOS, argv0)
	if !ok || !knownTools[tool] {
		return fmt.Errorf("invalid JDK tool name %q", filepath.Base(argv0))
	}
	if err := validateTool(tool); err != nil {
		return err
	}
	metadata, err := store.Current()
	if err != nil {
		return fmt.Errorf("cannot run %s: %w", tool, err)
	}
	javaHome, err := store.JavaHome(metadata)
	if err != nil {
		return err
	}
	executable := filepath.Join(javaHome, "bin", platform.ExecutableName(runtime.GOOS, tool))
	info, err := os.Stat(executable)
	if err != nil {
		return fmt.Errorf("JDK tool %s: %w", executable, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("JDK tool %s is not a regular file", executable)
	}
	arguments := append([]string{executable}, args...)
	return execute(executable, arguments, withJavaHome(environment, javaHome))
}

// ExitCode extracts a child process exit code when one is available.
func ExitCode(err error) (int, bool) {
	var exitError interface{ ExitCode() int }
	if errors.As(err, &exitError) {
		return exitError.ExitCode(), true
	}
	return 0, false
}

// EnsureShims creates the platform-appropriate shims for the multicall binary.
func EnsureShims(directory, executable string, tools []string) error {
	if platform.IsWindows(runtime.GOOS) {
		return EnsureWrappers(directory, executable, tools)
	}
	return EnsureLinks(directory, executable, tools)
}

// EnsureLinks creates or updates symbolic links to the multicall binary.
func EnsureLinks(directory, executable string, tools []string) error {
	if directory == "" {
		return fmt.Errorf("shims directory must not be empty")
	}
	// Keep symlinks unresolved: Homebrew's bin link survives upgrades, its versioned target does not.
	target, err := filepath.Abs(executable)
	if err != nil {
		return err
	}
	info, err := os.Stat(target)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("shim executable %s is not a regular file", target)
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	for _, tool := range tools {
		if err := validateTool(tool); err != nil {
			return err
		}
		link := filepath.Join(directory, tool)
		existing, err := os.Lstat(link)
		if err == nil {
			if existing.Mode()&os.ModeSymlink == 0 {
				return fmt.Errorf("refusing to replace non-symlink %s", link)
			}
			current, readErr := os.Readlink(link)
			if readErr != nil {
				return readErr
			}
			if current == target {
				continue
			}
			if err := os.Remove(link); err != nil {
				return err
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		if err := os.Symlink(target, link); err != nil {
			return err
		}
	}
	return nil
}

func validateTool(tool string) error {
	if tool == "" || tool == "." || tool == ".." || filepath.Base(tool) != tool || strings.ContainsAny(tool, "/\\") || strings.ContainsRune(tool, '\x00') {
		return fmt.Errorf("invalid JDK tool name %q", tool)
	}
	return nil
}

func withJavaHome(environment []string, javaHome string) []string {
	return withJavaHomeForOS(environment, javaHome, runtime.GOOS)
}

func withJavaHomeForOS(environment []string, javaHome, goos string) []string {
	result := make([]string, 0, len(environment)+1)
	replaced := false
	for _, variable := range environment {
		key := variable
		if index := strings.Index(variable, "="); index >= 0 {
			key = variable[:index]
		}
		isJavaHome := key == "JAVA_HOME"
		if platform.IsWindows(goos) {
			isJavaHome = strings.EqualFold(key, "JAVA_HOME")
		}
		if isJavaHome {
			if !replaced {
				result = append(result, "JAVA_HOME="+javaHome)
				replaced = true
			}
			continue
		}
		result = append(result, variable)
	}
	if !replaced {
		result = append(result, "JAVA_HOME="+javaHome)
	}
	return result
}
