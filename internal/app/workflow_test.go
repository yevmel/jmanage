package app

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"jmanage/internal/config"
	"jmanage/internal/feed"
	"jmanage/internal/ui"
	"jmanage/internal/versions"
)

func TestCommandWorkflowEndToEnd(t *testing.T) {
	fixture := newWorkflowFixture(t, "")
	code, stdout, stderr := runWorkflowCommand(t, "available")
	if code != 0 || !strings.Contains(stdout, "21.0.2") {
		t.Fatalf("available code = %d, output = %q", code, stdout)
	}
	if strings.Contains(stdout, "Loading") || !strings.Contains(stderr, "Loading available JDKs") {
		t.Fatalf("status text is not on stderr: stdout = %q, stderr = %q", stdout, stderr)
	}
	result := runOfferSelection(t, fixture, "enter")
	if result.err != nil || !strings.Contains(result.stdout, "Installed "+fixture.expectedName) {
		t.Fatalf("Enter install: stdout = %q, stderr = %q, err = %v", result.stdout, result.stderr, result.err)
	}
	if !strings.Contains(result.stdout, "Current JDK set to "+fixture.expectedName) {
		t.Fatalf("first install was not selected: %q", result.stdout)
	}
	assertFileContents(t, fixture.cfg.CurrentPath(), fixture.expectedName+"\n")
	javaPath := testToolPath(filepath.Join(fixture.cfg.InstallDir, fixture.expectedName, "Contents", "Home"), "java")
	if _, err := os.Stat(javaPath); err != nil {
		t.Fatalf("installed java: %v", err)
	}
	for _, tool := range []string{"java", "javac"} {
		assertTestShim(t, testShimPath(fixture.cfg.ShimsDir, tool))
	}
	code, stdout, _ = runWorkflowCommand(t, "installed")
	if code != 0 || !strings.Contains(stdout, fixture.expectedName) {
		t.Fatalf("installed code = %d, output = %q", code, stdout)
	}
	store := &versions.Store{InstallDir: fixture.cfg.InstallDir, MetadataDir: fixture.cfg.MetadataDir(), CurrentPath: fixture.cfg.CurrentPath()}
	result = runInstalledSelection(t, fixture.cfg, store, "enter")
	if result.err != nil || !strings.Contains(result.stdout, "Current JDK set to "+fixture.expectedName) {
		t.Fatalf("Enter selection: stdout = %q, stderr = %q, err = %v", result.stdout, result.stderr, result.err)
	}
	currentPath := fixture.cfg.CurrentPath()
	currentBefore, err := os.ReadFile(currentPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(currentBefore)) != fixture.expectedName {
		t.Fatalf("current = %q", currentBefore)
	}
	javaHome := filepath.Join(fixture.cfg.InstallDir, fixture.expectedName, "Contents", "Home")
	t.Setenv("PATH", fixture.cfg.ShimsDir)
	t.Setenv("JAVA_HOME", javaHome)
	code, stdout, _ = runWorkflowCommand(t, "doctor")
	if code != 0 || !strings.Contains(stdout, "✓ Shims directory in PATH: yes") {
		t.Fatalf("doctor code = %d, output = %q", code, stdout)
	}

	result = runOfferSelection(t, fixture, "enter")
	if result.err == nil || !strings.Contains(result.err.Error(), "already installed") {
		t.Fatalf("duplicate Enter error = %v", result.err)
	}
	assertFileContents(t, currentPath, string(currentBefore))
	if fixture.archiveRequests.Load() != 1 {
		t.Fatalf("archive requests after duplicate = %d", fixture.archiveRequests.Load())
	}
	code, _, _ = runWorkflowCommand(t, "version", "21")
	if code != 2 {
		t.Fatalf("removed version command code = %d", code)
	}
	assertFileContents(t, currentPath, string(currentBefore))
	if _, err := os.Stat(javaPath); err != nil {
		t.Fatalf("failed commands affected installation: %v", err)
	}

	result = runInstalledSelection(t, fixture.cfg, store, "delete")
	if result.err != nil || !strings.Contains(result.stdout, "Uninstalled "+fixture.expectedName) {
		t.Fatalf("Del uninstall: stdout = %q, stderr = %q, err = %v", result.stdout, result.stderr, result.err)
	}
	if _, err := os.Stat(filepath.Join(fixture.cfg.InstallDir, fixture.expectedName)); !os.IsNotExist(err) {
		t.Fatalf("installation remains: %v", err)
	}
	if _, err := os.Stat(currentPath); !os.IsNotExist(err) {
		t.Fatalf("current file remains: %v", err)
	}
	code, stdout, _ = runWorkflowCommand(t, "installed")
	if code != 0 || !strings.Contains(stdout, "No JDKs installed") {
		t.Fatalf("final installed code = %d, output = %q", code, stdout)
	}
}

