package feed

import (
	"testing"
)

func TestCompatible(t *testing.T) {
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
	tests := []struct {
		goos, goarch string
		want         Platform
	}{
		{goos: "darwin", goarch: "arm64", want: Platform{OS: "macOS", Arch: "aarch64"}},
		{goos: "linux", goarch: "amd64", want: Platform{OS: "linux", Arch: "x86_64"}},
		{goos: "windows", goarch: "amd64", want: Platform{OS: "windows", Arch: "x86_64"}},
		{goos: "windows", goarch: "arm64", want: Platform{OS: "windows", Arch: "aarch64"}},
	}
	for _, test := range tests {
		got, err := PlatformFor(test.goos, test.goarch)
		if err != nil {
			t.Errorf("PlatformFor(%q, %q): %v", test.goos, test.goarch, err)
			continue
		}
		if got != test.want {
			t.Errorf("PlatformFor(%q, %q) = %#v, want %#v", test.goos, test.goarch, got, test.want)
		}
	}
	if _, err := PlatformFor("plan9", "amd64"); err == nil {
		t.Fatal("expected unsupported OS error")
	}
}
