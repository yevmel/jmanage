// Package install downloads, verifies, and installs JDK archives.
package install

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"jmanage/internal/feed"
	"jmanage/internal/platform"
	"jmanage/internal/progress"
	"jmanage/internal/versions"
)

// Service coordinates feed resolution and JDK installation.
type Service struct {
	Store    *versions.Store
	Platform feed.Platform
	Client   *http.Client
	StateDir string
	Now      func() time.Time
}

// Result describes a completed installation.
type Result struct {
	Metadata versions.Metadata
}

// Install installs a selected feed offer.
func (s *Service) Install(ctx context.Context, offer feed.Offer, reporter progress.Reporter) (Result, error) {
	if s.Store == nil {
		return Result{}, fmt.Errorf("install service is not configured")
	}
	if offer.Package.PackageType != "targz" && offer.Package.PackageType != "zip" {
		return Result{}, fmt.Errorf("unsupported package type %q for %s", offer.Package.PackageType, offer.Package.ArchiveFileName)
	}
	name, err := installationName(offer, s.Platform)
	if err != nil {
		return Result{}, err
	}
	finalPath, err := s.Store.InstallPath(name)
	if err != nil {
		return Result{}, err
	}
	if _, err := os.Stat(finalPath); err == nil {
		return Result{}, fmt.Errorf("JDK %q is already installed", name)
	} else if !os.IsNotExist(err) {
		return Result{}, err
	}
	metadataPath, err := s.Store.MetadataPath(name)
	if err != nil {
		return Result{}, err
	}
	if _, err := os.Stat(metadataPath); err == nil {
		return Result{}, fmt.Errorf("JDK %q already has installation metadata", name)
	} else if !os.IsNotExist(err) {
		return Result{}, err
	}
	javaHomeRelative, err := cleanRelativePrefix(offer.Package.PackageToJavaHomePrefix)
	if err != nil {
		return Result{}, err
	}

	archivePath, err := s.download(ctx, offer.Package, reporter)
	if err != nil {
		return Result{}, err
	}
	defer os.Remove(archivePath)
	if err := os.MkdirAll(s.Store.InstallDir, 0o755); err != nil {
		return Result{}, err
	}
	stagingPath, err := os.MkdirTemp(s.Store.InstallDir, ".jmanage-install-*")
	if err != nil {
		return Result{}, err
	}
	renamed := false
	defer func() {
		if !renamed {
			versions.RemoveTree(stagingPath)
		}
	}()
	progress.Send(reporter, progress.Snapshot{Phase: "Extracting JDK"})
	extract := extractTarGz
	if offer.Package.PackageType == "zip" {
		extract = extractZip
	}
	if err := extract(ctx, archivePath, stagingPath, offer.Package.PackageRootPrefix); err != nil {
		return Result{}, err
	}
	if err := os.Chmod(stagingPath, 0o755); err != nil {
		return Result{}, err
	}
	javaHome := stagingPath
	if javaHomeRelative != "" {
		javaHome = filepath.Join(stagingPath, javaHomeRelative)
	}
	if err := validateJavaHomeForOS(javaHome, s.Platform.OS); err != nil {
		return Result{}, err
	}
	if err := os.Rename(stagingPath, finalPath); err != nil {
		return Result{}, err
	}
	renamed = true

	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	metadata := versions.Metadata{
		Name:             name,
		Version:          packageVersion(offer),
		VersionMajor:     offer.JDK.VersionMajor,
		Vendor:           offer.JDK.Vendor,
		Product:          offer.JDK.Product,
		SuggestedName:    offer.JDK.SuggestedSDKName,
		Aliases:          append([]string(nil), offer.JDK.SharedIndexAliases...),
		JavaHomeRelative: javaHomeRelative,
		InstalledAt:      now().UTC(),
	}
	if err := s.Store.Save(metadata); err != nil {
		versions.RemoveTree(finalPath)
		return Result{}, err
	}
	progress.Send(reporter, progress.Snapshot{Phase: "Installation complete"})
	return Result{Metadata: metadata}, nil
}

func (s *Service) download(ctx context.Context, pkg feed.Package, reporter progress.Reporter) (string, error) {
	expected, err := hex.DecodeString(pkg.SHA256)
	if err != nil || len(expected) != sha256.Size {
		return "", fmt.Errorf("invalid SHA-256 checksum for %s", pkg.ArchiveFileName)
	}
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Minute}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pkg.URL, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s: %s", pkg.URL, resp.Status)
	}
	if err := os.MkdirAll(s.StateDir, 0o755); err != nil {
		return "", err
	}
	file, err := os.CreateTemp(s.StateDir, ".jmanage-download-*")
	if err != nil {
		return "", err
	}
	path := file.Name()
	succeeded := false
	defer func() {
		file.Close()
		if !succeeded {
			os.Remove(path)
		}
	}()
	total := resp.ContentLength
	if total <= 0 {
		total = pkg.ArchiveSize
	}
	progress.Send(reporter, progress.Snapshot{Phase: "Downloading JDK", Total: total})
	hash := sha256.New()
	buffer := make([]byte, 128*1024)
	var current int64
	for {
		n, readErr := resp.Body.Read(buffer)
		if n > 0 {
			if _, writeErr := file.Write(buffer[:n]); writeErr != nil {
				return "", writeErr
			}
			_, _ = hash.Write(buffer[:n])
			current += int64(n)
			progress.Send(reporter, progress.Snapshot{Phase: "Downloading JDK", Current: current, Total: total})
		}
		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			return "", readErr
		}
	}
	progress.Send(reporter, progress.Snapshot{Phase: "Verifying checksum", Current: current, Total: total})
	if !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), hex.EncodeToString(expected)) {
		return "", fmt.Errorf("SHA-256 mismatch for %s", pkg.ArchiveFileName)
	}
	if err := file.Sync(); err != nil {
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	succeeded = true
	return path, nil
}

func installationName(offer feed.Offer, platform feed.Platform) (string, error) {
	name := offer.Package.InstallFolderName
	if name == "" {
		name = offer.JDK.SuggestedSDKName + "-" + packageVersion(offer)
	}
	if platform.OS == "macOS" && !strings.HasSuffix(name, ".jdk") {
		name += ".jdk"
	}
	if name == "" || name == ".jdk" {
		return "", fmt.Errorf("feed package has no installation folder name")
	}
	return name, nil
}

func packageVersion(offer feed.Offer) string {
	if offer.Package.Version != "" {
		return offer.Package.Version
	}
	return offer.JDK.Version
}

func cleanRelativePrefix(prefix string) (string, error) {
	if prefix == "" || prefix == "." {
		return "", nil
	}
	clean := filepath.Clean(filepath.FromSlash(prefix))
	if filepath.IsAbs(clean) || platform.HasVolumeName(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("invalid archive relative path %q", prefix)
	}
	return clean, nil
}

func validateJavaHome(javaHome string) error {
	return validateJavaHomeForOS(javaHome, runtime.GOOS)
}

func validateJavaHomeForOS(javaHome, goos string) error {
	name := platform.ExecutableName(goos, "java")
	java := filepath.Join(javaHome, "bin", name)
	info, err := os.Stat(java)
	if err != nil {
		return fmt.Errorf("extracted JDK has no bin/%s: %w", name, err)
	}
	if !info.Mode().IsRegular() || (!platform.IsWindows(goos) && !platform.IsWindows(runtime.GOOS) && info.Mode().Perm()&0o111 == 0) {
		return fmt.Errorf("extracted bin/%s is not an executable file", name)
	}
	return nil
}
