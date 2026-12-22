// Package versions manages tool-installed JDK metadata and selection state.
package versions

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"jmanage/internal/feed"
	"jmanage/internal/platform"
)

// ErrNoCurrent indicates that no JDK has been selected.
var ErrNoCurrent = errors.New("no JDK selected")

// Metadata describes one tool-managed JDK installation.
type Metadata struct {
	Name             string    `json:"name"`
	Version          string    `json:"version"`
	VersionMajor     int       `json:"version_major"`
	Vendor           string    `json:"vendor"`
	Product          string    `json:"product"`
	SuggestedName    string    `json:"suggested_name"`
	Aliases          []string  `json:"aliases"`
	JavaHomeRelative string    `json:"java_home_relative"`
	InstalledAt      time.Time `json:"installed_at"`
}

// Store persists installation metadata below a managed installation root.
type Store struct {
	InstallDir  string
	MetadataDir string
	CurrentPath string
}

// InstallPath returns a validated path below the installation root.
func (s *Store) InstallPath(name string) (string, error) {
	if err := validateName(name); err != nil {
		return "", err
	}
	if s.InstallDir == "" {
		return "", fmt.Errorf("installation directory must not be empty")
	}
	path := filepath.Join(s.InstallDir, name)
	rel, err := filepath.Rel(s.InstallDir, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("invalid installation path for %q", name)
	}
	return path, nil
}

// MetadataPath returns the metadata file for an installation name.
func (s *Store) MetadataPath(name string) (string, error) {
	if err := validateName(name); err != nil {
		return "", err
	}
	if s.MetadataDir == "" {
		return "", fmt.Errorf("metadata directory must not be empty")
	}
	return filepath.Join(s.MetadataDir, name+".json"), nil
}

// JavaHome resolves an installation's validated JAVA_HOME.
func (s *Store) JavaHome(metadata Metadata) (string, error) {
	installPath, err := s.InstallPath(metadata.Name)
	if err != nil {
		return "", err
	}
	rel := metadata.JavaHomeRelative
	if rel == "" || rel == "." {
		return installPath, nil
	}
	clean := filepath.Clean(rel)
	if filepath.IsAbs(clean) || platform.HasVolumeName(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("invalid JAVA_HOME relative path %q", rel)
	}
	return filepath.Join(installPath, clean), nil
}

// Save atomically stores metadata for an existing installation.
func (s *Store) Save(metadata Metadata) error {
	installPath, err := s.InstallPath(metadata.Name)
	if err != nil {
		return err
	}
	info, err := os.Stat(installPath)
	if err != nil {
		return fmt.Errorf("installation %q is not present: %w", metadata.Name, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("installation %q is not a directory", metadata.Name)
	}
	if _, err := s.JavaHome(metadata); err != nil {
		return err
	}
	path, err := s.MetadataPath(metadata.Name)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(metadata, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeFileAtomic(path, data, 0o644)
}

// Get returns metadata for an exact installation name.
func (s *Store) Get(name string) (Metadata, error) {
	path, err := s.MetadataPath(name)
	if err != nil {
		return Metadata{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Metadata{}, err
	}
	var metadata Metadata
	if err := json.Unmarshal(data, &metadata); err != nil {
		return Metadata{}, fmt.Errorf("parse %s: %w", path, err)
	}
	if metadata.Name != name {
		return Metadata{}, fmt.Errorf("metadata name %q does not match %q", metadata.Name, name)
	}
	installPath, err := s.InstallPath(name)
	if err != nil {
		return Metadata{}, err
	}
	info, err := os.Stat(installPath)
	if err != nil {
		return Metadata{}, err
	}
	if !info.IsDir() {
		return Metadata{}, fmt.Errorf("installation %q is not a directory", name)
	}
	if _, err := s.JavaHome(metadata); err != nil {
		return Metadata{}, err
	}
	return metadata, nil
}

// List returns all valid installed-JDK records, newest first.
func (s *Store) List() ([]Metadata, error) {
	entries, err := os.ReadDir(s.MetadataDir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var installed []Metadata
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ".json")
		metadata, err := s.Get(name)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("load installed JDK %q: %w", name, err)
		}
		installed = append(installed, metadata)
	}
	sort.Slice(installed, func(i, j int) bool {
		if cmp := feed.CompareVersions(installed[i].Version, installed[j].Version); cmp != 0 {
			return cmp > 0
		}
		return installed[i].Name < installed[j].Name
	})
	return installed, nil
}

// InstallCheck is the result of verifying one recorded installation.
type InstallCheck struct {
	Name         string
	MetadataPath string
	Err          error
}

// Check verifies that every recorded installation still exists on disk.
// Unlike List, it also reports missing and unreadable installations.
func (s *Store) Check() ([]InstallCheck, error) {
	entries, err := os.ReadDir(s.MetadataDir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var checks []InstallCheck
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ".json")
		checks = append(checks, InstallCheck{
			Name:         name,
			MetadataPath: filepath.Join(s.MetadataDir, entry.Name()),
			Err:          s.checkInstallation(name),
		})
	}
	return checks, nil
}

