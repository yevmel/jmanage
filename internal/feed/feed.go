// Package feed loads and queries the JetBrains JDK feed.
package feed

import (
	"fmt"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

const DefaultURL = "https://download.jetbrains.com/jdk/feed/v1/jdks.json"

// Feed is the top-level JetBrains response.
type Feed struct {
	JDKs []JDK `json:"jdks"`
}

// JDK describes one vendor build and its downloadable packages.
type JDK struct {
	Vendor             string    `json:"vendor"`
	Product            string    `json:"product"`
	Default            bool      `json:"default"`
	EOL                bool      `json:"eol"`
	VersionMajor       int       `json:"jdk_version_major"`
	Version            string    `json:"jdk_version"`
	SuggestedSDKName   string    `json:"suggested_sdk_name"`
	SharedIndexAliases []string  `json:"shared_index_aliases"`
	Packages           []Package `json:"packages"`
}

// Package describes a platform-specific archive.
type Package struct {
	OS                      string `json:"os"`
	Arch                    string `json:"arch"`
	Version                 string `json:"version"`
	URL                     string `json:"url"`
	PackageType             string `json:"package_type"`
	UnpackPrefixFilter      string `json:"unpack_prefix_filter"`
	PackageRootPrefix       string `json:"package_root_prefix"`
	PackageToJavaHomePrefix string `json:"package_to_java_home_prefix"`
	ArchiveFileName         string `json:"archive_file_name"`
	InstallFolderName       string `json:"install_folder_name"`
	ArchiveSize             int64  `json:"archive_size"`
	UnpackedSize            int64  `json:"unpacked_size"`
	SHA256                  string `json:"sha256"`
}

// Platform identifies a feed OS/architecture pair.
type Platform struct {
	OS   string
	Arch string
}

// Offer combines a JDK with one compatible package.
type Offer struct {
	JDK     JDK
	Package Package
}

// CurrentPlatform returns the feed platform for the running binary.
func CurrentPlatform() (Platform, error) {
	return PlatformFor(runtime.GOOS, runtime.GOARCH)
}

// PlatformFor maps Go platform names to JetBrains feed names.
func PlatformFor(goos, goarch string) (Platform, error) {
	platform := Platform{OS: goos, Arch: goarch}
	switch goos {
	case "darwin":
		platform.OS = "macOS"
	case "linux":
		platform.OS = "linux"
	case "windows":
		platform.OS = "windows"
	default:
		return Platform{}, fmt.Errorf("unsupported operating system %q", goos)
	}
	switch goarch {
	case "arm64":
		platform.Arch = "aarch64"
	case "amd64":
		platform.Arch = "x86_64"
	default:
		return Platform{}, fmt.Errorf("unsupported architecture %q", goarch)
	}
	return platform, nil
}

// Compatible flattens and sorts offers for a platform, newest first.
func Compatible(feed *Feed, platform Platform) []Offer {
	if feed == nil {
		return nil
	}
	var offers []Offer
	for _, jdk := range feed.JDKs {
		for _, pkg := range jdk.Packages {
			if pkg.OS == platform.OS && pkg.Arch == platform.Arch {
				offers = append(offers, Offer{JDK: jdk, Package: pkg})
			}
		}
	}
	sort.SliceStable(offers, func(i, j int) bool {
		if cmp := CompareVersions(offerVersion(offers[i]), offerVersion(offers[j])); cmp != 0 {
			return cmp > 0
		}
		left := offers[i].JDK.Vendor + "\x00" + offers[i].JDK.Product + "\x00" + offers[i].Package.URL
		right := offers[j].JDK.Vendor + "\x00" + offers[j].JDK.Product + "\x00" + offers[j].Package.URL
		return left < right
	})
	return offers
}

// SearchText returns the fields used by interactive filtering.
func (o Offer) SearchText() string {
	return strings.ToLower(strings.Join([]string{
		o.JDK.Vendor,
		o.JDK.Product,
		offerVersion(o),
		o.JDK.SuggestedSDKName,
		strings.Join(o.JDK.SharedIndexAliases, " "),
	}, " "))
}

// Label returns a vendor-first, human-readable offer label.
func (o Offer) Label() string {
	version := offerVersion(o)
	name := o.JDK.SuggestedSDKName
	if name == "" {
		name = o.Package.InstallFolderName
	}
	vendorProduct := strings.TrimSpace(o.JDK.Vendor + " " + o.JDK.Product)
	return fmt.Sprintf("%s  %s  %s", vendorProduct, version, name)
}

func offerVersion(offer Offer) string {
	if offer.Package.Version != "" {
		return offer.Package.Version
	}
	return offer.JDK.Version
}

// CompareVersions compares dotted numeric versions, returning -1, 0, or 1.
func CompareVersions(left, right string) int {
	leftParts := versionParts(left)
	rightParts := versionParts(right)
	for i := 0; i < len(leftParts) || i < len(rightParts); i++ {
		var a, b uint64
		if i < len(leftParts) {
			a = leftParts[i]
		}
		if i < len(rightParts) {
			b = rightParts[i]
		}
		if a < b {
			return -1
		}
		if a > b {
			return 1
		}
	}
	return strings.Compare(left, right)
}

func versionParts(version string) []uint64 {
	var parts []uint64
	for _, field := range strings.FieldsFunc(version, func(r rune) bool { return !unicode.IsDigit(r) }) {
		value, err := strconv.ParseUint(field, 10, 64)
		if err == nil {
			parts = append(parts, value)
		}
	}
	return parts
}
