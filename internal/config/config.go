// Package config resolves jmanage's filesystem and feed settings.
package config

import (
	"os"
	"path/filepath"
	"runtime"

	"jmanage/internal/feed"
)

const (
	StateDirEnv   = "JMANAGE_STATE_DIR"
	InstallDirEnv = "JMANAGE_INSTALL_DIR"
	ShimsDirEnv   = "JMANAGE_SHIMS_DIR"
	FeedURLEnv    = "JMANAGE_FEED_URL"
)

// Config contains all environment-dependent settings.
type Config struct {
	StateDir   string
	InstallDir string
	ShimsDir   string
	FeedURL    string
	Platform   feed.Platform
}

// Load resolves configuration from the environment and user home directory.
func Load() (Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Config{}, err
	}
	platform, err := feed.CurrentPlatform()
	if err != nil {
		return Config{}, err
	}
	stateDir := environmentOr(StateDirEnv, filepath.Join(home, ".jmanage"))
	defaultInstallDir := filepath.Join(stateDir, "jdks")
	if runtime.GOOS == "darwin" {
		defaultInstallDir = filepath.Join(home, "Library", "Java", "JavaVirtualMachines")
	}
	return Config{
		StateDir:   stateDir,
		InstallDir: environmentOr(InstallDirEnv, defaultInstallDir),
		ShimsDir:   environmentOr(ShimsDirEnv, filepath.Join(stateDir, "shims")),
		FeedURL:    environmentOr(FeedURLEnv, feed.DefaultURL),
		Platform:   platform,
	}, nil
}

// CachePath returns the JetBrains feed cache location.
func (c Config) CachePath() string {
	return filepath.Join(c.StateDir, "jdks.json")
}

// CurrentPath returns the current-selection file location.
func (c Config) CurrentPath() string {
	return filepath.Join(c.StateDir, "current")
}

// MetadataDir returns the installed-JDK metadata directory.
func (c Config) MetadataDir() string {
	return filepath.Join(c.StateDir, "installs")
}

func environmentOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
