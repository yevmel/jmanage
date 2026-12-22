package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"jmanage/internal/config"
	"jmanage/internal/platform"
	"jmanage/internal/shim"
	"jmanage/internal/versions"
)

func (a *App) runDoctor(ctx context.Context, args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("usage: jmanage doctor")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	failures := 0
	report := func(success bool, format string, values ...any) {
		if !success {
			failures++
		}
		fmt.Fprintf(a.Stdout, "%s %s\n", doctorIcon(success), fmt.Sprintf(format, values...))
	}

	if pathContains(cfg.ShimsDir, os.Getenv("PATH")) {
		report(true, "Shims directory in PATH: yes (%s)", cfg.ShimsDir)
		for _, tool := range shim.DefaultTools {
			success, detail := checkShimUsed(cfg.ShimsDir, tool)
			report(success, "Shim for %s: %s", tool, detail)
		}
	} else {
		report(false, "Shims directory in PATH: no (expected %s)", cfg.ShimsDir)
	}

	store := &versions.Store{InstallDir: cfg.InstallDir, MetadataDir: cfg.MetadataDir(), CurrentPath: cfg.CurrentPath()}
	checks, err := store.Check()
	if err != nil {
		return err
	}
	if len(checks) == 0 {
		report(true, "Installed JDKs: none")
	}
	for _, check := range checks {
		switch {
		case check.Err == nil:
			report(true, "Installed JDK %s: found", check.Name)
		case errors.Is(check.Err, os.ErrNotExist):
			report(false, "Installed JDK %s: missing from disk (delete %s to forget it)", check.Name, check.MetadataPath)
		default:
			report(false, "Installed JDK %s: %v", check.Name, check.Err)
		}
	}

	if javaHome := os.Getenv("JAVA_HOME"); strings.TrimSpace(javaHome) != "" {
		report(true, "JAVA_HOME: set (%s)", javaHome)
	} else {
		report(false, "JAVA_HOME: not set")
	}
	if failures > 0 {
		return fmt.Errorf("doctor found %d failed check(s)", failures)
	}
	return nil
}

// checkShimUsed reports whether running tool from PATH reaches the jmanage shim.
func checkShimUsed(shimsDir, tool string) (bool, string) {
	shimPath := filepath.Join(shimsDir, platform.ShimFileName(runtime.GOOS, tool))
	if _, err := os.Lstat(shimPath); err != nil {
		return false, "not created yet; install or select a JDK first"
	}
	target, err := shim.ShimTarget(shimPath)
	if err != nil {
		return false, fmt.Sprintf("invalid shim %s; select a JDK in jmanage installed to repair it", shimPath)
	}
	if _, err := os.Stat(target); err != nil {
		kind := "broken shim"
		if !platform.IsWindows(runtime.GOOS) {
			kind = "broken link"
		}
		return false, fmt.Sprintf("%s %s; select a JDK in jmanage installed to repair it", kind, shimPath)
	}
	found, err := exec.LookPath(tool)
	if err != nil && !errors.Is(err, exec.ErrDot) {
		return false, fmt.Sprintf("not executable (%s)", shimPath)
	}
	if !sameFile(found, shimPath) {
		return false, fmt.Sprintf("shadowed by %s; put %s earlier in PATH", found, shimsDir)
	}
	return true, "used"
}

func doctorIcon(success bool) string {
	if success {
		return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("2")).Render("✓")
	}
	return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("1")).Render("✗")
}

func pathContains(directory, pathValue string) bool {
	want := canonicalPath(directory)
	for _, entry := range filepath.SplitList(pathValue) {
		if entry != "" && canonicalPath(entry) == want {
			return true
		}
	}
	return false
}

func canonicalPath(path string) string {
	if absolute, err := filepath.Abs(path); err == nil {
		path = absolute
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	path = filepath.Clean(path)
	if platform.IsWindows(runtime.GOOS) {
		path = strings.ToLower(path)
	}
	return path
}
