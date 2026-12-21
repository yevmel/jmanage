package feed

import (
	"strings"
	"testing"
)

func TestCompatibleAndResolve(t *testing.T) {
	feed := &Feed{JDKs: []JDK{
		{
			VersionMajor: 17, Version: "17.0.1", SuggestedSDKName: "openjdk-17", SharedIndexAliases: []string{"17"},
			Packages: []Package{
				{OS: "macOS", Arch: "aarch64", Version: "17.0.1", URL: "https://example.test/17.0.1", InstallFolderName: "openjdk-17.0.1"},
			},
		},
		{
			VersionMajor: 17, Version: "17.0.10", SuggestedSDKName: "openjdk-17", SharedIndexAliases: []string{"17"},
			Packages: []Package{
				{OS: "macOS", Arch: "aarch64", Version: "17.0.10", URL: "https://example.test/17.0.10", InstallFolderName: "openjdk-17.0.10"},
				{OS: "linux", Arch: "aarch64", Version: "17.0.10", URL: "https://example.test/linux", InstallFolderName: "openjdk-17.0.10"},
			},
		},
		{
			VersionMajor: 21, Version: "21.0.2", SuggestedSDKName: "openjdk-21",
			Packages: []Package{
				{OS: "macOS", Arch: "x86_64", Version: "21.0.2", URL: "https://example.test/21"},
			},
		},
	}}
	platform := Platform{OS: "macOS", Arch: "aarch64"}
	offers := Compatible(feed, platform)
	if len(offers) != 2 {
		t.Fatalf("compatible offers = %d, want 2", len(offers))
	}
	if got := offerVersion(offers[0]); got != "17.0.10" {
		t.Fatalf("newest version = %q", got)
	}
	resolved, err := Resolve(feed, "17", platform)
	if err != nil {
		t.Fatal(err)
	}
	if got := offerVersion(resolved); got != "17.0.10" {
		t.Fatalf("alias resolved to %q", got)
	}
	resolved, err = Resolve(feed, "17.0.1", platform)
	if err != nil {
		t.Fatal(err)
	}
	if got := offerVersion(resolved); got != "17.0.1" {
		t.Fatalf("exact version resolved to %q", got)
	}
}

func TestResolveRejectsAmbiguousVendorQueries(t *testing.T) {
	feed := &Feed{JDKs: []JDK{
		{Vendor: "Oracle", Product: "OpenJDK", VersionMajor: 21, Version: "21.0.2", SuggestedSDKName: "openjdk-21", SharedIndexAliases: []string{"21"}, Packages: []Package{{OS: "macOS", Arch: "aarch64", Version: "21.0.2", URL: "https://example.test/oracle", InstallFolderName: "openjdk-21.0.2"}}},
		{Vendor: "Eclipse", Product: "Temurin", VersionMajor: 21, Version: "21.0.2", SuggestedSDKName: "temurin-21", SharedIndexAliases: []string{"21"}, Packages: []Package{{OS: "macOS", Arch: "aarch64", Version: "21.0.2", URL: "https://example.test/temurin", InstallFolderName: "temurin-21.0.2"}}},
	}}
	platform := Platform{OS: "macOS", Arch: "aarch64"}
	for _, query := range []string{"21", "21.0.2"} {
		if _, err := Resolve(feed, query, platform); err == nil || !strings.Contains(err.Error(), "ambiguous") {
			t.Errorf("Resolve(%q) error = %v, want ambiguity", query, err)
		}
	}
	resolved, err := Resolve(feed, "openjdk-21", platform)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.JDK.Vendor != "Oracle" {
		t.Fatalf("suggested name resolved to %q", resolved.JDK.Vendor)
	}
}

func TestCompareVersionsUsesNumericComponents(t *testing.T) {
	if CompareVersions("17.0.10", "17.0.9") <= 0 {
		t.Fatal("17.0.10 should be newer than 17.0.9")
	}
	if CompareVersions("21.0.1", "21.0.1") != 0 {
		t.Fatal("identical versions should compare equally")
	}
}

func TestPlatformFor(t *testing.T) {
	platform, err := PlatformFor("darwin", "arm64")
	if err != nil {
		t.Fatal(err)
	}
	if platform != (Platform{OS: "macOS", Arch: "aarch64"}) {
		t.Fatalf("platform = %#v", platform)
	}
	if _, err := PlatformFor("windows", "amd64"); err == nil {
		t.Fatal("expected unsupported OS error")
	}
}
