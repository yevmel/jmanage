package install

import (
	"archive/tar"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"jmanage/internal/feed"
	"jmanage/internal/progress"
	"jmanage/internal/versions"
)

func TestServiceInstallsVerifiedJDK(t *testing.T) {
	fixture := newInstallFixture(t, "")
	var snapshots []progress.Snapshot
	result, err := fixture.service.Install(context.Background(), fixture.offer, progress.ReporterFunc(func(snapshot progress.Snapshot) {
		snapshots = append(snapshots, snapshot)
	}))
	if err != nil {
		t.Fatal(err)
	}
	if result.Metadata.Name != "openjdk-21.0.2.jdk" {
		t.Fatalf("installation name = %q", result.Metadata.Name)
	}
	javaPath := filepath.Join(fixture.installDir, result.Metadata.Name, "Contents", "Home", "bin", "java")
	data, err := os.ReadFile(javaPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "#!/bin/sh\n" {
		t.Fatalf("java contents = %q", data)
	}
	metadata, err := fixture.store.Get(result.Metadata.Name)
	if err != nil {
		t.Fatal(err)
	}
	javaHome, err := fixture.store.JavaHome(metadata)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(filepath.Dir(javaPath)) != javaHome {
		t.Fatalf("JAVA_HOME = %q, java = %q", javaHome, javaPath)
	}
	if !metadata.InstalledAt.Equal(fixture.now) {
		t.Fatalf("InstalledAt = %s", metadata.InstalledAt)
	}
	if len(snapshots) == 0 || snapshots[0].Phase == "" {
		t.Fatal("no progress snapshots reported")
	}
	if _, err := fixture.service.Install(context.Background(), fixture.offer, nil); err == nil || !strings.Contains(err.Error(), "already installed") {
		t.Fatalf("second install error = %v", err)
	}
	if fixture.archiveRequests.Load() != 1 {
		t.Fatalf("archive requests = %d, want 1", fixture.archiveRequests.Load())
	}
}

func TestChecksumMismatchLeavesNoInstallationOrDownload(t *testing.T) {
	fixture := newInstallFixture(t, strings.Repeat("0", 64))
	_, err := fixture.service.Install(context.Background(), fixture.offer, nil)
	if err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Fatalf("error = %v", err)
	}
	assertDirectoryEmptyOrMissing(t, fixture.installDir)
	matches, globErr := filepath.Glob(filepath.Join(fixture.stateDir, ".jmanage-download-*"))
	if globErr != nil || len(matches) != 0 {
		t.Fatalf("downloads remain: %v, %v", matches, globErr)
	}
	installed, listErr := fixture.store.List()
	if listErr != nil {
		t.Fatal(listErr)
	}
	if len(installed) != 0 {
		t.Fatalf("metadata remains: %#v", installed)
	}
}

func TestInstallHonorsCanceledContext(t *testing.T) {
	fixture := newInstallFixture(t, "")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := fixture.service.Install(ctx, fixture.offer, nil); err == nil {
		t.Fatal("expected cancellation error")
	}
	assertDirectoryEmptyOrMissing(t, fixture.installDir)
}

type installFixture struct {
	service         *Service
	store           *versions.Store
	offer           feed.Offer
	installDir      string
	stateDir        string
	now             time.Time
	archiveRequests atomic.Int32
}

func newInstallFixture(t *testing.T, checksum string) *installFixture {
	t.Helper()
	archive := buildTarGz(t, []testTarEntry{
		{name: "jdk-21.0.2.jdk/Contents/Home/bin/java", body: "#!/bin/sh\n", typeflag: tar.TypeReg, mode: 0o755},
		{name: "jdk-21.0.2.jdk/Contents/Home/release", body: "JAVA_VERSION=\"21.0.2\"\n", typeflag: tar.TypeReg, mode: 0o644},
	})
	if checksum == "" {
		sum := sha256.Sum256(archive)
		checksum = hex.EncodeToString(sum[:])
	}
	stateDir := t.TempDir()
	installDir := filepath.Join(t.TempDir(), "JavaVirtualMachines")
	fixture := &installFixture{installDir: installDir, stateDir: stateDir, now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed":
			response := feed.Feed{JDKs: []feed.JDK{{
				Vendor: "Oracle", Product: "OpenJDK", VersionMajor: 21, Version: "21.0.2", SuggestedSDKName: "openjdk-21", SharedIndexAliases: []string{"21", "openjdk-21"},
				Packages: []feed.Package{{
					OS: "macOS", Arch: "aarch64", Version: "21.0.2", URL: server.URL + "/jdk.tar.gz", PackageType: "targz",
					PackageRootPrefix: "jdk-21.0.2.jdk", PackageToJavaHomePrefix: "Contents/Home", ArchiveFileName: "jdk.tar.gz",
					InstallFolderName: "openjdk-21.0.2", ArchiveSize: int64(len(archive)), SHA256: checksum,
				}},
			}}}
			if err := json.NewEncoder(w).Encode(response); err != nil {
				panic(err)
			}
		case "/jdk.tar.gz":
			fixture.archiveRequests.Add(1)
			w.Header().Set("Content-Length", fmt.Sprint(len(archive)))
			_, _ = w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	fixture.store = &versions.Store{InstallDir: installDir, MetadataDir: filepath.Join(stateDir, "installs"), CurrentPath: filepath.Join(stateDir, "current")}
	platform := feed.Platform{OS: "macOS", Arch: "aarch64"}
	cache := &feed.Cache{URL: server.URL + "/feed", Path: filepath.Join(stateDir, "jdks.json"), Client: server.Client()}
	feedResult, err := cache.Get(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	offers := feed.Compatible(feedResult.Feed, platform)
	if len(offers) != 1 {
		t.Fatalf("compatible offers = %d, want 1", len(offers))
	}
	fixture.offer = offers[0]
	fixture.service = &Service{
		Store:    fixture.store,
		Platform: platform,
		Client:   server.Client(),
		StateDir: stateDir,
		Now:      func() time.Time { return fixture.now },
	}
	return fixture
}

func assertDirectoryEmptyOrMissing(t *testing.T, path string) {
	t.Helper()
	entries, err := os.ReadDir(path)
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("directory %s contains %d entries", path, len(entries))
	}
}
