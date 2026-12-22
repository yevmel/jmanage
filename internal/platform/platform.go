// Package platform contains small OS-specific naming helpers shared by the
// installer and shim code. The goos argument is intentionally explicit so the
// behavior can be tested on every development host.
package platform

import (
	"path"
	"path/filepath"
	"strings"
)

const Windows = "windows"

// IsWindows reports whether goos denotes Windows. Feed platform names and Go
// GOOS values both use "windows" for this purpose.
func IsWindows(goos string) bool {
	return strings.EqualFold(goos, Windows)
}

// HasVolumeName reports whether a path has a Windows drive or volume prefix.
// The explicit drive check also makes validation consistent on non-Windows hosts.
func HasVolumeName(value string) bool {
	native := filepath.FromSlash(value)
	if filepath.VolumeName(native) != "" {
		return true
	}
	return len(native) >= 2 && native[1] == ':'
}

// ExecutableName returns the name of a JDK tool executable for goos.
func ExecutableName(goos, tool string) string {
	if IsWindows(goos) {
		return tool + ".exe"
	}
	return tool
}

// ShimFileName returns the file name used for a tool's shim on goos.
func ShimFileName(goos, tool string) string {
	if IsWindows(goos) {
		return tool + ".cmd"
	}
	return tool
}

// ToolFromExecutable extracts a normalized JDK tool name from an executable
// path. Windows tool names are case-insensitive and may include .exe.
func ToolFromExecutable(goos, name string) (string, bool) {
	base := filepath.Base(name)
	if IsWindows(goos) {
		// Use slash normalization here as well so Windows paths can be tested
		// from non-Windows hosts.
		base = path.Base(strings.ReplaceAll(name, "\\", "/"))
	}
	if base == "" || base == "." || base == string(filepath.Separator) {
		return "", false
	}
	if IsWindows(goos) {
		if ext := filepath.Ext(base); strings.EqualFold(ext, ".exe") {
			base = strings.TrimSuffix(base, ext)
		}
		base = strings.ToLower(base)
	}
	if base == "" {
		return "", false
	}
	return base, true
}