func TestInstallFailureLeavesNoPartialState(t *testing.T) {
	fixture := newWorkflowFixture(t, strings.Repeat("0", 64))
	result := runOfferSelection(t, fixture, "enter")
	if result.err == nil || !strings.Contains(result.err.Error(), "SHA-256 mismatch") {
		t.Fatalf("install error = %v", result.err)
	}
	if _, err := os.Stat(filepath.Join(fixture.cfg.InstallDir, fixture.expectedName)); !os.IsNotExist(err) {
		t.Fatalf("partial installation remains: %v", err)
	}
	store := &versions.Store{InstallDir: fixture.cfg.InstallDir, MetadataDir: fixture.cfg.MetadataDir(), CurrentPath: fixture.cfg.CurrentPath()}
	installed, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(installed) != 0 {
		t.Fatalf("metadata remains: %#v", installed)
	}
	if _, err := os.Stat(fixture.cfg.CurrentPath()); !os.IsNotExist(err) {
		t.Fatalf("current file remains: %v", err)
	}
	matches, err := filepath.Glob(filepath.Join(fixture.cfg.StateDir, ".jmanage-download-*"))
	if err != nil || len(matches) != 0 {
		t.Fatalf("download files remain: %v, %v", matches, err)
	}
}

func TestInstallKeepsExistingSelection(t *testing.T) {
	fixture := newWorkflowFixture(t, "")
	existing := saveTestJDK(t, fixture.cfg, "openjdk-17.0.1.jdk", "17.0.1", 17)
	store := &versions.Store{InstallDir: fixture.cfg.InstallDir, MetadataDir: fixture.cfg.MetadataDir(), CurrentPath: fixture.cfg.CurrentPath()}
	if err := store.SetCurrent(existing.Name); err != nil {
		t.Fatal(err)
	}
	result := runOfferSelection(t, fixture, "enter")
	if result.err != nil || strings.Contains(result.stdout, "Current JDK") {
		t.Fatalf("stdout = %q, err = %v", result.stdout, result.err)
	}
	assertFileContents(t, fixture.cfg.CurrentPath(), existing.Name+"\n")
}

type workflowFixture struct {
	cfg             config.Config
	server          *httptest.Server
	expectedName    string
	offer           feed.Offer
	archiveRequests atomic.Int32
}