func (s *Store) checkInstallation(name string) error {
	metadata, err := s.Get(name)
	if err != nil {
		return err
	}
	javaHome, err := s.JavaHome(metadata)
	if err != nil {
		return err
	}
	_, err = os.Stat(javaHome)
	return err
}

// Resolve returns an installation name, suggested SDK line, exact version, or alias.
func (s *Store) Resolve(query string) (Metadata, error) {
	installed, err := s.List()
	if err != nil {
		return Metadata{}, err
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return Metadata{}, fmt.Errorf("JDK version must not be empty")
	}
	for _, metadata := range installed {
		if query == metadata.Name || query == strings.TrimSuffix(metadata.Name, ".jdk") {
			return metadata, nil
		}
	}
	var suggested []Metadata
	for _, metadata := range installed {
		if strings.EqualFold(query, metadata.SuggestedName) {
			suggested = append(suggested, metadata)
		}
	}
	if len(suggested) > 0 {
		return suggested[0], nil
	}
	var exact []Metadata
	for _, metadata := range installed {
		if query == metadata.Version {
			exact = append(exact, metadata)
		}
	}
	if len(exact) > 0 {
		return uniqueInstalledLine(query, exact)
	}
	var matches []Metadata
	for _, metadata := range installed {
		matched := strconv.Itoa(metadata.VersionMajor) == query
		for _, alias := range metadata.Aliases {
			if strings.EqualFold(query, alias) {
				matched = true
				break
			}
		}
		if matched {
			matches = append(matches, metadata)
		}
	}
	if len(matches) == 0 {
		return Metadata{}, fmt.Errorf("no installed JDK matching %q", query)
	}
	return uniqueInstalledLine(query, matches)
}

func uniqueInstalledLine(query string, installed []Metadata) (Metadata, error) {
	first := installed[0]
	key := installedLineKey(first)
	var options []string
	for _, metadata := range installed[1:] {
		if installedLineKey(metadata) != key && len(options) < 5 {
			options = append(options, metadata.Name)
		}
	}
	if len(options) > 0 {
		return Metadata{}, fmt.Errorf("installed JDK query %q is ambiguous; use an installation name from jmanage installed (%s)", query, strings.Join(options, ", "))
	}
	return first, nil
}

func installedLineKey(metadata Metadata) string {
	if metadata.SuggestedName != "" {
		return "name:" + strings.ToLower(metadata.SuggestedName)
	}
	return "vendor:" + strings.ToLower(metadata.Vendor) + "\x00product:" + strings.ToLower(metadata.Product)
}

// Current returns the selected installation.
func (s *Store) Current() (Metadata, error) {
	data, err := os.ReadFile(s.CurrentPath)
	if os.IsNotExist(err) {
		return Metadata{}, ErrNoCurrent
	}
	if err != nil {
		return Metadata{}, err
	}
	name := strings.TrimSpace(string(data))
	if name == "" {
		return Metadata{}, ErrNoCurrent
	}
	metadata, err := s.Get(name)
	if err != nil {
		return Metadata{}, fmt.Errorf("current JDK %q: %w", name, err)
	}
	return metadata, nil
}

// SetCurrent atomically selects an installed JDK.
func (s *Store) SetCurrent(name string) error {
	if _, err := s.Get(name); err != nil {
		return err
	}
	return writeFileAtomic(s.CurrentPath, []byte(name+"\n"), 0o644)
}

// Remove uninstalls a resolved JDK and clears it from current state if needed.
func (s *Store) Remove(query string) (Metadata, error) {
	metadata, err := s.Resolve(query)
	if err != nil {
		return Metadata{}, err
	}
	installPath, err := s.InstallPath(metadata.Name)
	if err != nil {
		return Metadata{}, err
	}
	if err := RemoveTree(installPath); err != nil {
		return Metadata{}, err
	}
	metadataPath, err := s.MetadataPath(metadata.Name)
	if err != nil {
		return Metadata{}, err
	}
	if err := os.Remove(metadataPath); err != nil && !os.IsNotExist(err) {
		return Metadata{}, err
	}
	if err := s.clearCurrent(metadata.Name); err != nil {
		return Metadata{}, err
	}
	return metadata, nil
}

// RemoveTree deletes path, including directories that lack write permission.
func RemoveTree(path string) error {
	if err := os.RemoveAll(path); err == nil {
		return nil
	}
	// Best effort: the final RemoveAll reports whatever is still undeletable.
	_ = filepath.WalkDir(path, func(entry string, info os.DirEntry, err error) error {
		if err == nil && info.IsDir() {
			_ = os.Chmod(entry, 0o700)
		}
		return nil
	})
	return os.RemoveAll(path)
}

func (s *Store) clearCurrent(name string) error {
	data, err := os.ReadFile(s.CurrentPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(data)) != name {
		return nil
	}
	if err := os.Remove(s.CurrentPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func validateName(name string) error {
	if name == "" || name != strings.TrimSpace(name) || name == "." || name == ".." {
		return fmt.Errorf("invalid JDK installation name %q", name)
	}
	if filepath.Base(name) != name || platform.HasVolumeName(name) || strings.ContainsAny(name, "/\\") || strings.ContainsRune(name, '\x00') {
		return fmt.Errorf("invalid JDK installation name %q", name)
	}
	return nil
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".jmanage-state-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, mode); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
