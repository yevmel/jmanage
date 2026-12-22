package app

import (
	"fmt"
	"os"
	"os/exec"

	"jmanage/internal/config"
	"jmanage/internal/shim"
)

func ensureShimLinks(cfg config.Config) error {
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate shim executable: %w", err)
	}
	return shim.EnsureShims(cfg.ShimsDir, invokedPath(os.Args[0], executable), shim.DefaultTools)
}

// invokedPath returns the path the user ran, falling back to executable.
// On Linux os.Executable resolves symlinks, which would lose Homebrew's stable bin link.
func invokedPath(argv0, executable string) string {
	path, err := exec.LookPath(argv0)
	if err != nil || !sameFile(path, executable) {
		return executable
	}
	return path
}

func sameFile(left, right string) bool {
	leftInfo, err := os.Stat(left)
	if err != nil {
		return false
	}
	rightInfo, err := os.Stat(right)
	return err == nil && os.SameFile(leftInfo, rightInfo)
}
