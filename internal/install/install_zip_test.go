package install

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"jmanage/internal/feed"
	"jmanage/internal/versions"
)

func TestServiceInstallsZipWindowsPackage(t *testing.T) {
	archive := buildZip(t, []zipTestEntry{
		{name: "jdk-21/bin/java.exe", body: "java", mode: 0o755},
		{name: "jdk-21/bin/javac.exe", body: "javac", mode: 0o755},
	})
	checksum := sha256.Sum256(archive)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(archive)
	}))
	defer server.Close()

	stateDir := t.TempDir()
	installDir := t.TempDir()
	store := &versions.Store{
		InstallDir:  installDir,
		MetadataDir: filepath.Join(stateDir, "installs"),
		CurrentPath: filepath.Join(stateDir, "current"),
	}
	service := &Service{
		Store:    store,
		Platform: feed.Platform{OS: "windows", Arch: "x86_64"},
		Client:   server.Client(),
		StateDir: stateDir,
	}
	offer := feed.Offer{
		JDK: feed.JDK{Vendor: "Oracle", Product: "OpenJDK", VersionMajor: 21, Version: "21.0.2", SuggestedSDKName: "openjdk-21"},
		Package: feed.Package{
			OS: "windows", Arch: "x86_64", Version: "21.0.2", URL: server.URL,
			PackageType: "zip", PackageRootPrefix: "jdk-21", ArchiveFileName: "jdk.zip",
			InstallFolderName: "openjdk-21", SHA256: hex.EncodeToString(checksum[:]),
		},
	}
	result, err := service.Install(context.Background(), offer, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(installDir, result.Metadata.Name, "bin", "java.exe")); err != nil {
		t.Fatalf("installed java.exe: %v", err)
	}
	if _, err := store.Get(result.Metadata.Name); err != nil {
		t.Fatalf("saved metadata: %v", err)
	}
}
