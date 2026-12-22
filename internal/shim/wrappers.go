package shim

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"jmanage/internal/platform"
)

const wrapperMarker = "rem jmanage wrapper - generated; do not edit"

// EnsureWrappers creates CMD wrappers that invoke the stable jmanage executable
// with an explicit tool name. The marker lets us refresh our own wrappers while
// refusing to replace an unrelated file.
func EnsureWrappers(directory, executable string, tools []string) error {
	if directory == "" {
		return fmt.Errorf("shims directory must not be empty")
	}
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
		path := filepath.Join(directory, platform.ShimFileName(platform.Windows, tool))
		script := wrapperScript(target, tool)
		existing, err := os.Lstat(path)
		if err == nil {
			if !existing.Mode().IsRegular() {
				return fmt.Errorf("refusing to replace non-regular file %s", path)
			}
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			if !strings.HasPrefix(string(data), "@echo off\r\n"+wrapperMarker+"\r\n") {
				return fmt.Errorf("refusing to replace non-jmanage wrapper %s", path)
			}
			if string(data) == script {
				continue
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		if err := writeWrapperAtomic(path, []byte(script)); err != nil {
			return err
		}
	}
	return nil
}

func wrapperScript(executable, tool string) string {
	return "@echo off\r\n" +
		wrapperMarker + "\r\n" +
		"setlocal DisableDelayedExpansion\r\n" +
		"@\"" + escapeCmdPath(executable) + "\" " + WrapperCommand + " " + tool + " %*\r\n" +
		"exit /b %ERRORLEVEL%\r\n"
}

// Percent signs are expanded by CMD even inside quoted paths. Delayed
// expansion is disabled by the wrapper, so exclamation marks need no escaping.
func escapeCmdPath(value string) string {
	return strings.ReplaceAll(value, "%", "%%")
}

// ShimTarget returns the executable targeted by a shim. On Unix this is the
// symlink path itself, so os.Stat follows it. On Windows it is the jmanage path
// embedded in a generated wrapper.
func ShimTarget(path string) (string, error) {
	if !platform.IsWindows(runtime.GOOS) {
		return path, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return parseWrapperTarget(string(data))
}

func parseWrapperTarget(script string) (string, error) {
	if !strings.Contains(script, wrapperMarker) {
		return "", fmt.Errorf("not a jmanage wrapper")
	}
	for _, line := range strings.Split(script, "\r\n") {
		if !strings.HasPrefix(line, "@\"") {
			continue
		}
		rest := strings.TrimPrefix(line, "@\"")
		suffix := "\" " + WrapperCommand + " "
		if index := strings.Index(rest, suffix); index >= 0 {
			target := strings.ReplaceAll(rest[:index], "%%", "%")
			if target != "" {
				return target, nil
			}
		}
	}
	return "", fmt.Errorf("invalid jmanage wrapper")
}

func writeWrapperAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".jmanage-wrapper-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