func newWorkflowFixture(t *testing.T, checksum string) *workflowFixture {
	t.Helper()
	archive := workflowArchive(t)
	if checksum == "" {
		sum := sha256.Sum256(archive)
		checksum = hex.EncodeToString(sum[:])
	}
	platform, err := feed.CurrentPlatform()
	if err != nil {
		t.Fatal(err)
	}
	expectedName := "openjdk-21.0.2"
	if platform.OS == "macOS" {
		expectedName += ".jdk"
	}
	fixture := &workflowFixture{cfg: configureTestDirs(t), expectedName: expectedName}
	fixture.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed":
			response := feed.Feed{JDKs: []feed.JDK{{
				Vendor: "Oracle", Product: "OpenJDK", VersionMajor: 21, Version: "21.0.2", SuggestedSDKName: "openjdk-21", SharedIndexAliases: []string{"21", "openjdk-21"},
				Packages: []feed.Package{{
					OS: platform.OS, Arch: platform.Arch, Version: "21.0.2", URL: fixture.server.URL + "/jdk.tar.gz", PackageType: "targz",
					PackageRootPrefix: "jdk-21.0.2.jdk", PackageToJavaHomePrefix: "Contents/Home", ArchiveFileName: "jdk.tar.gz",
					InstallFolderName: "openjdk-21.0.2", ArchiveSize: int64(len(archive)), SHA256: checksum,
				}},
			}}}
			_ = json.NewEncoder(w).Encode(response)
		case "/jdk.tar.gz":
			fixture.archiveRequests.Add(1)
			w.Header().Set("Content-Length", fmt.Sprint(len(archive)))
			_, _ = w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(fixture.server.Close)
	t.Setenv(config.FeedURLEnv, fixture.server.URL+"/feed")
	cache := &feed.Cache{URL: fixture.server.URL + "/feed", Path: fixture.cfg.CachePath(), Client: fixture.server.Client()}
	feedResult, err := cache.Get(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	offers := feed.Compatible(feedResult.Feed, platform)
	if len(offers) != 1 {
		t.Fatalf("compatible offers = %d, want 1", len(offers))
	}
	fixture.offer = offers[0]
	return fixture
}

type actionResult struct {
	stdout string
	stderr string
	err    error
}

func runOfferSelection(t *testing.T, fixture *workflowFixture, action string) actionResult {
	t.Helper()
	items, options := makeOfferList([]feed.Offer{fixture.offer})
	var stdout, stderr bytes.Buffer
	a := App{Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr}
	runner := func(ctx context.Context, input io.Reader, output io.Writer, gotItems []ui.ListItem, gotOptions ui.ListOptions) (ui.ListSelection, bool, error) {
		return ui.ListSelection{Item: gotItems[0], Action: action}, true, nil
	}
	err := a.presentOffers(context.Background(), fixture.cfg, "", items, options, true, runner)
	assertNoEscapes(t, stdout.String(), stderr.String())
	return actionResult{stdout: stdout.String(), stderr: stderr.String(), err: err}
}

func runInstalledSelection(t *testing.T, cfg config.Config, store *versions.Store, action string) actionResult {
	t.Helper()
	installed, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	currentName := ""
	data, _ := os.ReadFile(cfg.CurrentPath())
	currentName = strings.TrimSpace(string(data))
	items, options, err := makeInstalledList(store, installed, currentName)
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	a := App{Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr}
	runner := func(ctx context.Context, input io.Reader, output io.Writer, gotItems []ui.ListItem, gotOptions ui.ListOptions) (ui.ListSelection, bool, error) {
		return ui.ListSelection{Item: gotItems[0], Action: action}, true, nil
	}
	err = a.presentInstalled(context.Background(), cfg, store, items, options, true, runner)
	assertNoEscapes(t, stdout.String(), stderr.String())
	return actionResult{stdout: stdout.String(), stderr: stderr.String(), err: err}
}

func runWorkflowCommand(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), args, strings.NewReader(""), &stdout, &stderr)
	assertNoEscapes(t, stdout.String(), stderr.String())
	return code, stdout.String(), stderr.String()
}

func assertNoEscapes(t *testing.T, stdout, stderr string) {
	t.Helper()
	if strings.Contains(stdout, "\x1b") || strings.Contains(stderr, "\x1b") {
		t.Fatalf("terminal escapes in stdout = %q, stderr = %q", stdout, stderr)
	}
}

func assertFileContents(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != want {
		t.Fatalf("%s = %q, want %q", path, data, want)
	}
}

func workflowArchive(t *testing.T) []byte {
	t.Helper()
	var buffer bytes.Buffer
	gzipWriter := gzip.NewWriter(&buffer)
	tarWriter := tar.NewWriter(gzipWriter)
	files := []struct {
		name string
		body string
		mode int64
	}{
		{name: "jdk-21.0.2.jdk/Contents/Home/bin/java", body: "#!/bin/sh\necho fake-java\n", mode: 0o755},
		{name: "jdk-21.0.2.jdk/Contents/Home/bin/java.exe", body: "fake-java-windows\n", mode: 0o755},
		{name: "jdk-21.0.2.jdk/Contents/Home/bin/javac", body: "#!/bin/sh\necho fake-javac\n", mode: 0o755},
		{name: "jdk-21.0.2.jdk/Contents/Home/bin/javac.exe", body: "fake-javac-windows\n", mode: 0o755},
		{name: "jdk-21.0.2.jdk/Contents/Home/release", body: "JAVA_VERSION=\"21.0.2\"\n", mode: 0o644},
	}
	for _, file := range files {
		header := &tar.Header{Name: file.name, Typeflag: tar.TypeReg, Mode: file.mode, Size: int64(len(file.body))}
		if err := tarWriter.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if _, err := tarWriter.Write([]byte(file.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
